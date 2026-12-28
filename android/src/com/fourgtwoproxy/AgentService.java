package com.fourgtwoproxy;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Build;
import android.os.IBinder;
import android.os.PowerManager;
import android.util.Log;

import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;
import java.io.OutputStreamWriter;
import java.io.Writer;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicBoolean;
import com.fourgtwoproxy.rotation.ShizukuRotation;

public class AgentService extends Service {
    private static final String TAG = "4g2proxy";
    private static final String CHANNEL = "4g2proxy";
    private static final int NOTIF_ID = 1;

    public static volatile boolean RUNNING = false;
    public static volatile boolean CONNECTED = false;
    public static volatile String LAST_LINE = "";

    private Process process;
    private Thread worker;
    private volatile boolean stopping;
    private PowerManager.WakeLock wakeLock;
    private String lastNotifText = "";
    private long lastNotifAt = 0;
    private ServerSocket controlServer;
    private int controlPort = 0;
    private volatile boolean controlRunning = false;
    private final String controlToken = UUID.randomUUID().toString();
    private final AtomicBoolean rotating = new AtomicBoolean();

    @Override
    public void onCreate() {
        super.onCreate();
        RUNNING = true;
        PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
        wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "4g2proxy:agent");
        wakeLock.setReferenceCounted(false);
        wakeLock.acquire();
        createChannel();
        startControlServer();
    }

    private void startControlServer() {
        try {
            controlServer = new ServerSocket(0, 5, InetAddress.getByName("127.0.0.1"));
            controlPort = controlServer.getLocalPort();
            controlRunning = true;
            Thread t = new Thread(new Runnable() {
                @Override
                public void run() {
                    while (controlRunning) {
                        try {
                            Socket s = controlServer.accept();
                            handleControlClient(s);
                        } catch (Exception e) {
                            if (!controlRunning) {
                                break;
                            }
                        }
                    }
                }
            }, "4g2proxy-control");
            t.setDaemon(true);
            t.start();
            Log.i(TAG, "Controle local em 127.0.0.1:" + controlPort);
        } catch (Exception e) {
            Log.e(TAG, "Falha ao abrir controle local: " + e.getMessage());
        }
    }

    private void handleControlClient(final Socket s) {
        new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    s.setSoTimeout(5000);
                    BufferedReader r = new BufferedReader(new InputStreamReader(s.getInputStream()));
                    Writer w = new OutputStreamWriter(s.getOutputStream());
                    if (!controlToken.equals(r.readLine())) {
                        w.write("erro: controle não autorizado\n");
                        w.flush();
                        return;
                    }
                    String cmd = r.readLine();
                    if ("rotate".equals(cmd == null ? null : cmd.trim())) {
                        if (ShizukuRotation.enabled(AgentService.this) && ShizukuRotation.available()) {
                            String result = ShizukuRotation.rotate(AgentService.this);
                            w.write(result + "\n");
                            w.flush();
                            LAST_LINE = result;
                            return;
                        }
                        if (!hasRoot()) {
                            w.write(ShizukuRotation.enabled(AgentService.this)
                                    ? "erro: " + ShizukuRotation.state(AgentService.this) + "\n"
                                    : "erro: configure Shizuku no menu do app ou autorize root (su)\n");
                            w.flush();
                            return;
                        }
                        if (!rotating.compareAndSet(false, true)) {
                            w.write("erro: rotação já em andamento\n");
                            w.flush();
                            return;
                        }
                        try {
                            w.write("rotação iniciada\n");
                            w.flush();
                            rotateAirplane();
                        } finally { rotating.set(false); }
                    } else {
                        w.write("erro: comando desconhecido\n");
                        w.flush();
                    }
                } catch (Exception ignored) {
                } finally {
                    try {
                        s.close();
                    } catch (Exception ignored) {
                    }
                }
            }
        }, "4g2proxy-ctl-client").start();
    }

    private String findSu() {
        File su1 = new File("/system/bin/su");
        File su2 = new File("/system/xbin/su");
        if (su1.exists()) {
            return su1.getAbsolutePath();
        }
        if (su2.exists()) {
            return su2.getAbsolutePath();
        }
        return null;
    }

    private boolean hasRoot() {
        String su = findSu();
        if (su == null) {
            return false;
        }
        String out = runSysCmd(new String[]{su, "-c", "id"});
        return out.contains("uid=0");
    }

    private void rotateAirplane() {
        try {
            Log.i(TAG, "Modo avião: ligando");
            toggleAirplane(true);
            Thread.sleep(5000);
        } catch (InterruptedException ignored) {
        } finally {
            Log.i(TAG, "Modo avião: desligando");
            toggleAirplane(false);
        }
    }

    private String runSysCmd(String[] cmd) {
        try {
            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.redirectErrorStream(true);
            Process p = pb.start();
            BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream()));
            StringBuilder out = new StringBuilder();
            String line;
            while ((line = r.readLine()) != null) {
                out.append(line).append(' ');
            }
            p.waitFor();
            return out.toString().trim();
        } catch (Exception e) {
            return "erro: " + e.getMessage();
        }
    }

    private void toggleAirplane(boolean on) {
        String su = findSu();
        if (su == null) {
            return;
        }
        String action = on ? "enable" : "disable";
        int val = on ? 1 : 0;
        String cmd = "/system/bin/cmd connectivity airplane-mode " + action
                + " 2>/dev/null || (/system/bin/settings put global airplane_mode_on " + val
                + " && /system/bin/am broadcast -a android.intent.action.AIRPLANE_MODE --ez state "
                + (on ? "true" : "false") + ")";
        String out = runSysCmd(new String[]{su, "-c", cmd});
        Log.i(TAG, "avião " + action + " via su: " + out);
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        startForeground(NOTIF_ID, buildNotification("Iniciando agente..."));
        if (worker == null || !worker.isAlive()) {
            stopping = false;
            worker = new Thread(new Runnable() {
                @Override
                public void run() {
                    runLoop();
                }
            }, "4g2proxy-agent");
            worker.start();
        }
        return START_STICKY;
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    @Override
    public void onDestroy() {
        stopping = true;
        Process p = process;
        if (p != null) {
            p.destroy();
        }
        if (worker != null) {
            worker.interrupt();
        }
        if (wakeLock != null && wakeLock.isHeld()) {
            wakeLock.release();
        }
        controlRunning = false;
        if (controlServer != null) {
            try {
                controlServer.close();
            } catch (Exception ignored) {
            }
        }
        RUNNING = false;
        CONNECTED = false;
        super.onDestroy();
    }

    private void runLoop() {
        SharedPreferences prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        String server = prefs.getString("server", "");
        String name = prefs.getString("name", "");
        String token = prefs.getString("token", "");
        prefs.edit().remove("user").remove("pass").apply();
        String fp = prefs.getString("fp", "");
        boolean tls = prefs.getBoolean("tls", true);

        File bin = new File(getApplicationInfo().nativeLibraryDir, "libagent.so");
        if (!bin.exists()) {
            updateNotification("Binário do agente não encontrado");
            LAST_LINE = "Binário não encontrado em " + bin.getAbsolutePath();
            return;
        }

        while (!stopping) {
            try {
                List<String> cmd = new ArrayList<>();
                cmd.add(bin.getAbsolutePath());
                cmd.add("--server");
                cmd.add(server);
                cmd.add("--name");
                cmd.add(name);
                cmd.add("--token");
                cmd.add(token);
                if (tls) {
                    cmd.add("--tls");
                    if (fp != null && !fp.trim().isEmpty()) {
                        cmd.add("--fp");
                        cmd.add(fp.trim());
                    } else {
                        cmd.add("--insecure");
                    }
                }

                ProcessBuilder pb = new ProcessBuilder(cmd);
                pb.redirectErrorStream(true);
                pb.environment().put("HOME", getFilesDir().getAbsolutePath());
                if (controlPort > 0) {
                    pb.environment().put("FOURGTWOPROXY_CTL", "127.0.0.1:" + controlPort);
                    pb.environment().put("FOURGTWOPROXY_CTL_TOKEN", controlToken);
                }
                CONNECTED = false;
                process = pb.start();

                BufferedReader reader = new BufferedReader(new InputStreamReader(process.getInputStream()));
                String line;
                while ((line = reader.readLine()) != null) {
                    LAST_LINE = line;
                    Log.i(TAG, line);
                    String st;
                    if (line.contains("[tunnel] conectado")) {
                        CONNECTED = true;
                        st = "Online: túnel conectado";
                    } else if (line.contains("[proxy] SOCKS5/HTTP")) {
                        st = "Proxy local ativo";
                    } else if (line.contains("reconectando")) {
                        CONNECTED = false;
                        st = "Reconectando ao servidor...";
                    } else if (line.contains("servidor recusou")) {
                        CONNECTED = false;
                        st = "Servidor recusou: verifique nome/token";
                    } else {
                        st = line;
                    }
                    updateNotification(st);
                }
                int code = process.waitFor();
                CONNECTED = false;
                if (stopping) {
                    break;
                }
                LAST_LINE = "Agente encerrou (código " + code + "), reiniciando...";
                updateNotification(LAST_LINE);
                Thread.sleep(3000);
            } catch (InterruptedException ie) {
                break;
            } catch (Exception e) {
                CONNECTED = false;
                if (stopping) {
                    break;
                }
                LAST_LINE = "Erro: " + e.getMessage();
                updateNotification(LAST_LINE);
                try {
                    Thread.sleep(3000);
                } catch (InterruptedException ie) {
                    break;
                }
            }
        }
    }

    private void createChannel() {
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationManager nm = getSystemService(NotificationManager.class);
            NotificationChannel ch = new NotificationChannel(CHANNEL, "4G2Proxy", NotificationManager.IMPORTANCE_LOW);
            ch.setDescription("Agente 4G2Proxy");
            nm.createNotificationChannel(ch);
        }
    }

    private Notification buildNotification(String text) {
        Intent open = new Intent(this, MainActivity.class);
        open.setFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        int piFlags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= 23) {
            piFlags |= PendingIntent.FLAG_IMMUTABLE;
        }
        PendingIntent pi = PendingIntent.getActivity(this, 0, open, piFlags);

        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= 26) {
            b = new Notification.Builder(this, CHANNEL);
        } else {
            b = new Notification.Builder(this);
        }
        b.setContentTitle("4G2Proxy")
                .setContentText(text)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(0xFF6750A4)
                .setOngoing(true)
                .setContentIntent(pi);
        return b.build();
    }

    private void updateNotification(String text) {
        if (text == null) {
            return;
        }
        long now = System.currentTimeMillis();
        boolean important = text.startsWith("Online:") || text.startsWith("Servidor recusou") || text.startsWith("Agente encerrou");
        if (text.equals(lastNotifText) || (!important && now - lastNotifAt < 1000)) {
            return;
        }
        lastNotifText = text;
        lastNotifAt = now;
        try {
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            nm.notify(NOTIF_ID, buildNotification(text));
        } catch (Exception ignored) {
        }
    }
}

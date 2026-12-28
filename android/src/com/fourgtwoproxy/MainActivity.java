package com.fourgtwoproxy;

import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.provider.Settings;
import android.widget.TextView;
import android.widget.Toast;
import androidx.appcompat.app.AppCompatActivity;
import com.google.android.material.button.MaterialButton;
import com.google.android.material.dialog.MaterialAlertDialogBuilder;
import org.json.JSONObject;

public class MainActivity extends AppCompatActivity {
    private static final int REQ_NOTIF = 1;
    private static final int REQ_QR = 100;
    private MaterialButton btnStart, btnStop, btnBattery, btnScan;
    private TextView tvStatus, tvNet, tvBattery, tvName, tvMessage, tvPairing, tvConnection;
    private SharedPreferences prefs;
    private boolean starting;
    private long startClickedAt;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private final Runnable uiTick = new Runnable() {
        @Override public void run() {
            updateUi();
            handler.postDelayed(this, 1000);
        }
    };

    @Override protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        prefs = getSharedPreferences("cfg", MODE_PRIVATE);
        // Proxy credentials now belong exclusively to the VPS.
        prefs.edit().remove("user").remove("pass").apply();
        setContentView(R.layout.activity_main);
        com.google.android.material.appbar.MaterialToolbar toolbar = findViewById(R.id.toolbar);
        toolbar.getMenu().add("Troca de IP sem root").setShowAsAction(android.view.MenuItem.SHOW_AS_ACTION_NEVER);
        toolbar.setOnMenuItemClickListener(item -> {
            if (Build.VERSION.SDK_INT < 24) {
                new MaterialAlertDialogBuilder(this).setTitle("Troca de IP sem root")
                        .setMessage("A integração Shizuku requer Android 7 ou superior. O proxy continua funcionando neste aparelho.")
                        .setPositiveButton("OK", null).show();
                return true;
            }
            startActivity(new Intent(this, com.fourgtwoproxy.rotation.RotationActivity.class));
            return true;
        });
        btnStart = findViewById(R.id.start_button);
        btnStop = findViewById(R.id.stop_button);
        btnBattery = findViewById(R.id.battery_button);
        btnScan = findViewById(R.id.scan_button);
        tvStatus = findViewById(R.id.service_status);
        tvNet = findViewById(R.id.network_status);
        tvBattery = findViewById(R.id.battery_status);
        tvName = findViewById(R.id.device_name);
        tvMessage = findViewById(R.id.agent_message);
        tvPairing = findViewById(R.id.pairing_hint);
        tvConnection = findViewById(R.id.connection_hint);
        btnStart.setOnClickListener(v -> startAgent());
        btnStop.setOnClickListener(v -> stopAgent());
        btnBattery.setOnClickListener(v -> requestBatteryExemption());
        btnScan.setOnClickListener(v ->
                startActivityForResult(new Intent(this, QrScanActivity.class), REQ_QR));
        updateUi();
    }

    private boolean isPaired() {
        return !prefs.getString("server", "").isEmpty()
                && !prefs.getString("name", "").isEmpty()
                && !prefs.getString("token", "").isEmpty();
    }

    private void startAgent() {
        if (!isPaired()) return;
        prefs.edit().putBoolean("running", true).apply();
        if (Build.VERSION.SDK_INT >= 33) {
            requestPermissions(new String[]{android.Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIF);
        }
        starting = true;
        startClickedAt = System.currentTimeMillis();
        AgentService.LAST_LINE = "";
        AgentService.CONNECTED = false;
        Intent i = new Intent(this, AgentService.class);
        if (Build.VERSION.SDK_INT >= 26) startForegroundService(i);
        else startService(i);
        updateUi();
        if (!isBatteryExempt()) requestBatteryExemption();
    }

    private void stopAgent() {
        starting = false;
        prefs.edit().putBoolean("running", false).apply();
        stopService(new Intent(this, AgentService.class));
        updateUi();
    }

    private boolean isBatteryExempt() {
        try {
            PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
            return pm == null || pm.isIgnoringBatteryOptimizations(getPackageName());
        } catch (Exception e) { return false; }
    }

    private void requestBatteryExemption() {
        if (isBatteryExempt()) return;
        try {
            Intent i = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS);
            i.setData(Uri.parse("package:" + getPackageName()));
            startActivity(i);
        } catch (Exception e) {
            try { startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)); }
            catch (Exception ignored) {
                Toast.makeText(this, "Não foi possível abrir as configurações de bateria", Toast.LENGTH_SHORT).show();
            }
        }
    }

    @Override protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != REQ_QR || resultCode != RESULT_OK || data == null) return;
        try {
            JSONObject qr = new JSONObject(data.getStringExtra("qr"));
            final String server = qr.getString("server").trim();
            final String name = qr.getString("name").trim();
            final String token = qr.getString("token").trim();
            final boolean tls = qr.optBoolean("tls", true);
            final String fingerprint = qr.optString("fp", "").trim();
            if (server.isEmpty() || name.isEmpty() || token.isEmpty()) throw new IllegalArgumentException();
            Runnable apply = () -> {
                if (AgentService.RUNNING || starting) stopAgent();
                prefs.edit().putString("server", server).putString("name", name)
                        .putString("token", token).putBoolean("tls", tls).putString("fp", fingerprint)
                        .remove("user").remove("pass").putBoolean("running", false).apply();
                AgentService.LAST_LINE = "";
                updateUi();
                Toast.makeText(this, "Celular pareado. Toque em Iniciar.", Toast.LENGTH_LONG).show();
            };
            if (AgentService.RUNNING || starting) {
                new MaterialAlertDialogBuilder(this).setTitle("Trocar pareamento?")
                        .setMessage("A conexão atual será parada para usar o novo QR.")
                        .setNegativeButton("Cancelar", null)
                        .setPositiveButton("Parear", (dialog, which) -> apply.run()).show();
            } else apply.run();
        } catch (Exception e) {
            Toast.makeText(this, "QR inválido. Use o QR de um dispositivo no painel.", Toast.LENGTH_LONG).show();
        }
    }

    @Override protected void onResume() {
        super.onResume();
        handler.post(uiTick);
    }
    @Override protected void onPause() {
        handler.removeCallbacks(uiTick);
        super.onPause();
    }

    private void setText(TextView view, String value) {
        if (!value.contentEquals(view.getText())) view.setText(value);
    }

    private void updateUi() {
        String net = "Sem rede";
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            Network n = cm == null ? null : cm.getActiveNetwork();
            NetworkCapabilities caps = n == null ? null : cm.getNetworkCapabilities(n);
            if (caps != null) {
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) net = "Wi-Fi ativo";
                else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) net = "Dados móveis ativos";
                else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) net = "Ethernet ativa";
                else net = "Outra rede ativa";
            }
        } catch (Exception e) { net = "Rede indisponível"; }
        setText(tvNet, net);
        boolean running = AgentService.RUNNING;
        if (running) starting = false;
        boolean pending = !running && starting && System.currentTimeMillis() - startClickedAt < 8000;
        if (!pending) starting = false;
        boolean paired = isPaired();
        btnStart.setEnabled(paired && !running && !pending);
        btnStop.setEnabled(running || pending);
        setText(btnStart, pending ? "Iniciando…" : "Iniciar");
        setText(tvStatus, running ? (AgentService.CONNECTED ? "Compartilhando internet" : "Conectando à VPS…")
                : pending ? "Iniciando…" : "Compartilhamento parado");
        setText(tvConnection, running ? "Mantenha este celular conectado à internet." : "Toque em Iniciar quando quiser compartilhar.");
        boolean exempt = isBatteryExempt();
        setText(tvBattery, exempt ? "Bateria liberada" : "Otimização de bateria ativa");
        btnBattery.setEnabled(!exempt);
        setText(btnBattery, exempt ? "Bateria configurada" : "Liberar bateria");
        setText(tvName, paired ? prefs.getString("name", "") : "Celular não pareado");
        setText(tvPairing, paired ? "Pareado com o painel da VPS" : "Adicione um dispositivo no painel e leia o QR.");
        setText(btnScan, paired ? "Trocar pareamento por QR" : "Parear por QR code");
        String line = AgentService.LAST_LINE;
        setText(tvMessage, line == null || line.isEmpty() ? "Nenhuma conexão iniciada nesta execução." : line);
    }
}

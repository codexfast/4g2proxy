package com.fourgtwoproxy;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Color;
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
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import org.json.JSONObject;

public class MainActivity extends Activity {
    private static final int REQ_NOTIF = 1;
    private static final int REQ_QR = 100;

    private EditText etServer, etName, etToken, etUser, etPass, etFp;
    private CheckBox cbTls, cbBoot;
    private Button btnStart, btnStop, btnBattery;
    private TextView tvStatus, tvNet;
    private SharedPreferences prefs;
    private String lastNet = "";
    private String lastStatus = "";
    private boolean lastBatteryOk = true;
    private boolean starting = false;
    private long startClickedAt = 0;
    private final Handler handler = new Handler(Looper.getMainLooper());

    private final Runnable uiTick = new Runnable() {
        @Override
        public void run() {
            updateUi();
            handler.postDelayed(this, 1000);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        prefs = getSharedPreferences("cfg", MODE_PRIVATE);

        ScrollView scroll = new ScrollView(this);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        int pad = dp(16);
        root.setPadding(pad, pad, pad, pad);
        scroll.addView(root);

        TextView title = new TextView(this);
        title.setText("4G2Proxy");
        title.setTextSize(26);
        title.setTextColor(Color.rgb(11, 87, 208));
        title.setGravity(Gravity.CENTER);
        root.addView(title);

        TextView sub = new TextView(this);
        sub.setText("Celular 4G como proxy SOCKS5/HTTP via VPS");
        sub.setTextSize(13);
        sub.setPadding(0, dp(4), 0, dp(12));
        sub.setGravity(Gravity.CENTER);
        root.addView(sub);

        etServer = addField(root, "Servidor (host:porta do túnel)", "vps.exemplo.com:7443", prefs.getString("server", ""), InputType.TYPE_TEXT_VARIATION_URI);
        etName = addField(root, "Nome do celular (configurado no servidor)", "phone1", prefs.getString("name", ""), InputType.TYPE_CLASS_TEXT);
        etToken = addField(root, "Token", "", prefs.getString("token", ""), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);

        cbTls = new CheckBox(this);
        cbTls.setText("Usar TLS no túnel");
        cbTls.setChecked(prefs.getBoolean("tls", true));
        root.addView(cbTls);

        etFp = addField(root, "Fingerprint TLS SHA-256 (opcional; vazio = aceitar autoassinado)", "", prefs.getString("fp", ""), InputType.TYPE_CLASS_TEXT);

        etUser = addField(root, "Usuário do proxy (opcional)", "", prefs.getString("user", ""), InputType.TYPE_CLASS_TEXT);
        etPass = addField(root, "Senha do proxy (opcional)", "", prefs.getString("pass", ""), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);

        cbBoot = new CheckBox(this);
        cbBoot.setText("Iniciar automaticamente ao ligar o celular");
        cbBoot.setChecked(prefs.getBoolean("boot", false));
        root.addView(cbBoot);

        LinearLayout row = new LinearLayout(this);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setPadding(0, dp(12), 0, dp(8));

        btnStart = new Button(this);
        btnStart.setText("INICIAR");
        btnStart.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                startAgent();
            }
        });
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        row.addView(btnStart, lp);

        btnStop = new Button(this);
        btnStop.setText("PARAR");
        btnStop.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                stopAgent();
            }
        });
        row.addView(btnStop, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        root.addView(row);

        LinearLayout rowQr = new LinearLayout(this);
        rowQr.setOrientation(LinearLayout.HORIZONTAL);
        rowQr.setPadding(0, 0, 0, dp(8));

        Button btnScan = new Button(this);
        btnScan.setText("LER QR");
        btnScan.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                startActivityForResult(new Intent(MainActivity.this, QrScanActivity.class), REQ_QR);
            }
        });
        rowQr.addView(btnScan, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        btnBattery = new Button(this);
        btnBattery.setText("BATERIA");
        btnBattery.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                requestBatteryExemption();
            }
        });
        rowQr.addView(btnBattery, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        root.addView(rowQr);

        tvNet = new TextView(this);
        tvNet.setTextSize(14);
        tvNet.setPadding(0, dp(8), 0, dp(4));
        root.addView(tvNet);

        tvStatus = new TextView(this);
        tvStatus.setTextSize(13);
        tvStatus.setPadding(0, dp(4), 0, dp(8));
        root.addView(tvStatus);

        TextView help = new TextView(this);
        help.setTextSize(12);
        help.setText("Não usa VPN: o app abre um túnel de saída TLS até o VPS, então não precisa de permissão de VPN. "
                + "Para sair pelo 4G, desligue o Wi-Fi do celular. "
                + "No cliente, use SOCKS5 ou HTTP em IP_DO_VPS:porta_do_celular. "
                + "Use LIBERAR BATERIA para o Android não parar o agente por economia de energia.");
        help.setPadding(0, dp(8), 0, 0);
        root.addView(help);

        setContentView(scroll);
    }

    private EditText addField(LinearLayout parent, String hint, String def, String value, int inputType) {
        EditText et = new EditText(this);
        et.setHint(hint);
        et.setSingleLine(true);
        et.setInputType(inputType);
        et.setText(value);
        et.setContentDescription(hint);
        parent.addView(et);
        return et;
    }

    private int dp(int v) {
        return (int) (v * getResources().getDisplayMetrics().density + 0.5f);
    }

    @Override
    protected void onResume() {
        super.onResume();
        handler.post(uiTick);
    }

    @Override
    protected void onPause() {
        super.onPause();
        handler.removeCallbacks(uiTick);
    }

    private void saveFields(boolean running) {
        prefs.edit()
                .putString("server", etServer.getText().toString().trim())
                .putString("name", etName.getText().toString().trim())
                .putString("token", etToken.getText().toString().trim())
                .putString("user", etUser.getText().toString().trim())
                .putString("pass", etPass.getText().toString())
                .putString("fp", etFp.getText().toString().trim())
                .putBoolean("tls", cbTls.isChecked())
                .putBoolean("boot", cbBoot.isChecked())
                .putBoolean("running", running)
                .apply();
    }

    private void startAgent() {
        String server = etServer.getText().toString().trim();
        String name = etName.getText().toString().trim();
        String token = etToken.getText().toString().trim();
        if (server.isEmpty() || name.isEmpty() || token.isEmpty()) {
            Toast.makeText(this, "Preencha servidor, nome e token", Toast.LENGTH_SHORT).show();
            return;
        }
        saveFields(true);

        if (Build.VERSION.SDK_INT >= 33) {
            requestPermissions(new String[]{android.Manifest.permission.POST_NOTIFICATIONS}, REQ_NOTIF);
        }

        starting = true;
        startClickedAt = System.currentTimeMillis();
        updateUi();
        Intent i = new Intent(this, AgentService.class);
        if (Build.VERSION.SDK_INT >= 26) {
            startForegroundService(i);
        } else {
            startService(i);
        }
        Toast.makeText(this, "Agente iniciando...", Toast.LENGTH_SHORT).show();
        if (!isBatteryExempt()) {
            requestBatteryExemption();
        }
    }

    private boolean isBatteryExempt() {
        try {
            PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
            return pm == null || pm.isIgnoringBatteryOptimizations(getPackageName());
        } catch (Exception e) {
            return true;
        }
    }

    private void requestBatteryExemption() {
        if (isBatteryExempt()) {
            Toast.makeText(this, "Bateria já liberada para o 4G2Proxy", Toast.LENGTH_SHORT).show();
            return;
        }
        try {
            Intent i = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS);
            i.setData(Uri.parse("package:" + getPackageName()));
            startActivity(i);
        } catch (Exception e) {
            try {
                startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
            } catch (Exception ignored) {
                Toast.makeText(this, "Não foi possível abrir as configurações de bateria", Toast.LENGTH_SHORT).show();
            }
        }
    }

    private void stopAgent() {
        starting = false;
        prefs.edit().putBoolean("running", false).apply();
        stopService(new Intent(this, AgentService.class));
        Toast.makeText(this, "Agente parado", Toast.LENGTH_SHORT).show();
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_QR && resultCode == RESULT_OK && data != null) {
            applyQr(data.getStringExtra("qr"));
        }
    }

    private void applyQr(String qr) {
        if (qr == null) {
            return;
        }
        try {
            JSONObject o = new JSONObject(qr.trim());
            etServer.setText(o.optString("server", etServer.getText().toString()));
            etName.setText(o.optString("name", etName.getText().toString()));
            etToken.setText(o.optString("token", etToken.getText().toString()));
            etUser.setText(o.optString("user", ""));
            etPass.setText(o.optString("pass", ""));
            etFp.setText(o.optString("fp", ""));
            if (o.has("tls")) {
                cbTls.setChecked(o.optBoolean("tls", true));
            }
            saveFields(false);
            if (AgentService.RUNNING) {
                stopAgent();
            }
            Toast.makeText(this, "Configuração carregada do QR. Toque INICIAR.", Toast.LENGTH_LONG).show();
        } catch (Exception e) {
            Toast.makeText(this, "QR inválido (esperado JSON de configuração)", Toast.LENGTH_LONG).show();
        }
    }



    private void updateUi() {
        String net;
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            Network n = cm.getActiveNetwork();
            NetworkCapabilities caps = n == null ? null : cm.getNetworkCapabilities(n);
            if (caps == null) {
                net = "Sem rede";
            } else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) {
                net = "Wi-Fi ativo — desligue o Wi-Fi para sair pelo 4G";
            } else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) {
                net = "Rede móvel (4G) ativa";
            } else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
                net = "Ethernet ativa";
            } else {
                net = "Outra rede ativa";
            }
        } catch (Exception e) {
            net = "Rede: ?";
        }
        if (!net.equals(lastNet)) {
            lastNet = net;
            tvNet.setText(net);
            tvNet.setTextColor(net.startsWith("Wi-Fi") || net.equals("Sem rede") ? Color.rgb(180, 90, 0) : Color.rgb(20, 110, 40));
        }

        boolean running = AgentService.RUNNING;
        if (running) {
            starting = false;
        }
        boolean showStarting = !running && starting && (System.currentTimeMillis() - startClickedAt < 8000);
        if (running) {
            if (btnStart.isEnabled()) {
                btnStart.setEnabled(false);
            }
            btnStart.setText("RODANDO");
            if (!btnStop.isEnabled()) {
                btnStop.setEnabled(true);
            }
        } else if (showStarting) {
            if (btnStart.isEnabled()) {
                btnStart.setEnabled(false);
            }
            btnStart.setText("INICIANDO...");
            if (btnStop.isEnabled()) {
                btnStop.setEnabled(false);
            }
        } else {
            starting = false;
            if (!btnStart.isEnabled()) {
                btnStart.setEnabled(true);
            }
            btnStart.setText("INICIAR");
            if (btnStop.isEnabled()) {
                btnStop.setEnabled(false);
            }
        }

        boolean batteryOk = isBatteryExempt();
        if (batteryOk != lastBatteryOk || btnBattery.getText().toString().isEmpty()) {
            lastBatteryOk = batteryOk;
            btnBattery.setText(batteryOk ? "BATERIA OK" : "LIBERAR BATERIA");
        }

        String last = AgentService.LAST_LINE;
        StringBuilder sb = new StringBuilder();
        sb.append(running ? "Agente: RODANDO" : "Agente: parado");
        if (running && last != null && !last.isEmpty()) {
            sb.append("\n").append(last);
        }
        sb.append("\nProxy local: 127.0.0.1:1080 (SOCKS5/HTTP)");
        sb.append(batteryOk ? "\nBateria: otimização desativada (ok)" : "\nBateria: otimização ATIVA — toque LIBERAR BATERIA");
        String status = sb.toString();
        if (!status.equals(lastStatus)) {
            lastStatus = status;
            tvStatus.setText(status);
        }
    }
}

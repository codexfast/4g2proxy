package com.fourgtwoproxy.rotation;

import android.content.Intent;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.widget.TextView;
import android.widget.Toast;
import androidx.appcompat.app.AppCompatActivity;
import com.fourgtwoproxy.R;
import com.google.android.material.button.MaterialButton;
import com.google.android.material.dialog.MaterialAlertDialogBuilder;
import com.google.android.material.materialswitch.MaterialSwitch;
import rikka.shizuku.Shizuku;

public class RotationActivity extends AppCompatActivity {
    private static final int PERMISSION = 41;
    private final Handler handler = new Handler(Looper.getMainLooper());
    private TextView status, result;
    private MaterialButton authorize, test;
    private boolean testing;
    private final Runnable tick = new Runnable() {
        @Override public void run() { refresh(); handler.postDelayed(this, 1000); }
    };
    private final Shizuku.OnRequestPermissionResultListener permission = (code, grant) -> {
        if (code != PERMISSION) return;
        Toast.makeText(this, grant == PackageManager.PERMISSION_GRANTED
                ? "4G2Proxy autorizado" : "Permissão não concedida", Toast.LENGTH_SHORT).show();
        refresh();
    };

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        if (android.os.Build.VERSION.SDK_INT < 24) { finish(); return; }
        setContentView(R.layout.activity_rotation);
        status = findViewById(R.id.rotation_status);
        result = findViewById(R.id.rotation_result);
        authorize = findViewById(R.id.authorize_shizuku);
        test = findViewById(R.id.test_rotation);
        findViewById(R.id.rotation_back).setOnClickListener(v -> finish());
        MaterialSwitch enabled = findViewById(R.id.enable_shizuku);
        enabled.setChecked(ShizukuRotation.enabled(this));
        enabled.setOnCheckedChangeListener((button, checked) -> {
            getSharedPreferences("cfg", MODE_PRIVATE).edit().putBoolean("shizuku_rotation", checked).apply();
            refresh();
        });
        findViewById(R.id.install_shizuku).setOnClickListener(v -> openUrl("https://shizuku.rikka.app/download/"));
        findViewById(R.id.shizuku_guide).setOnClickListener(v -> openUrl("https://shizuku.rikka.app/guide/setup/"));
        findViewById(R.id.open_shizuku).setOnClickListener(v -> {
            Intent i = getPackageManager().getLaunchIntentForPackage(ShizukuRotation.PACKAGE);
            if (i != null) startActivity(i);
            else openUrl("https://shizuku.rikka.app/download/");
        });
        authorize.setOnClickListener(v -> {
            try {
                if (Shizuku.shouldShowRequestPermissionRationale()) {
                    Toast.makeText(this, "Autorize o 4G2Proxy em Aplicativos autorizados no Shizuku.", Toast.LENGTH_LONG).show();
                } else Shizuku.requestPermission(PERMISSION);
            } catch (RuntimeException e) { refresh(); }
        });
        test.setOnClickListener(v -> new MaterialAlertDialogBuilder(this)
                .setTitle("Testar modo avião?")
                .setMessage("A rede será interrompida por cerca de 5 segundos. O celular desligará o modo avião automaticamente.")
                .setNegativeButton("Cancelar", null)
                .setPositiveButton("Testar", (dialog, which) -> testRotation()).show());
        Shizuku.addRequestPermissionResultListener(permission);
        refresh();
    }

    private void testRotation() {
        if (testing) return;
        testing = true;
        result.setText("Solicitando rotação…");
        refresh();
        new Thread(() -> {
            String answer = ShizukuRotation.rotate(getApplicationContext());
            // Observe the result; the cycle itself runs in the privileged process.
            if (answer.startsWith("rotação iniciada")) {
                try { Thread.sleep(12000); } catch (InterruptedException e) { Thread.currentThread().interrupt(); }
                answer = ShizukuRotation.lastResult(getApplicationContext());
            }
            final String message = answer;
            handler.post(() -> {
                testing = false;
                if (isDestroyed()) return;
                result.setText(message);
                refresh();
            });
        }, "4g2proxy-rotation-test").start();
    }

    private void openUrl(String url) {
        try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url))); }
        catch (Exception e) { Toast.makeText(this, url, Toast.LENGTH_LONG).show(); }
    }

    private void refresh() {
        status.setText(ShizukuRotation.state(this));
        authorize.setEnabled(Shizuku.pingBinder() && !ShizukuRotation.available());
        test.setEnabled(!testing && ShizukuRotation.enabled(this) && ShizukuRotation.available());
    }

    @Override protected void onResume() { super.onResume(); if (status != null) handler.post(tick); }
    @Override protected void onPause() { handler.removeCallbacks(tick); super.onPause(); }
    @Override protected void onDestroy() {
        if (status != null) Shizuku.removeRequestPermissionResultListener(permission);
        super.onDestroy();
    }
}

package com.fourgtwoproxy.rotation;

import android.content.ComponentName;
import android.content.Context;
import android.content.ServiceConnection;
import android.content.pm.PackageManager;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import rikka.shizuku.Shizuku;

/** All Shizuku-specific connection and permission handling stays in this package. */
public final class ShizukuRotation {
    public static final String PACKAGE = "moe.shizuku.privileged.api";
    private ShizukuRotation() {}

    public static boolean enabled(Context c) {
        return c.getSharedPreferences("cfg", Context.MODE_PRIVATE).getBoolean("shizuku_rotation", false);
    }

    public static boolean available() {
        if (android.os.Build.VERSION.SDK_INT < 24) return false;
        try {
            return Shizuku.pingBinder() && !Shizuku.isPreV11()
                    && Shizuku.checkSelfPermission() == PackageManager.PERMISSION_GRANTED;
        } catch (RuntimeException e) { return false; }
    }

    public static String state(Context c) {
        if (android.os.Build.VERSION.SDK_INT < 24) return "Integração Shizuku requer Android 7 ou superior";
        try {
            c.getPackageManager().getPackageInfo(PACKAGE, 0);
        } catch (PackageManager.NameNotFoundException e) {
            return "Shizuku não instalado";
        }
        try {
            if (!Shizuku.pingBinder()) return "Shizuku parado. Abra e inicie o serviço.";
            if (Shizuku.isPreV11()) return "Atualize o Shizuku";
            if (!available()) return "Falta autorizar o 4G2Proxy no Shizuku";
            if (!enabled(c)) return "Autorizado; uso no 4G2Proxy desativado";
            return "Shizuku pronto para trocar IP";
        } catch (RuntimeException e) {
            return "Shizuku indisponível";
        }
    }

    // Called only by background workers. Binding callbacks are delivered on main.
    public static String rotate(Context c) {
        return call(c, true);
    }

    public static String lastResult(Context c) {
        return call(c, false);
    }

    private static String call(Context c, boolean rotate) {
        if (Looper.myLooper() == Looper.getMainLooper()) throw new IllegalStateException("worker required");
        if (!available()) return "erro: " + state(c);
        Shizuku.UserServiceArgs args = new Shizuku.UserServiceArgs(
                new ComponentName(c, RotationService.class))
                .daemon(true).processNameSuffix("rotation").tag("4g2proxy-rotation").version(1);
        CountDownLatch connected = new CountDownLatch(1);
        IRotationService[] remote = new IRotationService[1];
        ServiceConnection connection = new ServiceConnection() {
            @Override public void onServiceConnected(ComponentName name, IBinder binder) {
                remote[0] = IRotationService.Stub.asInterface(binder);
                connected.countDown();
            }
            @Override public void onServiceDisconnected(ComponentName name) {
                remote[0] = null;
                connected.countDown();
            }
        };
        Handler main = new Handler(Looper.getMainLooper());
        Runnable bind = () -> {
            try { Shizuku.bindUserService(args, connection); }
            catch (RuntimeException e) { connected.countDown(); }
        };
        main.post(bind);
        try {
            if (!connected.await(4, TimeUnit.SECONDS) || remote[0] == null) {
                return "erro: não foi possível iniciar a integração Shizuku; tente novamente";
            }
            return rotate ? remote[0].rotate() : remote[0].status();
        } catch (Exception e) {
            return "erro: conexão Shizuku perdida; confira o modo avião no celular";
        } finally {
            main.removeCallbacks(bind);
            main.post(() -> {
                try {
                    // Keep the privileged worker alive to finish any accepted cycle.
                    Shizuku.unbindUserService(args, connection, false);
                } catch (RuntimeException ignored) {}
            });
        }
    }
}

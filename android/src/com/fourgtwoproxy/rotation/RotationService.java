package com.fourgtwoproxy.rotation;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.util.concurrent.atomic.AtomicBoolean;

/**
 * Shizuku UserService: runs as shell/root, independently of the app and tunnel.
 * Its public Binder surface deliberately accepts no commands or parameters.
 */
public class RotationService extends IRotationService.Stub {
    private final AtomicBoolean busy = new AtomicBoolean();
    private volatile String lastStatus = "Pronto para testar";
    private volatile boolean destroying;

    public RotationService() {}

    @Override public String status() { return lastStatus; }

    @Override public synchronized String rotate() {
        if (destroying) return "erro: integração sendo encerrada";
        if (!busy.compareAndSet(false, true)) return "erro: rotação já em andamento";
        try {
            // Refuse unsupported firmware before claiming to have started.
            if (!"disabled".equals(command("airplane-mode"))) {
                busy.set(false);
                return "erro: modo avião já ligado ou estado indisponível";
            }
        } catch (Exception e) {
            busy.set(false);
            return lastStatus = "erro: Android não permitiu consultar o modo avião";
        }
        lastStatus = "Rotação em andamento";
        new Thread(() -> {
            boolean enabled = false;
            try {
                // Give the caller time to acknowledge the command over the tunnel.
                Thread.sleep(750);
                command("airplane-mode", "enable");
                enabled = "enabled".equals(command("airplane-mode"));
                if (!enabled) throw new IllegalStateException();
                Thread.sleep(5000);
            } catch (Exception e) {
                lastStatus = "erro: não foi possível completar a ativação do modo avião";
            } finally {
                // Always attempt restoration locally, including enable errors/timeouts.
                try {
                    command("airplane-mode", "disable");
                    if (!"disabled".equals(command("airplane-mode"))) throw new IllegalStateException();
                    if (enabled) lastStatus = "Ciclo concluído; modo avião desligado";
                } catch (Exception e) {
                    lastStatus = "erro: desligue o modo avião manualmente";
                }
                busy.set(false);
                if (destroying) System.exit(0);
            }
        }, "4g2proxy-airplane").start();
        return "rotação iniciada via Shizuku";
    }

    private String command(String... args) throws Exception {
        String[] cmd = new String[args.length + 2];
        cmd[0] = "/system/bin/cmd";
        cmd[1] = "connectivity";
        System.arraycopy(args, 0, cmd, 2, args.length);
        Process p = new ProcessBuilder(cmd).redirectErrorStream(true).start();
        try {
            // Process.waitFor(timeout) is unavailable on Android 7.
            long deadline = System.nanoTime() + 3_000_000_000L;
            while (true) {
                try { p.exitValue(); break; }
                catch (IllegalThreadStateException running) {
                    if (System.nanoTime() >= deadline) throw new IllegalStateException("timeout");
                    Thread.sleep(25);
                }
            }
            if (p.exitValue() != 0) throw new IllegalStateException("command rejected");
            try (BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream()))) {
                String line = r.readLine();
                return line == null ? "" : line.trim();
            }
        } finally {
            p.destroy();
        }
    }

    @Override public synchronized void destroy() {
        destroying = true;
        // A normal unbind/update must not interrupt an already accepted cycle.
        if (!busy.get()) System.exit(0);
    }
}

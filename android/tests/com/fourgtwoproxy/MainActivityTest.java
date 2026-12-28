package com.fourgtwoproxy;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.android.controller.ActivityController;
import org.robolectric.annotation.Config;
import static org.junit.Assert.*;

@RunWith(RobolectricTestRunner.class)
@Config(sdk = 29)
public class MainActivityTest {
    private SharedPreferences prefs;
    @Before public void reset() {
        prefs = RuntimeEnvironment.getApplication().getSharedPreferences("cfg", Context.MODE_PRIVATE);
        prefs.edit().clear().putString("server", "old.example:7443")
                .putString("name", "phone1").putString("token", "test-only")
                .putString("user", "legacy").putString("pass", "test-password")
                .putBoolean("tls", true).commit();
        AgentService.RUNNING = false;
        AgentService.CONNECTED = false;
        AgentService.LAST_LINE = "";
    }
    @Test public void upgradePreservesPairingButRemovesProxyCredentials() {
        try (ActivityController<MainActivity> c = Robolectric.buildActivity(MainActivity.class).setup()) {
            assertEquals("old.example:7443", prefs.getString("server", ""));
            assertEquals("test-only", prefs.getString("token", ""));
            assertFalse(prefs.contains("user"));
            assertFalse(prefs.contains("pass"));
            assertTrue(c.get().findViewById(R.id.start_button).isEnabled());
            assertFalse(AgentService.RUNNING);
        }
    }
    @Test @Config(sdk = 23) public void android6KeepsProxyWithoutShizukuProvider() {
        try (ActivityController<MainActivity> c = Robolectric.buildActivity(MainActivity.class).setup()) {
            assertTrue(c.get().findViewById(R.id.start_button).isEnabled());
            assertFalse(c.get().getResources().getBoolean(R.bool.shizuku_supported));
            assertFalse(com.fourgtwoproxy.rotation.ShizukuRotation.available());
        }
    }
    @Test public void pairingIsCompleteAndNeverImportsProxyCredentialsOrStartsService() {
        try (ActivityController<MainActivity> c = Robolectric.buildActivity(MainActivity.class).setup()) {
            MainActivity a = c.get();
            a.onActivityResult(100, Activity.RESULT_OK, new Intent().putExtra("qr", "{\"server\":\"partial.example:7443\"}"));
            assertEquals("old.example:7443", prefs.getString("server", ""));
            a.onActivityResult(100, Activity.RESULT_OK, new Intent().putExtra("qr",
                    "{\"server\":\"qr.example:7443\",\"name\":\"phone2\",\"token\":\"test-new\",\"user\":\"ignored\",\"pass\":\"ignored\"}"));
            assertEquals("qr.example:7443", prefs.getString("server", ""));
            assertEquals("phone2", prefs.getString("name", ""));
            assertEquals("test-new", prefs.getString("token", ""));
            assertFalse(prefs.contains("user"));
            assertFalse(prefs.contains("pass"));
            assertFalse(prefs.getBoolean("running", true));
            assertFalse(AgentService.RUNNING);
        }
    }
}

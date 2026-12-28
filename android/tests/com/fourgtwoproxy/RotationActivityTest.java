package com.fourgtwoproxy;

import android.content.Context;
import android.content.SharedPreferences;
import android.widget.TextView;
import com.fourgtwoproxy.rotation.RotationActivity;
import com.google.android.material.materialswitch.MaterialSwitch;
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
public class RotationActivityTest {
    @Test public void missingShizukuDoesNotStartRotationOrChangePairing() {
        SharedPreferences prefs = RuntimeEnvironment.getApplication().getSharedPreferences("cfg", Context.MODE_PRIVATE);
        prefs.edit().clear().putString("token", "test-pairing").commit();
        try (ActivityController<RotationActivity> c = Robolectric.buildActivity(RotationActivity.class).setup()) {
            RotationActivity a = c.get();
            assertEquals("Shizuku não instalado", ((TextView) a.findViewById(R.id.rotation_status)).getText().toString());
            assertFalse(a.findViewById(R.id.test_rotation).isEnabled());
            MaterialSwitch enabled = a.findViewById(R.id.enable_shizuku);
            assertFalse(enabled.isChecked());
            enabled.setChecked(true);
            assertTrue(prefs.getBoolean("shizuku_rotation", false));
            assertFalse(a.findViewById(R.id.test_rotation).isEnabled());
            assertEquals("test-pairing", prefs.getString("token", ""));
            assertFalse(prefs.getBoolean("running", false));
        }
    }
}

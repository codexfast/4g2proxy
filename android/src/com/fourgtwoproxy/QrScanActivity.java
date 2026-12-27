package com.fourgtwoproxy;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.ImageFormat;
import android.hardware.Camera;
import android.os.Bundle;
import android.view.Gravity;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.widget.FrameLayout;
import android.widget.TextView;
import android.widget.Toast;

import com.google.zxing.BarcodeFormat;
import com.google.zxing.BinaryBitmap;
import com.google.zxing.DecodeHintType;
import com.google.zxing.MultiFormatReader;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.Result;
import com.google.zxing.common.HybridBinarizer;

import java.util.ArrayList;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;

public class QrScanActivity extends Activity implements SurfaceHolder.Callback, Camera.PreviewCallback {
    private static final int REQ_CAMERA = 10;

    private SurfaceView surfaceView;
    private SurfaceHolder holder;
    private Camera camera;
    private boolean surfaceReady = false;
    private int previewWidth = 640;
    private int previewHeight = 480;
    private final AtomicBoolean decoding = new AtomicBoolean(false);
    private volatile boolean found = false;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        FrameLayout root = new FrameLayout(this);
        surfaceView = new SurfaceView(this);
        root.addView(surfaceView, new FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT));

        TextView hint = new TextView(this);
        hint.setText("Aponte a câmera para o QR code");
        hint.setTextColor(Color.WHITE);
        hint.setBackgroundColor(0x99000000);
        hint.setPadding(28, 28, 28, 28);
        hint.setGravity(Gravity.CENTER);
        FrameLayout.LayoutParams hl = new FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM);
        root.addView(hint, hl);

        setContentView(root);
        holder = surfaceView.getHolder();
        holder.addCallback(this);

        if (checkSelfPermission(Manifest.permission.CAMERA) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.CAMERA}, REQ_CAMERA);
        }
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode != REQ_CAMERA) {
            return;
        }
        if (grantResults.length > 0 && grantResults[0] == PackageManager.PERMISSION_GRANTED) {
            if (surfaceReady) {
                openCamera();
                startPreview();
            }
        } else {
            Toast.makeText(this, "Permissão de câmera negada", Toast.LENGTH_SHORT).show();
            finish();
        }
    }

    private boolean hasCameraPermission() {
        return checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED;
    }

    private void openCamera() {
        if (camera != null) {
            return;
        }
        try {
            camera = Camera.open();
            if (camera == null) {
                finish();
                return;
            }
            Camera.Parameters p = camera.getParameters();
            List<Camera.Size> sizes = p.getSupportedPreviewSizes();
            Camera.Size best = null;
            if (sizes != null && !sizes.isEmpty()) {
                for (Camera.Size s : sizes) {
                    if (s.width > 1280 || s.height > 1280) {
                        continue;
                    }
                    if (best == null || (long) s.width * s.height > (long) best.width * best.height) {
                        best = s;
                    }
                }
                if (best == null) {
                    best = sizes.get(0);
                }
                previewWidth = best.width;
                previewHeight = best.height;
                p.setPreviewSize(previewWidth, previewHeight);
            }
            p.setPreviewFormat(ImageFormat.NV21);
            camera.setParameters(p);
            camera.setDisplayOrientation(90);
        } catch (Exception e) {
            Toast.makeText(this, "Não foi possível abrir a câmera", Toast.LENGTH_SHORT).show();
            releaseCamera();
            finish();
        }
    }

    private void startPreview() {
        if (camera == null || holder == null || holder.getSurface() == null) {
            return;
        }
        try {
            camera.setPreviewDisplay(holder);
            camera.setPreviewCallback(this);
            camera.startPreview();
        } catch (Exception e) {
            // tenta de novo no próximo surfaceChanged
        }
    }

    private void releaseCamera() {
        if (camera != null) {
            try {
                camera.setPreviewCallback(null);
                camera.stopPreview();
            } catch (Exception ignored) {
            }
            try {
                camera.release();
            } catch (Exception ignored) {
            }
            camera = null;
        }
    }

    @Override
    public void surfaceCreated(SurfaceHolder holder) {
        surfaceReady = true;
        if (hasCameraPermission()) {
            openCamera();
            startPreview();
        }
    }

    @Override
    public void surfaceChanged(SurfaceHolder holder, int format, int width, int height) {
        startPreview();
    }

    @Override
    public void surfaceDestroyed(SurfaceHolder holder) {
        surfaceReady = false;
        releaseCamera();
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (hasCameraPermission() && surfaceReady) {
            openCamera();
            startPreview();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        releaseCamera();
    }

    @Override
    public void onPreviewFrame(byte[] data, Camera cam) {
        if (found || data == null || !decoding.compareAndSet(false, true)) {
            return;
        }
        final byte[] frame = data.clone();
        final int w = previewWidth;
        final int h = previewHeight;
        new Thread(new Runnable() {
            @Override
            public void run() {
                try {
                    PlanarYUVLuminanceSource source = new PlanarYUVLuminanceSource(frame, w, h, 0, 0, w, h, false);
                    Map<DecodeHintType, Object> hints = new EnumMap<>(DecodeHintType.class);
                    hints.put(DecodeHintType.TRY_HARDER, Boolean.TRUE);
                    List<BarcodeFormat> formats = new ArrayList<>();
                    formats.add(BarcodeFormat.QR_CODE);
                    hints.put(DecodeHintType.POSSIBLE_FORMATS, formats);
                    MultiFormatReader reader = new MultiFormatReader();
                    reader.setHints(hints);
                    Result result = reader.decodeWithState(new BinaryBitmap(new HybridBinarizer(source)));
                    if (result != null && result.getText() != null) {
                        found = true;
                        final String text = result.getText();
                        runOnUiThread(new Runnable() {
                            @Override
                            public void run() {
                                setResult(RESULT_OK, new Intent().putExtra("qr", text));
                                finish();
                            }
                        });
                    }
                } catch (Exception ignored) {
                    // frame sem QR
                } finally {
                    decoding.set(false);
                }
            }
        }).start();
    }
}

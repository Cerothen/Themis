package com.example.game;

import android.app.Activity;
import android.media.AudioAttributes;
import android.media.AudioFormat;
import android.media.AudioTrack;
import android.os.Bundle;
import android.text.Editable;
import android.text.TextWatcher;
import android.util.Log;
import android.widget.EditText;
import android.widget.TextView;
import java.net.InetAddress;

/** Something to block: shows one line (a text box with the extra "type"), plays a tone with the extra "tone", and looks up the name in the extra "host" for the DNS filter test. */
public class Main extends Activity {
    private AudioTrack track;

    /** Plays 1000 Hz over and over, for the sound of a live view. */
    private void tone() {
        short[] wave = new short[48000];
        for (int i = 0; i < wave.length; i++) wave[i] = (short) (8000 * Math.sin(2 * Math.PI * 1000 * i / 48000));
        track = new AudioTrack.Builder()
            .setAudioAttributes(new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_GAME).build())
            .setAudioFormat(new AudioFormat.Builder().setSampleRate(48000).setEncoding(AudioFormat.ENCODING_PCM_16BIT).setChannelMask(AudioFormat.CHANNEL_OUT_MONO).build())
            .setTransferMode(AudioTrack.MODE_STATIC).setBufferSizeInBytes(2 * wave.length).build();
        track.write(wave, 0, wave.length);
        track.setLoopPoints(0, wave.length, -1);
        track.play();
    }

    @Override
    protected void onDestroy() {
        if (track != null) track.release();
        super.onDestroy();
    }

    @Override
    public void onCreate(Bundle state) {
        super.onCreate(state);
        boolean type = getIntent().hasExtra("type");
        TextView text = type ? new EditText(this) : new TextView(this);
        if (!type) text.setText("GAME RUNNING");
        setContentView(text);
        if (type) {
            text.requestFocus();
            text.addTextChangedListener(new TextWatcher() {
                @Override public void beforeTextChanged(CharSequence s, int a, int b, int c) {}
                @Override public void onTextChanged(CharSequence s, int a, int b, int c) {}
                @Override public void afterTextChanged(Editable s) { Log.i("TESTTYPE", "=" + s); }
            });
        }
        if (getIntent().hasExtra("tone")) tone();
        String host = getIntent().getStringExtra("host");
        if (host == null) return;
        new Thread(() -> {
            String answer;
            try { answer = InetAddress.getByName(host).getHostAddress(); } catch (Exception e) { answer = "none"; }
            Log.i("TESTDNS", host + "=" + answer);
        }).start();
    }
}

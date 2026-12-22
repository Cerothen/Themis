package com.example.game;

import android.app.Activity;
import android.os.Bundle;
import android.util.Log;
import android.widget.TextView;
import java.net.InetAddress;

/** Something to block: shows one line, and looks up the name in the extra "host" for the DNS filter test. */
public class Main extends Activity {
    @Override
    public void onCreate(Bundle state) {
        super.onCreate(state);
        TextView text = new TextView(this);
        text.setText("GAME RUNNING");
        setContentView(text);
        String host = getIntent().getStringExtra("host");
        if (host == null) return;
        new Thread(() -> {
            String answer;
            try { answer = InetAddress.getByName(host).getHostAddress(); } catch (Exception e) { answer = "none"; }
            Log.i("TESTDNS", host + "=" + answer);
        }).start();
    }
}

package com.example.game;

import android.app.Activity;
import android.os.Bundle;
import android.text.Editable;
import android.text.TextWatcher;
import android.util.Log;
import android.widget.EditText;
import android.widget.TextView;
import java.net.InetAddress;

/** Something to block: shows one line (a text box with the extra "type"), and looks up the name in the extra "host" for the DNS filter test. */
public class Main extends Activity {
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
        String host = getIntent().getStringExtra("host");
        if (host == null) return;
        new Thread(() -> {
            String answer;
            try { answer = InetAddress.getByName(host).getHostAddress(); } catch (Exception e) { answer = "none"; }
            Log.i("TESTDNS", host + "=" + answer);
        }).start();
    }
}

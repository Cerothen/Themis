package com.example.push;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.util.Log;

/** Makes this app look like a UnifiedPush app such as ntfy. It is found and asked, but never delivers. */
public class Distributor extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        Log.i("TESTPUSH", String.valueOf(intent.getAction()));
    }
}

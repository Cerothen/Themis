# Alpha notes

This alpha is tested by machine: the rules engine on both sides against the same fixtures, the app against a real server in a simulated Android, the web app in a browser, and the app on an emulated Android 11 device. Much of it has **not yet been tried on real devices**. Expect rough edges and report them in GitHub issues.

## Start fresh

This version has a new database and a new way for devices to prove who they are. It does not read data from earlier alphas: start with an empty data directory and add devices again. If an old app won't leave, stop managing the device from its admin screen first.

## Not yet tested on a real device

An emulated plain Android passes setup with the guide's commands, blocking, time limits, lockdowns, the DNS filter, call rules, live view, remote control, files, sleep, restart and removal. What it can't show:

- Staying alive on different makes of device. Many makers stop apps in the background in their own way.
- USB setup from the browser with a cable, and the app promoting itself over wireless debugging.
- Calls with a real SIM, and a real emergency call. Check the call rules with an ordinary number; never test with an emergency number.
- The picture of live view on a real screen, and protected apps in it.
- Reconnecting and certificate renewal on real keystores.
- WireGuard; SafeSearch; domains per app.
- Places and location history; text to speech; reading browser address bars.
- Most notification services, and wake-ups through UnifiedPush and Firebase.

## Known limits

- Android lets Themis take full control only before other users exist on a tablet. Set it up first, then add users from the device window.
- Light control only reports.
- Screenshots and live view need Android 11 or later with accessibility on. Android 8 to 10 ask on the device once.
- Blocking calls needs Android 10 or later and one tap per role on the device.
- Files need "All files access". Other apps' private folders stay hidden on Android 11 and later.
- There is no remote install from the Play Store. Children ask for an app and a parent allows it.
- Exported policies hold no Wi-Fi passwords. After an import, type them again.
- Debug builds of the app accept the development PIN `123456`; release builds never do. They also keep a detailed log, shown in the device window's **Logs** tab. Use release builds for real use.

## Upgrading

Take a backup first. Devices update from **Settings › Agents**; the server signs every package with its own key, so a device set up from this server's `/app` can always update. A device whose app came from elsewhere (Android Studio, a downloaded APK) carries another signature and has to be set up again once.

# Alpha notes

This alpha is tested by machine: the rules engine on both sides against the same fixtures, the app against a real server in a simulated Android, and the web app in a browser. Much of it has **not yet been tried on real devices**. Expect rough edges and report them in GitHub issues.

## Start fresh

This version has a new database and a new way for devices to prove who they are. It does not read data from earlier alphas: start with an empty data directory and add devices again. If an old app won't leave, stop managing the device from its admin screen first.

## Not yet tested on a real device

- Enrolment, reconnecting and certificate renewal on real keystores.
- Blocking, schedules and the lockdowns on different makes of device.
- Calls: log, blocking, emergency-call handling.
- Live view and remote control; files; USB setup.
- DNS filter and WireGuard on one device; SafeSearch; domains per app.
- Places and location history; text to speech; reading browser address bars.
- Most notification services, and wake-ups through UnifiedPush and Firebase.

## Known limits

- Light control only reports.
- Screenshots and live view need Android 11 or later with accessibility on. Android 8 to 10 ask on the device once.
- Blocking calls needs Android 10 or later and one tap per role on the device.
- Files need "All files access". Other apps' private folders stay hidden on Android 11 and later.
- There is no remote install from the Play Store. Children ask for an app and a parent allows it.
- Policies can't be exported or imported yet, and an administrator can't yet reset another person's password in the web app (`themis user reset-password` does).
- Debug builds of the app accept the development PIN `123456`; release builds never do. Use release builds for real use.

## Upgrading

Take a backup first. Devices update from **Settings › Agents**; the package must be signed with the same key as the installed one.

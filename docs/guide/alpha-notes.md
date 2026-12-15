# Alpha notes

This is the first alpha. It is built and unit-tested end to end, but much of it has **not yet been tried on real tablets**. Expect rough edges and please report what you find in GitHub issues.

## Not yet tested on a real device

- Calls: call log, call screening and blocking, the device's phone number, emergency-call handling.
- Remote control in the live view; the time bank prompt; temporary windows started on the tablet.
- DNS filter and WireGuard together on one device, per-app domain attribution.
- Text to speech in games, reading browser address bars, app icon upload.
- Shared-tablet child picker on tiers below Full control.

## Known limits

- Light control can't block apps; it only reports.
- Screenshots and live view need Android 11+ with the accessibility service (Android 8 to 10 fall back to a one-time screen-capture prompt).
- Blocking calls needs Android 10+ and two one-time taps in admin mode (Android does not let any app take over call screening silently).
- Time is shared across a child's devices, but a device only sees another's time once that one has uploaded (every minute while in use). Two offline devices can together go past a limit; the activity log then shows a warning.
- No location permission prompt yet below Full control.
- Debug builds of the app accept the development PIN `123456`; release builds never do. Use release builds for real use.
- Tablets that installed a debug build from before the fixed signing key need a one-time reinstall before updates from the web app work.

## Upgrading

Server updates keep the database and migrate it automatically. Take a backup first (`themis backup`). Tablet apps update from Settings › Server › Tablet app; the APK must be signed with the same key as the installed one.

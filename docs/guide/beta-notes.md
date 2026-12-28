# Beta notes

This beta is tested by machine: the rules engine on both sides against the same fixtures, the app against a real server in a simulated Android, the web app in a browser, and the app on emulated Android 11 and 14 devices. Much of it has **not yet been tried on real devices**. Expect rough edges and report them in GitHub issues.

## Start fresh

The first alpha versions had another database and another way for devices to prove who they are. Their data can't be read: start with an empty data directory and add devices again. If an old app won't leave, stop managing the device from its admin screen first.

## Not yet tested on a real device

An emulated plain Android passes setup with the guide's commands, blocking, time limits, lockdowns, the DNS filter, call rules, live view, remote control, files, sleep, restart and removal. What it can't show:

- Staying alive on different makes of device. Many makers stop apps in the background in their own way.
- USB setup from the browser with a cable, and the app promoting itself over wireless debugging.
- Calls with a real SIM, and a real emergency call. Check the call rules with an ordinary number; never test with an emergency number.
- The picture of live view on a real screen, and protected apps in it.
- The sound of live view with real games and video apps.
- The volume limits with real headphones: with a cable, over USB and over Bluetooth, and unplugging them while something plays.
- [Keep Wi-Fi on](settings-reference.md#keep-wi-fi-on) and [Bluetooth on or off](settings-reference.md#bluetooth-on-or-off) with real radios, on Android 9 and on 13 or newer: turn them off in the quick settings, and try airplane mode.
- Taking control of a tablet that sleeps: how long it takes until the screen is on.
- Reconnecting and certificate renewal on real keystores.
- WireGuard; SafeSearch; domains per app.
- Games on Android 9 and older with an old web view (Chrome 66). The emulated Android 9 gets basic sums wrong in its browser, so games can't be judged there. Setup, connection, lockdowns and game downloads pass on it.
- Places and location history; text to speech; reading browser address bars.
- Most notification services, and wake-ups through UnifiedPush and Firebase.

## Windows: not yet tried on a real computer

The rules, time, games, web filter logic and pages are tested against a real server on Linux. In Wine the program installs, connects, covers the screen, closes programs, sets browser policies, updates and removes itself. These need a real Windows, best in this order and with a second administrator account at hand:

1. The installer: SmartScreen, the antivirus, and that the pages open afterwards.
2. The full-screen page when time is up: every monitor, a full-screen game in front, the Windows key, Alt+Tab, several desktops, after sleep, after switching accounts.
3. Programs: a normal game, a launcher with several parts (Steam, Epic, Minecraft), Store apps, and their names and pictures in the Apps tab.
4. The DNS filter: change networks, a hotel or school sign-in page, a VPN, Docker or Hyper-V (they may use port 53), then turn it off and check that the network settings are as before.
5. Encrypted DNS and private windows in each browser, and the web history from the address bar.
6. A child trying to end the program, in Task Manager and in safe mode.
7. Accounts: adding, removing, a password; an account that belongs to Microsoft.
8. An update from Settings, and removal in all three ways. Nothing of it may stay behind.
9. The game permissions: camera, microphone, speech.
10. The sound of live view: with speakers, with headphones plugged in meanwhile, and with nothing playing.
11. Taking control while the display is off: it should turn on, stay on, and go off as usual afterwards.
12. The volume limits: speakers, headphones in the audio jack (does Windows call them headphones?), USB and Bluetooth, and switching between them.
13. Keep Wi-Fi on, and Bluetooth on or off: turn them off and on in the quick settings and with airplane mode; each should go back within a few seconds.
14. [Suspended programs](windows.md#suspended-programs): an offline game, an online game, one with protection against cheating, a launcher during a download, and a document with unsaved text. Each should go on with more time. Then sign out, shut down and update the app while programs are suspended.

If a computer gets stuck, start it in safe mode with an administrator account and remove the app under Installed apps.

## iPhone and iPad: never built

The app's code is in `agents/ios`, but it was written without a Mac, so no part of it that touches iOS has been compiled or tried. You need a Mac with Xcode and a paid Apple developer account; see its README. Try first: the permission with a child's account, picking apps for a group, a window that ends while the app is closed, time running out while it is closed, a restart, and removal.

## Known limits

- Android lets Themis take full control only before other users exist on a tablet. Set it up first, then add users from the device window.
- Light control only reports.
- Screenshots and live view need Android 11 or later with accessibility on. Android 8 to 10 ask on the device once.
- Blocking calls needs Android 10 or later and one tap per role on the device.
- Files need "All files access". Other apps' private folders stay hidden on Android 11 and later.
- Installing from the Play Store presses the store's own button, which was never tried with a real Google account. It can't buy apps.
- Exported policies hold no Wi-Fi passwords. After an import, type them again.
- Debug builds of the app accept the development PIN `123456`; release builds never do. Use release builds for real use.

## Upgrading

Take a backup first. Devices update from **Settings › Agents**; the server gives every Android app its own name and signature, so a device set up from this server can always update. A device whose app came from elsewhere, or from a server before this was so, has to be [moved by cable](add-a-device.md#moving-a-device-to-the-new-app) once.

**Parents must do this once:** update the server, upload the Android app again under Settings › Agents, and connect each Android device by cable to move it to the new app. Read [Moving a device to the new app](https://github.com/Cerothen/themis/blob/main/docs/guide/add-a-device.md#moving-a-device-to-the-new-app) first: accounts and extra Android users have to be removed before and added again after.

### New

- **The Android app has a name of its own on every server.** Google will check from 2027 on who made an app. Settings › Agents shows the name and the key fingerprint, ready to be registered with a free or paid Google account.
- **Updates without anyone at the device**, also where Android refuses the app: the app installs its update with root, if a parent gave it, or over its own wireless debugging.
- **Parents are told when an update can't be installed**, and why.
- **Move a device by cable** to the app of this server; it keeps its name, rules and history.
- **A second Themis on a device is switched off** by the one in control, and parents are told.
- **Install ntfy from the device's page** when the device can't be woken by push yet.
- **Back up an app from an Android device.** Its menu in the device's **Apps** tab has **Back up to the server**: the complete installer goes into your software library, ready for other devices. The app's data isn't included, because Android doesn't allow that.
- **Terminal, Elevate:** gets the rights of `adb` on Android without pausing the rules. Only the block of USB debugging is lifted, while that terminal is open. If it doesn't work, it says why.
- **Terminal with root**, marked 👑, on Android devices where you gave the app root during setup.

### Improved

- A new signing key no longer means setting devices up again: the old keys vouch for the new one (Android 9 and newer).
- The Android terminal no longer runs commands that would cut a device off by mistake: clearing, uninstalling, disabling or stopping the app itself or the push app that wakes the device, and turning Wi-Fi off.

### Fixed

- Ctrl+C in the terminal stops a running program also in the plain Android shell, where it did nothing. With text selected, Ctrl+C and Ctrl+X copy.

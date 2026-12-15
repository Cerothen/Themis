# Add a tablet or phone

The Android app works on Android 8 and later; most features want Android 11 or later. The web app shows, for every device, which features work on it and why others don't (device popup › Capabilities).

## 1. Get the app onto the device

- **Add a device** in the web app shows a QR code and a download link. The app downloaded from there already knows your server.
- The current release APK is also always at `https://<your server>/app` once an admin uploads it (Settings › Server › Tablet app), and on the [GitHub releases](https://github.com/Cerothen/themis/releases) page.

## 2. Choose how much control

| Choice | What it can do | Setup |
| --- | --- | --- |
| **Full** (recommended) | Blocks apps reliably, can't be removed by the child, silent updates, call blocking, DNS filter lockdown | The app becomes "Device Owner". No factory reset needed, but every account (Google, Samsung) must be removed from the device first; you can add them back afterwards |
| **Standard** | Sends the child out of blocked apps, screenshots and live view, web history | Turn on Accessibility, Usage access and Device admin when the app asks |
| **Light** | Reports only; it can't block | Usage access and notifications |

For **Full**, pick one way:

- **On the tablet (Android 11+):** the app walks you through turning on Wireless debugging and sets itself up. No computer needed.
- **From the web app:** Add a device › USB setup, in Chrome or Edge, with the tablet plugged in by USB.
- **By hand:** the app and web app both show copy-ready `adb` commands.

The step-by-step text for each path is the same in the app and the web app (it comes from `shared/guides/`).

## 3. Assign it

In the web app open the device (Devices › Open) and choose who uses it: one child by default, or "ask who is using it" for a shared tablet (each child taps their name, with an optional PIN).

## Admin mode on the device

Tap **Enter override PIN** in the app. The PIN is shown in the device popup on the web app (and can be rotated there). From admin mode you can pause restrictions, start a temporary window, allow call screening, and reconnect or remove the app.

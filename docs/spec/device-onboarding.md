# Device onboarding

## Two starting points

- **Generic APK** (downloaded from GitHub releases or the server): first launch asks for the server URL (or scans an enrollment QR), then asks which control type to set up and guides it.
- **Preconfigured APK** from the server's "Download app" page: the server URL, CA fingerprint, enrollment token, control type, child assignment and branding are already stamped in, so setup skips those questions.

## Control types offered

| Choice | Tier reached | Setup path |
| --- | --- | --- |
| Full (recommended) | Device Owner | Wireless ADB self-promotion, WebUSB wizard, or manual commands |
| Standard | Accessibility + Usage + Device Admin | In-app permission walk-through |
| Light | Usage + notifications | In-app permission walk-through |

How each type blocks: Device Owner suspends apps (the system shows its own "app paused" dialog). Standard sends the child home from a blocked app and opens a "Locked" screen with the reason and buttons to earn time or ask for more. Light cannot block; the tablet says so in its notification and status screen instead of claiming apps are locked.

If the tier drops (for example the child turns accessibility off), the tablet checks in at once; the server logs `device.tier_dropped` in the audit log, sends a `device.tier_dropped` event (a toast in the web app) and a Web Push to admins.

The device reports the tier it actually reached and its capability snapshot; the web UI's device popup shows each feature as supported, supported but not active in the current tier, or unsupported on this Android version.

## Device Owner preconditions (all paths)

- No accounts on the device (Google, Samsung, others). The guide lists the accounts found and how to remove them; they can be re-added afterwards.
- Only one user and no work profile.
- Xiaomi, Redmi and POCO: also enable "USB debugging (Security settings)".

## Path A: wireless ADB self-promotion (Android 11+)

1. Guide enables Developer options (tap Build number 7 times; screenshots per brand).
2. Turn on Wireless debugging (requires Wi-Fi), open "Pair device with pairing code".
3. Child-proof detail: the app posts a notification with a reply field so the 6-digit code can be typed while Settings stays open (split screen also supported).
4. The app finds the random pairing and connect ports with `NsdManager` (`_adb-tls-pairing._tcp`, `_adb-tls-connect._tcp`), keeping only adverts from its own IP addresses (other devices on the Wi-Fi advertise too), then pairs and connects using libadb-android with an RSA key and self-signed certificate kept in app storage.
5. In that ADB shell it runs:
   ```
   dpm set-device-owner <pkg>/<receiver>
   settings put secure enabled_accessibility_services <pkg>/<a11y-service>
   settings put secure accessibility_enabled 1
   appops set <pkg> GET_USAGE_STATS allow
   pm grant <pkg> android.permission.WRITE_SECURE_SETTINGS   # best effort; OEMs may refuse
   ```
6. Verifies each step (the `pm grant` is optional), turns Wireless debugging off (`settings put global adb_wifi_enabled 0`), and tells the user to re-add accounts.

## Path B: WebUSB wizard (web UI, Chromium browsers including Chrome on Android)

Uses Tango ADB over WebUSB ("Add a device" > "Full control over USB"). Connect, approve the USB debugging prompt on the tablet, then the wizard checks preconditions (accounts from `dumpsys account`, extra users from `pm list users`, whether the app is installed or already owner), installs the stamped APK from the server or an APK file chosen on the computer, runs the same commands as Path A, verifies with `dumpsys device_policy` and opens the app. Works on Android 8 and newer. If a desktop `adb` server holds the device, the wizard says to run `adb kill-server`. Not available in Firefox or Safari.

## Path C: manual commands

The web UI's "Add a device" page and the tablet's admin mode show the same commands, both read from `shared/guides/device-owner.json`, with commands filled in for that device and a copy button on each. Works on any Android version from 8.0.

## Shared guide source

Guide steps, brand screenshots and command templates live in `shared/guides/` (Markdown with front matter plus template variables such as `{{package}}`, `{{receiver}}`, `{{apkUrl}}`). The server renders them for the web UI and bundles them into the APK, so the two never drift.

## Preconfigured APKs

Default method: the server writes a config block into the release APK's signing block (the area v2/v3 signatures don't cover, as Walle and VasDolly do for channel IDs). It must update the signing block size fields and the end-of-central-directory offset. No re-signing and no Android SDK needed. Tested by installing stamped APKs on real Android 11 to 15 devices.

Optional: a build sidecar container (JDK, Android SDK, Gradle) for custom app name, icon or package ID, signed with the user's own key. Changing the package or key later means Device Owner must be removed first; the console warns about this.

## Updates

An admin uploads the signed release APK under Settings › Server › Tablet app (or places it at `apk/release.apk` in the data directory). The server reads its package and versionCode and refuses a different package ID. Tablets check `GET /app/latest` at every check-in and when the server sends `app.updated`, and "Update app" on the device window's Status tab (`update_app` command) checks at once. A newer versionCode is downloaded, its SHA-256 checked, and installed with a PackageInstaller session; a manifest-registered result receiver handles the answer and the `MY_PACKAGE_REPLACED` receiver restarts the service. Device Owner installs silently. Other tiers get an "An update is ready" notification the child taps; each version is offered once unless the parent asks again. Android refuses an update signed with a different key, so debug builds can only update to debug builds.

## Offboarding

Android refuses to uninstall an active device admin, and a plain app needs the user to confirm its own uninstall. The `offboard` command therefore: acknowledges first (the server then deletes the device), lifts every restriction, clears Device Owner and admin, wipes local state, and then, if `WRITE_SECURE_SETTINGS` was granted at setup and an adb key exists, turns on wireless debugging and runs `pm uninstall` over its own adb connection. Android forgets adb keys unused for 7 days by default, so this often falls back to the system uninstall prompt (one tap, shown as a notification). `wipe` is a factory reset (`wipeDevice` on Android 14+, `wipeData` before), always unattended, Device Owner or device admin with the wipe-data policy.

## Screen lock PIN or password

Device Owner only (`device.screen_lock_password`). The app registers a random reset token with `setResetPasswordToken` as soon as it is Device Owner (at start and every check-in) and keeps it in its private storage. An admin's `set_lock_password` command (`{"password": "..."}`; empty removes the lock) calls `resetPasswordWithToken`. When the tablet already had a screen lock before the token was registered, Android activates the token only after the next unlock with that lock, so the first attempt can fail with that reason. Patterns can be replaced or removed, not set. The server never shows the password back and replaces it with `{"remove": bool}` once the tablet answers.

## Screen capture below Android 11

Screenshots and live view use the accessibility service's `takeScreenshot` on Android 11+. Otherwise (Android 9 and 10, or accessibility off) the app falls back to MediaProjection (`ScreenProjection`): a transparent activity asks for the projection (a notification offers the same if Android refuses to open it from the background), a `mediaProjection` foreground service mirrors the screen into an `ImageReader`, and capture stops after each screenshot or live session. Android asks the child each time unless setup ran the optional guide command `appops set <package> PROJECT_MEDIA allow` (ADB only; Device Owner can't grant it).

## Sync and status (admin menu)

After the override PIN, **Sync and status** shows: server, device id, live connection, last check-in and rules revision; each step of the last sync (check-in, commands, rules, custom games, profile pictures, uploads, installed apps, location, wake-up, update check) with its error if it failed; each custom game download (ready, downloading, failed with the reason); what is waiting to upload; the policy in force (child, pause, temporary window, current window, time left, lock reason, bank, app lists, call rules, earning, network); and the capability list. Buttons: **Sync now** and **Restart the agent**. The status is kept in memory only.

## Everything else in the same run

The command list in `shared/guides/device-owner.json` also turns on, as optional steps, everything a device owner can't grant itself or that would otherwise need a tap: battery optimisation off (`dumpsys deviceidle whitelist +pkg`), VPN without the consent dialog (`appops set pkg ACTIVATE_VPN allow`), the call-screening and call-redirection roles (`cmd role add-role-holder`, Android 10+), and the notification, location, call-log, phone and contacts permissions (`pm grant`). Optional steps that a device, Android version or brand refuses are skipped and listed at the end ("not turned on here"); the app's Admin mode keeps a button for each. On a tablet that is already device owner, Admin mode shows **Finish setup** with what is still off and runs the same list without the device-owner step (Wireless debugging or copy-ready commands), and the web USB wizard offers **Turn on everything else**.

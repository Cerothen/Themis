# Device onboarding

The first setup of a new server ([web-ui.md](web-ui.md#first-setup)) shows the same ways to add a device as Devices › Add device, after getting the apps.

## Two starting points

- **Generic APK** (from the server's public `/app` page; the ones in GitHub releases are unsigned and only for uploading): first launch scans the enrolment QR code or takes the ticket typed in, then asks which control type to set up and guides it.
- **Preconfigured APK** from Devices › Add device: the ticket (server, single-use token, authority fingerprint; see [auth.md](auth.md)) is already stamped in, so setup skips those questions.

## Control types offered

| Choice | Tier reached | Setup path |
| --- | --- | --- |
| Full (recommended) | Device Owner | Wireless ADB self-promotion, WebUSB wizard, or manual commands |
| Standard | Accessibility + Usage + Device Admin | In-app permission walk-through |
| Light | Usage + notifications | In-app permission walk-through |

How each type blocks: Device Owner suspends apps (the system shows its own "app paused" dialog). Standard sends the child home from a blocked app and opens a "Locked" screen with the reason and buttons to earn time or ask for more. Light cannot block; the app says so in its notification and status screen instead of claiming apps are locked.

If the tier drops (for example the child turns accessibility off), the device checks in at once and parents get the `device.tier_drop` notification. Android sometimes leaves the service switched on without running it, for example after an update. With `WRITE_SECURE_SETTINGS` the app then switches it off and on again: after a minute, and at once when a guardian starts live control. A service that a person switched off stays off.

The device reports the tier it actually reached and its capability snapshot; the web UI shows each feature as supported, supported but not active in the current tier, or unsupported on this Android version.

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

Uses Tango ADB over WebUSB (Add device › USB). Connect, approve the USB debugging prompt on the device, then the wizard checks preconditions (accounts from `dumpsys account`, extra users from `pm list users`, whether the app is installed or already owner), installs the stamped APK from the server or an APK file chosen on the computer, runs the same commands as Path A, verifies with `dumpsys device_policy` and opens the app. Works on Android 8 and newer.

On Android 11 and later the wizard then pairs the app with the device's own wireless debugging, which otherwise only Path A does (`pairing` in the shared guide). adb's shell may call `IAdbManager`: it trusts every access point of the connected Wi-Fi that is in reach, opens a pairing like the one for a QR code with a random password, and hands that to the app with a broadcast that only a holder of `DUMP` can send (`CablePairing`). The app pairs, proves it with a connection and answers in the broadcast's result; then wireless debugging goes off again. Without Wi-Fi this is skipped with a hint, and **Turn on everything else** does it later. If a desktop `adb` server holds the device, the wizard says to run `adb kill-server`. Not available in Firefox or Safari.

## Path C: manual commands

Add device › Commands and the app's admin pages show the same commands, both read from `shared/guides/device-owner.json`, with commands filled in for that device and a copy button on each. Works on any Android version from 8.0.

## Shared guide source

Guide steps, brand screenshots and command templates live in `shared/guides/` (Markdown with front matter plus template variables such as `{{package}}`, `{{receiver}}`, `{{apkUrl}}`). The server renders them for the web UI and bundles them into the APK, so the two never drift.

## Preconfigured APKs

Default method: the server writes a config block into the release APK's signing block (the area v2/v3 signatures don't cover, as Walle and VasDolly do for channel IDs). It must update the signing block size fields and the end-of-central-directory offset. No Android SDK needed. Tested by installing stamped APKs on real Android 11 to 15 devices.

Optional: a build sidecar container (JDK, Android SDK, Gradle) for custom app name, icon or package ID, signed as below.

## The app's name

From 2027 Google ties the name (package) of an Android app to one developer and one signing key. Servers with keys of their own can't share a name, so each has one of its own (`internal/appid`):

- On its first start a server makes a UUID, kept in `<dataDir>/signing/app-id.json` and part of backups. The app is called `<branding.appPrefix>.uid<UUID, lower case, no dashes>`, by default `app.themis.uid…`.
- Every uploaded Android app gets that name before it is signed, and so do packages stored earlier (`apkstamp.Rename`). It changes what Android derives from the name: the package itself, the app's own permissions, its providers' authorities, and the name in the resource table. Class names stay, so the components of `shared/guides/device-owner.json` are the same everywhere. An upload that can't be a device administrator is refused.
- `GET /app-id` returns the name and the certificate's fingerprint, which is what somebody with a Google developer account needs to register the app. Without that, devices install it over USB, over their own wireless debugging, or after Google's "advanced flow".
- `POST /app-id` makes a new UUID or goes back to an earlier one. To Android and Google that is another app, so it takes the current UUID typed by hand (the web app refuses pasting, the server compares) and a fresh proof of who asks ([auth.md](auth.md)).
- Devices report their app's name (`packageName` at check-in) and keep it for as long as the app stays installed. After a change they get updates under their old name (`agents.ForDevice` makes that copy when it is first asked for). A name this server never gave, such as that of an app from a store, gets no updates from here.

**Setting a device up again under its own record.** An app under another name is a new app, and Android lets only one be the device owner. So: `offboard` with `keepRecord` lets go of the app, but the device stays on the server with its settings, PIN and history (`releasedAt`); its certificate is revoked, its user accounts go and leave it their history. `POST /enrollments` with `deviceId` then makes a ticket that gives the new app this record. That also works without letting go first, when the old app is offline or gone. The USB setup of the web app does all of it: it checks accounts and users, lets go, removes the old app, installs the new one and runs the usual setup.

## Updates

A parent with `agents.manage` uploads the release APK in Settings › Agents. The server reads its versionCode, gives it its own name (above), and signs it with its own key (below), whatever name and signature it had. The default package is what `/app` serves and what devices update to; they check `GET /app/latest` at every check-in and on the `update_app` command. A newer versionCode is downloaded, its SHA-256 checked, and installed with a PackageInstaller session. Device Owner installs silently. Other tiers get an "An update is ready" notification to tap; each version is offered once unless a parent asks again. Android refuses an update signed with a key it doesn't trust for this app; the device compares the certificates with the `signers` of `GET /app/latest` first and says so.

**When Android refuses or wants a tap** (`Updater.kt`, `AppInstaller.kt`), the app tries other ways by itself, for its own updates and for apps parents upload:

1. A PackageInstaller session, as above.
2. Root, where the app was given it (`Root.kt`): `pm install` through `su`. A parent gives it once, in the USB setup or on the app's admin pages; the app never asks anywhere else. If root is refused once after that, for example because it was only allowed for ten minutes, the app stops using it until a parent gives it again, so nobody is ever asked to approve an update.
3. The device's own wireless debugging (Android 11 and later, trusted at setup, in a Wi-Fi it is allowed in): `pm install` over the connection of `LocalAdb`. Google exempts installs over ADB from its developer check.

The file is streamed into `pm`, so nothing is left behind when Android ends the app to replace it. What didn't work is remembered per version and tried again once a day, or every three hours when only the right Wi-Fi was missing, not at every check-in, and reported as `updateProblem`: the reason, and why wireless debugging didn't help. The server shows it with the device and sends `device.update_blocked` once.

**A second app of this kind** on a device, such as another server's, works against the first. The device owner finds it by its administrator receiver, suspends and hides it, and reports it (`otherAgents`, `device.other_agent`). Where Android refuses that, parents are asked to remove it.

### Signing

This is a self-hosted home app, so nobody needs to buy a certificate. One key signs every app the server hands out:

- Apps in GitHub releases are unsigned, so that people get them from their own server, signed by a key nobody else has. The release notes end by saying so.
- The server makes the key on first use (RSA 3072, self-signed for 30 years, `internal/signing`). It is sealed in `<dataDir>/signing/key` and part of backups.
- A parent can provide their own instead in Settings › Agents (`PUT /signing-key`): a PKCS #12 keystore with one key, or PEM. `POST /signing-key/new` goes back to a server-made key.
- Android packages are signed at upload with APK Signature Scheme v2 (`internal/apkstamp`, checked against Google's `apksigner`); every Android the app supports accepts it.
- Keys that were replaced stay in the sealed file. Android 9 and later let an old key vouch for a new one (APK Signature Scheme v3, proof of rotation), so packages carry the whole chain and devices accept a new key with their next update. Android 8 doesn't know that and checks the v2 signature, which is always by the server's first key. An old key can't take the app back, but it goes on vouching: if one leaked, set the devices up again under a new name.
- The Windows program gets an Authenticode signature (`internal/exestamp`, SHA-256, no timestamp). Its version is read from the file, and its enrolment settings sit before the signature, so they are covered by it. See [platforms.md](platforms.md#windows).
- After a change of key all stored packages are signed again, also at the next start if that was cut short. Devices report the certificate of their installed app (`signedBy` at check-in). The web app counts those that accept the current key; the others have to be set up again.

## User accounts on a device

A tablet can have several Android users, a guest and restricted users. Android gives every one of them its own copy of the app with its own storage, and a device owner in the main user controls the others only through the copy that runs there.

- **Order.** Android accepts a device owner only while the main user is alone. So Themis is set up first, and creates the other users itself (`create_user`, from the device window's **Users**). The device owner setting that blocks adding users stays on for everyone else.
- **A created user** (`createAndManageUser`) starts with Themis as its profile owner. The main copy asks the server for a ticket (`POST /api/device/v1/users/ticket`), hands it over in the admin extras, and the new copy enrols by itself, as a job that Android runs again until the server answers. Android delivers the extras once and mostly before the new user is unlocked, so the receiver is direct boot aware and keeps them in device protected storage. A user that stays "Not opened yet" in the web app has to be removed and added again. When both users can be reached over the app's own ADB connection, it also gets usage access and accessibility; otherwise its home page asks for them.
- **On the server** the copy is a `device` of its own with `parent_id` and `user_key` (Android's serial number of the user, never used twice). To parents both are one device. Lists, the dashboard, device counts and silence warnings leave the copy out, and the dashboard shows what the account in use says. It has the policies, PIN, children and sign-in of its parent. A WireGuard tunnel runs in the main user only.
- **Nobody chooses a user in the web app.** Parents send everything to the device, and the server picks the copy (`target` in `api/v1/devices.go`):
  - *all of them:* syncing, pausing, messages, blocking or removing an app, and stopping a ring or a live view. A pause carries its end, so an account opened later doesn't start one of its own;
  - *the main one*, which goes on working while another user is on the screen: adding, removing and switching users, updates, the terminal, stop managing, erase;
  - *the one on the screen:* everything else, such as screenshots, live view, files, installs, locating, locking.

  Reading works the same way: status, apps, logs and the live picture are those of the user on the screen; commands, screenshots, transfers and places are those of all. If the user on the screen can't do something that the main one could (files or remote control not allowed there), the server answers 409 `switch_user`, and the web app says so and offers to switch. The copies report which is on the screen (`away` in `PUT /now`); with the screen off it is the one that was last. The main copy keeps its connection while the screen is on in another user, so that it is reached at once.
- **At the device** a parent has the same choices in every user. What only the main user's copy can do (update, stop managing, erase, allow the permissions of this user over Wireless debugging) is asked of it with `bindDeviceAdminServiceAsUser`, which Android allows only between a device owner and the owners of the users it made (`MainUser.kt`). The device PIN opens Android's own settings for 10 minutes or until the screen goes off, also when the rules block them.
- **Reported** at each check-in: every user with its key, name, kind (`main`, `user`, `guest`, `restricted`) and whether Themis controls it. Android tells the main copy only that a user exists that Themis didn't make (Android 9 or newer), not its name or kind, so that one is reported as a nameless `user`.
- **Removed on the device.** Android 9 and newer tells the main copy at once, which then checks in; every other check-in compares the list too, so a missed signal is made up for within one interval. The server takes a user that was reported before, or enrolled more than an hour ago, and is missing from the list as gone: it revokes the certificate of its copy, deletes that device with its waiting commands, and writes `device.user_removed` to the activity log. App use, sites, calls, game rounds, screenshots and places move to the main device, so reports stay complete; time that was used stays used.
- **Who uses it.** A parent can link a child to each user. Without a link the user does what the device does: it starts with the device's default child or asks who is using it, with the rules for "nobody signed in" until it knows. Another child can always sign in, also when the device or the user has a default child, on guests and restricted users too. The choice lasts until the screen locks.
- **App list.** Each user can be linked to one software group. Then only the apps in it open in that user, whichever child uses it, and the child's own rules apply on top. Core system apps, the keyboard, the dialer for emergencies, settings that Android needs and Themis itself always work.
- **What only the main user can set:** Bluetooth, Wi-Fi, factory reset, safe mode and everything else that belongs to the whole device. Those come from the rules in the main user.
- **Users Themis didn't create** (a guest someone added while it was allowed) are reported, but can't be controlled. Block adding users to avoid them.
- **Updates:** the main copy installs them for all users.

## Leaving

Android refuses to uninstall an active device admin, and a plain app needs a person to confirm its own uninstall. "Stop managing" (`offboard`, or the button in the app's admin pages) therefore: acknowledges first (the server then deletes the device and revokes its certificate), lifts every restriction, gives the device its own home screen back, clears Device Owner and admin, wipes local state, and then, if `WRITE_SECURE_SETTINGS` was granted at setup and an adb key exists, turns on wireless debugging and runs `pm uninstall` over its own adb connection. Android forgets adb keys unused for 7 days by default. Setup switches that off (`settings put global adb_allowed_connection_time 0`), the app does the same on devices set up before (`SelfHelp`), and leaving puts Android's own limit back. It holds for paired computers too. Without a pairing or the Wi-Fi it falls back to the system uninstall prompt (one tap, shown as a notification).

`wipe` is a factory reset (`wipeDevice` on Android 14+, `wipeData` before), always unattended, Device Owner or device admin with the wipe-data policy.

**Force delete** removes the device from the server without telling it. If it turns up again with a valid certificate it waits for approval to reconnect. For a server that is gone for good, see anti-lockout in [rules-and-time.md](rules-and-time.md).

## Finding problems on a device

The app writes what it does to a log of up to 1 MB on the device: every blocking decision, check-in, command, call decision, VPN change, screen and power event, setup step and crash, why Android ended the app before, and a snapshot of everything that keeps it alive (battery exemption, standby bucket, permissions). It never holds PINs, passwords, tokens or phone numbers. Read it in the device window's **Logs** tab (live, with scroll-back, filter, copy and download) or in the app's admin pages (**App log**). A lost connection takes one line, so that days offline don't push out the rest. Names in stack traces are readable because R8 doesn't rename (`-dontobfuscate`). Windows keeps the same in `agent.log`, 5 MB and the 5 MB before, and sends its last 5000 lines.

`agents/android/e2e/emulator.py` (`make test-emulator`) runs the app on an Android emulator against a real server: setup with the guide's own commands, blocking, time limits, lockdowns, DNS filter, a stand-in push app, calls, live view, files, logs, a killed process, deep sleep, a lost server, a second user, a restart, offboarding, and the level without Device Owner. It works without hardware acceleration, slowly.

## Screen lock PIN or password

Device Owner only (`device.screen_lock_password`). The app registers a random reset token with `setResetPasswordToken` as soon as it is Device Owner (at start and every check-in) and keeps it in its private storage. An admin's `set_lock_password` command (`{"password": "..."}`; empty removes the lock) calls `resetPasswordWithToken`. When the device already had a screen lock before the token was registered, Android activates the token only after the next unlock with that lock, so the first attempt can fail with that reason. Patterns can be replaced or removed, not set. The server never shows the password back and replaces it with `{"remove": bool}` once the device answers.

## Screen capture

A screenshot uses the accessibility service's `takeScreenshot` on Android 11+. Android limits that to about one a second on Android 11 and three later, so a live view uses MediaProjection (`ScreenProjection`) where it is allowed without a question: setup ran the optional guide command `appops set <package> PROJECT_MEDIA allow` (ADB only; Device Owner can't grant it), or the app gave itself that right over its own wireless debugging (`SelfHelp`). A `mediaProjection` foreground service then mirrors the screen into an `ImageReader` at the size being sent, up to 15 times a second and only when something changed. If the projection fails or is stopped, the live view goes on with the accessibility service. From Android 15 on a projection blacks out windows with a password field; while one is in front, the accessibility service takes the pictures. Android 9 and 10, or a device without the accessibility service, have only MediaProjection, and without that right Android asks the child each time (a notification offers the same if Android refuses to open the question from the background).

A live view (`LiveShare`; on Windows `core/live.go`) sends one picture while it takes the next. The size follows the connection (`LivePace`). A screen that stays the same is sent every 3 seconds. Control turns the screen on, with a lock screen without a PIN dismissed, and keeps it on by a wake lock that every picture renews: it ends with the control, or about half a minute after the last picture that reached the server, as does the live view. On Windows each picture taken while in control counts as somebody using the computer. Watching alone leaves the screen as it is; while it is off, Android takes no pictures and only repeats the last one, and a live view that never had one ends after half a minute. Input is played in order, each gesture after the one before has ended, because Android cuts off a gesture when another begins.

**Sound** (off until a parent switches it on) is what the device plays, never the microphone. Android (`ScreenSound`) records it with an `AudioPlaybackCaptureConfiguration` from the same MediaProjection as the pictures, so from Android 10 on and not while the accessibility service is all there is. Android wants `RECORD_AUDIO` for that: a device owner grants it to itself the first time sound is switched on, elsewhere the guide's optional command, `SelfHelp` or a tap in the admin pages does. Only media, game and unmarked sound can be recorded; apps can refuse, as those for Android 9 and older do by default. On Windows (`win/sound_windows.go`) the helper listens to the default speakers (WASAPI loopback), follows a change of speakers, and stops 3 seconds after the service last asked. Both send one channel at 24 kHz without compression, about 0.4 Mbit/s, and leave out what a slow connection can't carry. `screen.live_sound` says whether a device can and why not. The permanent notice says that sound is shared.

## Admin pages in the app

"Admin" at the top left asks for the override PIN, then shows the server and its fingerprint, the control level, the last sync step by step with any error, custom game downloads, what is waiting to upload, and the rules in force. Buttons: sync now, pause, temporary window, permissions still missing, stop managing. The sync status is kept in memory only.

## Everything else in the same run

The command list in `shared/guides/device-owner.json` also turns on, as optional steps, everything a device owner can't grant itself or that would otherwise need a tap: battery optimisation off (`dumpsys deviceidle whitelist +pkg`), VPN without the consent dialog (`appops set pkg ACTIVATE_VPN allow`), the call-screening and call-redirection roles (`cmd role add-role-holder`, Android 10+), all files access (`appops set pkg MANAGE_EXTERNAL_STORAGE allow`, Android 11+), and the notification, location, call-log, phone and contacts permissions (`pm grant`). Optional steps that a device, Android version or brand refuses are skipped and listed at the end ("not turned on here"); the app's Admin mode keeps a button for each. On a device that already has full control, Admin mode shows **Finish setup** with what is still off and runs the same list without the device-owner step (Wireless debugging or copy-ready commands), and the web USB wizard offers **Turn on everything else**.

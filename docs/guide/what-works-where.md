<!-- Made from shared/capabilities/capabilities.yaml by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->

# What works where

Which features a device has depends on its system, its version and how much control you gave the app. The web app shows the same as badges beside settings and in the device window under **Status**, **What this device can do**.

## Levels of control on Android

Each level can do everything the ones above it can. How to reach them is in [Add a device](add-a-device.md#2-choose-how-much-control).

| Level | What it adds | How it is given |
| --- | --- | --- |
| Notify | App installed with notifications only. Reminders the child can ignore. | Install the app and allow notifications. |
| Usage | Reads screen-on time, time per app and the foreground app. | Usage Access toggle in Settings. |
| Accessibility | Sees window changes instantly, can cover blocked apps, read browser address bars and take screenshots. | Accessibility service and Display over other apps. Android 13+ sideloads also need "Allow restricted settings" unless installed over ADB. |
| Device Admin | Can lock the screen and makes the app need deactivation before it can be uninstalled. | Device admin activation in Settings. |
| Device Owner | Full management. Suspend apps, silent installs, user and account restrictions, kiosk mode. | adb shell dpm set-device-owner with no accounts on the device (self-promotion over wireless ADB, WebUSB wizard or manual), or QR provisioning after a factory reset. |

The column **Android** names the lowest level and version that has a feature. A second entry is a better way that a higher level brings. iPhone and iPad follow what is planned in an app that was never tried on a device ([iPhone and iPad](ios.md)); macOS has no app yet, so its column shows what is planned.

## Usage and history

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Screen-on time | Usage, Android 8+ | Yes | In part | Yes | iPhone and iPad: Counted by the marks Screen Time reports, to the minute or five; reaches the server when the app next runs. Windows: Session lock, unlock and idle time. |
| "My time today" screen for the child | Notify, Android 8+ | Yes | Yes | Yes | iPhone and iPad: The app's own page. Windows: The app's window. |
| Time in each app | Usage, Android 8+ | Yes | No | Yes | iPhone and iPad: Apple does not let apps read it outside the EU. Windows: The program in front. |
| Live view of the running app | Usage, Android 8+; Accessibility, Android 8+ | Yes | No | Yes | Usage: Seconds of delay. Accessibility: Instant. |
| Websites visited (supported browsers) | Accessibility, Android 8+ | In part | No | In part | Chrome, Firefox, Samsung Internet, Edge, Brave. Needs per-browser view IDs that can change between browser versions; incognito tabs are read too. Shows what the address bar shows (some browsers show only the site). Windows: Read from the address bar of Chrome, Edge, Firefox, Brave, Opera and Vivaldi; private windows can be blocked. |
| Domains contacted by every app | Notify, Android 8+; Device Owner, Android 8+ | In part | No | In part | Notify: User consents once; the child can turn the VPN off. Device Owner: Cannot be turned off. Windows: While the DNS filter is on. |

## Blocking and limits

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Block an app or app group | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes | Accessibility: Brief flash of the blocked app is possible. Device Owner: Tamper-proof; suspended apps are greyed out on the launcher. iPhone and iPad: Screen Time shields for the apps a parent picks on the device for each group; up to 50 apps also by bundle ID. Windows: The service closes blocked programs as they start. |
| Time limits per app group and whole device | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes | iPhone and iPad: Works for four days ahead without the app running; changes arrive when the app next runs. Windows: A full-screen page covers the screen when time is up; programs keep running behind it. |
| Bar that counts the last minutes down | Accessibility, Android 8+ | In part | No | Yes | Also with full control it needs the accessibility service, which setup switches on. iPhone and iPad: Apple lets no app draw over others. The notifications at 10, 5 and 1 minutes stay. Windows: On top of windows and borderless games; a game in exclusive full screen covers it. |
| Suspend programs behind the full-screen page | No | In part | No | No | iPhone and iPad: Shielded apps are in the background, where the system suspends them itself. Windows: A program that refuses, such as a game with an anti-cheat driver, loses its internet access instead. Parts of Windows aren't suspended. |
| Always-allowed apps | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes | iPhone and iPad: The apps a parent picked for the group on the device. |
| Always-blocked apps | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes | Accessibility: Essential apps (launcher, dialer, this app) are never blocked. A rules pause lifts it. iPhone and iPad: The picked apps, and up to 50 by bundle ID. |
| Daily time limit per app or app group | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes | iPhone and iPad: For the apps a parent picked for the group on the device. |
| Holidays and exception days | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes |  |
| Add or take away minutes | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | Yes | Yes | iPhone and iPad: Arrives when the app next runs. |
| Chores for bonus minutes | Notify, Android 8+ | Yes | Yes | Yes |  |
| Lock the screen now | Device Admin, Android 8+ | Yes | No | Yes | Windows: LockWorkStation in the child's session. |
| Disable status bar and Quick Settings during No access | Device Owner, Android 8+ | No | No | No |  |
| Kiosk (single-app or allowlisted apps) | Device Owner, Android 8+; Device Owner, Android 9+ | No | No | No | Device Owner: The home screen set to locked down. On Android 8 it also hides Home, recent apps and notifications. Device Owner: Choose which system UI stays visible in kiosk. iPhone and iPad: Guided Access can be turned on by hand. |
| Turn the screen off when nobody touches it, also in games | Accessibility, Android 8+ | In part | No | No | Without device admin from Android 9 on. iPhone and iPad: Apple tells no app about touches in others. Windows: Knows as games what Windows' Game Bar knows. Other programs that keep the screen on count as videos. |

## Home screen

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Be the home screen, so that no other can be chosen | Accessibility, Android 8+; Device Owner, Android 8+ | No | No | No | Accessibility: Chosen once by hand on the device. The other home screen can be seen for a moment. Device Owner: Set without a question on the device. The device's own home screen comes back when this app's fails 3 times in 5 minutes. iPhone and iPad: Apps that aren't allowed are hidden from the iPhone's own home screen instead. |
| Home screen with only the allowed apps, the time left and a call button | Notify, Android 8+ | No | No | No | Calls only on devices that can make them. |
| Hand over to another home screen while the rules are paused | Accessibility, Android 8+; Device Owner, Android 8+ | No | No | No | Accessibility: This app's home screen can be seen for a moment. |

## Screen viewing

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| On-demand screenshot | Notify, Android 8+; Accessibility, Android 11+ | Yes | No | In part | Notify: Asks the child each time unless setup ran `appops set <package> PROJECT_MEDIA allow`. Shows a cast icon while capturing. Accessibility: Rate limited by the system. The child sees a notification. |
| Live screen sharing | Notify, Android 8+; Accessibility, Android 11+ | Yes | No | In part | Notify: Up to about 15 pictures a second. Consent prompt on the tablet for each session, Device Owner included, unless setup ran `appops set <package> PROJECT_MEDIA allow`. Shows a cast icon. Accessibility: No prompt, about 3 pictures a second (1 on Android 11). Used when MediaProjection isn't allowed or stops. |
| Sound in the live view | Notify, Android 10+ | Yes | No | In part | Only what apps play, never the microphone, although Android asks for the microphone permission. Works only while MediaProjection takes the pictures. Apps can keep their sound to themselves, and calls and alarms are left out. Windows: Everything the computer plays, except protected content. |
| Remote control during live view (tap, swipe, scroll, type, special keys) | Accessibility, Android 8+ | Yes | No | In part | Unattended, no prompt; only while a guardian is connected with "View only" switched off (needs the devices.control permission). The child sees a notice the whole time. Without the accessibility service the session is view only. Before Android 13 typing works in text fields only, with few special keys. iPhone and iPad: Not possible for third-party apps. Windows: Any key combination, Ctrl+Alt+Del included, and the protected screens for security and administrator questions. |
| Pause the rules while controlling the screen | Accessibility, Android 8+ | Yes | No | In part | Ends with the control. The device brings the rules back itself, also without the server or after a restart. iPhone and iPad: The screen can't be controlled. |

## App management

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Installed apps list | Notify, Android 8+ | Yes | No | Yes | iPhone and iPad: iOS tells no app what is installed. Windows: Installed programs and Store packages. |
| Uninstall an app remotely | Notify, Android 8+; Device Owner, Android 8+ | In part | No | In part | Notify: Child must confirm. Device Owner: Silent. Windows: Store apps, and programs that can be removed without questions. |
| Install an app remotely | Notify, Android 8+; Device Owner, Android 8+ | Yes | In part | In part | Notify: Child must confirm a file. An app of Google Play installs by itself where the accessibility service is on and the screen is unlocked; else the child taps Install. Device Owner: Files are silent. Google Play as on the other tiers, because only the store may install from the store. iPhone and iPad: A notification opens the page in the App Store. Only a person can install there. Windows: .msi and .msix files, and .exe files whose maker offers a silent install. |
| Keep the apps of software groups installed | Notify, Android 8+; Device Owner, Android 8+ | Yes | In part | In part | Notify: The server sends the installs. The child confirms each file, and an app of Google Play as for a remote install. Device Owner: Files are silent. Google Play as on the other tiers. iPhone and iPad: One notification for each app. iOS tells no app what is installed. Windows: From uploaded files, winget and Chocolatey. |
| Back up an app to the server | Notify, Android 8+ | No | No | No | The installer with all parts the device has, not the app's data. iPhone and iPad: iOS lets no app read another one. Windows: Windows keeps no complete installer of its programs. |
| Package managers (winget, Chocolatey, UniGetUI) | No | Yes | No | In part | Windows: Lists, searches, installs, updates and removes. A missing manager is set up with one click. |
| Update the Themis app from the server | Notify, Android 8+; Notify, Android 11+; Device Owner, Android 8+ | Yes | No | Yes | Notify: Somebody must tap Update, unless one of the ways below works. Notify: Only when a parent gave the app root during setup. Notify: Once wireless debugging was trusted during setup. Needs Wi-Fi. Google's developer check doesn't apply. Device Owner: Silent. The package ID must stay the same, and the signing key too or a new one that the old one vouches for (Android 9+). When Android refuses it, the ways above are tried. iPhone and iPad: Through the App Store or TestFlight, or by hand. Windows: Service updates itself. |
| Custom earning games from uploaded packages | Notify, Android 8+ | Yes | Yes | Yes | iPhone and iPad: In a web view inside the app. Windows: Needs the WebView2 runtime, which Windows 11 has and Windows 10 gets with Edge. |
| App install requests | Device Owner, Android 8+ | In part | No | No | Windows: Asked from the page that says a program is blocked. |

## Device restrictions

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Set the screen timeout | Device Owner, Android 9+ | Yes | No | No | iPhone and iPad: Only a management server (MDM) can set it. Windows: Power plan, on mains and on battery. Set again within a minute when somebody changes it. |
| The app's log | Notify, Android 8+ | Yes | In part | Yes | The last days, on the device and in the web app. iPhone and iPad: Sent only while the app is open. |
| Terminal | Notify, Android 8+; Notify, Android 11+ | Yes | No | Yes | Notify: Only what the app itself may do. Notify: As much as adb shell, once wireless debugging was trusted during setup. Needs Wi-Fi. While the rules block USB debugging it takes Elevate in the terminal. Notify: As root, where a parent gave the app root during setup. Windows: PowerShell as the system, from Windows 10 1809 on. |
| Wake a sleeping tablet for a command | Notify, Android 8+ | In part | No | Yes | Rules never suspend a UnifiedPush app in use or cut it off; with Device Owner the child can't uninstall it. iPhone and iPad: The system decides when the app may run in the background, often a few times a day. Windows: A live connection while the computer is awake; a sleeping computer isn't woken. |
| Ring a missing tablet | Notify, Android 8+ | Yes | In part | Yes | iPhone and iPad: Only while the app is open. |
| Last known location | Notify, Android 8+ | No | No | In part | iPhone and iPad: Find My does this. |
| Limit how loud speakers and headphones get | Notify, Android 8+ | In part | No | Yes | Turned down right after it goes over the limit, in the device's own volume steps. A share of full volume, not decibels. iPhone and iPad: No app may change the volume. Screen Time has a limit for headphones. Windows: Holds for every sound. Some computers report headphones in the audio jack as speakers; then the limit for speakers holds. |
| Messages from a guardian | Notify, Android 8+ | Yes | In part | Yes | iPhone and iPad: Arrive when the app next runs. |
| Profile pictures on the child picker | Notify, Android 8+ | Yes | Yes | Yes |  |
| Set, change or remove the screen lock PIN or password | Device Owner, Android 8+ | In part | No | No | When the tablet already has a screen lock, Android activates the reset token only after the next unlock with it. Patterns can be replaced or removed, not set. Windows: Local account password reset by the agent service. |
| Block adding or removing accounts | Device Owner, Android 8+ | In part | No | In part | Windows: A standard account can't add Windows accounts. |
| Block adding users | Device Owner, Android 8+ | In part | No | In part | Windows: Standard accounts cannot add users. |
| Create, remove and switch users | Device Owner, Android 8+ | Yes | No | In part | Windows: Local standard accounts; Windows has no way to switch to one from outside. |
| An app list for each user of the device | Device Owner, Android 8+; Accessibility, Android 8+ | Yes | No | In part | Device Owner: The app runs in every user it created. Core system apps always work. Windows: The service closes every other program in that account; Windows itself always works. |
| Block safe mode | Device Owner, Android 8+ | No | No | No |  |
| Block factory reset from Settings | Device Owner, Android 8+ | In part | No | In part | Reset from the recovery menu cannot be blocked. Windows: Reset needs an admin account. |
| Force automatic time and time zone | Device Owner, Android 9+; Device Owner, Android 11+ | Yes | Yes | Yes | iPhone and iPad: Screen Time keeps the clock automatic. Windows: A standard account can't change the clock, but it can change the time zone. |
| Block installing from unknown sources | Device Owner, Android 8+ | No | No | No |  |
| Block USB debugging | Device Owner, Android 9+ | No | No | No | Lifted while the rules are paused, while the app uses the device's own adb (an elevated terminal) and before offboarding. |

## Connectivity

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Block airplane mode | Device Owner, Android 9+ | No | No | No |  |
| Block Wi-Fi changes | Device Owner, Android 8+ | No | No | No | Windows: Standard accounts can still switch networks. |
| Keep Wi-Fi on | Device Owner, Android 13+; Device Owner, Android 8+ | In part | No | No | Device Owner: The switch is locked. Device Owner: Turned back on within seconds before Android 13. On Android 8 not during airplane mode, which can't be blocked there. iPhone and iPad: Only for supervised devices in a management system. Windows: Turned back on within seconds, also in airplane mode. Not with a physical switch, an unplugged adapter or one that an administrator disabled. |
| Keep Bluetooth on or off | Device Owner, Android 8+ | In part | No | No | Off is locked, on is turned back on within seconds. On Android 8 not during airplane mode, which can't be blocked there. iPhone and iPad: No app may turn Bluetooth on or off. Windows: Turned back within seconds while somebody is signed in to Windows. Not with a physical switch. |
| DNS filter (domain log and blocking) | Notify, Android 8+; Device Owner, Android 8+ | Yes | In part | Yes | Notify: The child allows the VPN once and can turn it off in Settings. Apps with their own encrypted DNS (DoH/DoT) bypass it. Device Owner: Android 10+ also forces Private DNS to automatic and blocks changing it (setGlobalPrivateDnsModeOpportunistic, DISALLOW_CONFIG_PRIVATE_DNS). Only one VPN can run at a time. iPhone and iPad: Up to 50 of the blocked sites, in every browser. Lists and logs of visited sites are not possible. Windows: DNS server in the service; the network adapters are pointed to it. |
| Which app looked up each domain (domain report) | Notify, Android 10+ | No | No | Yes | The system resolver sends each lookup from a socket owned by the asking app. Lookups answered from the resolver's cache are not seen again. Android 9 and older show "Unknown". iPhone and iPad: Not planned. |
| WireGuard tunnel pushed from the server | Notify, Android 8+; Device Owner, Android 8+ | In part | No | In part | Notify: The child allows the VPN once and can turn it off. Replaces the DNS filter while on (one VPN at a time). iPhone and iPad: The WireGuard app can be set up by hand. Windows: Needs WireGuard for Windows installed. |
| Exempt from battery optimisation | Notify, Android 8+ | No | No | No | User approves; some OEMs need extra per-brand steps. Windows: Not needed for a Windows service. |
| SafeSearch and YouTube Restricted Mode | Device Owner, Android 8+ | Yes | No | No | Needs the DNS filter VPN. Windows: With the DNS filter. |
| Add Wi-Fi networks with their password | Device Owner, Android 10+ | No | No | No |  |
| Allow or block Wi-Fi networks by name | Device Owner, Android 13+; Device Owner, Android 8+ | No | No | No | Device Owner: Android 13 and later. Device Owner: Best effort on older versions. |

## Tamper protection

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Permanent "managed device" notification | Notify, Android 8+; Device Owner, Android 14+ | Yes | No | Yes | Notify: Android 14+ lets users swipe it away below Device Owner; the app re-posts it. Device Owner: Cannot be dismissed. Windows: Icon beside the clock. |
| Turn Wi-Fi on for a while after a day without contact | Notify, Android 8+; Device Owner, Android 10+ | No | No | No | Notify: Android 10+ only allows it to a device owner. Device Owner: Up to 30 minutes, once in 24 hours, after 30 minutes of use without contact. Windows: Not built. |
| Nothing but the sign-in page until somebody signs in | Accessibility, Android 8+; Device Owner, Android 8+ | Yes | In part | In part | Accessibility: The home screen can be seen for a moment. Device Owner: No Home, recent apps, notifications or quick settings. The phone app and emergency calls keep working. iPhone and iPad: Every app is closed; the home screen and Control Center can't be hidden. Windows: The page covers the whole screen. |
| Prevent removing Themis | Device Admin, Android 8+; Device Owner, Android 8+ | Yes | In part | Yes | Device Owner: Only the override PIN in admin mode can release Device Owner. iPhone and iPad: No app can be deleted. With a child's Apple Account only a parent can undo the permission; otherwise the device's passcode is enough. Windows: Service runs as SYSTEM; standard accounts cannot stop or remove it. |
| Keep the child out of settings that switch Themis off | Accessibility, Android 8+ | Yes | No | Yes | Covers the accessibility toggle, device admin, app info (force stop, clear data, uninstall) and the uninstall prompt. While rules are paused only the uninstall prompt stays covered; all of it is lifted for 10 minutes after the override PIN is entered on the tablet. Screen layouts vary by manufacturer. iPhone and iPad: The Screen Time passcode protects the settings instead. Windows: A standard account can't stop the service; Task Manager, command windows and the Registry Editor can be blocked. |
| Tamper alerts | Notify, Android 8+; Accessibility, Android 8+ | In part | In part | Yes | Windows: Missed check-ins. |
| Anti-lockout expiry | Device Owner, Android 8+ | Yes | In part | No | Best effort without Device Owner. iPhone and iPad: When the app next runs. |

## Hardware

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Turn off the camera | Device Owner, Android 8+ | No | No | No |  |
| Block the microphone | Device Owner, Android 9+ | No | No | No | The system mutes it. Lifted while a call is active, so emergency calls always work. |
| Block Bluetooth | Device Owner, Android 8+ | No | No | No |  |
| Block mobile data settings | Device Owner, Android 8+ | No | No | No |  |
| Block NFC | Device Owner, Android 15+ | No | No | No | Android 15 and later only. |
| Block USB file transfer | Device Owner, Android 8+ | No | No | No |  |
| Block SD cards and external storage | Device Owner, Android 8+ | No | No | No |  |
| Block tethering and hotspot | Device Owner, Android 8+ | No | No | No |  |
| Block screen capture | Device Owner, Android 8+ | No | No | No |  |

## Location and places

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Location history | Notify, Android 8+ | No | No | No |  |
| Place arrival and departure alerts | Notify, Android 8+ | No | No | No |  |

## Files

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Browse files on the device | Device Owner, Android 11+; Notify, Android 8+ | Yes | No | No | Device Owner: /Android/data and /Android/obb of other apps stay hidden on Android 11 and later. |
| Download and upload files | Device Owner, Android 11+ | Yes | No | No |  |
| Delete files and create folders | Device Owner, Android 11+ | Yes | No | No |  |

## Policy triggers

| Feature | Android | Windows | iPhone, iPad | macOS (planned) | Good to know |
| --- | --- | --- | --- | --- | --- |
| Policy trigger: connected to Bluetooth | Notify, Android 8+ | Yes | In part | No | Android 12 and later need the Nearby devices permission, which a Device Owner gives itself. iPhone and iPad: Checked only while the app runs: when it is opened, and in the moments iOS gives it. iOS only tells the name of the speaker, headphones or car in use for sound. Windows: Classic devices (audio, cars, phones) with BluetoothFindFirstDevice; mice and keyboards on Bluetooth LE aren't told apart. |
| Policy trigger: can see Bluetooth | Notify, Android 8+ | Yes | In part | No | A scan needs location to be on and allowed, and from Android 12 on the Nearby devices permission as well. iPhone and iPad: Checked only while the app runs: when it is opened, and in the moments iOS gives it. Bluetooth LE devices only, by name: iOS hides addresses. Windows: BLE advertisement scan, and a service lookup over the air for a classic device whose address is known. |
| Policy trigger: connected to Wi-Fi | Notify, Android 8+ | Yes | In part | No | Android tells the name only while location is on and allowed. iPhone and iPad: Checked only while the app runs: when it is opened, and in the moments iOS gives it. iOS tells the name only with permission for the precise location. Windows: WlanQueryInterface, current connection. |
| Policy trigger: can see Wi-Fi | Notify, Android 8+ | Yes | In part | No | Needs location to be on and allowed. Android limits how often an app may search, so between searches the last result counts. iPhone and iPad: Only while connected to the network: iOS doesn't tell apps which others are around. Checked only while the app runs: when it is opened, and in the moments iOS gives it. Windows: WlanScan and WlanGetNetworkBssList. Windows 11 hides the networks around while location is off. |
| Policy trigger: charging | Notify, Android 8+ | Yes | In part | No | Any power source counts, also a car charger. iPhone and iPad: Checked only while the app runs: when it is opened, and in the moments iOS gives it. Windows: GetSystemPowerStatus, mains power. |
| Policy trigger: no internet connection | Notify, Android 8+ | Yes | In part | No | A Wi-Fi without internet counts as none. iPhone and iPad: Checked only while the app runs: when it is opened, and in the moments iOS gives it. Windows: Network List Manager connectivity. |

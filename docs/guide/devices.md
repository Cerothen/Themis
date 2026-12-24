# Devices

One tab per system. A device appears here once its app is connected; **Add device** starts that ([Add a device](add-a-device.md)).

![The list of devices](images/devices.webp)

The **Status** column says whether a device is in touch. Hold the pointer or a finger on a badge for what it means.

| Status | Meaning |
| --- | --- |
| Awake | Connected right now |
| Waking | A wake-up was sent, and the device still has time to answer (3 minutes at most) |
| Asleep | The screen is off. It checks in rarely to save its battery, and a push wakes it |
| No answer | Asleep, and it didn't answer the last wake-up. It should still check in by itself; its **Status** tab says more |
| Quiet | It didn't make contact when it was due: switched off, or without a network |
| Missing | Overdue, and not heard from for more than a day |
| New | Not heard from yet |

Click a device to open its window. The bar at the bottom has **Wake** (make it connect now), **Sync** (fetch rules and send everything) and **Ring** (a loud sound until somebody taps *Found it* or you press **Stop ringing**). A command for a sleeping device waits until it connects.

> **Note:** The child always sees a notice when you look at the screen or at files or open a terminal, and a permanent one that the device is managed.

## Status

![Status of a device](images/device-status.webp)

Everything the device last reported: model, system and app version, battery, time zone, last contact and the next check-in, when it fetched rules, the app in front, time left, and its last known position.

**What this device can do** lists every feature and why some don't work here: the system is too old, the app needs [more control](add-a-device.md#2-choose-how-much-control), or a permission is missing. **Push wake-up** says how it can be woken.

## Rules

- **Who uses it.** *Always the same child*, or *Ask who is using it* for a shared device. Another child can sign in for a while in both cases; after the next screen lock the usual one is back. *For these children* says who may use it at all.
- **Device policies**, in order. The default policy of the system always comes last.
- **Users on this device.** Android tablets can have several users and Windows computers several accounts. Each can have a child of its own and a list of apps: then only those apps open there, whichever child uses it.

You never choose a user to control a device: it is one device, whoever is on it. **Status** says which user is on the screen, and screenshots, live view, files, apps and actions work on that user. Updates, erasing and adding users work whichever user is on. If the user on the screen doesn't allow something, you are told so: press **Switch to the main user**, then try again. **Open on the device** beside a user brings that one to the screen.

On Android, add users here with **Add user**, not in Android's settings: only then can the app control them. *Not controlled* marks one that was made elsewhere; remove it and add it again here. A user that is removed on the device itself disappears here at the next sync, usually at once. What the child did in it stays in the reports, and time that was used stays used. On Windows the accounts appear by themselves ([Windows computers](windows.md)).

![Rules of a device](images/device-rules.webp)

## Actions

![Actions for a device](images/device-actions.webp)

| Action | What it does |
| --- | --- |
| Turn the screen off | Locks it at once |
| Unlock the screen | Opens a screen without a lock, on devices with full control |
| Locate | Asks for the position now |
| Update the app | Installs the default version from [Agents](agents.md) |
| Pause the rules | Nothing applies for the minutes you choose. *Turn rules back on* ends it |
| Send a message | A notification, or a page over the whole screen |
| Screen lock password | Replaces the device's own lock, or removes it. Administrators only, full control only |
| Override PIN | Shows the PIN for the [admin pages](on-the-device.md#admin-pages) on the device, or makes a new one |

Three ways to part with a device:

| Action | On the device | On the server |
| --- | --- | --- |
| **Stop managing** | Every rule is lifted and the app is removed; apps and data stay. Android may ask for one tap | Forgotten once the device confirms |
| **Erase** | Back to factory settings, everything is gone | Forgotten once the device confirms |
| **Force delete** | Nothing: the rules stay on. Only for a lost or broken device; keep its PIN | Forgotten at once |

> **Warning:** Erase can't be undone, and a stolen device that is offline erases itself only when it connects again.

## Screen

![The screen tab](images/device-screen.webp)

- **Take a screenshot.** Kept as long as [retention](server-settings.md#retention) says.
- **Watch** shows the screen live. **Watch and control** also taps for you: click to tap, hold for a long press, drag to swipe, turn the mouse wheel to scroll, and use the buttons for back, home, recent apps and notifications.
- **Typing.** After a click on the picture, your keyboard types on the device, and pasting works. For longer text use **Text to type** and **Send**; it goes in where the cursor is on the device. **Special keys** has the keys and combinations your browser keeps for itself. On Windows that includes Ctrl+Alt+Del. Tablets before Android 13 accept text, Enter (Android 11 and later), Backspace, Del and the arrows inside a text field, but no combinations.
- **Open in new tab** gives the screen a tab of its own and makes it as large as your window allows, whichever way the device is held. The buttons sit beside or below it.
- The device wakes up and its screen stays on while you watch. It goes off as usual once you leave, or half a minute after the device lost the server. After 30 minutes without a movement on your side the live view ends.
- **How fluent it is.** Below the picture you see how many pictures a second arrive. Up to 15 are possible on Android when setup allowed screen capture without asking; otherwise Android gives about 3, and 1 on Android 11. Only changes are sent, so a still screen shows a low number. A slow connection gets smaller pictures.

Android 11 and later with the accessibility service needs no confirmation. Older versions ask the child each time unless setup allowed it. Apps that protect their content, such as banks and some video apps, stay black.

## Apps

### Install software

Who may do this has the permission *Upload apps and install, update or remove software*. What came of it is under **Recent installs and removals**. A device that isn't connected starts when it next connects.

| From | On | What happens |
| --- | --- | --- |
| A file | Android | `.apk`, or an app in parts as `.apks`, `.apkm` or `.xapk`. With full control it installs by itself, otherwise whoever uses the device confirms it |
| Google Play | Android | Paste the link of the app or its package ID. The store's page opens on the device and the app presses **Install** there. That needs the screen on and unlocked and the accessibility service; otherwise a notification asks for a tap. Buying isn't possible this way |
| App Store | iPhone and iPad | A notification opens the app's page. Apple lets only a person install it |
| Package managers | Windows | Search winget, Chocolatey or UniGetUI, and install, update or remove packages. See [Windows computers](windows.md#install-software) |
| A file | Windows | `.msi` and `.msix` install by themselves. An `.exe` needs the arguments that keep it from asking questions, often `/S`; the maker's site names them |

Uploaded files stay on the server for other devices until you delete them there.

### What is installed

**Status** says what can't be used right now: *Suspended by you*, *Blocked by the rules now*, or *Turned off* on the device itself. **Suspend** greys an app out until you press **Allow again**; **Uninstall** removes it. The app marked *Manages this device* has neither, because without it the device would be out of control; to let a device go use **Stop managing**. *Wakes this device* marks the push app, such as ntfy, through which the server reaches an Android device that sleeps. It can't be suspended, and you are warned before it is removed. *Show background apps* adds parts of the system. To block an app for good or in groups use a [software group](groups.md#software-groups) in a policy.

## Files

Press **Connect**: that wakes the device and lists its files. Open folders, **Get** a file, send one, make a folder or delete. Files pass through the server and are removed there after 24 hours. On Android 11 and later the private folders of other apps stay hidden, and the app needs access to all files.

## Terminal

A command line on the device, for Android and Windows. It needs the permission *Open a terminal on devices*, which can do anything that you could do sitting at the device, so give it to few people. The device shows that a terminal is open. It closes when you leave the tab. The [activity log](activity-log.md) records who opened one, not what they typed.

- **Windows:** PowerShell with the rights of the system.
- **Android:** the same as `adb shell`, if the app is trusted for wireless debugging (Android 11 and later) and the device is on Wi-Fi. Both the setup on the device and the USB setup see to that. For a device set up over USB earlier, connect it once more and press **Turn on everything else** under **Add device**. Otherwise a plain shell that may do only what the app may.
- **iPhone and iPad:** Apple allows none.

Each prompt starts with a symbol for the kind of shell and an arrow, then names the device and the folder: `🤖 ❯ themis@Kitchen-tablet:/storage/emulated/0 #`. The symbols are 🤖 for Android with the rights of `adb`, 📱 for Android with only the app's rights and ⊞ for PowerShell on Windows.

## Network

A WireGuard tunnel for this device. Paste the whole `.conf` file from your WireGuard server and give each device its own. It is stored encrypted and never shown again. A policy turns the tunnel on: tab **Web**, [Network filtering](settings-reference.md#web) set to *WireGuard*. Android runs one VPN at a time, so the DNS filter and WireGuard exclude each other. On Windows, WireGuard itself must be installed.

## Logs

Only for a debug build of the Android app: what it does and why, live, with search, levels, copy and download. Times are in UTC. It holds web and app names but no PINs or passwords. The device stops sending when you leave the tab.

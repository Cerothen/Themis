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
| Example | Made up by [the setup](getting-started.md#the-setup) to look around with. It takes no commands |

Click a device to open its window. The bar at the bottom has **Wake** (make it connect now), **Sync** (fetch rules and send everything) and **Ring** (a loud sound until somebody taps *Found it* or you press **Stop ringing**). A command for a sleeping device waits until it connects.

The **⋯** menu of a row does the common things without opening the window: open the screen, wake, sync, ring, locate, turn the screen off or unlock it, pause the rules for 15 minutes or turn them back on, and update the app. It lists only what that system can do and you may do.

To send one message to several devices, tick them and press **Send a message**. A device that is asleep gets it when it connects. **Set the volume** works the same way. Both are in the ⋯ menu of each device too.

> **Note:** The child always sees a notice when you look at the screen or at files or open a terminal, and a permanent one that the device is managed.

## Status

![Status of a device](images/device-status.webp)

Everything the device last reported: model, system and app version, battery, time zone, last contact and the next check-in, when it fetched rules, the app in front, time left, and its last known position.

**What this device can do** lists every feature and why some don't work here: the system is too old, the app needs [more control](add-a-device.md#2-choose-how-much-control), or a permission is missing. **Push wake-up** says how it can be woken; while nothing can, a button installs ntfy from Google Play. If the app can't be updated or another server's app is in the way, it says so here, with a button to [set the device up again by cable](add-a-device.md#moving-a-device-to-the-new-app) where that helps.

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
| Unlock the screen | Opens a screen without a lock, on Android devices with full control |
| Locate | Asks for the position now. Android only |
| Update the app | Installs the active version from [Agents](agents.md) |
| Pause the rules | Nothing applies for the minutes you choose. Everything on the device can be used and changed, Developer options and factory reset included; only removing the app stays blocked. A factory reset does remove it. *Turn rules back on* ends it |
| Send a message | A notification, or a page over the whole screen |
| Set the volume | Once, from 0 to what the rules allow. The child can change it again. Not on iPhone and iPad |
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
- **Open the screen** shows it live in a new browser tab, as large as your window allows, whichever way the device is held. It always starts with **View only** on, so opening it touches nothing. The buttons sit beside or below it.
- **Control.** If you may control the device, switch **View only** off and your mouse and keyboard work on it: click to tap, hold for a long press, drag to swipe, turn the mouse wheel to scroll, and use the buttons for back, home, recent apps and notifications. Switch **View only** on again to just watch; the child's notice says which it is.
- **Typing.** After a click on the picture, your keyboard types on the device, and pasting works. For longer text use **Text to type** and **Send**; it goes in where the cursor is on the device. **Special keys** has the keys and combinations your browser keeps for itself. On Windows that includes Ctrl+Alt+Del. Tablets before Android 13 accept text, Enter (Android 11 and later), Backspace, Del and the arrows inside a text field, but no combinations.
- **One at a time.** Several people can watch, but only one is in control. The number beside the eye says how many windows show the screen; hold the mouse over it to see who is in control. If somebody already is, you are asked whether to take over, and they can then only watch.
- **Pause the rules** while you control the device, for example to install something or to change a setting that is blocked. The button asks first; then everything opens and no time is used. The rules come back by themselves when you disconnect, close the tab or switch **View only** on, and within half a minute when the connection is lost. Press the button again to bring them back earlier.
- **Sound.** It is off until you press the speaker button. Then you hear what the device plays, never its microphone, and the child's notice says that you hear it. On Android this needs Android 10 and screen capture allowed during setup; calls, alarms and apps that keep their sound to themselves stay silent. On Windows you hear everything the computer plays. If the button is grey, hold the mouse over it to see why.
- **The screen.** Watching leaves it as it is. If it is off, or the device isn't connected, the page says so and shows the picture as soon as there is one. Switching **View only** off wakes the device, turns its screen on and keeps it on for as long as you are in control. It goes off as usual once you stop, or half a minute after the device lost the server. A lock with a PIN or pattern stays: you see it, and can type the code. A Windows computer that is locked or has nobody signed in can't be shown or controlled.
- After 30 minutes without a movement on your side the live view ends.
- **How fluent it is.** At the end of the bar you see how many pictures a second arrive. Up to 15 are possible on Android when setup allowed screen capture without asking; otherwise Android gives about 3, and 1 on Android 11. Only the parts of the screen that change are sent, so typing and menus need little data, while videos, games and scrolling need more. A still screen shows a low number. A slow connection gets smaller pictures; once little moves, the picture gets sharp again.

Android 11 and later with the accessibility service needs no confirmation. Older versions ask the child each time unless setup allowed it. Apps that protect their content, such as banks and some video apps, stay black.

## Apps

### Install software

![The Apps tab](images/device-apps.webp)

Who may do this has the permission *Upload apps and install, update or remove software*. A message tells what came of it while the window is open, and the [activity log](activity-log.md) keeps it. A device that isn't connected starts when it next connects.

| From | On | What happens |
| --- | --- | --- |
| Software library | All | Choose from your [software](software.md), or press **New** to upload a file right there; it is chosen for you, so only **Install** is left |
| An uploaded file | Android | `.apk`, or an app in parts as `.apks`, `.apkm` or `.xapk`. With full control it installs by itself, otherwise whoever uses the device confirms it |
| Google Play | Android | Paste the link of the app or its package ID. The store's page opens on the device and the app presses **Install** there. That needs the screen on and unlocked and the accessibility service; otherwise a notification asks for a tap. Buying isn't possible this way |
| App Store | iPhone and iPad | A notification opens the app's page. Apple lets only a person install it |
| Package managers | Windows | Search winget, Chocolatey or UniGetUI, and install packages; the table below updates and removes them. See [Windows computers](windows.md#install-software) |
| An uploaded file | Windows | `.msi` and `.msix` install by themselves. An `.exe` needs the arguments that keep it from asking questions, often `/S`; the maker's site names them |

Uploaded files stay in the software library for other devices until you delete them there.

### Always installed

Link [software groups](groups.md#software-groups) here and save. The device then installs every app of these groups by itself, and again if somebody removes it. Each app comes from:

1. The active version in your [software library](software.md), if it is there. When you make a newer version active, the device updates.
2. On Android, otherwise Google Play. The device then opens the store's page and presses **Install**, with the same needs as above.

An app that can't be installed is tried again after an hour, then less and less often, at least once a day. On an iPhone or iPad the person gets one notification for each app. On a tablet with several users this applies to every user account that has the app. To stop, remove the group; what is installed stays.

### What is installed

Apps that a group under *Always installed* asks for but that aren't there come first with the red status **Not installed** and what the device is waiting for. **Install now** in the row's menu tries at once. An iPhone never tells what is on it, so there the status is *Not known*.

For the others **Status** says what can't be used right now: *Suspended by you*, *Blocked by the rules now*, or *Turned off* on the device itself. **Suspend** greys an app out until you press **Allow again**; **Uninstall** removes it. The app marked *Manages this device* has neither, because without it the device would be out of control; to let a device go use **Stop managing**. *Wakes this device* marks the push app, such as ntfy, through which the server reaches an Android device that sleeps. It can't be suspended, and you are warned before it is removed. *Show background apps* adds parts of the system. To block an app for good or in groups use a [software group](groups.md#software-groups) in a policy.

### Back up an app

On Android, **Back up to the server** in an app's row menu saves its installer in your [software library](software.md). From there you can install it again or put it on other devices. **On the server** shows the newest version saved there. This needs the permission *Upload apps and install, update or remove software*.

- **What is saved:** the complete installer as one file. An app from Google Play usually comes in several parts; all parts on the device are packed together as `.apks`.
- **What isn't:** the app's data, such as saved games, settings and sign-ins. Android opens those to no other app. A few large games also keep extra files of their own that aren't included; most fetch them again when they start.
- **Other devices:** Google Play gives each device only the parts for its own processor. A backup from a current tablet may not install on an old one, and the other way round; the device then says so. Back the app up from a similar device instead. An app may also need a newer version of Android.
- **Paid apps** may still ask Google Play whether they were bought.

A large app takes a while and uses the connection the device has at that time. The app that manages the device can't be backed up here; its versions are under [Agents](agents.md).

## Files

Press **Connect**: that wakes the device and lists its files, on Windows starting with `C:/Users`; **Up** leads to the other drives. To go straight to a folder, type or paste its path under **Folder** and press **Open**; on Windows `C:/Users`, `/C:/Users` and `C:\Users` all work. Open folders, **Get** a file, send one, make a folder or delete. Files pass through the server and are removed there after 24 hours. On Android 11 and later the private folders of other apps stay hidden, and the app needs access to all files.

## Terminal

A command line on the device, for Android and Windows. It needs the permission *Open a terminal on devices*, which can do anything that you could do sitting at the device, so give it to few people. The device shows that a terminal is open. It closes when you leave the tab. The [activity log](activity-log.md) records who opened one, not what they typed.

- **Windows:** PowerShell with the rights of the system.
- **Android:** the same as `adb shell`, if the app is trusted for wireless debugging (Android 11 and later) and the device is on Wi-Fi. Both the setup on the device and the USB setup see to that. For a device set up over USB earlier, connect it once more and press **Turn on everything else** under **Add device**. Otherwise, and while a rule blocks USB debugging, a plain shell opens that may do only what the app may.
  Where you gave the app root during setup, the shell has root and may change anything.
- **iPhone and iPad:** Apple allows none.

Each prompt starts with a symbol for the kind of shell and an arrow, then names the device and the folder: `🤖 ❯ themis@Kitchen-tablet:/storage/emulated/0 #`. The symbols are 🤖 for Android with the rights of `adb`, 📱 for Android with only the app's rights, 👑 for Android with root and ⊞ for PowerShell on Windows.

**Elevate**, shown on Android above a plain shell, asks for the rights of `adb` without pausing the rules. Only the block of USB debugging is lifted, for as long as that terminal is open; everything else stays in force. Meanwhile someone at the device could turn on debugging in the developer options, so close the terminal when you are done. If it can't be done, the plain shell stays and you read why, for example because the device isn't on Wi-Fi.

**Ctrl+C** stops what is running, and **Ctrl+X** goes to the program that runs; in a plain shell, where no program could read it, it stops it too. With text selected both copy it instead. **Ctrl+V** pastes.

Some commands on Android don't run because the device would be out of your reach: `pm clear`, `pm uninstall`, `pm disable`, `pm hide`, `pm suspend` and `am force-stop` for this app or the push app that wakes the device, and `svc wifi disable`. With root, `rm` also spares the app's own files and the system's record of who manages the device. The same goes for their longer forms with `cmd`, and in scripts. This protects against slips, not against someone who wants to get around it. To let a device go use **Stop managing**.

## Network

A WireGuard tunnel for this device. Paste the whole `.conf` file from your WireGuard server and give each device its own. It is stored encrypted and never shown again. A policy turns the tunnel on: tab **Web and calls › Web**, [Network filtering](settings-reference.md#web) set to *WireGuard*. Android runs one VPN at a time, so the DNS filter and WireGuard exclude each other. On Windows, WireGuard itself must be installed.

## Logs

What the app does and why, live, with search, levels, copy and download. Times are in UTC. It holds web and app names but no PINs or passwords. The device always keeps its log, also without internet, and sends it only while this tab is open. On Android it is in the app's admin pages too, under **App log**, where you can share it. An app from before release builds kept a log has to be updated first.

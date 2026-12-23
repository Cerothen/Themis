# Devices

One tab per system. A device appears here once its app is connected; **Add device** starts that ([Add a device](add-a-device.md)).

![The list of devices](images/devices.webp)

| State | Meaning |
| --- | --- |
| Online | Connected right now |
| Asleep, can be woken | The screen is off. It checks in rarely to save its battery, and a push wakes it |
| Offline | It didn't make contact when it was due |

Click a device to open its window. The bar at the bottom has **Wake** (make it connect now), **Sync** (fetch rules and send everything) and **Ring** (a loud sound until somebody taps *Found it* or you press **Stop ringing**). A command for a sleeping device waits until it connects.

> **Note:** The child always sees a notice when you look at the screen or at files, and a permanent one that the device is managed.

## Status

![Status of a device](images/device-status.webp)

Everything the device last reported: model, system and app version, battery, time zone, last contact and the next check-in, when it fetched rules, the app in front, time left, and its last known position.

**What this device can do** lists every feature and why some don't work here: the system is too old, the app needs [more control](add-a-device.md#2-choose-how-much-control), or a permission is missing. **Push wake-up** says how it can be woken.

## Rules

- **Who uses it.** *Always the same child*, or *Ask who is using it* for a shared device. Another child can sign in for a while in both cases; after the next screen lock the usual one is back. *For these children* says who may use it at all.
- **Device policies**, in order. The default policy of the system always comes last.
- **Users on this device.** Android tablets can have several users and Windows computers several accounts. Each can have a child of its own and a list of apps: then only those apps open there, whichever child uses it.

On Android, add users here with **Add user**, not in Android's settings: only then can the app control them. *Not controlled* marks one that was made elsewhere; remove it and add it again here. On Windows the accounts appear by themselves ([Windows computers](windows.md)).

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
- **Watch** shows the screen live, about one picture a second. **Watch and control** also taps for you: click to tap, hold for a long press, drag to swipe, and use the buttons for back, home, recent apps and notifications.
- **Typing.** After a click on the picture, your keyboard types on the device, and pasting works. For longer text use **Text to type** and **Send**; it goes in where the cursor is on the device. **Special keys** has the keys and combinations your browser keeps for itself. On Windows that includes Ctrl+Alt+Del. Tablets before Android 13 accept text, Enter (Android 11 and later), Backspace, Del and the arrows inside a text field, but no combinations.
- Sharing ends when you leave the page.

Android 11 and later with the accessibility service needs no confirmation. Older versions ask the child each time unless setup allowed it. Apps that protect their content, such as banks and some video apps, stay black.

## Apps

The software on the device. **Suspend** greys an app out until you press **Allow again**; **Uninstall** removes it. *Show background apps* adds parts of the system. To block an app for good or in groups use a [software group](groups.md#software-groups) in a policy.

## Files

Press **Connect**: that wakes the device and lists its files. Open folders, **Get** a file, send one, make a folder or delete. Files pass through the server and are removed there after 24 hours. On Android 11 and later the private folders of other apps stay hidden, and the app needs access to all files.

## Network

A WireGuard tunnel for this device. Paste the whole `.conf` file from your WireGuard server and give each device its own. It is stored encrypted and never shown again. A policy turns the tunnel on: tab **Web**, [Network filtering](settings-reference.md#web) set to *WireGuard*. Android runs one VPN at a time, so the DNS filter and WireGuard exclude each other. On Windows, WireGuard itself must be installed.

## Logs

Only for a debug build of the Android app: what it does and why, live, with search, levels, copy and download. Times are in UTC. It holds web and app names but no PINs or passwords. The device stops sending when you leave the tab.

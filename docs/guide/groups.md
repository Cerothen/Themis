# Policy groups

The building blocks of policies. A group does nothing by itself: a policy links it and says what to do with it. Press the number under **Used by** to see where. You can also make a group while editing a policy, with **New** beside the list of links.

Schedules, holidays and places have pages of their own: [Schedules and holidays](schedules.md), [Places](places.md).

## Software groups

Apps or programs that belong together, for one system. In a policy the group is set to one of these:

| Choice | When its apps open | Does the time count? |
| --- | --- | --- |
| **On schedule** | Only while the schedule or a temporary window gives time. Closed during *No access* and when time is up | Yes |
| **Always** | At any time, also during *No access* and when time is up | No |
| **Limit** | Like *On schedule*, but at most this many minutes a day for the whole group together | Yes |
| **Deny** | Never | |

> **Example:** Games are *On schedule*, the calculator is *Always*. During homework you start *No access* for 30 minutes: the games close, the calculator still opens.

Even *Always* doesn't open an app while nobody is signed in on a shared device, when you suspended it by hand, or when the [user account](devices.md#rules) has a list of allowed apps without it.

![A software group](images/software-group.webp)

The field above the list searches the software your devices have reported, by name and by ID; picking one adds it. A green server symbol marks software that is in your [software library](software.md); point at it for the version. Anything else can be typed in and added with **Add app** or Enter. To correct an entry, remove it and add the right one. What to enter:

| System | What to enter |
| --- | --- |
| Android | The package name, such as `com.example.game`. It is in the address of the Play Store page after `id=` |
| Windows | A program's file name (`minecraft.exe`; renaming the file doesn't help), the package name of a Store app, a whole folder (`C:\Games\*`), or `publisher:Name` for everything signed by one company |
| iPhone, iPad | A parent picks the apps on the device itself, under Admin. An entry here is optional: an app named by its bundle ID disappears from the Home Screen while the group is blocked |

A Windows program marked with * stands for its whole folder. A software group can also be the only apps allowed in one [user account](devices.md#rules) of a device, or the apps a device [always has installed](devices.md#always-installed). For that, name each app by itself: a publisher can't be installed, and a folder only when it is in the library under that same entry.

## Hardware groups

What may be used on a device: camera, microphone, Bluetooth, Wi-Fi and mobile data settings, NFC, USB file transfer, SD cards, hotspot, airplane mode and screen capture. Allow or deny each one, or leave it unset for the next group. The badge shows what a device needs to enforce it. The rest follows [Hardware feature in no group](settings-reference.md#hardware).

To keep Bluetooth on or off, also on Windows, use the policy setting [Bluetooth on or off](settings-reference.md#bluetooth-on-or-off). A group that blocks Bluetooth wins over keeping it on.

![A hardware group](images/hardware-group.webp)

## Wi-Fi groups

Networks by name, each with one action:

| Action | What the device does |
| --- | --- |
| Add and join | Gets the password and connects by itself |
| Allow | May use the network when somebody connects |
| Block | Can't use it |

- The **SSID** must be exactly the network's name; capital letters count.
- Passwords are stored encrypted, never shown again, and sent only to devices whose policy links the group.
- Drag networks into order; the first match decides. All others follow [Wi-Fi network in no group](settings-reference.md#wi-fi).
- Groups are about networks, not about the switch: the policy setting [Keep Wi-Fi on](settings-reference.md#keep-wi-fi-on) sees to it that nobody leaves Wi-Fi off.

> **Warning:** Before you block unknown networks, make sure your own network is in a linked group. A device that can't reach any network can't get a corrected rule either; use the [PIN on the device](on-the-device.md#admin-pages) then.

## Domain groups

Websites by domain. `example.com` covers `www.example.com` and every other subdomain; an ending such as `zip` covers all of it. In a policy the group is allowed or denied, and the rest follows [Domains not in any linked domain group](settings-reference.md#web).

Domains are only checked while the policy setting [Network filtering](settings-reference.md#web) is *DNS filter*. It works for every app and browser, but only by name: it can't block one page of a site.

### Self-updating lists

![A domain group with a list](images/domain-group.webp)

A domain group can also follow a public block list. Give the address (`https`), its format and how often to look:

| Format | Lines look like |
| --- | --- |
| hosts | `0.0.0.0 example.com` |
| adblock | `\|\|example.com^` |
| plain | `example.com` |

The server fetches the list, and devices only load it when it changed. Your own domains in the group work together with it. **Fetch now** tries it at once and shows how many domains it found. A list on your own network needs `security.allowPrivateFetch` in the [configuration](configuration.md#security).

## Phone groups

Numbers for call rules on phones and tablets with a SIM. Write them any way you like; the last 10 digits are compared, so the country code doesn't matter. Turn on *Restrict incoming calls* or *Restrict outgoing calls* in the policy first ([Calling](settings-reference.md#calling)).

> **Warning:** Emergency numbers always work and can't be blocked. Try your call rules with an ordinary number, never with an emergency number.

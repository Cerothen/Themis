<!-- Made from shared/policy/settings.yaml by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->

# Every policy setting

What each setting of a policy does, tab by tab as in the policy editor. A setting is **Unset** until you press **Set**; an unset one is decided by the next policy in the list and, in the end, by the default policy of the device's system. The defaults below are what a new server starts with. How the order works is in [How rules work](how-rules-work.md).

The badge beside a setting in the editor shows what it needs on a device. **Needs** names the same feature; [What works where](what-works-where.md) says which devices have it.

Nearly every setting is in child policies and in device policies alike. The few that only one of them has carry a small symbol beside their name in the editor, and a remark here.

## Time and schedules

Schedules are linked on this tab. See [Schedules and holidays](schedules.md).

### Outside every schedule window

What happens when no schedule window covers the current time.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Outside schedules | No access, No limit | No access | Android, iPhone and iPad, Windows, macOS | [Time limits per app group and whole device](what-works-where.md) |

### Whole-device daily limit

Total minutes a day across all windows, counted per child on all their devices. 0 means no extra daily limit.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Daily limit | 0 to 1440 minutes | 0 minutes | Android, iPhone and iPad, Windows, macOS | [Time limits per app group and whole device](what-works-where.md) |

### System apps use screen time

On: time on the home screen, in the system settings and in other parts of the system uses the child's time and shows as used on the device. Off: it does neither. System apps in a software group set to On schedule or Limit always count. The phone app never does.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| What counts | On or off | Off | Android, Windows, macOS | [Time limits per app group and whole device](what-works-where.md) |

### Turn the screen off when nobody touches it

Games and some other apps keep the screen on by themselves. This turns it off anyway once nobody has touched it for the time chosen here, but never before 5 minutes. A video or another app that plays sound keeps it on; a game does not. It stays on during calls. Android needs the accessibility service for it and leaves the screen alone while a game controller, mouse or keyboard is connected. Time stops counting at the same moment.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Device nobody uses | Leave it to the app, After the device's screen timeout, After the time set here | Leave it to the app | Android, Windows | [Turn the screen off when nobody touches it, also in games](what-works-where.md) |

### Time without a touch

Only for After the time set here.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Device nobody uses | 300 to 7200 seconds | 600 seconds | Android, Windows | [Turn the screen off when nobody touches it, also in games](what-works-where.md) |

### Count the last minutes down on the screen

A small bar on top of every app shows the minutes and seconds left. It turns from orange to red and flashes at the end. The child can move it, but not close it. Android needs the accessibility service for it; on Windows, games that take over the whole screen can cover it.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Last minutes | On or off | On | Android, Windows, macOS | [Bar that counts the last minutes down](what-works-where.md) |

### Show the bar this long before the end

The bar is full then and empties until the time is up.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Last minutes | 1 to 60 minutes | 5 minutes | Android, Windows, macOS | [Bar that counts the last minutes down](what-works-where.md) |

### Flash when this much of the bar is left

20 % of a 5 minute bar is the last minute. 0 means it never flashes, 100 all the time.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Last minutes | 0 to 100 % | 20 % | Android, Windows, macOS | [Bar that counts the last minutes down](what-works-where.md) |

### Lock status bar and Quick Settings in No access

Keeps the child from reading notifications or changing quick settings while there is no access.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| No access | On or off | Off | Android | [Disable status bar and Quick Settings during No access](what-works-where.md) |

### Child can ask for more time

Shows a button with which the child asks for more minutes and gives a reason. A parent decides.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Asking for time | On or off | On | Android, iPhone and iPad, Windows, macOS | Nothing special |

### Longest request a child can make

Upper end of the ask-for-time slider on the device.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Asking for time | 1 to 60 minutes | 60 minutes | Android, iPhone and iPad, Windows, macOS | [Time limits per app group and whole device](what-works-where.md) |

### Request slider step

With 5 the child can ask for 5, 10, 15 minutes and so on.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Asking for time | 1 to 30 minutes | 1 minutes | Android, iPhone and iPad, Windows, macOS | [Time limits per app group and whole device](what-works-where.md) |

### Show chores on the device

The child sees their chores and ticks them on the device. The time comes once a parent approves.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Chores | On or off | On | Android, iPhone and iPad, Windows, macOS | [Chores for bonus minutes](what-works-where.md) |

## Software

In the editor: **Apps › Software**.

Software groups are linked on this tab, each set to On schedule, Always, Limit or Deny. See [Software groups](groups.md#software-groups).

### Apps not in any linked software group

Follow the schedule (counted against time), or block them always.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Apps in no group | Follow the schedule, Always blocked | Follow the schedule | Android, iPhone and iPad, Windows, macOS | [Block an app or app group](what-works-where.md) |

### Report time per app

Needed for Reports, Usage and for limits on single apps to show how much is used.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Reporting | On or off | On | Android, iPhone and iPad, Windows, macOS | [Time in each app](what-works-where.md) |

### Children can ask to install an app

The child shares a Play Store link, or asks on the page that says a program is blocked; a parent approves it into a software group.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Install requests | On or off | Off | Android, Windows | [App install requests](what-works-where.md) |

## Home screen

In the editor: **Apps › Home screen**.

Android only. The tab starts with a preview of what the child sees. The apps come from the software groups on the Software tab. See [The home screen](home-screen.md).

### Which home screen

Free choice: whoever uses the device picks its home screen, and this app is only one of the choices. Always this app: its own home screen, with only the apps the rules allow; another one can't be chosen. Locked down: the same, and only the apps shown there can open at all, without quick settings. Signing in through a browser, picking files and sharing may then fail in some apps.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Home screen | Free choice, Always this app, Always this app, locked down | Free choice | Android | [Be the home screen, so that no other can be chosen](what-works-where.md) |

### Apps that are closed for now

Allowed apps whose time is used up, or that have no access at the moment. Closed ones are grey with a lock, and a tap says why. Apps that are always blocked never appear.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Home screen | Show as closed, Hide | Show as closed | Android | [Home screen with only the allowed apps, the time left and a call button](what-works-where.md) |

### Home screen while the rules are paused

During a pause this home screen takes over, and this app's own comes back when the pause ends. If it isn't installed, the device's own is used. Only matters when this app is the home screen.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| While the rules are off | The device's own, or an app | The device's own | Android | [Hand over to another home screen while the rules are paused](what-works-where.md) |

### Use it in No limit windows too

Hands over in schedule windows without a time limit as well. Every other rule still holds there: blocked apps stay blocked.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| While the rules are off | On or off | Off | Android | [Hand over to another home screen while the rules are paused](what-works-where.md) |

## Games and learning

In the editor: **Apps › Games and learning**.

### Free-time games (arcade) available

Linked games can be played outside earning; playing uses available time.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Free-time games | On or off | Off | Android, Windows | Nothing special |

### Read questions aloud

Uses the voice of the device and lights up each word as it is said.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Learning | By grade (JK to 2), Always, Never | By grade (JK to 2) | Android, Windows | Nothing special |

## Web

In the editor: **Web and calls › Web**.

Domain groups are linked on this tab, each with Allow or Deny. See [Domain groups](groups.md#domain-groups).

### Network filtering

DNS filter blocks domains from linked domain groups. WireGuard sends traffic through the tunnel set on each device.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Filtering | Off, DNS filter, WireGuard tunnel | Off | Android, Windows | [DNS filter (domain log and blocking)](what-works-where.md) |

### Block traffic outside the filter (lockdown)

On Windows nothing gets through while the filter is down, and with a WireGuard tunnel on Android while the tunnel is down, so a mistake in the setup cuts the device off. Android's DNS filter can't be combined with it: there the child can't turn the filter off, and Android starts it again by itself.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Filtering | On or off | Off | Android, Windows | [DNS filter (domain log and blocking)](what-works-where.md) |

### Domains not in any linked domain group

Allowed: only the domains you block are closed. Blocked: only the domains you allow open, which suits young children but takes work to keep up.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Domains in no group | Allowed, Blocked | Allowed | Android, Windows | [DNS filter (domain log and blocking)](what-works-where.md) |

### Record web history from browser address bars

Lists the pages opened in Chrome, Firefox, Edge, Samsung Internet and Brave under Reports, Activity. The child sees that this is collected.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Reporting | On or off | On | Android, Windows | [Websites visited (supported browsers)](what-works-where.md) |

### Force SafeSearch

Answers Google, Bing and DuckDuckGo with their safe endpoints. Needs network filtering set to DNS filter.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| SafeSearch and YouTube | On or off | Off | Android, Windows | [SafeSearch and YouTube Restricted Mode](what-works-where.md) |

### YouTube Restricted Mode

Needs network filtering set to DNS filter.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| SafeSearch and YouTube | Off, Moderate, Strict | Off | Android, Windows | [SafeSearch and YouTube Restricted Mode](what-works-where.md) |

## Calling

In the editor: **Web and calls › Calling**.

Phone groups are linked on this tab, each with Allow or Deny. See [Phone groups](groups.md#phone-groups). Emergency numbers are never blocked, whatever is set here.

### Restrict incoming calls

Choose under Rules whose calls are blocked. Emergency numbers are never blocked.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Restrictions | On or off | Off | Android | [Reject incoming calls by number (all, unknown callers, number list)](what-works-where.md) |

### Restrict outgoing calls

Choose under Rules whose calls are blocked. Emergency numbers are never blocked.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Restrictions | On or off | Off | Android | [Stop outgoing calls by number](what-works-where.md) |

### Block all calls

For numbers that no linked phone group mentions. Works only for the directions that are restricted above.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Rules | None, Incoming, Outgoing, Both | None | Android | [Reject incoming calls by number (all, unknown callers, number list)](what-works-where.md) |

### Block unknown numbers (not in contacts, or hidden)

Stops callers who hide their number or aren’t in the device’s contacts. A number in a linked phone group is decided there first.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Rules | None, Incoming, Outgoing, Both | None | Android | [Reject incoming calls by number (all, unknown callers, number list)](what-works-where.md) |

### Upload the call log

Lists number, direction and length of calls under Reports, Activity. What was said is never recorded.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Reporting | On or off | On | Android | [Call log report and the phone's own number](what-works-where.md) |

## Device

In the editor: **Device › Basics**.

### Check-in interval with the screen off

The first wait after the screen goes off, for a device that the server can wake with a push. The next waits are 2, 4 and then 8 times as long. Every other check-in brings a fresh location.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Connection | 5 to 120 minutes | 20 minutes | Android, iPhone and iPad, Windows, macOS | Nothing special |

### Check-in interval without a push

Used all the time the screen is off when the device has no push app and no Firebase. The device looks again whenever an app is installed or removed.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Connection | 5 to 240 minutes | 30 minutes | Android | Nothing special |

### Check-in interval with the screen on

How often the device sends activity and looks for changes in use, besides its live connection.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Connection | 1 to 60 minutes | 5 minutes | Android, iPhone and iPad, Windows, macOS | Nothing special |

### Report location

Shows the last known position in the device window. Needed for places and for the location history.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Location | On or off | On | Android | [Last known location](what-works-where.md) |

### Location check interval

Shorter notices arrivals sooner and uses more battery.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Location | 1 to 120 minutes | 15 minutes | Android | [Last known location](what-works-where.md) |

### Keep a location history

Stores each fix for the retention period so a path can be drawn on a map.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Location | On or off | Off | Android | [Location history](what-works-where.md) |

### Screen timeout

How long the screen stays on without use, on the device itself. The child can't change it then. 0 leaves it to whoever uses the device.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Screen | 0 to 7200 seconds | 0 seconds | Android, Windows | [Set the screen timeout](what-works-where.md) |

### Loudest volume on speakers

How far the volume can be turned up on the built-in or connected speakers, as a share of full volume. 100 % means no limit, 0 % means silent. On Android it holds for music, videos and games, while calls, alarms and the ringtone keep their own volume. On Windows it holds for every sound. Ringing a lost device is always loud.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Sound | 0 to 100 % | 100 % | Android, Windows, macOS | [Limit how loud speakers and headphones get](what-works-where.md) |

### Loudest volume on headphones

The same for wired, USB and Bluetooth headphones. Everything connected over Bluetooth counts as headphones, Bluetooth speakers too. The same share is louder on some headphones than on others and says nothing about decibels, so try it with the ones your child uses.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Sound | 0 to 100 % | 100 % | Android, Windows, macOS | [Limit how loud speakers and headphones get](what-works-where.md) |

### Install agent updates automatically

Installs the active version from Settings, Agents at the next check-in. Silent with full control; otherwise somebody taps Update.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Agent | On or off | On | Android, Windows, macOS | [Update the Themis app from the server](what-works-where.md) |

### With no child signed in

Applies while nobody is signed in. Must sign in: every device asks for a child each time it is unlocked, also one that belongs to a single child, and until then shows nothing but the sign-in page and emergency calls. A parent opens it with the device PIN. Android hides the home screen and quick settings as well (needs Device Owner to be complete); an iPhone or iPad can only close the apps.

*Only in device policies.*

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Sign-in | Must sign in: no Home screen, no quick settings, Only sign-in, Home and emergency calls, Device policies only | Only sign-in, Home and emergency calls | Android, iPhone and iPad, Windows | Nothing special |

### Children can change their own sign-in

PIN, password, symbol or pattern, after entering the current one.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Sign-in | On or off | On | Android, iPhone and iPad, Windows, macOS | Nothing special |

### Show why something is blocked

Tells the child which rule closed an app, for example the schedule or a daily limit.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Block reason | On or off | On | Android, Windows | Nothing special |

## Hardware

In the editor: **Device › Hardware**.

Hardware groups are linked on this tab. See [Hardware groups](groups.md#hardware-groups).

### Hardware feature in no group

What happens to a hardware feature that no linked hardware group names.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Features in no group | Allow, Block | Allow | Android | Nothing special |

### Bluetooth on or off

Keep on: turned back on within seconds when somebody turns it off; Android blocks airplane mode as well. Keep off: Android locks the switch, Windows turns it back off within seconds. Bluetooth keyboards, mice and headphones stop working then, and triggers with Bluetooth no longer notice anything. On Android, a hardware group that blocks Bluetooth wins over Keep on.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Bluetooth on or off | Not managed, Keep on, Keep off | Not managed | Android, Windows | [Keep Bluetooth on or off](what-works-where.md) |

## Wi-Fi

In the editor: **Device › Wi-Fi**.

Wi-Fi groups are linked on this tab. See [Wi-Fi groups](groups.md#wi-fi-groups).

### Keep Wi-Fi on

Nobody can leave Wi-Fi off. Android 13 and newer lock the switch; older Android and Windows turn it back on within seconds. Android blocks airplane mode as well. Which network is used stays open: that is up to Wi-Fi groups and the hardware feature Wi-Fi configuration.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Wi-Fi on or off | On or off | Off | Android, Windows | [Keep Wi-Fi on](what-works-where.md) |

### Wi-Fi network in no group

What happens to a network that no linked Wi-Fi group names. Block means only the listed networks can be used.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Networks in no group | Allow, Block | Allow | Android, iPhone and iPad, Windows, macOS | [Allow or block Wi-Fi networks by name](what-works-where.md) |

## Places

In the editor: **Device › Places**.

Places are linked on this tab: tell me on arrival, on leaving, or both. There is nothing else to set. See [Places](places.md).

## Android

In the editor: **Platforms › Android**.

### Back out of Settings screens that could remove the agent

Leaves the screen when the child opens the page for removing the app or its permissions. The PIN lifts it for 10 minutes; during a pause only removing the app stays blocked.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | Android | [Keep the child out of settings that switch Themis off](what-works-where.md) |

### Block safe mode

Safe mode starts Android without added apps, this one included.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | Android | [Block safe mode](what-works-where.md) |

### Block factory reset from Settings

A reset from the recovery menu with the device’s buttons can’t be blocked on any Android device.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | Android | [Block factory reset from Settings](what-works-where.md) |

### Block adding users

A new user would start without rules. Add users from the device window instead.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Accounts and users | On or off | On | Android | [Block adding users](what-works-where.md) |

### Block adding or removing accounts

Turn this on after you have added the accounts the device needs, such as Google.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Accounts and users | On or off | Off | Android | [Block adding or removing accounts](what-works-where.md) |

### Force automatic date, time and time zone

Schedules follow the device’s clock, so the child shouldn’t be able to change it.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Clock | On or off | On | Android | [Force automatic time and time zone](what-works-where.md) |

### Block installing from unknown sources

Apps can then only come from a store. Updates of this app still work with full control.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Installs | On or off | Off | Android | [Block installing from unknown sources](what-works-where.md) |

### Block USB debugging

Developer options can’t be opened either. Applied after setup, and lifted while the rules are paused, while you use an elevated terminal and before offboarding.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Installs | On or off | Off | Android | [Block USB debugging](what-works-where.md) |

## iOS

In the editor: **Platforms › iOS**.

### Block deleting apps

The child can’t delete any app from the device, this one included.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | iPhone and iPad | [Prevent removing Themis](what-works-where.md) |

## Windows

In the editor: **Platforms › Windows**.

### Block Task Manager for the child account

Task Manager can end programs. A standard account can’t end this app with it, but other programs you rely on.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | Windows | [Keep the child out of settings that switch Themis off](what-works-where.md) |

### Block command windows and the Registry Editor

Command Prompt, PowerShell, Windows Terminal, script hosts and the Registry Editor. Turn it off for a child who learns programming.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | Windows | [Keep the child out of settings that switch Themis off](what-works-where.md) |

### Suspend programs when their time is up

A program that keeps running behind the page can stay connected, such as an online game. Suspended, it stands still with everything in it and goes on when it is allowed again. An online game loses its connection. Programs that are still allowed go on.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Programs behind the full-screen page | On or off | On | Windows | [Suspend programs behind the full-screen page](what-works-where.md) |

### Wait this long before suspending

Gives programs time to save, and the child a moment to get more time without losing the connection.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Programs behind the full-screen page | 0 to 600 seconds | 60 seconds | Windows | [Suspend programs behind the full-screen page](what-works-where.md) |

### Never suspend these programs

For a game that doesn’t take it well, or a program that has to finish something. They stay behind the page and keep running. File names such as minecraft.exe, or a folder with everything in it, such as C:\Games\*.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Programs behind the full-screen page | A list of apps | None | Windows | [Suspend programs behind the full-screen page](what-works-where.md) |

### Block private windows in browsers

Chrome, Edge, Firefox, Brave and Vivaldi. Private windows would leave no web history.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Web browsers | On or off | On | Windows | [Websites visited (supported browsers)](what-works-where.md) |

## macOS

In the editor: **Platforms › macOS**.

### Block System Settings for the child account

Keeps the child from changing network, time and account settings.

| Under | Choices | Default | Systems | Needs |
| --- | --- | --- | --- | --- |
| Tamper protection | On or off | On | macOS | Nothing special |

# Policies, schedules and time

## Three tiers

1. **Children and devices.** What a parent works with day to day.
2. **Policies.** A child policy or a device policy (one operating system) holds settings and ordered links to groups. Children and devices link policies in order.
3. **Primitives.** Reusable groups: software, hardware, Wi-Fi, domains, phone numbers, schedules, holidays, places, games, game groups and earning profiles.

Every operating system has one **default device policy**. It can't be deleted, is always last, and has a value for every setting.

## How a value is found

For a child on a device the server walks: the child's policies top to bottom, then the device's, then the default for its operating system. With nobody signed in, the child's policies are skipped.

- **Settings:** the first policy that sets the value wins. An unset value passes through. The settings, their types, defaults and the capability each one needs are in `shared/policy/settings.yaml`; nothing repeats that list.
- **Groups that are rules** (software, hardware, Wi-Fi, domains, phone numbers): the links of all policies form one ordered list and the first match decides (Allow or Block; for software see below). What nothing matches follows the `*.unmatched` setting.
- **Software** has four actions. `schedule`: open while the schedule gives time, and counted. `allow` ("Always" in the web app): open at any time, not counted. `limit`: like `schedule`, up to `limitMinutes` a day for the group. `deny`: never. Apps from before `schedule` existed treat it as any unknown action, which is the same thing: the time decides.
- **Schedules:** the lists of all policies are put behind each other, so the windows of every policy that applies are looked at together; the first that covers a moment wins.
- **Never blockable:** emergency numbers, the launcher, the dialer and the agent itself.
- **Never suspended (Android):** the UnifiedPush app the device is registered with, or would register with when the server offers UnifiedPush (`WakePush.keep`). None while the device uses FCM: a push app is then an app like any other. Every reason to block leaves it running: schedules, used-up time, groups, account app lists, a parent's Suspend and the lock after a lost server. The verdict doesn't change, so when it is blocked and in front, the child is sent home. As Device Owner the app also blocks its uninstall and (Android 11+) force stop, clearing data and disabling; `uninstall_app` lifts that first. The DNS filter leaves it out. In a WireGuard tunnel it stays inside, and lockdown exempts it (Android 10+).

`POST /api/v1/preview` answers what applies to a child on a device at a moment, with the source of each value, tests for an app, domain, number or network, and what the device can't enforce (`os_version`, `control_tier`, `agent_version`, `os_unsupported`, `hardware_missing`, `permission_missing`, `not_reported`). Reports › Policy shows it.

### Triggers

`policy.triggers` holds when a policy applies; without it, always. It is a tree: a block `{op: all|any, items}` or one trigger `{kind, name, address}` with `kind` `bluetooth_connected`, `bluetooth_seen`, `wifi`, `wifi_seen`, `charging` or `no_internet`. At most 5 levels and 40 triggers; default policies have none. A policy whose triggers aren't met is left out of the walk above; met, it stands in its usual place. Used time doesn't depend on the policy, so limits carry over by themselves.

The device decides, also offline, but the engine stays on the server: the bundle's plain rules are those with **no** triggered policy, and `variants[]` beside them (in `noChild` and each child) has the difference for every mix: `active` (sorted policy ids) and `set` (whole fields that replace the plain ones). `triggers[]` at the top lists `{policyId, name, when}`. An app that doesn't know them follows the plain rules. Every such policy doubles the rule sets, hence at most 4 on a child and 2 on a device (`policy.MaxTriggered*`).

On the device (`domain/Triggers.kt`, `rules/triggers.go`):

- **Matching:** addresses when both sides know one, otherwise names. For Wi-Fi the name has to fit, and the router's address too if one is given and known. The two *seen* kinds are also met by what the device is connected to, without a search. What the device can't tell counts as not met. *No internet* counts once it has lasted 15 seconds, as every device is without it for a moment when it wakes up.
- **Checks** run only while the bundle has triggers: when the screen comes on, when a locked app is tapped, and every 3 minutes with the screen on. Events of the system (Bluetooth connected, power, network) make one at once. A search runs only if the outcome depends on it after everything else is known (three-valued logic), Wi-Fi before Bluetooth.
- **Wi-Fi searches on Android** are limited: 4 in 2 minutes for an app in front, and in the background one in 30 minutes for all apps together. A result up to 30 seconds old, also one of the system's own searches, is used without a new one, which keeps the retries within the limit of an app in front. Where Android refuses a search the last result counts for up to 5 minutes (`Surroundings.networks`).
- **On** at the first hit. **Off** after 7 misses in a row: the first, two more 30 seconds apart, four more 15 seconds apart. In between, only checks that are due count as misses, so waking the screen repeatedly doesn't end a policy early. Tapping a locked app checks at most every 10 seconds. With the screen off nothing is checked and nothing changes. Nothing is kept over a restart.
- **iOS** checks only while the app is in front. The plan its Screen Time parts follow keeps the policy for an hour after the last check and then goes on with the plain rules (`core/ahead.go`).
- `PUT /now` reports `activePolicies`, so the server counts granted time and answers "may this child ..." with the same rules (`LoadInput`). The server also writes down when which policy applied, for the usage report (`NoteRules`): within a minute of a change of the rules, and at once when a report has other triggers. `metTriggers` tells which ones made a policy apply; while it is only missed for now, those from before. `find_nearby` makes a device look around once for the web app.

The engine is `server/internal/policy` (pure Go). The app gets the finished result and only matches against it.

## Schedules

A schedule has windows: days, start, end and a mode. An end at or before the start runs past midnight; the days name the day it starts.

| Mode | Inside the window |
| --- | --- |
| `unlimited` | No limit |
| `time_limited` | Up to `limitMinutes`, for the whole device or one software group |
| `no_access` | Blocked, except the window's own software group and software set to `allow` |

`unlimited` and `time_limited` windows can also set **earning allowed**, which needs an earning profile. `time_limited` windows can set **bank allowed**. Earned time goes to the bank, so a window that allows earning but not the bank earns for later. Outside every window `time.outside_windows` decides.

A window runs from its start up to, but not including, its end. When windows overlap, temporary windows win, then the policy higher in the list, the schedule higher in the policy, then the window higher in the schedule. The winner alone decides what is open; the time used counts in every window that covers the moment ([Time](#time)). A segment of the bundle carries `windowRef` and the whole span (`windowStart`, `windowEnd`), so the parts of an interrupted window stay one window. **Holidays** link to schedules in order: on its dates the first matching holiday replaces that schedule's windows with another weekday's, no limit, or no access.

**Temporary windows** beat every schedule. A child has one at a time: starting another ends the one that runs for good, with any time granted in it, and when the new one is over the schedules apply again (`StartTemp` on the server). This holds for all of the child's devices, wherever it was started. One that a device started offline and uploads late lasted until the next one began (`AddDeviceTemp`). A device that is still offline doesn't go back to the replaced one either; it follows the plain week then. Extra time that opens locked apps is such a window too, unless one with no limit or a pause runs for longer already. A limited one says for itself whether earning and the bank are allowed, whatever the schedule says; both start off in the web app and on the device, and the dashboard's quick actions always send them off. They have the same modes plus `pause` (no rules at all), run from now to an end time for a child on every device or one, and start from the web app or on the device after the override PIN, also offline.

## Time

- **Belongs to the child**, not the device: window time, daily limits and the bank are shared by all their devices.
- Measured with the monotonic clock, in the device's time zone. `android.auto_time` keeps the child from changing either.
- **What is measured:** the app in front, while the screen is on and unlocked. Background apps never count. On Android the accessibility service tells about changes, and since it isn't told of all of them (going back from the notifications or the lock screen), every look also asks which window has the focus. On the lock screen only an app that shows on top of it counts. The clock (`uptimeMillis`) stands still in sleep, time ends with the broadcast that the screen went off, and a gap of more than 2 minutes between two looks (30 seconds on Windows) counts nothing. Looking goes on during a check-in.
- **Left alone** (Android `Away`, `Use`; Windows `useOf`, `waitFor`): after some time without a touch nothing counts, for time and app limits, until the next touch. The wait is the device's own screen timeout (Windows: the power plan's), at least 5 minutes, and 10 when it is set to never or more than 30, or isn't known. `time.screen_off_untouched: seconds` replaces it with `time.untouched_seconds`, also at least 5 minutes. Three quarters of the wait are given back: from its first quarter on the time is in doubt, counts for limits and the countdown, but is held in memory (`UsageMeter.held`) instead of noted in the ledger. A touch notes it, the end of the wait drops it, also when the screen goes off at that moment. So nothing that was sent is ever taken back; if a limit was reached meanwhile, the window opens again. Games keep the screen on by themselves. An app that isn't a game stays in use while sound plays. Touches are seen by a one-pixel window of the accessibility service (`FLAG_WATCH_OUTSIDE_TOUCH`), which isn't told where they are; without the service, or with a controller, mouse or keyboard connected, the rule doesn't apply. A screen saver is never use, though Android calls the screen interactive then. Blocking goes by the app in front as before. With `time.screen_off_untouched` set to `timeout` or `seconds` (`off` by default) the screen is turned off then, unless there is a call, a live view or a rules pause. **Windows** knows when a key, the mouse or a game controller was last used; a program that keeps the screen on counts as a video unless Game Bar knows it as a game (`GameConfigStore`). **iOS** tells no app about touches in others.
- **Screen timeout** (`device.screen_timeout_seconds`, 0 leaves it alone): Android 9+ as Device Owner sets it and locks the setting; Windows writes it into the active power plan, for mains and battery, and again within a minute when somebody changes it. The value from before comes back when the setting, the rules or the management end.
- **Exact times:** the same looks make `app_time` entries (`AppTimeline`, `timeline`): a new one starts with another app, when time starts or stops being counted, and at midnight. The one that goes on is sent again as it grows, with the same start. Totals and limits don't use them.
- **System apps** (the launcher, the system's settings, preinstalled apps without an icon) count only with `time.count_system_apps`, off by default, or in a software group set to `schedule` or `limit`. Where they don't count, the device leaves them out of the child's used time, apps and time per device (`Policy.shows`, `Policy.Shows`); the usage is still recorded and uploaded for reports. `GET /shared` marks such apps of other devices with `system`. The phone app, the system UI and Windows' sign-in and accessibility programs never count. Blocking doesn't change. iOS can't tell apps apart.
- Allowed-during-no-access apps, essential apps (but see system apps) and the earning screen don't count. Free-time games count as the app `arcade:<key>`.
- Kept as a ledger: `used`, `earned`, `banked`, `bank_spent` (only from older apps), `withdrawn`, `returned`, `granted`, `expired`, `taken`, `revoked`, `revoked_window` ([earning.md](earning.md#clicking-through)), each with a device sequence number. Balances are sums and never go below 0.
- Devices upload at once when something changes, every minute while a limited child uses them, and fetch the shared totals (`GET /shared`) when the screen comes on, at check-in and when told.
- **Two devices at the same moment count once** (`policy.Once`): of `used` entries for the same thing that overlap in time, only the time that no other device of the child has used yet counts, whichever device sent it first. The server works it out from the start and length of each entry; the ledger keeps what each device sent. `GET /shared` leaves out what the asking device used in the same moments (`policy.Shared`), so its own entries plus the shared ones make the right sum. While both are in use each device learns of the other's time only with the next exchange. Limits for apps and the report's totals per app still add up all devices.
- Two devices that were offline can go past a limit together. The device reports it and parents get an overuse notice.

**Grants are recorded only by the server.** Time given or taken in the web app, approved requests and approved chores become ledger rows there and reach every device through the shared totals. "Now" adds to today; "bank" adds to the bank.

**One calculation.** `shared/screentime` (Go) replays a child's entries over their windows: `Replay` gives what is left of each window, of granted time and of withdrawn banked time. The server, the Windows app and the core of the iPhone app use it; Android has a Kotlin port (`TimeAccount`). `shared/fixtures/time/overlap.json` has the examples both are tested with; add one there for every new case. The iPhone's Swift part only follows the plan it was given (`Rules/Meter.swift`).

**What counts in a window.** Every minute used between a window's start and its end counts in it, on any device, whichever window was in force then: a scheduled one over it, one of another policy, a temporary window, also with no limit. Use across an edge is split there. Only a rules pause counts nothing, and what isn't counted anyway (software set to `allow`, for example). So time is recorded wherever it covers a window with a limit, also when nothing limits it now (`Policy.counting`). There are no exceptions for time from the bank or from a parent.

| 08:00 to 16:00, 60 minutes; over it 11:00 to 13:00, 90 minutes | Left at 13:00 |
| --- | --- |
| 40 before 11:00, 10 until 13:00 | 10 |
| 40 before 11:00, 50 until 13:00 | 0 |

**What pays for a minute.** The one in force decides, in this order:

1. **The window's own time**: `limitMinutes` less what counts in it, never below 0. Temporary windows have theirs the same way.
2. **Granted time** (`granted`): extra time, approved requests, and chores approved while the window runs. A grant is whole: 30 minutes are 30 minutes of use, however far past its limit the window was. What is left when the window ends goes on after it wherever the child has no access otherwise, and is recorded with the ref `extra/<window>`; earning and the bank are closed then. Use counts towards a daily limit, which every grant raises.
   **It ends after 30 minutes without use**, counted from the last use or grant on any of the child's devices.
   **It gives way to a new window.** When a scheduled window with time of its own begins after the grant's window ended, what that window has left comes off the grant: 40 minutes left and a new window of 30 leave 10. An unlimited window ends it. A window that others only interrupted isn't new and takes nothing, and neither do temporary windows.
3. **Withdrawn banked time.**

Nothing about this is stored; it follows from the entries, so an offline device does it too and late uploads correct it. The shared totals come in steps of 5 minutes for it, and `GET /shared` tells each child's `windows` that began in the last days, as they were, because the bundle only knows what is ahead.

**Banked time.** The child withdraws an amount (`withdrawn`), which leaves the bank at once and forms one pool for all their devices and windows. It works in every limited window, also one that doesn't allow the bank; `allowBank` only decides whether more can be withdrawn. It never opens a no-access window. Nothing but 2 hours without any counted use, on any device, returns the rest to the bank (`returned`). The child can put back what isn't used at any time (`returned` as well). Time used past the limit stays counted in the windows, so with nothing left in the pool, a window that is over its limit is closed.
The server records the automatic return each minute (`SettleBanks`), marked by the ref `auto`; until its entry arrives a device works it out by itself. When entries that arrive late show that the time was in use, the server corrects its own entry.
An app from before this change sends `bank_spent`, which adds to the window it names. An app that gets no `windowStart` from its server offers no banked time, as that server would refuse the new kinds: update the server first.

**The bank is never spent automatically.** When a window that allows the bank has 2 minutes or less left, the app asks once how much to use (a slider from 0 to all). This holds for every agent. Every page, notice, warning and bar shows one amount as time left, with a piggy bank beside it while it holds banked time. The app shows apart what is in the bank, what was withdrawn and how much of it is left, and what can still be earned, as a bar.

**An example with everything:** 60 minutes allowed, 100 used, 40 of them from the bank, and 10 more withdrawn: 10 left. Once they are used or have gone back, 0. A parent then grants 30: 30 left.

iOS works its steps out ahead, when nobody can know how much of the granted time will be used, so there it goes on only once the app has run after the end of the window.

**Temporary windows** that end early, or that another replaces, count for the time they ran: the server keeps them with `stopped`, and devices do the same offline.

Devices report the time left to the dashboard as `remainingSeconds`, and how much of it comes from the bank as `bankedSeconds`, only to a server whose handshake says `bankedNow`. With `usedNow` they also send `usedSeconds`, what was used so far of the time that `remainingSeconds` is the rest of, for the bar on the dashboard.

## Requests

- **More time:** a slider up to `time.request_max_minutes` in steps of `time.request_step_minutes`, with an optional reason. A parent approves with any number of minutes, or denies.
- **Chores:** linked to children, repeating or once. The child ticks one, a parent approves, and the reward goes to the child's time.
- **Apps** (`software.install_requests`): the child shares a store page to the agent. Approving can add the app to a software group and lets it be installed for a while.

## Free-time games

A list of games and game groups on each child, shown in the app when `games.arcade` is on. It is a grid that scrolls as one list: each game's preview picture ([custom-games.md](custom-games.md#server)) with its name on a dark band over the bottom, two beside each other on a phone and four on a tablet. A tap opens a pop-up with the grades the game has, the child's own (or the nearest) outlined; a tap on a grade starts the game. Playing uses screen time and earns nothing, unless an earning profile has `arcadeToLearning`.

## Shared devices and sign-in

`default_child`: the device always runs as that child. `ask`: the child picks their name and signs in with nothing, a PIN, a password, their symbol out of four, or a 3 x 3 pattern. Only a salted hash (PBKDF2) reaches the device, so it works offline. The choice is forgotten when the screen goes off (iOS: at the end of the day). Until someone is signed in, `device.no_child_access` applies. It is only in device policies, because no child policy applies then: `sign_in_only` blocks the apps, `unrestricted` nothing, and `must_sign_in` makes every device ask, also one with a default child, and leaves nothing but the sign-in page, the phone and emergency calls. On Android that is lock task mode with full control, and with accessibility only the page coming back; Windows covers the screen; iOS shields the apps. The device PIN, a pause and the anti-lockout lift it. An account of a computer or tablet that is linked to a child counts as signed in. With `login.child_can_change` a child can change their own sign-in on the device. Symbols are listed in `shared/symbols.json`.

**Checking a secret.** The device compares with the hash it got at the last sync, so signing in works offline. If that says no, or is still calculating on a slow device, it asks `POST /api/device/v1/sign-in/check`, which knows a change made a moment ago: its answer is final. Without one in 5 seconds the device's own check decides. Meanwhile the input is locked and shows a wheel. Android keeps an HMAC of a secret that was right, under a key in the Android key store and only for the current hash, and recognises it at once the next time. Five wrong tries a minute are allowed per device, for all children and the device PIN together; the server counts the same way.

## Offline

The bundle holds 8 days of finished segments and a plain week. A device offline for longer repeats that week by weekday. Uploads wait in order and are safe to repeat.

**Wi-Fi turned off.** When Wi-Fi is off and the server hasn't been reached for 24 hours, in which the screen was on for at least 30 minutes, an Android device with full control (before Android 10 any) turns Wi-Fi on for up to 30 minutes, at most once in 24 hours, and tries a check-in every minute. It turns it off again once everything is synced or the time is over, and leaves it alone if somebody turns it off meanwhile (`WifiHelp`). Windows doesn't do this, and iOS lets no app do it.

## Anti-lockout

A lost server must not lock a child out for good. These are server settings (Settings › Server), the same for every device. The device counts how long the server has been silent, using its own uptime and network time (the server to ask is a setting), so changing the clock doesn't help. After 90 days (a setting, 0 for never):

- by default the **restrictions lift**. The device offers to stop being managed (keeps data, removes the app) or to reconnect, and enforces again as soon as the server answers;
- with "erase instead of release" it **stays locked** and offers only Erase or Reconnect, plus emergency calls and Admin. Nothing is ever erased without a person confirming on the device.

The device PIN is stored on the device and doesn't expire, so Admin opens in both states. A pause or a temporary window started there opens a device that stayed locked until it ends.

Parents are warned at 30, 14, 7 and 1 days, by the server.

## Rules bundle (version 2)

`GET /api/device/v1/bundle` returns `device` (sign-in mode, override PIN hash, lockout, retention, WireGuard), `noChild`, `children[]` (settings, ordered `software`, `domains` and `phones` rules, `hardware`, `wifi`, `places`, `segments`, `week`, `earnings`, `arcade`, `chores`, sign-in hash, look) `customGames`, and `triggers` with the `variants` of each child's rules ([Triggers](#triggers)). Long domain lists are sent as a hash and fetched from `/lists/{hash}`. Wi-Fi passwords go only to devices whose policy links that network. Every change bumps `revision` and pings connected devices. A device fetches the bundle when the revision differs from its own, when the app was updated since (an older version dropped fields it did not know), and every 12 hours.

Fixtures in `shared/fixtures/bundle-v2/` hold bundles with expected decisions. The Go engine writes them (`go test ./internal/policy -run TestFixtures -update`) and every agent must pass them.

## The last minutes

With `time.countdown` (on in the Default Device Policies; the apps have no default of their own) a small bar on top of every app counts the last minutes down in minutes and seconds. It appears, full, `time.countdown_minutes` (5) before the end and goes from orange to red until `time.countdown_flash_percent` (20) of it is left; from there on it flashes once a second. 0 % never flashes. The child can drag it anywhere, where it stays, but not close it.

- **What it counts** (`Policy.ending`, Go `rules.Ends`): the time until the schedule blocks apps. That is what is left to use, with the banked time the child chose, or the end of the window when that comes first, also of a window without a limit. When another window with time follows, or granted time goes on, nothing ends and there is no bar.
- **It stands still**, with a pause sign and without flashing, while the app in front doesn't use time. An end by the clock always runs.
- **It hides** on the app's own pages, which say how much is left themselves, on the lock screen, during a pause and once time is up. In free-time games it shows.
- **Android:** a window of the accessibility service, so it needs that service at every control level, and other apps still get all touches beside it. **Windows:** a window of the helper that never takes the keyboard. **iOS:** not possible, no app may draw over others; the notifications at 10, 5 and 1 minutes stay.

## How loud it may get

`device.volume_speaker_max` and `device.volume_headphones_max` are percentages of full volume; 100, the default, is no limit. No system lets an app set an upper limit, so the agents turn the volume down as soon as it is over it, and a short louder moment is possible. They never turn it up. A percentage says nothing about decibels.

- **Which one holds:** wired and USB headphones, and everything on Bluetooth, are headphones; all else is a speaker.
- **Android** (`VolumeLimit`, `domain/VolumeLimits.kt`): the media stream only, rounded down to the device's steps, though only 0 % is silent. It follows the system's broadcasts about volume and outputs, so it works at every control level and with the screen off. On a shared device nobody is signed in then, so until the screen is on again a limit only gets stricter. Before Android 13 any connected headphones count as used.
- **Windows** (`rules/volume.go`, `win/volume_windows.go`): the volume of the whole output, looked at five times a second by the helper of the account in front. Headphones are told by the shape Windows names or a Bluetooth bus; some sound chips call the headphone jack a speaker. A locked computer keeps the limit.
- **Set once** (`set_volume {percent}`): a parent picks a volume from 0 up to the limit, and the child can change it again. The device rounds to its nearest step and never goes over its limit. For the slider it reports `volumeMax` and `headphones`, the limit on the output in use, with who uses it (`PUT /now`), to servers whose handshake says `volumeNow`.
- **It ends** with a pause and with stopping management. Ringing a lost device goes over it: on Android on the alarm stream, on Windows at full volume on speakers, but not on headphones.
- **iOS:** no app may set the volume.

## Wi-Fi and Bluetooth on or off

`wifi.keep_on` keeps Wi-Fi on; `hardware.bluetooth_power` keeps Bluetooth `on` or `off`, or leaves it alone (`free`, the default). Both hold for the whole device and end with a pause, for accounts without rules, and with stopping management. A radio then stays as it is.

- **Android** (Device Owner in the main user; `domain/Radios.kt`): `DeviceRules` sets the locks Android has: the Wi-Fi switch (Android 13+), Bluetooth off, and airplane mode (Android 9+) whenever something has to stay on. There is no lock for Bluetooth on, nor for Wi-Fi before Android 13, so `RadioKeeper` turns them on again one second after the system says they went off, also with the screen off. Android 8 refuses that during airplane mode. A hardware group that blocks Bluetooth wins over `on`, and `wifi.keep_on` over a group that allows airplane mode.
- **Windows** (`rules/radios.go`, `win/radios_windows.go`): there is no lock at all, so the service looks every 3 seconds. It turns Wi-Fi on itself through the WLAN API. Bluetooth goes through `Windows.Devices.Radios` in the helper of the account in front, so nothing happens while nobody is signed in to Windows. A physical switch, and an adapter that an administrator disabled, stay as they are.
- **iOS:** only supervised devices in a management system can do this.
- A radio that is off notices no triggers.

## On the device

- **Home** shows time left or why apps are locked, the bank, use per device, free-time games, chores and asking for time.
- **What parents can see** lists what is collected and for how long.
- One permanent notice says the device is managed, and it is the only one that can't be dismissed (on Windows the icon beside the clock). Its text also tells what lasts, such as a live view or somebody looking through files. Everything else is a notice about something that happened: warnings at 10, 5 and 1 minutes, a screenshot, a parent's answer. The question who is using the device opens as a page; the notification for it (only where Android may block that page) can be dismissed, goes away by itself after a minute, and is taken back once it is answered, never as a full-screen notification, which Android pins on top.
- `device.show_block_reason` names the rule that blocked an app.
- **Override PIN:** opens Admin info (server, sync, control, pause, temporary window, stop managing). Five wrong tries a minute, shared with the children's sign-ins. Temporary windows started there are logged.
- **Pause:** lifts everything the rules lock: every lockdown (USB debugging and with it Developer options, unknown sources, accounts, users, safe mode, factory reset, the clock), hardware, Wi-Fi, apps a parent blocked by hand, the DNS filter or WireGuard tunnel and the protection of the push app. Only removing the agent stays blocked; a factory reset still removes it with everything else. An unlimited window is different: only time is unlimited, every other rule holds. If the clock was set back, `android.auto_time` returns once the pause has taken its time, so that the pause ends. iPhone: `ios.block_app_removal` holds, because iOS can only protect all apps or none.
- **Settings guard** (`android.settings_guard`): with accessibility on, the app backs out of system screens that show its name. The PIN lifts it for 10 minutes; a pause leaves only the uninstall prompt guarded, except for the app's own update.

## Home screen (Android)

`home.launcher` is `free`, `managed` or `locked`; like every setting it falls through child, device and default policy. The home screen is `LauncherActivity`, a part of the app that is switched off in the manifest until it is wanted, so that Android doesn't ask everybody which home screen to use. The rules are in `domain/HomeScreen.kt`, the device's side in `HomeControl`.

- **Who is the home screen** (`HomeOwner`): `free` leaves Android's choice alone, and the app only offers its own. `managed` and `locked` make it the app's, except during a pause, and in time without a limit when `home.handover_unlimited` is on: then it is `home.handover_app`, or the device's own when that is empty or not installed.
- **How:** as Device Owner with `addPersistentPreferredActivity`, set before any app is suspended. The device's own home screen is never suspended, because it may draw the recent apps. Below that, a person chooses the app once and the accessibility service opens it again when another home screen appears; for a handover the app's home screen opens the other one.
- **Locked down** puts the device in lock task mode with the allowed apps, through the same code as **Must sign in** (`SignInHold`), so only one of the two owns it at a time.
- **Which apps** (`HomeScreen.tile`): what the software groups and `software.unmatched` allow. An app the device can't block is hidden unless a group names it. What is always blocked, suspended by a parent or outside the account's app list never appears. What is closed only by time is shown grey or hidden (`home.closed_apps`).
- **Time bar** (`TimeBar`): what is left of what the child got so far. It changes on whole minutes and only while it is on the screen. No bar without a limit.
- **Layout** (`HomeLayout`) goes by the space alone: columns, rows, icon size and whether the buttons stand below or at the side. The time card, the page dots and the button bar keep the same room in every state, so the apps never move when the time does. After a turn the page that holds the first app in view is shown.
- **Safeguard:** the app marks while its home screen is on the screen. If it ends three times in 5 minutes with the mark set, the device gets its own home screen back and reports `home_failed` once a day. It is tried again after an update of the app or when the setting goes back to `free`.
- Its time counts like that of any home screen, only with `time.count_system_apps`.

## Calls

Off by default for each direction. When on, a call is decided by the phone number groups, then `calling.unknown_calls` for hidden numbers and numbers outside the contacts, then `calling.all_calls`. Numbers match on their last 10 digits. **Emergency numbers are never blocked, on every agent.** After an emergency call, call rules are off on that device for 2 hours and parents get an urgent notification. Android 10+ is needed, with one tap per role unless setup granted it.

## Web

`web.network_mode` picks one per device, since Android runs one VPN at a time:

- **DNS filter:** a local `VpnService` that carries only DNS. Blocked names get 0.0.0.0 or ::. `web.safe_search` and `web.youtube` answer with the providers' restricted addresses. The agent's own traffic never goes through it.
- **WireGuard:** the tunnel pasted for that device, sealed on the server, brought up by the WireGuard library with the agent left out.

`web.lockdown` blocks traffic while the WireGuard tunnel is down (Device Owner). It does nothing with Android's DNS filter: that VPN carries only DNS, and Android's lockdown drops whatever doesn't go through a VPN, so apps lost all their traffic (Android 14). Always-on keeps the filter running instead. As Device Owner the app also turns off Private DNS and the browsers' own secure DNS. Domain groups can follow a public list, fetched by the server every few hours and sent only when it changes.

## Places

A place is an address with a radius. A policy links it with "on arrival", "on leaving" or both, and parents get a notification. `device.location_history` keeps a trail shown on a map in Reports › Location; without it only the newest position is kept.

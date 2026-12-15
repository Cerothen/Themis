# Schedules, time pools and offline behaviour

## Modes

A schedule is a set of windows per child. Each window has days, a local start and end time, and a mode. Outside every window the default is No access, except always-allowed apps.

| Mode | Inside the window | Earning | Bank |
| --- | --- | --- | --- |
| `unlimited` | No limit | No | Not used |
| `fixed` | Up to `limit_minutes` (whole device or one app group) | No | Not used |
| `flexible` | `limit_minutes` plus earned minutes | Yes | Can be spent to extend the window, if `allow_bank` |
| `no_access` | Blocked except always-allowed apps | No | Not used |

When windows overlap, the one with the higher schedule priority wins; on a tie the earlier schedule, then the earlier window. A window whose end is at or before its start runs past midnight, and its days name the day it starts. With `scope: group` the limit counts and blocks only that group's apps; other apps run uncounted inside the window. Optional per window: lock the status bar and Quick Settings (Device Owner, off by default).

## Holidays and exception days

A date range, for every child or one child, can run another weekday's windows (a school holiday that runs like a Saturday), or have no limit or no access all day. On a no-limit or no-access day a whole-day occurrence (00:00 to 24:00) outranks every schedule; otherwise the child's schedules are evaluated as if it were the chosen weekday. When ranges overlap the last in the bundle wins, and the server lists every child's before the child's own. Managed under Children › Schedules.

## Temporary override window

A guardian can start a window for one child that begins now and lasts 1 minute to 7 days, with one of the modes (`unlimited`, `fixed` with a limit, `flexible`, `no_access`) or `pause` (all restrictions off). It outranks every schedule and exception day. Starting one ends the child's running window; a guardian can end it now or move its end (`PATCH /temp-windows/{id}` with `endsAt`). The bundle carries per child `temp_windows` (those that ended in the last 24 hours or later, times in epoch ms). Time used counts against `override-<id>`.

The tablet's admin menu (after the override PIN) can start one too, offline included, and its Pause buttons start a `pause` window when a child is known: the tablet applies it at once and uploads it with its events (`temp_windows`); the server keeps its id and sends approvers a Web Push saying it started and how long is left.

## Calls

On phones and tablets with a SIM, the agent uploads its call log (from when it starts reading, `calls` in the events body) and the SIM's own number (`phoneNumber` at check-in, shown in the device table and popup). Call rules are child settings: everyone's, or the child's own (one owner), with numbers from both lists (the child's entry wins for the same number). Incoming and outgoing restriction are each off by default. When on, a call is decided from general to specific: **all calls**, then **unknown callers** (not in the device's contacts, or a hidden number), then the number's own entry; each is `both`, `incoming`, `outgoing` or `none`. Numbers match on their last 10 digits.

Emergency numbers are never blocked, on every agent. After an outgoing emergency call, call rules are off on that device for 2 hours, the call log is uploaded at once, and the server sends every guardian an urgent Web Push (`urgent: true`: long vibration, renotify) and a `call.emergency` event. Android: `CallScreeningService` (incoming) and `CallRedirectionService` (outgoing) on Android 10+, each needing a one-time role tap in admin mode; Device Owner grants the call-log, phone and contacts permissions itself.

## Time zone

Windows are evaluated in the device's current time zone, so a trip or DST change keeps "4 to 8 PM" meaning local 4 to 8 PM. Where Device Owner allows, the device forces automatic time and time zone so the child can't change them.

## Time accounting

- Usage is measured on the device with the monotonic clock (`SystemClock.elapsedRealtime`), not wall time, so changing the clock gains nothing.
- Always-blocked apps (every child, or one child) are blocked whatever the window, and win over always-allowed. Essential apps (launcher, dialer, the agent) are never blocked; a rules pause lifts it like every other rule. The Locked screen says a parent turned the app off and offers neither earning nor asking for time.
- Daily app limits (per child, on an app or an app group whose apps count together) block the app for the rest of the local day once its foreground time reaches the limit, whatever the window; 0 minutes blocks it every day. Always-allowed apps are never limited. The tablet counts with the same per-app meter as the usage report. The Locked screen says the app's time is used up for today.
- Only foreground time in apps that aren't always-allowed counts. Time inside the Themis earning screen never counts.
- Every change is a ledger entry (`used`, `earned`, `banked`, `bank_spent`, `granted`, `expired`, `taken`) with a device sequence number. Balances are the sum of the ledger.
- Limits belong to the child, so two devices share one pool. Each device enforces from its own view and the server reconciles; a small overrun across two offline devices is accepted.

## Chores and adjustments

A guardian can add or take away minutes (`adjust_time`): inside a time-limited window the tablet records a `granted` or `taken` ledger entry for that window (a penalty takes at most what is left); outside one a bonus unlocks apps for that long and a penalty fails. Chores are worth bonus minutes: the child ticks one off on the tablet's Chores screen (once per chore and day), a guardian checks it on the dashboard, and approving sends `adjust_time` to the tablet it was ticked on. The bonus is recorded by that one tablet.

## Rules bundle

The device enforces from a JSON rules bundle the server sends on change: `revision`, global `always_allowed` and `always_blocked`, `app_groups`, and per child `schedules` (with `windows`), `always_allowed`, `always_blocked`, `app_limits`, `day_exceptions`, `temp_windows`, `calls`, `blocked_domains`, `allowed_domains` and `earning`, plus the device's `network` (`dns_filter`, `lockdown`), plus the device's `override_pin_hash` (PBKDF2, `PinHash.encode` format), `default_child_id` and `login_mode`. The server sends `rules.changed` over the device WebSocket after every change; the device then fetches `GET /rules?since=<revision>`. Field names match the tables in data-model.md. The engine is `agents/android/domain` (`ScheduleEvaluator`, `TimeAccount`, `Policy`, `UsageMeter`, `PinGuard`); the server will reuse the same rules for reconciliation.

When a flexible window with `allow_bank` ends and the child's config is bankable, the smaller of earned and unused time moves to the bank (`banked`). The tablet notices the end on its next tick (`banked` carries the window's ref, so it happens once). Spending is the child's choice, on every agent (Android now; Windows, macOS and iOS later must do the same): when a window that allows the bank has 2 minutes or less left (or has run out) and the child has banked time, the agent asks once per window "Use banked time?" with a slider from 0 to all of the bank. Nothing comes out of the bank then. Once the window's own time is used up, the agent draws from the bank a minute at a time (`bank_spent`), up to the chosen amount, as the time is used; a draw not used by the window's end goes back to the bank. The status notification and the locked screen offer "Use banked time" again, to choose more. A guardian can add to the bank (`banked` with no ref) or remove from it (`expired`, at most the balance) with `POST /children/{id}/time-bank`, which writes a ledger row with no device. A window is banked once per child: the server drops a second device's `banked` entry for a window another device already banked.

**Time is the child's, not the device's.** Window time, daily app limits and the bank are shared by all of a child's devices: if a child uses 20 of 60 minutes on one tablet, any other device shows 40 left in that window. Each device keeps its own ledger and adds `GET /api/device/v1/shared-time`: per child, the other devices' totals per window and kind over the last 3 days, their app time per day, and the whole bank (`bank_seconds`, which counts this device's entries up to `ledger_seq`; the device adds its newer bank entries). Devices fetch it at check-in, when the screen comes on, and on the `time.changed` event, which the server sends to the other devices after every upload with new ledger entries or usage and after a guardian changes a bank. While a child with limits uses a device its screen is on, it uploads every minute. Balances never go below 0. If devices were offline and the child went past a limit (by a minute or more, with another device's time counted in), the device reports it (`overuse` in the events upload: window ref, or `app:<package>/<day>` or `group:<id>/<day>`) and the server writes one `child.time_overused` warning per child and window to the activity log, raising its amount if a later report is larger, and sends the event to guardians. Override PIN entry locks for 30 s after every fifth wrong try, doubling each round up to 1 h.

## Offline

- The device caches the full rules bundle and the next 7 days of windows, plus pool balances.
- Events queue locally (Room) and upload in order on reconnect. The server ignores duplicates by (device_id, device_seq).
- Check-in at least every 20 minutes with the screen off and every 5 minutes with the screen on. Missed check-ins beyond `alerts.silentMinutes` (default 60) raise a "gone quiet" alert to admins (see server-config.md).

## Shared devices

`device_assignment.login_mode`:

- `default_child`: the device always runs as that child.
- `ask`: at unlock the device shows the children assigned to it; the child taps their name and enters a PIN or password if their credential kind requires one (`none` is allowed). The bundle carries each child's `credential_kind` and `credential_hash` (PBKDF2, same format as the override PIN) so the check works offline. The choice is forgotten at screen off; until a child is chosen, counted apps are blocked (`NO_CHILD`). Device Owner tablets open the picker directly; other tiers also get a full-screen notification, since Android may block background activity starts.

## Settings guard

Below Device Owner the child could open Settings and switch the accessibility service off, deactivate device admin, force-stop or uninstall the app. On every tier with accessibility, the service watches Settings, the package installer and accessibility apps: when such a screen shows the app's name it goes Back and Home and tells the child to ask a parent. It is lifted while rules are paused and for 10 minutes after the override PIN is entered in the app, so a guardian can still change those settings. Turning the guard's own service off is exactly what it prevents, so a parent who wants it off pauses first.

## Override PIN

Entering the device's override PIN pauses all restrictions for a chosen time (15 min, 1 h, until tomorrow) or opens admin mode. Admin mode is the only way to change server settings on the tablet, change control type, or release Device Owner. Uses are logged and reported.

## Notifications on the tablet

- A permanent notification says the device is managed and the screen can be viewed (non-dismissible under Device Owner on Android 14+, re-posted otherwise).
- Warnings at 10, 5 and 1 minutes remaining.
- A clear notice whenever a screenshot is taken or live share is running.
- Tapping the permanent notification opens "My time today": time left (or why apps are off), when the window ends or the next change, today's screen time with the top five apps, minutes earned and extra or taken by a parent, and buttons for earning, chores and asking for time. Built offline from the cached rules and ledger (`TodaySummary` in the domain module). Tablet settings and admin mode are one tap further.

## DNS filter

Per device, off by default (device window › Network). The tablet runs a local `VpnService` that carries only DNS: it owns 10.111.222.2/32 and fd00:7e:5::2/128, routes only the filter addresses 10.111.222.1 and fd00:7e:5::1, and sets them as the DNS servers. The agent itself is excluded from the VPN, so its HTTPS and WebSocket connections to the server never go through it, and it forwards allowed queries to the underlying network's own DNS servers. Blocked names (on a block list, with subdomains, and on no allow list; lists for every child plus the current child's) get 0.0.0.0 or :: for A/AAAA and NXDOMAIN otherwise. A rules pause lifts blocking. Every lookup with a current child is counted per (day, child, domain) and uploaded with the events. The packet and DNS handling is in `agents/android/domain/Dns.kt` (only the question is read; no DNS library is needed for that).

As Device Owner the app makes the filter always-on (optional lockdown), and on Android 10+ forces Private DNS to automatic and blocks changing it, and sets Chrome, Edge and Brave's `DnsOverHttpsMode` managed setting to `off`. Without Device Owner the child must accept Android's VPN prompt once (the app shows "Allow the DNS filter") and can turn it off. Android runs one VPN at a time, so the filter and a WireGuard tunnel can't run together.

## WireGuard tunnel

Per device, instead of the DNS filter: an admin pastes the tablet's wg-quick configuration in the device window's Network tab (kept sealed on the server, sent in the bundle only while the tunnel is on). The app adds itself to the `[Interface]` section's `ExcludedApplications` (`WireGuardText.excludeApp`; a config with `IncludedApplications` already leaves it out) and brings the tunnel up with the WireGuard library's userspace `GoBackend`, so the management WebSocket, check-ins and every other request to this server keep using the normal network. Device Owner makes it always-on with optional lockdown; the VPN owner app stays reachable under lockdown. Both VPN services live in the same package, so when Android's always-on starts either one, `NetworkControl.reapply` brings up whichever the settings ask for.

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

## Time zone

Windows are evaluated in the device's current time zone, so a trip or DST change keeps "4 to 8 PM" meaning local 4 to 8 PM. Where Device Owner allows, the device forces automatic time and time zone so the child can't change them.

## Time accounting

- Usage is measured on the device with the monotonic clock (`SystemClock.elapsedRealtime`), not wall time, so changing the clock gains nothing.
- Always-blocked apps (every child, or one child) are blocked whatever the window, and win over always-allowed. Essential apps (launcher, dialer, the agent) are never blocked; a rules pause lifts it like every other rule. The Locked screen says a parent turned the app off and offers neither earning nor asking for time.
- Only foreground time in apps that aren't always-allowed counts. Time inside the Themis earning screen never counts.
- Every change is a ledger entry (`used`, `earned`, `banked`, `bank_spent`, `granted`, `expired`) with a device sequence number. Balances are the sum of the ledger.
- Limits belong to the child, so two devices share one pool. Each device enforces from its own view and the server reconciles; a small overrun across two offline devices is accepted.

## Rules bundle

The device enforces from a JSON rules bundle the server sends on change: `revision`, global `always_allowed` and `always_blocked`, `app_groups`, and per child `schedules` (with `windows`), `always_allowed`, `always_blocked` and `earning`, plus the device's `override_pin_hash` (PBKDF2, `PinHash.encode` format), `default_child_id` and `login_mode`. The server sends `rules.changed` over the device WebSocket after every change; the device then fetches `GET /rules?since=<revision>`. Field names match the tables in data-model.md. The engine is `agents/android/domain` (`ScheduleEvaluator`, `TimeAccount`, `Policy`, `UsageMeter`, `PinGuard`); the server will reuse the same rules for reconciliation.

When a flexible window with `allow_bank` ends and the child's config is bankable, the smaller of earned and unused time moves to the bank (`banked`). Override PIN entry locks for 30 s after every fifth wrong try, doubling each round up to 1 h.

## Offline

- The device caches the full rules bundle and the next 7 days of windows, plus pool balances.
- Events queue locally (Room) and upload in order on reconnect. The server ignores duplicates by (device_id, device_seq).
- Check-in at least every 20 minutes with the screen off and every 5 minutes with the screen on. Missed check-ins beyond a threshold raise a tamper alert in the console.

## Shared devices

`device_assignment.login_mode`:

- `default_child`: the device always runs as that child.
- `ask`: at unlock the device shows the children assigned to it; the child taps their name and enters a PIN or password if their credential kind requires one (`none` is allowed). The bundle carries each child's `credential_kind` and `credential_hash` (PBKDF2, same format as the override PIN) so the check works offline. The choice is forgotten at screen off; until a child is chosen, counted apps are blocked (`NO_CHILD`). Device Owner tablets open the picker directly; other tiers also get a full-screen notification, since Android may block background activity starts.

## Override PIN

Entering the device's override PIN pauses all restrictions for a chosen time (15 min, 1 h, until tomorrow) or opens admin mode. Admin mode is the only way to change server settings on the tablet, change control type, or release Device Owner. Uses are logged and reported.

## Notifications on the tablet

- A permanent notification says the device is managed and the screen can be viewed (non-dismissible under Device Owner on Android 14+, re-posted otherwise).
- Warnings at 10, 5 and 1 minutes remaining.
- A clear notice whenever a screenshot is taken or live share is running.

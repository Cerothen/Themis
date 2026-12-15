# API

One API serves the web UI and anything else. It is defined in Go with Huma v2, which generates OpenAPI 3.1 at `/api/openapi.yaml` and docs at `/api/docs`. The generated spec is committed at `server/openapi/openapi.yaml`, CI fails if it is stale, and the web client is generated from it.

## Conventions

- Base paths: `/api/v1` (guardians), `/api/device/v1` (devices).
- JSON, camelCase fields, RFC 3339 timestamps, ULID ids.
- Errors: RFC 9457 problem details (Huma default).
- Lists: `?limit=&cursor=` with `nextCursor` in the response.
- Partial updates with `PATCH` (JSON merge patch). Small documents that are edited as a whole (a child, a schedule with its windows, an app group, a package list) are replaced with `PUT`.
- Every endpoint declares the minimum role in its OpenAPI operation (`x-themis-role`).

## Guardian API outline (`/api/v1`)

| Area | Endpoints |
| --- | --- |
| Session | `GET /auth/providers`, `POST /auth/login`, `POST /auth/logout`, `GET /auth/oidc/start`, `GET /auth/oidc/callback`, `GET /me` |
| System | `GET /system/version`, `GET /system/capabilities` (the matrix), `GET /system/backup?media=` (admin; .tar.gz, see server-config.md), `GET/PATCH /settings`, `GET/PATCH /branding` |
| Guardians | `GET/POST /guardians`, `GET/PATCH/DELETE /guardians/{id}` (PATCH also sets `color`), `PUT /guardians/{id}/children` (which children a non-admin looks after) |
| Children | `GET/POST /children`, `GET/PUT/DELETE /children/{id}`, `GET /children/{id}/balance` (planned) |
| Schedules | `GET/POST /schedules` (every schedule; `childIds` on each), `GET/POST /children/{id}/schedules`, `GET/PUT/DELETE /schedules/{id}` |
| Earning | `GET/PUT /children/{id}/earning`, `GET /children/{id}/questions/attempts` (prompt, expected and given answer of each) |
| App groups | `GET /apps` (every app seen on any device, for pickers), `GET /apps/{package}/icon` (PNG, 404 until uploaded), `GET/POST /app-groups`, `PUT/DELETE /app-groups/{id}`, `GET/PUT /always-allowed` (every child), `GET/PUT /children/{id}/always-allowed`, `GET/PUT /always-blocked`, `GET/PUT /children/{id}/always-blocked`, `GET/PUT /children/{id}/app-limits` (daily minutes per app or group) |
| Devices | `GET /devices`, `GET/PATCH/DELETE /devices/{id}`, `GET /devices/{id}/capabilities`, `GET /devices/{id}/apps`, `GET/PUT /devices/{id}/assignment`, `GET /devices/{id}/pin` (audited), `POST /devices/{id}/pin/rotate` |
| Profile pictures | `GET/PUT/DELETE /children/{id}/avatar` (PUT takes PNG, JPEG, GIF or WebP up to 8 MiB; stored as a 256 x 256 PNG of the middle square, metadata dropped) |
| Commands | `POST /devices/{id}/commands` (lock, suspend app, install, uninstall, screenshot, start live share, pause restrictions, sync now, set_lock_password, ring and stop_ring (find my tablet), locate (one fresh fix), message (payload title, body, fullScreen; the web sends one per tablet for a blast)), `GET /devices/{id}/commands` (payload secrets such as a screen lock password are never returned; the server drops them once the device answers); a command for a tablet with no live connection also wakes it if it has a wake target. `POST /devices/{id}/wake` wakes it on request. Devices carry `connection` (online, asleep = missed at most two check-ins, offline) and `wake` (fcm, unifiedpush) |
| Custom games | `GET/POST /custom-games` (upload raw .tar, admin), `DELETE /custom-games/{id}/versions/{version}` (409 while sessions refer to it), `POST /custom-games/{id}/versions/{version}/replay-url` (signed, 1 h), `GET /custom-games/sessions` (with spec 2.0 score, maxScore, stars, durationMs, telemetry), `GET/PUT /children/{id}/custom-games`, `DELETE /children/{child}/custom-games/{id}/state` (reset saved progress, admin); upload also takes a .zip holding one .tar; package files for replays under `/api/replay-assets/` (signed path, strict CSP). See custom-games.md |
| Enrollment | `POST /enrollment-tokens`, `GET /enrollment-tokens/{id}/qr`, `GET /downloads/apk` (release status and version), `PUT /downloads/apk` (admin: upload a new release; same package ID required), `POST /downloads/apk/stamped`, `GET /app` (outside /api/v1 and public: the plain current release for a tablet browser to install; supports ranges; 404 when none; behind forward-auth, exempt this path), `GET /guides/{id}` (onboarding text + filled-in commands) |
| App library | `GET /apks`, `POST /apks` (admin, raw APK; same package and version replaces), `DELETE /apks/{id}` (admin). Install with command `install_app` `{"apkId"}` (admin; the server adds package, version, sha256, size and minSdk to the payload); remove with `uninstall_app` `{"package"}` (admin). Device downloads `GET /api/device/v1/apks/{id}`. Silent as Device Owner, otherwise the child confirms from a notification |
| Time | `POST /children/{id}/adjust-time` (`minutes` -240 to 240 in quarter minutes, optional `deviceId` and `note`): bonus or penalty on one tablet, by default the one the child is using now, else their only assigned tablet (409 if neither). Queues an `adjust_time` command; tablets keep separate ledgers, so it applies on that tablet only |
| Notifications | `GET /push/key` (VAPID public key), `PUT /push/subscriptions` (a browser's PushSubscription; https endpoints only), `DELETE /push/subscriptions?endpoint=`. Approvers and admins get a Web Push for each new request for more time |
| Calls | `GET/PUT /everyone/calls`, `GET/PUT /children/{id}/calls` (`restrictIncoming`, `restrictOutgoing`, `allCalls`, `unknownCalls`, `numbers`; child: `useEveryone`, read-only `everyoneNumbers`), `GET /reports/calls?child=&device=&days=`. Event `call.emergency` |
| Time bank | `GET /time-bank?child=` (one bank per child, shared by all their devices: `seconds`, `minutes`), `POST /children/{id}/time-bank` (`minutes` −1440 to 1440 in quarters, `note` shown on the child's current device; approver; returns the new balance and sends `time.changed` to devices). Devices: `GET /api/device/v1/shared-time` (the children's time from their other devices; see rules-and-time.md), `overuse` in `POST /api/device/v1/events` |
| Temporary windows | `GET /temp-windows?child=&hours=24`, `POST /children/{id}/temp-windows` (`mode`, `minutes` 1 to 10080, `limitMinutes`, `allowEarning`; approver), `PATCH /temp-windows/{id}` (`endsAt`; a past time ends it now). Event `temp_window.changed`. Tablets upload their own in the events body as `temp_windows` |
| Chores | `GET/PUT /children/{id}/chores` (`items`: name, `minutes` 0.25 to 240 in quarter minutes, `days` 1 = Monday … 7, empty = every day; keep `id` to keep history), `GET /chore-checks?all=`, `POST /chore-checks/{id}/decision` (`approve`; approving queues `adjust_time` with the bonus to the tablet it was ticked on). Events `chore.done`, `chore.updated`; Web Push to approvers on each tick |
| Time requests | `GET /time-requests?all=`, `POST /time-requests/{id}/decision` (`approve`, optional `minutes`); events `time_request.created` and `time_request.updated` |
| DNS filter | `GET/PUT /devices/{id}/network` (`dnsFilter`, `wireguard`, `wireguardConfig` (wg-quick text, shown to admins only; omit to keep), `lockdown`; admin to change; the two VPNs exclude each other), `GET/PUT /domain-rules` (every child), `GET/PUT /children/{id}/domain-rules` (`blocked`, `allowed`; cleaned, a domain covers its subdomains, allow wins) |
| Exception days | `GET /day-exceptions?child=&past=`, `POST /day-exceptions`, `PUT/DELETE /day-exceptions/{id}` (admin to change) |
| Everyone | `GET/PUT /everyone/earning` (for children without their own; `DELETE /children/{id}/earning` returns a child to it; child earning answers `inherited`), `GET/PUT /everyone/app-limits` (a child's limit on the same app or group wins), `GET/PUT /everyone/network` (`dnsFilter`, `lockdown`; `DELETE /devices/{id}/network` returns a device to it and drops its tunnel; device network answers `inherited`). Always allowed/blocked apps and websites for everyone are under their own paths and add to a child's lists |
| Reports | `GET /reports/usage?child=&days=` (screen time per child and day, top 15 apps), `GET /reports/web?child=&host=&days=` (latest pages, newest first, and the 25 most visited sites), `GET /reports/domains?child=&q=&blocked=&all=&days=` (domains looked up through the DNS filter per child and app (`app`, `appLabel`; empty before Android 10), most looked-up first; domains matching a hidden pattern are left out unless `all`), `GET/PUT /reports/domains/hidden` (`patterns`, admin to change), `GET /reports/learning?child=&days=` (per child and question type: answered, correct, skipped, earned, average time), `GET /screenshots`, `GET /screenshots/{id}`, `GET /devices/{id}/live/frame` (newest live frame; fetching keeps the share alive) |
| Push | `GET /push/vapid-key`, `POST/DELETE /push/subscriptions` |
| Audit | `GET /audit?before=&limit=&q=` (admin): the activity log, newest first, with actor and target names resolved. Every successful change under `/api/v1` by a signed-in guardian is logged by middleware under its operation id and path `{id}`, unless the handler logs a more specific action (for example `device.command.lock`, `device.pin.view`). Sign-in, setup and push subscriptions are not logged. Kept 365 days |
| Live | `GET /ws` (WebSocket) |

## Device API outline (`/api/device/v1`)

| Endpoint | Purpose |
| --- | --- |
| `POST /enroll` | Enrollment token + public key in, device id + server info out |
| `POST /auth/challenge`, `POST /auth/token` | Short-lived access token from a signed challenge |
| `POST /checkin` | Status, tier, capabilities, battery, time zone; returns pending command count and rules version |
| `PUT /now` | Who uses the tablet, state (`screen_off`, `choose_child`, `no_rules`, `paused`, `locked`, `limited`, `unlimited`), time left and app in front. Sent on change, time left at most once a minute, and every 10 minutes regardless. Shown as `now` on `GET /devices`; event `device.now` |
| `GET /rules?since=` | Rules bundle for the assigned children (schedules, groups, allowed apps, earning config, PIN hash); 304 when `since` is the current revision |
| `POST /events` | Batch upload with device sequence numbers. `ledger` (time entries), `attempts` (earning questions) and `usage` (per-app day totals) `web` (pages seen in a browser address bar) and `dns` (DNS filter lookups per domain, child and day, absolute totals); all resend-safe. Planned: audit events |
| `POST /commands/{id}/ack` | Command result |
| `POST /location` | Latest location (lat, lon, accuracyM, provider, at); only the newest is kept |
| `GET /custom-games/{id}/versions/{version}/package`, `POST /custom-games/sessions`, `GET/PUT /custom-games/{id}/state?child=` | Custom game package download (check SHA-256), session upload, and a child's saved game state (newest `updatedAt` wins); see custom-games.md |
| `PUT /wake`, `DELETE /wake` | Register or drop the wake target: `{kind: "unifiedpush", target: endpoint, p256dh, auth}` or `{kind: "fcm", target: token}`. The check-in answer's `wake` says what the server accepts (`unifiedPushVapid`, `fcm` app values) and what it holds (`registered`) |
| `GET /children/{id}/avatar` | Profile picture of a child this device may use (the bundle's `avatar` hash says when it changed) |
| `POST /screenshots?command=` | Upload a JPEG or PNG (max 8 MiB) answering a `screenshot` command; the guardian sees a `screenshot.created` event |
| `POST /chores/{id}/done`, `GET /chores/done?child_id=&day=` | The child ticks a chore for a local day (once per chore and day; again returns the same tick); the tablet reads each tick's status for its Chores screen |
| `POST /time-requests` | "Ask for more time" (`child_id`, `minutes` 5 to 240, `reason`); asking again while pending returns the same request |
| `PUT /apps` | Installed-app list (package, label, version, system, launchable); sent at check-in when it changes. Answers `missingIcons`: launchable apps the server has no icon for |
| `PUT /apps/{package}/icon` | 96 px PNG launcher icon (at most 64 KiB) for an app in this device's list |
| `POST /live/frame` | One live-share JPEG; answers `keepSharing`, false once no guardian fetched a frame for 30 s. `DELETE /live/frame` says sharing stopped |
| `GET /app/latest` | Release APK metadata for self-update: package, versionCode, versionName, sha256, size, minSdk (404 when none) |
| `GET /app/apk` | The release APK itself |
| `GET /ws` | WebSocket |

## WebSocket messages

JSON envelopes `{ "type": "...", "id": "...", "data": { ... } }`.

- Server to device: `command`, `rules.changed`, `ping`.
- Device to server: `ack`, `event.batch`, `status`, `pong`, `live.frame` (live share).
- Server to guardian UI: `device.status`, `device.usage`, `device.silent`, `device.back`, `device.location`, `device.updated`, `child.updated`, `chore.done`, `chore.updated`, `time_request.created`, `command.updated`, `alert`, `live.frame`.

Live screen frames travel over the WebSocket at first; WebRTC (pion on the server) is an option if frame rates need to rise.

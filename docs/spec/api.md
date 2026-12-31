# API

One API serves the web UI and anything else. It is written in Go with Huma v2, which generates OpenAPI 3.1 at `/api/openapi.yaml` (docs at `/api/docs`). The generated file is committed at `server/openapi/openapi.yaml`, CI fails when it is stale, and the web client's types come from it. **The OpenAPI file is the reference for fields; this page is the map.**

## Conventions

- `/api/v1` is for people (session cookie or access token), `/api/device/v1` for devices.
- JSON, camelCase, RFC 3339 times, ULID ids. Errors are RFC 9457 problem details. A refused field is listed in `errors` with its `location` (`body.items[3].limitMinutes`) and a code as `message` (`required`, `duplicate`, `limit_minutes`, …), which clients translate.
- **Entities** all work the same way: `GET` (list with `os`, `kind`, `q`), `POST`, `GET/PUT/DELETE /{id}`, `PATCH ?ids=` for one change to many, `DELETE ?ids=`, and `GET /{id}/usage` for what links to it. Each has `name`, `note`, `color`, who made and changed it, and `usedBy`. Deleting removes the links to it.
- **Edit locks:** a `PUT` from a session needs the item's lock (`POST /locks`), which lasts 10 minutes (a setting) and is renewed by the editor while the person is active. Administrators can take one over. A token may save when nobody else holds the lock.
- Every answer below `/api/v1` has the version of the server's web app in `X-Web-Build` (a hash; missing in a server built without it), so that an open page knows when it is out of date. See [web-ui.md](web-ui.md#updating-itself).
- Permissions are in `shared/permissions.yaml`; see [auth.md](auth.md).

## For people (`/api/v1`)

| Area | Paths |
| --- | --- |
| Sign-in | `/auth/config`, `/auth/first-run`, `/auth/login`, `/auth/logout`, `/auth/oidc/*`, `/me`, `/me/password`, `/me/sessions`, `/me/tokens` |
| Entities | `/children`, `/devices` (no create), `/policies`, `/software-groups`, `/hardware-groups`, `/wifi-groups`, `/domain-groups` (`/{id}/refresh`), `/phone-groups`, `/schedules`, `/holidays`, `/places`, `/games`, `/game-groups`, `/earnings` (`/mix`: what applies to each game of a list), `/chores`, `/users` (`/builtin`, `/{id}/password`), `/groups` |
| Child | `/children/{id}/policies`, `/credential`, `/avatar`, `/time` (read; give or take `seconds` for `now` or the `bank`), `/temp-windows`, `/export`, `/data` (delete what was collected) |
| Device | `/devices/{id}/policies`, `/assignment` (default children, and the child and app list of each account), `/status` (everything it reports), `/apps`, `/pin`, `/pin/rotate`, `/commands` (sent to a device; with several user accounts the server picks which carries it out, 409 `switch_user` when the one on the screen can't), `/wake` (a push so that it connects now; the answer says `online`, `sent`, `no_target` or `failed`), `/screenshots`, `/live` (the newest picture with its number in `X-Frame`; `?wait=true&after=` answers as soon as there is another one), `/live/ws` (the same over one connection, used by the web app), `/live/input`, `/logs` (debug builds), `/locations`, `/transfers`, `/uploads`, `/wireguard`; `DELETE ?pin=` is force delete |
| Adding devices | `/enrollments` (ticket), `/enrollments/app` (app with a ticket built in), `/reconnect-requests`, `/agents` (packages), `/signing-key` (the key every app is signed with), `/app-id` (the name this server gives the Android app) |
| Requests | `/requests`, `/requests/time/{id}`, `/requests/apps/{id}`, `/requests/chores/{id}` |
| What applies | `/settings/registry`, `/templates`, `/policies/{id}/export`, `/policies/import` (a file or a template; missing building blocks are created, same names reused), `/preview` (`active` names the triggered policies that count as met; without it those the device reports), `/capabilities`, `/live` (who is using what right now) |
| Custom games | `/custom-games` (`/{id}/active` chooses the version devices get), `…/versions/{version}/package` (a .zip to change and upload again), `/custom-games/sessions`, `…/versions/{version}`, `…/replay-url`, `/children/{child}/custom-games/{id}/state` |
| Notifications | `/notify/services`, `/notify/targets` (`/{id}/test`), `/notify/push` (the key a browser needs to subscribe; the result is saved as a target of the service `browser`) |
| Reports | `/reports/usage` (`childId` can repeat: the children are added up; parts of the system are marked `system`), `/reports/app-times` (when apps were in front, and whether time was counted, at most 20,000; and which policies and windows applied when), `/reports/activity` (web, domains, calls), `/reports/learning`; `/screenshots/{id}`, `/apps` (software seen on the devices, `os` for one system), `/apps/{id}/icon` (204 when there is none), `/maps`, `/maps/search` |
| Setup | `/setup` (`state`: `new`, `started`, `done`; and what the examples made), `/setup/examples` (`POST` makes the starter policies and an example child, device and chores, 409 `not_empty` once there is a child or a device; `DELETE` removes the child and the device); administrators |
| Server | `/settings/server`, `/settings/sign-in` (`/oidc`, `/oidc/test`, `/forward-auth`; administrators), `/updates` (`/check`, `/settings`, `/install`, `/agents`; administrators), `/retention`, `/ca`, `/ca/rotate`, `/backups` (`DELETE /{id}` for administrators), `/health`, `/audit`, `/permissions`, `/locks` |
| Live | `/ws`: events that tell the page to fetch again; data always comes from REST |

Outside the API and public: `/app`, `/app/{os}`, `/healthz`. `/api/replay-assets/…` serves custom game files from signed links that last an hour.

### Commands

`POST /devices/{id}/commands` with `kind` and `payload`. It is queued, sent at once to a connected device, or the device is woken. `GET …/commands/{command}` has the answer. `find_nearby` answers with `{bluetooth: [{name, address, paired, connected}], wifi: {name, address}, networks: [{name, address}]}` (`networks` are those in range), for choosing a trigger.

| Permission | Kinds |
| --- | --- |
| `devices.command` | `lock`, `unlock_screen`, `sync`, `pause_restrictions {minutes}`, `resume_restrictions`, `ring`, `stop_ring`, `set_volume {percent}` (0 to 100, once; the device stops at its limit), `locate`, `message {title, body, fullScreen}`, `suspend_app`, `unsuspend_app`, `uninstall_app {package}` (409 `own_app` for the app that manages the device; suspending the push app that wakes it is 409 `wake_app`), `update_app`, `set_lock_password {password}` (administrators) |
| `devices.screen` | `screenshot`, `start_live_share {control, sound, pause, viewer, takeOver}` (`control` needs the permission `devices.control` too, and `pause` needs `control` and `devices.command`), `stop_live_share {viewer}` |
| `devices.logs` | `start_logs` |
| `devices.files`, `devices.files.write` | `file_list {path}` (Windows: `C:/Users`, `/` for the drives); `file_delete`, `file_mkdir` |
| `devices.install` | `install_app {source, id, name}`, `package_search {manager, query}`, `package_update`, `package_uninstall {manager, id}`, `install_manager {manager}`, `backup_app {package}`; `package_list` needs only `devices.view` |
| `devices.terminal` | `start_terminal`, sent by `POST /devices/{id}/terminal` |
| `devices.enroll`, `devices.remove` | `create_user {name}`; `remove_user {key}` |
| `devices.remove`, `devices.erase` | `offboard`; `wipe` |

The server queues these itself: `rotate_pin`, `answer_time_request`, `adjust_time`, `allow_install`, `file_get`, `file_put`.

#### Installs

`install_app {source, id, name}` checks `id` by its source: `file` (an uploaded `/app-files` entry of the device's system; the server adds its name, SHA-256 and arguments), `play` (a package id), `appstore` (a number), `winget`, `chocolatey`, `unigetui` (a package id that never starts with a dash, since it stands on a command line). The device fetches a file from its own signed `/app-files/{id}`, which only answers while such a command waits, and checks the SHA-256.

`/app-files` is the software library (`devices.install`): uploaded installers (`POST`, 2 GiB each, in `apps/` of the data directory; the kind follows from the ending) and entries of a store or package manager (`POST /app-files/store {source, storeId}`). `PUT /app-files/{id}` changes name, program id, version and arguments. Entries of one system with the same program id, else the same name, are versions of one software; exactly one is active (`PUT /app-files/{id}/active`), at first the first, and it is deleted last. `install_app {source: "file"}` takes any entry and sends the device its real source. `POST /app-files/push {fileIds, deviceIds}` sends each to each device and answers for every pair, `{fileId, deviceId, command, error}`. `GET /apps` marks what the library holds (`stored`, `storedVersion`).

`backup_app {package}` (Android) copies an installed app into the library. The server takes only an app the device lists, and never the one that manages it. The device sends the installer to `PUT /app-backups/{command}?offset&total` of the device API in parts of 1 MiB (2 GiB in all): an app of one file as its `.apk`, any other as an uncompressed `.apks` with `base.apk` and `split_*.apk`, so with every part the device has and the maker's own signatures. The answer says how much has arrived; offset 0 starts again. The command's result carries the `sha256`; before the command ends the server compares it, checks that the file holds the package that was asked for, and adds it like an upload. The result people see has `fileId` and `message`. The same file again gives the entry that is there. The parts of a device's Google Play installation fit its own processor; a device with another one refuses the file with a message.

`GET/PUT /devices/{id}/software-groups` names the software groups whose apps have to be on a device; `GET /devices/{id}/required-software` says how far each app is. The server works the difference out from the device's own app list and queues `install_app` itself (`required` in its payload, `server` in the activity log), so device apps need to know nothing of it: when a device sends its app list, when a group, a link or the library changes, and hourly. It takes the active entry of the library with that program id, else Google Play on Android. A new store such as F-Droid is one more entry in `sources` of `internal/appfiles` with the device's side of it. A missing app is asked for again after 1 hour, doubling up to 24; an update once for each file; on iOS each app once.

`package_list` answers `{managers: [{id, installed, error}], packages: [{manager, id, name, version, available, apps}]}` and `package_search` `{packages}`. The list has every installed program once: with its package manager, or with the manager `manual` and the id `ARP\<key>` when only Windows' own list (Installed apps) has it; `uninstall_app {package}` takes such an id. `apps` are its ids in the device's list of apps, with which the web app makes one table of both. The web app asks when the Apps tab opens and the last answer is older than an hour or than the last install. A UniGetUI id is `manager/id`, such as `npm/typescript`.

`GET /devices/{id}/apps` has a `state` for what can't be used at the moment: `suspended` (by a parent's command), `blocked` (by the rules), `disabled` (turned off on the device).

#### Terminal

`POST /devices/{id}/terminal {cols, rows, elevate}` opens a session and sends `start_terminal`. Both sides only call the server, which keeps the last MiB in memory: the web app reads `GET /terminals/{id}/output?after=` and writes `POST /terminals/{id}/input {data, size}`, the device mirrors this under its own prefix with signed answers. Each `GET` waits up to 20 s. Bytes are Base64, and positions make a repeated request harmless. The device's web socket isn't used, because what it brings isn't signed.

Only the user who opened a session can use it. It ends when either side closes it, when nobody read its output for a minute, or when the device didn't start it within two. Opening and closing are in the activity log; what is typed is not. `line` says that the shell has no terminal of its own: the web app then edits and echoes whole lines, and sends Ctrl+C as the line `\x03`, which the device turns into a signal.

`elevate` (Android) asks for the rights of adb also while the rules block debugging. The app then lifts only that block, for as long as its own connection is open (`LocalAdb.open`, counted, put back at the next start if the app was ended). There is no fall back to a plain shell: the session ends with a reason such as `adb_no_wifi`, and the web app keeps the plain session it had until the new one is there. The log entry has `rights: adb`. `rights` in the output says what an Android shell may do: `app`, `adb`, or `root` where a parent gave the app root (`Root.works`); that one opens first, without asking anybody.

Android's shell runs `pm`, `am`, `cmd`, `svc` and `rm` through a small script (`ShellGuard`) that refuses what would remove, reset or stop the app or its push app, or turn Wi-Fi off. It looks at the finished arguments on the device, not at key presses, and takes the app's own package name at run time. It guards against slips and is no security boundary: whoever has `devices.terminal` can call `/system/bin/pm`.

The command carries `prompt`, the product's and the device's name reduced to letters, digits and `._-`, such as `themis@Kitchen-tablet`. The device's shell starts each prompt with a symbol for its kind and an arrow: `🤖 ❯ themis@Kitchen-tablet:/storage/emulated/0 # `. The symbols are 🤖 for Android's shell with adb's rights, 📱 for one with only the app's rights and ⊞ for PowerShell on Windows.

### Live view

`GET /devices/{id}/live/ws` is a WebSocket. The server sends each new picture as a binary message: JPEG, or with `?tiles=1` what changed since the last one (see below). The viewer answers each with `{"type":"next"}`; at most two are on their way, so a slow viewer skips pictures. `{"type":"input","data":…}` takes the same body as `POST …/live/input`, and `{"type":"input_failed","error":…}` comes back only when it didn't work. The permissions are checked again every 10 seconds.

**Sound** is off until somebody asks for it, which takes two things: `start_live_share` with `sound: true` has the device send it, and `{"type":"sound","on":true}` on the viewer's WebSocket has the server pass it on to that viewer. Without `sound` in the command a running live view keeps what it has, so a second viewer doesn't switch it off for the first. Sound comes as binary messages too: `SND1`, the samples per second (4 bytes, lowest first), then the samples (one channel, 16 bits, lowest byte first), about a tenth of a second in each. Silence isn't sent, only a message without samples every 2 seconds, so a viewer can tell a quiet device from one that sends no sound. The server keeps the last 20 messages, in memory only; whoever is further behind loses the oldest. Sound doesn't keep a live view going.

**The screen.** `control: true` has the device turn its screen on and keep it on until control ends; `control: false` leaves it as it is. A command for a device that isn't connected sends a wake-up, like every other.

**Who is in control.** One viewer at most is. A live view gives itself a random name (`…/live/ws?viewer=NAME`) and sends it along in its commands: `start_live_share {control: true, viewer}` takes control, or answers 409 `in_control` while another connected viewer has it; `takeOver: true` takes it away. `control: false`, `stop_live_share {viewer}` or 5 seconds without a connection give it up. The server puts together what the device gets from what all viewers need: somebody who only watches takes nothing from whoever is in control, and the device stops sharing only when the last viewer leaves. Input counts only from the viewer in control (`not_in_control`). Each viewer gets `{"type":"state","viewers","controller","mine","paused"}` at first and with every change. All this is in memory (`live.Rooms`). Commands without `viewer`, from a program, work as long as nobody else is in control.

**Pausing the rules.** `start_live_share` with `control: true, pause: true` lifts the rules on the device for as long as it is controlled. The device ends it by itself, without a message from the server: when the live view ends for any reason (30 seconds after the server is out of reach at the latest), when a command comes with `control: false` (the server sends that as soon as nobody is in control), on `resume_restrictions`, and after a restart, because it is never stored. Without `pause` in the command it stays as it is. Pausing needs `devices.command`: when somebody without it takes over, the pause ends, and a viewer who loses that permission or `devices.control` while in control loses the pause or control within 20 seconds.

The device sends its first picture with `POST /live/frame`. When the signed answer says `socket`, the next ones go as binary messages over its own WebSocket, each answered with `live_ack {keepSharing}`. Those answers aren't signed, so one picture every 10 seconds still goes as a request. Sound goes only over that WebSocket and gets no answer.

**Pictures in parts.** Only what changed on the screen is sent. A share begins with a whole picture as JPEG. When the signed answer to it says `tiles`, later messages, over the WebSocket or as `application/octet-stream` in `POST /live/frame`, hold the 60 × 60 pixel tiles that changed. Numbers have the lowest byte first:

| Bytes | |
| --- | --- |
| 4 | `TIL1` |
| 4 | CRC-32 of the JPEG of the whole picture that this builds on |
| 4 | How many such messages came since that picture, this one included |
| 2 + 2 | Width and height of the whole picture |
| … | Any number of parts: how many tiles (2), their numbers in ascending order, counted by rows from the top left (2 each), the length of the JPEG (4), the JPEG |

- The JPEG of a part has the tiles in rows of up to 16. Each has a place of 64 × 64 pixels that shows the screen from 2 pixels left of and above the tile, moved inwards where that would leave the picture. Only the tile itself is drawn. The rest keeps the colours of tiles that aren't neighbours on the screen apart: JPEG stores colour in blocks of 16.
- A message without parts (16 bytes) says that nothing changed; it goes out every 3 seconds. A server without `tiles` gets the whole picture for that.
- The device sends a whole picture again when the size or the quality changes, when more than half of the tiles changed, after a message that failed, and when an answer says `whole`. The server says that when it lacks the picture or a message in between, and when the parts have become much larger than a whole picture. A message that arrives twice is ignored.
- The server never unpacks pictures to pass them on. It keeps the last whole picture and every part that isn't fully replaced by later ones (`live.Frames`). So a viewer that comes later, or skipped pictures, gets one message with all it lacks. For viewers the first two numbers are 0, and a part of 0 tiles is a whole picture. One that can't read a message answers `{"type":"next","whole":true}`. For `GET /devices/{id}/live`, and for viewers without `tiles=1`, the server puts the picture together.
- Size and quality follow how long pictures take. Small parts count only when they are slow. After 3 seconds with little change the device tries the next better step, so a still screen gets sharp; a try that was too much is repeated ever later, up to 48 seconds.

The code: `agents/windows/tiles`, `LiveScreen` and `LivePace` on Android, `server/internal/live/tiles.go`, `web/src/lib/liveTiles.ts`.

### Device logs

The app keeps a detailed log of what it does and why. `start_logs` asks the device to send it: first everything it kept, then new lines about once a second to `POST /api/device/v1/logs`. `GET /devices/{id}/logs?epoch&after` returns the lines after a position; a new `epoch` means that the device started over. Reading keeps the device sending, and it stops 30 seconds after the last read. The server holds at most 4 MB per device, in memory only. The device says in its status that it keeps a log (`logs`, `keepsLog` in `GET /devices/{id}/status`). Release builds from before they did have none, and every one of these calls answers 409 `no_log`.

### Files

`/devices/{id}/transfers` asks the device for a file, `/uploads` sends one. Contents pass through the server in 1 MiB chunks with a SHA-256 check and are deleted after 24 hours. Every access is logged. On Android 11 and later other apps' private folders stay hidden.

## For devices (`/api/device/v1`)

Every request carries `X-Request-Nonce`. Every answer carries `X-Themis-Time`, `X-Themis-Nonce` and `X-Themis-Signature`; see [auth.md](auth.md).

| Path | Purpose |
| --- | --- |
| `GET /server-identity`, `POST /enroll`, `POST /session`, `POST /cert/renew` | Certificates and sessions |
| `POST /checkin` | Status, tier, capabilities; answers with the revision, waiting commands, versions, wake-up setup |
| `GET /bundle`, `GET /lists/{hash}` | Rules; domain lists |
| `GET /commands`, `POST /commands/{id}/result` | Commands. The WebSocket only hints that some are waiting |
| `POST /users/ticket` | An enrolment ticket for the app in another account of this device |
| `POST /ledger`, `GET /shared` | Time entries up, the child's totals over all devices down, without what this device used at the same moment, and the `windows` that began in the last days |
| `POST /events` | Batches of `usage`, `app_time` (when the handshake says `appTimes`), `dns`, `web`, `call`, `time_request`, `chore_done`, `app_request`, `location` (`history` adds it to the trail), `place`, `overuse`, `earning_revoked`, `server_untrusted` and `home_failed`. Repeats are ignored |
| `PUT /now` | Who uses it, time left, app in front, and the policies whose triggers are met (`activePolicies`; only to a server whose handshake says `triggersNow`) with the triggers that were met (`metTriggers`, `triggersMet`) |
| `PUT /temp-windows`, `DELETE /temp-windows/{id}` | Temporary windows started on the device |
| `POST /sign-in/check` | Whether a child's sign-in or the device PIN is right now; 5 wrong ones a minute |
| `PUT /children/{id}/credential`, `GET /children/{id}/avatar` | A child's own new sign-in (hash only); their picture |
| `GET /logo`, `GET /branding/{wordmark\|background}` | The server's own pictures; the bundle's `device.branding` has their hashes |
| `PUT /apps`, `PUT /apps/{package}/icon` | Installed apps; `home` marks those that can be the home screen |
| `POST /logs` | Log lines while somebody reads them |
| `POST /screenshots`, `POST/DELETE /live/frame`, `GET/PUT /transfers/{id}` | Screen and files |
| `GET /custom-games/{id}/versions/{version}/package`, `POST /custom-games/sessions`, `GET /custom-games/states?childId=`, `GET/PUT /custom-games/{id}/state` | Custom games; a child's saved progress in all of them, or in one (empty and from 1970 when there is none) |
| `GET /app/latest`, `GET /app/package` | Updates |
| `PUT/DELETE /wake` | Wake-up address (UnifiedPush or FCM) |
| `GET /ws` | Hints (`command`, `rules.changed`, `time.changed`) live input, and the pictures and sound of a live view |

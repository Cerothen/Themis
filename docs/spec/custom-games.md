# Custom games (.tar packages)

What a package holds, what a game may do and how it talks to its host is in [game-packages.md](game-packages.md) (3.0). This file is how Themis runs them. The older specs, as the Themis team wrote them, are [1.0](custom-games-source.md) and [2.0](custom-games-source-v2.md).

- **One host script**, `shared/games/host.js`, is loaded first in every game, on the tablet and in the console viewer (the server copies it with `go generate`, the app adds `shared/games` to its assets). It defines `window.MDMBridge`, maps game-posted `MDM_*` messages onto it, and delivers host commands to `window.MDM.<method>` when defined, else as a posted message, never both. Calls that wait for an answer carry an id and get `MDM_REPLY`.
- **Arcade games** don't earn time unless an earning profile allows free-time games. While one runs the agent counts it as the app `arcade:<id>`, so it uses window time and stops when a block applies.
- **Saved state** per child and game is in `custom_game_state`; the newest `updatedAt` wins. Devices fetch it when a game screen opens and send unsent saves then, after each save and at check-in.

## Server

- Upload: `POST /api/v1/custom-games`, needs `learning.edit`, raw `application/x-tar`, at most 20 MB. `internal/games` reads the archive and checks it:
  - Only plain files and folders are accepted: no links or devices, no absolute paths, no `..`, and no backslash or NUL in names.
  - One wrapper folder is stripped when `manifest.json` is not at the top.
  - At most 1000 files and 15 MB unpacked.
  - `manifest.json` and `index.html` are required.
  - Only id, name, version, grades and unusable settings can be refused. Everything else that looks wrong becomes a note on the version (`internal/games/manifest.go`), and so do file references that won't load (`refs.go`).
  - A `.zip` holding exactly one `.tar` is unwrapped first; the hash is the `.tar`'s.
- `packageHash` is the SHA-256 of the uploaded bytes. The file is stored as `dataDir/games/<hash>.tar` and also unpacked into `dataDir/games/unpacked/<id>/<version>/` for replays. Uploading the same id and version again with other bytes is refused (409); the same bytes are accepted as is.
- Permissions (`internal/games/permissions.go`): `custom_game.allowed_json` holds a parent's decisions by permission name, or `internet:<host>`, set with `PUT /api/v1/custom-games/{id}/permissions`. They belong to the game, so a new version keeps them and only what it newly asks for is undecided. `speak`, `vibrate` and `keepAwake` count as allowed until a parent says no. The bundle carries what is asked for and allowed.
- Versions: tables `custom_game` and `custom_game_version`. `custom_game_session` refers to `(game_id, version)` with `ON DELETE RESTRICT`, and `DELETE /api/v1/custom-games/{id}/versions/{version}` answers 409 while any session refers to it. A game disappears with its last version.
- Custom games are used exactly like built-in games: upload adds a row to `game`, and earning profiles, game groups and a child's free-time list refer to it. A game group is the way to use one everywhere.
- Delivery: the bundle's `customGames` lists the newest version of each game the device's children can play (id, version, hash, name, grades, orientation, locales, host chrome, permissions and hosts, settings chosen on the game with defaults filled in, shortest time). Uploading a package bumps the rules revision. Devices download `GET /api/device/v1/custom-games/{id}/versions/{version}/package`.
- Sessions: `POST /api/device/v1/custom-games/sessions`, idempotent by the tablet's session id. Each row holds the full replay tuple `(gameId, version, packageHash, grade, seed, settings, replayStateJson)`, plus passed, awarded seconds and played time. The seed is a full unsigned 64-bit decimal string. A session whose hash doesn't match the stored version is dropped. Guardians list sessions with `GET /api/v1/custom-games/sessions`.
- Replay assets: `POST /api/v1/custom-games/{id}/versions/{version}/replay-url` returns `/api/replay-assets/<id>/<version>/<expiry>.<hmac>/index.html`, valid for one hour.
  - Why signed links: the replay iframe runs with `sandbox="allow-scripts"`, so it has an opaque origin and sends no cookies. An HMAC path token (key in `dataDir/games/replay.key`) is its only credential.
  - CSP header: scripts (inline, `eval` and WebAssembly included), styles, images, media and `fetch` from this link's own path, `data:` and `blob:`, plus the hosts a parent allowed. No frames, forms or objects. The web UI's own pages send `frame-src 'self'`, so the frame can't be sent to another site either.
  - Bridge: `index.html` gets `<script src="__themis_host.js">` added right after `<head>`. That script defines `window.MDMBridge`, which forwards to the console with `postMessage`, and calls `window.MDM.init(config)` when the console sends `{type: "themis-init", config}`.

## Device

- At every check-in (not only when the rules change, so a failed download is retried) the app downloads any missing package, checks it, and unpacks it into `filesDir/custom_games/<id>/<version>/`.
  - The SHA-256 must equal the bundle's hash.
  - Unpacking follows the same rules as the server: wrapper stripped, canonical-path tar-slip check, 15 MB cap.
  - Versions no longer in the bundle are removed.
- The debug game lab lists every game in the bundle; one not yet downloaded shows greyed out until the next sync. It is shown in a WebView that loads only through `WebViewAssetLoader` at `https://appassets.androidplatform.net/games/<id>/<version>/`.
  - `shouldInterceptRequest` drops every other host and adds the strict CSP from the source spec.
  - File and content access, geolocation, popups and multiple windows are off.
  - JavaScript runs, but there is no network.
- `MDMBridge` (a `@JavascriptInterface`):
  - `onReady` hides the loading state.
  - `speak(text)` uses the offline TextToSpeech, and does nothing when `ttsPolicy` is `DISABLED_READING_TEST` or the child's read-aloud setting is off.
  - `requestSkip` uses one skip from the child's allowance.
  - `submitAnswer(passed, replayStateJson)` ends the puzzle. The game never decides the reward. The device pays the profile's usual time only when `passed` is true, at least `minSecondsPerPuzzle` seconds have passed since the puzzle loaded, and the window's cap has room. Every submission is logged as a session with its seed, a random unsigned 64-bit number.

## Web app

Learning › Custom games:

- **Packages:** upload a .tar; every version with its grades, size, hash and session count. **Try** plays a version in the sandboxed viewer with any grade and seed. **Delete** is offered only for versions no session refers to.
- **Sessions:** played puzzles, newest first. **Replay** opens the viewer with the logged values and `replayMode: true`.

The viewer is an iframe with `sandbox="allow-scripts"` only and `referrerPolicy="no-referrer"`. It sends `themis-init` on load and shows ready, submit and error events from the game.

An example package lives in `docs/examples/custom-game/` (Number Line Hop).

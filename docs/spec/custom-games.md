# Games on the server and the device

What a package holds, what a game may do and how it talks to its host is in [game-packages.md](game-packages.md) (3.0). This file is how Themis runs them. The built-in games are packages too ([earning.md](earning.md#built-in-games)); their ids start with `builtin-`, and only the server itself can add or remove them. The older specs, as the Themis team wrote them, are [1.0](custom-games-source.md) and [2.0](custom-games-source-v2.md).

- **One host script**, `shared/games/host.js`, is loaded first in every game, on the tablet and in the console viewer (the server copies it with `go generate`, the app adds `shared/games` to its assets). It defines `window.MDMBridge`, maps game-posted `MDM_*` messages onto it, and delivers host commands to `window.MDM.<method>` when defined, else as a posted message, never both. Calls that wait for an answer carry an id and get `MDM_REPLY`.
- **Arcade games** don't earn time unless an earning profile allows free-time games. While one runs the agent counts it as the app `arcade:<id>`, so it uses window time and stops when a block applies.
- **Saved state** per child and game is in `custom_game_state`; the newest `updatedAt` wins. Devices fetch it when a game screen opens and send unsent saves then, after each save and at check-in.

## Server

- Upload: `POST /api/v1/custom-games`, needs `learning.edit`, the raw file, at most 20 MB. `internal/games/archive.go` reads the archive and `store.go` checks it:
  - `.zip`, `.tar`, `.tar.gz`, `.tar.zst`, `.tar.xz` and `.tar.bz2`, told apart by their first bytes. A `.zip` may also hold one such archive. Decompressed it may be 20 MB at most, so a small file can't fill the memory.
  - Only plain files and folders are accepted: no links or devices, no absolute paths, no `..`, and no backslash or NUL in names.
  - One wrapper folder is stripped when `manifest.json` is not at the top.
  - At most 1000 files and 15 MB unpacked.
  - `manifest.json` and `index.html` are required.
  - Only id, name, version, grades and unusable settings can be refused. Everything else that looks wrong becomes a note on the version (`internal/games/manifest.go`), and so do file references that won't load (`refs.go`).
- An upload is packed again as a plain `.tar`, sorted and without times, owners or macOS litter, so the same files give the same package in every format and devices only need to read `.tar`. `packageHash` is its SHA-256. It is stored as `dataDir/games/<hash>.tar` and also unpacked into `dataDir/games/unpacked/<id>/<version>/` for replays. Uploading the same id and version again with other files is refused (409); the same files are accepted as is.
- Permissions (`internal/games/permissions.go`): `custom_game.allowed_json` holds a parent's decisions by permission name, or `internet:<host>`, set with `PUT /api/v1/custom-games/{id}/permissions`. They belong to the game, so a new version keeps them and only what it newly asks for is undecided. `speak`, `vibrate` and `keepAwake` count as allowed until a parent says no. The bundle carries what is asked for and allowed.
- Versions: tables `custom_game` and `custom_game_version`. Every version is kept until a parent deletes it, those of earlier servers too (`own`; the installed server's is `shipped`), because rounds are replayed with the version they were played with. A server update makes its new version active unless an uploaded one is; a version chosen by hand holds until the next update of that game.
  - `DELETE /api/v1/custom-games/{id}/versions/{version}` refuses the shipped version, and the last one of a game with rounds. For a version with rounds it answers 409 unless `played=true`; the web app asks first, saying that the active version may not play out the same way.
  - A deleted version with rounds loses its files, but its row stays with `deleted_at` while a round refers to it, so devices that were offline can still report rounds. It is in no list, and its rounds are replayed with the active version. A game disappears with its last version.
- Custom games are used exactly like built-in games: upload adds a row to `game`, and earning profiles, game groups and a child's free-time list refer to it. A game group is the way to use one everywhere.
- Preview pictures (`internal/games/preview.go`): a manifest's `preview` names a picture in the package; one that can't be decoded becomes a note. A parent's own, in `custom_game_preview`, belongs to the game and comes first (`PUT` and `DELETE /api/v1/custom-games/{id}/preview`). `GET` on the same path, and on `/api/device/v1/custom-games/{id}/preview`, always gives a 480 x 360 JPEG. `preview` in the bundle and in the list of games is a mark that changes with the picture; devices keep the file under it and show it in the grid of free-time games, or the first letter of the name without one. The pictures of the built-in games are drawn from the games themselves by `npm run preview` in `games/` and kept in `games/src/games/<key>/preview.webp`.
- Delivery: the bundle's `customGames` lists the newest version of each game the device's children can play (id, version, hash, name, grades, orientation, locales, host chrome, permissions and hosts, settings chosen on the game with defaults filled in, shortest time, `minChrome`). Uploading a package bumps the rules revision. Devices download `GET /api/device/v1/custom-games/{id}/versions/{version}/package`.
- Sessions: `POST /api/device/v1/custom-games/sessions`, idempotent by the tablet's session id. Each row holds the full replay tuple `(gameId, version, packageHash, grade, seed, settings, replayStateJson)`, plus passed, awarded seconds and played time. The seed is a full unsigned 64-bit decimal string. A session whose hash doesn't match the version's is dropped. The same upload can name rounds, sent now or before, as `revoked` ([earning.md](earning.md#clicking-through)). Guardians list sessions with `GET /api/v1/custom-games/sessions`.
- Replay assets: `POST /api/v1/custom-games/{id}/versions/{version}/replay-url` returns `/api/replay-assets/<id>/<version>/<expiry>.<hmac>/index.html`, valid for one hour.
  - Why signed links: the replay iframe runs with `sandbox="allow-scripts"`, so it has an opaque origin and sends no cookies. An HMAC path token (key in `dataDir/games/replay.key`) is its only credential.
  - CSP header: scripts (inline, `eval` and WebAssembly included), styles, images, media and `fetch` from this link's own path, `data:` and `blob:`, plus the hosts a parent allowed. No frames, forms or objects. The web UI's own pages send `frame-src 'self'`, so the frame can't be sent to another site either.
  - Bridge: `index.html` gets `<script src="__themis_host.js">` added right after `<head>`. That script defines `window.MDMBridge`, which forwards to the console with `postMessage`, and calls `window.MDM.init(config)` when the console sends `{type: "themis-init", config}`.

## Device

- At every check-in (not only when the rules change, so a failed download is retried) the app downloads any missing package, checks it, and unpacks it into `filesDir/custom_games/<id>/<version>/`.
  - The SHA-256 must equal the bundle's hash.
  - Unpacking follows the same rules as the server: wrapper stripped, canonical-path tar-slip check, 15 MB cap.
  - Versions no longer in the bundle are removed.
- **Browser version.** The server turns a manifest's `ecmaVersion` into the first Chrome version with all of it (`internal/games/ecma.go`), `minChrome` in the bundle; 0 is any. The app compares that with the Chrome version in its web view's user agent (`WebEngine`), leaves games that are too new out of earning mixes and free-time lists, and reports its version at check-in (`webEngine`). An agent on another engine needs a table of its own.
- **Breaking down.** A fatal or uncaught error, a page that stops answering, a crashed renderer, or no `onReady()` within 15 seconds makes skipping that round free. The round is reported as skipped with `telemetry.crash`, and the game goes to the end of the line until the child leaves the page.
- A game runs in a WebView at an address of its own, `https://<24 hex digits>.invalid/`, made from the game and the child. `.invalid` never exists on the internet, and a browser keeps the storage of two addresses apart, so games and children never see each other's data.
  - Every request goes through the app: the game's own files, and the hosts a parent allowed. The same CSP header as in the web viewer closes the rest. WebRTC, which a CSP can't stop, is taken away by the host script.
  - File and content access, popups and multiple windows are off.
  - Camera, microphone and location are answered from the parent's choice, and Android's own permission is asked for or granted only then.
- `GameFeatures.kt` does what a game can ask of the device: voice, speech to text, vibration, screen, brightness and flashlight. A call without the permission is refused with `NOT_ALLOWED`.
- `submitAnswer(passed, result)` ends the round. The game never decides the reward ([earning.md](earning.md#what-a-round-earns)). Every round is logged with its seed, a random unsigned 64-bit number; a skipped one with `skipped`, a free-time one with `arcade`.

## Web app

- **Learning › Games:** every game. **Try** plays the newest version with any grade and seed; nothing is saved. Name, colour, Free skips and the game's own settings are in its editor.
- **A device's Status tab** shows its browser engine and names the games it is too old for.
- **Learning › Custom games:** **Game Specification** saves [game-packages.md](game-packages.md), to hand to an AI assistant; the (i) beside it explains uploads. A click on a row opens the game. The **General** tab of every game, built-in or uploaded, shows its preview and replaces it. Below are the uploaded packages with their versions. **Permissions** shows what a game asks for and why. Before a version is deleted, a warning says how many rounds were played with it and that they will be replayed with another version.
- **Reports › Learning:** the rounds, with **Replay** in the version that was played. If that one was deleted, the active version opens with a note that it may differ. For a game with `replay: "START"` it says that only the question is the same; one with `"NONE"` isn't opened, and only what it reported is shown.

The viewer is an iframe with `sandbox="allow-scripts"` only and `referrerPolicy="no-referrer"`. It sends `themis-init` on load and shows ready, submit and error events from the game. Camera, microphone and location are delegated to it only when allowed; flashlight, brightness and speech to text answer `NOT_AVAILABLE`.

`shared/games/probe` is a package that tries to break out. It runs in the browser tests and on the emulator. An example for authors is in `docs/examples/custom-game/` (Number Line Hop).

## Older packages

1.x and 2.x packages need no change. They are read like this:

- `curriculumStrands: ["ARCADE_REWARD"]` means `ARCADE`.
- `seedMode` `FULL_DETERMINISTIC` and every 1.x package mean `EXACT`; `INITIAL_LAYOUT` means `START`; `NONE` means `NONE`.
- `ecmaVersion` counts here too. Without it a 1.x package means 2018 and a 2.x one 2020.
- `accessibility.requiresAudio` means `requiresAudio`. The 2.x default for `orientation` stays `LANDSCAPE`.
- They get `speak`, unless `ttsPolicy` turned it off, and `vibrate`: the two they could always use. A `permissions` key in them is ignored.
- `viewportPolicy`, `graphicsBackend`, `inputProfile`, `preloadAssets`, `contentSchema`, `prng`, `deterministicInputs` and `telemetryKeys` never changed anything and are ignored.
- Messages (`MDM_READY`, `MDM_SUBMIT_ANSWER` and so on) posted instead of calls still work, as does listening for `MDM_INIT`. New games should use the calls.

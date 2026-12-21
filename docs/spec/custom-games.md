# Custom games (.tar packages)

The source specs, as the Themis team wrote them, are [custom-games-source.md](custom-games-source.md) (1.0; Part 2 is the package format) and [custom-games-source-v2.md](custom-games-source-v2.md) (2.0). Both are read. This file is what Themis implements; [the author guide](../guide/custom-games.md) is what to hand to whoever writes a game.

## Spec 2.0 in short

- **Arcade games** (`curriculumStrands` holds `ARCADE_REWARD`, free-time games) don't earn time unless an earning profile allows free-time games. The app lists the ones chosen for a child on Home; while one runs the agent counts it as the app `arcade:<id>`, so it uses window time and stops when a block applies.
- **One host script**, `shared/games/host.js`, is loaded first in every game, on the tablet and in the console viewer (the server copies it with `go generate`, the app adds `shared/games` to its assets). It defines `window.MDMBridge` (objects accepted), maps game-posted `MDM_*` messages onto it, and delivers host commands (`MDM_INIT`, `MDM_PAUSE`, `MDM_RESUME`, `MDM_MUTE`, `MDM_DESTROY`) to `window.MDM.<method>` when defined, else as a posted message, never both. It also traps uncaught errors and disables `alert`/`confirm`/`prompt`/`window.open`.
- **Config** carries every 2.0 field plus the 1.x ones (`replayState`, `viewport`): see the guide.
- **Saved state** (`saveState`, ≤64 KB JSON) per child and game, table `custom_game_state`, newest `updatedAt` wins; devices fetch when a game screen opens and send unsent saves then, after each save and at check-in.
- **Graded results** (`score`, `maxScore`, `stars` 0..5, `durationMs`, `telemetry` ≤16 KB) are stored on sessions and shown; the reward rule is unchanged.
- **Accessibility prefs** are on the child (`reducedMotion`, `colorblindMode`, `highContrast`), in the bundle as `children[].accessibility`.
- **Host chrome:** the tablet shows Skip only when `hostChrome.showSkip` (default on), and Pause/Mute when asked. A fatal `reportError`, or a crashed renderer, shows Try again / Skip it (no skip used).

## Server

- Upload: `POST /api/v1/custom-games`, needs `learning.edit`, raw `application/x-tar`, at most 20 MB. `internal/games` reads the archive and checks it:
  - Only plain files and folders are accepted: no links or devices, no absolute paths, no `..`, and no backslash or NUL in names.
  - One wrapper folder is stripped when `manifest.json` is not at the top.
  - At most 1000 files and 15 MB unpacked.
  - `manifest.json` and `index.html` are required.
  - The manifest is checked field by field: kebab-case id, version, grades JK..G8, the enums, and (1.x) `SCROLLABLE_PASSAGE_G4_PLUS` only for grades 4 to 8. Every `settingsSchema` field is checked by its type, defaults included. `minSecondsPerPuzzle` can't be a setting key.
  - `specVersion` 1.x or 2.x. For 2.x: description and curriculumStrands required; `ttsPolicy` ALLOWED/HOST_MANAGED/DISABLED, `viewportPolicy` SINGLE_SCREEN_LOCKED, orientation, graphicsBackend and `seedContract.seedMode` checked against their enums; defaults filled in and stored (`internal/games/manifest.go` `checkV2`). HTML `src`/`href` and CSS `url()` references must be relative, inside the package, not network, and match a file with exact case; `preloadAssets` must exist (`refs.go`).
  - A `.zip` holding exactly one `.tar` is unwrapped first; the hash is the `.tar`'s.
- `packageHash` is the SHA-256 of the uploaded bytes. The file is stored as `dataDir/games/<hash>.tar` and also unpacked into `dataDir/games/unpacked/<id>/<version>/` for replays. Uploading the same id and version again with other bytes is refused (409); the same bytes are accepted as is.
- Versions: tables `custom_game` and `custom_game_version`. `custom_game_session` refers to `(game_id, version)` with `ON DELETE RESTRICT`, and `DELETE /api/v1/custom-games/{id}/versions/{version}` answers 409 while any session refers to it. A game disappears with its last version.
- Custom games are used exactly like built-in games: upload adds a row to `game`, and earning profiles, game groups and a child's free-time list refer to it. A game group is the way to use one everywhere.
- Delivery: the bundle's `customGames` lists the newest version of each game the device's children can play (id, version, hash, name, grades, policies, orientation, seed mode, locales, host chrome, settings chosen on the game with defaults filled in, shortest time). Uploading a package bumps the rules revision. Devices download `GET /api/device/v1/custom-games/{id}/versions/{version}/package`.
- Sessions: `POST /api/device/v1/custom-games/sessions`, idempotent by the tablet's session id. Each row holds the full replay tuple `(gameId, version, packageHash, grade, seed, settings, replayStateJson)`, plus passed, awarded seconds and played time. The seed is a full unsigned 64-bit decimal string. A session whose hash doesn't match the stored version is dropped. Guardians list sessions with `GET /api/v1/custom-games/sessions`.
- Replay assets: `POST /api/v1/custom-games/{id}/versions/{version}/replay-url` returns `/api/replay-assets/<id>/<version>/<expiry>.<hmac>/index.html`, valid for one hour.
  - Why signed links: the replay iframe runs with `sandbox="allow-scripts"`, so it has an opaque origin and sends no cookies. An HMAC path token (key in `dataDir/games/replay.key`) is its only credential.
  - CSP header: every file is served with a CSP that names only `<console origin>/api/replay-assets/` for scripts, styles, images, media and fonts, plus `connect-src 'none'`, `object-src 'none'`, `base-uri 'none'`, `form-action 'none'` and `frame-ancestors <console origin>`.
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

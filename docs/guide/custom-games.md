# Writing a custom game

Custom games are offline HTML5 games that Themis runs on the child's device and in the web console. The package format is the Themis team's [Custom Game Package Specification v2.0](../spec/custom-games-source-v2.md). This page explains how Themis reads that spec and fills in what it leaves open. Packages written for spec 1.x ([source](../spec/custom-games-source.md), Part 2) still work.

Start from the example in [examples/custom-game/](../examples/custom-game/) ("Number Line Hop"). It uses every part of the 2.0 contract.

## Two kinds of game

- **Learning games** list curriculum strands, such as `MATH_NUMBER`. They are earning questions. A parent adds them to an earning profile (Learning › Earning) with a weight, and solving a puzzle earns the profile's usual minutes.
- **Arcade games** list `["ARCADE_REWARD"]`. They earn nothing unless an earning profile allows free-time games. A parent puts them on a child's free-time list and the child opens them from **Home** in the app. Playing uses screen time like any app: the time counts as the app `arcade:<id>`, and the game closes when the time is up.

## Packaging

- Make a `.tar` with `manifest.json` and `index.html` at the top. One wrapper folder is also accepted. You may wrap the `.tar` in a `.zip` that holds that one `.tar`; `packageHash` is still the SHA-256 of the `.tar`.
- Files: at most 1000. Unpacked size: at most 15 MB. Aim for 5 MB or less.
- In 2.0 packages, the server checks every `src`/`href` in HTML and every `url()` in CSS when you upload. It refuses absolute paths (`/x.js`), paths that leave the package, `http(s)://` and `//` links, and names whose case doesn't match a file in the package. It also checks that every `preloadAssets` file exists, with exact case. Paths built in JavaScript can't be checked, so test on the tablet.
- Raise `version` for every change. Uploading the same id and version with different bytes is refused.

## Manifest notes

- `specVersion` is `"2.0"`, and `description` and `curriculumStrands` are required. If you leave the others out, Themis uses these defaults:
  - `ttsPolicy`: `ALLOWED`.
  - `orientation`: `LANDSCAPE`.
  - `graphicsBackend`: `CANVAS_2D`.
  - `supportedLocales`: `["en"]`.
  - `hostChrome`: Skip only.
- `ttsPolicy`:
  - `ALLOWED` and `HOST_MANAGED` both let `speak()` read aloud. Reading aloud happens only when the child's read-aloud setting is on.
  - `DISABLED` turns it off.
- `orientation`: the tablet turns the screen to match while the game runs. `ANY` follows the device.
- `minSecondsPerPuzzle`: the starting value of the per-child minimum (3 to 600 seconds), which parents can change.
- `seedContract` is optional.
  - Without it, `seedMode` is `NONE`.
  - With a `prng` but no `seedMode`, it is `INITIAL_LAYOUT`.
  - The console warns that replays of `NONE` and `INITIAL_LAYOUT` games may not match what the child saw.
  - **Recommendation:** use `FULL_DETERMINISTIC`. Never use `Math.random()`, `Date.now()` or `crypto` for anything that decides the puzzle or the answer. Use them only for animation.
- `settingsSchema` supports `BOOLEAN`, `INT_RANGE` and `ENUM_SELECT`. The 1.x types `FLOAT_RANGE` and `STRING_LIST` are still accepted.
- `contentSchema` is accepted and stored, but `contentPayload` is always `[]` for now. Set `fallbackToArcade: true`.

## Runtime

Themis loads a host script ([shared/games/host.js](../../shared/games/host.js)) before your scripts. It defines `window.MDMBridge`. The bridge works the same on the tablet and in the console.

- **Your calls:** `onReady()`, `reportProgress(obj)`, `submitAnswer(passed, resultObj)`, `saveState(obj)`, `speak(text, opts)`, `haptic(style)`, `reportError({code, message, fatal})` and `requestSkip()`.
  - Objects and JSON text are both accepted.
  - Posting the matching `MDM_*` message to `window.parent` works too.
- **Host commands:** `MDM.init(config)`, `pause()`, `resume()`, `setMuted(muted)` and `destroy()`.
  - The host calls the method when your `window.MDM` defines it. Otherwise it posts the matching `MDM_*` message (`MDM_INIT` carries the config as `payload`).
  - It never does both, so a game that supports both is not started twice.
- **`config`:** has every 2.0 field.
  - `seed` is a full 64-bit decimal string.
  - `grade` is `JK`, `SK` or `G1` to `G8`.
  - `locale` is the device language, or the first of your `supportedLocales` when the device language isn't one of them.
  - `levelIndex` is `0`.
  - `settings` are the values chosen under **Learning › Custom games › Game settings**, or your defaults.
  - `contentPayload` is `[]`.
  - `savedState` is the child's last save, or `{}`.
  - `accessibilityPrefs` come from the child's profile.
  - `safeAreaInsets` are in CSS pixels.
  - `replayMode` is `true` in console replays.
  - The 1.x fields `replayState` and `viewport` are also there. In a replay, `replayState` is what your `submitAnswer` sent.
- **Rewards:** the host decides them; the game never does. A learning game earns the child's usual minutes only when all of these are true:
  - `passed` is true.
  - At least the minimum number of seconds has passed since `onReady`.
  - The child didn't leave the screen.
  - The block cap has room.

  `score`, `maxScore`, `stars`, `durationMs` and `telemetry` are stored with the session and shown to parents, but they never change the reward. Call `submitAnswer` once per round.
- **Saved state:** at most 64 KB of JSON per child and game. It is shared by all of the child's devices, and the newest save wins. Parents can reset it.
- **Errors:** a `reportError` with `fatal: true`, an uncaught error before the round ends, or a crashed WebView shows "This game ran into a problem" with **Try again** and **Skip it**. Skipping this way costs no skip.
- **Blocked by the host:** `alert`, `confirm`, `prompt` and `window.open` do nothing, and there is no network (`connect-src 'none'`). The CSP also blocks `eval`, `new Function` and inline `<script>` blocks or `onclick=` attributes: put all code in `.js` files. `localStorage` is not available on tablets; use saved state instead.
- **Audio:** audio is allowed. Start it on the child's first tap.

## Testing

On a tablet with a debug build, open the app's admin menu and tap **Debug log**. It shows each download and unpack step, every file the game asked for that was blocked or missing, the game's console messages and errors, and why a game was left out. **Share** sends the whole log.

Open `index.html` straight in a browser: the example starts itself with a sample config when there is no host. Then upload the package under **Learning › Custom games** and use **Try**, which runs it in the sandboxed viewer with Pause, Mute and accessibility switches. Learning games reach devices at the next sync once they are in an earning profile. Free-time games appear on **Home** in the app.

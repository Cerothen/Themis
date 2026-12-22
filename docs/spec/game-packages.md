# Game packages, version 3.0

A game is an HTML5 page in a `.tar` file. Every Themis host runs it the same way: the Android app, the web UI's **Try** and **Replay**, and later the Windows, macOS and iOS apps. Packages written for [1.x](custom-games-source.md) and [2.x](custom-games-source-v2.md) still run; [the last section](#older-packages) says how they are read. How Themis stores, delivers and rewards games is in [custom-games.md](custom-games.md).

## Package

- `manifest.json` and `index.html` at the top of an uncompressed `.tar`. One wrapper folder is fine, and so is a `.zip` holding that one `.tar`.
- Plain files and folders only: no links, no `..`, no absolute names. At most 1000 files, 20 MB packed and 15 MB unpacked. Under 5 MB loads quickly on an old tablet.
- Refer to your own files with relative paths, in the exact case of the file name.
- Raise `version` for every change. The same id and version with other content is refused, because replays need the version that was played.

## Manifest

Only the first five keys are required. Keys Themis doesn't know are ignored. A wrong value in an optional key is replaced by its default, and the upload page shows a note about it.

| Key | Value | If left out |
| --- | --- | --- |
| `specVersion` | `"3.0"` | required |
| `id` | Lower-case letters, digits and dashes, at most 64 characters | required |
| `name` | At most 80 characters | required |
| `version` | At most 32 characters, such as `"1.2.0"` | required |
| `supportedGrades` | Any of `JK`, `SK`, `G1` to `G8` | required |
| `kind` | `LEARNING` earns time. `ARCADE` is played for fun and uses screen time | `LEARNING` |
| `description` | What a parent reads before allowing it | empty |
| `curriculumStrands` | Your own tags, such as `["MATH_NUMBER"]` | empty |
| `supportedLocales` | Language tags the game has text for | `["en"]` |
| `orientation` | `LANDSCAPE`, `PORTRAIT` or `ANY`. The app turns the screen | `ANY` |
| `minSecondsPerPuzzle` | 0 to 600. A round finished faster earns nothing | `10` |
| `replay` | `EXACT`: seed, grade and settings rebuild the round. `START`: they rebuild how it began. `NONE` | `NONE` |
| `hostChrome` | `{"showSkip", "showMute", "showPause"}`: buttons the host draws | Skip only |
| `requiresAudio` | `true` when the game can't be played without sound | `false` |
| `permissions` | See [Permissions](#permissions) | nothing |
| `settingsSchema` | See [Settings](#settings) | none |

```json
{
  "specVersion": "3.0",
  "id": "star-sounds",
  "name": "Star Sounds",
  "version": "1.0.0",
  "supportedGrades": ["SK", "G1"],
  "replay": "EXACT",
  "permissions": [
    "speak",
    { "name": "microphone", "reason": "Hears how loud you sing" },
    { "name": "internet", "reason": "Gets the song of the day", "hosts": ["songs.example.org"] }
  ]
}
```

### Settings

Fields a parent can change for the game. Each has `key`, `type` and `defaultValue`, and may have `label` and `description`. A field that can't be shown is refused at upload.

| `type` | Also | Value |
| --- | --- | --- |
| `BOOLEAN` | | `true` or `false` |
| `INT_RANGE`, `FLOAT_RANGE` | `min`, `max`, `step` | a number |
| `ENUM_SELECT` | `options: [{value, label}]` | one of the values |
| `STRING_LIST` | | up to 200 texts |

## What a game may do

**Anything a web page can do with its own files.** Inline and generated scripts, WebAssembly, workers, canvas, WebGL, Web Audio, video, gamepads, motion sensors, `fetch` of its own files and `localStorage` all work. Storage belongs to one game and one child on one device; use `saveState` for progress that should follow the child.

**Nothing else.** A game can't reach the internet, other games, the child's files, the device or the page around it. It can't open windows or dialogs, leave its page, register a service worker or make direct connections (WebRTC). A browser has no switch that rules WebRTC out for a determined author, so Themis takes it away in the script; only upload games you trust as far as their author.

### Permissions

Whatever goes further needs a permission. A game with no `permissions` has none. A parent sees the list and your reasons at upload and allows or refuses each one. The first three work at once unless a parent turns them off. The rest wait for a parent, and a new version that asks for more waits again for the new part.

| Permission | How the game uses it | Parent must allow |
| --- | --- | --- |
| `speak` | `MDMBridge.speak(text, {rate})`: the device's voice, offline; `rate` 0.5 is half as fast. Only when read-aloud is on for the child, or with `requiresAudio` | |
| `vibrate` | `MDMBridge.haptic(style)`: `LIGHT`, `MEDIUM`, `SUCCESS` or `ERROR` | |
| `keepAwake` | `MDMBridge.keepAwake(on)`: the screen stays on | |
| `listen` | `MDMBridge.listen({locale})`: speech to text, on the device only | yes |
| `brightness` | `MDMBridge.brightness(0..1)`, or `null` for the device's own | yes |
| `flashlight` | `MDMBridge.flashlight(on)` | yes |
| `camera` | `navigator.mediaDevices.getUserMedia({video})` | yes |
| `microphone` | `navigator.mediaDevices.getUserMedia({audio})` | yes |
| `location` | `navigator.geolocation` | yes |
| `internet` | `fetch`, images and `WebSocket`, by `https` and `wss` to the `hosts` you list and no others. `*.example.org` covers its subdomains. A parent decides about each host | yes |

`MDMBridge.permissions` lists the ones that are allowed and that this device has. A refusal must never stop the game: check the list, or handle the rejected promise. Everything a game turned on is turned off when it closes, pauses or loses the screen.

## Runtime

The host loads its script before yours. It defines `window.MDMBridge`.

### Start

Define `window.MDM.init(config)`. The host calls it once the page has loaded:

| `config` | |
| --- | --- |
| `seed` | A 64-bit number as text. The same seed must give the same puzzle |
| `grade` | `JK`, `SK`, `G1` to `G8` |
| `settings` | A parent's choices, with your defaults filled in |
| `locale` | One of your `supportedLocales`, picked for the device |
| `permissions` | As `MDMBridge.permissions` |
| `savedState` | What the child last saved, or `{}` |
| `accessibilityPrefs` | `reducedMotion`, `colorblindMode`, `highContrast`, from the child's profile |
| `safeAreaInsets` | `top`, `bottom`, `left`, `right`, in CSS pixels |
| `replayMode`, `replayState` | In a replay: `true`, and what `submitAnswer` sent |

Then draw the round and call `MDMBridge.onReady()`. The round's clock starts there.

`window.MDM` may also have `pause()`, `resume()`, `setMuted(muted)` and `destroy()`. Stop timers and sound in the first and last.

### Calls

| `MDMBridge.` | |
| --- | --- |
| `onReady()` | The round is on the screen |
| `submitAnswer(passed, result)` | The round is over. Call it once. `result` may hold `prompt`, `answer` and `given`, which parents read in the reports, and `score`, `maxScore`, `stars` (0 to 5), `durationMs`, `telemetry` (at most 16 KB) and whatever your replay needs. At most 64 KB together |
| `reportProgress(data)` | A step within a round |
| `saveState(state)` | At most 64 KB, kept for this child on all their devices. The newest save wins |
| `requestSkip()` | The child wants another puzzle. It uses one of their skips |
| `reportError({code, message, fatal})` | `fatal: true` offers the child Try again and Skip it |
| `random(seed)` | A function giving numbers from 0 up to 1. The same seed gives the same numbers on every host. Use it, never `Math.random()` or the clock, for anything that decides the puzzle |
| `speak`, `stopSpeaking`, `haptic`, `listen`, `keepAwake`, `brightness`, `flashlight` | See [Permissions](#permissions). `speak` resolves when it has finished; `listen` resolves with `{text}`, empty when nothing was understood |

`speak`, `listen`, `keepAwake`, `brightness`, `flashlight` and `stopSpeaking` return promises. A refused one has the `code` `NOT_ALLOWED`, `NOT_AVAILABLE` or `FAILED`.

**The host decides about rewards.** `passed` is all it takes from the game. A learning game earns the usual time when the round lasted at least `minSecondsPerPuzzle`, the child stayed on the screen and the window's cap has room.

### Replays

In a replay the game gets the same seed, grade, settings and version. With `replay: "EXACT"` it must show exactly the puzzle the child saw. Show the child's answer from `replayState` if you can. Nothing a replay reports is stored.

## Good manners

- Fit one screen with no scrolling, from a small phone held upright to a large tablet. Only a long reading text may scroll.
- Buttons at least 48 CSS pixels. Don't tell things apart by colour alone.
- Follow `accessibilityPrefs`, and leave `safeAreaInsets` free.
- Start sound at the child's first tap.
- With no host (`window.__themisHost` undefined), start yourself with a sample `config`, so that opening `index.html` in a browser works.

[Number Line Hop](../examples/custom-game/) is a complete small example.

## Older packages

1.x and 2.x packages need no change. They are read like this:

- `curriculumStrands: ["ARCADE_REWARD"]` means `ARCADE`.
- `seedMode` `FULL_DETERMINISTIC` and every 1.x package mean `EXACT`; `INITIAL_LAYOUT` means `START`; `NONE` means `NONE`.
- `accessibility.requiresAudio` means `requiresAudio`. The 2.x default for `orientation` stays `LANDSCAPE`.
- They get `speak`, unless `ttsPolicy` turned it off, and `vibrate`: the two they could always use. A `permissions` key in them is ignored.
- `viewportPolicy`, `graphicsBackend`, `inputProfile`, `preloadAssets`, `contentSchema`, `prng`, `deterministicInputs` and `telemetryKeys` never changed anything and are ignored.
- Messages (`MDM_READY`, `MDM_SUBMIT_ANSWER` and so on) posted instead of calls still work, as does listening for `MDM_INIT`. New games should use the calls.

# Themis game package specification, version 3.0

This document is all you need to write a game for Themis and pack it into a file that installs. It is written for people and for AI assistants (Claude, Gemini, Grok, ChatGPT and others), and it stands on its own: nothing outside it is required.

**MUST** and **MUST NOT** mean the game fails, or the upload is refused, otherwise. **SHOULD** means the game works but is worse. **MAY** is your choice.

## 1. Instructions for an AI assistant

When someone gives you this document and asks for a game:

1. Decide the learning goal, the grades and how one round is played. If they didn't say, choose sensibly, say what you chose, and carry on.
2. Write `manifest.json` ([section 4](#4-manifestjson)) and `index.html` ([section 5](#5-indexhtml-and-the-runtime)). Start from the complete example in [section 9](#9-complete-example); it already does everything that is required. Put CSS and JavaScript inside `index.html` unless the game is large.
3. Check your work against [section 10](#10-checklist).
4. Deliver **one archive**, such as `my-game-1.0.0.zip`, with `manifest.json` and `index.html` at its top ([section 3](#3-the-package)). If you can't create files, give every file in full, each in its own code block under its file name, and the command that packs them.
5. When you change a game that was already delivered, keep its `id` and raise its `version`.

Don't invent manifest keys, `MDMBridge` functions or permissions. What isn't in this document doesn't exist.

A request can be as short as: *"Follow the attached specification and make a game for grade 2 about telling time on an analog clock. Give me the .zip."*

## 2. Terms

| Term | Meaning |
| --- | --- |
| **Host** | The program that runs the game: the Themis app on a child's device, or the viewer in the parents' web app. The game behaves the same in all of them |
| **Package** | The archive you upload: `manifest.json`, `index.html` and any other files |
| **Round** | One puzzle, from the moment it is shown to the answer. The host loads the page anew for every round, so **a game plays exactly one round per page load** |
| **Seed** | A number, as text. In a learning game the same seed, grade and settings always set up the same question and the same right answer; what happens after that may be random. An arcade game may ignore it ([5.6](#56-what-must-be-repeatable-and-what-may-be-random)) |
| **Grade** | The school level of the round, from `JK` to `G8`. It decides how hard the puzzle is |
| **Learning game** | `"kind": "LEARNING"`. It asks something a parent or teacher would call schoolwork, however playful the game around it is. A round that is passed earns the child screen time |
| **Arcade game** | `"kind": "ARCADE"`. Played for fun; it uses screen time |
| **Permission** | A parent's leave to use something beyond a plain web page, such as the camera |
| **Try** | A parent plays the game in the web app. Nothing is stored |
| **Replay** | A parent opens a round that a child played, to see what the child saw and answered |

The grades, with the usual age and what to expect. JK and SK are the two kindergarten years.

| Grade | Age | Keep in mind |
| --- | --- | --- |
| `JK`, `SK` | 4, 5 | Can't read. Use pictures, speech and very few choices. Numbers to 10 |
| `G1`, `G2` | 6, 7 | Reads short, simple sentences. Adds and subtracts within 20, then 100 |
| `G3`, `G4` | 8, 9 | Reads instructions. Multiplication and division, first fractions |
| `G5`, `G6` | 10, 11 | Decimals, fractions, longer texts, problems of several steps |
| `G7`, `G8` | 12, 13 | Negative numbers, ratios, percentages, simple algebra |

## 3. The package

```text
my-game-1.0.0.zip
├── manifest.json      required
├── index.html         required
└── assets/            optional: scripts, styles, pictures, sounds, fonts, WebAssembly
```

- The archive MUST be one of `.zip`, `.tar`, `.tar.gz` (`.tgz`), `.tar.zst`, `.tar.xz` or `.tar.bz2`. Themis looks at the content, not at the name.
- `manifest.json` and `index.html` MUST be at the top, or together inside one single folder. Both names are lower case.
- It MUST hold plain files and folders only: no links, no `..`, no absolute paths, no password.
- At most 20 MB packed, also once decompressed to a `.tar`; 15 MB of files; 1000 files. Under 5 MB SHOULD be the aim: old tablets load slowly.
- File names are case-sensitive on every device: `Star.png` and `star.png` are two files. Use lower-case ASCII names.
- Refer to files by relative path (`assets/star.png`), never `/assets/star.png` and never a web address.
- Text files MUST be UTF-8.

Pack it from inside the folder that holds `manifest.json`:

```sh
zip -r ../my-game-1.0.0.zip .            # Linux, macOS
tar -czf ../my-game-1.0.0.tar.gz .       # Linux, macOS, Windows 10 and newer
```

```powershell
Compress-Archive -Path * -DestinationPath ..\my-game-1.0.0.zip
```

```python
import zipfile
with zipfile.ZipFile("my-game-1.0.0.zip", "w", zipfile.ZIP_DEFLATED) as z:
    for name in ["manifest.json", "index.html"]:
        z.write(name)
```

A parent uploads the file under **Learning › Custom games**, answers what the game may do, and presses **Try**. A learning game then earns time once it is in an earning profile (**Learning › Earning**); an arcade game shows up once it is on a child's free-time list.

## 4. manifest.json

One JSON object. Strict JSON: no comments, no trailing commas.

### 4.1 Required keys

| Key | Type | Rule |
| --- | --- | --- |
| `specVersion` | string | `"3.0"` |
| `id` | string | Names the game for ever. Lower-case letters and digits, in groups separated by single dashes: `telling-time`. At most 64 characters. MUST NOT start with `builtin-`, except in a changed copy of a built-in game, which keeps its id and takes that game's place |
| `name` | string | What children and parents see. 1 to 80 characters |
| `version` | string | 1 to 32 characters: letters, digits, `.`, `+`, `-`, starting with a letter or digit. Use `"1.0.0"` and raise it for **every** change: the same `id` and `version` with other content is refused, because a replay needs the version that was played |
| `supportedGrades` | array of strings | At least one of `"JK"`, `"SK"`, `"G1"`, `"G2"`, `"G3"`, `"G4"`, `"G5"`, `"G6"`, `"G7"`, `"G8"`. List only grades for which the puzzle really differs or fits |

### 4.2 Optional keys

A wrong value here doesn't stop the upload: the default is used and the parent sees a note. Unknown keys are ignored.

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `kind` | string | `"LEARNING"` | `"LEARNING"` or `"ARCADE"` |
| `description` | string | none | What a parent reads before allowing the game. At most 1000 characters |
| `curriculumStrands` | array of strings | `[]` | Your own tags, such as `["MATH_TIME"]`. At most 50 |
| `supportedLocales` | array of strings | `["en"]` | Languages the game has text for, as language tags: `["en", "fr"]`. The first is the fallback |
| `orientation` | string | `"ANY"` | `"ANY"`, `"LANDSCAPE"` or `"PORTRAIT"`. The app turns the screen; the web viewer doesn't |
| `minSecondsPerPuzzle` | number | `10` | 0 to 600. A round finished sooner after `onReady()` earns nothing, which stops fast guessing. Set it below the time a quick child honestly needs |
| `ecmaVersion` | number | `2022` | The oldest JavaScript version, as a year, that runs the game: `2018` to `2025`. A device whose browser is older doesn't offer the game. See [Browser versions](#8-design-rules) |
| `replay` | string | `"START"` for a learning game, `"NONE"` for an arcade game | `"EXACT"`: seed, grade and settings rebuild the whole round. `"START"`: they rebuild the question and the win condition, not the play. `"NONE"`: they rebuild nothing. See [5.7](#57-choosing-replay) |
| `hostChrome` | object | see right | Buttons the host draws around the game: `{"showSkip": true, "showMute": false, "showPause": false}` |
| `requiresAudio` | boolean | `false` | `true` when the game can't be played without sound, such as a spelling game |
| `permissions` | array | `[]` | See [section 6](#6-permissions). No key means no permissions |
| `settingsSchema` | array | `[]` | See [below](#43-settings) |

### 4.3 Settings

Options a parent can change for the game. They reach the game as `config.settings`, with your defaults filled in, so every key is always there. At most 100 fields. **A field that breaks these rules stops the upload.**

Every field has `key` (a letter, then letters, digits or `_`; at most 40 characters; unique), `type` and `defaultValue`. `label` (80 characters) and `description` (500 characters) are what the parent reads; give both.

| `type` | Also needed | `defaultValue` and the value the game gets |
| --- | --- | --- |
| `"BOOLEAN"` | | `true` or `false` |
| `"INT_RANGE"` | `min`, `max`; `step` (default 1). All whole numbers, `min` below `max` | a whole number from `min` to `max` |
| `"FLOAT_RANGE"` | `min`, `max`; `step` (default a hundredth of the range) | a number from `min` to `max` |
| `"ENUM_SELECT"` | `options`: 1 to 50 objects `{"value": string, "label": string}` with different values | one of the `value`s, **always a string** |
| `"STRING_LIST"` | | an array of at most 200 strings of at most 100 characters, such as spelling words. It can be empty: have words of your own |

### 4.4 A manifest that uses everything

```json
{
  "specVersion": "3.0",
  "id": "star-sounds",
  "name": "Star Sounds",
  "version": "1.0.0",
  "description": "Hear a word and pick the picture that starts with the same sound.",
  "kind": "LEARNING",
  "supportedGrades": ["SK", "G1"],
  "curriculumStrands": ["LANGUAGE_PHONICS"],
  "supportedLocales": ["en", "fr"],
  "orientation": "ANY",
  "ecmaVersion": 2022,
  "minSecondsPerPuzzle": 5,
  "replay": "EXACT",
  "hostChrome": { "showSkip": true, "showMute": true, "showPause": false },
  "requiresAudio": true,
  "permissions": [
    "speak",
    { "name": "microphone", "reason": "Hears how loud you sing" },
    { "name": "internet", "reason": "Gets the song of the day", "hosts": ["songs.example.org"] }
  ],
  "settingsSchema": [
    { "key": "choices", "type": "INT_RANGE", "label": "Pictures to choose from", "defaultValue": 3, "min": 2, "max": 6, "step": 1 },
    { "key": "showWord", "type": "BOOLEAN", "label": "Show the word", "defaultValue": false },
    { "key": "pace", "type": "ENUM_SELECT", "label": "Pace", "defaultValue": "calm", "options": [{ "value": "calm", "label": "Calm" }, { "value": "fast", "label": "Fast" }] },
    { "key": "extraWords", "type": "STRING_LIST", "label": "Extra words", "defaultValue": [] }
  ]
}
```

## 5. index.html and the runtime

`index.html` is a normal HTML5 page. The host adds its own script before all of yours; it creates `window.MDMBridge`. **Don't add a script tag for it and don't define `MDMBridge` yourself.**

### 5.1 One round, step by step

1. The host loads `index.html` in a fresh page.
2. Your script defines `window.MDM = { init: function (config) { … } }`. This MUST happen within 5 seconds of loading, so define it straight away, not after a download.
3. The host calls `MDM.init(config)` once.
4. Your game sets up the round, draws it, and MUST call `MDMBridge.onReady()`. Until then the child sees a loading spinner over the game. The clock for `minSecondsPerPuzzle` starts here.
   A learning game makes its question and win condition from `config.seed`, `config.grade` and `config.settings` ([5.6](#56-what-must-be-repeatable-and-what-may-be-random)).
5. The child plays.
6. Your game calls `MDMBridge.submitAnswer(passed, result)` once. The host **takes the game off the screen at that moment** and shows its own page: praise and the time earned, or the right answer. Play your own animation *before* you call it, and keep that under 2 seconds.
7. For the next round, or when the child tries the same one again, everything starts over at step 1.

### 5.2 `window.MDM`: what the host calls

| Function | | When |
| --- | --- | --- |
| `init(config)` | required | Once, when the page has loaded |
| `pause()` | optional | The game loses the screen, or the child pauses. Stop timers, animation and sound |
| `resume()` | optional | It is back |
| `setMuted(muted)` | optional | `true` or `false`, from the host's Mute button. Needed with `showMute` |
| `destroy()` | optional | The game is about to be closed. Stop everything |

### 5.3 `config`

```json
{
  "seed": "12345678901234567890",
  "grade": "G2",
  "settings": { "choices": 3 },
  "locale": "en-CA",
  "permissions": ["speak", "vibrate"],
  "savedState": {},
  "accessibilityPrefs": { "reducedMotion": false, "colorblindMode": false, "highContrast": false },
  "safeAreaInsets": { "top": 24, "bottom": 0, "left": 0, "right": 0 },
  "replayMode": false,
  "replayState": null
}
```

| Key | Type | Meaning |
| --- | --- | --- |
| `seed` | string | A whole number from 0 to 2^64 − 1, in decimal. It doesn't fit a JavaScript number: pass the text to `MDMBridge.random`. An arcade game can ignore it. A child's rounds of a game on one device have seeds that count up by one from a random start, so a game with a list of N questions can use `Number(seed.slice(-15)) % N` to show every question once before one comes back; **Try** and replays may give any seed |
| `grade` | string | One of the grades. In **Try** a parent can pick any of yours |
| `settings` | object | Every key of your `settingsSchema` |
| `locale` | string | The device's language tag, such as `fr-CA`. Compare the part before the dash with your languages, and use your first one when none fits |
| `permissions` | array of strings | What the game may use right now. The same as `MDMBridge.permissions` |
| `savedState` | object | What the game last saved for this child with `saveState`, or `{}` |
| `accessibilityPrefs` | object | Three booleans from the child's profile. Follow them |
| `safeAreaInsets` | object | Space in CSS pixels that the camera notch or system bars cover. Keep it free |
| `replayMode` | boolean | `true` when a parent looks at a played round |
| `replayState` | any | In a replay: the `result` your game passed to `submitAnswer`. Otherwise `null` |

There may be more keys, for older games. Ignore them.

### 5.4 `window.MDMBridge`: what the game calls

These need no permission and return nothing, except `random`:

| Function | Meaning |
| --- | --- |
| `onReady()` | The round is on the screen. MUST be called |
| `submitAnswer(passed, result)` | The round is over. MUST be called exactly once. `passed` is a boolean, `result` an object ([5.5](#55-the-result)) |
| `random(seed)` | Returns a function that gives numbers from 0 up to, but not including, 1, like `Math.random`. The same seed gives the same numbers on every device |
| `requestSkip()` | The child wants another puzzle. The host already shows a Skip button, so you rarely need this. It can use up one of the child's skips |
| `saveState(state)` | Keeps `state`, an object of at most 64 KB as JSON, for this child on all their devices. It replaces the last one. For stars or levels, never for the running round |
| `reportProgress(data)` | A step within a round, at most 4 KB. For diagnosis only |
| `reportError(error)` | `{"code": string, "message": string, "fatal": boolean}`. `fatal: true` replaces the game by a page with Try again and Skip. Errors you don't catch are reported by themselves, as not fatal. After a fatal or uncaught error the child can skip the round for free |

The functions that need a permission are in [section 6](#6-permissions).

### 5.5 The `result`

An object of at most 64 KB as JSON. Every key is optional, but a learning game SHOULD give the first three:

| Key | Type | Used for |
| --- | --- | --- |
| `prompt` | string | The question, in words. Parents read it in the reports |
| `answer` | string | The right answer. Parents read it, and **the host shows it to a child who missed the round** (up to 200 characters) |
| `given` | string | What the child answered. Parents read it |
| `score`, `maxScore` | number | Shown after an arcade game |
| `stars` | whole number, 0 to 5 | Shown after an arcade game |
| `durationMs` | whole number, 0 or more | How long the child took |
| `telemetry` | object | Anything else worth keeping, at most 16 KB |
| your own keys | any | Whatever a replay needs to show the child's answer: moves, positions, choices |

**The game never decides the reward.** `passed` is all the host takes from it. A learning round earns when `passed` is `true`, it lasted at least `minSecondsPerPuzzle`, the child didn't leave the screen, and the day's limit isn't reached. Don't show earned minutes or promise any.

Be fair and honest about `passed`: `true` only when the child solved the puzzle. Two or three tries within a round are fine. After a miss the host itself offers the same puzzle again.

### 5.6 What must be repeatable, and what may be random

**The seed sets up the question. It doesn't have to script the play.** How much must be repeatable depends on `kind`:

| | Learning game | Arcade game |
| --- | --- | --- |
| The question or task: numbers, words, choices, the right answer | MUST come from `seed`, `grade` and `settings` | Free: random is fine |
| The win condition: what makes `passed` true | MUST be fixed by the same three before play starts | Free: score, time survived, or anything else |
| Everything that happens during play: obstacles, enemies, physics, timing, bonuses, effects | Free: `Math.random()`, the clock and `savedState` are fine | Free |
| `replay` | `"EXACT"` or `"START"` | `"NONE"` is fine, and the default |

Why: a learning round earns screen time, and a parent must be able to open a disputed round and see what was asked and what counted as right. Nothing depends on an arcade round, so nobody needs to see it again.

An arcade game may ignore `seed` altogether.

**For the seeded part of a learning game:**

```js
var random = MDMBridge.random(config.seed);
function whole(min, max) { return min + Math.floor(random() * (max - min + 1)); }  // both ends included
function shuffle(list) {
  var a = list.slice();
  for (var i = a.length - 1; i > 0; i--) { var j = whole(0, i), t = a[i]; a[i] = a[j]; a[j] = t; }
  return a;
}
```

- Make the whole question and its answer in one go in `init`, before play starts. MUST NOT use `Math.random()`, the date, the time, the screen size or `savedState` for it.
- Always draw from `random` in the same order, and never while the child plays: how often that happens depends on the child and the device. Use `Math.random()` for the action.
- `list.sort(function () { return random() - 0.5; })` isn't the same in every browser. Use the shuffle above.

### 5.7 Choosing `replay`

| Value | Use it when | What a replay shows |
| --- | --- | --- |
| `"EXACT"` | Nothing but the child's own answer changes the round: quizzes, puzzles, sums | The same screen the child saw, and the child's answer |
| `"START"` | The question is seeded, but the play around it is random or depends on skill and timing: most action games that teach | The same question, choices and win condition, and what the child reported. Not the flight, the dodging or the crash |
| `"NONE"` | Nothing can be rebuilt. For arcade games | Only the texts of the `result`. The game isn't opened |

A replay opens the same page, with the same seed, grade, settings and version, plus `replayMode: true` and `replayState`. The game MUST still call `onReady()`. It SHOULD then

- draw the question as it was, and mark what the child answered and what was right;
- with `"START"`: show the question and the outcome as a still picture or a short list instead of starting the action.

Nothing a replay submits is stored, so letting the parent play on is fine. `replayState` can be `null` or hold only what a skipped round left: check before you use it.

### 5.8 Example: an action game that teaches

*Ring Pilot*: a ship flies through space and dodges rocks. A sum such as 7 + 5 = ? is on the screen, and the child has to fly through the rings with the right numbers in the right order. It is a learning game with `"replay": "START"`. This is a sketch: `makeQuestion`, `drawQuestion`, `startFlight`, `endFlight` and `showSummary` are yours to write.

```js
function init(config) {
  // Seeded: the question, the numbers on the rings and what wins. The same for every replay.
  var question = makeQuestion(MDMBridge.random(config.seed), config.grade);
  // for example { text: '7 + 5 = ?', rings: [2, 9, 1, 4], order: [1, 2], answer: '12' }
  var hits = [];

  if (config.replayMode) {
    showSummary(question, (config.replayState || {}).hits || []);   // no flying
    MDMBridge.onReady();
    return;
  }
  drawQuestion(question);
  MDMBridge.onReady();
  startFlight({
    // Free: rocks, speed, sparks and where the ship drifts are random and never repeated.
    nextRock: function () { return { x: Math.random(), size: 0.5 + Math.random() }; },
    onRing: function (number) {
      hits.push(number);
      if (hits.length < question.order.length) return;
      var passed = hits.join() === question.order.join();          // the seeded win condition
      endFlight(function () {
        MDMBridge.submitAnswer(passed, {
          prompt: question.text, answer: question.answer, given: hits.join(''), hits: hits
        });
      });
    }
  });
}
```

What makes this one work:

- **The learning decides `passed`, not the flying.** Hitting a rock costs a moment, sends the ship back or slows it down. It isn't a wrong answer. If a flight can end without an answer, submit `passed: false` with a `given` such as `"Crashed before answering"`.
- **The question can always be solved.** The rings that are needed come round again when the child misses them, whatever the random part does.
- **`pause()` and `resume()` are required in practice**: stop the loop and the clock, or the ship crashes while the child is away.
- **The speed doesn't depend on the device.** Move by the time since the last frame, not by a fixed step for each frame, and cap that time at about 50 ms.

## 6. Permissions

**Without any permission a game can use everything a browser offers for its own files:** inline and generated scripts, WebAssembly, web workers, canvas, SVG, WebGL, Web Audio, audio and video files from the package, touch, mouse and keyboard, gamepads, motion sensors, `fetch` of its own files, `localStorage` and IndexedDB. In the web viewer storage lasts only as long as the page, so use `saveState` for what matters.

**Without a permission it can't** reach the internet, use the camera, microphone or location, make the device speak, listen or vibrate, or control the screen and flashlight.

Each entry of `permissions` is a name, or an object with a `reason` that the parent reads (at most 200 characters). Ask only for what the game uses.

| Name | What the game then uses | Works at once |
| --- | --- | --- |
| `speak` | `MDMBridge.speak(text, {rate})` reads up to 2000 characters aloud, offline. `rate` 1 is normal, 0.5 half as fast. The promise resolves when it has finished. With `onWord: (start, end) => …` in the options the game hears where each word begins in the text, to light it up as it is read; not every voice tells, so a game that hears nothing in the first half second should guess from the lengths of the words. `MDMBridge.stopSpeaking()` stops it | yes |
| `vibrate` | `MDMBridge.haptic(style)`: `"LIGHT"`, `"MEDIUM"`, `"SUCCESS"` or `"ERROR"`. Returns nothing | yes |
| `keepAwake` | `MDMBridge.keepAwake(true)` keeps the screen on; `false` ends it. Only for rounds with a long pause between touches | yes |
| `listen` | `MDMBridge.listen({locale: "en-CA"})` listens once and resolves with `{text}`: what was said, or `""`. Android 12 or newer, not in the web viewer | after a parent agrees |
| `brightness` | `MDMBridge.brightness(level)`: 0 to 1, or `null` for the device's own | after a parent agrees |
| `flashlight` | `MDMBridge.flashlight(true)` or `false` | after a parent agrees |
| `camera` | `navigator.mediaDevices.getUserMedia({video: true})` | after a parent agrees |
| `microphone` | `navigator.mediaDevices.getUserMedia({audio: true})` | after a parent agrees |
| `location` | `navigator.geolocation` | after a parent agrees |
| `internet` | `fetch`, pictures, sound and `WebSocket`, by `https` and `wss` only, to the host names in `hosts` and no others. The entry MUST be an object with `hosts`: 1 to 20 names without scheme, port or path. `*.example.org` stands for the subdomains. The server must allow requests from other sites (CORS). Scripts can never be loaded from the internet | after a parent agrees, host by host |

Rules:

- A refusal MUST NOT stop the game. Parents can say no, and many devices have no flashlight or speech recognition. Look in `MDMBridge.permissions` and leave the feature out, for example by hiding the 🔊 button.
- `speak`, `stopSpeaking`, `listen`, `keepAwake`, `brightness` and `flashlight` return promises. A refused one rejects with an `Error` whose `code` is `"NOT_ALLOWED"` (no permission), `"NOT_AVAILABLE"` (not on this device) or `"FAILED"`.
- `speak` also depends on whether read-aloud is on for the child, unless the manifest says `requiresAudio: true`.
- The host turns everything off again when the game pauses, submits or closes.
- `window.speechSynthesis`, `SpeechRecognition` and `navigator.vibrate` don't work everywhere. Use the functions above.

## 7. What the sandbox stops

The game runs alone. These don't work, whatever the manifest says:

- Loading anything from a CDN or other site: scripts, styles, fonts, pictures. **Put every library, font and sound into the package.** With the `internet` permission, only data, pictures, styles and sound from the listed hosts work.
- `alert`, `confirm`, `prompt`, pop-up windows, links to other pages, sending forms, iframes. Build messages into the page; handle a form with buttons and `onclick`.
- Service workers, WebRTC and WebTransport.
- Reading other games, the child's files, or anything about the device or the child. A game is never told who is playing.
- Leaving or reloading the page. Never use `location`.

## 8. Design rules

**Screen**

- The game MUST fit the screen without scrolling or zooming, from a 320 × 480 phone to a large tablet, upright and sideways (or only the one in `orientation`). The web viewer is about 750 × 520.
- Lay it out with flexbox or grid and `%`, `vmin` and `clamp()`. Lay out again on `resize`: the device may be turned during a round.
- Buttons and anything to touch SHOULD be at least 48 × 48 CSS pixels.
- The game has the whole area; don't ask for full screen, and don't draw Skip, Close or Back buttons.

**Browser versions**

- **Prefer ES2022.** Nearly every device that gets browser updates runs it, and it is what a manifest without `ecmaVersion` means. Any version is allowed.
- `ecmaVersion` is a promise about the whole game: syntax, library functions, CSS and other browser features. A device compares it with its browser engine, not with its Android version, and doesn't offer a game it can't run. The children who have an old device never see such a game, so don't ask for more than you use.
- To reach every device write `"ecmaVersion": 2018`. Then leave out what came later: `?.`, `??`, `??=`, `.at()`, `.flat()`, `replaceAll`, `Object.fromEntries`, `#private` fields, `BigInt`, and in CSS `gap` in flexbox, `inset`, `aspect-ratio`, `clamp()`, `:has()` and `dvh`. An older browser skips a CSS line it doesn't know, so a plain value on the line before is enough: `font-size: 24px; font-size: clamp(24px, 9vmin, 72px)`. The built-in games do this.

| `ecmaVersion` | First Chrome or Android System WebView | Came with it, or shortly before |
| --- | --- | --- |
| `2018` or less | any (Chrome 64) | object spread, `async` iteration, CSS grid and variables |
| `2019` | 73 | `.flat()`, `.flatMap()`, `Object.fromEntries`, `catch {}` |
| `2020` | 80 | `?.`, `??`, `BigInt`, `matchAll`, CSS `clamp()`, `min()` and `max()` |
| `2021` | 85 | `??=`, `replaceAll`, `Promise.any`, CSS `gap` in flexbox |
| `2022` | 94 | class fields, `#private`, `.at()`, `Object.hasOwn`, CSS `aspect-ratio` and `inset` |
| `2023` | 110 | `toSorted`, `findLast`, `structuredClone`, CSS `:has()`, container queries and `dvh` |
| `2024` | 119 | `Object.groupBy`, `Promise.withResolvers` |
| `2025` | 136 | iterator helpers, `Set` methods, `Promise.try` |

A build tool can do the syntax for you (`target: "es2022"` in esbuild or Vite), but it doesn't add missing library functions or CSS.

**Children**

- Follow `accessibilityPrefs`. `reducedMotion`: no moving, flashing or shaking. `highContrast`: strong contrast and outlines. `colorblindMode`: don't tell things apart by colour alone, which is best always.
- Say what to do in one short sentence. For `JK` to `G1`, offer to read it aloud with `speak`.
- Be kind about mistakes: say what was wrong and show the right answer. No shaming. In a learning game, action may be exciting, but a crash or a slow hand is not a wrong answer, and there is always time to think about the question.
- No advertising, no purchases, no collecting of data, nothing frightening or unsuitable for the grades.
- Start sound only after the child's first touch, and give it a setting or `showMute`.

**Robustness**

- Never leave a blank screen. The host lets the child skip for free after 15 seconds without `onReady()`, when the page stops answering, and after a fatal or uncaught error. A game that broke down isn't offered again until the child leaves the page, unless nothing else is left. If something the round needs fails, call `reportError({code: "LOAD", message: "…", fatal: true})`.
- Call `submitAnswer` once: disable the buttons, or keep a flag.
- When there is no host, because someone opened `index.html` in a browser, the game SHOULD start itself with a sample `config`. The example shows how.

## 9. Complete example

Two files. Packed together they install and run as they are. Copy the structure for your own game.

`manifest.json`

```json
{
  "specVersion": "3.0",
  "id": "missing-part",
  "name": "Missing Part",
  "version": "1.0.0",
  "description": "Find the number that completes the sum.",
  "kind": "LEARNING",
  "supportedGrades": ["G1", "G2", "G3"],
  "curriculumStrands": ["MATH_NUMBER"],
  "supportedLocales": ["en", "fr"],
  "orientation": "ANY",
  "ecmaVersion": 2018,
  "minSecondsPerPuzzle": 3,
  "replay": "EXACT",
  "permissions": [
    { "name": "speak", "reason": "Reads the question aloud" },
    "vibrate"
  ],
  "settingsSchema": [
    {
      "key": "choices",
      "type": "INT_RANGE",
      "label": "Answers to choose from",
      "description": "More answers make guessing harder.",
      "defaultValue": 4,
      "min": 2,
      "max": 6,
      "step": 1
    }
  ]
}
```

`index.html`

```html
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, user-scalable=no">
<title>Missing Part</title>
<style>
  html, body { margin: 0; height: 100%; overflow: hidden; }
  body { box-sizing: border-box; background: #14213d; color: #fff; font-family: system-ui, sans-serif; text-align: center;
         touch-action: manipulation; -webkit-user-select: none; user-select: none; }
  main { height: 100%; display: flex; flex-direction: column; justify-content: space-evenly; align-items: center; }
  #task { font-size: 24px; font-size: clamp(24px, 9vmin, 72px); font-weight: 700; }
  #answers { display: flex; flex-wrap: wrap; justify-content: center; max-width: 95%; }
  button { min-width: 64px; min-height: 64px; margin: 8px; padding: 0 20px; border: 4px solid transparent; border-radius: 16px;
           background: #fca311; color: #14213d; font-size: 20px; font-size: clamp(20px, 6vmin, 40px); font-weight: 700; }
  button.right { border-color: #fff; background: #7bd389; }
  button.wrong { border-style: dashed; border-color: #fff; background: #ff9b9b; }
  #note { min-height: 1.5em; font-size: 16px; font-size: clamp(16px, 4vmin, 28px); }
  .contrast { background: #000; }
  .contrast button { background: #ff0; color: #000; }
</style>
</head>
<body>
<main>
  <div id="task"></div>
  <div id="answers"></div>
  <div id="note" role="status"></div>
  <button id="say" aria-label="Read aloud" hidden>🔊</button>
</main>
<script>
(function () {
  'use strict';
  var TEXT = {
    en: { say: 'Which number is missing?', right: 'Yes!', wrong: 'Not quite. Look:' },
    fr: { say: 'Quel nombre manque ?', right: 'Oui !', wrong: 'Pas tout à fait. Regarde :' }
  };
  // The biggest sum for each grade.
  var LIMIT = { G1: 10, G2: 20, G3: 100 };

  // Without a host the page was opened in a plain browser: a stand-in for trying it out.
  var hosted = !!window.MDMBridge;
  var host = window.MDMBridge || {
    permissions: [],
    onReady: function () {},
    submitAnswer: function (passed, result) { console.log('submitAnswer', passed, result); },
    random: function () { return Math.random; }
  };
  function el(id) { return document.getElementById(id); }

  // The whole puzzle, from nothing but the seed, the grade and the settings: this is a learning game.
  function makePuzzle(config) {
    var random = host.random(config.seed);
    function whole(min, max) { return min + Math.floor(random() * (max - min + 1)); }
    var limit = LIMIT[config.grade] || 10;
    var sum = whole(5, limit);
    var first = whole(1, sum - 1);
    var missing = sum - first;
    var choices = [missing];
    while (choices.length < config.settings.choices) {
      var other = whole(0, limit);
      if (choices.indexOf(other) < 0) choices.push(other);
    }
    for (var i = choices.length - 1; i > 0; i--) {
      var j = whole(0, i), t = choices[i];
      choices[i] = choices[j];
      choices[j] = t;
    }
    return { sum: sum, first: first, missing: missing, choices: choices };
  }

  function init(config) {
    var puzzle = makePuzzle(config);
    var text = TEXT[String(config.locale).split('-')[0]] || TEXT.en;
    var prefs = config.accessibilityPrefs || {};
    var inset = config.safeAreaInsets || {};
    var started = Date.now();
    var over = false;

    document.body.style.padding = ['top', 'right', 'bottom', 'left'].map(function (side) { return (inset[side] || 0) + 'px'; }).join(' ');
    document.body.classList.toggle('contrast', !!prefs.highContrast);

    function sentence(n) { return puzzle.first + ' + ' + n + ' = ' + puzzle.sum; }
    el('task').textContent = sentence('?');
    el('note').textContent = text.say;

    // Marks the right answer, and the child's own when it was another one.
    function show(given) {
      Array.prototype.forEach.call(el('answers').children, function (b) {
        if (b.textContent === String(puzzle.missing)) b.classList.add('right');
        else if (b.textContent === String(given)) b.classList.add('wrong');
      });
      el('task').textContent = sentence(puzzle.missing);
    }

    function answer(given) {
      if (over) return;
      over = true;
      var passed = given === puzzle.missing;
      show(given);
      el('note').textContent = passed ? text.right : text.wrong + ' ' + sentence(puzzle.missing);
      if (host.permissions.indexOf('vibrate') >= 0) host.haptic(passed ? 'SUCCESS' : 'ERROR');
      // The host takes the game away once it has the answer, so let the child see theirs first.
      setTimeout(function () {
        host.submitAnswer(passed, {
          prompt: sentence('?'),
          answer: String(puzzle.missing),
          given: String(given),
          durationMs: Date.now() - started
        });
      }, passed ? 800 : 1800);
    }

    puzzle.choices.forEach(function (n) {
      var b = document.createElement('button');
      b.textContent = n;
      b.onclick = function () { answer(n); };
      el('answers').appendChild(b);
    });

    if (host.permissions.indexOf('speak') >= 0) {
      el('say').hidden = false;
      el('say').onclick = function () {
        host.speak(text.say + ' ' + puzzle.first + ' + … = ' + puzzle.sum).catch(function () { el('say').hidden = true; });
      };
    }

    // A parent looks at a played round: show what the child chose.
    if (config.replayMode && config.replayState && config.replayState.given !== undefined) {
      over = true;
      show(config.replayState.given);
      el('note').textContent = '👉 ' + config.replayState.given;
    }
    host.onReady();
  }

  // This game has no timers or sound to stop, so pause, resume, setMuted and destroy are left out.
  window.MDM = { init: init };

  if (!hosted) init({ seed: '1', grade: 'G2', locale: navigator.language, settings: { choices: 4 }, replayMode: false, replayState: null });
})();
</script>
</body>
</html>
```

## 10. Checklist

**The upload is refused when**

- [ ] the archive isn't one of the kinds in section 3, is too big, or holds links or unsafe paths;
- [ ] `manifest.json` or `index.html` is missing, or sits deeper than one folder;
- [ ] `manifest.json` isn't strict JSON;
- [ ] `specVersion`, `id`, `name`, `version` or `supportedGrades` is missing or malformed;
- [ ] a `settingsSchema` field breaks its rules, such as a default outside `min` and `max`;
- [ ] the same `id` and `version` were uploaded before with other content.

**The game is broken when**

- [ ] `window.MDM.init` isn't defined, or `MDMBridge.onReady()` is never called;
- [ ] `submitAnswer` is never called on some way to end the round, or is called twice;
- [ ] it plays several rounds in one page load, or waits for the host to call `init` again;
- [ ] it is a learning game and its question or win condition uses `Math.random()` or the time, so a replay asks something else;
- [ ] it loads a library, font or picture from the internet;
- [ ] a file name differs in upper and lower case from how it is referred to;
- [ ] it stops when a permission is refused;
- [ ] an `ENUM_SELECT` value is compared with a number instead of a string.

**Before you deliver**

- [ ] Every grade in `supportedGrades` gives a puzzle that fits its age, for any seed. No endless loops, no puzzle without or with two right answers.
- [ ] `prompt`, `answer` and `given` are filled in, in words a parent understands.
- [ ] A learning game: with `replayMode` the same question and the child's answer are visible, and `replay` is `EXACT` or `START`.
- [ ] An action game: it pauses, runs at the same speed on every device, and can always be won.
- [ ] It fits a small phone upright and a tablet sideways without scrolling.
- [ ] `ecmaVersion` is the version the code really needs, library functions and CSS included.
- [ ] `version` is higher than in the last delivery.

**Testing.** **Try** in the web app plays the game with any grade and seed. In a learning game the same seed must give the same question twice. The permissions window lists notes about anything odd in the package.

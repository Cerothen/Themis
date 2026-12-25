# Themis game package specification, version 3.0

This document is all you need to write a game for Themis and pack it into a file that installs. It is written for people and for AI assistants (Claude, Gemini, Grok, ChatGPT and others), and it stands on its own: nothing outside it is required.

**MUST** and **MUST NOT** mean the game fails, or the upload is refused, otherwise. **SHOULD** means the game works but is worse. **MAY** is your choice.

## 1. Instructions for an AI assistant

When someone gives you this document and asks for a game:

1. Decide the learning goal, the grades and how one round is played. If they didn't say, choose sensibly, say what you chose, and carry on. Prefer something to do and to look at over a plain question with buttons ([section 8.1](#81-make-it-fun)).
2. Write `manifest.json` ([section 4](#4-manifestjson)) and `index.html` ([section 5](#5-indexhtml-and-the-runtime)). Start from the complete example in [section 9](#9-complete-example); it already does everything that is required, and shows a small animation and words that light up as they are read. Put CSS and JavaScript inside `index.html` unless the game is large.
3. Make `preview.png`, the one picture children pick the game by ([section 4.5](#45-the-preview-picture)).
4. Check your work against [section 10](#10-checklist).
5. Deliver **one archive**, such as `my-game-1.0.0.zip`, with `manifest.json`, `index.html` and `preview.png` at its top ([section 3](#3-the-package)). If you can't create files, give every file in full, each in its own code block under its file name, and the command that packs them.
6. When you change a game that was already delivered, keep its `id` and raise its `version`.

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
├── preview.png        recommended: the one picture children pick the game by (section 4.5)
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
    for name in ["manifest.json", "index.html", "preview.png"]:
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
| `preview` | string | none | The picture children see where they pick a game, as its path in the package, such as `"preview.png"`. See [4.5](#45-the-preview-picture) |
| `curriculumStrands` | array of strings | `[]` | Your own tags, such as `["MATH_TIME"]`. At most 50 |
| `supportedLocales` | array of strings | `["en"]` | Languages the game has text for, as language tags: `["en", "fr"]`. The first is the fallback |
| `orientation` | string | `"ANY"` | `"ANY"`, `"LANDSCAPE"` or `"PORTRAIT"`. The app turns the screen; the web viewer doesn't |
| `minSecondsPerPuzzle` | number | `10` | 0 to 600. A round finished sooner after `onReady()` earns nothing, which stops fast guessing. Set it below the time a quick child honestly needs |
| `ecmaVersion` | number | `2022` | The oldest JavaScript version, as a year, that runs the game: `2018` to `2025`. A device whose browser is older doesn't offer the game. See [Browser versions](#82-rules-for-every-game) |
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
  "preview": "preview.png",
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

### 4.5 The preview picture

Children pick a game from a grid of pictures. A package SHOULD hold **exactly one picture for that**; no icon, logo, banner or second size is needed. Pictures that the game itself uses are up to you and have nothing to do with it.

| | |
| --- | --- |
| File | `preview.png` at the top of the package, beside `manifest.json` |
| In the manifest | `"preview": "preview.png"`. Without this line the picture isn't found, whatever its name |
| Format | PNG. JPEG (`preview.jpg`) and WebP (`preview.webp`, not animated) work too. **No SVG, no GIF** |
| Size | 960 by 720 pixels, which is 4 wide by 3 high. At least 480 by 360. Of another shape only the middle 4 by 3 is shown |
| Weight | Under 300 KB; 8 MB is the limit |
| Background | Filled to all four edges. See-through parts turn white |

What to show:

- The game at its most typical moment, large and simple: a few bright shapes on a plain background. On a phone it is about 2 cm wide.
- **Nothing that matters in the bottom quarter.** Themis lays a dark band with the game's name over it. Keep a little room at the other edges too, because the corners are rounded.
- No title and no sentences: the name is on the band, and the youngest can't read. Numbers or letters that belong to the game are fine.

How to make it, best first: take a screenshot of the running game in a window of 960 by 720 pixels, with headings and buttons hidden; or draw it with a few lines of code. This makes the picture for the example in [section 9](#9-complete-example), with Python and Pillow:

```python
from PIL import Image, ImageDraw

picture = Image.new("RGB", (960, 720), "#14213d")
d = ImageDraw.Draw(picture)
d.rectangle((0, 470, 960, 720), fill="#3a86c8")                                     # water
for x in (0, 840):
    d.rectangle((x, 370, x + 120, 720), fill="#5a8f4e")                             # banks
d.rectangle((120, 370, 480, 430), fill="#e0b070", outline="#14213d", width=5)       # the plank that is there
d.rectangle((490, 210, 830, 270), fill="#7bd389", outline="#14213d", width=5)       # the one that drops in
d.rounded_rectangle((170, 270, 390, 340), 24, fill="#ff6b6b")                       # car
d.polygon(((210, 275), (240, 215), (320, 215), (350, 275)), fill="#dff3ff")
for x in (220, 340):
    d.ellipse((x - 30, 312, x + 30, 372), fill="#222222")
picture.save("preview.png")
```

A picture that is missing, broken or of another kind never stops the upload: the parent sees a note and the game appears with its name alone. So if you can't make picture files, leave both the file and the `preview` line out and say so; a parent can add a picture under **Learning › Custom games**, in the game's menu under **Picture**.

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
| `speak` | `MDMBridge.speak(text, {rate})` reads up to 2000 characters aloud, offline. `rate` 1 is normal, 0.5 half as fast. The promise resolves when it has finished. `onWord: (start, end) => …` in the options tells which word is being said, to light it up ([6.1](#61-reading-aloud-light-up-each-word)). `MDMBridge.stopSpeaking()` stops it | yes |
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

### 6.1 Reading aloud: light up each word

A child who hears a text and sees each word light up at the same moment learns which word is which. **Whenever a game reads aloud a text that is on the screen, it SHOULD light up each word as it is said.** The built-in games all do.

The [example](#9-complete-example) has this ready to use: copy `showWords`, `readAloud`, `stopReading` and the `.word` styles as they are.

```js
showWords(el('task'), '3 + ? = 9', text.signs);      // puts the text on the screen, one <span class="word"> for each word
showWords(el('note'), 'Which number is missing?');
readAloud([el('note'), el('task')]);                 // reads both, in this order, and lights up word after word
```

How it works, in case you write your own:

- `speak(text, {rate, onWord})` calls `onWord(start, end)` as each word begins. Both are places in the **text you gave to `speak`**, counted like `text.slice(start, end)`. Use `start` only: some voices give no true `end`.
- What is said is often not what is shown: "+" is said "plus", and "?" for a missing number "what". So keep a list of where each shown word begins in the spoken text, and light up the last one that begins at or before `start`.
- **Not every voice calls `onWord`.** When nothing has come after about 450 ms, go through the words by yourself: about 130 ms for each word plus 62 ms for each letter, divided by `rate`. Stop guessing as soon as `onWord` is called.
- A new `speak` ends the one before it, whose promise then resolves. Late calls of the old one MUST NOT touch the new highlight: number the readings and ignore all but the last.
- Take the highlight away when the promise resolves or rejects, when the child answers, and in `pause()`.
- Light a word up with a background and text colour that stand out clearly, also with `highContrast`. Don't change its size or weight, or the line moves with every word. This is a colour change, not motion, so keep it with `reducedMotion`.
- Pictures can join in: when the voice says "three apples", let the three apples glow or bounce.
- Read when the child presses 🔊, not before the first touch. For `JK` to `G1`, the answers SHOULD have a way to be read as well.
- When the word itself is the question, as in a spelling game, don't show it, and so don't light it up.

## 7. What the sandbox stops

The game runs alone. These don't work, whatever the manifest says:

- Loading anything from a CDN or other site: scripts, styles, fonts, pictures. **Put every library, font and sound into the package.** With the `internet` permission, only data, pictures, styles and sound from the listed hosts work.
- `alert`, `confirm`, `prompt`, pop-up windows, links to other pages, sending forms, iframes. Build messages into the page; handle a form with buttons and `onclick`.
- Service workers, WebRTC and WebTransport.
- Reading other games, the child's files, or anything about the device or the child. A game is never told who is playing.
- Leaving or reloading the page. Never use `location`.

## 8. Design rules

### 8.1 Make it fun

None of this is required, and a simple game that works beats a rich one that doesn't. But children come back to games that are fun to look at and to play, so aim for it wherever it is practical.

**Let the child do something.** Dragging, building, steering, pouring, cutting, sorting, aiming or drawing is better than picking one of four buttons. The best action *is* the learning: moving the clock's hands teaches more than choosing the right clock.

**Let the picture carry the idea.** Animation SHOULD show what the question is about, above all what an answer *does*. A wrong answer is then not just marked wrong: the child sees why.

| Topic | A plain question | The same as something to play with |
| --- | --- | --- |
| Adding | 3 + ? = 9, four buttons | A bridge has a gap. The child picks a plank, it drops in, and it is too short, too long, or the car drives across |
| Sharing, division | 12 ÷ 3 = ? | Drag cookies onto three plates until every monster has the same, and they munch |
| Fractions | Which is more, 1/2 or 1/3? | Cut a pizza, and lay the slices on top of each other |
| Telling time | Read the clock | Turn the hands; the sun, the sky and what the family is doing change with them |
| Measuring | How long is the pencil? | Pull a ruler along a caterpillar that stretches from mark to mark |
| Letters, spelling | Choose the right word | Letters float by as balloons; the right ones pull a train out of the station |
| Reading | Answer about a text | The scene acts out the sentence that the child puts together |
| Nature, science | What do plants need? | Give a seed water, light and warmth, and watch what grows |
| Percentages, algebra | Solve for x | Keep a balance level by doing the same to both sides |

**Bring it to life.** Something small should answer every touch: a button gives way, a dragged piece lifts, a right piece snaps in, a character looks up. Give the game a place, a character or a tiny story. End a solved round with a short scene of its own.

**Make the art yourself, inside the package.** There is no internet and no need for it:

- inline SVG or plain CSS shapes: sharp on every screen, tiny, and easy to move piece by piece. A few circles and rounded boxes make a good frog, car or robot;
- canvas or WebGL for many moving things, such as sparks, water or a flight;
- emoji for quick pictures. They look different from device to device, so never let the answer depend on a detail of one;
- pictures, sprite sheets, fonts and sounds as files in `assets/`, with a licence that allows it. Web Audio can make simple sounds without any file.

**Keep it smooth and keep it about the learning.**

- Animate `transform` and `opacity` with CSS or `requestAnimationFrame`; they run well on old tablets, while moving `left`, `width` or big shadows doesn't.
- Decoration MUST NOT cover the question, give away the answer, or keep moving next to a text the child has to read.
- Never make the child wait: let effects run beside the play, and keep the last one under 2 seconds.
- With `reducedMotion`, show the end of the movement at once. The game must make sense without it.
- Stop animation in `pause()` if it matters for the round.
- What moves for show may be random. What the picture says about the question comes from the seed ([5.6](#56-what-must-be-repeatable-and-what-may-be-random)).
- Fit the age: big, calm and clear for `JK` to `G1`; more challenge and less cuteness for `G6` to `G8`.

### 8.2 Rules for every game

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
- Say what to do in one short sentence. For `JK` to `G1`, offer to read it aloud with `speak`, with [each word lit up](#61-reading-aloud-light-up-each-word).
- Be kind about mistakes: say what was wrong and show the right answer. No shaming. In a learning game, action may be exciting, but a crash or a slow hand is not a wrong answer, and there is always time to think about the question.
- No advertising, no purchases, no collecting of data, nothing frightening or unsuitable for the grades.
- Start sound only after the child's first touch, and give it a setting or `showMute`.

**Robustness**

- Never leave a blank screen. The host lets the child skip for free after 15 seconds without `onReady()`, when the page stops answering, and after a fatal or uncaught error. A game that broke down isn't offered again until the child leaves the page, unless nothing else is left. If something the round needs fails, call `reportError({code: "LOAD", message: "…", fatal: true})`.
- Call `submitAnswer` once: disable the buttons, or keep a flag.
- When there is no host, because someone opened `index.html` in a browser, the game SHOULD start itself with a sample `config`. The example shows how.

## 9. Complete example

Two files, and `preview.png` from [section 4.5](#45-the-preview-picture). Packed together they install and run as they are. Copy the structure for your own game.

A bridge has a gap, and the child picks the plank that fills it. The plank drops in, so the child sees whether it is too short, too long or right, and then the car drives across. 🔊 reads the question and lights up each word.

`manifest.json`

```json
{
  "specVersion": "3.0",
  "id": "missing-part",
  "name": "Missing Part",
  "version": "1.0.0",
  "description": "Pick the plank that fills the gap in the bridge, and so completes the sum.",
  "kind": "LEARNING",
  "preview": "preview.png",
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
  .word { border-radius: 0.2em; }
  .word.lit { background: #ffe066; color: #14213d; box-shadow: 0 0 0 0.12em #ffe066; }
  #scene { width: 96%; height: 32%; }
  #plank { transform: translateY(-220px); transition: transform 0.45s ease-in; }
  #plank.down { transform: none; }
  #car { transition: transform 0.9s ease-in-out 0.5s; }
  #car.over { transform: translateX(880px); }
  .still #plank, .still #car { transition: none; }
  #answers { display: flex; flex-wrap: wrap; justify-content: center; max-width: 95%; }
  button { min-width: 64px; min-height: 64px; margin: 8px; padding: 0 20px; border: 4px solid transparent; border-radius: 16px;
           background: #fca311; color: #14213d; font-size: 20px; font-size: clamp(20px, 6vmin, 40px); font-weight: 700; }
  button.right { border-color: #fff; background: #7bd389; }
  button.wrong { border-style: dashed; border-color: #fff; background: #ff9b9b; }
  #note { min-height: 1.5em; font-size: 16px; font-size: clamp(16px, 4vmin, 28px); }
  .contrast { background: #000; }
  .contrast button { background: #ff0; color: #000; }
  @media (max-height: 420px) { button { min-height: 48px; margin: 4px; } }
</style>
</head>
<body>
<main>
  <div>
    <span id="task"></span>
    <button id="say" aria-label="Read aloud" hidden>🔊</button>
  </div>
  <!-- The bridge is 800 wide and starts at 100. piece() adds the planks. -->
  <svg id="scene" viewBox="0 0 1000 260" aria-hidden="true">
    <rect y="215" width="1000" height="45" fill="#3a86c8"/>
    <path d="M0 150h100v110H0zM900 150h100v110H900z" fill="#5a8f4e"/>
    <g id="parts"></g>
    <g id="car">
      <path d="M12 118q0-18 18-18l10-24h34l12 24q14 0 14 18v14H12z" fill="#ff6b6b"/>
      <path d="M46 82h11v18H39zM62 82h9l9 18H62z" fill="#dff3ff"/>
      <circle cx="33" cy="135" r="14" fill="#222"/><circle cx="78" cy="135" r="14" fill="#222"/>
      <circle cx="33" cy="135" r="6" fill="#ccc"/><circle cx="78" cy="135" r="6" fill="#ccc"/>
    </g>
  </svg>
  <div id="answers"></div>
  <div id="note" role="status"></div>
</main>
<script>
(function () {
  'use strict';
  // signs: how a voice should say what isn't a word. \u00a0 is a space that doesn't part two words.
  var TEXT = {
    en: { say: 'Which number is missing?', right: 'Yes!', wrong: 'Not quite. Look:', signs: { '+': 'plus', '=': 'equals', '?': 'what' } },
    fr: { say: 'Quel nombre manque\u00a0?', right: 'Oui\u00a0!', wrong: 'Pas tout à fait. Regarde\u00a0:', signs: { '+': 'plus', '=': 'égale', '?': 'combien' } }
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

  // --- Reading aloud, with each word lit up as it is said. Copy this part as it is. ---

  // Puts a text into an element, each word in a <span class="word">. signs: { '+': 'plus' } and the like.
  function showWords(element, text, signs) {
    element.textContent = '';
    text.split(/ +/).filter(Boolean).forEach(function (word, i) {
      if (i) element.appendChild(document.createTextNode(' '));
      var span = document.createElement('span');
      span.className = 'word';
      span.textContent = word;
      span.setAttribute('data-say', (signs && signs[word]) || word);
      element.appendChild(span);
    });
  }

  var reading = 0, guessing = 0;
  function light(span) {
    Array.prototype.forEach.call(document.querySelectorAll('.word.lit'), function (s) { s.classList.remove('lit'); });
    if (span) span.classList.add('lit');
  }
  function stopReading() {
    if (!reading) return;
    reading++;                       // whatever the last reading still reports is ignored
    clearTimeout(guessing);
    light(null);
    host.stopSpeaking();
  }
  // Reads elements filled by showWords, one after the other. The promise tells when it is over.
  function readAloud(elements, rate) {
    rate = rate || 1;
    var said = '', words = [], mine = ++reading, told = false;
    elements.forEach(function (element) {
      if (said) said += /[.?!:,]$/.test(said) ? ' ' : '. ';
      Array.prototype.forEach.call(element.querySelectorAll('.word'), function (span, i) {
        if (i) said += ' ';
        words.push({ at: said.length, span: span });
        said += span.getAttribute('data-say');
      });
    });
    // For voices that don't tell which word they are at: a guess from how long the words are.
    function guess(i) {
      if (mine !== reading || told || i >= words.length) return;
      light(words[i].span);
      var length = (i + 1 < words.length ? words[i + 1].at : said.length) - words[i].at;
      guessing = setTimeout(function () { guess(i + 1); }, (130 + 62 * length) / rate);
    }
    clearTimeout(guessing);
    guessing = setTimeout(function () { guess(0); }, 450);
    function end() {
      if (mine !== reading) return;
      clearTimeout(guessing);
      light(null);
    }
    return host.speak(said, {
      rate: rate,
      onWord: function (start) {
        if (mine !== reading) return;
        told = true;
        clearTimeout(guessing);
        var i = words.length - 1;
        while (i > 0 && words[i].at > start) i--;
        if (words[i]) light(words[i].span);
      }
    }).then(end, function (error) { end(); throw error; });
  }

  // --- The game ---

  // Adds a piece of the bridge, as long as its number.
  function piece(x, number, unit, color) {
    var svg = 'http://www.w3.org/2000/svg';
    var g = document.createElementNS(svg, 'g');
    function add(tag, attributes) {
      var e = document.createElementNS(svg, tag);
      Object.keys(attributes).forEach(function (k) { e.setAttribute(k, attributes[k]); });
      return g.appendChild(e);
    }
    add('rect', { x: x, y: 150, width: number * unit, height: 44, fill: color, stroke: '#14213d', 'stroke-width': 3 });
    // Small numbers can be counted.
    for (var i = 1; unit >= 40 && i < number; i++) add('path', { d: 'M' + (x + i * unit) + ' 150v12', stroke: '#14213d', 'stroke-width': 3 });
    var label = add('text', { x: x + Math.min(number * unit, 980 - x) / 2, y: 188, 'text-anchor': 'middle', 'font-size': 30, 'font-weight': 700, fill: '#14213d' });
    label.textContent = number;
    return el('parts').appendChild(g);
  }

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
    document.body.classList.toggle('still', !!prefs.reducedMotion);

    function sentence(n) { return puzzle.first + ' + ' + n + ' = ' + puzzle.sum; }
    showWords(el('task'), sentence('?'), text.signs);
    showWords(el('note'), text.say);
    var unit = 800 / puzzle.sum;
    piece(100, puzzle.first, unit, '#e0b070');

    // Marks the right answer, and the child's own when it was another one, and drops the child's plank into the gap.
    function show(given) {
      Array.prototype.forEach.call(el('answers').children, function (b) {
        if (b.textContent === String(puzzle.missing)) b.classList.add('right');
        else if (b.textContent === String(given)) b.classList.add('wrong');
      });
      showWords(el('task'), sentence(puzzle.missing), text.signs);
      var plank = piece(100 + puzzle.first * unit, given, unit, given === puzzle.missing ? '#7bd389' : '#ff9b9b');
      plank.id = 'plank';
      plank.getBoundingClientRect();   // without this the browser would skip the way down
      plank.classList.add('down');
      if (given === puzzle.missing) el('car').classList.add('over');
    }

    function answer(given) {
      if (over) return;
      over = true;
      stopReading();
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
      }, passed ? 1700 : 1900);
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
        readAloud([el('note'), el('task')]).catch(function () { el('say').hidden = true; });
      };
    }

    // A parent looks at a played round: show what the child chose.
    if (config.replayMode && config.replayState && config.replayState.given !== undefined) {
      over = true;
      show(Number(config.replayState.given));
      el('note').textContent = '👉 ' + config.replayState.given;
    }
    host.onReady();
  }

  // Nothing here has to go on after a pause, so resume, setMuted and destroy are left out.
  window.MDM = { init: init, pause: stopReading };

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
- [ ] Where the game reads a text on the screen aloud, each word lights up as it is said, also with a voice that never calls `onWord`.
- [ ] There is something to do and to look at that helps with the question, where that is practical; with `reducedMotion` it works without movement.
- [ ] An action game: it pauses, runs at the same speed on every device, and can always be won.
- [ ] It fits a small phone upright and a tablet sideways without scrolling.
- [ ] `ecmaVersion` is the version the code really needs, library functions and CSS included.
- [ ] `preview.png` is in the package and named by `preview`: 960 by 720, filled to the edges, no title, nothing important in the bottom quarter.
- [ ] `version` is higher than in the last delivery.

**Testing.** **Try** in the web app plays the game with any grade and seed. In a learning game the same seed must give the same question twice. The permissions window lists notes about anything odd in the package.

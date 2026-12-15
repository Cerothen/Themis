# Custom Game Package Specification (`v2.0`)

**Spec Version:** `2.0` (supersedes `1.0`)  
**Runtime Stack:** Self-contained HTML5, CSS3, ES2020+ JavaScript, Canvas 2D / WebGL2, and Web Audio API (100% offline, zero external dependencies).

---

## 1. Package Archive Format, Security & Hygiene

Every custom game must be packaged as an uncompressed POSIX `.tar` archive (optionally wrapped in `.zip` for distribution) with all core files located at the **root level** of the archive (no nested parent directory).

```text
my-custom-game.tar
├── manifest.json       # Required: Game metadata, capabilities, settings, and contracts
├── index.html          # Required: Entrypoint HTML document
├── styles.css          # Recommended: Responsive viewport-locked styling
├── game.js             # Recommended: Game logic and MDM bridge integration
└── assets/             # Optional: Local SVG, PNG, WebP, JSON, or audio files
    └── ...
```

### 1.1 Archive & Path Hygiene
* **Integrity Verification:** Hosts validate archive integrity using the lowercase hex **SHA-256** digest of the raw `.tar` byte stream (`packageHash`).
* **Relative-Only Paths:** All asset, script, and stylesheet references must use relative paths (`./assets/hero.svg`). Leading slashes (`/assets/...`) and directory traversal (`../`) are prohibited.
* **Case-Sensitive Path Enforcement:** File references in HTML, CSS, and JS must match archive entry filenames with **exact case** so packages developed on Windows/macOS resolve identically on Linux/Android extractors.
* **Size Budget:** Recommended uncompressed `.tar` size is **$\le 5\text{ MB}$** to ensure near-instant extraction and `packageHash` verification on low-end tablets.

### 1.2 Offline Security & WebView Sandboxing
* **Zero-Network Guarantee:** Games execute in an offline sandbox (`connect-src 'none'`). External `http://` or `https://` requests, third-party CDNs, `fetch()` to remote hosts, and `WebSocket` connections are prohibited.
* **Prohibited Browser Dialogs:** Games must never call blocking native dialogs (`alert()`, `confirm()`, `prompt()`) or `window.open()`, which disrupt Android WebView focus and lifecycle state.
* **Origin & Source Validation:** When listening for `window.postMessage` events, games should verify `event.source === window.parent` before processing host commands.

---

## 2. Manifest Schema (`manifest.json`)

The `manifest.json` file defines how the host shell configures, localizes, launches, and scores the game.

### 2.1 Core Metadata & Viewport Fields

| Field | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `specVersion` | `string` | **Yes** | Must be `"2.0"`. |
| `id` | `string` | **Yes** | Unique kebab-case identifier (e.g., `"aether-core-chrono"`). |
| `name` | `string` | **Yes** | Human-readable display title. |
| `version` | `string` | **Yes** | Semantic version of the game package (e.g., `"1.0.0"`). |
| `description` | `string` | **Yes** | Concise summary of gameplay and mechanics. |
| `supportedGrades` | `string[]` | **Yes** | Subset of `["JK", "SK", "G1", "G2", "G3", "G4", "G5", "G6", "G7", "G8"]`. |
| `supportedLocales` | `string[]` | No | BCP 47 locale tags supported by the game (e.g., `["en", "fr"]`, default `["en"]`). |
| `curriculumStrands` | `string[]` | **Yes** | Curriculum tags or `["ARCADE_REWARD"]` for non-curricular reward games. |
| `viewportPolicy` | `string` | **Yes** | `"SINGLE_SCREEN_LOCKED"` (prevents document scrolling/pinch-zoom). |
| `orientation` | `string` | No | `"LANDSCAPE"` (default), `"PORTRAIT"`, or `"ANY"`. |
| `graphicsBackend` | `string` | No | `"CANVAS_2D"` (default), `"WEBGL2"`, or `"DOM"`. |
| `ttsPolicy` | `string` | No | `"ALLOWED"` (default), `"HOST_MANAGED"`, or `"DISABLED"`. |
| `minSecondsPerPuzzle` | `number` | No | Minimum expected play duration in seconds (default `10`). |
| `preloadAssets` | `string[]` | No | Relative asset paths the loader decodes before signaling `MDM_READY`. |

### 2.2 Host Chrome, Input & Accessibility Capabilities

```json
"hostChrome": {
  "showSkip": true,
  "showMute": false,
  "showPause": true
},
"inputProfile": ["MULTI_TOUCH", "POINTER_DRAG", "KEYBOARD"],
"accessibility": {
  "supportsReducedMotion": true,
  "supportsColorblindMode": true,
  "requiresAudio": false
}
```
* **`hostChrome`:** Declares which top-bar controls the host shell renders natively versus controls rendered inside the game's own HUD.
* **`inputProfile`:** Hints to mobile WebView shells which touch gestures are active so conflicting system edge-swipes can be suppressed.
* **`accessibility`:** Declares whether the game adapts visuals for reduced motion (disabling screen shake/flashes) and colorblind modes (pairing colors with distinct shapes/icons), and whether audio is strictly required to play.

### 2.3 Seed & Telemetry Contract (`seedContract` — Optional)

In `v2.0`, `seedContract` is **optional**. Non-procedural or handcrafted games may omit `seedContract` entirely or set `"seedMode": "NONE"`, in which case `config.seed` passed to `MDM.init()` may be safely ignored (or used to pick an initial stage index).

| Field | Type | Description |
| :--- | :--- | :--- |
| `seedMode` | `string` | `"NONE"` (authored/static levels; seed ignored), `"INITIAL_LAYOUT"` (seed initializes starting world/board via PRNG; real-time gameplay is free-form), or `"FULL_DETERMINISTIC"`. |
| `prng` | `string` | Recommended `"MULBERRY32"` when `seedMode` is `"INITIAL_LAYOUT"`. |
| `deterministicInputs` | `string[]` | Inputs hashed into initial generation, e.g., `["seed", "grade", "settings"]`. |
| `telemetryKeys` | `string[]` | Keys reported in `submitAnswer()` for post-run analytics. |
| `telemetryDescription` | `string` | Human-readable explanation of the reported telemetry metrics. |

### 2.4 Curriculum Content Injection (`contentSchema` — Optional)

Games that support dynamic educational prompts may declare accepted question structures:

```json
"contentSchema": {
  "supportedTypes": ["MULTIPLE_CHOICE", "EQUATION_SOLVE", "WORD_PAIR"],
  "minItems": 1,
  "maxItems": 20,
  "fallbackToArcade": true
}
```
When `fallbackToArcade` is `true`, the game must remain fully playable if `contentPayload` is omitted or empty during `MDM.init()`.

### 2.5 Configurable Settings (`settingsSchema`)

Defines host-rendered configuration controls passed back into `MDM.init(config.settings)`:
* **`ENUM_SELECT`:** `{ key, type, label, description, defaultValue, options: [{ value, label }] }`
* **`INT_RANGE`:** `{ key, type, label, description, defaultValue, min, max, step }`
* **`BOOLEAN`:** `{ key, type, label, description, defaultValue }`

---

## 3. Runtime Lifecycle & Host Bridge (`window.MDM`)

The game communicates with either an Android WebView bridge (`window.MDMBridge`) or a parent web console (`window.parent.postMessage`).

### 3.1 Host $\rightarrow$ Game Commands

Games must expose a global `window.MDM` object and listen for `window.addEventListener("message", ...)`:

1. **`MDM.init(config)` / `{ type: "MDM_INIT", payload: config }`**  
   Initializes or resets a round. `config` contains:
   ```json
   {
     "seed": "8841209347125",
     "grade": "G3",
     "locale": "en-CA",
     "levelIndex": 0,
     "settings": { "difficulty": "NORMAL" },
     "contentPayload": [],
     "savedState": {},
     "accessibilityPrefs": {
       "reducedMotion": false,
       "colorblindMode": false,
       "highContrast": false
     },
     "safeAreaInsets": { "top": 0, "bottom": 0, "left": 0, "right": 0 },
     "replayMode": false
   }
   ```
2. **`MDM.pause()` / `{ type: "MDM_PAUSE" }`**  
   Suspends active `requestAnimationFrame` simulation loops and suspends `AudioContext` when the host app enters the background or opens an overlay.
3. **`MDM.resume()` / `{ type: "MDM_RESUME" }`**  
   Resumes simulation and audio playback, resetting frame delta timers (`lastTime = 0`) to prevent physics tunneling spikes.
4. **`MDM.setMuted(muted)` / `{ type: "MDM_MUTE", muted: boolean }`**  
   Synchronizes audio mute state with the host device or shell controls.
5. **`MDM.destroy()` / `{ type: "MDM_DESTROY" }`**  
   Cancels `requestAnimationFrame`, closes `AudioContext`, and detaches global event listeners before the host unloads the WebView or iframe.

### 3.2 Game $\rightarrow$ Host Events

| Method / Message | Payload / Arguments | Purpose |
| :--- | :--- | :--- |
| **`onReady()`** / `MDM_READY` | None | Signals that DOM, canvas, and initial assets are ready for display. |
| **`reportProgress(data)`** / `MDM_PROGRESS` | `{ stage, totalStages, score, metrics }` | Non-terminal checkpoint update during multi-stage sessions. |
| **`submitAnswer(passed, resultObj)`** / `MDM_SUBMIT_ANSWER` | `passed: boolean`, `resultJson: string` | Marks round completion and submits final score, stars, and telemetry. |
| **`saveState(stateObj)`** / `MDM_SAVE_STATE` | `stateJson: string` (max 64 KB) | Persists unlockables or campaign progress scoped to `manifest.id`. |
| **`speak(text, opts)`** / `MDM_SPEAK` | `text: string`, `{ interrupt?: boolean, locale?: string }` | Requests native host Text-to-Speech narration when `ttsPolicy` permits. |
| **`haptic(style)`** / `MDM_HAPTIC` | `"LIGHT" \| "MEDIUM" \| "SUCCESS" \| "ERROR"` | Triggers subtle device tactile feedback on hits or milestones. |
| **`reportError(err)`** / `MDM_ERROR` | `{ code, message, fatal: boolean }` | Reports uncaught runtime or asset load errors so the host can offer a Skip/Retry fallback. |
| **`requestSkip()`** / `MDM_REQUEST_SKIP` | None | Requests the host to skip or advance to the next activity. |

### 3.3 Graded Outcome & Telemetry Payload (`submitAnswer`)

While `passed` (`boolean`) remains the primary pass/fail flag for backward compatibility, `resultObj` should include standardized performance fields alongside custom `telemetryKeys`:

```json
{
  "passed": true,
  "score": 850,
  "maxScore": 1000,
  "stars": 3,
  "durationMs": 38400,
  "grade": "G3",
  "telemetry": {
    "nodesCharged": 3,
    "crystalsCollected": 5,
    "remainingHull": 4
  }
}
```

---

## 4. Reference `manifest.json` (`v2.0`)

```json
{
  "specVersion": "2.0",
  "id": "example-custom-game",
  "name": "Example Custom Game",
  "version": "1.0.0",
  "description": "Reference v2.0 custom game manifest supporting initial-layout seeding, lifecycle hooks, accessibility preferences, and graded telemetry.",
  "supportedGrades": ["JK", "SK", "G1", "G2", "G3", "G4", "G5", "G6", "G7", "G8"],
  "supportedLocales": ["en", "fr"],
  "curriculumStrands": ["ARCADE_REWARD"],
  "viewportPolicy": "SINGLE_SCREEN_LOCKED",
  "orientation": "LANDSCAPE",
  "graphicsBackend": "CANVAS_2D",
  "ttsPolicy": "ALLOWED",
  "minSecondsPerPuzzle": 10,
  "hostChrome": {
    "showSkip": true,
    "showMute": false,
    "showPause": true
  },
  "inputProfile": ["MULTI_TOUCH", "POINTER_DRAG", "KEYBOARD"],
  "accessibility": {
    "supportsReducedMotion": true,
    "supportsColorblindMode": true,
    "requiresAudio": false
  },
  "seedContract": {
    "seedMode": "INITIAL_LAYOUT",
    "prng": "MULBERRY32",
    "deterministicInputs": ["seed", "grade", "settings"],
    "telemetryKeys": ["grade", "score", "stars", "durationMs", "passed"],
    "telemetryDescription": "Logs initial seeded layout parameters and final player performance metrics."
  },
  "settingsSchema": [
    {
      "key": "difficulty",
      "type": "ENUM_SELECT",
      "label": "Difficulty",
      "description": "Adjusts pacing and player resilience.",
      "defaultValue": "NORMAL",
      "options": [
        { "value": "EASY", "label": "Easy" },
        { "value": "NORMAL", "label": "Normal" },
        { "value": "HARD", "label": "Hard" }
      ]
    }
  ]
}
```

---

## 5. Implementation Checklist

1. **Standalone Fallback:** When neither `window.MDMBridge` nor `window.parent !== window` is detected, render a lightweight preview toolbar so the game can be tested directly in a desktop or mobile browser.
2. **Global Error Trap:** Attach `window.addEventListener("error", ...)` and `unhandledrejection` handlers that forward fatal failures to `HostBridge.reportError()` so a broken asset never traps the player on a blank screen.
3. **Audio Unlock & Lifecycle:** Initialize or resume `AudioContext` inside the first user `pointerdown` or `keydown` event, and cleanly suspend/close it in `MDM.pause()` and `MDM.destroy()`.
4. **Viewport Locking & Safe Areas:** Apply `overflow: hidden; touch-action: none; user-select: none;` on `html, body`, scale `<canvas>` using `window.devicePixelRatio` with `ctx.clearRect()` every frame, and offset HUD/touch controls using `config.safeAreaInsets`.
5. **Accessibility Compliance:** Honor `config.accessibilityPrefs.reducedMotion` by suppressing camera shake and strobe effects, and `colorblindMode` by pairing color states with distinct icons, labels, or geometric patterns.
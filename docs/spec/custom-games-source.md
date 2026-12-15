# Themis MDM: Custom Offline Mini-Game Architecture & `.tar` Package Specification

This document combines the **Themis System Implementation Prompt** (covering the Go Server, React Parent Console, Android/Kotlin WebView Sandbox, SHA-256 verification, and rate-limited reward enforcement) with the **Standalone Game Package Specification** (which you can feed directly to Claude, Gemini, or any AI tool to generate new `.tar` mini-games without modifying the core app).

---

## Part 1: Themis Implementation Prompt (Go Server, React Console & Android Runtime)

Use the prompt below to have Claude or Gemini build the `.tar` ingestion pipeline, React admin/replay UI, and offline Android WebView sandbox across the Themis stack.

```markdown
Act as a senior full-stack & Android security engineer (Go backend + React/TypeScript web console + Kotlin/Jetpack Compose client).

We are adding a **Dynamic Offline HTML5 Mini-Game Runtime** to **Themis**, our family MDM platform. Custom HTML/CSS/JS games (with local images, SVG/PNG sprites, and audio) are created outside the core app, packaged as `.tar` archives, uploaded by admins to the Themis Go server, pushed to tablets alongside APK updates, and played 100% offline with deterministic seeding, cryptographic integrity checks, and server/tablet reward enforcement.

### 1. Server Storage, Integrity & Distribution (Themis Go Backend)
* **Admin-Only Upload & Validation:** Restrict `.tar` package uploads strictly to authenticated Admin roles. On upload, inspect the archive (accepting `manifest.json` either at the archive root OR inside a single top-level wrapper directory) and validate `manifest.json` against a strict schema before storing.
* **Exact Byte Hashing:** Compute `packageHash` as the **SHA-256 of the uploaded `.tar` bytes as stored** and record `(gameId, version, packageHash, manifestJson)` in the database.
* **Version Retention for Replay Integrity:** The server MUST retain every `(gameId, version)` package referenced by any session log so historical dispute replays never break. Enforce a deletion rule that **only versions with zero referencing session logs may be deleted**.
* **OTA Delivery to Tablets:** Distribute game packages and per-child/per-schedule game settings (including `minSecondsPerPuzzle`) to tablets over the exact same sync/push channel used for APK updates. Tablets verify the downloaded `.tar` bytes against `packageHash` before unpacking.
* **Dedicated Replay Asset Route:** Serve unpacked package files for console replay from a dedicated server path (e.g., `/api/replay-assets/<gameId>/<version>/...`) with an explicit `Content-Security-Policy` response header naming that origin/path (see Section 2).

### 2. React Parent Console: Dynamic Settings & Sandboxed Iframe Replay
* **Dynamic Settings Form (`settingsSchema`):** Build a reusable React component (`DynamicGameSettingsForm`) that renders standard host settings (`minSecondsPerPuzzle`, default `10` seconds) alongside each game's `manifest.json -> settingsSchema` (`BOOLEAN`, `INT_RANGE`, `FLOAT_RANGE`, `ENUM_SELECT`, `STRING_LIST`) per child or schedule.
* **Full Replay Tuple:** Every completed or disputed session logs the full deterministic tuple:
  `(gameId, version, packageHash, grade, seed, settings, replayStateJson)`
  where `seed` is logged as the **full 64-bit decimal string** (even if the client PRNG hashes it to 32 bits internally).
* **Live Sandboxed Iframe Replay:** In the React dispute/audit viewer, load the archived `(gameId, version)` entry page from the server's dedicated replay path inside an `<iframe sandbox="allow-scripts">` (without `allow-same-origin`). Because `sandbox="allow-scripts"` alone gives the iframe an opaque origin where `'self'` will NOT match its own assets, the Go server's dedicated asset route MUST serve all package files with an explicit CSP response header listing the console origin/path (e.g., `default-src 'none'; script-src https://<console-origin>/api/replay-assets/; style-src https://<console-origin>/api/replay-assets/ 'unsafe-inline'; img-src https://<console-origin>/api/replay-assets/ data:; media-src https://<console-origin>/api/replay-assets/; connect-src 'none'; object-src 'none'; base-uri 'none';`). Communicate over `window.postMessage` to bridge `window.MDMBridge` and invoke `window.MDM.init({ seed, grade, settings, replayMode: true, replayState })`.

### 3. Android Tablet Runtime & Anti-Abuse Guardrails (Kotlin)
* **Safe `.tar` Extraction:** Verify the downloaded `.tar` bytes match `packageHash` (SHA-256), then unpack into `context.filesDir/custom_games/<gameId>/<version>/`. Strip any single top-level wrapper folder if present, enforce strict **Tar-Slip canonical path traversal checks**, and cap unpacked size (e.g., `15 MB`).
* **Air-Gapped `WebViewAssetLoader` + Strict CSP:**
  * Serve extracted assets exclusively over `https://appassets.androidplatform.net/games/<gameId>/<version>/` via `WebViewAssetLoader.PathHandler`.
  * In `WebViewClient.shouldInterceptRequest`, **block and drop every request** whose host is not `appassets.androidplatform.net`, AND inject a strict `Content-Security-Policy` response header (`default-src 'self' https://appassets.androidplatform.net; img-src 'self' https://appassets.androidplatform.net data:; media-src 'self' https://appassets.androidplatform.net; script-src 'self' https://appassets.androidplatform.net; style-src 'self' https://appassets.androidplatform.net 'unsafe-inline'; connect-src 'none'; object-src 'none'; base-uri 'none';`).
  * Disable `allowFileAccess`, `allowContentAccess`, geolocation, and popups.
* **Zero-Trust Reward Enforcement (`submitAnswer`):**
  * Never let a game dictate how many minutes to award. `window.MDMBridge.submitAnswer(passed: Boolean, replayStateJson: String)` only signals a single completion event.
  * The tablet enforces the per-game admin-configured **`minSecondsPerPuzzle`** rate limit (default `10` seconds—ignoring `submitAnswer(true)` calls made before `minSecondsPerPuzzle` has elapsed since puzzle load), exact configured `minutesPerCorrectAnswer` (no streak multipliers), and the active `blockCapMinutes` ceiling regardless of what the JS package does.
  * `speak(text)` invokes offline Android `TextToSpeech` (suppressed if `manifest.ttsPolicy == DISABLED_READING_TEST`).
  * `requestSkip()` consumes 1 skip from the child's window allowance if available.

### Your Task
1. **Define Shared Schemas:** Provide the Go structs, TypeScript interfaces, and Kotlin `@Serializable` models for `manifest.json`, `settingsSchema`, host game settings (`minSecondsPerPuzzle`), and `SessionAuditRecord(gameId, version, packageHash, grade, seed, settings, replayStateJson)`.
2. **Implement Go Server Handlers:** Write the admin `.tar` upload/validation endpoint, SHA-256 byte hasher, reference-checked version deletion guard, and CSP-headered replay asset handler.
3. **Implement React Console Components:** Write `DynamicGameSettingsForm.tsx` and `SandboxedReplayViewer.tsx` (loading the archived package from the dedicated replay asset path in a `sandbox="allow-scripts"` iframe with `postMessage` bridge).
4. **Implement Android Runtime (`OfflineTarGameHost.kt`):** Write the SHA-256 verifier, wrapper-stripping safe `.tar` extractor, CSP-hardened `WebViewAssetLoader` host, and `minSecondsPerPuzzle` rate-limited `MDMBridge` reward controller.
```

---

## Part 2: Standalone AI Game Package Specification (`GAME_PACKAGE_SPEC.md`)

Feed **Part 2** directly to Claude or Gemini whenever you want to create a new offline `.tar` mini-game package (e.g., *"Build a complete `.tar` game package following this specification for Grade 3–5 fractions using pirate ship sprites"*).

### 1. Overview & Purpose
You are building a self-contained, 100% offline educational mini-game packaged as a `.tar` archive for **Themis** (a family MDM app covering individual grades **JK through Grade 8**: `JK`, `SK`, `G1`, `G2`, `G3`, `G4`, `G5`, `G6`, `G7`, `G8`). The host enforces **zero internet access** and a strict Content-Security-Policy inside both the Android tablet WebView and the React parent replay iframe.

### 2. Archive Directory Layout
Place all files either at the root of the `.tar` archive or inside a single top-level folder (the host automatically strips a single wrapper directory):

```text
game.tar
├── manifest.json        # Required: metadata, seed contract, and admin UI settings schema
├── index.html           # Required: single-page entry point
├── styles.css           # Required: responsive single-screen layout styles
├── game.js              # Required: deterministic game logic & MDMBridge integration
└── assets/              # Optional: local PNG, WebP, SVG sprites, or WAV/OGG sound effects
    └── ...
```

### 3. Strict Runtime & Sandbox Rules
1. **Zero External URLs & CSP Compliance:**
   * Every script, stylesheet, font, image, sprite, and audio file MUST use relative local paths (`./assets/sprite.svg`).
   * External CDNs, Google Fonts, `fetch()` / `XMLHttpRequest` to external hosts, `eval()`, and `new Function()` are blocked by the host firewall and `Content-Security-Policy` (`connect-src 'none'`).
2. **Deterministic Puzzle Generation (Seeded PRNG Only):**
   * Parents can replay any disputed session in the web console using `(gameId, version, grade, seed, settings)`.
   * **For puzzle generation:** You MUST NEVER use `Math.random()`, `Date.now()`, `performance.now()`, or `crypto.getRandomValues()` to generate puzzle values, layouts, names, target answers, or distractors. Always use the seeded PRNG initialized from the full `config.seed` string passed into `window.MDM.init(config)`.
   * **For animations & physics:** `requestAnimationFrame`, `performance.now()`, and `Date.now()` ARE permitted strictly for visual frame deltas, particle effects, and simulation animations—provided animation timing never alters puzzle state or scoring outcomes.
3. **Single-Screen Viewport (Zero Scrolling):**
   * The game runs on phones, tablets, and desktop replay iframes inside a locked viewport (`100vw` × `100vh`).
   * Set `html, body { margin: 0; padding: 0; width: 100%; height: 100%; overflow: hidden; touch-action: none; user-select: none; }`.
   * Never place interactive buttons, canvases, or drag targets below the fold.
   * *Exception:* Only Grade 4–8 non-drag Reading Comprehension passages may scroll inside a bounded text container, and must display a visual `"Scroll for more ↓"` indicator until scrolled to the bottom.
4. **Interactive "Set → Run → Observe" Design (*Math Circus* Philosophy):**
   * Avoid static multiple-choice worksheets. Favor tactile interactions (dragging sprites, adjusting sliders/angles, flipping track switches, tracing paths, pouring ratios) followed by a **"Run / Test / Launch"** simulation step where the learner sees *why* their setup succeeded or missed.
   * **Fixed Completion Credit:** Every solved puzzle calls `submitAnswer(true, ...)` once. Do not implement speed or streak time multipliers; the host enforces screen-time awards, `minSecondsPerPuzzle` rate limits, and block caps.
5. **Offline Text-to-Speech (TTS):**
   * Include a visible Speaker (`🔊`) button on rules, word problems, spelling dictation, phonics cues, and science prompts (unless `ttsPolicy` is `DISABLED_READING_TEST`). Clicking it calls `window.MDMBridge.speak(text)`.

### 4. `manifest.json` Schema
Your package MUST include a valid `manifest.json` matching this exact structure:

```json
{
  "specVersion": "1.0",
  "id": "unique-kebab-case-game-id",
  "name": "Human Readable Game Title",
  "version": "1.0.0",
  "description": "One-sentence summary of what kids do and learn.",
  "supportedGrades": ["JK", "SK", "G1", "G2", "G3", "G4", "G5", "G6", "G7", "G8"],
  "curriculumStrands": ["MATH_NUMBER", "MATH_SPATIAL"],
  "ttsPolicy": "ALLOWED",
  "viewportPolicy": "SINGLE_SCREEN_LOCKED",
  "seedContract": {
    "prng": "MULBERRY32",
    "deterministicInputs": ["version", "grade", "seed", "settings"],
    "replayDescription": "Describe what state is logged in replayStateJson for parent verification."
  },
  "settingsSchema": [
    {
      "key": "problemCount",
      "type": "INT_RANGE",
      "label": "Steps per Puzzle",
      "description": "Number of stages required before awarding screen time.",
      "defaultValue": 1,
      "min": 1,
      "max": 5,
      "step": 1
    },
    {
      "key": "allowHints",
      "type": "BOOLEAN",
      "label": "Show Visual Guide Lines",
      "description": "Displays dotted trajectory or grid guides for younger learners.",
      "defaultValue": true
    },
    {
      "key": "operationMode",
      "type": "ENUM_SELECT",
      "label": "Skill Focus",
      "defaultValue": "MIXED",
      "options": [
        { "value": "ADD_SUB", "label": "Addition & Subtraction" },
        { "value": "MUL_DIV", "label": "Multiplication & Division" },
        { "value": "MIXED", "label": "Mixed Operations" }
      ]
    },
    {
      "key": "customWordList",
      "type": "STRING_LIST",
      "label": "Custom Vocabulary / Spelling Words",
      "description": "Optional override words injected by parents in the web console.",
      "defaultValue": []
    }
  ]
}
```

#### Supported `manifest.json` Enums & Field Types
* **`supportedGrades`:** `"JK"`, `"SK"`, `"G1"`, `"G2"`, `"G3"`, `"G4"`, `"G5"`, `"G6"`, `"G7"`, `"G8"`
* **`ttsPolicy`:**
  * `"ALLOWED"`: Speaker button enabled for rules, prompts, dictation, and word problems.
  * `"DISABLED_READING_TEST"`: Host suppresses TTS because decoding written text is the target skill.
* **`viewportPolicy`:**
  * `"SINGLE_SCREEN_LOCKED"`: Strict zero-scroll locked viewport (mandatory for all drag/trace/slider games).
  * `"SCROLLABLE_PASSAGE_G4_PLUS"`: Permitted only for Grade 4–8 non-drag reading comprehension passages with a bottom overflow indicator.
* **`settingsSchema` Field Types (Rendered in React Parent Console):**
  * `BOOLEAN`: `defaultValue` (`true` | `false`)
  * `INT_RANGE`: `defaultValue` (int), `min` (int), `max` (int), `step` (int)
  * `FLOAT_RANGE`: `defaultValue` (float), `min` (float), `max` (float), `step` (float)
  * `ENUM_SELECT`: `defaultValue` (string), `options` (`[{ "value": "...", "label": "..." }]`)
  * `STRING_LIST`: `defaultValue` (`string[]`)

### 5. Host <-> Game JavaScript API Contract

#### Host Calls Into Game (`window.MDM`)
Define `window.MDM` on startup. Both the Android tablet WebView and the React parent replay iframe invoke `window.MDM.init` once loaded:

```javascript
window.MDM = {
  rng: null, // Optional injected deterministic () => number in [0, 1)

  init(config) {
    // config = {
    //   seed: "8472910482910491823",     // Full 64-bit integer passed as decimal string
    //   grade: "G3",                      // One of: JK, SK, G1..G8
    //   settings: { problemCount: 1, allowHints: true, ... },
    //   replayMode: false,                // true inside the React parent console replay iframe
    //   replayState: null,                // Optional parsed replayStateJson when replayMode is true
    //   viewport: { width: 800, height: 600 }
    // }
    // 1. Seed PRNG from config.seed string (hashing to 32-bit Mulberry32 state is standard)
    // 2. Generate puzzle deterministically from (grade, seed, settings)
    // 3. If config.replayMode && config.replayState, optionally display a subtle banner
    //    or pre-populate/highlight the child's logged submission for parent review
    // 4. Render initial frame, then call window.MDMBridge.onReady()
  }
};
```

#### Bundled Mulberry32 PRNG (Standard Reference Implementation)
Include this exact PRNG in `game.js` so puzzle generation is 100% identical across the Android WebView and the React parent replay iframe:

```javascript
function createSeededRng(seedStr) {
  // FNV-1a 32-bit hash of the full seed string (full seed string is logged by host)
  let h = 2166136261 >>> 0;
  for (let i = 0; i < seedStr.length; i++) {
    h ^= seedStr.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  let a = h >>> 0;
  return function () {
    a |= 0;
    a = (a + 0x6D2B79F5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
```

#### Game Calls Into Host (`window.MDMBridge`)
Include a safe fallback mock when `window.MDMBridge` is undefined so games can also be opened directly in a desktop browser during development:

* `window.MDMBridge.onReady()` — Call immediately after initial render completes so the host dismisses its loading state.
* `window.MDMBridge.speak(text)` — Speaks `text` aloud using device offline TTS (or browser `speechSynthesis` in replay/preview mode).
* `window.MDMBridge.submitAnswer(passed, replayStateJson)` — Call when the child solves the puzzle (`passed = true`) or exhausts attempts (`passed = false`). `replayStateJson` must be a JSON string containing the generated prompt, target answer, and child's submitted input so the React replay iframe can display and verify it.
* `window.MDMBridge.requestSkip()` — Call if the child taps an in-game skip button (optional; host also provides an outer skip button).

### 6. Grade Progression Reference (JK through Grade 8)
When scaling difficulty across `supportedGrades`, follow these cognitive targets:
* **`JK` (Age 4):** Count `1–10`, basic shapes, big/small sorting, letter recognition (`A–Z`), beginning sounds (TTS), pre-writing line tracing, colors/seasons.
* **`SK` (Age 5):** Count to `20`, `< / >` comparison, `AB/AAB` patterns, add/subtract within `5`, CVC phonics, sight words, uppercase/lowercase tracing, sink/float.
* **`G1` (Age 6):** Tens/ones place value, add/subtract within `20`, halves/quarters, hour/half-hour clocks, coins, short/long vowels, nouns/verbs, end punctuation.
* **`G2` (Age 7):** Add/subtract within `100`, odd/even, skip counting (`2s, 5s, 10s`), `cm/m` rulers, bar graphs, compound words, past-tense verbs, `5-min` clocks, life cycles, magnets.
* **`G3` (Age 8):** Multiplication/division (`1–10`), unit fractions on a number line, perimeter/area, making change, cursive joins, homophones, quotation marks, friction & food chains.
* **`G4` (Age 9):** Multi-digit multiplication, long division, equivalent fractions, decimals (`0.1`), acute/obtuse/right angles, cursive words, synonyms/antonyms, prepositions, simple circuits.
* **`G5` (Age 10):** Unlike fractions, decimal operations, prism volume, first-quadrant `(X, Y)` grids, PEMDAS intro, Greek/Latin roots, complex sentences, levers & pulleys.
* **`G6` (Age 11):** Ratios & unit rates, percentages (discounts/tax), negative integers, 4-quadrant coordinates, mean/median/mode, active/passive voice, density & buoyancy.
* **`G7` (Age 12):** Proportional relationships, 1- & 2-step linear equations (`2x + 5 = 17`), circle area/circumference, probability, clauses & semicolons, heat transfer.
* **`G8` (Age 13):** Slope & linear functions (`y = mx + b`), Pythagorean theorem, scientific notation, systems of constraints, tone/irony & synthesis, mechanical advantage & hydraulics.

### 7. Deliverable Format When Generating a Game
When asked to create a new game:
1. Output every file in full (`manifest.json`, `index.html`, `styles.css`, `game.js`, and inline SVG/PNG assets under `assets/`).
2. Include a standalone browser preview fallback in `game.js` (when `!window.MDMBridge`) with a compact top toolbar to test `seed`, `grade` (`JK`–`G8`), `settings`, and `replayMode` locally before packaging.
3. Provide the shell command (`tar -cvf my-game.tar manifest.json index.html styles.css game.js assets/`) to bundle the package.
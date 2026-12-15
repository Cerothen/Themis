# Earning time

In a `flexible` window the child can open the earning screen and answer questions to earn minutes. Questions are generated on the device, so earning works offline.

## Settings (per child, overridable per window)

| Setting | Example |
| --- | --- |
| Grade | JK, SK, 1 to 8 (Ontario) |
| Question types and weights | arithmetic 40%, word problems 20%, spelling 20%, ... |
| Minutes per correct answer (0.25 steps, i.e. 15 s; stored as seconds, bundle sends `seconds_per_correct` plus whole `minutes_per_correct` for older tablet apps) | 1 |
| Max minutes per earning block | 30 |
| Skips allowed per time window | 2 per 30 minutes |
| Bankable | Earned minutes can be saved for a later window, or expire with this one |

Time spent answering never draws from any pool.

## Question types

| Type | Generator approach |
| --- | --- |
| Arithmetic: add, subtract, multiply, divide | Ranges and regrouping rules by grade |
| Fractions | Equivalence, compare, add with like then unlike denominators by grade |
| Algebra | Missing-number equations (`? + 4 = 9`) in primary, one-step and two-step linear in grades 6 to 8 |
| Fill in the blank | Number patterns, number lines, place value |
| Word problems | Templates with random names, objects and numbers; answer computed, so always checkable |
| Measurement | Length, mass, capacity, time, money, unit conversion by grade |
| Shapes | Name, count sides and vertices, area and perimeter later grades; drawn with simple vector graphics |
| Matching | Pairs (number word to digit, sum or product to result, fraction to decimal) |
| Word search | Grade words hidden in a letter grid |
| Spelling | Graded word lists per grade (curated content), audio prompt via Android text-to-speech |
| Word search | Grid built from the grade's word list |

Grade bands follow the strands of the Ontario Mathematics curriculum (2020) and Language curriculum (2023). The mapping from grade to ranges lives in a data file in `agents/android/domain/`, not in code, so it can be tuned.

## Generation

- Each question comes from `(type, grade, seed)`, so the same inputs always produce the same question. The seed is stored with the attempt so a disputed question can be replayed exactly in the console (`GET /api/v1/questions/preview`).
- The generator is plain Kotlin in `agents/android/domain/questions` with no Android imports, so it can move to Kotlin Multiplatform for an iPad app.

## Anti-gaming

- Minimum time per question before an answer counts.
- No credit if the app left the foreground mid-question.
- Repeated wrong guesses on the same question earn nothing.
- Adaptive difficulty: accuracy by strand nudges the mix toward weak areas, within the chosen grade.

## Game engine (plan, 2026-12-15)

Every question type becomes a small tactile game. Everything stays offline, generated from templates and a seed, and drawn with Compose `Canvas` (no image or audio assets), so the module can move to Kotlin Multiplatform for iOS, Windows and macOS.

### Data model (`agents/android/domain/.../questions`, plain Kotlin)

```kotlin
enum class CurriculumBand { EARLY_JK_1, PRIMARY_2_3, JUNIOR_4_6, INTERMEDIATE_7_8 }   // CurriculumBand.of(grade)

@Serializable
data class SeededChallenge(val templateId: String, val grade: String, val seed: Long)   // the replay key

interface ChallengeTemplate<P> {           // one per mechanic, e.g. BalanceTemplate ("math.balance")
    val id: String
    val bands: Set<CurriculumBand>         // where it is offered
    fun generate(grade: String, seed: Long): P   // pure: draws only from kotlin.random.Random(seed)
}

class BalanceRound(puzzle) { fun drop(x, nowMs): Outcome }   // per-template round rules: SOLVED, TRY_AGAIN, FAILED, LOCKED
```

- `Questions.next(grade, weights, seed)` picks a type by the parent's weights, then calls the template with a seed drawn from the same `Random`. The question carries `(type, grade, seed)`; each `Attempt` uploads them with the prompt, the expected and the given answer.
- Replay: `kotlin.random.Random(seed)` has a fixed algorithm on every Kotlin platform, so `generate(grade, seed)` rebuilds the exact numbers, names, objects, tray order and layout. A unit test pins the `seed = 42` output, so a change to a template that would break old replays fails the build; such a change gets a new template id instead. The learning report shows the seed of each answer. Next: compile the domain module's JS target into the web UI so the console can render a disputed puzzle from its seed (today it shows the stored prompt and answers).
- `grade` stays the input (ranges per grade come from `grades.json`); the band only picks templates and mechanics.

### Ontario JK–8 band matrix

JK and SK follow the Kindergarten Program (2016), which has frames rather than strands; their content is matched to Grade 1 strands at a lower range. Math strands are from the 2020 curriculum (B Number, C Algebra incl. coding, D Data, E Spatial Sense, F Financial Literacy), Language from 2023 (B Foundations, C Comprehension), Science and Technology from 2022, Geography from Social Studies (1–6) and History and Geography (7–8). **Built** = on tablets now.

| Band | Grades | Templates (mechanic) | Strands |
| --- | --- | --- | --- |
| `EARLY_JK_1` | JK, SK, 1 | **balance** `? + b = c` to 10 (Scale Balancer), **arithmetic / missing_number** to 20, **patterns**, **shapes**, **matching** number words, **spelling** and **word_search** with phonics lists; **money** (Market & Vault: nickels and dimes, quarters in Gr 1), **coding** (Bot Router on 4×4, Forward and Turn only), **symmetry** (Laser Mirror, 4×4, vertical line), `map.position` (left, right, above, below) | Math B, C1 patterns, C3 coding (Gr 1), E, F1 money (Gr 1); Language B1–B3; Social Studies Gr 1 places |
| `PRIMARY_2_3` | 2, 3 | **balance** `? + b = c` to 50 and `a × ? = c` (Gr 3), **fractions** equal parts, **measurement** time and length, **word_problems**; **money** amounts to $3 and making change (Gr 3), **coding** on 5×5 with `Repeat(N)`, **symmetry** 6×6 vertical or horizontal; **data_bars**, **tangram**; planned: `map.compass` N/S/E/W | Math B, C2 equality, C3 coding with repetition, D1 data, E, F1; Language B, C; Social Studies Gr 2–3 maps |
| `JUNIOR_4_6` | 4, 5, 6 | **balance** `a × ? + b = c`, **fractions** and decimals, **measurement** area and perimeter, **matching** fraction to decimal, **money** with bills to $100 and change, **coding** on 6×6 with a tight block limit, **symmetry** with a diagonal mirror; **data_bars** with mean, **food_chain** (Gr 4 habitats), **circuit** (Gr 6 electricity); planned: `If-Color` blocks and nested loops, `money.budget` | Math B, C2 equations, C3 conditionals, D1–D2, E (Cartesian plane), F1 budgets; Language B, C; Science Gr 4 Life Systems, Gr 6 Matter and Energy |
| `INTERMEDIATE_7_8` | 7, 8 | **balance** with negatives `a × ? ± b = c`, **money** in the fewest pieces, **coding** on 7×7 with three turns and a tight block limit, **symmetry** 8×8 across two lines or a diagonal; planned: `money.unitprice` (discount and tax dial, better deal), **data_bars** with median, **circuit** with two bulbs in series; planned: `code.route` with efficiency goals (fewest blocks), `spatial.matrix` with transformations, `map.grid` with scale and resources | Math B integers, C2 equations, C3 efficient code, D1–D2, E transformations, F1 unit price, interest and budgets; Language B, C; Geography Gr 7–8 |

### Game wrappers (one mechanic per category)

| Category | Wrapper | Interaction |
| --- | --- | --- |
| Math: arithmetic, fractions, algebra, measurement, word problems | Scale Balancer (built), Bridge Builder, fraction laser, ruler and beaker sliders, "solver machine" comic panels | Drag weights onto a tilting beam; slice a shape; drag a slider to a target; drag the matching expression into the machine |
| Language: spelling, fill in the blank, word search, matching | Word Forge (built), Constellation Grid, bridge-the-gap track | Magnetic letter tiles snap into slots; swipe to connect letters; drop a word block into a sentence so a runner crosses |
| Coding (Math C3) | Bot Router (built) | Drag `Forward`, `Turn`, `Repeat(N)`, `If-Color` blocks; swap a bugged block |
| Financial literacy and data (Math D, F) | Market & Vault (built: money; data bars planned) | Drag coins and bills to a total or change; drag bar heights to match a table; slide a discount or tax dial |
| Spatial and patterns (Math E) | Laser Mirror (built), Matrix Lock (built), Map Pin (built) | Tap squares to mirror across a line; rotate tangram pieces into a silhouette; complete a 3×3 rotation matrix |
| Science and geography | Circuit & Map Pin | Rotate wire tiles to close a circuit; link food-chain nodes; follow compass clues and drop a pin |

### Game feel

- No radio buttons in new games: drag, fling, slice, rotate or swipe. Older types (four-choice taps for JK–1, keypad from grade 2) move to wrappers one at a time.
- `spring(dampingRatio = Spring.DampingRatioMediumBouncy)` on tiles, beams and the tank; Canvas confetti burst on a solve; a short shake and spring-back on a wrong move, never a red error screen.
- Proposed, not built: a streak multiplier that fills the tank faster. It changes how many minutes a child earns, so it needs a parent setting (off by default) before it ships.
- The Screen Time Tank on the earning screen fills toward this block's cap and shows the skips left. No streak multiplier (Themis team, 2026-12-15).
- Anti-cheese per template: Scale Balancer ends the round with no credit at the second wrong weight (trying every weight never pays), and two drops less than 0.7 s apart lock the tray for 3 s. Bot Router allows three failed runs, at least 1.5 s apart. Market & Vault allows two wrong locks, at least 1.5 s apart. Laser Mirror allows two wrong checks, at least 1.5 s apart, and at most the answer's size plus 3 lit squares. The existing rules still apply: minimum seconds per question, no credit after leaving the screen.
- Zero pool drain is unchanged: the earning screen is part of the agent, which is always allowed, so its time is never counted.

## Set → Run → Observe games (2026-12-15)

The Themis team's direction: games become small simulations. The child sets variables, presses Run, Launch or Pour, and watches why the attempt scores or misses. Rules that hold for every one of them:

- **Economy:** no streak multipliers. Each solved game pays exactly the child's minutes per correct answer, up to the block cap. Skips per window, bankable versus session-bound, and no time drain while answering stay as above.
- **Grades:** `Grade` (JK, SK, G1 to G8, wire values `JK`, `SK`, `1` to `8`) drives each template one grade at a time. `CurriculumBand` only groups grades for the matrix above.
- **Speech:** `TtsSpeaker` wraps Android's offline `TextToSpeech` (Canadian English, maths symbols read as words). The 🔊 button reads `Question.tts` (a `TtsPrompt`). Reading-comprehension passages set `enabled = false`. The child's read-aloud setting decides the rest. `SpeechInputProvider` is the hook for answering out loud later; the app uses `NoSpeechInput`.
- **Viewport:** `ViewportPolicy.SINGLE_SCREEN` for every game, with nothing scrolling. Only grade 4 to 8 reading passages may use `SCROLL_WITH_SCRIM` (`ScrollWithScrim` in GameFx.kt: a bottom fade and a "Scroll for more ↓" badge that hides at the end).
- **Replay:** `ReplayRequest(templateId, grade, seed)` rebuilds the question exactly. The recorded grade is the level the game was played at, after any shift from the Grades page.

### Grades page (per game and grade)

Children › Grades shows every game (rows) against every grade (columns). Each cell is on or off, has a weight from 1 to 10 that multiplies the child's own weight, and has a level from −2 to +2 that plays the game as an easier or harder grade. These controls apply to every child in that grade, on top of each child's question mix. They are stored in `game_grade` (no row means on, weight 1, level 0) and served by `GET/PUT /api/v1/game-grades`. The rules bundle carries only the changed cells (`game_grades`). On the tablet, `EarningMix.weights` and `EarningMix.level` apply them.

Uploaded custom games are listed below the built-in games, each with a Built-in or Custom badge. A custom game's type is `custom:` plus its package id; `source` (`builtin`/`custom`), `label` (the package name) and `supported` (false for grades the newest package doesn't list, shown as —) come with each cell. On the tablet a custom game's cell turns it off, multiplies the child's weight for it and shifts the grade it is played and checked at.

### Per-grade parameters

**Cannon & Hoop** (`cannon`, `physics.cannon`, built). The hoop is placed first. A search over every (angle, power) pair then proves that some setting scores and that at most a sixth of the settings do. One proven pair is kept as `solution` for the parent console. Unit means that power n lands at n on a number line (at 45°, range = v²/g).

| Grade | Angles | Power | Field | Hoop | Extras |
|---|---|---|---|---|---|
| JK | 45 only | 1–3 | number line, 3 m per step | basket on the ground at 1–3 | 5 tries, wide basket |
| SK | 45 only | 1–5 | number line, 2 m per step | basket at 2–5 | 5 tries |
| G1 | 45 only | 1–10 | number line, 1 m per step | basket at 3–10 | 5 tries, narrow basket |
| G2 | 45 only | 1–10 | number line, 2 m per step | basket at 2–10 | skip counting |
| G3 | 30, 45, 60 | 1–12 | metre ruler | 8–16 m, 1–2 m up | wall from 6 m |
| G4 | 20 to 70, step 10 | 1–14 | metre ruler | 8–18 m, 1–3 m up | wall |
| G5 | 15 to 75, step 5 | 1–16 | metre ruler | 10–20 m, 2–5 m up | wall |
| G6 | 15 to 75, step 5 | 1–16 | metre ruler | 10–20 m, 1–5 m up | wall, wind ±0.5 or ±1 m/s² |
| G7 | 10 to 80, step 5 | 1–18 | coordinate grid, cannon at negative x | 10–22 m across | wall, wind up to ±1.5 |
| G8 | 10 to 80, step 5 | 1–20 | coordinate grid | 12–24 m across, 2–7 m up | wall, wind up to ±2, narrow hoop |

**Potion & Beaker Lab** (`potion`, `math.potion`, built). The child pours from graduated beakers into a flask without overflowing, presses Pour, and watches the levels rise.

| Grade | Task | Beakers | Target |
|---|---|---|---|
| JK | fill to the line | empty, half, full | full or half |
| SK | two halves make a whole | halves | 1 whole |
| G1 | count cups | 1-cup scoops | 3–10 cups |
| G2 | halves and quarters | ½, ¼ | 1–3 wholes |
| G3 | litres and millilitres | 100 to 500 mL | up to 2 L |
| G4 | equivalent fractions | ½, ⅓, ¼, ⅙, ⅛ | fraction of a flask |
| G5 | decimals | 0.1, 0.25, 0.5 L | to 3 L, tenths |
| G6 | ratios | two colours | mix 2:3 and the like |
| G7 | percent dilution | concentrate and water | 10 to 50 % |
| G8 | metric conversion and rates | mL, L, cL | combined targets and unit rate |

**Traffic Timing** (`timing`, `math.timing`, built; any start that meets every light on green counts). The child sets departure ticks or platform intervals, presses Run, and watches signals and platforms cycle.

| Grade | Task |
|---|---|
| JK | clap on the beat: wait 1, 2 or 3 beats |
| SK | count on to 10 beats |
| G1 | skip count by 2s and 5s |
| G2 | skip count by 2s, 5s, 10s and read a clock to the half hour |
| G3 | elapsed time in 5-minute steps |
| G4 | multiples: two lights that turn green every 3 and 4 ticks |
| G5 | common multiples of three cycles |
| G6 | lowest common multiple of up to three cycles; d = r × t with whole numbers |
| G7 | d = r × t with decimals; catch the train |
| G8 | combined rates and LCM of cycles with offsets |

**The other Set → Run → Observe games (built):**

- **Seal & Lion Podiums** (`logic`, `logic.podiums`). Drag performers onto the podiums (or tap one, then a podium); Show time lights each clue green or red. The podiums look like a real one: 1st on the tallest in the middle, 2nd lower on its left, 3rd lowest on its right, then 4th and 5th further out (left to right: 4, 2, 1, 3, 5). "Left of", "next to" and "between" clues mean the podiums as they stand; "wins 1st place" clues name places. JK: 3 performers, biggest wins 1st. SK: 3, with place clues. G1 to G2: 3, adding "left of". G3 to G4: 4, adding "next to". G5: 4, adding "not next to", "between" and "not on". G6: 5. G7 to G8: 5, named by hat colour. Clues are added until exactly one line-up fits, then any clue not needed is dropped.
- **Scaffold Bolts** (`bolts`, `spatial.bolts`). Tap points to bolt the scaffold, then Tighten; a wrong scaffold wobbles. JK to SK: above, below, left or right of the star. G1 to G2: one bolt in steps from the star. G3: two. G4: two first-quadrant points, 0 to 8. G5: three. G6: three points in four quadrants, −5 to 5. G7: two of reflect A or B in an axis, or translate A. G8: three, adding 180° and 90° rotations about the origin.
- **Sentence Track Switcher** (`sentences`, `language.tracks`). Flip switches, then Go; the train derails at the first wrong switch. The bank in Sentences.kt has one skill per grade: JK sounds, SK sight words, G1 end punctuation and naming words, G2 past tense and compound words, G3 homophones and quotation marks, G4 prepositions and synonyms, G5 conjunctions, G6 active and passive voice and commas, G7 clauses and semicolons, G8 commonly confused words and tone. Up to G1 the speaker reads the whole sentence (a listening task); from G2 it reads the sentence with a pause at each switch.
- **Habitat & Force Lab** (`lab`, `science.lab`). JK to G1: predict which things float (2, 3, then 4 things), then drop them in. G2: friction with a set floor, choosing how hard to push so the block stops in the zone (it slides push × 2 ÷ grip metres). G3: choose both floor and push. G4: close switches so only the named bulbs light, one switch per branch. G6: two switches per branch. G5: balance a load with one weight, choosing where to put it. G7: choose the weight too. G8: place the fulcrum so a given effort lifts the load (load × fulcrum distance = effort × the rest of the bar).
- **Glyph & Cursive Tracer** (`tracing`, `language.trace`). StrokeFont draws every capital and small letter as polylines and arcs, with no images. Checkpoints about every 0.15 letter units must be hit in order, so stroke order and direction count, and 70 % of the trace must stay near the path. JK: lines (down, across, slide, zigzag, wave, circle). SK: a capital. G1: a small letter or a three-letter word. G2: a cursive letter. G3: a cursive word up to 4 letters. G4 to G5: up to 6 letters. G6 to G8: two cursive words. Cursive slants the letters and joins each to the next.

## Built so far (2026-12-15)

- Types on the tablet: `arithmetic`, `missing_number`, `patterns`, `fractions` (compare; whole numbers before grade 2) `word_problems`, `spelling` (pick the right spelling of a word the tablet reads aloud; graded Canadian-spelling lists in `questions/words.json`), `measurement` (time facts, coins, elapsed time from grade 2, unit conversion and making change from grade 3) and `shapes` (sides, vertices from grade 2, perimeter from 3, area from 4, triangle area from 6, box volume at 8),, `matching` (drag a cable from a left card to its partner on the right; a wrong link flashes red and springs back, more wrong links than pairs ends the board; four pairs: number words to digits in JK, sums and products, fractions to decimals from grade 5) and `word_search` (find 3 or 4 words in a 6×6 to 10×10 grid: across and down, diagonals from grade 3, backwards from grade 6; this grade's words first, then earlier grades'), generated in `agents/android/domain/.../questions/Questions.kt` from the ranges in `questions/grades.json`. A matching board or word search counts as one correct answer when finished.
- `word_forge` (Word Forge, `language.forge`): the tablet says a word from the grade list; the child drags or taps letter tiles into slots. Decoy letters: none in JK and SK, 1 in grade 1, 2 in grades 2 to 6, 3 in 7 and 8. A full row is checked: right letters stay, wrong ones drop back; three wrong words end the round.
- `rotation` (Matrix Lock, `spatial.matrix`): turn (quarter clockwise) and flip a pattern until it matches the lock. JK to 1: 3×3, flip left-right only, 1 move; 2 and 3: turn and flip, 1 or 2 moves; 4 to 6: all three moves, 2 or 3; 7 and 8: 4×4. Patterns look different under every move, the fewest moves come from a search, and the child gets that plus 2; running out twice ends the round.
- `cannon` (Cannon & Hoop): see Set → Run → Observe games.
- `map_grid` (Map Pin, `map.grid`): drop a pin on a letter-number square (3×3 in JK and SK, 4×4 in 1 and 2, 6×6 in 3), a first-quadrant point from 0 to 5 (grades 4 and 5), or a point from -4 to 4 in four quadrants (6 to 8). Two tries.
- Layout: every game fits one screen with no scrolling or panning. Square boards (Bot Router, Laser Mirror) sit beside their controls when the space is wider than tall and above them otherwise (`BoardAndControls`); Scale Balancer and Market & Vault shrink their drawing to the height left. Palettes and the program track wrap instead of scrolling.
- Read-aloud: games that are not about reading show a "Read it" button that speaks the prompt with symbols as words. Per child (`readAloud` in the guardian API, `read_aloud` in the bundle); unset means on for JK to grade 2 and off for 3 to 8. Spelling keeps its own "Hear the word" button.
- `balance` (Scale Balancer, template `math.balance`): drag a number weight into the box on the left pan of a tilting beam (`BalanceGame.kt`, `questions/Balance.kt`). Bands as in the matrix above; 4 weights in JK–1, 5 after; negatives only in 7–8.
- `coding` (Bot Router, template `code.route`, `questions/BotRouter.kt`, `BotRouterGame.kt`): drag `Forward`, `Left`, `Right` and (grade 2 up) `Repeat ×N` blocks into a program track, tap a block to remove it, press Run and watch the robot. `Repeat ×N` runs the next block N times. Puzzles come from a random non-crossing path with 0 to 3 turns; walls fill a fifth of the other cells; the block limit is the path's own program plus 4 (plus 1 from grade 4, so loops are needed). A lost round shows one working program.
- `money` (Market & Vault, template `money.vault`, `questions/Market.kt`, `MarketGame.kt`): drag nickels, dimes, quarters, loonies, toonies and $5/$10/$20 bills (drawn on Canvas in Canadian colours) into the vault, tap one to take it out, then lock the vault. Make an amount, give change (price and the next round amount paid), or in grades 7 and 8 use the fewest pieces.
- `symmetry` (Laser Mirror, template `spatial.mirror`, `questions/Mirror.kt`, `MirrorGame.kt`): a glowing pattern on one side of a laser mirror line; tap squares on the other side to light its reflection (each pops in on a spring), then Check. Wrong squares show red and the shortfall is counted.
- JK to grade 1 tap one of four answers; grade 2 and up type the number on a keypad. Comparisons always tap `<`, `=` or `>`.
- One try per question: a wrong answer shows the right one and earns nothing. The child may retry the same puzzle (same seed) once for half credit; a second or later retry earns nothing. Answers faster than `minSecondsPerQuestion` (default 3 s) or after leaving the screen earn nothing.
- Skips are counted on the tablet over the last `skipWindowMinutes`.
- Credits are `earned` ledger entries on the current window, capped by `maxMinutesPerBlock`.
- The child opens the earning screen from "Earn time" on the managed-device notification or "Earn more time" in the app, shown only in a flexible window with earning on.
- Parents set it per child in Children › Schedules › Earning (`GET/PUT /children/{id}/earning`).
- Attempts go up with ledger entries (`POST /events`, `attempts`) and feed Reports › Learning (`GET /reports/learning`, `GET /children/{id}/questions/attempts`).

## Game marker and game lab

Every game shows a small marker in the bottom-left corner: game name, version for custom games, grade and seed, so a puzzle can be reported and replayed. Debug builds add **Game lab (debug)** on the app's main screen. It lists every built-in game and every uploaded custom game (greyed out until the tablet has downloaded it), and starts any of them at a chosen grade with a typed seed (blank for random). Nothing played in the lab earns time or is logged. In the lab a red ✕ in the top-right corner closes the game.

## Calculator

Games where the maths is a step towards something else (word problems, measurement, shapes, money, Cannon, Potion, Timing, Bolts, Map Pin, Data Bars, Circuit, Tangram) show a 🧮 button. Drill games (arithmetic, missing number, patterns, compare, matching, Scale Balancer) never do, and JK and SK have no calculator. Keys by grade: 1 to 3 add `+ −`; 4 and 5 add `× ÷`; 6 adds `.` and `%`; 7 and 8 add `( ) x² √ π ±`. The evaluator is `questions/Calculator.kt` (plain Kotlin).

## Round-2 polish

- Shapes: JK to 1 get "What shape is this?" with a drawing; sides and vertices show the shape up to grade 2; perimeter, area, triangle and volume questions show a labelled drawing (`FigureView.kt`, `Question.figure`).
- Measurement by grade: compare (longer, heavier, holds more) to grade 1; best unit 1 to 3; time facts to 2; money from 1; ruler reading 1 to 4; elapsed time and temperature from 2; conversion and making change from 3; decimal conversion from 4; speed (km/h) from 5; map scale from 6; area and volume units from 7.
- Traffic Timing shows the car's speed on screen as well as reading it.
- Podiums: while dragging, the podium the creature will land on lights up.
- Sentence switches: from grade 4, three times in four the sentence has two or more switches with three options each.

## Data Bars, Food Chain, Circuit Builder, Tangram (2026-12-15)

- `data_bars` (Data Bars, `data.bars`, `questions/DataBars.kt`): drag or tap bars on a bar graph. Match a table: 2 bars to 5 with a picture table in JK, 3 in SK; to 10 in 1 and 2; by 2s to 20 in 3; by 5s to 50 in 4; by 10s to 100 or a mean in 5; a mean with 5 bars by 2s in 6; a mean or a median in 7 and 8 (the fixed bars make the median answer unique). Three checks.
- `food_chain` (Food Chain, `science.foodchain`, `questions/FoodChain.kt`): tap or drag living things into the chain from producer to top eater. Chains from forest, pond, ocean, Arctic, meadow and savanna; 2 links in JK and SK, 3 in 1 to 3, 4 in 4 and 5, 5 from 6, where each link is named (producer, primary consumer…). Decoys (1 in SK to 2, then 2) come from other habitats only. Three checks.
- `circuit` (Circuit Builder, `science.circuit`, `questions/Circuit.kt`): tap wire tiles to turn them; Switch on sends current from the battery along the wires and shows where it stops. The loop is a random simple cycle (a rectangle with edges pushed out). 3×3 with 2 or 3 turned tiles in JK and SK, 4×4 in 1 and 2, 5×5 with spare wires from 3, 6×6 with two bulbs in series from 6. Any closed loop through the battery and every bulb counts. Three tries.
- `tangram` (Tangram, `spatial.tangram`, `questions/Tangram.kt`): drag pieces of the classic 4×4 set into a silhouette and tap to turn them a quarter. Pieces snap to whole units, so coverage is compared exactly on quarter triangles and equal pieces may swap. The silhouette is built from a random compact layout. 2 large triangles in JK, plus the medium in SK, 4 pieces with outlines in 1 and 2, 5 in 3 and 4, all 7 from 5. No fail state; Skip or Start over.
- Answers for games with no single answer are `solved`; a miss on those says "Not this time." instead of showing the answer.

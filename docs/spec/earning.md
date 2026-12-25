# Earning time

In a schedule window with **earning allowed** the child can play learning games to earn minutes, which go to the time bank. Every game is a package that runs on the device, so earning works offline.

## Earning profiles

An earning profile (Learning › Earning) is linked to a schedule window. A child can have their own profile that replaces it everywhere (`earningOverride`).

| Setting | Default |
| --- | --- |
| Time per right answer (steps of 15 s) | 1 minute |
| Most minutes per window | 30 |
| Skips, and the period they count over | 3 per 60 minutes |
| Shortest time before an answer counts | 3 s |
| Bankable: earned time is kept after the window, or lost with it | Kept |
| Free-time games may earn | No |
| Variety: less likely each time a game comes up (0 to 90 %, 0 is off) | 10 % |
| Variety: forgotten after so many questions without the game | 15 |
| Game groups in order and single games, each with an optional weight, level shift and time multiplier ([The mix](#the-mix)) | Every learning game that comes with the server |

The child's **grade** (JK to 8) is on the child. Built-in games are listed in `shared/games/registry.yaml`; uploaded ones sit beside them.

Time spent answering is never charged. The same games can also be put on a child's free-time list: then they use screen time and earn nothing.

A game can have **Free skips** (Learning › Games): skipping it then costs none of the profile's skips and works with none left. It is on from the start for games that must be heard (Spelling, Word Forge, uploaded games with `requiresAudio`), because a device's voice doesn't say every word clearly. Skipping is also free when a game breaks down ([custom-games.md](custom-games.md#device)).

**There is always a game.** When a profile leaves a device with nothing to play, because of grades, browser versions, or free-time games that may not earn, the device offers the built-in Arithmetic. The same goes for a free-time list of which no game runs on the device; an empty list stays empty.

### The mix

Each entry of a profile is a game group or a single game and can set three values. Every one of them can stay unset.

| Value | Range | When no entry sets it |
| --- | --- | --- |
| Weight: how often a game comes up compared with the others | 1 to 10 | 1 |
| Level shift: plays the game as an easier or harder grade | -2 to +2 | 0 |
| Time multiplier: what a right answer is worth, as a share of the profile's time | 25 to 1000 % in steps of 25 | 100 % |

- A game is in the mix once, however many entries it is in.
- Its own entry decides first, wherever that stands in the list.
- Then come the game groups it is in, from top to bottom.
- Each value is taken from the first entry that sets it. One that is left unset comes from the next entry, so one group can set the level and another the time.
- An empty list stands for every learning (not arcade) game that comes with the server. The server fills it in, so devices always get a list.

The server works this out (`policy.Mix`) and sends each device plain values per game (`games` of the profile in the bundle). `POST /earnings/mix` gives the same result with the entry each value came from for a list that needn't be saved; the **Preview** tab of the editor shows it.

### Variety

Games are drawn at random by weight, never the same one twice in a row when there is another. So that a child sees many of them, every time a game comes up in an earning window it loses the profile's percentage of its weight: with 10 % it is 10 % less likely after one time, 20 % after two, and so on, down to a tenth of its weight. When as many questions as the profile says came without the game, all of that is forgotten.

- A question is every puzzle that comes up, also a skipped one. Trying the same puzzle again isn't another one.
- It is kept over closing and opening the earning screen and starts afresh with the next window. Each device counts for itself, because it has to work offline.
- Free-time games are picked by the child, so it doesn't touch them.

`shared/fixtures/game-variety.json` has the cases every agent is tested with (`EarningMix.varied`, Go `EarningProfile.Varied`).

## Built-in games

Built-in games are ordinary game packages (3.0, [game-packages.md](game-packages.md)) made from `games/` and carried inside the server. They use only what an uploaded game can use, so the same package runs in the app, under **Try** and in a replay, and later agents need a web view instead of 29 games of their own. All of them are ES2018, so every device has games: `tsconfig.json` knows no newer library function, `kit/old.ts` adds the three they use, and the build gives every CSS `clamp()` a fixed size for older browsers.

| Where | What |
| --- | --- |
| `shared/games/registry.yaml` | Key, name, category, grades and the first value of Free skips |
| `games/src/games/<key>/index.tsx` | One game |
| `games/src/kit/` | What games share: random numbers, grade ranges and word lists (JSON, not code), drag and drop, keypad, calculator, drawing, the runner |
| `games/build.mjs` | Makes one self-contained page per game (about 60 KB, for ES2018: Chrome 64 and later) and packs it into `server/internal/games/builtin/<key>.tar`. `make games`; not minified, so that a downloaded game can be read and changed; the packages are not in Git |

A game is one object (`games/src/kit/game.ts`):

- `make(random, grade)` makes the puzzle. It depends on nothing but the seed and the grade, so both make the same puzzle again on any device.
- `random.deal(list)` takes the next one of a list like a card from a shuffled deck. Devices give a child's rounds of a game seeds that count up (from a random start), so everything in a list comes once before anything comes back, and two times lie at least two thirds of the list apart. Kinds of question are dealt first, then the words or numbers of that kind, each kind with a deck of its own. Use it for everything a child would recognise: words, sentences, stories, kinds of question, small ranges of numbers.
- Words, sentences and food chains are in JSON files, at least 140 words and 50 sentences for each grade; `variety.test.ts` keeps it that way.
- `begin`, `check` and `solve` give the starting state, say whether a state is right, and give a right one. A state is plain JSON and goes into the report.
- `prompt`, `say`, `answer` and `given` are the texts for the screen, the voice and the report. `say` is one text or several, each as it stands on the screen.
- A game can be of several kinds of puzzle (`kit/mix.tsx`): Measurement asks questions, puts things in order and sets clocks.
- `View` draws a puzzle with a state. The runner around it adds the prompt, read-aloud, calculator, Check button, hints after a miss, confetti, and in a replay the tabs "What was answered", "Right answer" and "Play it".

**Versions.** A package's version is the hash of its content. A server with changed games stores the new version, and keeps the old one as long as a played round refers to it. A replay therefore always runs the exact game the child had.

**Tests** (`make test-games`): every game in every grade with 120 seeds must make the same puzzle twice, be solvable, not be solved at the start, and have clean texts. A second check draws every game in four screen sizes, from a small phone on its side to a tablet, and fails when anything is cut off, covered or too small to tap. Nothing in a game may scroll.

### Grades

Ranges follow the strands of the Ontario curriculum: Mathematics 2020, Language 2023, Science and Technology 2022, and the Kindergarten Program 2016. They live in `games/src/kit/grades.json`, `words.json` and beside each game.

| Grades | Examples |
| --- | --- |
| JK, SK, 1 | Numbers to 20 with things to count, picture patterns, more and fewer, shapes in their holes, ribbons in order, picking from four answers, sink or float, printing letters and numbers, coins by name, a mirror line |
| 2, 3 | Three-digit sums, number tiles that make a sum, a clock to set, part of a cake, times tables, equal parts, change from $3, code with repeats, first cursive |
| 4 to 6 | Fractions and decimals, area, bills to $100, means, food chains, circuits, coordinates |
| 7, 8 | Negative numbers, two-step equations, volume, ratios and percent, medians, transformations |

### Rules for games

- A wrong try is no disaster: a short shake and a hint, never an error screen. Games with one obvious answer end at the first miss; others allow two or three.
- Trying everything must never pay: the number of tries is limited, and a hint doesn't give the answer away.
- Something to move, colour, count or build comes before a question with an answer to pick. What goes into a gap can be dragged there.
- Everything can be done with taps; dragging is never the only way.
- **Reading aloud** lights up each word on the screen while it is said, and an answer while it is named, so that a child learns which word is which. In JK to grade 2 the line that says what to do is read too. A voice that doesn't report its words is followed by a guess from their length.
- In JK and SK the picture shows what the child has done so far (the flask fills with every pour, things can be counted by tapping). Later the child has to work it out first.
- Time (clocks, minutes, days) starts in grade 1.
- Emoji only where Android 8 has them.
- **Calculator:** offered where working it out is a step towards something else (word problems, measurement, shapes, money, cannon, potion, timing, bolts, map pin, data bars), never in drill games, and not in JK and SK. Keys by grade: 1 to 3 `+ −`; 4 and 5 add `× ÷`; 6 adds `.` and `%`; 7 and 8 add `( ) x² √ π`. After `=`, "Use Answer" closes it and puts the result into the game's answer (`place` in the kit); it is missing where the answer isn't one number (choices, coins, the clock), and off for a number that can't be the answer, such as 2.5 where whole numbers are typed.
- **Hearing a word:** the word can be heard again, also slowly. The app uses the best English voice on the device that works offline.

## What a round earns

- The game only says whether the round was right. The app pays the profile's time, times the game's multiplier, when the round took at least the shortest time, the child didn't leave the screen, and the window's cap has room.
- `shared/fixtures/game-credit.json` has the cases every agent is tested with (`EarningProfile.creditSeconds`, Go `EarningProfile.Credit`). An app from before the multiplier for games pays the profile's time without it. The bundle still has `timeMultiplierPct: 100` on the profile, because older apps multiply by it.
- After a miss the child may try the same puzzle once more for half; later tries earn nothing.
- Skips are counted on the device over the profile's period.
- Credits are `earned` ledger entries on the current window and go to the bank.
- The earning screen belongs to the agent, which is always allowed, so its time is never counted.
- While the games are still downloading after setup, the screen says so and starts by itself.

## Clicking through

A child who only clicks to get to the next question earns nothing by it. Every agent keeps the answers of the current earning window and looks at the last ones after each answer:

- **What counts:** 10 answers in a row that took less than 5 seconds each on average, at least 65 % of them wrong. The time runs from when the game was ready until the answer. Skips, free-time games and games that broke down don't count.
- **How far back:** quick answers just before those 10 go with them as long as the whole run still fits the rule. Slow answers before them were real tries and are kept, with their time.
- **What happens:** the time those answers earned is taken back, the answers are marked as revoked, earning is off for the rest of that window on all the child's devices, the child is told why, and parents get a notice (`earning.revoked`). The next window starts afresh.

The time goes back as a ledger entry `revoked` out of the bank, or `revoked_window` out of the window when the profile's time can't be kept. It is never more than what is left of it, so a child who already used it owes nothing later. An entry of either kind for a window is also what ends earning there, so it is written even when it is 0 seconds.

Revoked rounds stay in Reports › Learning with the result **Revoked** and can be replayed. They count in no summary: not in the totals by day and game, not in time earned, not in the weekly summary.

`shared/fixtures/clicked-through.json` has the cases every agent is tested with.

## Reports

Every round, played or skipped, goes up as a session ([custom-games.md](custom-games.md)) and feeds Reports › Learning: totals by day and game, and the rounds themselves with task, the child's answer and the right answer. **Replay** opens a round in the browser exactly as the child had it, which settles "but I did it right". The game's version, grade and seed are also in the bottom-left corner of the child's screen.

## Game lab

Debug builds of the Android app have a **Game lab** on the main screen while the rules are paused on that device; it closes when the pause ends. It has every game at a chosen grade and seed. Nothing played there earns time or is reported.

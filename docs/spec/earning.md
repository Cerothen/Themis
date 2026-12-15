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

## Built so far (2026-12-15)

- Types on the tablet: `arithmetic`, `missing_number`, `patterns`, `fractions` (compare; whole numbers before grade 2) `word_problems`, `spelling` (pick the right spelling of a word the tablet reads aloud; graded Canadian-spelling lists in `questions/words.json`), `measurement` (time facts, coins, elapsed time from grade 2, unit conversion and making change from grade 3) and `shapes` (sides, vertices from grade 2, perimeter from 3, area from 4, triangle area from 6, box volume at 8),, `matching` (connect four pairs: number words to digits in JK, sums and products, fractions to decimals from grade 5) and `word_search` (find 3 or 4 words in a 6×6 to 10×10 grid: across and down, diagonals from grade 3, backwards from grade 6; this grade's words first, then earlier grades'), generated in `agents/android/domain/.../questions/Questions.kt` from the ranges in `questions/grades.json`. A matching board or word search counts as one correct answer when finished; wrong taps cost nothing.
- JK to grade 1 tap one of four answers; grade 2 and up type the number on a keypad. Comparisons always tap `<`, `=` or `>`.
- One try per question: a wrong answer shows the right one and earns nothing. Answers faster than `minSecondsPerQuestion` (default 3 s) or after leaving the screen earn nothing.
- Skips are counted on the tablet over the last `skipWindowMinutes`.
- Credits are `earned` ledger entries on the current window, capped by `maxMinutesPerBlock`.
- The child opens the earning screen from "Earn time" on the managed-device notification or "Earn more time" in the app, shown only in a flexible window with earning on.
- Parents set it per child in Children › Schedules › Earning (`GET/PUT /children/{id}/earning`).
- Attempts go up with ledger entries (`POST /events`, `attempts`) and feed Reports › Learning (`GET /reports/learning`, `GET /children/{id}/questions/attempts`).

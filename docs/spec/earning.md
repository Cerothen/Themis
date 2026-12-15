# Earning time

In a `flexible` window the child can open the earning screen and answer questions to earn minutes. Questions are generated on the device, so earning works offline.

## Settings (per child, overridable per window)

| Setting | Example |
| --- | --- |
| Grade | JK, SK, 1 to 8 (Ontario) |
| Question types and weights | arithmetic 40%, word problems 20%, spelling 20%, ... |
| Minutes per correct answer | 1 |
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
| Matching | Pairs (word to picture, fraction to decimal) |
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

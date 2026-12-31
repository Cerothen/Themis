<!-- Made from web/scripts/games-help.mjs, shared/games/registry.yaml and variety.json by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->

# Built-in games

32 games come with the server. All of them can earn time and can be put on a child's free-time list, work without internet, and follow the child's grade from JK (about 4 years) to grade 8, along the Ontario curriculum. Press **Try** under **Learning › Games** to play any of them in the browser.

| Game | Subject | Grades | Different questions |
| --- | --- | --- | --- |
| [Animal Sort](#animal-sort) | Mathematics | JK to 8 | 720k+ |
| [Arithmetic](#arithmetic) | Mathematics | JK to 8 | 4M+ |
| [Bolts](#bolts) | Mathematics | JK to 8 | 273k+ |
| [Cannon & Hoop](#cannon--hoop) | Mathematics | JK to 8 | 447k+ |
| [Data Bars](#data-bars) | Mathematics | JK to 8 | 72M+ |
| [Fractions](#fractions) | Mathematics | JK to 8 | 7k+ |
| [Logic](#logic) | Mathematics | JK to 8 | 189k+ |
| [Market & Vault](#market--vault) | Mathematics | JK to 8 | 6k+ |
| [Matching](#matching) | Mathematics | JK to 8 | 172k+ |
| [Measurement](#measurement) | Mathematics | JK to 8 | 50k+ |
| [Missing number](#missing-number) | Mathematics | JK to 8 | 28M+ |
| [Patterns](#patterns) | Mathematics | JK to 8 | 75k+ |
| [Potion Lab](#potion-lab) | Mathematics | JK to 8 | 908 |
| [Scale Balancer](#scale-balancer) | Mathematics | JK to 8 | 19k+ |
| [Shapes](#shapes) | Mathematics | JK to 8 | 121k+ |
| [Timing](#timing) | Mathematics | JK to 8 | 876k+ |
| [Word problems](#word-problems) | Mathematics | JK to 8 | 259k+ |
| [Sentences](#sentences) | Language | JK to 8 | 588 |
| [Spelling](#spelling) | Language | JK to 8 | 3k+ |
| [Tracing](#tracing) | Language | JK to 8 | 108k+ |
| [Word Forge](#word-forge) | Language | JK to 8 | 3k+ |
| [Word search](#word-search) | Language | JK to 8 | 8M+ |
| [Bot Router](#bot-router) | Coding | JK to 8 | 72M+ |
| [Laser Mirror](#laser-mirror) | Seeing shapes | JK to 8 | 107k+ |
| [Make Way](#make-way) | Seeing shapes | JK to 8 | 359k+ |
| [Matrix Lock](#matrix-lock) | Seeing shapes | JK to 8 | 56k+ |
| [Spot the Difference](#spot-the-difference) | Seeing shapes | JK to 8 | 72M+ |
| [Tangram](#tangram) | Seeing shapes | JK to 8 | 75k+ |
| [Circuit Builder](#circuit-builder) | Science | JK to 8 | 72M+ |
| [Food Chain](#food-chain) | Science | JK to 8 | 322 |
| [Lab](#lab) | Science | JK to 8 | 125k+ |
| [Map Pin](#map-pin) | Science | JK to 8 | 7k+ |

## How rounds are made

Every round comes from a **seed**, a number that decides everything the child has to solve. The same game version, seed, grade and settings always give the same question, the same answer and the same layout. That is how a [replay](reports.md#replay) shows exactly what the child saw, and why **Try** can show it again. The child's own moves are not decided by the seed; they are saved with the round. Only decoration, such as confetti, is left to chance.

The seeds of a child count up for each game, and lists such as words, sentences and stories are dealt like cards from a shuffled deck: a child sees everything in a list once before any of it comes back.

**Different questions** is an estimate. Many rounds of each grade are played by a program that sees how often the same question comes back. It is a lower limit, rounded down: 6k+ means at least 6,000 and 2M+ at least two million. Another order of the answers, other wrong answers, or another name in a story do not count as a different question. A low number for the youngest is on purpose: they learn by meeting the same few things again.

## How they behave

- A wrong try shakes and gives a hint. Most games allow two or three tries; those with one obvious answer end at the first miss.
- Everything works with taps; dragging is never the only way.
- In JK to grade 2 the task is read aloud and each word lights up as it is said.
- A calculator is offered where working something out is only a step on the way, never in drill games and not in JK and SK.
- **Free skips** means that skipping costs nothing. It is on from the start for games that depend on hearing a word well. Change it in the game's settings ([Games](learning.md#games)).
- Every built-in game can be downloaded, changed and uploaded again to replace the original ([Custom games](custom-games.md#change-a-built-in-game)).

## Mathematics

### Animal Sort

Move animals from tube to tube until each kind has one of its own. Only those on top can move, onto their own kind or into an empty tube.

![Animal Sort in grade 3](images/game-animal_sort.webp)

- **By grade:** JK and SK sort three kinds, three and then four of each. There are four kinds to grade 3, five in grades 4 and 5, six in grades 6 and 7 and seven in grade 8. From grade 3 several mixes are tried and the one is taken in which it is easiest to get stuck without a plan.
- **What it draws from:** 10 animals. The tubes are mixed anew for every round, and only mixes that can be sorted are used.
- **Fixed by the seed:** the animals and how the tubes are filled. Any way to sort them is right, and moves can be undone.
- **Different questions:** 720k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 124 | 5k+ | 8k+ | 718k+ | 720k+ | 720k+ | 720k+ | 720k+ | 720k+ | 720k+ |

### Arithmetic

Work out a sum. From grade 1 there are also number tiles to drag into a sum that makes a given number. It is what every device offers when nothing else can be played.

![Arithmetic in grade 3](images/game-arithmetic.webp)

- **By grade:** JK counts things, adds to 5 and learns the order of the numbers to 10. SK adds and takes away small numbers with things to count. Grades 1 to 4 bring longer sums, doubles and halves, times and divide. Later come the order of operations and tens (5), percents (6), squares, roots and numbers below zero (7), and powers (8).
- **What it draws from:** 17 kinds of longer sums beside the plain ones, and the number tiles. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the kind of sum, its numbers, and the tiles and their order.
- **Different questions:** 4M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 46 | 60 | 1k+ | 63k+ | 4M+ | 28k+ | 35k+ | 49k+ | 28k+ | 50k+ |

### Bolts

Put bolts at the points the clues describe.

![Bolts in grade 3](images/game-bolts.webp)

- **By grade:** JK and SK put a bolt beside or above a star. Grades 1 to 3 count steps from it. Grades 4 and 5 use coordinates, grade 6 also below zero, and grades 7 and 8 mirror and move points.
- **What it draws from:** No list: the points are drawn anew for every round.
- **Fixed by the seed:** the board, the marks and the clues. There is one right answer.
- **Different questions:** 273k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 80 | 80 | 560 | 560 | 10k+ | 3k+ | 85k+ | 273k+ | 61k+ | 119k+ |

### Cannon & Hoop

Choose the power, and later the angle, so that the shot lands in the hoop.

![Cannon & Hoop in grade 3](images/game-cannon.webp)

- **By grade:** JK to grade 2 count along a number line. From grade 3 there are angles and a wall to shoot over, from grade 6 wind, and in grades 7 and 8 coordinates.
- **What it draws from:** No list: the hoop, the wall and the wind are placed anew, and each round is tried out first so that it can be done but isn’t too easy. In JK everything stays within 10 on the number line.
- **Fixed by the seed:** where everything stands, and the wind. A shot with the same settings always flies the same way.
- **Different questions:** 447k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 42 | 54 | 80 | 110 | 510 | 1k+ | 2k+ | 12k+ | 447k+ | 372k+ |

### Data Bars

Read a table and move the bars of a chart to match it.

![Data Bars in grade 3](images/game-data_bars.webp)

- **By grade:** JK has two bars and SK three. The numbers grow to 50 in grade 4 and 100 in grade 5. From grade 5 the last bar has to give a certain mean, and in grades 7 and 8 also a median.
- **What it draws from:** 14 topics with 5 things each. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the topic, the things and their numbers. There is one right height for each bar.
- **Different questions:** 72M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 3k+ | 17k+ | 128k+ | 661k+ | 753k+ | 654k+ | 3M+ | 2M+ | 72M+ | 72M+ |

### Fractions

Compare, colour and build parts of a whole; at first simply more and less.

![Fractions in grade 3](images/game-fractions.webp)

- **By grade:** JK and SK compare two plates. Grade 1 adds the signs for more, less and the same. From grade 2 there is a cake to colour, and questions about halves, equal fractions, adding, decimals and percents as the grade goes up.
- **What it draws from:** Plates of different things, a cake with up to 12 slices, signs, and 14 kinds of questions. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the fractions, the number of slices and the answers to choose from. Which slices the child colours is up to them.
- **Different questions:** 7k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 130 | 1k+ | 1k+ | 199 | 490 | 1k+ | 2k+ | 4k+ | 4k+ | 4k+ |

### Logic

Use clues to put the performers on the right podiums.

![Logic in grade 3](images/game-logic.webp)

- **By grade:** JK puts three in order of size, from either end, or follows who wins what. SK also gets “does not win”. There are three performers to grade 2, four to grade 5 and five after that, with new kinds of clues such as “left of” (1), “right beside” (3) and “not next to” (5).
- **What it draws from:** 12 animals and 7 hats. A question is a set of clues; other animals in the same places are not counted as another one, although a child sees something new.
- **Fixed by the seed:** the performers, the clues and the one order that fits them all.
- **Different questions:** 189k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 42 | 114 | 54 | 54 | 2k+ | 2k+ | 13k+ | 189k+ | 9k+ | 8k+ |

### Market & Vault

Pay a price with coins and bills, or give the right change (Canadian money).

![Market & Vault in grade 3](images/game-money.webp)

- **By grade:** JK and SK pay with nickels and dimes or whole dollars, and put in coins by name, such as 3 dimes. Grade 1 adds quarters, $5 bills and two kinds of coins at once. Grades 2 and 3 use all coins, and change starts in grade 3. From grade 4 there are bills, and grades 7 and 8 must use as few pieces as possible.
- **What it draws from:** Things from a shop that suit the price. Numbers are made up for every round, so there is no list that could run out. For the youngest it is a list of 45 to 80 amounts and sets of coins, which all come before one comes back.
- **Fixed by the seed:** the price, the thing, what the customer paid, and the coins and bills on offer. Any coins that make the amount are right.
- **Different questions:** 6k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 45 | 63 | 79 | 56 | 146 | 2k+ | 2k+ | 2k+ | 3k+ | 3k+ |

### Matching

Join four pairs that belong together.

![Matching in grade 3](images/game-matching.webp)

- **By grade:** JK to grade 1 match numbers, words, big and small letters. Later there are sums and their answers, doubles, Roman numerals (2), decimals (5), percents (6) and powers (7), and pairs from other subjects.
- **What it draws from:** 12 lists from other subjects, and pairs of numbers, words, letters, Roman numerals, fractions and powers. A question is a set of four pairs, so single pairs come back sooner than the numbers below suggest.
- **Fixed by the seed:** the topic, the four pairs and their order.
- **Different questions:** 172k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 7k+ | 7k+ | 14k+ | 27k+ | 23k+ | 31k+ | 20k+ | 16k+ | 11k+ | 12k+ |

### Measurement

Compare and measure things, put them in order, change units, and work with time, money and temperature.

![Measurement in grade 3](images/game-measurement.webp)

- **By grade:** JK and SK compare sizes and put things in order. Days, clocks and coins start in grade 1, months and minutes in grade 2. Then come changing units (3), glasses from litres (4), masses (5), speeds (7) and density (8).
- **What it draws from:** More than 20 kinds of questions, clocks to set and things to order, with lists of everyday things, units and facts. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the kind of question, its things and numbers, and the starting order.
- **Different questions:** 50k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 55 | 64 | 318 | 3k+ | 14k+ | 22k+ | 14k+ | 15k+ | 4k+ | 4k+ |

### Missing number

Find the number that is missing from a sum, later the unknown in an equation.

![Missing number in grade 3](images/game-missing_number.webp)

- **By grade:** To grade 4 a sum has a hole. Grades 5 and 6 solve equations with one step, such as x + 7 = 12, and grades 7 and 8 with two or more, with brackets, fractions and numbers below zero.
- **What it draws from:** Sums with a hole, and 12 kinds of equations with 6 different letters. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the equation, its numbers and its letter.
- **Different questions:** 28M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 42 | 172 | 3k+ | 36k+ | 1M+ | 28M+ | 43k+ | 43k+ | 238k+ | 148k+ |

### Patterns

See what repeats or how a row grows, and continue it or fill the hole.

![Patterns in grade 3](images/game-patterns.webp)

- **By grade:** JK to grade 1 see rows of pictures and simple counting. Then come counting back (1), steps that grow (3), two steps in turn (4), multiplying (5), and square numbers and sums of the two before (6), with cubes in grade 8.
- **What it draws from:** 9 ways in which 20 pictures can repeat, and up to 9 rules for numbers. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the rule, the row, the place of the hole and the answers to choose from.
- **Different questions:** 75k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1k+ | 15k+ | 50k+ | 741 | 4k+ | 12k+ | 21k+ | 16k+ | 9k+ | 9k+ |

### Potion Lab

Fill a flask with exactly the right amount.

![Potion Lab in grade 3](images/game-potion.webp)

- **By grade:** JK and SK fill to a line. Then come cups (1), quarters (2), millilitres (3), fractions (4), litres (5), ratios (6), percents (7) and different units at once (8).
- **What it draws from:** A style of measuring for each grade, several sets of beakers, and a list of 30 brews. An amount has to fit the beakers, so there are fewer different questions than in most games.
- **Fixed by the seed:** the amount, the beakers and the name of the brew. Any way to reach the amount is right; some rounds limit the pours.
- **Different questions:** 908 in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 47 | 59 | 51 | 69 | 170 | 99 | 209 | 58 | 74 | 72 |

### Scale Balancer

Put a weight on a scale so that both sides are level.

![Scale Balancer in grade 3](images/game-balance.webp)

- **By grade:** To grade 2 one weight is missing from a sum, up to 10 in JK, 12 in SK, 20 in grade 1 and 100 in grade 2. From grade 3 several equal weights are needed, which is multiplying, and in grades 7 and 8 there are weights below zero.
- **What it draws from:** Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the scale and the weights on the tray.
- **Different questions:** 19k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 45 | 64 | 100 | 2k+ | 2k+ | 3k+ | 3k+ | 3k+ | 16k+ | 16k+ |

### Shapes

Put shapes in their holes and name them, and later find sides, area, perimeter, angles and volume.

![Shapes in grade 3](images/game-shapes.webp)

- **By grade:** JK to grade 2 drag shapes into holes; from grade 1 they must be seen although they are turned. Grade 3 builds a fence around a field, grade 4 also an area. Angles and triangles follow (5), then circles (6), volume (7), and surface and right triangles (8).
- **What it draws from:** 10 shapes for the holes, 8 polygons, solids, about 20 everyday objects and 28 kinds of questions. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the shapes and how they are turned, or the question and its numbers. More than one field can be right when only its fence or its area is asked for.
- **Different questions:** 121k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 46 | 91 | 121k+ | 114k+ | 348 | 624 | 909 | 1k+ | 2k+ | 2k+ |

### Timing

Send a car off at the moment that brings it through a green light.

![Timing in grade 3](images/game-timing.webp)

- **By grade:** JK and SK count beats, to 10 and 15, and find the one before, after or between others, grades 1 and 2 count in steps, grade 3 reads a clock. From grade 4 two or three lights have to be green in turn, and from grade 6 the distance and speed are given instead of the time.
- **What it draws from:** No list: lights, distances and speeds are made for every round, and only rounds with few right moments are kept.
- **Fixed by the seed:** the lights, when they turn green, and the speed. Every moment that works is right.
- **Different questions:** 876k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 44 | 69 | 45 | 45 | 7k+ | 530 | 6k+ | 1k+ | 1k+ | 876k+ |

### Word problems

Read or hear a short story and work out the answer.

![Word problems in grade 3](images/game-word_problems.webp)

- **By grade:** JK to grade 1 have pictures to count. Stories to add and take away come first, then times and divide. From grade 3 some stories need two or more steps, and later ones have big numbers.
- **What it draws from:** About 85 stories: 53 with one step (12 add, 12 take away, 15 times, 14 divide), 12 with big numbers, and about 20 with more steps. They are filled with 40 names, 40 things and new numbers. Numbers are made up for every round, so there is no list that could run out.
- **Fixed by the seed:** the story, the names, the things and the numbers.
- **Different questions:** 259k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 207 | 2k+ | 23k+ | 168k+ | 89k+ | 39k+ | 29k+ | 14k+ | 19k+ | 23k+ |

## Language

### Sentences

Choose the words that make a sentence right.

![Sentences in grade 3](images/game-sentences.webp)

- **By grade:** Each grade practises something of its own: sounds and words (JK), sight words (SK), end punctuation and naming words (1), past tense and compound words (2), homophones and quotation marks (3), prepositions and synonyms (4), conjunctions and complex sentences (5), active and passive voice, commas (6), clauses and semicolons (7), commonly confused words and tone (8).
- **What it draws from:** 590 sentences, 51 to 68 for each grade.
- **Fixed by the seed:** the sentence and the order of the words to choose from.
- **Different questions:** 588 in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 50 | 54 | 55 | 56 | 64 | 65 | 57 | 61 | 58 | 68 |

### Spelling

Hear a word and pick its right spelling out of four. Skipping it is free from the start.

![Spelling in grade 3](images/game-spelling.webp)

- **By grade:** Every grade has a list of its own, from first short words to those of grade 8. The wrong spellings are made with mistakes that children really make.
- **What it draws from:** 3,096 words, 147 to 528 for each grade.
- **Fixed by the seed:** the word, the three wrong spellings and their order.
- **Different questions:** 3k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 147 | 172 | 182 | 309 | 377 | 506 | 285 | 295 | 295 | 528 |

### Tracing

Trace lines and letters, printed first and in cursive later.

![Tracing in grade 3](images/game-tracing.webp)

- **By grade:** JK follows lines and all 26 capital letters. SK writes all capital and small letters and the numbers 0 to 9. Grades 1 and 2 trace letters and short words, with cursive from grade 2. Grades 6 to 8 write two words.
- **What it draws from:** 20 lines, the alphabet in capital and small letters, 10 digits, and the short words out of the 3,096 of Spelling.
- **Fixed by the seed:** the letters or words. How the child draws them is kept for the replay.
- **Different questions:** 108k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 46 | 62 | 198 | 181 | 317 | 531 | 367 | 101k+ | 96k+ | 99k+ |

### Word Forge

Hear a word and build it from letter tiles. Skipping it is free from the start.

![Word Forge in grade 3](images/game-word_forge.webp)

- **By grade:** JK and SK get only the letters of the word. After that there are one to three letters too many.
- **What it draws from:** The same lists as Spelling (3,096 words, 147 to 528 for each grade), without words of more than 11 letters.
- **Fixed by the seed:** the word, the extra letters and the order of the tiles.
- **Different questions:** 3k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 147 | 172 | 182 | 309 | 377 | 505 | 282 | 286 | 284 | 468 |

### Word search

Find words hidden in a square of letters.

![Word search in grade 3](images/game-word_search.webp)

- **By grade:** The square grows from 6 to 10 letters a side, with three words to grade 2 and four after that. Words run across and down, from grade 3 also slanting, and from grade 6 backwards too.
- **What it draws from:** The same 3,096 words, 147 to 528 for each grade; those that fit in the square.
- **Fixed by the seed:** the words, where they are hidden and every other letter.
- **Different questions:** 8M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 497k+ | 447k+ | 639k+ | 157k+ | 4M+ | 4M+ | 4M+ | 4M+ | 4M+ | 4M+ |

## Coding

### Bot Router

Lay out steps, turns and repeats that lead a robot past walls to its battery.

![Bot Router in grade 3](images/game-coding.webp)

- **By grade:** The board grows from 4 to 7 squares a side. JK and SK only go straight, one turn comes in grade 1, two in grade 4 and three in grade 7. Repeats start in grade 2.
- **What it draws from:** No list: the board, the walls and the way are laid out anew for every round.
- **Fixed by the seed:** the board, the walls, where the robot starts and looks, and the blocks to use. Any program that reaches the battery is right.
- **Different questions:** 72M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 948k+ | 1M+ | 5M+ | 7M+ | 5M+ | 72M+ | 72M+ | 72M+ | 72M+ | 72M+ |

## Seeing shapes

### Laser Mirror

Complete a pattern on the other side of a laser mirror.

![Laser Mirror in grade 3](images/game-symmetry.webp)

- **By grade:** The board grows from 4 to 8 squares a side. The mirror stands upright at first, also lies flat from grade 2, slants from grade 4, and in grades 7 and 8 there can be two at once.
- **What it draws from:** No list: the patterns are made for every round. On the small boards each comes once before one comes back.
- **Fixed by the seed:** the board, the mirror and the pattern. There is one right answer.
- **Different questions:** 107k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 84 | 154 | 154 | 18k+ | 18k+ | 43k+ | 42k+ | 43k+ | 51k+ | 50k+ |

### Make Way

Slide cars and trucks out of the way until the fire truck, or another one in a hurry, can drive out.

![Make Way in grade 3](images/game-make_way.webp)

- **By grade:** Two moves are enough in JK, on a road of 5 by 5 squares with three others on it. The road grows to 6 by 6 in grade 2, and the fewest moves go from 4 there to 8 in grade 4 and about 10 to 18 in grades 7 and 8, so the child has to plan ahead.
- **What it draws from:** No list: the road is filled anew for every round, and the computer works out the shortest way to be sure that there is one.
- **Fixed by the seed:** the road and everything on it. Any way out is right, however many moves it takes; the fewest are shown as “Best”.
- **Different questions:** 359k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 5k+ | 12k+ | 39k+ | 80k+ | 80k+ | 80k+ | 80k+ | 80k+ | 80k+ | 80k+ |

### Matrix Lock

Turn and flip a pattern until it fits the lock.

![Matrix Lock in grade 3](images/game-rotation.webp)

- **By grade:** One flip is enough to grade 1. Turns come in grade 2, and from grade 4 two moves are always needed. Grades 7 and 8 have a bigger board.
- **What it draws from:** No list: every pattern of a few squares on a board of 3 by 3, later 4 by 4, that looks different whichever way it is turned.
- **Fixed by the seed:** the pattern, the lock and the moves on offer. Any moves that end in the right place count.
- **Different questions:** 56k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 188 | 188 | 188 | 729 | 730 | 680 | 680 | 680 | 51k+ | 51k+ |

### Spot the Difference

Find everything that isn’t the same in two pictures. Each difference is named when it is found, and wrong taps cost hearts.

![Spot the Difference in grade 3](images/game-spot_difference.webp)

- **By grade:** JK and SK look for three big differences, such as a missing cat or another colour. The pictures get fuller and the differences smaller up to eight in grade 8: one petal more, a turned clock hand, something that faces the other way, or has moved a little. Signs show what the grade learns, from single digits to decimals (5), fractions (6), numbers below zero (7) and powers (8). From grade 6 the second picture is a mirror image, and in grade 8 it is upside down or turned halfway round.
- **What it draws from:** 6 scenes, 38 things to put in them and 9 kinds of differences. The pictures are drawn anew for every round.
- **Fixed by the seed:** both pictures, the differences, and how the second picture is turned.
- **Different questions:** 72M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 174k+ | 426k+ | 5M+ | 72M+ | 23M+ | 72M+ | 72M+ | 72M+ | 72M+ | 72M+ |

### Tangram

Turn and place pieces until they fill the shape.

![Tangram in grade 3](images/game-tangram.webp)

- **By grade:** JK starts with few pieces. More are added to grade 4, and from grade 5 it is the classic set of seven.
- **What it draws from:** Sets of pieces to grade 4, then the full set. The shapes are put together anew for every round.
- **Fixed by the seed:** the pieces and the shape. Any way to fill it without gaps is right.
- **Different questions:** 75k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 303 | 1k+ | 4k+ | 4k+ | 12k+ | 14k+ | 47k+ | 64k+ | 64k+ | 58k+ |

## Science

### Circuit Builder

Turn tiles until the wire makes one loop from the battery through the lamp.

![Circuit Builder in grade 3](images/game-circuit.webp)

- **By grade:** The board grows from 3 to 6 tiles a side. From grade 3 there are wires that lead nowhere, and from grade 6 two lamps.
- **What it draws from:** No list: the loop is laid out anew for every round.
- **Fixed by the seed:** the loop, the lamps and how each tile lies at the start. Any closed loop through the lamps is right.
- **Different questions:** 72M+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 80 | 80 | 1k+ | 1k+ | 1M+ | 1M+ | 1M+ | 72M+ | 71M+ | 72M+ |

### Food Chain

Put living things in the order in which one is eaten by the next.

![Food Chain in grade 3](images/game-food_chain.webp)

- **By grade:** Chains have two links in JK and SK, three to grade 3, four in grades 4 and 5, and five from grade 6, where the names of the roles are shown. Up to two living things that don’t belong are mixed in.
- **What it draws from:** 113 food chains in 9 habitats: forest (15), pond (14), ocean (13), Arctic (10), meadow (13), savanna (14), desert (11), rainforest (11), farm (12). Only the longest are left for the higher grades.
- **Fixed by the seed:** the habitat, the chain, what doesn’t belong and the order of the tiles.
- **Different questions:** 322 in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 87 | 87 | 107 | 107 | 107 | 78 | 78 | 50 | 50 | 50 |

### Lab

Try things out: sink or float, push and grip, switches and lamps, and levers.

![Lab in grade 3](images/game-lab.webp)

- **By grade:** JK and SK sort what floats. Pushing over ice, wood or sand comes in grade 2, switches and lamps in grade 3, levers in grade 4, and moving the point a lever rests on in grade 7.
- **What it draws from:** A list of things that float or sink, and five kinds of experiments whose weights, wires and lengths are made for every round.
- **Fixed by the seed:** the things, weights and wires. The experiment itself always comes out the same for the same settings.
- **Different questions:** 125k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 256 | 3k+ | 30k+ | 106k+ | 125k+ | 1k+ | 1k+ | 5k+ | 5k+ | 5k+ |

### Map Pin

Find a place on a map by its square or its coordinates.

![Map Pin in grade 3](images/game-map_grid.webp)

- **By grade:** To grade 3 squares have names such as B3. Grades 4 and 5 use points from 0 to 5, and grades 6 to 8 also numbers below zero. JK and SK also look beside, above or below another square. From grade 1 the place often has to be worked out: steps from another place, and later a mirror, or halfway between two.
- **What it draws from:** No list, but a map has only so many places: 16 in JK and 25 in SK and grade 1. Each can be asked for in several ways.
- **Fixed by the seed:** the place and how it is described.
- **Different questions:** 7k+ in all grades together.

| JK | SK | Grade 1 | Grade 2 | Grade 3 | Grade 4 | Grade 5 | Grade 6 | Grade 7 | Grade 8 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 64 | 105 | 425 | 936 | 937 | 1k+ | 1k+ | 5k+ | 5k+ | 5k+ |

// What the help says about each built-in game: `what` the child does, how it grows with the `grades`,
// the `data` it draws from, and what is `fixed` by a round's seed. The numbers of questions come from
// shared/games/variety.json (`npm run count` in games/).
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const source = (p) => JSON.parse(readFileSync(join(dirname(fileURLToPath(import.meta.url)), '../../games/src', p), 'utf8'));
const { grades: words } = source('kit/words.json'), { grades: sentences } = source('games/sentences/sentences.json');
const { $comment: _, ...chains } = source('games/food_chain/chains.json');
const total = (lists) => lists.reduce((n, l) => n + l.length, 0).toLocaleString('en-CA');
const span = (lists) => { const n = lists.map((l) => l.length); return `${Math.min(...n)} to ${Math.max(...n)}`; };
const WORDS = `${total(Object.values(words))} words, ${span(Object.values(words))} for each grade`;
const MADE = 'Numbers are made up for every round, so there is no list that could run out.';

export const GAMES = {
  arithmetic: {
    what: 'Work out a sum. From grade 1 there are also number tiles to drag into a sum that makes a given number. It is what every device offers when nothing else can be played.',
    grades: 'JK counts things, adds to 5 and learns the order of the numbers to 10. SK adds and takes away small numbers with things to count. Grades 1 to 4 bring longer sums, doubles and halves, times and divide. Later come the order of operations and tens (5), percents (6), squares, roots and numbers below zero (7), and powers (8).',
    data: `17 kinds of longer sums beside the plain ones, and the number tiles. ${MADE}`,
    fixed: 'the kind of sum, its numbers, and the tiles and their order',
  },
  missing_number: {
    what: 'Find the number that is missing from a sum, later the unknown in an equation.',
    grades: 'To grade 4 a sum has a hole. Grades 5 and 6 solve equations with one step, such as x + 7 = 12, and grades 7 and 8 with two or more, with brackets, fractions and numbers below zero.',
    data: `Sums with a hole, and 12 kinds of equations with 6 different letters. ${MADE}`,
    fixed: 'the equation, its numbers and its letter',
  },
  patterns: {
    what: 'See what repeats or how a row grows, and continue it or fill the hole.',
    grades: 'JK to grade 1 see rows of pictures and simple counting. Then come counting back (1), steps that grow (3), two steps in turn (4), multiplying (5), and square numbers and sums of the two before (6), with cubes in grade 8.',
    data: `9 ways in which 20 pictures can repeat, and up to 9 rules for numbers. ${MADE}`,
    fixed: 'the rule, the row, the place of the hole and the answers to choose from',
  },
  fractions: {
    what: 'Compare, colour and build parts of a whole; at first simply more and less.',
    grades: 'JK and SK compare two plates. Grade 1 adds the signs for more, less and the same. From grade 2 there is a cake to colour, and questions about halves, equal fractions, adding, decimals and percents as the grade goes up.',
    data: `Plates of different things, a cake with up to 12 slices, signs, and 14 kinds of questions. ${MADE}`,
    fixed: 'the fractions, the number of slices and the answers to choose from. Which slices the child colours is up to them',
  },
  word_problems: {
    what: 'Read or hear a short story and work out the answer.',
    grades: 'JK to grade 1 have pictures to count. Stories to add and take away come first, then times and divide. From grade 3 some stories need two or more steps, and later ones have big numbers.',
    data: `About 85 stories: 53 with one step (12 add, 12 take away, 15 times, 14 divide), 12 with big numbers, and about 20 with more steps. They are filled with 40 names, 40 things and new numbers. ${MADE}`,
    fixed: 'the story, the names, the things and the numbers',
  },
  spelling: {
    what: 'Hear a word and pick its right spelling out of four.',
    grades: 'Every grade has a list of its own, from first short words to those of grade 8. The wrong spellings are made with mistakes that children really make.',
    data: `${WORDS}.`,
    fixed: 'the word, the three wrong spellings and their order',
  },
  measurement: {
    what: 'Compare and measure things, put them in order, change units, and work with time, money and temperature.',
    grades: 'JK and SK compare sizes and put things in order. Days, clocks and coins start in grade 1, months and minutes in grade 2. Then come changing units (3), glasses from litres (4), masses (5), speeds (7) and density (8).',
    data: `More than 20 kinds of questions, clocks to set and things to order, with lists of everyday things, units and facts. ${MADE}`,
    fixed: 'the kind of question, its things and numbers, and the starting order',
  },
  shapes: {
    what: 'Put shapes in their holes and name them, and later find sides, area, perimeter, angles and volume.',
    grades: 'JK to grade 2 drag shapes into holes; from grade 1 they must be seen although they are turned. Grade 3 builds a fence around a field, grade 4 also an area. Angles and triangles follow (5), then circles (6), volume (7), and surface and right triangles (8).',
    data: `10 shapes for the holes, 8 polygons, solids, about 20 everyday objects and 28 kinds of questions. ${MADE}`,
    fixed: 'the shapes and how they are turned, or the question and its numbers. More than one field can be right when only its fence or its area is asked for',
  },
  matching: {
    what: 'Join four pairs that belong together.',
    grades: 'JK to grade 1 match numbers, words, big and small letters. Later there are sums and their answers, doubles, Roman numerals (2), decimals (5), percents (6) and powers (7), and pairs from other subjects.',
    data: `12 lists from other subjects, and pairs of numbers, words, letters, Roman numerals, fractions and powers. A question is a set of four pairs, so single pairs come back sooner than the numbers below suggest.`,
    fixed: 'the topic, the four pairs and their order',
  },
  word_search: {
    what: 'Find words hidden in a square of letters.',
    grades: 'The square grows from 6 to 10 letters a side, with three words to grade 2 and four after that. Words run across and down, from grade 3 also slanting, and from grade 6 backwards too.',
    data: `The same ${WORDS}; those that fit in the square.`,
    fixed: 'the words, where they are hidden and every other letter',
  },
  balance: {
    what: 'Put a weight on a scale so that both sides are level.',
    grades: 'To grade 2 one weight is missing from a sum, up to 10 in JK, 12 in SK, 20 in grade 1 and 100 in grade 2. From grade 3 several equal weights are needed, which is multiplying, and in grades 7 and 8 there are weights below zero.',
    data: MADE,
    fixed: 'the scale and the weights on the tray',
  },
  coding: {
    what: 'Lay out steps, turns and repeats that lead a robot past walls to its battery.',
    grades: 'The board grows from 4 to 7 squares a side. JK and SK only go straight, one turn comes in grade 1, two in grade 4 and three in grade 7. Repeats start in grade 2.',
    data: 'No list: the board, the walls and the way are laid out anew for every round.',
    fixed: 'the board, the walls, where the robot starts and looks, and the blocks to use. Any program that reaches the battery is right',
  },
  money: {
    what: 'Pay a price with coins and bills, or give the right change (Canadian money).',
    grades: 'JK and SK pay with nickels and dimes or whole dollars, and put in coins by name, such as 3 dimes. Grade 1 adds quarters, $5 bills and two kinds of coins at once. Grades 2 and 3 use all coins, and change starts in grade 3. From grade 4 there are bills, and grades 7 and 8 must use as few pieces as possible.',
    data: `Things from a shop that suit the price. ${MADE} For the youngest it is a list of 45 to 80 amounts and sets of coins, which all come before one comes back.`,
    fixed: 'the price, the thing, what the customer paid, and the coins and bills on offer. Any coins that make the amount are right',
  },
  symmetry: {
    what: 'Complete a pattern on the other side of a laser mirror.',
    grades: 'The board grows from 4 to 8 squares a side. The mirror stands upright at first, also lies flat from grade 2, slants from grade 4, and in grades 7 and 8 there can be two at once.',
    data: 'No list: the patterns are made for every round. On the small boards each comes once before one comes back.',
    fixed: 'the board, the mirror and the pattern. There is one right answer',
  },
  word_forge: {
    what: 'Hear a word and build it from letter tiles.',
    grades: 'JK and SK get only the letters of the word. After that there are one to three letters too many.',
    data: `The same lists as Spelling (${WORDS}), without words of more than 11 letters.`,
    fixed: 'the word, the extra letters and the order of the tiles',
  },
  rotation: {
    what: 'Turn and flip a pattern until it fits the lock.',
    grades: 'One flip is enough to grade 1. Turns come in grade 2, and from grade 4 two moves are always needed. Grades 7 and 8 have a bigger board.',
    data: 'No list: every pattern of a few squares on a board of 3 by 3, later 4 by 4, that looks different whichever way it is turned.',
    fixed: 'the pattern, the lock and the moves on offer. Any moves that end in the right place count',
  },
  map_grid: {
    what: 'Find a place on a map by its square or its coordinates.',
    grades: 'To grade 3 squares have names such as B3. Grades 4 and 5 use points from 0 to 5, and grades 6 to 8 also numbers below zero. JK and SK also look beside, above or below another square. From grade 1 the place often has to be worked out: steps from another place, and later a mirror, or halfway between two.',
    data: 'No list, but a map has only so many places: 16 in JK and 25 in SK and grade 1. Each can be asked for in several ways.',
    fixed: 'the place and how it is described',
  },
  cannon: {
    what: 'Choose the power, and later the angle, so that the shot lands in the hoop.',
    grades: 'JK to grade 2 count along a number line. From grade 3 there are angles and a wall to shoot over, from grade 6 wind, and in grades 7 and 8 coordinates.',
    data: 'No list: the hoop, the wall and the wind are placed anew, and each round is tried out first so that it can be done but isn’t too easy. In JK everything stays within 10 on the number line.',
    fixed: 'where everything stands, and the wind. A shot with the same settings always flies the same way',
  },
  potion: {
    what: 'Fill a flask with exactly the right amount.',
    grades: 'JK and SK fill to a line. Then come cups (1), quarters (2), millilitres (3), fractions (4), litres (5), ratios (6), percents (7) and different units at once (8).',
    data: 'A style of measuring for each grade, several sets of beakers, and a list of 30 brews. An amount has to fit the beakers, so there are fewer different questions than in most games.',
    fixed: 'the amount, the beakers and the name of the brew. Any way to reach the amount is right; some rounds limit the pours',
  },
  timing: {
    what: 'Send a car off at the moment that brings it through a green light.',
    grades: 'JK and SK count beats, to 10 and 15, and find the one before, after or between others, grades 1 and 2 count in steps, grade 3 reads a clock. From grade 4 two or three lights have to be green in turn, and from grade 6 the distance and speed are given instead of the time.',
    data: 'No list: lights, distances and speeds are made for every round, and only rounds with few right moments are kept.',
    fixed: 'the lights, when they turn green, and the speed. Every moment that works is right',
  },
  logic: {
    what: 'Use clues to put the performers on the right podiums.',
    grades: 'JK puts three in order of size, from either end, or follows who wins what. SK also gets “does not win”. There are three performers to grade 2, four to grade 5 and five after that, with new kinds of clues such as “left of” (1), “right beside” (3) and “not next to” (5).',
    data: '12 animals and 7 hats. A question is a set of clues; other animals in the same places are not counted as another one, although a child sees something new.',
    fixed: 'the performers, the clues and the one order that fits them all',
  },
  bolts: {
    what: 'Put bolts at the points the clues describe.',
    grades: 'JK and SK put a bolt beside or above a star. Grades 1 to 3 count steps from it. Grades 4 and 5 use coordinates, grade 6 also below zero, and grades 7 and 8 mirror and move points.',
    data: 'No list: the points are drawn anew for every round.',
    fixed: 'the board, the marks and the clues. There is one right answer',
  },
  sentences: {
    what: 'Choose the words that make a sentence right.',
    grades: `Each grade practises something of its own: ${Object.entries(sentences).map(([g, s]) => `${s.skill.replace(/\.$/, '').toLowerCase()} (${g.replace('G', '')})`).join(', ')}.`,
    data: `${total(Object.values(sentences).map((s) => s.sentences))} sentences, ${span(Object.values(sentences).map((s) => s.sentences))} for each grade.`,
    fixed: 'the sentence and the order of the words to choose from',
  },
  lab: {
    what: 'Try things out: sink or float, push and grip, switches and lamps, and levers.',
    grades: 'JK and SK sort what floats. Pushing over ice, wood or sand comes in grade 2, switches and lamps in grade 3, levers in grade 4, and moving the point a lever rests on in grade 7.',
    data: 'A list of things that float or sink, and five kinds of experiments whose weights, wires and lengths are made for every round.',
    fixed: 'the things, weights and wires. The experiment itself always comes out the same for the same settings',
  },
  tracing: {
    what: 'Trace lines and letters, printed first and in cursive later.',
    grades: 'JK follows lines and all 26 capital letters. SK writes all capital and small letters and the numbers 0 to 9. Grades 1 and 2 trace letters and short words, with cursive from grade 2. Grades 6 to 8 write two words.',
    data: `20 lines, the alphabet in capital and small letters, 10 digits, and the short words out of the ${total(Object.values(words))} of Spelling.`,
    fixed: 'the letters or words. How the child draws them is kept for the replay',
  },
  data_bars: {
    what: 'Read a table and move the bars of a chart to match it.',
    grades: 'JK has two bars and SK three. The numbers grow to 50 in grade 4 and 100 in grade 5. From grade 5 the last bar has to give a certain mean, and in grades 7 and 8 also a median.',
    data: `14 topics with 5 things each. ${MADE}`,
    fixed: 'the topic, the things and their numbers. There is one right height for each bar',
  },
  food_chain: {
    what: 'Put living things in the order in which one is eaten by the next.',
    grades: 'Chains have two links in JK and SK, three to grade 3, four in grades 4 and 5, and five from grade 6, where the names of the roles are shown. Up to two living things that don’t belong are mixed in.',
    data: `${total(Object.values(chains))} food chains in ${Object.keys(chains).length} habitats: ${Object.entries(chains).map(([k, l]) => `${k} (${l.length})`).join(', ')}. Only the longest are left for the higher grades.`,
    fixed: 'the habitat, the chain, what doesn’t belong and the order of the tiles',
  },
  circuit: {
    what: 'Turn tiles until the wire makes one loop from the battery through the lamp.',
    grades: 'The board grows from 3 to 6 tiles a side. From grade 3 there are wires that lead nowhere, and from grade 6 two lamps.',
    data: 'No list: the loop is laid out anew for every round.',
    fixed: 'the loop, the lamps and how each tile lies at the start. Any closed loop through the lamps is right',
  },
  tangram: {
    what: 'Turn and place pieces until they fill the shape.',
    grades: 'JK starts with few pieces. More are added to grade 4, and from grade 5 it is the classic set of seven.',
    data: 'Sets of pieces to grade 4, then the full set. The shapes are put together anew for every round.',
    fixed: 'the pieces and the shape. Any way to fill it without gaps is right',
  },
  spot_difference: {
    what: 'Find everything that isn’t the same in two pictures. Each difference is named when it is found, and wrong taps cost hearts.',
    grades: 'JK and SK look for three big differences, such as a missing cat or another colour. The pictures get fuller and the differences smaller up to eight in grade 8: one petal more, a turned clock hand, something that faces the other way, or has moved a little. Signs show what the grade learns, from single digits to decimals (5), fractions (6), numbers below zero (7) and powers (8). From grade 6 the second picture is a mirror image, and in grade 8 it is upside down or turned halfway round.',
    data: '6 scenes, 38 things to put in them and 9 kinds of differences. The pictures are drawn anew for every round.',
    fixed: 'both pictures, the differences, and how the second picture is turned',
  },
  make_way: {
    what: 'Slide cars and trucks out of the way until the fire truck, or another one in a hurry, can drive out.',
    grades: 'Two moves are enough in JK, on a road of 5 by 5 squares with three others on it. The road grows to 6 by 6 in grade 2, and the fewest moves go from 4 there to 8 in grade 4 and about 10 to 18 in grades 7 and 8, so the child has to plan ahead.',
    data: 'No list: the road is filled anew for every round, and the computer works out the shortest way to be sure that there is one.',
    fixed: 'the road and everything on it. Any way out is right, however many moves it takes; the fewest are shown as “Best”',
  },
  animal_sort: {
    what: 'Move animals from tube to tube until each kind has one of its own. Only those on top can move, onto their own kind or into an empty tube.',
    grades: 'JK and SK sort three kinds, three and then four of each. There are four kinds to grade 3, five in grades 4 and 5, six in grades 6 and 7 and seven in grade 8. From grade 3 several mixes are tried and the one is taken in which it is easiest to get stuck without a plan.',
    data: '10 animals. The tubes are mixed anew for every round, and only mixes that can be sorted are used.',
    fixed: 'the animals and how the tubes are filled. Any way to sort them is right, and moves can be undone',
  },
};

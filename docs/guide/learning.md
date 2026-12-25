# Games and earning

Children can earn screen time by solving learning games, or play free-time games as part of their screen time. All games run on the device without internet.

![A learning game on a tablet](images/app-earning.webp)

To let a child earn: set their **grade** ([Children](children.md)), make or choose an [earning profile](#earning), and link it to a window of a [schedule](schedules.md#windows) with *Can earn time with questions*.

## Games

**Learning › Games** lists the 29 [built-in games](built-in-games.md) and your own.

![The list of games](images/games.webp)

Open a game to change its name, colour and note, and:

- **Free skips:** skipping this game never uses up a skip. It is on from the start for games that depend on hearing a word well.
- **Game settings**, if the game has any.
- **Versions:** which version devices get ([Versions](custom-games.md#versions)).

## Try a game

**Try** opens a game in the browser as a child would see it. **Reset** starts the same puzzle over, and **New seed** makes another one.

![Trying a game](images/try-game.webp)

- Choose the **grade**. **New seed** makes another puzzle; the same seed, grade and settings always give the same one.
- **Pause** and **Mute** do what the app does when the child leaves or mutes it.
- Nothing you play here is recorded or earns time.

## Game groups

A set of games to link at once, in an earning profile or on a child's free-time list. **Add all** and **Remove all** fill or empty it, and **Add education** adds every game that isn't an arcade game. **Add new education games automatically** and **Add new arcade games automatically** put every game of that kind that is uploaded or comes with an update into the group.

## Earning

An earning profile says what a right answer is worth.

![An earning profile](images/earning.webp)

| Setting | Meaning | Starts as |
| --- | --- | --- |
| Seconds earned per correct answer | For a right answer at the first try. A right second try earns half, later ones nothing | 60 |
| Most minutes per window | After this nothing more can be earned until the next window | 30 |
| Skips, and skip window | How many puzzles may be passed over in that time | 3 in 60 minutes |
| Shortest answer | A faster answer earns nothing | 3 seconds |
| Time multiplier | Makes everything worth more or less, such as double on weekends | 100 % |
| Earned time can be banked | On: unused time stays in the [bank](time-and-bank.md#the-bank). Off: it is lost with the window | On |
| Free-time games can also earn time | Lets games without a learning goal pay out | Off |

The time spent on games isn't charged. A profile is linked to a schedule window; the child's own profile (**Rules** tab of the child) replaces it everywhere.

## Question mix

Which games come up. Leave it empty for every learning game that comes with the server, or link game groups and single games with **Link**. Each of them can set:

- **Weight** 1 to 10: how often it comes up compared with the others.
- **Level** -2 to +2: easier or harder than the child's grade, for a child who is ahead in math but not in spelling.
- **Time** ×0.25 to ×10: what a right answer is worth, on top of the profile's own time multiplier. Use it to make a hard or unpopular game pay more.

A game can be linked in several ways at once. Then this decides, for each of the three on its own:

1. What is set on the game itself, under **Single games**.
2. Otherwise the **game groups**, from top to bottom. Drag them or use the arrows to change the order.
3. Otherwise the usual value: weight 1, the child's own level, time ×1.

![Game groups above single games](images/earning-mix.webp)

"Not set" passes a value on to the next in line. For example, *Reading* sets Time ×2 and *Hard games* below it sets Level +1 and Time ×3. A game in both plays one level up and pays double.

The **Preview** tab lists every game with the values that apply, where each comes from, what a right answer earns and how often the game comes up. It follows your changes before you save them. Pick a grade to see which games suit it.

![The preview of a question mix](images/earning-preview.webp)

Two settings above the list keep it varied:

| Setting | Meaning | Starts as |
| --- | --- | --- |
| Less likely each time | Every time a game comes up in a window it gets this much less likely: 10 % after one time, 20 % after two. It never drops below a tenth of its weight. 0 turns this off | 10 % |
| Back to normal after | A game that didn't come up for this many questions is as likely as before. So is every game when the next window starts | 15 questions |

There is always something to play: if nothing in the mix runs on a device, it offers Arithmetic.

## Children who click through

A child who only clicks to get to the next question earns nothing by it. After 10 quick answers in a row (under 5 seconds each on average, at least 65 % of them wrong) the time they earned is taken back, earning ends for that window, the child is told why and you get a message. Slow, honest mistakes before that are not touched.

The rounds stay in [Reports › Learning](reports.md#learning), marked **Revoked**, and can be replayed.

![Earning was stopped](images/app-revoked.webp)

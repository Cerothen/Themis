# Custom games

You can add your own games under **Learning › Custom games**. A game is a web page in an archive. It runs offline on the child's device and in the web app.

![Custom games](images/custom-games.webp)

## With an AI assistant

1. In the web app, open **Learning › Custom games** and press **Game Specification**. That saves one file, `game-packages-3.0.md` ([the same as here](../spec/game-packages.md)).
2. Give the file to Claude, Gemini, Grok or another assistant and say what you want, for example: *"Follow the attached specification and make a game for grade 2 about telling time on an analog clock. Give me the .zip."*
3. Upload what you get under **Learning › Custom games**, decide what the game may do, and press **Try**. If something is wrong, tell the assistant what you saw and ask for a higher version.

An assistant that can't make files gives you the text of `manifest.json` and `index.html`. Save both in one folder and compress them.

## By hand

The [specification](../spec/game-packages.md) has everything, with a complete small game to start from. [A larger example](https://github.com/Cerothen/themis/tree/dev/docs/examples/custom-game) is in the source code.

## Uploading

- `.zip`, `.tar`, `.tar.gz`, `.tar.zst`, `.tar.xz` and `.tar.bz2` all work, up to 20 MB.
- Raise `version` in `manifest.json` for every change. The same version with other content is refused.
- Games made for specification 1.x and 2.0 still work.

The upload becomes the active version at once. Problems with the file are listed with what to change.

## Permissions

A game only has its own page: no internet, no camera, nothing about the child beyond the grade and the language. If it wants more, its manifest says so, and you decide for each point: named internet addresses, reading aloud, listening, vibration, keeping the screen on, brightness, flashlight, camera, microphone and location.

- Until you allow something, the game runs without it.
- A new version that asks for more has to wait for you again. **Needs** in the list shows *Waiting for you*.
- Each permission can be changed at any time.

## Picture

Children pick a free-time game by its picture. The built-in games have one, and your own games can bring one in their package. To see or replace it, open any game under **Learning › Games** or **Learning › Custom games**, go to its **General** tab and upload a PNG, JPEG or WebP. It counts at once, without **Save**. The middle of it is kept, 4 wide by 3 high. Your picture stays when a new version of the game is uploaded, until you go back to the game's own.

## Versions

Every upload is kept. The **Versions** tab of a game shows them all, with the one devices get marked **Active**.

- **Make active** goes back to an earlier version, or forward again.
- **Download** saves the package, to change it.
- Deleting a version warns you when rounds in the learning report were played with it: a replay then uses the active version, which may ask something else.

### Change a built-in game

Download it from its **Versions** tab, change it, raise the version in `manifest.json`, and upload it under **Custom games**. It replaces the original on every device. A server update brings new versions of built-in games but never replaces one you uploaded; to go back, make the built-in version active.

## Learning or free time

- A `LEARNING` game earns time. Add it to an earning profile (**Learning › Earning**).
- An `ARCADE` game doesn't, unless a profile says free-time games may. Put it on a child's free-time list; playing it uses screen time.
- The app decides what a round earns. The game only says whether it was right.

## Old devices

A game can say in its manifest which JavaScript version it needs (`ecmaVersion`). A device whose Android System WebView is older doesn't offer it; the device's **Status** tab names those games. Updating Android System WebView in Google Play usually solves it. The built-in games run everywhere, and a child who may earn time always gets at least Arithmetic.

When a game crashes, hangs or doesn't start, skipping it is free, and **Reports › Learning** shows the round as *Game crashed*.

## Testing

- **Try** in the web app has any grade and seed, the game's settings, pause, mute and **Reset**, which starts the same round over.
- On a debug build of the Android app, **Game lab** starts it on the device. It is on the main screen only while the rules are paused there. On every build the admin menu's **App log** shows each download, blocked request, console message and error.

# Making a game

A game is a web page in an archive. It runs offline on the child's device and in the web app.

## With an AI assistant

1. In the web app, open **Learning › Custom games** and press **Specification for making games**. That saves one file, `game-packages-3.0.md` ([the same as here](../spec/game-packages.md)).
2. Give the file to Claude, Gemini, Grok or another assistant and say what you want, for example: *"Follow the attached specification and make a game for grade 2 about telling time on an analog clock. Give me the .zip."*
3. Upload what you get under **Learning › Custom games**, decide what the game may do, and press **Try**. If something is wrong, tell the assistant what you saw and ask for a higher version.

An assistant that can't make files gives you the text of `manifest.json` and `index.html`. Save both in one folder and compress them.

## By hand

The [specification](../spec/game-packages.md) has everything, with a complete small game to start from. [examples/custom-game](../examples/custom-game/) is a larger one.

## Uploading

- `.zip`, `.tar`, `.tar.gz`, `.tar.zst`, `.tar.xz` and `.tar.bz2` all work, up to 20 MB.
- Raise `version` in `manifest.json` for every change. The same version with other content is refused.
- Games made for specification 1.x and 2.0 still work.

## Learning or free time

- A `LEARNING` game earns time. Add it to an earning profile (**Learning › Earning**).
- An `ARCADE` game doesn't, unless a profile says free-time games may. Put it on a child's free-time list; playing it uses screen time.
- The app decides what a round earns. The game only says whether it was right.

## Old devices

A game can say in its manifest which JavaScript version it needs (`ecmaVersion`). A device whose Android System WebView is older doesn't offer it; the device's **Status** tab names those games. Updating Android System WebView in Google Play usually solves it. The built-in games run everywhere, and a child who may earn time always gets at least Arithmetic.

When a game crashes, hangs or doesn't start, skipping it is free, and **Reports › Learning** shows the round as *Game crashed*.

## Testing

- **Try** in the web app has any grade and seed, the game's settings, pause and mute.
- On a debug build, **Game lab** starts it on the device, and the admin menu's **Debug log** shows each download, blocked request, console message and error.

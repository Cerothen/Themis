# Writing a game

A game is a web page in a package. It runs offline on the child's device and in the web app. [Game packages 3.0](../spec/game-packages.md) is the full contract; this page gets you started. Packages for 1.x and 2.0 still work.

## The smallest game

`manifest.json`:

```json
{ "specVersion": "3.0", "id": "my-game", "name": "My game", "version": "1.0.0", "kind": "LEARNING", "supportedGrades": ["G1", "G2"] }
```

`index.html`:

```html
<!doctype html>
<meta name="viewport" content="width=device-width">
<p id="task"></p>
<button id="yes">Yes</button> <button id="no">No</button>
<script>
  window.MDM = {
    init(config) {
      const n = Number(BigInt(config.seed) % 100n);
      document.getElementById('task').textContent = `Is ${n} even?`;
      const answer = (yes) => MDMBridge.submitAnswer(yes === (n % 2 === 0),
        { prompt: `Is ${n} even?`, answer: n % 2 ? 'No' : 'Yes', given: yes ? 'Yes' : 'No' });
      document.getElementById('yes').onclick = () => answer(true);
      document.getElementById('no').onclick = () => answer(false);
      MDMBridge.onReady();
    }
  };
</script>
```

Pack and upload it under **Learning › Custom games**, then press **Try**:

```sh
tar -cf my-game.tar manifest.json index.html
```

A larger example that uses every part is in [examples/custom-game](../examples/custom-game/).

## Learning or free time

- A `LEARNING` game earns time. Add it to an earning profile (Learning › Earning).
- An `ARCADE` game doesn't, unless a profile says free-time games may. Put it on a child's free-time list; playing it uses screen time.

## What to get right

- **The seed decides the puzzle.** Use `config.seed` and `config.grade`, never `Math.random()` or the date. Then a parent can replay a round and see what the child saw. Say so with `"replay": "EXACT"`.
- **Fill in the result.** `prompt`, `answer` and `given` appear in Reports › Learning. Whatever you pass comes back as `config.replayState` in a replay, where `config.replayMode` is `true`: show what the child did.
- **Fit the screen.** Phones, tablets, both ways up. Don't scroll.
- **Ask only for what you need.** Everything a web page can do offline just works, storage included. The internet, camera, microphone, location, voice, flashlight and so on need a line under `permissions`, with the reason a parent will read. Until they agree, calls are refused, so have an answer for that.
- **The reward isn't yours to give.** Say whether the round was right; the app decides what it earns.

## Testing

- **Try** in the web app has any grade and seed, the game's settings, pause and mute.
- On a debug build, **Game lab** starts it on the device, and the admin menu's **Debug log** shows each download, blocked request, console message and error.

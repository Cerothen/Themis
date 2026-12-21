# Example custom game

`hop/` is a small learning game package ("Number Line Hop") for spec 2.0. See [Writing a custom game](../../guide/custom-games.md). It uses every part of the contract:

- Seeded puzzles.
- A graded result with telemetry.
- Saved state.
- Pause, resume and destroy.
- Reduced motion and high contrast.
- Safe-area insets.
- Haptics.
- An error trap.

Use it to try the custom game pipeline end to end:

```sh
cd docs/examples/custom-game
tar -cf number-line-hop.tar hop
```

Upload `number-line-hop.tar` in the web app under Learning › Custom games. Press **Try** to play it in the sandboxed viewer, then add it to an earning profile (Learning › Earning). Their tablets download it at the next sync. Opening `hop/index.html` straight in a browser also works: it starts with a sample seed.

# Example custom game

`hop/` is a small custom game package ("Number Line Hop") that follows [the package spec](../../spec/custom-games-source.md) (Part 2). Use it to try the custom game pipeline end to end:

```sh
cd docs/examples/custom-game
tar -cf number-line-hop.tar hop
```

Upload `number-line-hop.tar` in the web app under Children › Custom games, press **Try** to play it in the sandboxed viewer, then give it a weight for a child. Their tablets download it at the next sync. Opening `hop/index.html` straight in a browser also works: it starts with a sample seed.

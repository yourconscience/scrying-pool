# Match notes

Back to the [README](../README.md).

`notes.html` ([on the live site](https://yourconscience.github.io/scrying-pool/notes.html), and in `scry web`) turns a match's spectator chat into notes split by game. Each game shows its result, kingdom, landscapes and empty piles from DomBot, then that game's chat, with the players' lines in bold. **Load demo match** shows a real six-game match.

1. **Match chat:** after the match, select the whole chat box on dominion.games, copy it, and paste it. Lines like `Match: Alice 1, Bob 0` mark the end of each game.
2. **Game results (optional):** DM DomBot on Discord with `!match Alice, Bob`, copy its reply and paste it into the second box. DomBot's `!match` only covers the last day or two. Without it you get the chat split by game with winners and running score.

Each game's kingdom is shown as piles sorted by cost, then landscapes, framed in their card-type colours. Click a card to open its page on the [Dominion Strategy wiki](https://wiki.dominionstrategy.com).

The live page is a browser-only copy: the formatter compiled to WebAssembly plus one HTML page, built with the rest of the hosted site by `go run ./tools/buildsite`.

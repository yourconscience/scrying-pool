# Chrome Web Store listing

What to paste into the [developer dashboard](https://chrome.google.com/webstore/devconsole). The package is `dist/scrying-pool.zip` from `go run ./tools/buildextension`, the same file a release has.

## Store listing

- **Name and summary:** taken from the manifest.
- **Category:** Games. **Language:** English.
- **Description:**

> Finish a game on dominion.games, press the button and see where it was won or lost.
>
> Scrying Pool saves each game you finish and reviews it:
> - how the lead moved turn by turn, and the turn that moved it most
> - what went well and what went badly, against your opponent and your own usual
> - how close the game was to ending, and how many points each of you needed
> - every turn replayed: the score, the money, where every card was
> - your record with every card, opening and kind of kingdom
>
> Games you played before can be loaded from dominion.games too.
>
> Your games stay in your browser. There is no account and no server. dominion.games has to be set to English.
>
> Scrying Pool is a fan project. It isn't made or endorsed by Shuffle iT or Rio Grande Games. Open source: https://github.com/yourconscience/scrying-pool

## Privacy

- **Single purpose:** Reviews the Dominion Online games you finished on dominion.games.
- **storage:** Keeps how many games are new, for the number on the toolbar button, and which version of the dominion.games tables it has.
- **unlimitedStorage:** Keeps your saved games. Hundreds of games with their logs pass the normal limit.
- **Host permission https://dominion.games/\*:** Reads the log and the score of a finished game from the page, and replays older games there when you ask for them.
- **Optional host permission http://127.0.0.1:18765/\*:** Sends each finished game to the scry app on the same computer. Off until the user turns it on.
- **Remote code:** No. Everything that runs, the WebAssembly included, is in the package.
- **Data collected:** Website content (game logs, with the players' names). Certify all three statements: it isn't sold, isn't used for anything else, isn't used for credit.
- **Privacy policy:** https://github.com/yourconscience/scrying-pool/blob/main/docs/privacy.md

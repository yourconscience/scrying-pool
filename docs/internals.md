# How it works

For developers: the modules, how logs are read, how the statistics are made, the CLI and where data lives. Back to the [README](../README.md); the plan and the log of decisions are in [SPEC.md](../SPEC.md).

## Layout

Everything the app needs lives in `scry/`; `go install github.com/yourconscience/scrying-pool/scry@latest` builds it.

- `scry/`: the `scry` command and its web server. Two parts are also built to WebAssembly: the match-notes formatter for the hosted notes page (`wasm.go`), and the whole API for the extension (`engine.go`, with the build tag `engine`).
- `scry/internal/cartographer/`: reads dominion.games logs and replays games.
- `scry/internal/advisor/`: per-game features and profile statistics.
- `scry/web/`: the pages, styles and scripts, for `scry web` and the extension.
- `extension/`: the rest of the browser extension. See [The extension](#the-extension).
- `scry/cards/`, `scry/sample/`: the card table and the demo match, embedded too. `scry/testdata/logs/`: 10 games for the tests.
- `tools/buildextension/`: builds the extension into `dist/extension` and `dist/scrying-pool.zip`. `tools/buildsite/`: builds the hosted site: the Games and Stats pages from `site-data/` and the Match notes page. `tools/carddb/`: regenerates the card table.
- `site-data/`: the profiles published on the live page.

## Modules

| Module | Where | What it does |
|---|---|---|
| **Capture** | `scry/web/capture.js` | In your logged-in dominion.games tab, loads a finished game by number (**My Table** > **Load Old Game** > **Load from End**), seats a bot in the other seat, and copies the log and the score screen. |
| **Cartographer** | `scry/internal/cartographer/` | Reads every log line with the client's own templates and replays the game: each player's deck, zones and tokens after every turn, the Supply piles, the trash and the VP. Checked against score screens and DomBot's final scores. |
| **Analysis page** | `scry/web/analyze.*`, `scry/analyze.go` | `scry web` shows a saved game: VP, $ and deck-size charts, a turn slider, each turn's log with cards marked by type, every player's zones after the turn, the Supply and the final decks. |
| **Advisor** | `scry/internal/advisor/`, `scry/web/insights.*` | `scry web`'s **Stats** page: for any player with 20+ saved games, what moves their win rate (kingdom roles, openings, endings; going first is in the summary), form over the last 30 games, $ per turn, first Province, endings, openings and kingdom cards (with their art), with 80% ranges and a few plain-language takeaways; a second player can be shown next to them. `scry features` writes the per-game table as CSV, `scry db` an SQLite database, `scry site` a static copy of the page. |
| **Games** | `scry/games.go`, `scry/web/index.html`, `scry/web/games.*`, `extension/` | The start page: every saved game by day and match, with the review of each. `scry games` writes the same report on your N latest games, a player's or the games you name. The extension saves each game as it ends. See [Match reports](match-report.md). |
| **League** | `scry/league.go` | `scry league`: a division's DomBot `!match` replies as one table, each player's saved games read through the match report. See [League review](league.md). |
| **Match notes** | `scry/web/notes.html`, `scry/notes.go` | Turns a match's spectator chat into readable notes split by game, with each game's kingdom and result from [DomBot](http://dominionleague.org/player-guide). |

## The extension

`go run ./tools/buildextension` builds it; load `dist/extension` in `chrome://extensions` with **Load unpacked**. A tag `vX.Y.Z` that matches the manifest's version publishes `scrying-pool.zip` as a release.

It's the same app with no server: the pages of `scry/web` ask `/api/...` as they do of `scry web`, and scry itself, compiled to WebAssembly, answers inside the browser.

- **On dominion.games:** `page.js` reads each finished game and the client's tables from the page. `capture.js`, the script `scry` also uses, replays old games when you ask for them. `relay.js` carries messages between the two and the extension.
- **`background.js`** keeps finished games in the `inbox` of the extension's IndexedDB database (`store.js`) until the engine takes them, and answers `/card-image/...` with the card's picture, from the browser's cache after the first time.
- **`engine.js`** is a shared worker, one for all open pages: it runs `engine.wasm` on a file system kept in the same database (`fs.js`), so the Go code reads and writes the games folder as it does on a disk. The worker can't reach the browser's tabs, so when a run needs the dominion.games tab, the page that asked last passes the call on (`bridge.js`, `scry/tab.go`).
- **What reading costs:** 871 games took 23 seconds the first time (2026-12-25, M4). The engine keeps each game's digest (`advisor.Digest`), so after that the list opens in under 0.1 s and a new game costs about 25 ms.

## Cartographer: how logs are read

- **Lines.** Each log line is matched against the client's own templates (244 of them, e.g. `BUY_AND_GAIN` "Argument0 buys and gains Argument1."), most specific first. Card lists are read with the client's singular, plural and "a/an" forms.
- **Ownership.** Every change of ownership is replayed: gains, trashes, returns to the Supply or the Box, Masquerade passes, Traveller exchanges, Inheritance. The log doesn't say where some cards come from, so the line that caused an event decides:
  - exiling or trashing a card from the Supply (Invest, Transport, Way of the Camel, Gladiator...);
  - cards that come back right after being trashed (Fortress, Lich, a Trail played from the trash);
  - Loot hidden from your seat but revealed just before (Pickaxe).
- **Per turn.** `Turns()` gives coins, buys, gains, trashes, Actions played, cards drawn and shuffles for each turn. It also gives every player's deck and counters after the turn: Coffers, Villagers, Favors, debt, VP tokens.
- **Zones.** Each turn also says where every card is after its Clean-up: hand (the next hand), draw pile, discard pile, in play, set aside, the Tavern, Island and Native Village mats, Exile.
  - Where the log doesn't say where a card comes from, the template and the card that caused the line decide. Mine gains to the hand, Supplies gains onto the deck, a Horse returns itself rather than the Horse it drew, Wandering Minstrel topdecks what it revealed.
  - Durations stay in play until their last effect. A Throne Room stays as long as the Duration it played twice. "The next time" cards (Secluded Shrine, Cutthroat, Search, Flagship) stay until they fire. Gear, Haven and the like leave at once if they set nothing aside.
  - Cards the log doesn't name, such as an opponent's "draws 5 cards", are counted per zone as unnamed, and the turn lists what they can be. Known cards on top of a deck (topdecks) and at its bottom (Shadow cards) are tracked, so a hidden draw of a known top card is named.
  - The log hides some of your own moves: Scheme's and Merchant Camp's "topdecks a card" in Clean-up. These are guessed from the cards in play.
- **Supply.** `Supply()` gives each pile's starting size and what's left, plus the trash. Sizes follow the setup rules: split and rotating piles, Knights, Castles, Ruins, and piles outside the Supply. Every gain, return, Supply trash and exile changes them.
- **VP.** `Client.Score()` scores each player from their deck, VP tokens and Misery. That includes the cards whose worth depends on the deck: Gardens, Duke, Fairgrounds, Feodum, Vineyard, the Castles, Pasture, Marchland, Territory, Demesne, Distant Lands on the Tavern mat. It also covers the landmarks that score at the end, and Plateau Shepherds.
- **Current cards only.** The rules cover the cards on dominion.games today. Cards the second editions removed (Silk Road, Great Hall, Sea Hag, the Prizes...) appear in none of the saved and test games.

Not covered yet: cards played from other players' decks. Possession turns follow a guessed log format, since no saved game has one: the possessed player's trashed cards wait set aside until the next turn begins.

### What the saved games showed

- **The corpus.** DomBot's `!prior` lists 462 rated games of gamrevinu in 2026. On 2026-10-11, 242 are saved, the server can't load 18, 6 are AFK games, 3 failed during capture and 193 (2026-03-01 to 2026-09-30) were never tried. `manifest-2026.json` in the games folder lists every game with its status.
- **Seats.** In 119 of the 242 saved games the first seat was the opponent's, so the log's "gamrevinu" is the opponent there and your own draws are hidden unless the game was also loaded from the second seat ([capture](capture.md)). `SeatNames` maps the names back.
- **Checks.** `scry check` compares saved logs with their score screens. Every line must be read, and each player's last turn and final deck must match. On 2026-10-14 all 265 saved games and all test logs passed, after two fixes: a Lich discarding itself from the trash with its name after the line (`DISCARD_WITH`) stayed in the deck, and a line with an empty argument ("g fails to take a Turn (from ).", after a Lich) couldn't be read.
- **Final scores.** On 2026-10-14 computed VP equal the final scores in 216 of 265 games. (DomBot's minus sign arrives as "?": "R4D4: ?5" is -5.) Allies such as Plateau Shepherds are now scored from the score file's `# landscapes:` line, since the score screen shows them without a count; that fixed 184162961 and one player of 184149206, which earlier looked as if the game went on past the decisions the server keeps. The other 49:
  - **The game's last decision is missing (48 games).** A loaded game stops before it, so no replay can contain it. Usually it was the buy that ended the game: 6 VP short for a final Province, 3 for a Duchy, 1 for an Estate, more when Groundskeeper or Marchland add to it. In the 15 games whose score file says whose decision it was, the player who's short is always that one (184163893 included: the bot's seat, which bought a Gold instead). The 32 older games don't say, but each has one player short by such an amount. In 184685959 the last decision took VP from the other player (Wall, and probably an attack).
  - **8 VP more than the final score (1 game, 184308261).** Not explained yet.
- **Rules.** The scoring rules agree with pydominion's for every card it scores at the end (Gardens, Duke, Fairgrounds, Feodum, Vineyard, the castles, Territory, Pasture, Distant Lands, Plateau Shepherds, the landmarks, Miserable). pydominion has no Marchland or Demesne.
- **Zones.** On those games plus the test logs (137,923 log lines):
  - every player's zones always hold exactly the cards they own;
  - 270 moves didn't find the card where the replay expected it, 116 of them for seats whose cards the log names in full;
  - after a turn, the hand equals the Clean-up draw in 3,638 of 3,641 checked turns.
- **Supply.** At the end of game 184518886 every pile matches the client's piles.

### Tests

`go test ./...` checks that:

- every test log (and with `SCRY_GAMES`, every saved game) passes `scry check`'s rules;
- the turn-by-turn replay ends at the final decks, and no balance ever goes negative;
- every player's zones add up to their deck after every turn, the next hand is the Clean-up draw, and cards out of place stay rare;
- Supply piles and final VP match the client and DomBot for 184518886;
- every template is reachable, and every card reads in every form.

The 10 test games cover the expansions and the cards the tests check. Set `SCRY_GAMES` to a folder of saved games, such as `<user config>/scrying-pool/games`, to run the replay tests on those too.

## Advisor: what your games say

`scry/internal/advisor/` reads every saved game and describes the ones you played (the account that loaded most games, or `-me NAME`).

- **What cards do** comes from the logs, not card text: every "plays X" line is followed by the lines one level under it (+Actions, +Buys, cards drawn, +$, trashing, Curses given). `scry features -profiles` prints these averages. A card played twice without a second "plays" line (Royal Galley) counts as two plays. On the test logs Market Square measures +1 Card +1 Action +1 Buy and Horse +2 Cards +1 Action.
- **Kingdom roles** come from those profiles, with coarse rules per play: a village gives +2 Actions or more, draw draws 2 cards or more, +Buy gives a Buy on most plays, a trasher trashes a card or more, a curser gives Curses on a third of plays or more, plus Attacks by type. A card needs 5 plays to count.
- **Each game** gets: the result (who won, as the server listed it on a profile; without that, the row's final scores from DomBot `!prior` or the profile), whether the replay's VP match them, who went first, the ending, the kingdom and its roles, which kingdom cards you took, your opening split (how the 7 starting Coppers fell between turns 1 and 2, in turn order: 5/2, 4/3, 3/4 or 2/5, from the Coppers drawn for turn 2, or from the $ played when the log comes from the other player's side and both turns played all 7; other when the start has an Heirloom or Baker's Coffers), the turns of your first Gold and first Province, and your $ on each turn.
- **Endings** follow markus's rule for logs that miss the last decision: at most one Province or Colony left is a Province ending, at most one card from three empty Supply piles is a three-pile ending, anything else a resignation. When the server listed the game, the score file says who resigned (`# resigned:`) and who won (`# winner:`, both players after a tie), and that comes first: the one who resigned can have more points, and the Supply can look finished.
- **Win rates** count ties as half, with 80% Wilson ranges (a difference counts as clear when its 80% range leaves out zero; about 1 in 5 differences that are only chance passes that). Kingdom cards seen in at least 8 games (fewer when the page's filters keep fewer games) are ranked by a win rate pulled toward your overall rate, as if 10 average games were added.

Every game is described from both players' sides, so any player with enough saved games has a profile. The Stats page counts every number again in the browser from the games its filters keep (period, seat, stronger or weaker opponent, and whatever card, ending, opening or kingdom role was clicked); its zoomable charts are [ECharts](https://echarts.apache.org) 6.1.0 from jsDelivr, pinned with an integrity hash. Its Openings view rates what each game opened with against the kingdom card the community's [Dominion Card Glicko](https://docs.google.com/spreadsheets/d/e/2PACX-1vTkdmqYioc1WZb-RlsCH7qNIe75VAWasuhu_8OWiwnhmCj3TKJXczm6j8vxgYiRYdZIE9zlSBnwxWC9/pubhtml) rates highest among those the larger turn could afford. The ratings are a snapshot in `scry/cards/glicko.json` (each card's rating and cost group only), refreshed with `go run ./tools/glicko`; they rate cards in general, not as openers.

- `scry db` builds `<user config>/scrying-pool/scrying-pool.db` (SQLite) from the saved files: `games`, `player_games` (one row per player per game), `cards` (the profiles) and a `player_summary` view. Lists are JSON text, so `json_each` unpacks them; `db.go` has an example query.
- `scry site -players "a,b"` writes `site/my-games/`: the page plus one JSON file per profile, for any static host, and `data/recent.json` for the Games page (the first player's 25 latest games, with opponents' names and levels; kingdoms and $ per turn are left out). Profiles carry the rates and each game's own record for the page's filters, without opponents' names, game ids or the time of day (`siteGames` in `site.go`). Card images link to KingdomCreator's copies on GitHub at a fixed commit (`kingdomCreatorImages` in `site.go`). The live site is `go run ./tools/buildsite`: this page with the profiles in `site-data/`, plus the Match notes page.
- **Win chances** come from both players' rating levels, which the profile lists for each game and the score file keeps (`# levels:`). A player's level is the same for all of a day's games (55.79 on 2026-10-13, 55.82 on 2026-10-14), so it's the rating the day started with, as DomBot's expected score uses. A dominion.games level is 50 + 7.5 × (μ − 2φ): DomBot's `!results` showed 55.82 for μ 1.05 and φ 0.137 on 2026-10-14. With similar φ, the level difference over 7.5 is the μ difference, and the chance is 1 / (1 + e^−Δμ), the model markus's statistics used. It's an estimate, since φ differs between players.


On 2026-10-12, over 243 games of gamrevinu, the page showed 52% wins overall, 59% going first against 45% second, and 57% with a village in the kingdom against 44% without. With these sample sizes the ranges overlap a lot; treat single numbers as leads, not findings.

## CLI

```bash
scry web                                              # Games, Stats, Scout, Turn by turn, Match notes
scry client save [FILE]                               # store client tables from a file (the extension does it for you)
scry import [-dir DIR] [-min-turns 3] batch.jsonl     # save captured games and check each one
scry check [-prior prior.json] [DIR or LOGS]          # check saved games against score screens (and final scores)
scry review [-json] game.log                          # final decks, VP and a turn table (JSON: every turn's state)
scry review -until NAME:17 game.log                   # the same up to the end of that turn, with the position then (see analysis.md)
scry features [-me NAME] [-profiles] > games.csv      # one row per saved game (or what each card does per play)
scry db                                               # SQLite database of the saved games
scry site -players "gamrevinu"                        # the Games and Stats pages as a static site in site/my-games
scry format -dombot reply.txt chat.txt > notes.md     # match notes with a pasted DomBot reply
scry cards sync                                       # download all card art thumbnails (about 11 MB)
```

## Data

- **Client tables** (log templates, card names and types) come from your own dominion.games client through the extension and stay in `<user config>/scrying-pool/client`. `SCRY_CLIENT` points to another file.
- **Saved games** live in `<user config>/scrying-pool/games`: `<id>.log`, `<id>.score.txt` (with the row, the original players and the loaded decision) and, when the bot played on, `<id>.bot.log`.
- **Card facts:** `scry/cards/cards.json` lists 819 cards with names, types, costs and sets. It comes from [dominiontabs](https://github.com/sumpfork/dominiontabs) (MIT); regenerate it with `go run ./tools/carddb`. Card text isn't included.
- **Card images** (full card faces) are the English images from [KingdomCreator](https://github.com/blakevanlan/KingdomCreator) (`docs/img/cards`, 1,010 files). The repo has only the list of the files (`scry/cards/images.txt`). `scry web` downloads a card the first time a page shows it and keeps it in your user cache folder (`~/Library/Caches/scrying-pool/card-images` on macOS; `SCRY_CARD_IMAGES` overrides it). Both the app and the static site read them at one fixed commit (`kingdomCreatorImages` in `site.go`). To take newer images, change the commit and the list together:

  ```bash
  gh api 'repos/blakevanlan/KingdomCreator/git/trees/COMMIT?recursive=1' \
    -q '.tree[].path | select(test("^docs/img/cards/.+[.](jpg|png)$")) | sub("docs/img/cards/"; "")' > scry/cards/images.txt
  ```

  Files are named `<set>_<name>.jpg` (`plunder_buriedtreasure.jpg`, landscapes `plunder_event_avoid.jpg`, new art `_2nd`). `scry web` matches them to cards by name with letters and digits only, preferring second-edition sets and art. A test checks that every real card in the client's tables has an image, except Arcana's: KingdomCreator has none for that set yet, so those cards show their names.
- **Card art** belongs to Rio Grande Games, so it isn't in this repo. A static site from `scry site` links to KingdomCreator's public copies instead of carrying them. The local app downloads thumbnails from the wiki the first time it shows each card. It keeps them in your user cache folder (`~/Library/Caches/scrying-pool/art` on macOS; `SCRY_ART_DIR` overrides it).

## Security notes

- `scry web` listens on `127.0.0.1` by default.
- `/api/format` refuses cross-origin requests.
- The extension runs only scripts of its own: the build puts ECharts and marked beside the pages after checking their integrity hashes. It asks for `dominion.games` and storage; sending games to `scry web` is a permission you give on the Games page.
- `/api/games` and `/api/client` also accept posts from browser extensions and `https://dominion.games`, so the extension and the capture script can deliver games and client tables. They only save a game log under its numeric ID and tables under their version.
- Markdown is rendered in the browser with [marked](https://github.com/markedjs/marked) 18.0.14 from jsDelivr, pinned with a subresource integrity hash.

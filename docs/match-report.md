# Match reports (design)

Back to the [README](../README.md).

Status: `scry games` and the Games page in `scry web` are built, and [match review](match-review.md) adds points by source, final decks, the ending, the swing and went-well / went-badly points to each game; `scry match OPPONENT` and `-scout N` are not. Feedback welcome on the commands, the template and the draw-luck rule.

After a league match you want one command that loads the match's games and says, compactly: who was favoured, what each kingdom offered, what happened in each game, and whether a loss came from the draw or from the deck. Today that takes `scry match`, copying ids by hand, `scry collect ID...`, then `scry review` per game and reading three reports.

## Commands

```
scry match OPPONENT                     # ask DomBot for the match, load its games, print the report
scry games OPPONENT --ids ID[,ID...]    # the same report for games you name; no Discord
scry games --last N                     # your N latest games, whoever they were against (10 by default)
scry games OPPONENT --last N            # your N latest games against this player
scry match P1 P2                        # unchanged: prints DomBot's !match reply
```

- **Me** is chosen as `scry scout` chooses it: `-me`, else the logged-in account, else the account that loaded most games.
- `scry match OPPONENT` sends `!match ME, OPPONENT` (the existing `askDomBot`), parses the reply with `parseSummary`, and takes the game ids from its detail lines (`185400051 (12m) — Cards...`). DomBot covers only the last day or two; outside that, use `scry games`.
- Both commands then run `collect ID...` (this branch) for the ids not saved yet, which needs the dominion.games tab, and build the report from the saved games. `-offline` skips loading and reports on what is saved.
- `--last N` asks the server for your latest games, loads the unsaved ones among the N newest (against OPPONENT, if named) and reports on your N latest saved games. The server's list holds rated games only, so an unrated league match needs `--ids`. A game that won't load is left out, and the next older saved game takes its place: the report says how new your newest saved game is.
- Flags shared with `scout`: `-dir`, `-me`, `-json`, `-o FILE`, `-min-turns`, `-budget`. One new one: `-scout N` adds the opponent's N latest games (the `scout` fetch and its Side section), off by default.
- Go's `flag` stops at the first positional argument, so `games` parses flags, takes OPPONENT, then parses the rest again. `--ids` takes a comma list; ids after it are added too, so `--ids 1 2 3` and `--ids 1,2,3` both work.

Both commands are one function, `matchReport(opponent, me string, ids []string, opt)`; `match` only adds the DomBot lookup in front. No new package.

## Where the data comes from

Everything below exists today.

| Report field | Source |
|---|---|
| Game ids, result, ending, turns, empty piles | DomBot reply (`Summary.Games`), else the saved `ID.score.txt` |
| Levels then, first player, VP, ending, my turns | `advisor.Features` per game (`MyLevel`, `OppLevel`, `First`, `MyVP`, `OppVP`, `Ending`, `Turns`) |
| Win chance per game | `advisor.WinChance(MyLevel, OppLevel)` |
| μ, φ, rank, head-to-head, expected score | `scoutData.Summary`, `MySummary`, `HeadToHead` (needs a scout fetch; omitted offline without one) |
| Kingdom, landscapes, roles present | `Features.Kingdom`, `Landscapes`, `Roles` |
| Opening, first Gold, first Province, $ per turn | `Features.Opening`, `OpeningBuys`, `FirstGold`, `FirstProvince`, `Coins` |
| My record on this kingdom's cards | `advisor.Scout(me, ...)` card takes, filtered to the kingdom |
| Decks and zones per turn | `g.Turns()`, as `scry review -json` prints them |

## Report template

Markdown by default, the same fields as JSON with `-json`. Profile information stays to one comparison table; the rest is per game.

```markdown
# gamrevinu vs heth, 2026-11-01: 1-2

|            | gamrevinu | heth  |
|------------|-----------|-------|
| Level      | 61.2      | 63.0  |
| μ / φ      | 1.62 / 0.09 | 1.80 / 0.08 |
| Head-to-head | 3-5     |       |
| Last 30 days | 54% of 120 | 58% of 90 |

Expected: 44% per game, 1.3 of 3. Actual: 1.

## Game 1, 185400051: lost 28-41, Provinces, 17 turns, heth first

Kingdom: Caravan, Tea House, ... | Landscapes: ... | Roles: village, draw, trash
Your record with these cards: Caravan 60% of 10, skipped 45% of 11; Tea House 40% of 5, never skipped
Opening 4/3: Caravan / Silver (heth: 5/2 Witch)
First Gold t6 (heth t5), first Province t11 (heth t9)
Draw luck: -1.4 $/turn over t3-t12, 3 bad hands (heth +0.2, 1)
Turning point: t9-t11 below $5 three times; heth's Witch gave 5 Curses

## Game 2 ...

## Takeaways
- Draw or deck: game 1 draw (luck far below expectation), game 3 deck (luck normal, greening late)
- Openings that worked / didn't against this player
```

The numbers above are placeholders, not the heth match.

"Turning point" is the stretch of turns where the VP gap grew most (`scoresByTurn`, which `review` already uses), with the cards gained then. The Takeaways come from fixed rules, not free text: the draw-luck verdict per game, and openings ranked by result. Commentary beyond that stays with whoever reads the report (me or an agent), outside `scry`.

## Draw luck: were the hands bad?

The question after a loss is often "bad hands or bad deck?". The report answers it per game with one number and one verdict.

- For each of my turns from t3 to t12, **expected $** is 5 × (treasure $ in the deck ÷ cards in the deck) at the start of the turn, and **actual $** is the treasure $ in the starting hand. Draw luck is the mean of actual − expected.
- A **bad hand** is one at least $2 below expected.
- The same numbers for the opponent, so the comparison is fair.
- Verdict, for a loss: *draw* when my luck is at most −0.5 and at least 0.5 below the opponent's; *unclear* when it isn't and both are below zero; *deck* otherwise, meaning the hands matched what the deck's treasure could give. When the opponent's hands are hidden: *draw* at −0.5 or less, *deck* at zero or more, *unclear* between.
- The cut-offs are measured: over 416 saved games, 205 with my hands visible, luck has mean +0.05 and standard deviation 0.40, and −0.5 is about the worst 10%.
- It's a hint, not a cause. Over those 205 games, games with luck at −0.5 or less scored 58% and the others 60%, so treasure-only luck barely predicts the result. The report words the verdict accordingly.

Limits, said in the report itself: it counts treasure only, so a deck that pays with Caravan, coin tokens or action $ looks unlucky when it isn't, and draw cards change the hand size. The starting hand is the `hand` zone at the end of the player's previous turn in `g.Turns()`, but only for the first player's seat: the loader sits there, and the other seat's hands are hidden. So when the opponent went first, my hands are unknown and the report compares $ per turn instead, saying so. A log merged from both seats (`docs/capture.md`) names both players' hands. Checked on the heth match: game 1 (heth first) shows heth's hands and none of mine.

## The Games page

The start page of `scry web` and of the live site: every saved game by day and match on the left, the review of the one you pick on the right.

- The list is every saved game (`/api/insights`). A run of games against one opponent on a day is a match, with its score and the levels' expected one. Each game is drawn as its lead: your VP minus theirs after every turn.
- The search takes an opponent or a card. For a card it says how you score with it and without it, over all the saved games of the period.
- A game's review shows the lead with each turn's $ and gains, the went-well and went-badly points ([match review](match-review.md)), you against them and your usual, the kingdom with your record for every card, and the final decks. It comes from `GET /api/report?ids=`, which builds the report from the saved games and never opens dominion.games.
- **Load missed games** calls `POST /api/report/load`, which runs `scry games` in a process of its own, one run at a time, and `GET /api/report/load` follows it. It takes the dominion.games tab over until it's done. With the extension on, only games played elsewhere need it. The server lists rated games only: unrated ones, League matches among them, load by number, from numbers or DomBot's `!match` reply pasted there.
- The API answers only requests addressed to localhost, an IP or the `-host` name, and a run only from the page's own address.
- On the live site the page lists the 25 latest published games (`site-data/recent.json`): results, levels and a few tempo numbers beside the published profile's usual. Decks, turns and reviews stay in the local app.

## Not in this change

- Free-text commentary from a model.
- Matches with more than two players.

## Build order

Done: the report with Markdown and JSON output, `scry games` with `--ids` and `--last`, draw luck, and the Games page. Left:

1. `scry match OPPONENT` through DomBot.
2. `-scout N`.

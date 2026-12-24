# Published profiles

The published profiles and latest games on https://yourconscience.github.io/scrying-pool/. Each push to `main` rebuilds the pages from `scry/web/` and these files (`.github/workflows/site.yml`).

- `players.json` and `<player>.json`: the profiles, from the games of the last 90 days (`siteDays` in `scry/site.go`). They hold win rates and, for the page's filters, each game's own record without the opponent's name or the game id: date, seat, result and both players' VP, ending, kingdom and its roles, kingdom cards taken, opening split and the cards gained on turns 1 and 2, first Gold and Province, $ on turns 1-15 and both rating levels; and each kingdom card's community rating (Dominion Card Glicko).
- `recent.json`: the first player's 25 latest saved games for the Games page, with each opponent's name and level, the scores and a few tempo numbers. dominion.games shows results and scores like these on the player's profile.

To update them from your saved games, rebuild these files and commit them. Card images are linked only for cards found in `card-images/` (or `$SCRY_CARD_IMAGES`) where you run it:

```bash
scry site -players "gamrevinu" -o site/my-games
```

```bash
cp site/my-games/data/*.json site-data/
```

Add a player by listing them in `-players`; ask before you publish someone else's profile.

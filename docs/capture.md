# Loading games

How Scrying Pool gets your finished games out of dominion.games. Back to the [README](../README.md).

## Saving each game as it ends

[The README](../README.md#start) has the steps. The extension saves every game you finish on dominion.games, with no replay: the log as the game showed it to you, the score screen, the kingdom and both players. Its toolbar button then shows the game's lead by turn, what stood out and the other games of that day, and opens the review on the Games page.

- **Client tables.** The log parser reads lines with your client's own log templates and card tables, in English. They belong to 2nd Shuffle, so they aren't in this repository: the extension reads them from the dominion.games page, once for each version of the client.
- Games are kept in the browser's storage for the extension. **Move or back up your games** on the Games page saves them all to one file, and adds such a file to this or another browser.
- When the server reports the game finished (the client's `tableService.gameResult`), it reads the game: the log from the client's log model, which outlives the log panel, the score screen, and each player's final score into the row. A game that was already finished when the page loaded is skipped. So are games while scry is replaying games in the tab, and games with the bot (Lord Rattington) in a seat.
- The log names your own cards and has the game's last move, which a replay misses. Its header names both players' rating levels (`0	johnHatrick|: 54.13`), which go into the score file, so the report shows a win chance. The date is when the game ended.

## Games you played before

**Load missed games** on the Games page loads your 25 latest rated games that aren't saved, and any others by number, in your logged-in dominion.games tab. While it runs, the same button stops it after the game it's on. Nothing is loaded until you press it. The **Scout** page loads another player's latest games the same way and sets their play beside yours.

- It starts only from the lobby: it goes back there by itself from a finished game, from its own game against the bot (it resigns that one) and from a table with no other player. It stops and says so for a game in progress against a person, which it never resigns, or a person at your table.
- While it loads games the tab looks frozen: it's replaying them, from both seats, about 20 seconds a seat. Keep the Scrying Pool page open meanwhile. If you close it, the tab goes on with its queue, and the next run picks the games up.
- Each game is saved as soon as it's loaded. When you reload the tab mid-run, the run goes on (at most 5 times); it stops for a closed tab, a login page or kick, a game against a person or a person at your table.

## How loading a game works

As tested on 2026-10-11:

- **Seats.** The account that loads a game takes the first player's seat, and the bot takes the second. Sitting down from Spectate, or adding the bot first, still puts you first, and Randomize Player Order drops the loaded game. The table's player order, which dragging a name changes, does swap them (found on 2026-11-01). The score screen's "Original Player" lines say whose cards each seat had, and the replay is named after those players.
- **Both seats.** A log names only the hidden cards of its own seat. `scry collect` loads each new game from both seats and `scry import` merges the logs, so the game's log names both players' hands (`# both seats` in the score file). A game the server won't replay from the second seat stays saved from the first. One seat's log often stops a few lines before the other's, in the last turn; the merge keeps the first seat's lines from there. When the logs part earlier, the score file says `# both seats: not merged` and why, and `collect -other N` leaves the game alone; `collect -other 1 GAME` tries it again.
- **Where it stops.** "Load from End" gives the highest decision index the server takes (one more is reset to it). The game is replayed up to that decision, and the seat that owns it decides next.
- **Bot moves.** When the next decision is the bot's seat's (the game ended with a resignation), the bot answers and plays on. The client's log model marks every decision (`decisionIndex`, `playerIndex`), so the capture keeps the log up to the loaded decision and saves the bot's lines apart, as `<id>.bot.log`. The checks compare the score screen with both together, since the score screen counts the bot's moves.
- **The last move.** When the next decision is yours, nothing is played, and the game's last move is missing from the log.
- **Games that don't load.** For some finished games the server answers "Internal error." and Load from End sets the decision index to -1. The field keeps that -1 until the next answer, so the capture resets it before each load; without the reset, a game after a failed one looked failed too. The 18 games counted as not loading on 2026-10-11 may include such false failures; all are being tried again. Games saved the day before still loaded, so it depends on the game, not its age.
- **Kingdom.** Once a loaded game starts, the client's kingdom viewer (`kingdomViewer.cardGroups`) holds the kingdom, the landscapes and the cards outside the Supply. The capture saves them as `# kingdom`, `# landscapes` and `# other cards` lines in the score file. For games saved before that, `run(ids, { mode: "kingdom" })` starts each game, reads the kingdom and resigns: about 10 seconds a game.
- **Profiles.** A player's Profile tab lists their 25 latest games (`ProfileResult`): game number, time, whether it was rated, both players' rating levels, the scores, each player's rank, who resigned and the kingdom. The rank decides who won: of 100 games on 2026-12-15, the scores alone gave 17 wrong results, 16 of them resignations. `collect` adds the result to the games it saved before. The search on that tab opens anyone's profile.

The capture clicks only the client's own buttons (My Table, Load Old Game, Load from End, the bot seat, Ready, Resign, Yes, Ok, Leave Table, the Profile tab and its player search) and reads the page. Loading hundreds of games a night is heavy use of the client, and the account carries that risk.

## With the scry command

The rest needs `scry`, the program the extension is built from: `go install github.com/yourconscience/scrying-pool/scry@latest` with [Go](https://go.dev/dl/) 1.26 or newer. `scry web` opens the same pages at http://127.0.0.1:18765 and keeps its own games in `<user config>/scrying-pool/games`. To have the extension hand it each new game, tick **Also send new games to scry on this computer** under **Move or back up your games**; the file from there moves the older ones.

- To start the app at login on a Mac, put a launchd agent in `~/Library/LaunchAgents` that runs `scry web` with `RunAtLoad` and `KeepAlive`, and load it with `launchctl bootstrap gui/$(id -u) FILE`. With 850 saved games it takes about 140 MB, and 870 MB for the few seconds it reads them.

## Many games at once

1. Paste `scry/web/capture.js` into the console of your dominion.games tab while logged in.
2. Queue games:
   - `scryCapture.run(ids)` captures games by number, dropping AFK games (a player with fewer than 3 turns);
   - `scryCapture.run(ids, { mode: "kingdom" })` only reads the kingdoms of games saved earlier.

   `run` adds to a running queue, and a game that fails is tried once more after the rest. `scryCapture.status()` shows progress.
3. Run `scryCapture.exportNext(25)`, press Cmd+C in the page, then `pbpaste > batch.jsonl`.
4. `scry import batch.jsonl` saves each game to `<user config>/scrying-pool/games` and checks it against its score screen. On macOS that's `~/Library/Application Support/scrying-pool/games`. Kingdom-only lines update the saved games' score files.
5. `scry check` checks all saved games again. It compares the computed final VP with the scores in each game's row, or in a saved DomBot `!prior` list with `-prior FILE`.

For an unattended run (overnight):

- Results and the queue live in the page's IndexedDB. After a reload, paste the script again and call `scryCapture.resume()`.
- Each game has a 6-minute limit, after which the page is reset and the next game starts. A logout or a lost connection is waited out for 15 minutes.
- On 2026-10-11 the server closed the connection after about 230 kingdom-only games ("Server connection was closed or could not be established."). Retry led to the login page, so the run waits for you to log in again; then paste the script and call `resume()`.
- In a hidden tab each game took about a minute while the waits inside it took seconds, which matches Chrome's throttling of chained timers in hidden tabs (at most one wake-up a minute). The script now waits on a worker's timers, and a kingdom-only game takes about 10 seconds.
- The machine must not sleep (on macOS, `caffeinate -i` or an app like Amphetamine keeps it awake). Captures can run in a hidden tab.
- With `scryCapture.server = "http://127.0.0.1:18765"`, each game is posted to a `scry web` on the same machine as soon as it's captured. The browser may first ask whether dominion.games may connect to apps on the device.

## Every day on a Mac

`scry collect` does the above for your own latest games without the console. It drives the dominion.games tab in Brave through AppleScript (it opens one if none is open), asks the server for your 100 latest two-player games, loads the ones not saved yet with the capture script and imports them.

- Once: in Brave, turn on View > Developer > Allow JavaScript from Apple Events. The first run asks whether the program may control Brave: allow it.
- For another Chromium browser that takes Chrome's AppleScript commands, set `SCRY_BROWSER` to its app name, as in `SCRY_BROWSER=Aside scry collect`, and turn on the same menu item there. `scry scout`, `scry games` and `scry web` read it too; a launchd agent needs it in its `EnvironmentVariables`. Checked with Aside 2.0 on 2026-12-16.
- With no logged-in tab, even when a logged-out or disconnected one is open, it opens a new tab and logs in with the password the macOS keychain keeps for `dominion.games` (add it once: `security add-generic-password -s dominion.games -a NAME -w`; the first run asks to use it, answer Always Allow). It never kicks another session. When there's no such password or the login fails, it stops and says so (`-notify` shows it as a notification).
- It goes back to the lobby by itself from a finished game, from its own game against the bot (it resigns that one) and from a table with no other player. It stops and says so only for a game in progress against a person, which it never resigns, or a person at your table. A run at that moment takes the tab over from a finished game even between the games of a match.
- While it loads games the tab looks frozen: it's replaying them.
- Each game goes to the games folder as soon as it's loaded, so a run that dies keeps what it saved. When you reload the tab mid-run, it injects the script again and resumes the stored queue (at most 5 times a run); it stops for a closed tab, a login page or kick, a game against a person or a person at your table.
- The server lists only the 100 latest games, so a weekly run misses games once you play more than about 14 a day. Run it daily.
- `-other N` loads up to N games saved earlier from the second seat instead, latest first (`-other N GAME ...` for chosen ones). On 2026-11-03, 30 games took 8 minutes: 28 merged, and 2 stayed as they were because their two logs ended differently.
- `-since 2160h` also loads the games a `manifest-*.json` in the games folder (DomBot's `!prior` list, with what became of each game) marks `not-tried`, played within the last 90 days. Each keeps its row from the manifest, so it has its date and scores. Games already saved are skipped, so the flag can stay on a daily run.
- `-publish REPO` then rebuilds `site-data/` in a clean checkout of this repository on a new branch from `origin/main`, pushes it and opens a pull request with `gh`. With `-merge` it waits for the pull request's checks and merges it, so the site redeploys on its own.

- `-when-free` loads only while a dominion.games tab is logged in and in the lobby and the keyboard and mouse have been still for 10 minutes. When you come back it stops after the game it's on. After a complete run it rests for 12 hours. Otherwise it exits without a word: it never opens a tab or logs in. `scry web` runs it every 15 minutes if you tick **Also load by itself when I'm away from this computer** on its Games page. That's off by default, and the extension doesn't have it.

To run it by hand, use `tools/collect.sh` (`SCRY_HOST=HOST tools/collect.sh` from another machine), not plain `scry collect` over ssh: there the browser and the keychain refuse it. The script runs one launchd job, shows its output and exits with its code; its header says why, and what stops a run.

To run it every morning and publish on Sundays, put two launchd agents in `~/Library/LaunchAgents` (`scry collect -notify` daily, `scry collect -notify -publish REPO -merge` weekly, with `StartCalendarInterval`) and load them with `launchctl bootstrap gui/$(id -u) FILE`. A Mac that was asleep at that time runs the job when it wakes. The agents run the installed binary: rebuild it (`go build -o ~/.local/bin/scry ./scry`) after changes to what the site reads, or the weekly run publishes data in the old shape.

## The Games page on your phone

`scry web` answers only at localhost or an IP address. To open it from a phone on the same tailnet, name the computer's tailnet host and let Tailscale serve it; nobody outside the tailnet can open it:

```bash
scry web -host mac.example.ts.net
```

```bash
tailscale serve --bg --https=18765 http://127.0.0.1:18765
```

Then open `https://mac.example.ts.net:18765`.

## Scouting an opponent

Before a league match, `scry scout PLAYER` loads the player's latest games and compares their play with yours:

```bash
scry scout -o scout.md PLAYER
```

- It drives the dominion.games tab the way `collect` does (same browser and setup, same login and way back to the lobby). It opens the player's profile and asks the server for their latest two-player games: it lists up to 100. Games against bots are left out (the client gives bots player ids from 2^30).
- It then loads those games with the capture script, newest first, until 25 are saved (`-n`): a game the server can't load, an AFK game or one whose log times out makes room for an older one. They're saved with yours. A recent game takes about 20 seconds, so a player who plays a lot needs about 10 minutes the first time and little after; for a player whose games are months old, many fail and the run goes further back (`-budget`, an hour by default).
- What their profile says is kept in `scout-<player>.json` in the games folder: level, μ and φ, rank, wins, losses and ties, the longest streaks, your head-to-head record and the expected score of each of their games. Your own profile's summary goes next to theirs.
- `-offline` makes the report from the saved games and the last fetch, without the browser. Without a fetch it takes the player's latest saved games, which are usually only the ones against you.
- The report (Markdown, or `-json`) sets the player's games beside yours of the last 90 days: results against the levels' prediction, seat, rating gap, endings and game length; Copper splits and opening buys; what they built (engine, draw without a village, trashing, attacking, cursing, +Buy, judged from the roles of the cards they took) and what the kingdom offered; the kingdom cards they take and skip; the splits where they differ most; and your saved games against them.
- 25 games are few: a split with 4 games on a side swings 25 points on one result, so the report shows each rate with its 80% range and counts.

The Scout page does the same from the browser: type the player's name and press Scout. It shows the run's progress and log, lists every player scouted before and shows their report, made again from the saved games. In `scry web` it runs `scry scout` in the background, and keeps the report next to the fetch as `scout-<player>.md`. The published site can't drive your browser, so it has no such page.

The games are finished ones, as for `collect`.

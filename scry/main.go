//go:build !js

// scry is the command for Scrying Pool: reviews of finished Dominion Online games,
// plus readable match notes from spectator chat and DomBot results.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yourconscience/scrying-pool/scry/internal/advisor"
	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

const usageText = `usage:
  scry                                             start the app and open it in the browser
  scry web [-addr 127.0.0.1:18765] [-host NAME]     the app alone (-host: another name it answers to)
  scry format [-dombot FILE] CHAT_FILE             match chat (+ DomBot's pasted "!match" reply) -> Markdown
  scry cards sync [-kinds kingdom,landscape]       download card art from the Dominion Strategy wiki
  scry import [-dir DIR] [-min-turns 3] [FILE]     save games exported by the capture script and check each one
  scry collect [-publish REPO] [-notify] [GAME ...] save your latest games from dominion.games in Brave or $SCRY_BROWSER (macOS), or just these
  scry collect -other N [GAME ...]                 load saved games from the second seat too, so they name both players' cards
  scry scout [-n 25] [-offline] [-json] PLAYER     load a player's latest games and compare their play with yours
  scry games [PLAYER] [--last 10 | --ids ID ...]   report on your latest games or the games you name (-offline, -json)
  scry league [-load] [-json] FILE                 compare a league division's players from DomBot "!match" replies pasted into FILE
  scry site [-o DIR] [-players "a,b"] [-data DIR]  the Games and Stats pages as a static site, one profile per player

Run "scry <command> -h" for flags. docs/internals.md lists the commands for development.
`

func main() {
	if len(os.Args) < 2 { // opened with a double click, say
		opened := make(chan bool)
		go func() { opened <- openApp("http://127.0.0.1:18765") }()
		err := serve("127.0.0.1:18765")
		if <-opened { // it runs already
			return
		}
		fail(fmt.Errorf("another program uses scry's port: %w", err))
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	out := fs.String("o", "", "write output to this file instead of stdout")
	var err error
	switch cmd {
	case "web":
		addr := fs.String("addr", "127.0.0.1:18765", "listen address (keep it on localhost)")
		fs.StringVar(&allowedHost, "host", "", "another host name the app answers to, for a private proxy such as Tailscale Serve")
		fs.Parse(args)
		err = serve(*addr)
	case "format":
		botFile := fs.String("dombot", "", "file with DomBot's !match summary (copied from Discord)")
		fs.Parse(args)
		if fs.NArg() != 1 {
			fail(fmt.Errorf("format needs one CHAT_FILE"))
		}
		chat, rerr := os.ReadFile(fs.Arg(0))
		if rerr != nil {
			fail(rerr)
		}
		var bot []byte
		if *botFile != "" {
			if bot, rerr = os.ReadFile(*botFile); rerr != nil {
				fail(rerr)
			}
		}
		var res result
		if res, err = process(string(chat), string(bot)); err == nil {
			for _, w := range res.Warnings {
				fmt.Fprintln(os.Stderr, "warning:", w)
			}
			err = emit(*out, res.Markdown)
		}
	case "review":
		namesFlag := fs.String("names", "", `rename players, e.g. "Lord Rattington=UtagawaLk" (comma-separated); by default the seats' original players from the saved score screen next to the log`)
		asJSON := fs.Bool("json", false, "print players, turns (with decks, zones and counters), final decks, VP and Supply piles as JSON")
		until := fs.String("until", "", "PLAYER:N: stop after this player's turn N and show the position then, with nothing that came later")
		fs.Parse(args)
		if fs.NArg() != 1 {
			fail(fmt.Errorf("review needs one LOG_FILE"))
		}
		if *until != "" && *asJSON {
			fail(fmt.Errorf("-until has no JSON output: a turn's zones can name the opponent's next hand"))
		}
		text, rerr := os.ReadFile(fs.Arg(0))
		if rerr != nil {
			fail(rerr)
		}
		names := map[string]string{}
		for _, pair := range strings.Split(*namesFlag, ",") {
			if from, to, ok := strings.Cut(pair, "="); ok {
				names[strings.TrimSpace(from)] = strings.TrimSpace(to)
			}
		}
		client, cerr := loadClient()
		if cerr != nil {
			fail(cerr)
		}
		g, perr := client.Parse(string(text), names)
		if perr != nil {
			fail(perr)
		}
		// the saved score screen names the game's landmarks, and a reloaded game's
		// seats belong to its original players: the one who loaded it sits in the
		// first player's seat, the bot in the second's
		var in cartographer.ScoreInput
		if score, err := os.ReadFile(strings.TrimSuffix(fs.Arg(0), ".log") + ".score.txt"); err == nil {
			in.Landscapes = client.Landscapes(string(score))
			if seats := cartographer.SeatNames(g.Players, cartographer.OriginalPlayers(string(score))); seats != nil && *namesFlag == "" {
				if g, perr = client.Parse(string(text), seats); perr != nil {
					fail(perr)
				}
			}
		}
		position := ""
		if *until != "" {
			if position, err = cutAfter(client, g, in, *until); err != nil {
				fail(err)
			}
		}
		if *asJSON {
			supply := g.Supply(client)
			b, _ := json.MarshalIndent(map[string]any{"header": g.Header, "players": g.Players, "turns": g.Turns(), "final_decks": g.FinalDecks(),
				"final_vp": client.Score(g, in), "supply_left": supply.Left, "empty_piles": supply.EmptyPiles(), "trash": supply.Trash}, "", " ")
			err = emit(*out, string(b)+"\n")
		} else {
			err = emit(*out, reviewMarkdown(client, g, in)+position)
		}
	case "import":
		dir := fs.String("dir", "", "where to write <id>.log and <id>.score.txt (default: <user config>/scrying-pool/games)")
		minTurns := fs.Int("min-turns", 3, "skip games where a player had fewer turns (AFK opponents)")
		fs.Parse(args)
		err = importGames(fs.Arg(0), *dir, *minTurns)
	case "collect":
		dir := fs.String("dir", "", "where to save the games (default: <user config>/scrying-pool/games)")
		minTurns := fs.Int("min-turns", 3, "skip games where a player had fewer turns (AFK opponents)")
		budget := fs.Duration("budget", 3*time.Hour, "stop loading games after this long")
		since := fs.Duration("since", 0, "also load the games a manifest-*.json in the games folder lists as never loaded, played within this long (2160h is 90 days)")
		repo := fs.String("publish", "", "then rebuild site-data/ in this checkout and open a pull request")
		merge := fs.Bool("merge", false, "with -publish: wait for the pull request's tests, then merge it, which redeploys the site")
		notifyFlag := fs.Bool("notify", false, "show a macOS notification when it fails (for scheduled runs)")
		other := fs.Int("other", 0, "instead of new games, load up to this many of your saved games from the second seat, latest first")
		fs.Parse(args)
		if *other > 0 {
			err = collectOther(*dir, *budget, *other, fs.Args())
		} else {
			err = collect(*dir, *minTurns, *budget, *since, fs.Args(), lastGames{})
		}
		if err == nil && *repo != "" {
			err = publish(*repo, *merge)
		}
		if err != nil && *notifyFlag {
			notify(err.Error())
		}
	case "scout":
		dir := fs.String("dir", "", "saved games (default: <user config>/scrying-pool/games)")
		n := fs.Int("n", 25, "how many of the player's games against people to save and compare: the latest that load, going back as far as the server lists (100)")
		me := fs.String("me", "", "whose games to compare with (default: the logged-in account, else the account that loaded most games)")
		offline := fs.Bool("offline", false, "don't open dominion.games: use the saved games and the last fetch")
		asJSON := fs.Bool("json", false, "write JSON instead of Markdown")
		minTurns := fs.Int("min-turns", 3, "skip games where a player had fewer turns (AFK opponents)")
		budget := fs.Duration("budget", time.Hour, "stop loading games after this long")
		fs.Parse(args)
		if fs.NArg() != 1 {
			fail(fmt.Errorf("usage: scry scout [-n 25] [-offline] [-json] [-o FILE] PLAYER"))
		}
		d, derr := gamesDir(*dir)
		if derr != nil {
			fail(derr)
		}
		if !*offline {
			err = scoutFetch(fs.Arg(0), d, *n, *minTurns, *budget)
		}
		if err == nil {
			var text string
			if text, err = scout(fs.Arg(0), *me, d, *n, *asJSON); err == nil {
				err = emit(*out, text)
			}
		}
	case "games":
		dir := fs.String("dir", "", "saved games (default: <user config>/scrying-pool/games)")
		me := fs.String("me", "", "whose games (default: the account that loaded most of them)")
		last := fs.Int("last", 10, "how many of your latest games, when you don't name them")
		idList := fs.String("ids", "", "these games, comma-separated; ids after it count too")
		offline := fs.Bool("offline", false, "don't open dominion.games: report on what's saved")
		asJSON := fs.Bool("json", false, "write JSON instead of Markdown")
		minTurns := fs.Int("min-turns", 3, "skip games where a player had fewer turns (AFK opponents)")
		budget := fs.Duration("budget", time.Hour, "stop loading games after this long")
		fs.Parse(args)
		// flag stops at the first argument, so PLAYER can come before the flags
		rest, opponent := fs.Args(), ""
		if len(rest) > 0 && !reDigits.MatchString(rest[0]) {
			opponent = rest[0]
			fs.Parse(rest[1:])
			rest = fs.Args()
		}
		ids := rest
		if *idList != "" {
			ids = append(strings.Split(*idList, ","), rest...)
		}
		for _, id := range ids {
			if !reDigits.MatchString(id) {
				fail(fmt.Errorf("usage: scry games [PLAYER] [--last 10 | --ids ID ...]: %q isn't a game number", id))
			}
		}
		d, derr := gamesDir(*dir)
		if derr != nil {
			fail(derr)
		}
		if !*offline {
			pick := lastGames{N: *last, Against: opponent}
			if len(ids) > 0 {
				pick = lastGames{}
			}
			if err = collect(d, *minTurns, *budget, 0, ids, pick); err != nil {
				fail(err)
			}
		}
		var text string
		if text, err = gamesText(d, gamesAsk{Me: *me, Opponent: opponent, Last: *last, IDs: ids}, *asJSON); err == nil {
			err = emit(*out, text)
		}
	case "league":
		dir := fs.String("dir", "", "the league's saved games (default: <user config>/scrying-pool/league-<FILE's name>, apart from your own games)")
		load := fs.Bool("load", false, "first save the games not saved yet: copied from your games folder, else loaded through the dominion.games tab in Brave or $SCRY_BROWSER")
		asJSON := fs.Bool("json", false, "write JSON instead of Markdown")
		minTurns := fs.Int("min-turns", 3, "with -load: skip games where a player had fewer turns (AFK opponents)")
		budget := fs.Duration("budget", 2*time.Hour, "with -load: stop loading games after this long")
		fs.Parse(args)
		if fs.NArg() != 1 {
			fail(fmt.Errorf("usage: scry league [-load] [-json] [-o OUT] FILE, FILE holding DomBot's \"!match\" replies"))
		}
		text, rerr := os.ReadFile(fs.Arg(0))
		if rerr != nil {
			fail(rerr)
		}
		games, warnings, perr := parseLeague(string(text))
		if perr != nil {
			fail(perr)
		}
		d, derr := leagueDir(*dir, fs.Arg(0))
		if derr != nil {
			fail(derr)
		}
		fmt.Fprintf(os.Stderr, "%d games; league folder %s\n", len(games), d)
		if *load {
			if lerr := loadLeague(d, games, *minTurns, *budget); lerr != nil {
				fmt.Fprintln(os.Stderr, "scry: load:", lerr)
			}
		}
		var report string
		if report, err = leagueText(d, games, warnings, *asJSON); err == nil {
			err = emit(*out, report)
		}
	case "features":
		me := fs.String("me", "", "the player whose games to describe (default: the account that loaded most games)")
		profiles := fs.Bool("profiles", false, "print what each card does per play, measured from the logs, instead")
		dir := fs.String("dir", "", "saved games (default: <user config>/scrying-pool/games)")
		fs.Parse(args)
		client, cerr := loadClient()
		if cerr != nil {
			fail(cerr)
		}
		d, derr := gamesDir(*dir)
		if derr != nil {
			fail(derr)
		}
		account, ps, features, ferr := advisor.Corpus(client, d)
		if ferr != nil {
			fail(ferr)
		}
		who := *me
		if who == "" {
			who = account
		}
		var b strings.Builder
		if *profiles {
			err = writeProfiles(&b, ps)
		} else {
			mine := advisor.Of(who, features)
			err = writeFeatures(&b, mine)
			fmt.Fprintf(os.Stderr, "%d games of %s\n", len(mine), who)
		}
		if err == nil {
			err = emit(*out, b.String())
		}
	case "db":
		dir := fs.String("dir", "", "saved games (default: <user config>/scrying-pool/games)")
		fs.Parse(args)
		d, derr := gamesDir(*dir)
		if derr != nil {
			fail(derr)
		}
		path := *out
		if path == "" {
			path = filepath.Join(filepath.Dir(d), "scrying-pool.db")
		}
		err = buildDB(path, d)
	case "site":
		players := fs.String("players", "", "comma-separated profiles to include (default: the account that loaded most games)")
		data := fs.String("data", "", "copy the profiles from this folder (players.json and the files it lists) instead of making them from the saved games")
		fs.Parse(args)
		dir := *out
		if dir == "" {
			dir = filepath.Join("site", "my-games")
		}
		var ps []string
		for _, p := range strings.Split(*players, ",") {
			if p = strings.TrimSpace(p); p != "" {
				ps = append(ps, p)
			}
		}
		err = buildSite(dir, ps, *data)
	case "images": // for tools/buildextension
		fs.Parse(args)
		cardImage("") // reads the list
		cards := maps.Clone(imageIndex)
		for alias := range imageAliases {
			cards[alias], _ = cardImage(alias)
		}
		b, _ := json.Marshal(map[string]any{"base": kingdomCreatorImages, "cards": cards})
		err = emit(*out, string(b)+"\n")
	case "check":
		priorFlag := fs.String("prior", "", "also compare final VP with a saved DomBot !prior list (JSON)")
		fs.Parse(args)
		err = checkGames(fs.Args(), *priorFlag)
	case "client":
		if len(args) == 0 || args[0] != "save" {
			fmt.Fprint(os.Stderr, usageText)
			os.Exit(2)
		}
		fs.Parse(args[1:])
		var b []byte
		var rerr error
		if fs.NArg() == 1 {
			b, rerr = os.ReadFile(fs.Arg(0))
		} else {
			b, rerr = io.ReadAll(os.Stdin)
		}
		if rerr != nil {
			fail(rerr)
		}
		client, path, serr := saveClient(b)
		if serr != nil {
			fail(serr)
		}
		fmt.Printf("saved %d templates and %d cards (client %s) to %s\n", len(client.Templates), len(client.Cards), client.Version, path)
	case "cards":
		kinds := fs.String("kinds", "", "comma-separated card kinds (kingdom, landscape, basic, other); empty means all")
		if len(args) == 0 || args[0] != "sync" {
			fmt.Fprint(os.Stderr, usageText)
			os.Exit(2)
		}
		fs.Parse(args[1:])
		want := map[string]bool{}
		for _, k := range strings.Split(*kinds, ",") {
			if k = strings.TrimSpace(k); k != "" {
				want[k] = true
			}
		}
		err = syncArt(want)
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		fail(err)
	}
}

func emit(path, text string) error {
	if path == "" {
		_, err := fmt.Print(text)
		return err
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "wrote", path)
	return nil
}

// openApp opens the app in the default browser once it answers at url, and says
// whether it did: another program can have the port.
func openApp(url string) bool {
	for range 20 {
		if r, err := http.Get(url + "/api/client"); err == nil {
			r.Body.Close()
			if r.StatusCode == http.StatusOK {
				openPage(url)
				return true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// openPage opens an address in the default browser.
func openPage(url string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", url).Run()
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run()
	default:
		exec.Command("xdg-open", url).Run()
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "scry:", err)
	os.Exit(1)
}

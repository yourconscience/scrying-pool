//go:build !js || engine

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yourconscience/scrying-pool/scry/internal/advisor"
	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

// allowedHost is a name besides localhost the app answers to (scry web -host),
// for a private proxy such as Tailscale Serve.
var allowedHost string

// apiRoutes adds what the pages and the extension ask for.
func apiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sample", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"chat": sampleChat, "dombot": sampleDomBot})
	})
	mux.HandleFunc("GET /api/players", func(w http.ResponseWriter, r *http.Request) {
		c, err := loadCorpus()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"default": c.account, "players": advisor.Players(c.features, minProfileGames)})
	})
	mux.HandleFunc("GET /api/insights", func(w http.ResponseWriter, r *http.Request) {
		in, err := insights(r.URL.Query().Get("player"))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, in)
	})
	mux.HandleFunc("GET /api/recent", func(w http.ResponseWriter, r *http.Request) {
		c, err := loadCorpus()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		player := r.URL.Query().Get("player")
		if player == "" {
			player = c.account
		}
		writeJSON(w, 200, advisor.LatestGames(player, c.features, recentGames))
	})
	mux.HandleFunc("GET /api/features.csv", func(w http.ResponseWriter, r *http.Request) {
		in, err := insights(r.URL.Query().Get("player"))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="scrying-pool-games.csv"`)
		writeFeatures(w, in.Games)
	})
	mux.HandleFunc("GET /api/games", func(w http.ResponseWriter, r *http.Request) {
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		games, err := listGames(dir)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, games)
	})
	mux.HandleFunc("GET /api/games/{id}", func(w http.ResponseWriter, r *http.Request) {
		client, err := webClient()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		v, err := loadGameView(client, dir, r.PathValue("id"))
		if errors.Is(err, os.ErrNotExist) {
			writeJSON(w, 404, map[string]string{"error": "game " + r.PathValue("id") + " isn't saved yet"})
			return
		}
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, v)
	})
	// The extension posts each finished game, and the capture script the games it
	// loads, as text/plain so the browser sends them without a preflight.
	mux.HandleFunc("OPTIONS /api/games", func(w http.ResponseWriter, r *http.Request) {
		if allowGamePost(w, r) {
			w.Header().Set("Access-Control-Allow-Methods", "POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Private-Network", "true")
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/games", func(w http.ResponseWriter, r *http.Request) {
		if !allowGamePost(w, r) {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request refused"})
			return
		}
		var g exportedGame
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&g); err != nil {
			writeJSON(w, 400, map[string]string{"error": "not a captured game: " + err.Error()})
			return
		}
		if !reGameID.MatchString(g.ID) {
			writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("bad game id %q", g.ID)})
			return
		}
		client, err := webClient()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		res, _, err := saveGame(client, dir, g, 0)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		go loadCorpus() // so the review of this game is ready when the page asks
		writeJSON(w, 200, map[string]any{"id": g.ID, "problems": res.Problems})
	})
	// The extension hands over the client's log templates and card tables, which the
	// logs are read with, when the app has none from the client's version.
	mux.HandleFunc("GET /api/client", localOnly(func(w http.ResponseWriter, r *http.Request) {
		dir, err := cartographer.ClientDir()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		files, _ := filepath.Glob(filepath.Join(dir, "webclient-*.json"))
		versions := []string{}
		for _, f := range files {
			versions = append(versions, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "webclient-"), ".json"))
		}
		writeJSON(w, 200, map[string]any{"versions": versions})
	}))
	mux.HandleFunc("POST /api/client", localOnly(func(w http.ResponseWriter, r *http.Request) {
		if !allowGamePost(w, r) {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request refused"})
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		client, _, err := saveClient(b)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		clientMu.Lock()
		cachedClient = nil // read again, with the newest tables
		clientMu.Unlock()
		go loadCorpus()
		writeJSON(w, 200, map[string]string{"version": client.Version})
	}))
	// All the games as one file, to keep or to move to another browser: the names and
	// contents of the games folder's files.
	mux.HandleFunc("GET /api/backup", localOnly(func(w http.ResponseWriter, r *http.Request) {
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		files, err := readBackup(dir)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="scrying-pool-games.json"`)
		writeJSON(w, 200, files)
	}))
	mux.HandleFunc("POST /api/backup", localOnly(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host && (allowedHost == "" || o != "https://"+r.Host) {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request refused"})
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeJSON(w, 415, map[string]string{"error": "expected JSON"})
			return
		}
		var files map[string]string
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<30)).Decode(&files); err != nil {
			writeJSON(w, 400, map[string]string{"error": "that isn't a file of saved games"})
			return
		}
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		added, err := addBackup(dir, files)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]int{"added": added})
	}))
	// The Games page: a report from the saved games, and a run of `scry games`
	// that loads the missing ones in the dominion.games tab.
	mux.HandleFunc("GET /api/report", localOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		c, err := loadCorpus()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		client, err := webClient()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		me := q.Get("me")
		if me == "" {
			me = c.account
		}
		ids, opponent, bot := pastedGames(q.Get("ids"), me)
		if opponent == "" {
			opponent = strings.TrimSpace(q.Get("opponent"))
		}
		ask := gamesAsk{Me: q.Get("me"), Opponent: opponent, Last: reportLast(q.Get("last")), IDs: ids}
		rep, err := buildGames(client, dir, c.account, c.profiles, c.features, ask)
		if err != nil {
			writeJSON(w, 422, map[string]string{"error": err.Error()})
			return
		}
		rep.DomBot = bot
		writeJSON(w, 200, rep)
	}))
	mux.HandleFunc("GET /api/report/load", localOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, runStatus(&loadNow))
	}))
	mux.HandleFunc("POST /api/report/load", localOnly(func(w http.ResponseWriter, r *http.Request) {
		// Only our own page may start a run: it drives the dominion.games tab. The
		// -host proxy serves it over https.
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host && (allowedHost == "" || o != "https://"+r.Host) {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request refused"})
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeJSON(w, 415, map[string]string{"error": "expected JSON"})
			return
		}
		var req struct {
			Last     string `json:"last"`
			Opponent string `json:"opponent"`
			IDs      string `json:"ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request: " + err.Error()})
			return
		}
		if req.Opponent = strings.TrimSpace(req.Opponent); len(req.Opponent) > 64 {
			writeJSON(w, 400, map[string]string{"error": "that's too long for a player's name"})
			return
		}
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		ids, _, _ := pastedGames(req.IDs, "")
		if err := startRun(&loadNow, "", func(log io.Writer) error {
			return loadInTab(log, dir, reportLast(req.Last), req.Opponent, ids)
		}); err != nil {
			writeJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 202, runStatus(&loadNow))
	}))
	// The Scout page: the players scouted before and the latest run, a player's
	// report from the saved games, and a run of `scry scout` that loads their
	// games in the dominion.games tab.
	mux.HandleFunc("GET /api/scouts", localOnly(func(w http.ResponseWriter, r *http.Request) {
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"players": scouted(dir), "run": runStatus(&scoutNow)})
	}))
	mux.HandleFunc("GET /api/scout", localOnly(func(w http.ResponseWriter, r *http.Request) {
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		player := r.URL.Query().Get("player")
		md, err := scout(player, "", dir, scoutGames(r.URL.Query().Get("n")), false)
		if err != nil {
			writeJSON(w, 422, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"player": player, "markdown": md})
	}))
	mux.HandleFunc("POST /api/scout", localOnly(func(w http.ResponseWriter, r *http.Request) {
		// Only our own page may start a run: it drives the dominion.games tab.
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request refused"})
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeJSON(w, 415, map[string]string{"error": "expected JSON"})
			return
		}
		var req struct {
			Player string `json:"player"`
			N      string `json:"n"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request: " + err.Error()})
			return
		}
		if req.Player = strings.TrimSpace(req.Player); req.Player == "" || len(req.Player) > 64 {
			writeJSON(w, 400, map[string]string{"error": "type the player's name as dominion.games shows it"})
			return
		}
		dir, err := gamesDir("")
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if err := startRun(&scoutNow, req.Player, func(log io.Writer) error {
			return scoutInTab(log, req.Player, dir, scoutGames(req.N))
		}); err != nil {
			writeJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 202, runStatus(&scoutNow))
	}))
	mux.HandleFunc("POST /api/format", func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			writeJSON(w, 403, map[string]string{"error": "cross-origin request refused"})
			return
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeJSON(w, 415, map[string]string{"error": "expected JSON"})
			return
		}
		var req struct {
			Chat   string `json:"chat"`
			DomBot string `json:"dombot"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request: " + err.Error()})
			return
		}
		res, err := process(req.Chat, req.DomBot)
		if err != nil {
			writeJSON(w, 422, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, res)
	})
}

// reBackup is a file of the games folder: a game's logs and score screen, or what
// scout fetched about a player.
var reBackup = regexp.MustCompile(`^(\d{1,12}(\.bot\.log|\.log|\.score\.txt)|scout-[a-z0-9-]+\.json)$`)

func readBackup(dir string) (map[string]string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range files {
		if !reBackup.MatchString(f.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, err
		}
		out[f.Name()] = string(b)
	}
	return out, nil
}

// addBackup adds a backup's games that dir lacks, and says how many.
func addBackup(dir string, files map[string]string) (int, error) {
	added := 0
	for name := range files {
		if !reBackup.MatchString(name) {
			return 0, fmt.Errorf("that isn't a file of saved games: it has %q", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) { // a game's score comes last: isSaved looks for it
		id, _, _ := strings.Cut(name, ".")
		if exists(filepath.Join(dir, id+".score.txt")) || exists(filepath.Join(dir, name)) {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
			return added, err
		}
		if strings.HasSuffix(name, ".score.txt") {
			added++
		}
	}
	return added, nil
}

// localOnly serves an API only to requests addressed to this machine by name
// (localhost) or by IP. A site could otherwise point a hostname of its own at
// 127.0.0.1 (DNS rebinding): its pages would then be same-origin with the app and
// pass the Origin check.
func localOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && (allowedHost == "" || host != allowedHost) && net.ParseIP(strings.Trim(host, "[]")) == nil {
			writeJSON(w, 403, map[string]string{"error": "open the app at localhost or 127.0.0.1"})
			return
		}
		h(w, r)
	}
}

var reNumber = regexp.MustCompile(`\d{8,10}`)

var (
	reBotGame   = regexp.MustCompile(`(?m)^\s*(\d{8,10}) \(`)
	reBotPlayer = regexp.MustCompile(`(?m)^(.+)\nTime: (.+)\nDecisions: (\d+) \(([\d.]+) s/dec\)`)
)

// pastedGames reads the ids box: game numbers, or DomBot's "!match" reply, whose
// game lines start with the id. From a reply it also takes the opponent (the name
// in the "A v. B" line that isn't me) and each player's time and decisions.
func pastedGames(text, me string) (ids []string, opponent string, bot []botPlayer) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, m := range reBotGame.FindAllStringSubmatch(text, -1) {
		ids = append(ids, m[1])
	}
	if len(ids) == 0 {
		return reNumber.FindAllString(text, -1), "", nil
	}
	for _, l := range strings.Split(text, "\n") {
		if a, b, ok := strings.Cut(strings.TrimSpace(l), " v. "); ok {
			switch {
			case strings.EqualFold(a, me):
				opponent = b
			case strings.EqualFold(b, me):
				opponent = a
			}
			break
		}
	}
	for _, m := range reBotPlayer.FindAllStringSubmatch(text, -1) {
		bot = append(bot, botPlayer{Name: strings.TrimSpace(m[1]), Time: m[2], Decisions: m[3], SecPerDecision: m[4]})
	}
	return ids, opponent, bot
}

// reportLast reads how many latest games the Games page asks for: 10 unless
// it says, and no more than the server lists.
func reportLast(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 10
	}
	return min(n, 100)
}

// tabRun is a page's run in the dominion.games tab: the Games page's, which saves
// missed games, or the Scout page's.
type tabRun struct {
	Player  string   `json:"player,omitempty"` // whom the Scout page scouts
	Started string   `json:"started,omitempty"`
	Running bool     `json:"running"`
	Log     []string `json:"log"`
	Error   string   `json:"error,omitempty"`
	Can     bool     `json:"can"` // whether scry can drive the tab here
}

var (
	runMu    sync.Mutex
	loadNow  = tabRun{Log: []string{}}
	scoutNow = tabRun{Log: []string{}}
)

// startRun does work in the background and keeps what it writes. There's one run
// at a time, as there's one tab.
func startRun(run *tabRun, player string, work func(log io.Writer) error) error {
	runMu.Lock()
	defer runMu.Unlock()
	switch {
	case loadNow.Running:
		return errors.New("the Games page is loading games")
	case scoutNow.Running:
		return fmt.Errorf("the Scout page is scouting %s", scoutNow.Player)
	}
	*run = tabRun{Player: player, Started: time.Now().Format(time.RFC3339), Running: true, Log: []string{}}
	go func() {
		err := work(&runLog{run: run})
		runMu.Lock()
		defer runMu.Unlock()
		run.Running = false
		if err != nil {
			run.Error = err.Error()
			if k := len(run.Log); k > 0 && strings.HasPrefix(run.Log[k-1], "scry: ") { // a process of its own says why
				run.Error = strings.TrimPrefix(run.Log[k-1], "scry: ")
			}
		}
	}()
	return nil
}

// runLog adds the lines written to it to a run's log.
type runLog struct {
	run  *tabRun
	rest string
}

func (l *runLog) Write(b []byte) (int, error) {
	runMu.Lock()
	defer runMu.Unlock()
	lines := strings.Split(l.rest+string(b), "\n")
	l.rest = lines[len(lines)-1]
	l.run.Log = append(l.run.Log, lines[:len(lines)-1]...)
	return len(b), nil
}

func runStatus(run *tabRun) tabRun {
	runMu.Lock()
	defer runMu.Unlock()
	s := *run
	s.Log = slices.Clone(s.Log)
	s.Can = canDriveTab
	return s
}

// scoutGames reads how many of a player's games the Scout page asks for: 25
// unless it says, and no more than the server lists.
func scoutGames(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 25
	}
	return min(n, scoutList)
}

// allowGamePost lets our own pages, the dominion.games tab and the browser
// extension post games.
func allowGamePost(w http.ResponseWriter, r *http.Request) bool {
	switch o := r.Header.Get("Origin"); {
	case o == "", o == "http://"+r.Host, strings.HasPrefix(o, "chrome-extension://"):
		return true
	case o == "https://dominion.games":
		w.Header().Set("Access-Control-Allow-Origin", o)
		w.Header().Set("Vary", "Origin")
		return true
	}
	return false
}

var (
	clientMu     sync.Mutex
	cachedClient *cartographer.Client

	corpusMu    sync.Mutex
	corpusCache *corpus
)

// corpus is every saved game's features, kept until a game is added.
type corpus struct {
	client   *cartographer.Client
	games    map[string]*advisor.Digest
	account  string
	profiles map[string]*advisor.Profile
	features []*advisor.Features
	insights map[string]*advisor.Insights
}

// minProfileGames is how many saved games a player needs for a profile.
const minProfileGames = 20

// recentGames is how many latest games the published site and the extension's
// button get: as many as a dominion.games profile lists.
const recentGames = 25

// loadCorpus reads the games saved since the last read.
func loadCorpus() (*corpus, error) {
	client, err := webClient()
	if err != nil {
		return nil, err
	}
	dir, err := gamesDir("")
	if err != nil {
		return nil, err
	}
	return corpusOf(client, dir)
}

func corpusOf(client *cartographer.Client, dir string) (*corpus, error) {
	corpusMu.Lock()
	defer corpusMu.Unlock()
	var have map[string]*advisor.Digest
	if c := corpusCache; c == nil {
		have = storedDigests(client)
	} else if have = c.games; c.client != client {
		have = readDigests(have)
	}
	games, changed, err := advisor.Digests(client, dir, have)
	if err != nil {
		return nil, err
	}
	if c := corpusCache; c != nil && c.client == client && !changed {
		return c, nil
	}
	account, profiles, features := advisor.CorpusOf(client, games)
	corpusCache = &corpus{client: client, games: games, account: account, profiles: profiles, features: features, insights: map[string]*advisor.Insights{}}
	if changed {
		storeDigests(client, games)
	}
	return corpusCache, nil
}

// readDigests drops the games that couldn't be read. New client tables may read
// them; the others stay as they are, as dominion.games changes its client often.
func readDigests(games map[string]*advisor.Digest) map[string]*advisor.Digest {
	out := maps.Clone(games)
	maps.DeleteFunc(out, func(_ string, d *advisor.Digest) bool { return d.Account == "" })
	return out
}

// insights summarizes one player's saved games (default: the account that
// loaded most of them).
func insights(player string) (*advisor.Insights, error) {
	c, err := loadCorpus()
	if err != nil {
		return nil, err
	}
	if player == "" {
		player = c.account
	}
	corpusMu.Lock()
	defer corpusMu.Unlock()
	if in, ok := c.insights[player]; ok {
		return in, nil
	}
	in := advisor.Summarize(player, advisor.Of(player, c.features))
	in.Images = cardImages(in, func(name, _ string) string { return cardImageLink(name) })
	in.Ratings = cardRatings(in)
	c.insights[player] = in
	return in, nil
}

// cardImages maps the profile's kingdom cards that have an image to a URL; the
// function gets the card and its file in KingdomCreator's folder.
func cardImages(in *advisor.Insights, link func(name, rel string) string) map[string]string {
	// the page's filters list cards from fewer games than in.Cards does
	names := map[string]bool{}
	for _, c := range in.Cards {
		names[c.Card] = true
	}
	for _, g := range in.Games {
		for _, k := range g.Kingdom {
			names[k] = true
		}
	}
	out := map[string]string{}
	for name := range names {
		if rel, ok := cardImage(name); ok {
			out[name] = link(name, rel)
		}
	}
	return out
}

// webClient loads the client tables once they exist.
func webClient() (*cartographer.Client, error) {
	clientMu.Lock()
	defer clientMu.Unlock()
	if cachedClient == nil {
		c, err := loadClient()
		if err != nil {
			return nil, err
		}
		cachedClient = c
	}
	return cachedClient, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

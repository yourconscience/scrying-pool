//go:build !js || engine

package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/yourconscience/scrying-pool/scry/internal/advisor"
	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

// exportedGame is one line of the capture script's export (web/capture.js).
type exportedGame struct {
	ID       string   `json:"id"`
	Row      string   `json:"row"`      // e.g. "2026-10-09 | Nikhec: 23, gamrevinu: 32" from DomBot or the profile
	Original []string `json:"original"` // the seats' original players
	Log      string   `json:"log"`
	// the log from the second seat, which names that seat's cards, and why there's none
	Other      string `json:"other"`
	OtherError string `json:"otherError"`
	Bot        string `json:"bot"`      // lines the bot played after the load; the score screen counts them
	Decision   int    `json:"decision"` // the decision the game was loaded at
	Markers    bool   `json:"markers"`  // whether the client's decision markers were read
	Score      string `json:"score"`
	// the client's kingdom viewer, e.g. {"Cards in Supply": ["Craftsman", ...], "Loot": [...]}
	Kingdom map[string][]string `json:"kingdom"`
	Profile *gameProfile        `json:"profile"` // what a player's profile said about the game
}

// gameProfile is a game as a dominion.games profile lists it.
type gameProfile struct {
	Time    string             `json:"time"` // when it was played, e.g. "2026-10-10T23:44:12.000Z"
	Rated   bool               `json:"rated"`
	Players []string           `json:"players"`
	Levels  map[string]float64 `json:"levels"` // each player's rating level
	Scores  map[string]int     `json:"scores"`
	// who won (both players after a tie) and who resigned; a profile saved before
	// 2026-12-16 has neither
	Winners  []string `json:"winners"`
	Resigned []string `json:"resigned"`
}

// importGames saves exported games and checks each one against its score screen.
func importGames(file, dir string, minTurns int) error {
	if file == "" || file == "-" {
		return importFrom(os.Stdin, dir, minTurns)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return importFrom(f, dir, minTurns)
}

func importFrom(in io.Reader, dir string, minTurns int) error {
	dir, err := gamesDir(dir)
	if err != nil {
		return err
	}
	client, err := loadClient()
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	var pass, fail, short, kingdoms, others int
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var g exportedGame
		if err := json.Unmarshal([]byte(line), &g); err != nil {
			return fmt.Errorf("not a capture export line: %w", err)
		}
		if g.Log == "" && len(g.Kingdom) > 0 { // only the kingdom, for a game saved before it was read
			if err := addKingdom(dir, g.ID, g.Kingdom); err != nil {
				fmt.Fprintf(progress, "SKIP  %s: %v\n", g.ID, err)
				continue
			}
			kingdoms++
			fmt.Fprintf(progress, "KINGDOM %s\n", g.ID)
			continue
		}
		if g.Log == "" && g.Other != "" { // only the second seat, for a game saved from the first
			named, err := addOther(client, dir, g.ID, g.Other)
			if err != nil {
				fmt.Fprintf(progress, "SKIP  %s: second seat: %v\n", g.ID, err)
				continue
			}
			others++
			fmt.Fprintf(progress, "OTHER %s: %d lines now name their cards\n", g.ID, named)
			continue
		}
		r, saved, err := saveGame(client, dir, g, minTurns)
		if err != nil {
			return err
		}
		if !saved {
			short++
			fmt.Fprintf(progress, "SHORT %s: a player had %d turns, skipped (%s)\n", g.ID, r.MinTurns, g.Row)
			continue
		}
		if r.OK() {
			pass++
			fmt.Fprintf(progress, "PASS  %s: %d lines, turns %v (%s)\n", g.ID, r.Lines, r.Turns, g.Row)
		} else {
			fail++
			fmt.Fprintf(progress, "FAIL  %s: %s (%s)\n", g.ID, strings.Join(r.Problems, "; "), g.Row)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	fmt.Fprintf(progress, "%d passed, %d failed, %d short games skipped, %d kingdoms added, %d second seats merged; files in %s\n", pass, fail, short, kingdoms, others, dir)
	return nil
}

// addKingdom writes the kingdom lines into a saved game's score file, replacing old ones.
func addKingdom(dir, id string, groups map[string][]string) error {
	return replaceHeaders(dir, id, []string{"kingdom", "landscapes", "other cards"}, kingdomLines(groups))
}

// addProfile writes what a profile said about a saved game (when it was played,
// whether it was rated, both levels, who won and who resigned) into its score file,
// replacing old lines. A profile without the result leaves a saved one alone.
func addProfile(dir, id string, p *gameProfile) error {
	keys := []string{"played", "rated", "levels"}
	if len(p.Winners) > 0 {
		keys = append(keys, "winner", "resigned")
	}
	return replaceHeaders(dir, id, keys, profileLines(p))
}

// replaceHeaders drops a saved game's "# key: ..." lines for keys and adds lines
// (each ending in a newline) after the other header lines.
func replaceHeaders(dir, id string, keys []string, lines string) error {
	if !reGameID.MatchString(id) {
		return fmt.Errorf("bad game id %q", id)
	}
	path := filepath.Join(dir, id+".score.txt")
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("game not saved: %w", err)
	}
	var head, rest []string
	all := strings.Split(string(b), "\n")
	for i, l := range all {
		if !strings.HasPrefix(l, "# ") {
			rest = all[i:]
			break
		}
		if !slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(l, "# "+k+": ") }) {
			head = append(head, l)
		}
	}
	out := strings.Join(head, "\n") + "\n" + lines + strings.Join(rest, "\n")
	if out == string(b) {
		return nil // unchanged: keep the file's time, which the corpus cache goes by
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

// bothSeatsLine is the score file's line for a log merged from both seats.
func bothSeatsLine(named int) string {
	return fmt.Sprintf("# both seats: %d lines named from the second seat\n", named)
}

// addOther merges a saved game's log with its log from the second seat.
func addOther(client *cartographer.Client, dir, id, other string) (int, error) {
	if !reGameID.MatchString(id) {
		return 0, fmt.Errorf("bad game id %q", id)
	}
	base := filepath.Join(dir, id)
	log, err := os.ReadFile(base + ".log")
	if err != nil {
		return 0, fmt.Errorf("game not saved: %w", err)
	}
	score, err := os.ReadFile(base + ".score.txt")
	if err != nil {
		return 0, fmt.Errorf("game not saved: %w", err)
	}
	bot, _ := os.ReadFile(base + ".bot.log")
	merged, named, err := mergeSeats(string(log), other)
	if err == nil {
		if m := client.Check(merged+string(bot), string(score)); !m.OK() && client.Check(string(log)+string(bot), string(score)).OK() {
			err = fmt.Errorf("the merged log fails the check: %s", strings.Join(m.Problems, "; "))
		}
	}
	if err != nil { // marked, so the nightly run doesn't load it again; collect GAME still does
		return 0, cmp.Or(replaceHeaders(dir, id, []string{"both seats"}, "# both seats: not merged: "+strings.ReplaceAll(err.Error(), "\n", " ")+"\n"), err)
	}
	if err := os.WriteFile(base+".log", []byte(merged), 0o644); err != nil {
		return 0, err
	}
	return named, replaceHeaders(dir, id, []string{"both seats"}, bothSeatsLine(named))
}

// profileLines are the score file's lines for what a profile said about the game.
func profileLines(p *gameProfile) string {
	if p == nil || p.Time == "" {
		return ""
	}
	out := fmt.Sprintf("# played: %s\n# rated: %v\n", p.Time, p.Rated)
	if len(p.Levels) > 0 { // unknown in a browser extension save whose log header lacks them
		var levels []string
		for _, name := range p.Players {
			levels = append(levels, fmt.Sprintf("%s %.2f", name, p.Levels[name]))
		}
		out += fmt.Sprintf("# levels: %s\n", strings.Join(levels, " / "))
	}
	if len(p.Winners) > 0 {
		out += fmt.Sprintf("# winner: %s\n", strings.Join(p.Winners, " / "))
	}
	if len(p.Resigned) > 0 {
		out += fmt.Sprintf("# resigned: %s\n", strings.Join(p.Resigned, " / "))
	}
	return out
}

var reGameID = regexp.MustCompile(`^\d{1,12}$`)

// saveGame checks one exported game against its score screen and writes
// <id>.log, <id>.score.txt and, when the bot played on, <id>.bot.log. A log from
// the second seat is merged into <id>.log when the result passes the same check.
// Games where a player had fewer than minTurns turns aren't saved.
func saveGame(client *cartographer.Client, dir string, g exportedGame, minTurns int) (r cartographer.CheckResult, saved bool, err error) {
	if !reGameID.MatchString(g.ID) {
		return r, false, fmt.Errorf("bad game id %q", g.ID)
	}
	score := "# row: " + g.Row + "\n# original players: " + strings.Join(g.Original, " / ") + "\n"
	if g.Markers {
		score += fmt.Sprintf("# loaded at decision %d; bot lines cut: %d\n", g.Decision, strings.Count(g.Bot, "\n"))
	}
	score += profileLines(g.Profile)
	score += kingdomLines(g.Kingdom)
	body := g.Score
	r = client.Check(g.Log+g.Bot, score+body)
	if r.MinTurns < minTurns {
		return r, false, nil
	}
	log := g.Log
	if g.OtherError != "" {
		fmt.Fprintf(progress, "NOTE  %s: not loaded from the second seat: %s\n", g.ID, g.OtherError)
	}
	if g.Other != "" {
		merged, named, err := mergeSeats(g.Log, g.Other)
		if err == nil {
			if m := client.Check(merged+g.Bot, score+body); m.OK() || !r.OK() {
				log, r = merged, m
				score += bothSeatsLine(named)
			} else {
				err = fmt.Errorf("the merged log fails the check: %s", strings.Join(m.Problems, "; "))
			}
		}
		if err != nil {
			fmt.Fprintf(progress, "NOTE  %s: second seat not merged: %v\n", g.ID, err)
		}
	}
	score += body
	if err := os.WriteFile(filepath.Join(dir, g.ID+".log"), []byte(log), 0o644); err != nil {
		return r, false, err
	}
	if g.Bot != "" {
		if err := os.WriteFile(filepath.Join(dir, g.ID+".bot.log"), []byte(g.Bot), 0o644); err != nil {
			return r, false, err
		}
	}
	return r, true, os.WriteFile(filepath.Join(dir, g.ID+".score.txt"), []byte(score), 0o644)
}

// kingdomLines writes the kingdom viewer's groups as "# kingdom: ...",
// "# landscapes: ..." and "# other cards: ..." lines for the score file.
func kingdomLines(groups map[string][]string) string {
	var names []string
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	var kingdom, landscapes, other []string
	for _, name := range names {
		switch {
		case name == "Cards in Supply":
			kingdom = groups[name]
		case strings.HasPrefix(name, "Events"): // "Events, Landmarks, Projects, Ways, ..."
			landscapes = append(landscapes, groups[name]...)
		default:
			other = append(other, groups[name]...)
		}
	}
	var out string
	for _, l := range []struct {
		key   string
		cards []string
	}{{"kingdom", kingdom}, {"landscapes", landscapes}, {"other cards", other}} {
		if len(l.cards) > 0 {
			out += "# " + l.key + ": " + strings.Join(l.cards, ", ") + "\n"
		}
	}
	return out
}

// gamesDir is where saved games live: dir, or <user config>/scrying-pool/games.
func gamesDir(dir string) (string, error) {
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "scrying-pool", "games")
	}
	return dir, os.MkdirAll(dir, 0o755)
}

func loadClient() (*cartographer.Client, error) {
	cpath := cartographer.DefaultClientPath()
	if cpath == "" {
		return nil, errors.New("Scrying Pool hasn't seen your dominion.games client yet: open or reload dominion.games with the extension on")
	}
	return cartographer.LoadClient(cpath)
}

var reClientVersion = regexp.MustCompile(`^[\w.]+$`) // it goes into a file name

// saveClient stores client tables, as the extension reads them from the
// dominion.games page.
func saveClient(b []byte) (client *cartographer.Client, path string, err error) {
	if client, err = cartographer.ParseClient(b); err != nil {
		return nil, "", fmt.Errorf("not client tables: %w", err)
	}
	if !reClientVersion.MatchString(client.Version) {
		return nil, "", fmt.Errorf("bad client version %q", client.Version)
	}
	dir, err := cartographer.ClientDir()
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	path = filepath.Join(dir, "webclient-"+client.Version+".json")
	// a half-written file under the final name would pass for this version's tables
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		os.Remove(path + ".tmp")
		return nil, "", err
	}
	return client, path, os.Rename(path+".tmp", path)
}

// checkGames runs the cartographer check on saved logs: each <id>.log with its
// <id>.score.txt, from a folder (default: the saved games) or a list of files.
// priorScores reads final scores from a saved DomBot !prior list:
// [{"id": "184479482", "result": "Nikhec: 23, gamrevinu: 32"}, ...].
func priorScores(path string) (map[string]map[string]int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID     string `json:"id"`
		Result string `json:"result"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, err
	}
	out := map[string]map[string]int{}
	for _, r := range rows {
		if sc, ok := advisor.ResultScores(r.Result); ok {
			out[r.ID] = sc
		}
	}
	return out, nil
}

func checkGames(args []string, priorPath string) error {
	var prior map[string]map[string]int
	if priorPath != "" {
		var err error
		if prior, err = priorScores(priorPath); err != nil {
			return err
		}
	}
	client, err := loadClient()
	if err != nil {
		return err
	}
	var logs []string
	if len(args) == 0 {
		dir, err := gamesDir("")
		if err != nil {
			return err
		}
		args = []string{dir}
	}
	for _, a := range args {
		if st, err := os.Stat(a); err == nil && st.IsDir() {
			found, _ := filepath.Glob(filepath.Join(a, "*.log"))
			for _, f := range found {
				if !strings.HasSuffix(f, ".bot.log") {
					logs = append(logs, f)
				}
			}
		} else {
			logs = append(logs, a)
		}
	}
	var pass, fail, noScore, scored, scoreFail int
	for _, lp := range logs {
		id := strings.TrimSuffix(filepath.Base(lp), ".log")
		b, err := os.ReadFile(lp)
		if err != nil {
			return err
		}
		sb, err := os.ReadFile(strings.TrimSuffix(lp, ".log") + ".score.txt")
		if err != nil {
			noScore++
			continue
		}
		bot, _ := os.ReadFile(strings.TrimSuffix(lp, ".log") + ".bot.log") // the score screen counts the bot's moves
		r := client.Check(string(b)+string(bot), string(sb))
		problems := r.Problems
		final, ok := prior[id]
		if !ok {
			final, ok = advisor.RowScores(advisor.Header(string(sb), "row"))
		}
		if ok {
			scored++
			_, sp := client.CheckScore(string(b), string(sb), final)
			problems = append(problems, sp...)
			if len(sp) > 0 {
				scoreFail++
			}
		}
		if len(problems) == 0 {
			pass++
		} else {
			fail++
			fmt.Fprintf(progress, "FAIL %s: %s\n", id, strings.Join(problems, "; "))
		}
	}
	fmt.Fprintf(progress, "%d passed, %d failed, %d without a score screen (of %d logs)\n", pass, fail, noScore, len(logs))
	if scored > 0 {
		fmt.Fprintf(progress, "final scores: %d of %d games match the known scores\n", scored-scoreFail, scored)
	}
	return nil
}

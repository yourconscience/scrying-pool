//go:build !js || engine

package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yourconscience/scrying-pool/scry/internal/advisor"
)

// lastGames narrows collect to the N latest games, against one player if Against says.
type lastGames struct {
	N       int
	Against string
}

func (l lastGames) pick(ids []string, players map[string][]string) []string {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(b, a)) }) // same-length ids sort as numbers
	var out []string
	for _, id := range ids {
		if len(out) < l.N && (l.Against == "" || slices.ContainsFunc(players[id], func(p string) bool { return strings.EqualFold(p, l.Against) })) {
			out = append(out, id)
		}
	}
	return out
}

// collect saves your latest finished games from dominion.games, or just the games
// in ids, or just the latest that last names, from both seats. It drives the
// dominion.games tab with the capture script, and imports the games not saved in
// dir yet. It goes back to the lobby by itself; see captureTab for what stops it.
func collect(dir string, minTurns int, budget, since time.Duration, ids []string, last lastGames) (err error) {
	if dir, err = gamesDir(dir); err != nil {
		return err
	}
	t, done, err := captureTab()
	if err != nil {
		return err
	}
	defer done()
	var todo []string
	rows := map[string]string{}
	if len(ids) > 0 {
		// just these games: unrated ones, such as league matches, are on no list
		// the server gives; a manifest that names one gives its row
		named, err := manifestGames(dir)
		if err != nil {
			return err
		}
		for _, g := range ids {
			if _, err := os.Stat(filepath.Join(dir, g+".log")); os.IsNotExist(err) && !slices.Contains(todo, g) {
				todo = append(todo, g)
			}
		}
		for _, g := range named {
			if slices.Contains(todo, g.ID) {
				rows[g.ID] = g.Date + " | " + g.Result
			}
		}
		fmt.Fprintf(progress, "%d of %d games not saved\n", len(todo), len(ids))
	} else {
		var latest struct {
			Me       string                  `json:"me"`
			IDs      []string                `json:"ids"`
			Profiles map[string]*gameProfile `json:"profiles"`
			Players  map[string][]string     `json:"players"`
		}
		if err := t.call(&latest, time.Minute, "latest"); err != nil {
			return err
		}
		// games saved before collect kept who won, or saved by the browser extension
		for id, p := range latest.Profiles {
			if err := addProfile(dir, id, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		if last.N > 0 {
			latest.IDs = last.pick(latest.IDs, latest.Players)
		}
		for _, g := range latest.IDs {
			if _, err := os.Stat(filepath.Join(dir, g+".log")); os.IsNotExist(err) {
				todo = append(todo, g)
			}
		}
		fmt.Fprintf(progress, "%s: %d latest games, %d not saved\n", latest.Me, len(latest.IDs), len(todo))
		// with since, also the games an older list names that were never loaded,
		// each with its row so it keeps its date and scores
		if since > 0 {
			old, err := neverLoaded(dir, time.Now().Add(-since))
			if err != nil {
				return err
			}
			for _, g := range old {
				if _, err := os.Stat(filepath.Join(dir, g.ID+".log")); os.IsNotExist(err) && !slices.Contains(todo, g.ID) {
					todo = append(todo, g.ID)
					rows[g.ID] = g.Date + " | " + g.Result
				}
			}
			fmt.Fprintf(progress, "%d older games never loaded since %s\n", len(rows), time.Now().Add(-since).Format("2006-01-02"))
		}
	}
	if len(todo) == 0 {
		return nil
	}
	if len(rows) > 0 {
		if err := t.call(nil, time.Minute, "noteRows", rows); err != nil {
			return err
		}
	}

	opts := captureOpts{Mode: "both", Alone: true, Retry: len(ids) > 0} // a game you name is tried again
	if err := captureGames(t, todo, dir, minTurns, budget, opts); err != nil {
		return err
	}
	if len(ids) > 0 {
		var missing []string
		for _, g := range todo {
			if _, err := os.Stat(filepath.Join(dir, g+".log")); os.IsNotExist(err) {
				missing = append(missing, g)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("%d of %d games not saved: %s", len(missing), len(todo), strings.Join(missing, ", "))
		}
	}
	return nil
}

// collectOther loads saved games again from the second seat and merges the logs,
// so they name both players' cards: the games in ids, or your n latest saved games
// that lack it. A game the server can't replay from there is marked and left alone.
func collectOther(dir string, budget time.Duration, n int, ids []string) (err error) {
	if dir, err = gamesDir(dir); err != nil {
		return err
	}
	t, done, err := captureTab()
	if err != nil {
		return err
	}
	defer done()
	todo := slices.Clone(ids)
	if len(todo) == 0 {
		var me string
		if err := t.call(&me, time.Minute, "myName"); err != nil {
			return err
		}
		if todo, err = lackOtherSeat(dir, me, n); err != nil {
			return err
		}
		fmt.Fprintf(progress, "%s: %d saved games to load from the second seat\n", me, len(todo))
	}
	if len(todo) == 0 {
		return nil
	}
	if err := captureGames(t, todo, dir, 1, budget, captureOpts{Mode: "other", Alone: true, Retry: len(ids) > 0}); err != nil {
		return err
	}
	keys := make([]string, len(todo))
	for i, g := range todo {
		keys[i] = g + "+other"
	}
	var by map[string][]string
	if err := t.call(&by, time.Minute, "outcome", keys); err != nil {
		return err
	}
	for _, g := range by["server"] {
		g, _, _ = strings.Cut(g, "+")
		if err := replaceHeaders(dir, g, []string{"both seats"}, "# both seats: the server can't replay it from the second seat\n"); err != nil {
			return err
		}
	}
	return nil
}

// lackOtherSeat lists up to n of me's saved games, latest first, whose score files
// don't say the second seat was tried.
func lackOtherSeat(dir, me string, n int) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.score.txt"))
	if err != nil {
		return nil, err
	}
	id := func(f string) string { return strings.TrimSuffix(filepath.Base(f), ".score.txt") }
	slices.SortFunc(files, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(id(b)), len(id(a))), cmp.Compare(id(b), id(a))) // same-length ids sort as numbers
	})
	var out []string
	for _, f := range files {
		if len(out) == n {
			break
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		score := string(b)
		if advisor.Header(score, "both seats") == "" && slices.Contains(strings.Split(advisor.Header(score, "original players"), " / "), me) {
			out = append(out, id(f))
		}
	}
	return out, nil
}

// manifestGame is a game a manifest-*.json in the games folder lists: DomBot's
// !prior for the player, with what became of each game.
type manifestGame struct {
	ID     string `json:"id"`
	Date   string `json:"date"`   // "2026-Sep-30"
	Result string `json:"result"` // "gamrevinu: 28, Wtrrch: 24"
	Status string `json:"status"` // saved, not-tried, server-error, afk, capture-error
}

// neverLoaded lists the manifests' games that were never tried, played on or after from.
func neverLoaded(dir string, from time.Time) ([]manifestGame, error) {
	all, err := manifestGames(dir)
	if err != nil {
		return nil, err
	}
	var out []manifestGame
	for _, g := range all {
		if d, err := time.Parse("2006-Jan-02", g.Date); err == nil && g.Status == "not-tried" && !d.Before(from.Truncate(24*time.Hour)) {
			out = append(out, g)
		}
	}
	return out, nil
}

// manifestGames lists the games of the games folder's manifests.
func manifestGames(dir string) ([]manifestGame, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "manifest-*.json"))
	var out []manifestGame
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var m struct {
			Games []manifestGame `json:"games"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, m.Games...)
	}
	return out, nil
}

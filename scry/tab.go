//go:build !js || engine

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// A tab is a dominion.games tab with the capture script (web/capture.js) in it. A
// program on a Mac reaches it with AppleScript (applescript.go), the extension
// through its content script (engine.go). Each has findTab, which finds the tab
// that's logged in, and the tab's send and revive.

// errNoScript is send's answer when the tab was reloaded: the script is gone.
var errNoScript = errors.New("the dominion.games tab was reloaded")

// progress is where a run says what it's doing.
var progress io.Writer = os.Stdout

// call runs a method of the capture script in the tab and reads its answer into out.
func (t tab) call(out any, wait time.Duration, method string, args ...any) error {
	b, err := json.Marshal(append([]any{}, args...))
	if err != nil {
		return err
	}
	res, err := t.send(method, b, wait)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(res, out)
}

// captureTab finds the logged-in tab and takes it back to the lobby from a table
// or a game (the script's toLobby). It fails when another player is there. done
// closes a tab it opened.
func captureTab() (t tab, done func(), err error) {
	if t, done, err = findTab(); err != nil {
		return t, done, err
	}
	if err = t.ready(); err != nil {
		done()
		done = func() {}
	}
	return t, done, err
}

func (t tab) ready() error {
	var state string
	if err := t.call(&state, 2*time.Minute, "ready"); err != nil {
		return err
	}
	switch state {
	case "":
		return nil
	case "running":
		return errors.New("a capture is already running in the dominion.games tab")
	case "game":
		return errors.New("you're in a game against another player on dominion.games; finish it and try again")
	case "table":
		return errors.New("another player is at your table on dominion.games; leave it and try again")
	}
	return errors.New("couldn't leave the table on dominion.games; leave it and try again")
}

// captureOpts are the options of the capture script's run.
type captureOpts struct {
	Mode  string `json:"mode,omitempty"` // "both" seats, or the "other" seat of a saved game
	Retry bool   `json:"retry,omitempty"`
	Alone bool   `json:"alone"`
}

// stopLoading, when set, is asked between polls whether the run should stop after
// the game it's on; stopped says that it did.
var (
	stopLoading func() bool
	stopped     bool
)

// captureGames loads games in the tab with the capture script and imports the
// ones it saved into dir. Their metas (date, scores, levels) should be noted in
// the tab already.
func captureGames(t tab, todo []string, dir string, minTurns int, budget time.Duration, opts captureOpts) error {
	// run skips games the tab finished earlier (saved, AFK, or ones the server
	// can't load) and sets aside a queue left from an earlier run
	if err := t.call(nil, time.Minute, "run", todo, opts); err != nil {
		return err
	}
	keys := slices.Clone(todo) // what the tab keeps each game's result under
	if opts.Mode == "other" {
		for i := range keys {
			keys[i] += "+other"
		}
	}
	var status struct {
		Running bool     `json:"running"`
		Error   string   `json:"lastError"`
		Fresh   []string `json:"fresh"` // finished games not imported this run yet
	}
	// each tick reads the run and the games finished since the last one, which go
	// to the games folder at once: a run that dies keeps what it loaded
	taken := map[string]bool{} // keys already imported this run
	for t0, lost, failed := time.Now(), 0, 0; ; time.Sleep(20 * time.Second) {
		rest := slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return taken[k] })
		err := t.call(&status, time.Minute, "poll", rest)
		if errors.Is(err, errNoScript) { // the script is gone, the queue it stored isn't
			if lost++; lost > 5 {
				return fmt.Errorf("the dominion.games tab was reloaded %d times; try again once it stays put", lost)
			}
			fmt.Fprintln(progress, "the dominion.games tab was reloaded; going on from where it was")
			if err := t.revive(); err != nil {
				return err
			}
			if err := t.ready(); err != nil {
				return err
			}
			if err := t.call(nil, time.Minute, "resume"); err != nil {
				return err
			}
			continue
		}
		if err != nil { // a tab that reloads mid-call doesn't answer: ask again
			if failed++; failed > 3 {
				return err
			}
			continue
		}
		recs, err := freshRecords(t, status.Fresh)
		if err != nil { // the same reload, between the poll and the records
			if failed++; failed > 3 {
				return err
			}
			continue
		}
		failed = 0
		if len(recs) > 0 {
			if err := importFrom(bytes.NewReader(slices.Concat(recs...)), dir, minTurns); err != nil {
				return err
			}
		}
		for _, k := range status.Fresh {
			taken[k] = true
		}
		if !status.Running {
			break
		}
		if !stopped && stopLoading != nil && stopLoading() {
			stopped = true
			fmt.Fprintln(progress, "you're back: stopping after this game")
			t.call(nil, time.Minute, "stop")
		}
		if time.Since(t0) > budget {
			t.call(nil, time.Minute, "stop")
			budget += 10 * time.Minute // the game it's on finishes
		}
	}
	if status.Error != "" {
		fmt.Fprintln(progress, "the capture stopped:", status.Error)
	}

	var by map[string][]string
	if err := t.call(&by, time.Minute, "outcome", keys); err != nil {
		return err
	}
	for s, gs := range by {
		if s != "ok" {
			fmt.Fprintf(progress, "%d %s: %s\n", len(gs), s, strings.Join(gs, ", "))
		}
	}
	return nil
}

// freshRecords reads the tab's games with these keys, a few at a time.
func freshRecords(t tab, keys []string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	for part := range slices.Chunk(keys, 10) {
		var recs []json.RawMessage
		if err := t.call(&recs, time.Minute, "records", part); err != nil {
			return nil, err
		}
		for _, r := range recs {
			all = append(all, append(r, '\n')) // importFrom reads one a line
		}
	}
	return all, nil
}

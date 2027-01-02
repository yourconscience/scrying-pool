//go:build js && engine

// The extension's build: the app's API, answered to the extension's pages inside
// the browser (extension/engine.js) instead of over HTTP. Its files are in the
// browser's storage (extension/fs.js).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall/js"
	"time"

	"github.com/yourconscience/scrying-pool/scry/internal/advisor"
	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

func main() {
	mux := http.NewServeMux()
	apiRoutes(mux)
	// scryRequest(method, path, body, done(status, type, body))
	js.Global().Set("scryRequest", js.FuncOf(func(_ js.Value, a []js.Value) any {
		method, path, body, done := a[0].String(), a[1].String(), a[2].String(), a[3]
		go func() {
			r := answer{code: 200, header: http.Header{}}
			func() {
				defer func() {
					if p := recover(); p != nil {
						r = answer{code: 500, header: http.Header{}}
						writeJSON(&r, 500, map[string]string{"error": fmt.Sprint(p)})
					}
				}()
				req, err := http.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
				if err != nil {
					writeJSON(&r, 400, map[string]string{"error": err.Error()})
					return
				}
				req.Header.Set("Content-Type", "application/json")
				mux.ServeHTTP(&r, req)
			}()
			done.Invoke(r.code, r.header.Get("Content-Type"), r.body.String())
		}()
		return nil
	}))
	js.Global().Call("scryReady")
	select {}
}

type answer struct {
	code   int
	header http.Header
	body   bytes.Buffer
}

func (a *answer) Header() http.Header         { return a.header }
func (a *answer) WriteHeader(code int)        { a.code = code }
func (a *answer) Write(b []byte) (int, error) { return a.body.Write(b) }

// tab is a browser tab, by the browser's id. The capture script is in every
// dominion.games tab as a content script.
type tab struct{ id int }

const canDriveTab = true

// ask calls a function of engine.js whose last argument takes the answer as JSON.
func ask(wait time.Duration, name string, args ...any) (json.RawMessage, error) {
	got := make(chan string, 1)
	var done js.Func
	done = js.FuncOf(func(_ js.Value, a []js.Value) any {
		got <- a[0].String()
		done.Release()
		return nil
	})
	js.Global().Call(name, append(args, done)...)
	select {
	case s := <-got:
		var r struct {
			OK    json.RawMessage `json:"ok"`
			Gone  bool            `json:"gone"`
			Error string          `json:"error"`
		}
		if err := json.Unmarshal([]byte(s), &r); err != nil {
			return nil, err
		}
		if r.Gone {
			return nil, errNoScript
		}
		if r.Error != "" {
			return nil, fmt.Errorf("dominion.games: %s", r.Error)
		}
		return r.OK, nil
	case <-time.After(wait):
		return nil, fmt.Errorf("dominion.games didn't answer in %v", wait)
	}
}

func (t tab) send(method string, args []byte, wait time.Duration) (json.RawMessage, error) {
	return ask(wait, "scryTab", t.id, method, string(args))
}

type tabState struct{ In, Game, Table bool }

// findTab finds the dominion.games tab that's logged in; only one is.
func findTab() (t tab, done func(), err error) {
	done = func() {}
	res, err := ask(10*time.Second, "scryTabs")
	if err != nil {
		return t, done, err
	}
	var ids []int
	if err := json.Unmarshal(res, &ids); err != nil {
		return t, done, err
	}
	if len(ids) == 0 {
		return t, done, errors.New("open dominion.games in this browser, log in and try again")
	}
	answered := false
	for _, id := range ids {
		var st tabState
		if (tab{id}).call(&st, 10*time.Second, "state") != nil {
			continue
		}
		answered = true
		if st.In || st.Game || st.Table {
			return tab{id}, done, nil
		}
	}
	if !answered {
		return t, done, errors.New("reload the dominion.games tab and try again")
	}
	return t, done, errors.New("dominion.games isn't logged in; log in there and try again")
}

// revive waits for a reloaded tab to be logged in again.
func (t tab) revive() error {
	for t0 := time.Now(); time.Since(t0) < 2*time.Minute; time.Sleep(3 * time.Second) {
		var st tabState
		if t.call(&st, 10*time.Second, "state") == nil && (st.In || st.Game || st.Table) {
			return nil
		}
	}
	return errors.New("dominion.games isn't logged in; log in there and try again")
}

func loadInTab(log io.Writer, dir string, last int, opponent string, ids []string) error {
	progress = log
	pick := lastGames{N: last, Against: opponent}
	if len(ids) > 0 {
		pick = lastGames{}
	}
	return collect(dir, 3, time.Hour, 0, ids, pick)
}

// The extension can't tell whether you're at the computer.
func autoLoad() *bool        { return nil }
func setAutoLoad(bool) error { return nil }

func scoutInTab(log io.Writer, player, dir string, n int) error {
	progress = log
	return scoutFetch(player, dir, n, 3, time.Hour)
}

// The digests of the saved games are kept between sessions, for this build.
type digestFile struct {
	Build  string                     `json:"build"`
	Client string                     `json:"client"` // the version of the client tables
	Games  map[string]*advisor.Digest `json:"games"`
}

func digestPath() (path string) {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "scrying-pool", "digests.json")
}

func storedDigests(client *cartographer.Client) map[string]*advisor.Digest {
	var f digestFile
	if b, err := os.ReadFile(digestPath()); err != nil || json.Unmarshal(b, &f) != nil || f.Build != os.Getenv("SCRY_BUILD") {
		return nil
	}
	if f.Client != client.Version {
		return readDigests(f.Games)
	}
	return f.Games
}

func storeDigests(client *cartographer.Client, games map[string]*advisor.Digest) {
	if b, err := json.Marshal(digestFile{os.Getenv("SCRY_BUILD"), client.Version, games}); err == nil {
		os.WriteFile(digestPath(), b, 0o644)
	}
}

//go:build !js

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// browserApp is the macOS app that has your dominion.games tab: Brave, or the one
// SCRY_BROWSER names, e.g. "Aside". It needs Chrome's AppleScript commands.
func browserApp() string { return cmp.Or(os.Getenv("SCRY_BROWSER"), "Brave Browser") }

// browserName is browserApp in messages: "Brave".
func browserName() string { return strings.TrimSuffix(browserApp(), " Browser") }

// lobby is what the page shows: whether you're logged in and whether you're at a table.
type lobby struct{ In, Game, Table bool }

// braveScript opens, finds and closes browserApp's tabs and runs JavaScript in them:
//
//	open URL | find URL-PREFIX (the tabs' ids, comma-separated) | close TAB-ID | js TAB-ID CODE
//
// The browser runs the code in an isolated world, which sees the page but not its
// variables; tab.page reaches those through a script element.
const braveScript = `on run argv
	set cmd to item 1 of argv
	tell application "BROWSER"
		if cmd is "open" then
			if (count of windows) is 0 then make new window
			set t to make new tab at end of tabs of window 1 with properties {URL:item 2 of argv}
			return id of t as text
		end if
		set found to {}
		repeat with w in windows
			repeat with t in tabs of w
				if cmd is "find" then
					if URL of t starts with item 2 of argv then set end of found to (id of t as text)
				else if (id of t as text) is item 2 of argv then
					if cmd is "close" then
						close t
						return ""
					end if
					return execute t javascript (item 3 of argv)
				end if
			end repeat
		end repeat
	end tell
	if cmd is "find" then
		set AppleScript's text item delimiters to ","
		return found as text
	end if
	error "the dominion.games tab was closed"
end run`

// brave runs braveScript. A call that hangs is most likely waiting on macOS asking
// whether this program may control the browser.
func brave(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// the script and its arguments go in through stdin: arguments show in ps,
	// and the login's carry the password
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a) + `"`
	}
	app := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(browserApp())
	script := strings.NewReplacer("on run argv", "on main(argv)", "end run", "end main", "BROWSER", app).Replace(braveScript) +
		"\nmain({" + strings.Join(quoted, ", ") + "})"
	cmd := exec.CommandContext(ctx, "osascript")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	s := strings.TrimSuffix(string(out), "\n")
	if err != nil {
		if strings.Contains(s, "Allow JavaScript from Apple Events") || strings.Contains(s, "JavaScript through AppleScript is turned off") {
			return "", fmt.Errorf("turn on View > Developer > Allow JavaScript from Apple Events in %s", browserName())
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("%[1]s didn't answer in 2 min: macOS may be asking whether the program that started scry may control %[1]s (System Settings > Privacy & Security > Automation)", browserName())
		}
		return "", fmt.Errorf("osascript: %v: %s", err, s)
	}
	return s, nil
}

// tab is a dominion.games tab in the browser.
type tab struct{ id string }

// js runs code in the tab's isolated world and returns its value, which should be a string.
func (t tab) js(code string) (string, error) { return brave("js", t.id, code) }

// page runs code, the body of an async function, in the page's own world and
// returns its value as JSON. The value comes back through a data attribute.
func (t tab) page(code string, wait time.Duration) (json.RawMessage, error) {
	body := `(async () => { const d = document.documentElement; try { const v = await (async () => {` + code + `
})(); d.dataset.scryOut = JSON.stringify({ ok: v === undefined ? null : v }); } catch (e) { d.dataset.scryOut = JSON.stringify({ error: String((e && e.message) || e) }); } })();`
	src, _ := json.Marshal(body)
	start := `(() => { const d = document.documentElement; delete d.dataset.scryOut; const s = document.createElement("script"); s.textContent = ` + string(src) + `; d.append(s); s.remove(); return "started"; })()`
	if _, err := t.js(start); err != nil {
		return nil, err
	}
	for t0 := time.Now(); ; time.Sleep(500 * time.Millisecond) {
		out, err := t.js(`document.documentElement.dataset.scryOut || ""`)
		if err != nil {
			return nil, err
		}
		if out != "" {
			var r struct {
				OK    json.RawMessage `json:"ok"`
				Error string          `json:"error"`
			}
			if err := json.Unmarshal([]byte(out), &r); err != nil {
				return nil, fmt.Errorf("dominion.games answered %.80q: %w", out, err)
			}
			if r.Error != "" {
				return nil, fmt.Errorf("dominion.games: %s", r.Error)
			}
			return r.OK, nil
		}
		if time.Since(t0) > wait {
			return nil, fmt.Errorf("dominion.games didn't answer in %v", wait)
		}
	}
}

func (t tab) lobby() (st lobby, err error) {
	out, err := t.js(lobbyState)
	if err == nil {
		err = json.Unmarshal([]byte(out), &st)
	}
	return st, err
}

const lobbyState = `(() => {
	const shown = (t) => [...document.querySelectorAll("*")].some((e) => e.offsetParent !== null && e.textContent.trim() === t && ![...e.children].some((c) => c.textContent.trim() === t));
	return JSON.stringify({ in: shown("Logout"), game: !!document.querySelector(".log-scroll-container"), table: shown("Leave Table") });
})()`

// login fills the dominion.games login form in the tab with the account and
// password the macOS keychain keeps for "dominion.games", which you add once:
//
//	security add-generic-password -s dominion.games -a NAME -w
//
// It doesn't kick another session: when the server offers to, the tab stays
// logged out and the caller stops.
func (t tab) login() error {
	attrs, err := exec.Command("security", "find-generic-password", "-s", "dominion.games").CombinedOutput()
	m := regexp.MustCompile(`"acct"<blob>="([^"]*)"`).FindSubmatch(attrs)
	if err != nil || m == nil {
		return fmt.Errorf("dominion.games isn't logged in in %s, and the keychain has no dominion.games password to log in with", browserName())
	}
	pw, err := exec.Command("security", "find-generic-password", "-s", "dominion.games", "-w").Output()
	if err != nil {
		return fmt.Errorf("reading the dominion.games password from the keychain: %v", err)
	}
	user, _ := json.Marshal(string(m[1]))
	pass, _ := json.Marshal(strings.TrimSuffix(string(pw), "\n"))
	code := `(() => { const u = document.querySelector("input[name=username]"), p = document.querySelector("input[name=password][type=password]"), b = document.querySelector("input[type=submit]");
if (!u || !p || !b) return "no form";
const set = (e, v) => { e.value = v; e.dispatchEvent(new Event("input", { bubbles: true })); e.dispatchEvent(new Event("change", { bubbles: true })); };
set(u, ` + string(user) + `); set(p, ` + string(pass) + `); b.click(); return "sent"; })()`
	// the form shows once the client has loaded
	for t0 := time.Now(); ; time.Sleep(3 * time.Second) {
		out, err := t.js(code)
		if err != nil {
			return err
		}
		if out == "sent" {
			return nil
		}
		if time.Since(t0) > 30*time.Second {
			return fmt.Errorf("dominion.games isn't logged in in %s, and its login form didn't show", browserName())
		}
	}
}

// findTab finds the dominion.games tab in browserApp that's logged in and puts
// the capture script in it. With no such tab, whatever else is open, it opens one
// and logs in with the keychain's password (login). done closes a tab it opened.
func findTab() (t tab, done func(), err error) {
	done = func() {}
	defer func() {
		if err != nil { // close a tab it opened, or they pile up run after run
			done()
			done = func() {}
		}
	}()
	if runtime.GOOS != "darwin" {
		return t, done, errors.New("this needs a Mac: scry drives the browser through AppleScript")
	}
	// the tab that's logged in; only one is, the others offer to kick it
	found, err := brave("find", "https://dominion.games")
	if err != nil {
		return t, done, err
	}
	var st lobby
	for _, id := range strings.Split(found, ",") {
		if id == "" {
			continue
		}
		if st, err = (tab{id}).lobby(); err != nil {
			return t, done, err
		}
		if st.In || st.Game || st.Table {
			t = tab{id}
			break
		}
	}
	if t.id == "" {
		id, err := brave("open", "https://dominion.games/")
		if err != nil {
			return t, done, err
		}
		done = func() { brave("close", id) }
		t = tab{id}
		for t0 := time.Now(); !st.In && !st.Game && time.Since(t0) < 90*time.Second; time.Sleep(3 * time.Second) {
			if st, err = t.lobby(); err != nil {
				return t, done, err
			}
		}
		if !st.In && !st.Game && !st.Table {
			if err := t.login(); err != nil {
				return t, done, err
			}
			fmt.Fprintln(progress, "logging in to dominion.games with the keychain's password")
			for t0 := time.Now(); !st.In && !st.Game && time.Since(t0) < 60*time.Second; time.Sleep(3 * time.Second) {
				if st, err = t.lobby(); err != nil {
					return t, done, err
				}
			}
		}
	}
	if !st.In && !st.Game && !st.Table {
		return t, done, fmt.Errorf("dominion.games isn't logged in in %s; log in there and try again", browserName())
	}
	return t, done, t.inject()
}

// inject puts the capture script into the tab.
func (t tab) inject() error {
	capture, _ := webFiles.ReadFile("web/capture.js")
	_, err := t.page(string(capture), time.Minute)
	return err
}

// send runs a method of the capture script and returns its answer as JSON.
func (t tab) send(method string, args []byte, wait time.Duration) (json.RawMessage, error) {
	out, err := t.page(`const C = window.scryCapture;
if (!C) return { gone: true };
const v = await C.`+method+`(...`+string(args)+`);
return { v: v === undefined ? null : v };`, wait)
	if err != nil {
		return nil, err
	}
	var r struct {
		Gone bool            `json:"gone"`
		V    json.RawMessage `json:"v"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, err
	}
	if r.Gone {
		return nil, errNoScript
	}
	return r.V, nil
}

// revive puts the capture script back into a reloaded tab. It doesn't log in: a tab
// that isn't logged in (or was kicked) stops the run.
func (t tab) revive() error {
	var st lobby
	for t0 := time.Now(); !st.In && !st.Game && !st.Table && time.Since(t0) < 2*time.Minute; time.Sleep(3 * time.Second) {
		var err error
		if st, err = t.lobby(); err != nil {
			return err
		}
	}
	if !st.In && !st.Game && !st.Table {
		return fmt.Errorf("dominion.games isn't logged in in %s; log in there and try again", browserName())
	}
	return t.inject()
}

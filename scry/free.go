//go:build !js

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Loading by itself is off until you turn it on on the Games page of scry web. Then
// the app looks every 15 minutes whether it can load without disturbing you.

const (
	awayFor   = 10 * time.Minute // without keyboard or mouse
	restAfter = 12 * time.Hour   // since the last complete run
)

// freeToLoad says whether a logged-in dominion.games tab is in the lobby and nobody
// is at the Mac. It opens nothing and doesn't log in.
func freeToLoad() (bool, error) {
	stamp, err := loadedStamp()
	if err != nil {
		return false, err
	}
	if s, err := os.Stat(stamp); err == nil && time.Since(s.ModTime()) < restAfter {
		return false, nil
	}
	if idleTime() < awayFor {
		return false, nil
	}
	found, err := brave("find", "https://dominion.games")
	if err != nil {
		return false, err
	}
	for _, id := range strings.Split(found, ",") {
		if id == "" {
			continue
		}
		st, err := (tab{id}).lobby()
		if err != nil {
			return false, err
		}
		if st.In || st.Game || st.Table {
			return st.In && !st.Game && !st.Table, nil
		}
	}
	return false, nil
}

var reIdle = regexp.MustCompile(`"HIDIdleTime" = (\d+)`)

// idleTime is how long the keyboard and the mouse have been still; 0 when macOS
// doesn't say.
func idleTime() time.Duration {
	out, err := exec.Command("ioreg", "-r", "-d", "1", "-c", "IOHIDSystem").Output()
	m := reIdle.FindSubmatch(out)
	if err != nil || m == nil {
		return 0
	}
	ns, _ := strconv.ParseInt(string(m[1]), 10, 64)
	return time.Duration(ns)
}

// loadedStamp is a file whose time is the last complete run.
func loadedStamp() (string, error) {
	dir, err := gamesDir("")
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dir), "loaded"), nil
}

func loadedAll() error {
	stamp, err := loadedStamp()
	if err != nil {
		return err
	}
	return os.WriteFile(stamp, nil, 0o644)
}

// autoFile is there while loading by itself is on.
func autoFile() (string, error) {
	dir, err := gamesDir("")
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dir), "auto-load"), nil
}

func autoLoad() *bool {
	if !canDriveTab {
		return nil
	}
	f, err := autoFile()
	if err != nil {
		return nil
	}
	_, err = os.Stat(f)
	on := err == nil
	return &on
}

func setAutoLoad(on bool) error {
	f, err := autoFile()
	if err != nil {
		return err
	}
	if on {
		return os.WriteFile(f, nil, 0o644)
	}
	if err := os.Remove(f); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// loadWhileAway runs as long as the app does.
func loadWhileAway() {
	for range time.Tick(15 * time.Minute) {
		if on := autoLoad(); on == nil || !*on {
			continue
		}
		if free, err := freeToLoad(); err != nil || !free {
			continue
		}
		startRun(&loadNow, "", func(log io.Writer) error { return runSelf(log, "collect", "-when-free") })
	}
}

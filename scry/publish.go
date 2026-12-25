//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// publish rebuilds site-data/ in repo, a clean checkout of this repository, from
// the saved games: on a new branch from origin/main, for the players its
// players.json lists. When anything changed, it pushes the branch and opens a
// pull request; with merge, it waits for the pull request's checks and merges it.
func publish(repo string, merge bool) error {
	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %s: %v: %s", args[0], err, out)
		}
		return strings.TrimSpace(string(out)), nil
	}
	if out, err := git("status", "--porcelain"); err != nil || out != "" {
		return fmt.Errorf("%s has uncommitted changes, or isn't a checkout: %v", repo, err)
	}
	if _, err := git("fetch", "-q", "origin", "main"); err != nil {
		return err
	}
	now := time.Now()
	day, branch := now.Format("2006-01-02"), "site-data-"+now.Format("2006-01-02-1504")
	if _, err := git("switch", "-q", "-c", branch, "origin/main"); err != nil {
		return err
	}
	data := filepath.Join(repo, "site-data")
	var before siteList
	b, err := os.ReadFile(filepath.Join(data, "players.json"))
	if err == nil {
		err = json.Unmarshal(b, &before)
	}
	if err != nil {
		return fmt.Errorf("reading the published players: %w", err)
	}
	var players []string
	for _, p := range before.Players {
		players = append(players, p.Name)
	}
	if _, err := makeProfiles(data, players); err != nil {
		return err
	}
	if out, err := git("status", "--porcelain", "site-data"); err != nil || out == "" {
		git("switch", "-q", "--detach", "origin/main")
		git("branch", "-q", "-D", branch)
		if err == nil {
			fmt.Println("site data unchanged")
		}
		return err
	}
	var after siteList
	b, _ = os.ReadFile(filepath.Join(data, "players.json"))
	json.Unmarshal(b, &after)
	title := "Site data to " + day
	if len(before.Players) > 0 && len(after.Players) > 0 {
		title = fmt.Sprintf("Site data: %d new games to %s", after.Players[0].Games-before.Players[0].Games, day)
	}
	for _, args := range [][]string{{"add", "site-data"}, {"commit", "-q", "-m", title}, {"push", "-q", "-u", "origin", branch}} {
		if _, err := git(args...); err != nil {
			return err
		}
	}
	body := "Profiles and latest games rebuilt from the saved games by `scry collect -publish`."
	pr := exec.Command("gh", "pr", "create", "--base", "main", "--head", branch, "--title", title, "--body", body)
	pr.Dir = repo
	out, err := pr.CombinedOutput()
	if err != nil {
		return fmt.Errorf("gh pr create: %v: %s", err, out)
	}
	fmt.Print(string(out))
	if !merge {
		return nil
	}
	gh := func(args ...string) (string, error) {
		c := exec.Command("gh", args...)
		c.Dir = repo
		out, err := c.CombinedOutput()
		return string(out), err
	}
	// the checks take a moment to show up on a new pull request
	for try := 0; ; try++ {
		out, err := gh("pr", "checks", branch, "--watch", "--fail-fast", "--interval", "30")
		if err == nil {
			break
		}
		if !strings.Contains(out, "no checks reported") || try == 20 {
			return fmt.Errorf("the checks of %s didn't pass: %s", branch, out)
		}
		time.Sleep(15 * time.Second)
	}
	if out, err := gh("pr", "merge", branch, "--squash"); err != nil {
		return fmt.Errorf("gh pr merge: %v: %s", err, out)
	}
	// main is checked out elsewhere, so gh can't delete the branch for us
	git("switch", "-q", "--detach", "origin/main")
	git("branch", "-q", "-D", branch)
	git("push", "-q", "origin", "--delete", branch)
	fmt.Println("merged", branch)
	return nil
}

// notify shows a macOS notification, for runs nobody watches.
func notify(msg string) {
	exec.Command("osascript", "-e", "on run argv\ndisplay notification (item 1 of argv) with title \"Scrying Pool\"\nend run", msg).Run()
}

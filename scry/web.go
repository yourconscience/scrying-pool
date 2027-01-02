//go:build !js

package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/yourconscience/scrying-pool/scry/internal/advisor"
	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

//go:embed web
var webFiles embed.FS

func serve(addr string) error {
	fmt.Printf("Scrying Pool web UI: http://%s\n", addr)
	go loadCorpus() // read the saved games now, so the pages don't wait for them
	if canDriveTab {
		go loadWhileAway()
	}
	return http.ListenAndServe(addr, newHandler())
}

// newHandler is the app for a browser: the pages, the pictures and the API.
func newHandler() http.Handler {
	static, _ := fs.Sub(webFiles, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /art/{file}", func(w http.ResponseWriter, r *http.Request) {
		p, err := artPath(r.PathValue("file"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=604800")
		http.ServeFile(w, r, p)
	})
	mux.HandleFunc("GET /card-image/{name}", func(w http.ResponseWriter, r *http.Request) {
		p, err := cardImagePath(r.PathValue("name"))
		if err != nil {
			http.NotFound(w, r) // the pages draw a tile with the card's name instead
			return
		}
		w.Header().Set("Cache-Control", "max-age=604800")
		http.ServeFile(w, r, p)
	})
	apiRoutes(mux)
	return mux
}

const canDriveTab = runtime.GOOS == "darwin" // it takes AppleScript

// loadInTab runs `scry games` in a process of its own. The page reads the report
// from the saved games afterwards, so the report goes nowhere.
func loadInTab(log io.Writer, dir string, last int, opponent string, ids []string) error {
	args := []string{"games", "-dir", dir, "-o", os.DevNull, "-last", strconv.Itoa(last)}
	if len(ids) > 0 {
		args = append(args, "-ids", strings.Join(ids, ","))
	}
	args = append(args, "--") // the name after it can't be read as a flag
	if opponent != "" {
		args = append(args, opponent)
	}
	return runSelf(log, args...)
}

// scoutInTab runs `scry scout` in a process of its own. The report goes next to the
// fetch, as scout-<player>.md.
func scoutInTab(log io.Writer, player, dir string, n int) error {
	md := strings.TrimSuffix(scoutFile(dir, player), ".json") + ".md"
	return runSelf(log, "scout", "-dir", dir, "-n", strconv.Itoa(n), "-o", md, "--", player)
}

// runSelf runs scry's own binary, without a shell.
func runSelf(log io.Writer, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...) // nosemgrep: go.lang.security.audit.dangerous-exec-command
	cmd.Stdout, cmd.Stderr = log, log
	return cmd.Run()
}

// The program keeps the games' digests in memory only: another build could make
// them differently.
func storedDigests(*cartographer.Client) map[string]*advisor.Digest { return nil }
func storeDigests(*cartographer.Client, map[string]*advisor.Digest) {}

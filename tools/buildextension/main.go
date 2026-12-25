// buildextension builds the browser extension into dist/extension (or -o DIR) and packs
// it into dist/scrying-pool.zip:
//
//	extension/           its own scripts and manifest
//	scry/web/            the pages, with their libraries from the CDN beside them
//	engine.wasm          scry, compiled to WebAssembly with the engine tag
//	card-images.json     where each card's picture is (scry images)
//
// Run from the repo root: go run ./tools/buildextension
package main

import (
	"archive/zip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "buildextension:", err)
		os.Exit(1)
	}
}

// A library a page loads from a CDN: its address and its hash.
var reCDN = regexp.MustCompile(`(?s)<script src="(https://cdn\.jsdelivr\.net/[^"]+)"\s+integrity="sha384-([^"]+)"[^>]*></script>`)

func run() error {
	out := flag.String("o", "dist/extension", "output folder, made anew")
	flag.Parse()
	if err := os.RemoveAll(*out); err != nil {
		return err
	}
	if err := os.CopyFS(*out, os.DirFS("extension")); err != nil {
		return err
	}
	if err := os.CopyFS(*out, os.DirFS("scry/web")); err != nil {
		return err
	}
	license, err := os.ReadFile("LICENSE")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "LICENSE"), license, 0o644); err != nil {
		return err
	}
	pages, err := filepath.Glob("scry/web/*.html")
	if err != nil {
		return err
	}
	for _, p := range pages {
		if err := page(p, *out); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}

	wasm := filepath.Join(*out, "engine.wasm")
	if err := command([]string{"GOOS=js", "GOARCH=wasm"}, "go", "build", "-tags", "engine", "-trimpath", "-ldflags=-s -w", "-o", wasm, "./scry"); err != nil {
		return err
	}
	b, err := os.ReadFile(wasm)
	if err != nil {
		return err
	}
	build := fmt.Sprintf("const SCRY_BUILD = %q; // engine.wasm's hash\n", fmt.Sprintf("%x", sha256.Sum256(b))[:16])
	if err := os.WriteFile(filepath.Join(*out, "build.js"), []byte(build), 0o644); err != nil {
		return err
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	if b, err = os.ReadFile(filepath.Join(strings.TrimSpace(string(goroot)), "lib", "wasm", "wasm_exec.js")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "wasm_exec.js"), b, 0o644); err != nil {
		return err
	}
	if err := command(nil, "go", "run", "./scry", "images", "-o", filepath.Join(*out, "card-images.json")); err != nil {
		return err
	}
	return pack(*out, filepath.Join(filepath.Dir(*out), "scrying-pool.zip"))
}

// page fits a page of the app into the extension: an extension runs only scripts of
// its own, and bridge.js answers in place of a server.
func page(path, out string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	html := string(b)
	for _, m := range reCDN.FindAllStringSubmatch(html, -1) {
		name := filepath.Base(m[1])
		if err := library(m[1], m[2], filepath.Join(out, name)); err != nil {
			return err
		}
		html = strings.Replace(html, m[0], `<script src="`+name+`"></script>`, 1)
	}
	const first = `<script src="theme.js"></script>`
	if strings.Count(html, first) != 1 {
		return fmt.Errorf("expected exactly one %s", first)
	}
	html = strings.Replace(html, first, `<script src="bridge.js"></script>`+"\n"+first, 1)
	if strings.Contains(html, `<script src="https:`) {
		return fmt.Errorf("a script from another site is left")
	}
	return os.WriteFile(filepath.Join(out, filepath.Base(path)), []byte(html), 0o644)
}

// library downloads a script and checks it against the page's integrity hash.
func library(url, sum, path string) error {
	res, err := http.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if h := sha512.Sum384(b); res.StatusCode != 200 || base64.StdEncoding.EncodeToString(h[:]) != sum {
		return fmt.Errorf("%s: %s, or not the file the page expects", url, res.Status)
	}
	return os.WriteFile(path, b, 0o644)
}

func command(env []string, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Env = append(os.Environ(), env...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

// pack zips the folder under the name scrying-pool.
func pack(dir, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	root := os.DirFS(dir)
	if err := z.AddFS(root); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	fmt.Printf("wrote %s and %s (%.1f MB)\n", dir, path, float64(st.Size())/1e6)
	return f.Close()
}

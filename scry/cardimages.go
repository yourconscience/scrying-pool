//go:build !js

package main

import (
	_ "embed"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Card images are full card faces from the KingdomCreator repository
// (github.com/blakevanlan/KingdomCreator, docs/img/cards). They belong to Rio Grande
// Games, so this repo has only the list of the files (cards/images.txt); the app
// downloads each card when a page first shows it and keeps it on this computer.
// The files are named "<set>/<set>_<name>.jpg", e.g. "plunder_buriedtreasure.jpg",
// landscapes with their type, e.g. "plunder_event_avoid.jpg", and second-edition
// art with "_2nd".

//go:embed cards/images.txt
var imageList string

// cardImageDir is where the downloaded card images are kept.
func cardImageDir() string {
	if d := os.Getenv("SCRY_CARD_IMAGES"); d != "" {
		return d
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "scrying-pool", "card-images")
}

// cardImagePath returns the local file of a card's image, downloading it first if needed.
func cardImagePath(name string) (string, error) {
	rel, ok := cardImage(name)
	if !ok {
		return "", errNoArt
	}
	p := filepath.Join(cardImageDir(), filepath.FromSlash(rel))
	if exists(p) {
		return p, nil
	}
	return p, download(kingdomCreatorImages+rel, p)
}

var reNotAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// imageKey reduces a card name to the letters and digits the image files use:
// "Will-o'-Wisp" is "willowisp", "Way Of The Rat" is "wayoftherat".
func imageKey(name string) string { return reNotAlnum.ReplaceAllString(strings.ToLower(name), "") }

// imageTypes are the type words between the set and the name in landscape files.
var imageTypes = map[string]bool{
	"event": true, "ally": true, "landmark": true, "way": true, "project": true,
	"trait": true, "prophecy": true, "boon": true, "hex": true, "state": true, "artifact": true,
}

// imageAliases are cards whose image has another name: Harem was renamed Farm;
// the kingdom viewer names the rotating piles "Augur Pile" and so on; the Ruins
// pile, which has no image of its own, shows one of its cards.
var imageAliases = map[string]string{
	"farm": "harem", "ruins": "ruinedvillage",
	"augurpile": "augurs", "clashpile": "clashes", "fortpile": "forts",
	"odysseypile": "odysseys", "townsfolkpile": "townsfolk", "wizardpile": "wizards",
}

// secondEdition sets hold the current versions of cards that also appear in a first-edition set.
var secondEdition = map[string]bool{
	"baseset2": true, "baseset2add": true, "intrigue2": true, "intrigue2add": true, "seaside2add": true,
	"prosperity2add": true, "hinterlands2add": true, "guildscornucopia": true, "guildscornucopia2add": true,
}

var (
	imagesOnce sync.Once
	imageIndex map[string]string // imageKey -> file in KingdomCreator's folder
)

// cardImage finds a card's image in the list.
func cardImage(name string) (string, bool) {
	imagesOnce.Do(func() { imageIndex = indexCardImages(strings.Fields(imageList)) })
	key := imageKey(name)
	if a, ok := imageAliases[key]; ok {
		key = a
	}
	p, ok := imageIndex[key]
	return p, ok
}

// indexCardImages maps each card to its image, preferring second-edition sets and art.
func indexCardImages(files []string) map[string]string {
	type pick struct {
		file string
		rank int
	}
	best := map[string]pick{}
	for _, f := range files {
		parts := strings.Split(strings.TrimSuffix(path.Base(f), path.Ext(f)), "_")
		if len(parts) < 2 {
			continue
		}
		set, rest := parts[0], parts[1:]
		rank := 0
		if secondEdition[set] {
			rank += 2
		}
		if rest[len(rest)-1] == "2nd" {
			rest, rank = rest[:len(rest)-1], rank+1
		}
		if len(rest) > 1 && rest[0] == "other" { // tokens and mats
			continue
		}
		if len(rest) > 1 && imageTypes[rest[0]] {
			rest = rest[1:]
		}
		key := imageKey(strings.Join(rest, ""))
		if b, ok := best[key]; !ok || rank > b.rank {
			best[key] = pick{f, rank}
		}
	}
	out := make(map[string]string, len(best))
	for k, b := range best {
		out[k] = b.file
	}
	return out
}

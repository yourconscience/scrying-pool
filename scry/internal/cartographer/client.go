// Package cartographer turns dominion.games game logs into events and game state.
//
// It reads the log grammar and the card list from the dominion.games web client
// itself: the client's 244 log templates ("Argument0 buys and gains Argument1.")
// and its card table with singular, plural and noun forms. Those tables belong to
// 2nd Shuffle, so they are not stored in this repo; scry exports them from the
// player's own browser into the user config folder.
package cartographer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Card is one card or landscape as the client knows it.
type Card struct {
	Key       string // the client's English key, e.g. "The Winds Gift"
	Name      string // as shown in logs, e.g. "The Wind's Gift"
	Plural    string // "Hostelries"
	Noun      string // "a Hostelry"
	Expansion string
	Coin      int
	Potion    int
	Debt      int
	Types     []string
}

// notInDeck lists types that are never part of a player's deck: Boons and Hexes
// are received and returned, States and Artifacts are taken, the rest are landscapes.
var notInDeck = map[string]bool{
	"Boon": true, "Hex": true, "State": true, "Artifact": true, "Prophecy": true, "Event": true,
	"Project": true, "Way": true, "Landmark": true, "Ally": true, "Trait": true,
}

// InDeck reports whether the card can be part of a player's deck.
func (c *Card) InDeck() bool {
	for _, t := range c.Types {
		if notInDeck[t] {
			return false
		}
	}
	return true
}

// Client holds the tables read from the dominion.games web client.
type Client struct {
	Version   string
	Templates []*Template
	Cards     map[string]*Card // by Name
	forms     map[string][]form
	names     map[string]string // a card's key or name in lower case -> Name
}

// Template is one log line template, e.g. BUY_AND_GAIN "Argument0 buys and gains Argument1.".
type Template struct {
	Name    string
	English string
	re      *regexp.Regexp
	empty   *regexp.Regexp // re, but arguments after Argument0 may be empty: "fails to take a Turn (from )."
	args    []int          // argument numbers in the order they appear
	literal int            // length of the fixed text, to try specific templates first
	word    string         // the fixed text's longest word: a line without it can't match
}

var reVersion = regexp.MustCompile(`\d+\.\d+\.\d+`)

type clientFile struct {
	Source    string `json:"source"`
	Version   string `json:"version"`
	Templates []struct {
		Name    string `json:"name"`
		English string `json:"english"`
	} `json:"templates"`
	Names []struct {
		Key      string `json:"key"`
		Singular string `json:"singular"`
		Plural   string `json:"plural"`
		Noun     string `json:"noun"`
	} `json:"names"`
	Cards []struct {
		Key       string `json:"key"`
		Name      string `json:"name"`
		Expansion string `json:"expansion"`
		Cost      *struct {
			Coin   int `json:"coin"`
			Potion int `json:"potion"`
			Debt   int `json:"debt"`
		} `json:"cost"`
		Types []string `json:"types"`
	} `json:"cards"`
}

// ClientDir is where scry keeps exported client tables.
func ClientDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "scrying-pool", "client"), nil
}

// DefaultClientPath is where scry keeps the exported client tables:
// $SCRY_CLIENT, or the newest webclient-*.json in <user config>/scrying-pool/client.
func DefaultClientPath() string {
	if p := os.Getenv("SCRY_CLIENT"); p != "" {
		return p
	}
	dir, err := ClientDir()
	if err != nil {
		return ""
	}
	files, _ := filepath.Glob(filepath.Join(dir, "webclient-*.json"))
	if len(files) == 0 {
		return ""
	}
	return slices.MaxFunc(files, func(a, b string) int { return slices.Compare(versionOf(a), versionOf(b)) })
}

// versionOf reads the version in a file name as numbers, so 2.10.0 comes after 2.9.1.
func versionOf(path string) (v []int) {
	for _, n := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "webclient-"), ".json"), ".") {
		i, _ := strconv.Atoi(n)
		v = append(v, i)
	}
	return v
}

// LoadClient reads exported client tables from a file.
func LoadClient(path string) (*Client, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := ParseClient(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// ParseClient reads exported client tables, as the extension reads them from the page.
func ParseClient(b []byte) (*Client, error) {
	var f clientFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	if len(f.Templates) == 0 || len(f.Names) == 0 || len(f.Cards) == 0 {
		return nil, fmt.Errorf("missing tables: %d templates, %d names, %d cards", len(f.Templates), len(f.Names), len(f.Cards))
	}
	version := f.Version
	if version == "" {
		version = reVersion.FindString(f.Source)
	}
	c := &Client{Version: version, Cards: map[string]*Card{}, forms: map[string][]form{}, names: map[string]string{}}

	byKey := map[string]*Card{}
	for _, n := range f.Names {
		if n.Singular == "" {
			continue
		}
		name := n.Singular
		if _, rest, ok := strings.Cut(n.Noun, " "); ok && rest != name && strings.EqualFold(rest, name) {
			name = rest // the client's "Sack Of Loot" is "a Sack of Loot"
		}
		card := &Card{Key: n.Key, Name: name, Plural: n.Plural, Noun: n.Noun}
		byKey[n.Key] = card
		c.Cards[card.Name] = card
		if name != n.Singular {
			c.Cards[n.Singular] = card // the score screen still writes "Sack Of Loot"
		}
	}
	for _, x := range f.Cards {
		card := byKey[x.Name]
		if card == nil {
			continue
		}
		card.Expansion, card.Types = x.Expansion, x.Types
		if x.Cost != nil {
			card.Coin, card.Potion, card.Debt = x.Cost.Coin, x.Cost.Potion, x.Cost.Debt
		}
	}
	for _, card := range c.Cards {
		c.addForm(card.Name, card, false)
		c.addForm(card.Noun, card, false)
		c.addForm(card.Plural, card, true)
	}
	for _, card := range byKey {
		c.names[strings.ToLower(card.Key)] = card.Name
	}
	for name, card := range c.Cards {
		c.names[strings.ToLower(name)] = card.Name
	}
	for _, fs := range c.forms {
		sort.Slice(fs, func(i, j int) bool { return len(fs[i].text) > len(fs[j].text) })
	}

	for _, t := range f.Templates {
		if t.English == "" {
			continue
		}
		tm, err := compileTemplate(t.Name, t.English, byKey)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", t.Name, err)
		}
		c.Templates = append(c.Templates, tm)
	}
	sort.SliceStable(c.Templates, func(i, j int) bool { return c.Templates[i].literal > c.Templates[j].literal })
	return c, nil
}

var (
	reArg     = regexp.MustCompile(`Argument(\d+)`)
	reCardRef = regexp.MustCompile(`\[([^\]]+)\]`)
	reSpaces  = regexp.MustCompile(`\s+`)
)

// compileTemplate turns "Argument0 gains Argument1. (Argument2)" into a regexp.
// "[The Skys Gift]" is a card key the client prints as the card's name. Copied
// logs join the client's spans with spaces, so spaces at any boundary are optional.
func compileTemplate(name, english string, byKey map[string]*Card) (*Template, error) {
	t := &Template{Name: name, English: english}
	var b, e strings.Builder
	both := func(s string) { b.WriteString(s); e.WriteString(s) }
	both("^")
	rest := english
	for rest != "" {
		loc := reArg.FindStringIndex(rest)
		ref := reCardRef.FindStringIndex(rest)
		next := len(rest)
		if loc != nil {
			next = loc[0]
		}
		if ref != nil && ref[0] < next {
			next = ref[0]
		}
		lit := rest[:next]
		t.literal += len(strings.TrimSpace(lit))
		t.keepWord(lit)
		// Copied logs join spans with a space, so a boundary between text and an
		// argument may gain a space; a space inside the template is always there.
		both(`\s*` + reSpaces.ReplaceAllString(regexp.QuoteMeta(lit), `\s+`) + `\s*`)
		rest = rest[next:]
		switch {
		case rest == "":
		case ref != nil && ref[0] == next && (loc == nil || ref[0] < loc[0]):
			key := rest[1 : ref[1]-ref[0]-1]
			shown := key
			if c := byKey[key]; c != nil {
				shown = c.Name
			}
			t.literal += len(shown)
			t.keepWord(shown)
			both(reSpaces.ReplaceAllString(regexp.QuoteMeta(shown), `\s*`))
			rest = rest[ref[1]-ref[0]:]
		default:
			m := reArg.FindStringSubmatch(rest)
			var n int
			fmt.Sscan(m[1], &n)
			t.args = append(t.args, n)
			b.WriteString(`(.+?)`)
			if n == 0 {
				e.WriteString(`(.+?)`)
			} else {
				e.WriteString(`(.*?)`)
			}
			rest = rest[len(m[0]):]
		}
	}
	both("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}
	t.re = re
	t.empty = regexp.MustCompile(e.String())
	return t, nil
}

// keepWord remembers the longest word of the fixed text. Spaces in it may vary
// in a copied log, but each word appears exactly.
func (t *Template) keepWord(text string) {
	for _, w := range strings.Fields(text) {
		if len(w) > len(t.word) {
			t.word = w
		}
	}
}

// generic templates are only "Argument0" or "Argument0.", which match anything;
// they are used only where the line kind says so (turn lines, the game header).
func (t *Template) generic() bool { return t.literal <= 1 }

// match returns the template's arguments by number, or nil. With empty set,
// arguments after Argument0 may be empty.
func (t *Template) match(text string, empty bool) map[int]string {
	if !strings.Contains(text, t.word) { // much cheaper than the regexp, which most templates fail
		return nil
	}
	re := t.re
	if empty {
		re = t.empty
	}
	m := re.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	args := map[int]string{}
	for i, n := range t.args {
		if _, seen := args[n]; !seen {
			args[n] = strings.TrimSpace(m[i+1])
		}
	}
	return args
}

// ShowCards prints a template's card keys as the client does: "[Stampede]" is "Stampede".
func (c *Client) ShowCards(s string) string {
	return reCardRef.ReplaceAllStringFunc(s, func(m string) string {
		if card := c.byKeyName(m[1 : len(m)-1]); card != nil {
			return card.Name
		}
		return m[1 : len(m)-1]
	})
}

// CardNames gives cards the names the log has: the kingdom viewer and the score
// screen can write the client's keys ("Fools Gold", "Coin Of The Realm").
func (c *Client) CardNames(cards []string) []string {
	var out []string
	for _, name := range cards {
		if n, ok := c.names[strings.ToLower(name)]; ok {
			name = n
		}
		out = append(out, name)
	}
	return out
}

// byKeyName finds a card by the client's key ("The Skys Gift").
func (c *Client) byKeyName(key string) *Card {
	for _, card := range c.Cards {
		if card.Key == key {
			return card
		}
	}
	return nil
}

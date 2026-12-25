package advisor

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

// Header reads a "# key: ..." line from a saved score file.
func Header(score, key string) string {
	for _, l := range strings.Split(score, "\n") {
		if v, ok := strings.CutPrefix(l, "# "+key+": "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Cards reads a "# key: A, B, C" card list from a saved score file.
func Cards(score, key string) []string {
	if v := Header(score, key); v != "" {
		return strings.Split(v, ", ")
	}
	return nil
}

// Levels reads the players' rating levels from a score file's
// "# levels: FLOYDWG 48.25 / gamrevinu 55.50" line, written when a profile listed the game.
func Levels(score string) map[string]float64 {
	out := map[string]float64{}
	for _, p := range strings.Split(Header(score, "levels"), " / ") {
		i := strings.LastIndex(p, " ")
		if i <= 0 {
			continue
		}
		if v, err := strconv.ParseFloat(p[i+1:], 64); err == nil {
			out[p[:i]] = v
		}
	}
	return out
}

var reResult = regexp.MustCompile(`^(.+): (-?\d+), (.+): (-?\d+)$`)

// ResultScores reads "Nikhec: 23, gamrevinu: 32". DomBot's minus sign comes
// through as "−" or, in copied text, as "?": "R4D4: ?5" is -5.
func ResultScores(result string) (map[string]int, bool) {
	m := reResult.FindStringSubmatch(strings.NewReplacer("−", "-", "?", "-").Replace(strings.TrimSpace(result)))
	if m == nil {
		return nil, false
	}
	a, _ := strconv.Atoi(m[2])
	b, _ := strconv.Atoi(m[4])
	return map[string]int{m[1]: a, m[3]: b}, true
}

// RowScores reads the final scores from a score file's row, "2026-Oct-09 | Nikhec: 23, gamrevinu: 32".
func RowScores(row string) (map[string]int, bool) {
	_, result, ok := strings.Cut(row, " | ")
	if !ok {
		return nil, false
	}
	return ResultScores(result)
}

// Saved is one saved game with what its score file says about it.
type Saved struct {
	ID         string
	Row        string // "2026-Oct-09 | Nikhec: 23, gamrevinu: 32"
	Account    string // who loaded it: the first seat in the log
	Original   []string
	Kingdom    []string
	Landscapes []string
	Scores     map[string]int // final scores from the row, when it has them
	Winners    []string       // who won, both players after a tie, when the server said
	Resigned   string         // who resigned, when the server said
	Score      string         // the whole score file
	Game       *cartographer.Game
}

// Load parses every saved game in dir, naming seats after the original players.
func Load(client *cartographer.Client, dir string) ([]*Saved, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.log"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return loadFiles(client, files)
}

// LoadGames parses just the saved games with these ids.
func LoadGames(client *cartographer.Client, dir string, ids []string) ([]*Saved, error) {
	files := make([]string, len(ids))
	for i, id := range ids {
		files[i] = filepath.Join(dir, id+".log")
	}
	return loadFiles(client, files)
}

func loadFiles(client *cartographer.Client, files []string) ([]*Saved, error) {
	var out []*Saved
	for _, f := range files {
		if strings.HasSuffix(f, ".bot.log") {
			continue
		}
		text, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		score, err := os.ReadFile(strings.TrimSuffix(f, ".log") + ".score.txt")
		if err != nil {
			continue
		}
		g, err := client.Parse(string(text), nil)
		if err != nil || len(g.Players) == 0 {
			continue
		}
		s := &Saved{ID: strings.TrimSuffix(filepath.Base(f), ".log"), Score: string(score), Account: g.Players[0],
			Row: Header(string(score), "row"), Original: cartographer.OriginalPlayers(string(score)),
			Kingdom: client.CardNames(Cards(string(score), "kingdom")), Landscapes: client.CardNames(Cards(string(score), "landscapes"))}
		if seats := cartographer.SeatNames(g.Players, s.Original); seats != nil {
			if g, err = client.Parse(string(text), seats); err != nil {
				continue
			}
		}
		s.Game = g
		s.Scores, _ = RowScores(s.Row)
		if v := Header(string(score), "winner"); v != "" {
			s.Winners = strings.Split(v, " / ")
		}
		s.Resigned = Header(string(score), "resigned")
		out = append(out, s)
	}
	return out, nil
}

// Digest is what the corpus keeps of one saved game. A game's log takes long to
// read and never changes the other games' digests.
type Digest struct {
	Stamp    string            `json:"stamp"`             // the files it was made from
	Account  string            `json:"account,omitempty"` // who loaded the game; empty when its files can't be read
	Features []*Features       `json:"features,omitempty"`
	Plays    map[string]*Plays `json:"plays,omitempty"`
}

// Digests reads the saved games in dir by id. It takes from have the games
// whose files are the same, and says whether anything differs from have.
func Digests(client *cartographer.Client, dir string, have map[string]*Digest) (out map[string]*Digest, changed bool, err error) {
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, false, err
	}
	stamps := map[string]string{}
	for _, f := range files { // sorted by name: a game's .log comes before its .score.txt
		id, isLog := strings.CutSuffix(f.Name(), ".log")
		if !isLog {
			id = strings.TrimSuffix(f.Name(), ".score.txt")
		}
		if !isLog && stamps[id] == "" || strings.HasSuffix(id, ".bot") {
			continue
		}
		if st, err := f.Info(); err == nil {
			stamps[id] += fmt.Sprintf("%d/%d ", st.ModTime().UnixMilli(), st.Size())
		}
	}
	out = map[string]*Digest{}
	for id, stamp := range stamps {
		if d := have[id]; d != nil && d.Stamp == stamp {
			out[id] = d
			continue
		}
		changed = true
		d := &Digest{Stamp: stamp}
		out[id] = d
		saved, err := LoadGames(client, dir, []string{id})
		if err != nil {
			return nil, false, err
		}
		if len(saved) == 1 {
			d.Account, d.Features, d.Plays = saved[0].Account, GameFeatures(client, saved[0]), playsOf(saved[0].Game)
		}
	}
	return out, changed || len(out) != len(have), nil
}

// CorpusOf measures the cards over all the games and completes every player's
// features in every game. Account is the account that loaded most of the games:
// usually whoever collected them.
func CorpusOf(client *cartographer.Client, games map[string]*Digest) (account string, profiles map[string]*Profile, features []*Features) {
	ids := slices.Sorted(maps.Keys(games))
	n := map[string]int{}
	var plays []map[string]*Plays
	for _, id := range ids {
		if a := games[id].Account; a != "" {
			n[a]++
		}
		plays = append(plays, games[id].Plays)
	}
	for _, a := range slices.Sorted(maps.Keys(n)) {
		if n[a] > n[account] {
			account = a
		}
	}
	profiles = profilesOf(plays)
	for _, id := range ids {
		for _, f := range games[id].Features {
			g := *f
			g.SetRoles(client, profiles)
			features = append(features, &g)
		}
	}
	return account, profiles, features
}

// Corpus is CorpusOf all the saved games in dir.
func Corpus(client *cartographer.Client, dir string) (account string, profiles map[string]*Profile, features []*Features, err error) {
	games, _, err := Digests(client, dir, nil)
	if err != nil {
		return "", nil, nil, err
	}
	account, profiles, features = CorpusOf(client, games)
	return account, profiles, features, nil
}

// Of picks one player's games.
func Of(player string, features []*Features) []*Features {
	var out []*Features
	for _, f := range features {
		if f.Me == player {
			out = append(out, f)
		}
	}
	return out
}

// PlayerCount is a player and how many saved games they played.
type PlayerCount struct {
	Name  string `json:"name"`
	Games int    `json:"games"`
}

// Players lists the players with at least min games, most games first.
func Players(features []*Features, min int) []PlayerCount {
	n := map[string]int{}
	for _, f := range features {
		n[f.Me]++
	}
	var out []PlayerCount
	for p, k := range n {
		if k >= min {
			out = append(out, PlayerCount{p, k})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Games != out[j].Games {
			return out[i].Games > out[j].Games
		}
		return out[i].Name < out[j].Name
	})
	return out
}

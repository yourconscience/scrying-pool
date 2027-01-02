package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yourconscience/scrying-pool/scry/internal/cartographer"
)

// How close a position is to the end of the game, and what ending it takes.

// pile is a Supply pile and what's left in it.
type pile struct {
	Name string
	Left int
}

// lowPiles lists the Supply piles the game touched, emptiest first.
func lowPiles(c *cartographer.Client, g *cartographer.Game) []pile {
	supply := g.Supply(c)
	var out []pile
	for name, n := range supply.Left {
		if supply.InSupply(name) {
			out = append(out, pile{name, max(n, 0)})
		}
	}
	slices.SortFunc(out, func(a, b pile) int {
		if a.Left != b.Left {
			return a.Left - b.Left
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

// threePiles adds up what's left in the three emptiest piles: the gains it takes
// to end the game on piles. ok is false while fewer than three were touched.
func threePiles(piles []pile) (gains int, ok bool) {
	if len(piles) < 3 {
		return 0, false
	}
	return piles[0].Left + piles[1].Left + piles[2].Left, true
}

const (
	endgameGains     = 6 // gains from a three-pile ending: what a big turn can do
	endgameProvinces = 2 // or Provinces (Colonies) left
	endgameTurns     = 6 // positions shown, the last ones
)

// endgamePoint is a position close to the end: after your turn, what the opponent
// needs to win by ending the game on their next one; after theirs, what you need.
type endgamePoint struct {
	Turn int    `json:"turn"`
	Mine bool   `json:"mine"` // the turn just played was yours
	Text string `json:"text"`
}

// endgameOf reads the last positions in which the game was close to ending, except
// the one it ended in.
func endgameOf(c *cartographer.Client, g *cartographer.Game, turns []cartographer.Turn, me, opp string, gap func(int) int, score func(int) (int, int)) []endgamePoint {
	ends, out := turnEnds(g), []endgamePoint{}
	for i := max(0, len(turns)-1-endgameTurns); i < len(turns)-1; i++ {
		prefix := *g
		prefix.Events = g.Events[:ends[i]]
		piles := lowPiles(c, &prefix)
		gains, ok := threePiles(piles)
		var close []string
		if ok && gains <= endgameGains {
			close = append(close, fmt.Sprintf("%s (%s)", plural(gains, "more gain"), strings.ReplaceAll(pileList(piles[:3]), " 0", " empty")))
		}
		for _, p := range piles {
			if (p.Name == "Province" || p.Name == "Colony") && p.Left <= endgameProvinces {
				word := p.Name
				if p.Name == "Colony" && p.Left != 1 {
					word = "Colonie"
				}
				close = append(close, plural(p.Left, word))
			}
		}
		if len(close) == 0 {
			continue
		}
		t := turns[i]
		taken := map[string]int{}
		for _, u := range turns[:i+1] {
			taken[u.Player] = u.Number
		}
		mine := t.Player == me
		next, lead := opp, gap(i) // who could end it next, and how far they're behind
		if !mine {
			next, lead = me, -gap(i)
		}
		other := me
		if next == me {
			other = opp
		}
		you, them := score(i)
		when := fmt.Sprintf("After your turn %d: %d to %d", t.Number, you, them)
		if !mine {
			when = fmt.Sprintf("Before your turn %d: %d to %d", taken[me]+1, you, them)
		}
		out = append(out, endgamePoint{Turn: t.Number, Mine: mine,
			Text: fmt.Sprintf("%s. It ends with %s. %s", when, strings.Join(close, " or "), needs(next, next == me, lead, taken[next]+1-taken[other]))})
	}
	return out
}

// needs says how many points a player who is behind by lead must make up to win by
// ending the game on their next turn. extra is how many more turns than the other
// player they'd have had then: a tie goes to the one with fewer, or is shared.
func needs(name string, you bool, lead, extra int) string {
	who, verb := name, "needs"
	if you {
		who, verb = "You", "need"
	}
	if extra < 0 {
		lead-- // the tie is theirs
	}
	if lead < 0 {
		return fmt.Sprintf("%s can win by ending it without another point.", who)
	}
	text := fmt.Sprintf("%s %s %s to win by ending it", who, verb, plural(lead+1, "more point"))
	if extra == 0 {
		if lead == 0 {
			return text + "; with none it's a tie."
		}
		return text + fmt.Sprintf(", %d for a tie.", lead)
	}
	return text + "."
}

func pileList(piles []pile) string {
	parts := make([]string, len(piles))
	for i, p := range piles {
		parts[i] = fmt.Sprintf("%s %d", p.Name, p.Left)
	}
	return strings.Join(parts, ", ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

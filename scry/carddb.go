package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// Card facts from cards/cards.json (regenerate with: go run ./tools/carddb).

type Card struct {
	Name   string   `json:"name"`
	Kind   string   `json:"kind"` // kingdom, basic, other, or a landscape: event, landmark, project, way, ally, trait, prophecy
	Types  []string `json:"types"`
	Cost   string   `json:"cost,omitempty"`
	Potion int      `json:"potion,omitempty"`
	Debt   int      `json:"debt,omitempty"`
	Set    string   `json:"set"`
	Art    string   `json:"art"`
	Image  string   `json:"image,omitempty"` // the card face, when there is one
}

func (c Card) Landscape() bool {
	switch c.Kind {
	case "event", "landmark", "project", "way", "ally", "trait", "prophecy":
		return true
	}
	return false
}

//go:embed cards/cards.json
var cardsJSON []byte

var cardIndex = func() map[string]Card {
	var doc struct {
		Cards []Card `json:"cards"`
	}
	if err := json.Unmarshal(cardsJSON, &doc); err != nil {
		panic(err)
	}
	m := make(map[string]Card, len(doc.Cards))
	for _, c := range doc.Cards {
		m[cardKey(c.Name)] = c
	}
	return m
}()

func cardKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), "’", "'"))
}

// lookupCard finds a card as DomBot names it. Split piles ("Encampment/Plunder")
// resolve to their top card, keep the pile name, and count as kingdom piles.
func lookupCard(name string) (Card, bool) {
	if c, ok := cardIndex[cardKey(name)]; ok {
		return c, true
	}
	top, _, split := strings.Cut(name, "/")
	if c, ok := cardIndex[cardKey(top)]; split && ok {
		c.Name = name
		c.Kind = "kingdom"
		return c, true
	}
	return Card{}, false
}

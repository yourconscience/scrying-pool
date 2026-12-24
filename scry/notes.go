package main

import (
	_ "embed"
	"strings"
)

// Demo match shown by "Load demo match" (spectator names replaced).
//
//go:embed sample/chat.txt
var sampleChat string

//go:embed sample/dombot.txt
var sampleDomBot string

type result struct {
	report
	Source string `json:"source"` // "pasted" or "none"
}

// process is shared by the CLI and the web UI.
func process(chatText, botText string) (result, error) {
	c, err := parseChat(chatText)
	if err != nil {
		return result{}, err
	}
	res := result{Source: "none"}
	var s *Summary
	if strings.TrimSpace(botText) != "" {
		res.Source = "pasted"
		if s, err = parseSummary(botText); err != nil {
			return result{}, err
		}
	}
	res.report = buildReport(c, s)
	return res, nil
}

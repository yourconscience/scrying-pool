//go:build !js

package main

import (
	"net/http/httptest"
	"testing"
)

func TestLookup(t *testing.T) {
	for name, want := range map[string]string{
		"Encampment/Plunder": "kingdom",
		"King’s Court":       "kingdom",
		"king's court":       "kingdom",
		"Way of the Owl":     "way",
	} {
		if c, ok := lookupCard(name); !ok || c.Kind != want {
			t.Errorf("%s: %q (found %v), want %q", name, c.Kind, ok, want)
		}
	}
	if _, ok := lookupCard("Not A Card"); ok {
		t.Error("found a card that doesn't exist")
	}
}

func TestArtRouteOnlyServesCardArt(t *testing.T) {
	t.Setenv("SCRY_ART_DIR", t.TempDir())
	h := newHandler()
	for _, path := range []string{"/art/..%2F..%2Fetc%2Fpasswd", "/art/NotACardArt.jpg"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d, want 404", path, w.Code)
		}
	}
}

package view

import (
	"math"
	"slices"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestMatchRank(t *testing.T) {
	for _, x := range []struct {
		q, name string
		want    int
	}{
		{"terminal", "Terminal", matchExact},
		{"term", "Terminal", matchPrefix},
		{"term", "Open terminal", matchWord},
		{"term", "Midterm terminal", matchWord},
		{"term", "Midterm", matchContains},
		{"模型", "切换模型", matchContains},
		{"model switch", "Switch model", matchWords},
		{"model gone", "Switch model", noMatch},
		{"tcd", "t3code", matchLetters},
		{"切模", "切换模型", matchLetters},
		{"cd", "t3code", noMatch},
		{"x", "t3code", noMatch},
		{"fe", "fix the long list of things here", noMatch},
		{"", "anything", matchPrefix},
	} {
		if got := matchRank(x.q, x.name); got != x.want {
			t.Errorf("%q in %q: %d, want %d", x.q, x.name, got, x.want)
		}
	}
	if got := rankNames("zsh", []string{"Open terminal"}, "shell zsh"); got != matchAlias {
		t.Errorf("alias: %d", got)
	}
}

func TestBestRowsFirst(t *testing.T) {
	rows := func(ranks ...int) (out []ranked) {
		for i, r := range ranks {
			out = append(out, ranked{PaletteRow{ID: string(rune('a' + i))}, r})
		}
		return out
	}
	ids := func(rows []PaletteRow) (out string) {
		for _, r := range rows {
			out += r.ID
		}
		return out
	}
	if got := ids(bestRows(rows(matchContains, noMatch, matchExact, matchContains, matchLetters), math.MaxInt)); got != "cad" {
		t.Errorf("order %q", got)
	}
	if got := ids(bestRows(rows(matchLetters, noMatch), math.MaxInt)); got != "a" {
		t.Errorf("letters alone %q", got)
	}
}

// A better title comes before a newer session, even past the list's length.
func TestPaletteRanksSessions(t *testing.T) {
	s := composing(t)
	for i := range maxPaletteSessions + 2 {
		s.c.Sessions = append(s.c.Sessions, proto.Session{ID: string(rune('a' + i)), Title: "the login page", Cwd: "/x"})
	}
	s.c.Sessions = append(s.c.Sessions, proto.Session{ID: "best", Title: "Login", Cwd: "/x"})
	s.pal = palette{open: true, query: "login"}
	var ids []string
	for _, r := range s.paletteView().Rows {
		if r.Icon == "session" {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) != maxPaletteSessions || ids[0] != "s:best" || !slices.Contains(ids, "s:a") {
		t.Errorf("%q", ids)
	}
}

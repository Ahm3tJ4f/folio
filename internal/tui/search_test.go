package tui

import (
	"strings"
	"testing"

	"github.com/ahm3tj4f/folio"

	"github.com/charmbracelet/x/ansi"
)

func TestPattern(t *testing.T) {
	tt := []struct {
		query string
		text  string
		match bool
	}{
		{query: "word", text: "A Word", match: true},                       // a lower-case query ignores case
		{query: "Word", text: "a word", match: false},                      // an upper-case letter makes case count
		{query: "a.b", text: "axb", match: false},                          // the query is not an expression
		{query: "edge to edge", text: "from edge   to  edge", match: true}, // a space matches wider spaces
		{query: "a+b c", text: "a+b    c", match: true},
		{query: "ab", text: "a b", match: false},
	}
	for _, v := range tt {
		if got := pattern(v.query).MatchString(v.text); got != v.match {
			t.Errorf("expected %q to match %q: %t, got %t", v.query, v.text, v.match, got)
		}
	}
}

func TestSearch(t *testing.T) {
	lines := []string{
		"\x1b[38;2;206;205;195mplain text\x1b[m",
		"",
		"\x1b[1mbold\x1b[m and \x1b[3mitalic\x1b[m text ✓",
	}
	content := strings.Join(lines, "\n")

	tt := []struct {
		query string
		lines []int
	}{
		{query: "text", lines: []int{0, 2}},
		{query: "bold and", lines: []int{2}}, // across a change of style
		{query: "text ✓", lines: []int{2}},   // a character of more than one byte
		{query: "38", lines: nil},            // not in the escape sequences
	}
	for _, v := range tt {
		matches := search(&folio.Page{Lines: lines}, pattern(v.query))
		if len(matches) != len(v.lines) {
			t.Errorf("expected %d matches of %q, got %d", len(v.lines), v.query, len(matches))
			continue
		}
		for i, m := range matches {
			if m.line != v.lines[i] {
				t.Errorf("expected match %d of %q on line %d, got %d", i, v.query, v.lines[i], m.line)
			}
			if got := ansi.Strip(content[m.start:m.end]); got != v.query {
				t.Errorf("expected match %d to cover %q, got %q", i, v.query, got)
			}
		}
	}
}

func TestNearestMatch(t *testing.T) {
	matches := []match{{line: 2}, {line: 5}, {line: 9}}

	tt := []struct {
		line, want int
	}{
		{line: 0, want: 0},
		{line: 5, want: 1},
		{line: 6, want: 2},
		{line: 10, want: -1},
	}
	for _, v := range tt {
		if got := nearestMatch(matches, v.line); got != v.want {
			t.Errorf("expected the nearest match to line %d to be %d, got %d", v.line, v.want, got)
		}
	}
}

package folio

import (
	"strings"
	"testing"
)

// TestFonts checks that each glyph of the fonts is a picture of rows of
// the same width, no higher than the font, and that the fonts have all the
// letters, digits, and marks of ASCII.
func TestFonts(t *testing.T) {
	for name, ft := range map[string]*font{"lcd": &lcd, "smallCaps": &smallCaps} {
		for r, g := range ft.glyphs {
			rows := strings.Split(g, "/")
			if len(rows) > ft.height {
				t.Errorf("%s %q: expected at most %d rows, got %d", name, r, ft.height, len(rows))
			}
			for _, row := range rows {
				if len(row) != len(rows[0]) || strings.Trim(row, "#.") != "" {
					t.Errorf("%s %q: expected rows of %d pixels, got %q", name, r, len(rows[0]), row)
				}
			}
			if !strings.Contains(g, "#") {
				t.Errorf("%s %q: expected a pixel", name, r)
			}
		}
		for r := '!'; r <= '~'; r++ {
			if ft.caps && r >= 'a' && r <= 'z' {
				continue
			}
			if _, ok := ft.glyphs[r]; !ok {
				t.Errorf("%s: expected a glyph for %q", name, r)
			}
		}
	}
}

// TestFontDraw checks the cells of big letters, and the width that they
// take.
func TestFontDraw(t *testing.T) {
	lines, ok := smallCaps.draw("hi")
	want := []string{
		"█ █ ▀█▀",
		"█▀█  █ ",
		"▀ ▀ ▀▀▀",
	}
	if !ok || strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("expected\n%s\ngot\n%s", strings.Join(want, "\n"), strings.Join(lines, "\n"))
	}
	if w, _ := smallCaps.width("hi"); w != 7 {
		t.Errorf("expected a width of 7, got %d", w)
	}
	if _, ok := lcd.draw("café"); ok {
		t.Error("expected no drawing for a letter that the font does not have")
	}
	if lines, _ := lcd.draw("Ag"); len(lines) != 4 {
		t.Errorf("expected 4 lines for 7 rows of pixels, got %d", len(lines))
	}
}

// TestWithoutSymbols checks the text that big letters draw.
func TestWithoutSymbols(t *testing.T) {
	for in, want := range map[string]string{
		"🚀 Launch":              "Launch",
		"Team 👩‍💻 notes":        "Team notes",
		"Keys 1️⃣ and ❤️":       "Keys 1 and",
		"Plain © 2025":          "Plain 2025",
		"Café":                  "Café",
		"Arrows → and • points": "Arrows → and • points",
	} {
		if got := withoutSymbols(in); got != want {
			t.Errorf("%q: expected %q, got %q", in, want, got)
		}
	}
}

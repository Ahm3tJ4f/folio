package folio

import (
	"strings"
	"testing"
)

// TestThemesFromZed checks that a Zed theme file turns into themes of
// folio that keep its colors.
func TestThemesFromZed(t *testing.T) {
	// The file has a comment and commas at the end of lists, as Zed
	// allows.
	themes, err := ThemesFromZed(readTestdata(t, "zed.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) != 2 {
		t.Fatalf("expected 2 themes, got %d", len(themes))
	}

	dark := themes[0]
	switch {
	case dark.Name != "Test Dark" || dark.Appearance != Dark || dark.Author != "Someone":
		t.Errorf("expected the name, the appearance, and the author, got %q, %q, %q", dark.Name, dark.Appearance, dark.Author)
	case !strings.EqualFold(string(dark.Palette.Paper), "#1E1E2E"):
		t.Errorf("expected the paper of the editor, got %q", dark.Palette.Paper)
	case !strings.EqualFold(string(dark.Palette.Red), "#F38BA8"):
		t.Errorf("expected the red of the terminal, got %q", dark.Palette.Red)
	case !dark.Syntax["comment"].Italic || !dark.Syntax["function"].Bold:
		t.Errorf("expected the font styles of the syntax, got %+v and %+v", dark.Syntax["comment"], dark.Syntax["function"])
	case !strings.EqualFold(string(dark.Syntax["keyword"].Color), "#CBA6F7"):
		t.Errorf("expected the color of keywords, got %q", dark.Syntax["keyword"].Color)
	}

	light := themes[1]
	if light.Appearance != Light || !strings.EqualFold(string(light.Palette.Paper), "#EFF1F5") {
		t.Errorf("expected a light theme on its background, got %q on %q", light.Appearance, light.Palette.Paper)
	}
	// The light theme gives few colors: the others come from the standard
	// light look, and each is readable on the paper.
	c, err := compile(light, TrueColor)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range paletteRoles {
		if role == "paper" || role == "panel" || role == "highlight" || role == "faint" {
			continue
		}
		if ratio := contrast(c.palette[Color(role)], c.paper); ratio < 3 {
			t.Errorf("%s has a contrast of %.1f to the paper, expected 3 or more", role, ratio)
		}
	}

	for _, bad := range []string{`{"themes": []}`, `{"themes": [{"style": {}}]}`, `not json`} {
		if _, err := ThemesFromZed([]byte(bad)); err == nil {
			t.Errorf("%s: expected an error", bad)
		}
	}
}

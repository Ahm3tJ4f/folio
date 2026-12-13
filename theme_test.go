package folio

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBuiltinThemes checks that each built-in theme loads, compiles in
// each color profile, and keeps its text readable on its paper.
func TestBuiltinThemes(t *testing.T) {
	infos := Themes()
	if len(infos) < 60 {
		t.Fatalf("expected the built-in themes, got %d", len(infos))
	}
	for _, info := range infos {
		theme, err := LookupTheme(info.ID)
		if err != nil {
			t.Errorf("%s: %v", info.ID, err)
			continue
		}
		if theme.Name != info.Name || theme.Appearance != info.Appearance {
			t.Errorf("%s: the index says %q (%s), the file says %q (%s)",
				info.ID, info.Name, info.Appearance, theme.Name, theme.Appearance)
		}
		for _, profile := range []ColorProfile{TrueColor, ANSI256, ANSI, NoTTY} {
			if _, err := compile(theme, profile); err != nil {
				t.Errorf("%s in profile %v: %v", info.ID, profile, err)
			}
		}
		c, _ := compile(theme, TrueColor)
		if ratio := contrast(c.palette["text"], c.paper); ratio < 4.5 {
			t.Errorf("%s: the text has a contrast of %.1f to the paper, expected 4.5 or more", info.ID, ratio)
		}
		if ratio := contrast(c.palette["muted"], c.paper); ratio < 3 {
			t.Errorf("%s: muted text has a contrast of %.1f to the paper, expected 3 or more", info.ID, ratio)
		}
	}
}

// TestLookupTheme checks the names that find a theme, and the error when
// none does.
func TestLookupTheme(t *testing.T) {
	for _, name := range []string{"tokyo-night", "Tokyo Night", "TOKYO NIGHT", "catppuccin-frappe", "Catppuccin Frappé"} {
		if _, err := LookupTheme(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}

	_, err := LookupTheme("tokio-night")
	if !errors.Is(err, ErrThemeNotFound) {
		t.Fatalf("expected ErrThemeNotFound, got %v", err)
	}
	if !strings.Contains(err.Error(), `Did you mean "tokyo-night"?`) {
		t.Errorf("expected a hint, got %q", err)
	}
}

// TestThemeID checks the names that themes get in lists and in files.
func TestThemeID(t *testing.T) {
	for name, want := range map[string]string{
		"Flexoki Dark":                  "flexoki-dark",
		"Catppuccin Frappé":             "catppuccin-frappe",
		"Dracula Light (Alucard)":       "dracula-light-alucard",
		"  GitHub   Dark -- Dimmed  ":   "github-dark-dimmed",
		"Catppuccin Mocha - No Italics": "catppuccin-mocha-no-italics",
	} {
		if got := ThemeID(name); got != want {
			t.Errorf("ThemeID(%q): expected %q, got %q", name, want, got)
		}
	}
}

// TestParseTheme checks theme files: extends, the heading shortcut, null
// resets, comments, and the errors for keys and colors that are wrong.
func TestParseTheme(t *testing.T) {
	theme, err := ParseTheme([]byte(`{
		// A comment, and a comma at the end.
		"name": "Test",
		"extends": "gruvbox-dark",
		"palette": {"accent": "#FF0000", "link": "accent"},
		"heading": {"color": "blue"},
		"h2": {"rule": "below"},
		"code": null,
	}`))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := LookupTheme("gruvbox-dark")
	switch {
	case theme.Name != "Test" || theme.Appearance != Dark:
		t.Errorf("expected the name and the appearance, got %q and %q", theme.Name, theme.Appearance)
	case theme.Palette.Paper != base.Palette.Paper:
		t.Errorf("expected the paper of the base, got %q", theme.Palette.Paper)
	case theme.Palette.Accent != "#FF0000" || theme.Palette.Link != "accent":
		t.Errorf("expected the new palette, got %+v", theme.Palette)
	case theme.H1.Color != "blue" || theme.H6.Color != "blue":
		t.Errorf("expected the heading key to set each heading, got %q and %q", theme.H1.Color, theme.H6.Color)
	case theme.H2.Rule != RuleBelow:
		t.Errorf("expected h2 to have a rule below, got %q", theme.H2.Rule)
	case theme.Code != (InlineStyle{}):
		t.Errorf("expected null to reset the code style, got %+v", theme.Code)
	case theme.Extends != "":
		t.Errorf("expected extends to be resolved, got %q", theme.Extends)
	}

	for _, v := range []struct{ file, want string }{
		{`{"name": "x", "palete": {}}`, `palete: unknown key. Did you mean "palette"?`},
		{`{"name": "x", "h2": {"colour": "red"}}`, `h2.colour: unknown key. Did you mean "color"?`},
		{`{"name": "x", "palette": {"accent": "#12"}}`, `palette.accent`},
		{`{"name": "x", "h1": {"color": "nope"}}`, `h1.color`},
		{`{"name": "x", "palette": {"accent": "link", "link": "accent"}}`, `palette`},
		{`{"name": "x", "extends": "no-such-theme"}`, `extends`},
		{`{"name": "x", "table": {"border": "dotted"}}`, `table.border`},
		{`{"name": "x",, }`, `line 1`},
		{`{"name": "x", "h1": {"bold": "yes"}}`, `h1.bold`},
		{`{"name": "x", "list": {"indent": -2}}`, `list.indent: -2 is not from 0 to 16`},
		{`{"name": "x", "code_block": {"padding": 99}}`, `code_block.padding: 99 is not from 0 to 16`},
	} {
		_, err := ParseTheme([]byte(v.file))
		if err == nil || !strings.Contains(err.Error(), v.want) {
			t.Errorf("%s: expected an error with %q, got %v", v.file, v.want, err)
		}
	}
}

// TestThemeJSON checks that a theme survives a trip through its JSON, and
// that a short file extends its base.
func TestThemeJSON(t *testing.T) {
	theme, err := LookupTheme("one-light")
	if err != nil {
		t.Fatal(err)
	}
	data, err := theme.JSON()
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseTheme(data)
	if err != nil {
		t.Fatal(err)
	}
	if !themesEqual(t, theme, again) {
		t.Error("expected the theme to be the same after JSON")
	}

	changed, err := theme.Patch([]byte(`{"palette": {"accent": "red"}, "table": {"border": "rounded"}}`))
	if err != nil {
		t.Fatal(err)
	}
	short, err := changed.DiffJSON(theme)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(short, &keys); err != nil {
		t.Fatalf("expected JSON, got %v:\n%s", err, short)
	}
	if keys["extends"] != "one-light" || keys["table"] == nil || keys["text"] != nil || keys["syntax"] != nil {
		t.Errorf("expected a short file that extends one-light, got:\n%s", short)
	}
	again, err = ParseTheme(short)
	if err != nil {
		t.Fatal(err)
	}
	if !themesEqual(t, changed, again) {
		t.Errorf("expected the short file to make the same theme:\n%s", short)
	}
	if theme.Palette.Accent == "red" {
		t.Error("expected Patch to leave the theme as it was")
	}
}

// themesEqual reports whether the themes have the same JSON.
func themesEqual(t *testing.T, a, b *Theme) bool {
	t.Helper()
	x, err := a.JSON()
	if err != nil {
		t.Fatal(err)
	}
	y, err := b.JSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(x) == string(y)
}

// TestThemeDir checks that the themes of a directory join the list, that
// a theme file can extend another one, and that a bad file is reported
// without hiding the good ones.
func TestThemeDir(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("paper-white.json", `{"name": "Paper White", "appearance": "light", "extends": "flexoki-light", "palette": {"paper": "#FFFFFF"}}`)
	write("paper-blue.json", `{"name": "Paper Blue", "extends": "paper-white", "palette": {"accent": "blue"}}`)
	write("loop.json", `{"name": "Loop", "extends": "loop"}`)
	write("broken.json", `{"name": `)
	write("notes.txt", `not a theme`)

	err := AddThemeDir(dir)
	if err == nil || !strings.Contains(err.Error(), "broken.json") {
		t.Errorf("expected an error about broken.json, got %v", err)
	}
	blue, err := LookupTheme("paper-blue")
	if err != nil {
		t.Fatal(err)
	}
	if blue.Palette.Paper != "#FFFFFF" || blue.Palette.Accent != "blue" || blue.Appearance != Light {
		t.Errorf("expected Paper Blue to extend Paper White, got %+v", blue.Palette)
	}
	if _, err := LookupTheme("loop"); err == nil || !strings.Contains(err.Error(), "extends itself") {
		t.Errorf("expected an error about a theme that extends itself, got %v", err)
	}

	found := false
	for _, info := range Themes() {
		if info.ID == "paper-white" {
			found = info.Path == filepath.Join(dir, "paper-white.json")
		}
		// Paper Blue gives no appearance: it has the one of its base.
		if info.ID == "paper-blue" && info.Appearance != Light {
			t.Errorf("expected paper-blue to be light, as the theme that it extends, got %s", info.Appearance)
		}
	}
	if !found {
		t.Error("expected paper-white in the list, with its path")
	}

	// A theme file can be loaded by its path too.
	if _, err := LoadTheme(filepath.Join(dir, "paper-white.json")); err != nil {
		t.Error(err)
	}
}

// TestThemeDirAgain checks that a directory that is added again gives the
// themes of its files as they are now.
func TestThemeDirAgain(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	accent := func(name string) Color {
		t.Helper()
		theme, err := LookupTheme(name)
		if err != nil {
			t.Fatal(err)
		}
		return theme.Palette.Accent
	}
	builtin := accent("tokyo-night")

	// A file with the name of a theme that is built in can extend it.
	write("tokyo-night.json", `{"name": "Tokyo Night", "extends": "tokyo-night", "palette": {"accent": "#111111"}}`)
	write("mine.json", `{"name": "Mine", "palette": {"accent": "#222222"}}`)
	if err := AddThemeDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := accent("tokyo-night"); got != "#111111" {
		t.Errorf("expected the file to change tokyo-night, got accent %s", got)
	}

	write("tokyo-night.json", `{"name": "Tokyo Night", "extends": "tokyo-night", "palette": {"accent": "#333333"}}`)
	write("mine.json", `{"name": "Mine", "palette": {"accent": "#444444"}}`)
	if err := AddThemeDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := accent("tokyo-night"); got != "#333333" {
		t.Errorf("expected the changed file, got accent %s", got)
	}
	if got := accent("mine"); got != "#444444" {
		t.Errorf("expected the changed file, got accent %s", got)
	}

	for _, name := range []string{"tokyo-night.json", "mine.json"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := AddThemeDir(dir); err != nil {
		t.Fatal(err)
	}
	if got := accent("tokyo-night"); got != builtin {
		t.Errorf("expected the built-in tokyo-night again, got accent %s", got)
	}
	if _, err := LookupTheme("mine"); !errors.Is(err, ErrThemeNotFound) {
		t.Errorf("expected no theme mine, got %v", err)
	}
}

// TestColors checks the forms of colors that a theme can have.
func TestColors(t *testing.T) {
	theme := DefaultTheme(Dark)
	theme.Text.Color = "#80808080"
	r, err := New(WithTheme(theme), WithColorProfile(TrueColor))
	if err != nil {
		t.Fatal(err)
	}
	for color, want := range map[Color]string{
		"#FFF":      "#FFFFFF",
		"#00ff00":   "#00FF00",
		"accent":    r.Color(Color(theme.Palette.Accent)),
		"#FFFFFF00": r.Color("paper"),
		"12":        "12",
		"":          "",
		"not-a-hue": "",
	} {
		if got := r.Color(color); got != want {
			t.Errorf("Color(%q): expected %q, got %q", color, want, got)
		}
	}

	for profile, want := range map[ColorProfile]string{
		TrueColor: "\x1b[38;2;255;0;0mx\x1b[m",
		ANSI256:   "\x1b[38;5;196mx\x1b[m",
		ANSI:      "\x1b[91mx\x1b[m",
		NoTTY:     "x",
	} {
		r, err := New(WithColorProfile(profile))
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Styled("x", Style{Color: "#FF0000"}); got != want {
			t.Errorf("profile %v: expected %q, got %q", profile, want, got)
		}
	}
}

// TestThemeSchema checks that the schema is JSON and knows the keys of a
// theme.
func TestThemeSchema(t *testing.T) {
	var schema struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(ThemeSchema(), &schema); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"$schema", "name", "extends", "palette", "heading", "h1", "code_block", "syntax", "pager"} {
		if _, ok := schema.Properties[key]; !ok {
			t.Errorf("expected the schema to have the key %q", key)
		}
	}

	// The schema in the docs, which theme files name, is the same.
	data, err := os.ReadFile(filepath.Join("docs", "schema", "theme.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(ThemeSchema()) {
		t.Error("docs/schema/theme.schema.json is old. Run go generate")
	}
}

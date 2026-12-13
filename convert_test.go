package folio

// The built-in themes are made from theme family files: JSON files with a
// list of themes, each with the colors of an editor and of its syntax. The
// converter is only a part of the tests, which make the built-in themes
// again: see TestPresets.

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ahm3tj4f/folio/internal/jsonc"
)

// A familyFile is a theme file of an editor that holds a family of
// themes, such as the dark and the light variant of one design.
type familyFile struct {
	Name   string        `json:"name"`
	Author string        `json:"author"`
	Themes []familyTheme `json:"themes"`
}

// A familyTheme is one theme of a family file.
type familyTheme struct {
	Name       string         `json:"name"`
	Appearance string         `json:"appearance"`
	Style      map[string]any `json:"style"`
}

// familySyntax tells which syntax style of folio each syntax style of a
// family file sets.
var familySyntax = map[string]string{
	"comment":          "comment",
	"comment.doc":      "comment.doc",
	"preproc":          "preproc",
	"keyword":          "keyword",
	"operator":         "operator",
	"punctuation":      "punctuation",
	"variable":         "variable",
	"variable.special": "variable.special",
	"function":         "function",
	"function.builtin": "function.builtin",
	"type":             "type",
	"constant":         "constant",
	"boolean":          "boolean",
	"property":         "property",
	"attribute":        "attribute",
	"tag":              "tag",
	"label":            "label",
	"namespace":        "namespace",
	"number":           "number",
	"string":           "string",
	"string.escape":    "string.escape",
	"string.regex":     "string.regex",
	"string.special":   "string.special",
	"title":            "heading",
	"emphasis":         "emphasis",
	"emphasis.strong":  "strong",
}

// convertThemes converts a family file to themes of folio. The built-in
// themes come from such files. A family file holds more than one theme,
// such as the dark and the light variant of one design, so the result can
// be more than one theme.
//
// Each theme takes its palette from the colors of the editor and of the
// terminal of the source theme, and its syntax styles from the syntax
// styles of the source theme. The other styles are the standard look of
// folio in the new palette. Colors that the file has no name for, such as
// orange, are made from the colors that it has.
func convertThemes(data []byte) ([]*Theme, error) {
	var family familyFile
	if err := jsonc.Unmarshal(data, &family); err != nil {
		return nil, fmt.Errorf("unable to read the themes: %w", err)
	}
	if len(family.Themes) == 0 {
		return nil, errors.New("unable to read the themes: the file has no list of themes in the key \"themes\"")
	}

	themes := make([]*Theme, 0, len(family.Themes))
	for i, source := range family.Themes {
		if source.Name == "" {
			return nil, fmt.Errorf("unable to read the themes: themes[%d] has no name", i)
		}
		theme := source.convert()
		theme.Author = family.Author
		if _, err := compile(theme, TrueColor); err != nil {
			return nil, fmt.Errorf("unable to convert the theme: %w", err)
		}
		themes = append(themes, theme)
	}
	return themes, nil
}

// convert returns the theme of folio that looks like the source theme.
func (z *familyTheme) convert() *Theme {
	appearance := Dark
	base := flexokiDark
	if z.Appearance == Light {
		appearance = Light
		base = flexokiLight
	}
	dark := appearance == Dark
	fallback := func(c Color) rcolor {
		rc, _, _ := parseColor(string(c))
		return rc
	}

	// The paper comes first: colors that let the paper show through are
	// mixed with it. A paper that lets the desktop show through is taken
	// as solid.
	paper, ok := z.color(rcolor{}, "editor.background", "background")
	if !ok {
		paper = fallback(base.Paper)
	}
	pick := func(or Color, keys ...string) rcolor {
		if c, ok := z.color(paper, keys...); ok {
			return c
		}
		return fallback(or)
	}

	// The extreme is the color with the most contrast to the paper. A
	// color that is too close to the paper to read moves towards it.
	extreme := rgb(0, 0, 0)
	if dark {
		extreme = rgb(255, 255, 255)
	}
	legible := func(c rcolor, ratio float64) rcolor {
		for step := 0; step < 20 && contrast(c, paper) < ratio; step++ {
			c = c.mix(extreme, 0.08)
		}
		return c
	}

	// Body text is the clearer of the text of the interface and the text
	// of the editor. In some themes, the text of the editor is quiet,
	// because code is mostly in the colors of its syntax. In others, the
	// text of the interface is.
	text := pick(base.Text, "text", "editor.foreground")
	if other := pick("", "editor.foreground"); other.isSet() && contrast(other, paper) > contrast(text, paper) {
		text = other
	}
	text = legible(text, 6)

	// Strong text stands out from body text, muted text steps back from
	// it, and faint text steps back further. The colors of the source theme
	// are taken only if they keep these steps.
	strong := text.mix(extreme, 0.5)
	muted := pick("", "text.muted")
	if !muted.isSet() || contrast(muted, paper) < 3.5 || contrast(muted, paper) > 0.8*contrast(text, paper) {
		muted = legible(paper.mix(text, 0.6), 3.5)
	}
	faint := pick("", "text.placeholder", "text.disabled", "editor.line_number")
	if !faint.isSet() || contrast(faint, paper) < 2.2 || contrast(faint, paper) > 0.8*contrast(muted, paper) {
		faint = legible(paper.mix(text, 0.36), 2.2)
	}

	// The panel is a little apart from the paper, and the highlight more.
	panel := rcolor{}
	for _, key := range []string{
		"editor.subheader.background", "surface.background", "element.background",
		"panel.background", "background", "tab_bar.background", "status_bar.background",
	} {
		if c, ok := z.color(paper, key); ok {
			if ratio := contrast(c, paper); ratio >= 1.04 && ratio <= 1.45 {
				panel = c
				break
			}
		}
	}
	if !panel.isSet() {
		panel = paper.mix(text, 0.07)
	}
	highlight := pick("", "element.selected", "editor.selection.background", "element.hover")
	if !highlight.isSet() || contrast(highlight, paper) < 1.2 || contrast(text, highlight) < 4 {
		highlight = paper.mix(text, 0.2)
	}

	red := pick(base.Red, "terminal.ansi.red", "error", "deleted")
	yellow := pick(base.Yellow, "terminal.ansi.yellow", "warning", "modified")
	green := pick(base.Green, "terminal.ansi.green", "success", "created")
	cyan := pick(base.Cyan, "terminal.ansi.cyan")
	blue := pick(base.Blue, "terminal.ansi.blue", "info")
	purple := pick(base.Purple, "terminal.ansi.magenta")

	// A family file has no orange: take it from a style that often has it.
	orange := red.mix(yellow, 0.5)
	for _, key := range []string{
		"syntax.constant", "syntax.number", "syntax.boolean", "syntax.attribute",
		"warning", "terminal.ansi.bright_yellow", "terminal.ansi.bright_red", "conflict",
	} {
		if c, ok := z.color(paper, key); ok && isOrange(c) {
			orange = c
			break
		}
	}
	// The magenta of most terminals is a purple. A pink goes with it.
	magenta := purple.mix(red, 0.45)
	if c, ok := z.color(paper, "terminal.ansi.bright_magenta"); ok && distance(c, purple) > 40 {
		magenta = c
	}

	accent := pick("", "text.accent")
	if !accent.isSet() || contrast(accent, paper) < 2.5 {
		accent = blue
	}
	link := pick("", "syntax.link_uri", "link_text.hover")
	if !link.isSet() || contrast(link, paper) < 2.5 {
		link = blue
	}

	// The colors of a terminal are made for its own background. On the
	// paper of the editor, some are hard to read, most of all on light
	// paper.
	const hueContrast = 3.2
	hex := func(c rcolor) Color { return Color(c.hex()) }
	hue := func(c rcolor) Color { return hex(legible(c, hueContrast)) }
	theme := NewTheme(z.Name, appearance, Palette{
		Paper:     hex(paper),
		Panel:     hex(panel),
		Highlight: hex(highlight),
		Text:      hex(text),
		Strong:    hex(strong),
		Muted:     hex(muted),
		Faint:     hex(faint),
		Accent:    hue(accent),
		Link:      hue(link),
		Red:       hue(red),
		Orange:    hue(orange),
		Yellow:    hue(yellow),
		Green:     hue(green),
		Cyan:      hue(cyan),
		Blue:      hue(blue),
		Purple:    hue(purple),
		Magenta:   hue(magenta),
	})

	// The syntax styles of the source theme take the place of the standard
	// ones. What the source theme does not style keeps the color of names.
	syntax := map[string]Style{
		"error":    {Color: "red"},
		"inserted": {Color: "green"},
		"deleted":  {Color: "red"},
	}
	styles, _ := z.Style["syntax"].(map[string]any)
	for sourceName, name := range familySyntax {
		entry, ok := styles[sourceName].(map[string]any)
		if !ok {
			continue
		}
		var style Style
		if value, ok := entry["color"].(string); ok {
			if c, alpha, ok := parseColor(value); ok {
				style.Color = hex(paper.mix(c, alpha))
			}
		}
		if value, _ := entry["font_style"].(string); value == "italic" || value == "oblique" {
			style.Italic = true
		}
		if weight, _ := entry["font_weight"].(float64); weight >= 600 {
			style.Bold = true
		}
		if style != (Style{}) {
			syntax[name] = style
		}
	}
	if _, ok := syntax["function.builtin"]; !ok {
		if style, ok := syntax["function"]; ok {
			syntax["function.builtin"] = style
		}
	}
	if _, ok := syntax["comment"]; !ok {
		syntax["comment"] = Style{Color: "faint", Italic: true}
	}
	theme.Syntax = syntax
	return theme
}

// color returns the first color that the style of the source theme has for
// one of the keys. A key that starts with "syntax." is the color of a
// syntax style. A color that lets the background show through is mixed
// with the paper.
func (z *familyTheme) color(paper rcolor, keys ...string) (rcolor, bool) {
	for _, key := range keys {
		var value string
		if name, ok := strings.CutPrefix(key, "syntax."); ok {
			styles, _ := z.Style["syntax"].(map[string]any)
			entry, _ := styles[name].(map[string]any)
			value, _ = entry["color"].(string)
		} else {
			value, _ = z.Style[key].(string)
		}
		c, alpha, ok := parseColor(value)
		if !ok || alpha == 0 {
			continue
		}
		if alpha < 1 && paper.isSet() {
			c = paper.mix(c, alpha)
		}
		return c, true
	}
	return rcolor{}, false
}

// luminance returns how light the color is, from 0 for black to 1 for
// white, as WCAG defines it.
func luminance(c rcolor) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.r) + 0.7152*channel(c.g) + 0.0722*channel(c.b)
}

// contrast returns the contrast ratio of the two colors, from 1 for the
// same color to 21 for black on white, as WCAG defines it.
func contrast(a, b rcolor) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// distance returns how far apart the two colors are.
func distance(a, b rcolor) float64 {
	dr := float64(a.r) - float64(b.r)
	dg := float64(a.g) - float64(b.g)
	db := float64(a.b) - float64(b.b)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

// isOrange reports whether the color is an orange: a strong color between
// red and yellow.
func isOrange(c rcolor) bool {
	r, g, b := float64(c.r)/255, float64(c.g)/255, float64(c.b)/255
	high, low := max(r, g, b), min(r, g, b)
	if high == 0 || high != r || (high-low)/high < 0.4 {
		return false
	}
	hue := 60 * (g - b) / (high - low)
	return hue >= 14 && hue <= 36
}

// TestConvertThemes checks that a family file turns into themes of folio
// that keep its colors.
func TestConvertThemes(t *testing.T) {
	// The file has a comment and commas at the end of lists, as editors
	// allow.
	themes, err := convertThemes(readTestdata(t, "family.json"))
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
		if _, err := convertThemes([]byte(bad)); err == nil {
			t.Errorf("%s: expected an error", bad)
		}
	}
}

package folio

import (
	"bytes"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ahm3tj4f/folio/internal/jsonc"
)

// presetsFrom makes the built-in themes again from the theme family files
// in the directories, which are separated as in PATH:
//
//	go test . -run TestPresets -presets DIR:DIR
var presetsFrom = flag.String("presets", "", "make the built-in themes again from the family files in these directories")

// A credit names the author of the design of a family of built-in themes,
// and where the design comes from.
type credit struct {
	prefix, author, source string
}

// credits gives the credit of each built-in theme, by the start of its ID.
// The first credit that matches wins.
var credits = []credit{
	{"ayu-glass-", "jansol", "https://github.com/jansol"},
	{"ayu-", "Ike Ku", "https://github.com/ayu-theme/ayu-colors"},
	{"catppuccin-espresso", "Jens Lystad", "https://github.com/jenslys"},
	{"catppuccin-iced-latte", "Jens Lystad", "https://github.com/jenslys"},
	{"catppuccin-", "Catppuccin", "https://github.com/catppuccin/catppuccin"},
	{"carbonfox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"dawnfox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"dayfox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"duskfox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"nightfox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"nordfox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"terafox", "EdenEast", "https://github.com/EdenEast/nightfox.nvim"},
	{"dracula", "Zeno Rocha", "https://draculatheme.com"},
	{"github-", "GitHub", "https://github.com/primer/github-vscode-theme"},
	{"gruvbox-", "Pavel Pertsev", "https://github.com/morhetz/gruvbox"},
	{"jetbrains-", "JetBrains", "https://www.jetbrains.com"},
	{"macos-classic-", "huacnlee", "https://github.com/huacnlee"},
	{"one-dark-pro", "Binaryify", "https://github.com/Binaryify/OneDark-Pro"},
	{"one-dark", "Atom", "https://github.com/atom/one-dark-syntax"},
	{"one-light", "Atom", "https://github.com/atom/one-light-syntax"},
	{"snazzy-theme", "Sindre Sorhus", "https://github.com/sindresorhus/hyper-snazzy"},
	{"tokyo-night", "enkia", "https://github.com/enkia/tokyo-night-vscode-theme"},
	{"vscode-dark-modern", "Microsoft", "https://github.com/microsoft/vscode"},
}

// creditOf returns the credit of the theme with the ID, and false if no
// credit matches it. Such a theme keeps the author of its family file.
func creditOf(id string) (credit, bool) {
	for _, c := range credits {
		if strings.HasPrefix(id, c.prefix) {
			return c, true
		}
	}
	return credit{}, false
}

// TestPresetCredits checks that each built-in theme gives the credit of
// its design.
func TestPresetCredits(t *testing.T) {
	for _, info := range Themes() {
		c, ok := creditOf(info.ID)
		if !ok {
			continue
		}
		if info.Author != c.author || info.Source != c.source {
			t.Errorf("%s: expected %q of %s, got %q of %s", info.ID, c.author, c.source, info.Author, info.Source)
		}
		theme, err := LookupTheme(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		if theme.Author != c.author || theme.Source != c.source {
			t.Errorf("%s: expected the file to give %q of %s, got %q of %s", info.ID, c.author, c.source, theme.Author, theme.Source)
		}
	}
}

// windowMark matches the part of the name of a theme that tells how its
// window looks, such as "(Blur)" or "- opaque".
var windowMark = regexp.MustCompile(`(?i)(\s*\[(heavy|light)\]|\s*\(blur\)|\s*-\s*(blurred|opaque)|\s+solid)$`)

// plainName returns the name of a theme without the marks that tell how its
// window looks. A page in a terminal has no window of its own.
func plainName(name string) string {
	for windowMark.MatchString(name) {
		name = windowMark.ReplaceAllString(name, "")
	}
	if strings.Count(name, "(") > strings.Count(name, ")") {
		name += ")"
	}
	return name
}

// repository finds the address of the repository in the manifest of an
// extension.
var repository = regexp.MustCompile(`(?m)^repository\s*=\s*"([^"]+)"`)

// TestPresets makes the built-in themes again. It runs only with -presets.
func TestPresets(t *testing.T) {
	if *presetsFrom == "" {
		t.Skip("use -presets DIR:DIR to make the built-in themes again")
	}

	var files []string
	for _, dir := range filepath.SplitList(*presetsFrom) {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(path, ".json") &&
				(path == dir || filepath.Base(filepath.Dir(path)) == "themes" || filepath.Dir(path) == filepath.Clean(dir)) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(files)

	type candidate struct {
		theme  *Theme
		file   string
		opaque bool
	}
	var candidates []candidate
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		themes, err := convertThemes(data)
		if err != nil {
			t.Logf("skip %s: %v", file, err)
			continue
		}
		source := ""
		if manifest, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(file)), "extension.toml")); err == nil {
			if m := repository.FindSubmatch(manifest); m != nil {
				source = string(m[1])
			}
		}
		for _, theme := range themes {
			c := candidate{theme: theme, file: file, opaque: opaque(data, theme.Name)}
			theme.Source = source
			theme.Name = plainName(theme.Name)
			if credit, ok := creditOf(ThemeID(theme.Name)); ok {
				theme.Author, theme.Source = credit.author, credit.source
			}
			candidates = append(candidates, c)
		}
	}

	// Some families have variants that differ only in what a terminal
	// cannot show, such as how much the desktop shows through the window.
	// Of themes with the same name, the one with an opaque window stays.
	// Of themes that look the same, the one with the shortest name stays:
	// it is the plain one.
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].opaque != candidates[j].opaque {
			return candidates[i].opaque
		}
		a, b := candidates[i].theme.Name, candidates[j].theme.Name
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})

	old, err := filepath.Glob(filepath.Join("themes", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range old {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]string{DefaultDarkTheme: "folio", DefaultLightTheme: "folio"}
	looks := map[string]string{}
	var index []ThemeInfo
	for _, c := range candidates {
		theme := c.theme
		id := ThemeID(theme.Name)
		if from, ok := seen[id]; ok {
			t.Logf("skip %q of %s: %s has a theme with this name", theme.Name, filepath.Base(c.file), filepath.Base(from))
			continue
		}
		look, _ := json.Marshal(struct {
			Palette Palette
			Syntax  map[string]Style
		}{theme.Palette, theme.Syntax})
		if same, ok := looks[string(look)]; ok {
			t.Logf("skip %q of %s: it looks the same as %q", theme.Name, filepath.Base(c.file), same)
			continue
		}
		looks[string(look)] = theme.Name
		seen[id] = c.file

		data, err := theme.DiffJSON(nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("themes", id+".json"), data, 0o644); err != nil { //nolint:gosec // a theme of the repository
			t.Fatal(err)
		}
		index = append(index, ThemeInfo{ID: id, Name: theme.Name, Appearance: theme.Appearance, Author: theme.Author, Source: theme.Source})
	}

	sort.Slice(index, func(i, j int) bool { return index[i].ID < index[j].ID })
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, info := range index {
		line, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("  ")
		b.Write(line)
		if i < len(index)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]\n")
	if err := os.WriteFile(filepath.Join("themes", "index.json"), b.Bytes(), 0o644); err != nil { //nolint:gosec // the index of the repository
		t.Fatal(err)
	}
	t.Logf("wrote %d themes", len(index))
}

// opaque reports whether the window of the theme with the name, in the
// family file, is opaque.
func opaque(data []byte, name string) bool {
	var family struct {
		Themes []struct {
			Name  string `json:"name"`
			Style struct {
				Appearance string `json:"background.appearance"`
			} `json:"style"`
		} `json:"themes"`
	}
	if err := jsonc.Unmarshal(data, &family); err != nil {
		return true
	}
	for _, theme := range family.Themes {
		if theme.Name == name {
			return theme.Style.Appearance == "" || theme.Style.Appearance == "opaque"
		}
	}
	return true
}

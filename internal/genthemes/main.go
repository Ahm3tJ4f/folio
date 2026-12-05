// Command genthemes makes the themes that are built into folio from theme
// files of the Zed editor.
//
// Usage:
//
//	go run ./internal/genthemes -out themes FILE_OR_DIR...
//
// Each argument is a Zed theme file, or a directory with Zed extensions or
// theme files in it. The command writes one theme file of folio for each
// theme, and an index of all of them.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/jsonc"
)

// zedSource is where the themes that are built into Zed come from.
const zedSource = "https://github.com/zed-industries/zed"

var repository = regexp.MustCompile(`(?m)^repository\s*=\s*"([^"]+)"`)

// windowMark matches the part of the name of a Zed theme that tells how its
// window looks, such as "(Blur)" or "- opaque".
var windowMark = regexp.MustCompile(`(?i)(\s*\[(heavy|light)\]|\s*\(blur\)|\s*-\s*(blurred|opaque)|\s+solid)$`)

// plainName returns the name of a Zed theme without the marks that tell
// how its window looks. A page in a terminal has no window of its own.
func plainName(name string) string {
	for windowMark.MatchString(name) {
		name = windowMark.ReplaceAllString(name, "")
	}
	if strings.Count(name, "(") > strings.Count(name, ")") {
		name += ")"
	}
	return name
}

func main() {
	out := flag.String("out", "themes", "the directory to write the themes to")
	flag.Parse()
	log.SetFlags(0)

	var files []string
	for _, arg := range flag.Args() {
		err := filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(path, ".json") && (path == arg || filepath.Base(filepath.Dir(path)) == "themes" || filepath.Dir(path) == filepath.Clean(arg)) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			log.Fatal(err)
		}
	}
	sort.Strings(files)

	// The standard themes of folio are written by hand.
	seen := map[string]string{
		folio.DefaultDarkTheme:  "folio",
		folio.DefaultLightTheme: "folio",
	}
	looks := map[string]string{}
	var index []folio.ThemeInfo

	type candidate struct {
		theme  *folio.Theme
		file   string
		opaque bool
	}
	var candidates []candidate
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		themes, err := folio.ThemesFromZed(data)
		if err != nil {
			log.Printf("skip %s: %v", file, err)
			continue
		}

		source := zedSource
		if manifest, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(file)), "extension.toml")); err == nil {
			if m := repository.FindSubmatch(manifest); m != nil {
				source = string(m[1])
			}
		}
		for _, theme := range themes {
			c := candidate{theme: theme, file: file, opaque: opaque(data, theme.Name)}
			theme.Source = source
			theme.Name = plainName(theme.Name)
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

	for _, c := range candidates {
		theme, file := c.theme, c.file
		id := folio.ThemeID(theme.Name)
		if from, ok := seen[id]; ok {
			log.Printf("skip %q of %s: %s has a theme with this name", theme.Name, filepath.Base(file), filepath.Base(from))
			continue
		}
		look, _ := json.Marshal(struct {
			Palette folio.Palette
			Syntax  map[string]folio.Style
		}{theme.Palette, theme.Syntax})
		if same, ok := looks[string(look)]; ok {
			log.Printf("skip %q of %s: it looks the same as %q", theme.Name, filepath.Base(file), same)
			continue
		}
		looks[string(look)] = theme.Name
		seen[id] = file

		data, err := theme.DiffJSON(nil)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*out, id+".json"), data, 0o644); err != nil { //nolint:gosec
			log.Fatal(err)
		}
		index = append(index, folio.ThemeInfo{
			ID: id, Name: theme.Name, Appearance: theme.Appearance, Author: theme.Author, Source: theme.Source,
		})
	}

	sort.Slice(index, func(i, j int) bool { return index[i].ID < index[j].ID })
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, info := range index {
		line, err := json.Marshal(info)
		if err != nil {
			log.Fatal(err)
		}
		b.WriteString("  ")
		b.Write(line)
		if i < len(index)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]\n")
	if err := os.WriteFile(filepath.Join(*out, "index.json"), b.Bytes(), 0o644); err != nil { //nolint:gosec
		log.Fatal(err)
	}
	fmt.Printf("wrote %d themes to %s\n", len(index), *out)
}

// opaque reports whether the window of the theme with the name, in the Zed
// theme file, is opaque.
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

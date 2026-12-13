package folio

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/ahm3tj4f/folio/internal/jsonc"
	"github.com/ahm3tj4f/folio/internal/suggest"
	"github.com/ahm3tj4f/folio/themes"
)

// ErrThemeNotFound is the error when no theme has the name that was asked
// for. Use errors.Is to test for it.
var ErrThemeNotFound = errors.New("theme not found")

// The names of the standard themes.
const (
	DefaultDarkTheme  = "flexoki-dark"
	DefaultLightTheme = "flexoki-light"
)

// presets holds the theme files that are built into folio. The index lists
// them, so folio can show the list without reading each file.
var presets = themes.FS

// A ThemeInfo describes a theme that folio knows.
type ThemeInfo struct {
	// ID is the name that selects the theme, such as "tokyo-night".
	ID string `json:"id"`
	// Name is the name of the theme as it is shown, such as "Tokyo Night".
	Name string `json:"name"`
	// Appearance is "dark" or "light".
	Appearance string `json:"appearance"`
	// Author is the person who made the theme.
	Author string `json:"author,omitempty"`
	// Source tells where the theme comes from.
	Source string `json:"source,omitempty"`
	// Path is the file of the theme. It is empty for a theme that is built
	// into folio.
	Path string `json:"path,omitempty"`
}

// A themeEntry is a theme in the registry. The theme is read when it is
// first asked for.
type themeEntry struct {
	info    ThemeInfo
	data    func() ([]byte, error) // reads the theme file, if the theme has one
	extends string                 // the theme that the file extends, if any

	// shadowed is the theme with the same name that this one took the
	// place of. A theme file can extend it: a file named tokyo-night can
	// extend the tokyo-night that is built in.
	shadowed *themeEntry

	mu    sync.Mutex
	theme *Theme
}

// get returns a copy of the theme of the entry. The entries in seen are the
// themes that extend this one, so a theme that extends itself is found.
func (e *themeEntry) get(seen []*themeEntry) (*Theme, error) {
	e.mu.Lock()
	theme := e.theme
	e.mu.Unlock()
	if theme != nil {
		return theme.Clone(), nil
	}

	if slices.Contains(seen, e) {
		return nil, fmt.Errorf("theme %q extends itself", e.info.Name)
	}
	seen = append(seen, e)

	data, err := e.data()
	if err != nil {
		return nil, fmt.Errorf("unable to read theme: %w", err)
	}
	var patch map[string]any
	if err := jsonc.Unmarshal(data, &patch); err != nil {
		return nil, fmt.Errorf("unable to read theme: %w", err)
	}
	theme, err = themeFromPatch(patch, e.info.Name, func(name string) (*Theme, error) {
		if ThemeID(name) == e.info.ID && e.shadowed != nil {
			return e.shadowed.get(seen)
		}
		return lookupTheme(name, seen)
	})
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	e.theme = theme
	e.mu.Unlock()
	return theme.Clone(), nil
}

var registry = struct {
	sync.RWMutex
	once    sync.Once
	entries map[string]*themeEntry
}{}

// initRegistry fills the registry with the themes that are built into
// folio.
func initRegistry() {
	registry.once.Do(func() {
		registry.entries = map[string]*themeEntry{}

		for _, appearance := range []string{Dark, Light} {
			theme := DefaultTheme(appearance)
			theme.Author = "Steph Ango"
			theme.Source = "https://stephango.com/flexoki"
			registry.entries[ThemeID(theme.Name)] = &themeEntry{info: infoOf(theme, ""), theme: theme}
		}

		data, err := presets.ReadFile("index.json")
		if err != nil {
			return // no presets were generated
		}
		var index []ThemeInfo
		if err := json.Unmarshal(data, &index); err != nil {
			panic("folio: the index of the built-in themes is broken: " + err.Error())
		}
		for _, info := range index {
			file := info.ID + ".json"
			registry.entries[info.ID] = &themeEntry{
				info: info,
				data: func() ([]byte, error) { return presets.ReadFile(file) },
			}
		}
	})
}

// infoOf returns the description of the theme, which comes from the file at
// the path.
func infoOf(theme *Theme, path string) ThemeInfo {
	return ThemeInfo{
		ID:         ThemeID(theme.Name),
		Name:       theme.Name,
		Appearance: theme.Appearance,
		Author:     theme.Author,
		Source:     theme.Source,
		Path:       path,
	}
}

// ThemeID returns the name that selects a theme: the name of the theme in
// small letters, with hyphens between the words. For example, the ID of
// "Catppuccin Frappé" is "catppuccin-frappe".
func ThemeID(name string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range strings.ToLower(name) {
		if plain, ok := plainLetters[r]; ok {
			r = plain
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if hyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			hyphen = false
			b.WriteRune(r)
		default:
			hyphen = true
		}
	}
	return b.String()
}

// plainLetters maps letters with a mark to the letter without it.
var plainLetters = map[rune]rune{
	'á': 'a', 'à': 'a', 'â': 'a', 'ä': 'a', 'ã': 'a', 'å': 'a',
	'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e',
	'í': 'i', 'ì': 'i', 'î': 'i', 'ï': 'i',
	'ó': 'o', 'ò': 'o', 'ô': 'o', 'ö': 'o', 'õ': 'o',
	'ú': 'u', 'ù': 'u', 'û': 'u', 'ü': 'u',
	'ç': 'c', 'ñ': 'n',
}

// Themes returns the themes that folio knows, in the order of their names:
// the themes that are built in, and the themes that were added with
// [RegisterTheme] and [AddThemeDir].
func Themes() []ThemeInfo {
	initRegistry()
	registry.RLock()
	defer registry.RUnlock()

	infos := make([]ThemeInfo, 0, len(registry.entries))
	for _, entry := range registry.entries {
		info := entry.info
		if info.Appearance == "" {
			info.Appearance = appearanceOf(entry)
		}
		infos = append(infos, info)
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].ID < infos[j].ID })
	return infos
}

// appearanceOf returns the appearance of a theme file that does not give
// one: the appearance of the theme that it extends. The caller holds the
// lock of the registry.
func appearanceOf(entry *themeEntry) string {
	for range 16 { // a longer chain is a loop, which lookupTheme reports
		if entry.info.Appearance != "" {
			return entry.info.Appearance
		}
		base := registry.entries[ThemeID(entry.extends)]
		if entry.extends == "" || base == nil {
			break
		}
		if base == entry {
			base = entry.shadowed
		}
		if base == nil {
			break
		}
		entry = base
	}
	return Dark
}

// LookupTheme returns a copy of the theme with the name. The name is not
// exact: "Tokyo Night", "tokyo-night", and "tokyo_night" are the same
// theme. If no theme has the name, the error wraps [ErrThemeNotFound] and
// tells the name that is most like it.
func LookupTheme(name string) (*Theme, error) {
	return lookupTheme(name, nil)
}

// lookupTheme returns a copy of the theme with the name. The entries in
// seen are the themes that extend it.
func lookupTheme(name string, seen []*themeEntry) (*Theme, error) {
	initRegistry()
	id := ThemeID(name)

	registry.RLock()
	entry, ok := registry.entries[id]
	registry.RUnlock()

	if !ok {
		registry.RLock()
		ids := sortedKeys(registry.entries)
		registry.RUnlock()
		if best := suggest.Closest(id, ids); best != "" {
			return nil, fmt.Errorf("%w: %q. Did you mean %q?", ErrThemeNotFound, name, best)
		}
		return nil, fmt.Errorf("%w: %q", ErrThemeNotFound, name)
	}
	theme, err := entry.get(seen)
	if err != nil {
		if entry.info.Path != "" {
			return nil, fmt.Errorf("%s: %w", entry.info.Path, err)
		}
		return nil, fmt.Errorf("theme %q: %w", name, err)
	}
	return theme, nil
}

// RegisterTheme adds the theme to the themes that folio knows, so
// [LookupTheme] and the "extends" key of theme files can find it by its
// name. A theme with the same name is replaced.
func RegisterTheme(theme *Theme) {
	initRegistry()
	theme = theme.Clone()

	registry.Lock()
	defer registry.Unlock()
	registry.entries[ThemeID(theme.Name)] = &themeEntry{info: infoOf(theme, ""), theme: theme}
}

// AddThemeDir adds the theme files in the directory to the themes that
// folio knows. A theme file is a JSON file that [ParseTheme] can read. A
// theme in the directory replaces a theme with the same name. A directory
// that does not exist adds nothing.
//
// Add a directory again after its files change: the themes of the
// directory are then read again, and the themes of files that are gone
// are removed.
//
// A file that is not a good theme does not stop the others: AddThemeDir
// adds the rest and returns the problems of all bad files.
func AddThemeDir(dir string) error {
	initRegistry()

	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return fmt.Errorf("unable to list themes: %w", err)
	}
	forgetThemeDir(dir)

	var errs []error
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("unable to read theme: %w", err))
			continue
		}

		// Read only the head of the file now. The theme is checked when
		// it is first used, because it can extend a theme that comes
		// later.
		var head struct {
			Name       string `json:"name"`
			Appearance string `json:"appearance"`
			Author     string `json:"author"`
			Source     string `json:"source"`
			Extends    string `json:"extends"`
		}
		if err := jsonc.Unmarshal(data, &head); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if head.Name == "" {
			head.Name = strings.TrimSuffix(filepath.Base(path), ".json")
		}
		if head.Appearance == "" && head.Extends == "" {
			head.Appearance = Dark
		}

		info := ThemeInfo{
			ID:         ThemeID(head.Name),
			Name:       head.Name,
			Appearance: head.Appearance,
			Author:     head.Author,
			Source:     head.Source,
			Path:       path,
		}
		registry.Lock()
		registry.entries[info.ID] = &themeEntry{
			info:     info,
			data:     func() ([]byte, error) { return data, nil },
			extends:  head.Extends,
			shadowed: registry.entries[info.ID],
		}
		registry.Unlock()
	}
	return errors.Join(errs...)
}

// forgetThemeDir removes the themes that came from the files of the
// directory. Each theme that one of them took the place of comes back.
func forgetThemeDir(dir string) {
	fromDir := func(e *themeEntry) bool {
		return e != nil && e.info.Path != "" && filepath.Dir(e.info.Path) == filepath.Clean(dir)
	}
	registry.Lock()
	defer registry.Unlock()
	for id, entry := range registry.entries {
		if !fromDir(entry) {
			continue
		}
		for fromDir(entry) {
			entry = entry.shadowed
		}
		if entry == nil {
			delete(registry.entries, id)
		} else {
			registry.entries[id] = entry
		}
	}
}

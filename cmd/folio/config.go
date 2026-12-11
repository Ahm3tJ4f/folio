package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/jsonc"
	"github.com/ahm3tj4f/folio/internal/suggest"
	"github.com/spf13/pflag"
)

const (
	configFileName = "config.json"
	themesDirName  = "themes"

	themeAuto  = "auto"  // the theme that suits the system
	themeDark  = "dark"  // the dark theme of the settings
	themeLight = "light" // the light theme of the settings
)

// settings holds what the user can set. A setting comes from, in order,
// its default, the config file, the environment, and the flags. A later
// one wins.
type settings struct {
	// Theme is the name of a theme, the path of a theme file, or "auto",
	// "dark", or "light".
	Theme string `json:"theme"`
	// DarkTheme and LightTheme are the themes that "auto", "dark", and
	// "light" stand for.
	DarkTheme  string `json:"dark_theme"`
	LightTheme string `json:"light_theme"`
	// Width is the widest that the text column gets.
	Width int `json:"width"`
	// Mouse lets the pager use the mouse: the wheel scrolls, and a drag
	// selects and copies text.
	Mouse bool `json:"mouse"`
	// Links is how the page shows where links go.
	Links folio.LinkMode `json:"links"`
	// Style is a part of a theme that is laid over the theme in use.
	Style json.RawMessage `json:"style,omitempty"`
}

// defaultSettings returns the settings that folio has with no config file,
// no environment variables, and no flags.
func defaultSettings() settings {
	return settings{
		Theme:      themeAuto,
		DarkTheme:  folio.DefaultDarkTheme,
		LightTheme: folio.DefaultLightTheme,
		Width:      78,
		Mouse:      true,
		Links:      folio.LinksInline,
	}
}

// configDir returns the directory of the config file and the themes of the
// user: $FOLIO_CONFIG_DIR, or the folio directory in $XDG_CONFIG_HOME, or
// ~/.config/folio.
func configDir() string {
	if dir := os.Getenv("FOLIO_CONFIG_DIR"); dir != "" {
		return dir
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "folio")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "folio")
}

// configFile returns the path of the config file.
func configFile() string {
	return filepath.Join(configDir(), configFileName)
}

// themesDir returns the directory of the themes of the user.
func themesDir() string {
	return filepath.Join(configDir(), themesDirName)
}

// loadSettings returns the settings: the defaults, changed by the config
// file, then by the environment, then by the flags that were given.
func loadSettings(flags *pflag.FlagSet) (settings, error) {
	s := defaultSettings()
	if configDir() != "" {
		if err := s.readFile(configFile()); err != nil {
			return s, err
		}
	}
	if err := s.readEnv(os.Getenv); err != nil {
		return s, err
	}
	if err := s.readFlags(flags); err != nil {
		return s, err
	}
	return s, s.validate()
}

// readFile changes the settings to what the config file says. No file is
// not an error.
func (s *settings) readFile(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("unable to read the config file: %w", err)
	}

	// A key that folio does not know is probably a typing error. The
	// standard decoder would skip it without a word.
	var keys map[string]json.RawMessage
	if err := jsonc.Unmarshal(data, &keys); err != nil {
		return fmt.Errorf("unable to read %s: %w", path, err)
	}
	known := settingKeys()
	for key := range keys {
		if _, ok := known[key]; ok || key == "$schema" {
			continue
		}
		msg := fmt.Sprintf("unable to read %s: unknown key %q", path, key)
		if hint := suggest.Closest(key, sortedKeys(known)); hint != "" {
			msg += fmt.Sprintf(". Did you mean %q?", hint)
		}
		return errors.New(msg)
	}
	if err := jsonc.Unmarshal(data, s); err != nil {
		return fmt.Errorf("unable to read %s: %w", path, err)
	}
	return nil
}

// settingKeys returns the keys of the config file.
func settingKeys() map[string]struct{} {
	var keys map[string]json.RawMessage
	data, _ := json.Marshal(settings{Style: json.RawMessage("{}")})
	_ = json.Unmarshal(data, &keys)
	known := make(map[string]struct{}, len(keys))
	for key := range keys {
		known[key] = struct{}{}
	}
	return known
}

// sortedKeys returns the keys of the map in order.
func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// readEnv changes the settings to what the environment says. The function
// getenv returns the value of an environment variable.
func (s *settings) readEnv(getenv func(string) string) error {
	for key, target := range map[string]*string{
		"FOLIO_THEME":       &s.Theme,
		"FOLIO_DARK_THEME":  &s.DarkTheme,
		"FOLIO_LIGHT_THEME": &s.LightTheme,
	} {
		if v := getenv(key); v != "" {
			*target = v
		}
	}
	if v := getenv("FOLIO_LINKS"); v != "" {
		s.Links = folio.LinkMode(v)
	}
	if v := getenv("FOLIO_WIDTH"); v != "" {
		width, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("FOLIO_WIDTH must be a number, got %q", v)
		}
		s.Width = width
	}
	if v := getenv("FOLIO_ENABLE_MOUSE"); v != "" {
		mouse, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("FOLIO_ENABLE_MOUSE must be true or false, got %q", v)
		}
		s.Mouse = mouse
	}
	return nil
}

// readFlags changes the settings to what the flags say. Only the flags
// that were given count.
func (s *settings) readFlags(flags *pflag.FlagSet) error {
	var err error
	flags.Visit(func(f *pflag.Flag) {
		switch f.Name {
		case "theme":
			s.Theme = f.Value.String()
		case "width":
			s.Width, err = flags.GetInt("width")
		case "mouse":
			s.Mouse, err = flags.GetBool("mouse")
		case "links":
			s.Links = folio.LinkMode(f.Value.String())
		}
	})
	if err != nil {
		return fmt.Errorf("unable to read flags: %w", err)
	}
	return nil
}

// validate checks the settings.
func (s *settings) validate() error {
	if s.Width < folio.MinMeasure {
		return fmt.Errorf("the width must be at least %d, got %d", folio.MinMeasure, s.Width)
	}
	switch s.Links {
	case folio.LinksInline, folio.LinksHyperlink, folio.LinksHidden:
	default:
		return fmt.Errorf("links must be %q, %q, or %q, got %q",
			folio.LinksInline, folio.LinksHyperlink, folio.LinksHidden, s.Links)
	}
	return nil
}

// themeName returns the name of the theme to use. The function system
// returns the appearance of the system. It is called only if the theme is
// "auto".
func (s *settings) themeName(system func() string) string {
	name := s.Theme
	if name == themeAuto || name == "" {
		name = system()
	}
	switch name {
	case themeDark:
		return s.DarkTheme
	case themeLight:
		return s.LightTheme
	default:
		return name
	}
}

// loadTheme returns the theme with the name, or from the file at the path,
// with the style of the settings laid over it.
func (s *settings) loadTheme(name string) (*folio.Theme, error) {
	theme, err := folio.LoadTheme(name)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	if len(s.Style) == 0 {
		return theme, nil
	}
	if theme, err = theme.Patch(s.Style); err != nil {
		return nil, fmt.Errorf("unable to use the style of the config file: %w", err)
	}
	return theme, nil
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/suggest"
	"github.com/spf13/cobra"
)

// defaultConfigFile is the config file that "folio config init" writes.
const defaultConfigFile = `{
  // The theme: the name of a theme, the path of a theme file, or "auto",
  // "dark", or "light". Run "folio themes" to see the themes.
  "theme": "auto",

  // The themes that "auto", "dark", and "light" stand for.
  "dark_theme": "flexoki-dark",
  "light_theme": "flexoki-light",

  // The widest that the text column gets, in cells.
  "width": 78,

  // Use the mouse in the pager: the wheel scrolls, and a drag selects and
  // copies text. Set it to false to let the terminal select text.
  "mouse": true,

  // Where links go: "inline" shows the address after the text of a link,
  // "hyperlink" makes the text a link that the terminal can open, and
  // "hidden" shows the text only.
  "links": "inline",

  // Keep the heading of the section that you read at the top of the
  // pager. The key p turns it off and on while you read.
  "pin_headings": true,

  // A style that is laid over the theme in use. It has the keys of a theme
  // file. Run "folio themes show" to see them.
  "style": {
    // "code_block": { "line_numbers": true },
    // "table": { "border": "rounded" }
  }
}
`

// configCmd returns the command that prints the settings, with the command
// that writes a config file below it.
func configCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Print the settings and where they come from",
		Long: `Print the settings of folio, and the paths of the config file and of the
themes directory of the user.

A setting comes from, in order: its default, the config file, an
environment variable, and a flag. A later one wins.

  Key in the config file   Environment variable   Flag
  theme                    FOLIO_THEME            --theme
  dark_theme               FOLIO_DARK_THEME
  light_theme              FOLIO_LIGHT_THEME
  width                    FOLIO_WIDTH            --width
  mouse                    FOLIO_ENABLE_MOUSE     --mouse
  pin_headings             FOLIO_PIN_HEADINGS     --pin-headings
  links                    FOLIO_LINKS            --links
  style

The config file is config.json in $FOLIO_CONFIG_DIR, or in the folio
directory of $XDG_CONFIG_HOME, or in ~/.config/folio. It can have comments.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, statErr := os.Stat(configFile())
			if flags.json {
				return writeJSON(struct {
					ConfigFile   string `json:"config_file"`
					ConfigExists bool   `json:"config_exists"`
					ThemesDir    string `json:"themes_dir"`
					ActiveTheme  string `json:"active_theme"`
					settings
				}{configFile(), statErr == nil, themesDir(), folio.ThemeID(cfg.themeName(systemTheme)), cfg})
			}

			p, err := newPrinter()
			if err != nil {
				return err
			}
			row := func(name, value, note string) {
				fmt.Fprintf(p, "%s  %s", p.styled(fmt.Sprintf("%-12s", name), quiet), value)
				if note != "" {
					fmt.Fprintf(p, "  %s", p.styled(note, quiet))
				}
				fmt.Fprintln(p)
			}
			var missing string
			if statErr != nil {
				missing = "(not there: run \"folio config init\" to write it)"
			}
			row("config file", tildePath(configFile()), missing)
			row("themes dir", tildePath(themesDir()), "")
			var active string
			if name := cfg.themeName(systemTheme); name != cfg.Theme {
				active = "(now " + name + ")"
			}
			row("theme", cfg.Theme, active)
			row("dark_theme", cfg.DarkTheme, "")
			row("light_theme", cfg.LightTheme, "")
			row("width", fmt.Sprint(cfg.Width), "")
			row("mouse", fmt.Sprint(cfg.Mouse), "")
			row("links", string(cfg.Links), "")
			row("pin_headings", fmt.Sprint(cfg.PinHeadings), "")
			var style map[string]json.RawMessage
			if json.Unmarshal(cfg.Style, &style) == nil && len(style) > 0 {
				keys := make([]string, 0, len(style))
				for key := range style {
					keys = append(keys, key)
				}
				sort.Strings(keys)
				row("style", strings.Join(keys, ", "), `(run "folio style" to see it)`)
			}
			return p.done()
		},
	}
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")

	var force bool
	init := &cobra.Command{
		Use:   "init",
		Short: "Write a config file with the default settings",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := writeNewFile(configFile(), []byte(defaultConfigFile), force); err != nil {
				return err
			}
			fmt.Println(configFile())
			return nil
		},
	}
	init.Flags().BoolVar(&force, "force", false, "write over a file that exists")
	cmd.AddCommand(init, configSetCmd())
	return cmd
}

// configSetCmd returns the command that changes one setting in the config
// file.
func configSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set KEY VALUE",
		Short: "Change a setting in the config file",
		Long: `Change a setting in the config file, and keep the rest of the file with
its comments. Without a config file, it writes one first.

The keys are theme, dark_theme, light_theme, width, mouse, links, and
pin_headings. To change the style, use "folio style set".

Folio checks the new settings before it writes them. A pager or a viewer
that is open takes the change at once.`,
		Example: `  folio config set theme tokyo-night
  folio config set dark_theme catppuccin-mocha
  folio config set width 90
  folio config set links hyperlink`,
		Args: cobra.ExactArgs(2),
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return settingNames, cobra.ShellCompDirectiveNoFileComp
			case 1:
				switch args[0] {
				case keyTheme, keyDarkTheme, keyLightTheme:
					return completeThemes(nil, nil, "")
				case keyMouse, keyPin:
					return []string{"true", "false"}, cobra.ShellCompDirectiveNoFileComp
				case keyLinks:
					return []string{string(folio.LinksInline), string(folio.LinksHyperlink), string(folio.LinksHidden)}, cobra.ShellCompDirectiveNoFileComp
				}
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(_ *cobra.Command, args []string) error {
			value, err := settingValue(args[0], args[1])
			if err != nil {
				return err
			}
			return setConfig(args[0], value)
		},
	}
}

// settingNames are the keys that "folio config set" changes.
var settingNames = []string{keyTheme, keyDarkTheme, keyLightTheme, keyWidth, keyMouse, keyLinks, keyPin}

// settingValue returns the value of the text for the key of the config
// file.
func settingValue(key, text string) (any, error) {
	switch key {
	case keyTheme, keyDarkTheme, keyLightTheme, keyLinks:
		return text, nil
	case keyWidth:
		width, err := strconv.Atoi(text)
		if err != nil {
			return nil, fmt.Errorf("the width must be a number, got %q", text)
		}
		return width, nil
	case keyMouse, keyPin:
		on, err := strconv.ParseBool(text)
		if err != nil {
			return nil, fmt.Errorf("%s must be true or false, got %q", key, text)
		}
		return on, nil
	case keyStyle:
		return nil, errors.New(`use "folio style set" to change the style`)
	}
	msg := fmt.Sprintf("unknown key %q: use one of %s", key, strings.Join(settingNames, ", "))
	if hint := suggest.Closest(key, settingNames); hint != "" {
		msg = fmt.Sprintf("unknown key %q. Did you mean %q?", key, hint)
	}
	return nil, errors.New(msg)
}

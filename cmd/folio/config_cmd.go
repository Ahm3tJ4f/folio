package main

import (
	"fmt"
	"os"

	"github.com/ahm3tj4f/folio"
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
				fmt.Fprintf(p, "%s  %s", p.styled(fmt.Sprintf("%-11s", name), quiet), value)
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
			if len(cfg.Style) > 0 {
				row("style", "set in the config file", "")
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
	cmd.AddCommand(init)
	return cmd
}

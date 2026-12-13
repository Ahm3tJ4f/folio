package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	_ "embed"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/jsonc"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// sample is the document that shows what a theme looks like.
//
//go:embed sample.md
var sample []byte

// swatch lists the colors of the palette that the list of themes shows.
var swatch = []folio.Color{"accent", "red", "orange", "yellow", "green", "cyan", "blue", "purple", "magenta"}

// themesCmd returns the command that lists the themes, with the commands
// that show, preview, and make themes below it.
func themesCmd() *cobra.Command {
	var dark, light bool
	cmd := &cobra.Command{
		Use:     "themes",
		Aliases: []string{"theme"},
		Short:   "List, preview, and make themes",
		Long: `List the themes of folio: the ones that are built in, and the ones in the
themes directory of the user.

To use a theme, give its name to --theme, set FOLIO_THEME, or set "theme"
in the config file. In the pager, press T to choose a theme.`,
		Example: `  folio themes                           list the themes
  folio themes --dark --json             list the dark themes as JSON
  folio themes preview tokyo-night       look at a theme
  folio themes show gruvbox-dark         print a theme as JSON
  folio themes new mine --from dracula   start a theme of your own
  folio themes save mine --use < t.json  save a whole theme, and use it
  folio themes check                     find problems in your themes
  folio themes reference                 every key of a theme file`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return listThemes(dark, light)
		},
	}
	cmd.Flags().BoolVar(&dark, "dark", false, "only the dark themes")
	cmd.Flags().BoolVar(&light, "light", false, "only the light themes")
	cmd.Flags().BoolVar(&flags.json, "json", false, "print the list as JSON")
	cmd.AddCommand(themeShowCmd(), themePreviewCmd(), themeNewCmd(), themeSaveCmd(), themeCheckCmd(), themeSchemaCmd(), themeReferenceCmd())
	return cmd
}

// listThemes prints the themes. On a terminal, each theme shows its
// colors. In a pipe, the fields of a theme are divided by tabs.
func listThemes(dark, light bool) error {
	var themes []folio.ThemeInfo
	for _, info := range folio.Themes() {
		if (dark && info.Appearance != folio.Dark) || (light && info.Appearance != folio.Light) {
			continue
		}
		themes = append(themes, info)
	}
	if flags.json {
		return writeJSON(themes)
	}

	out := bufio.NewWriter(os.Stdout)
	defer out.Flush() //nolint:errcheck
	profile := colorProfile()
	if profile <= folio.ASCII {
		for _, info := range themes {
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", info.ID, info.Appearance, printable(info.Name), printable(info.Source))
		}
		return nil
	}

	current := folio.ThemeID(cfg.themeName(systemTheme))
	var idWidth int
	for _, info := range themes {
		idWidth = max(idWidth, len(info.ID))
	}
	for _, info := range themes {
		theme, err := folio.LookupTheme(info.ID)
		if err != nil {
			warn(err)
			continue
		}
		r, err := folio.New(folio.WithTheme(theme), folio.WithColorProfile(profile))
		if err != nil {
			warn(fmt.Errorf("theme %s: %w", info.ID, err))
			continue
		}

		mark := "  "
		if info.ID == current {
			mark = "› "
		}
		colors := r.Styled(" Aa ", folio.Style{Color: "text", Background: "paper"})
		for _, c := range swatch {
			colors += r.Styled("● ", folio.Style{Color: c, Background: "paper"})
		}
		fmt.Fprintf(out, "%s%-*s  %s  %-5s  %s\n", mark, idWidth, info.ID, colors, info.Appearance, printable(info.Name))
	}
	return nil
}

// themeShowCmd returns the command that prints a theme as JSON.
func themeShowCmd() *cobra.Command {
	var short bool
	cmd := &cobra.Command{
		Use:   "show [THEME]",
		Short: "Print a theme as JSON",
		Long: `Print a theme as JSON, with every key that a theme file can have. Without
a name, it prints the theme in use.

The output is a good start for a theme of your own. With --short, it holds
only what differs from the standard look of folio.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeThemes,
		RunE: func(_ *cobra.Command, args []string) error {
			theme, err := themeOfArgs(args)
			if err != nil {
				return err
			}
			var data []byte
			if short {
				data, err = theme.DiffJSON(nil)
			} else {
				data, err = theme.JSON()
			}
			if err != nil {
				return fmt.Errorf("unable to print the theme: %w", err)
			}
			return writeRaw(data)
		},
	}
	cmd.Flags().BoolVar(&short, "short", false, "only what differs from the standard look")
	return cmd
}

// themeOfArgs returns the theme that the first argument names, or the
// theme in use if there is no argument.
func themeOfArgs(args []string) (*folio.Theme, error) {
	if len(args) > 0 {
		return folio.LoadTheme(args[0]) //nolint:wrapcheck
	}
	return loadTheme(cfg.themeName(systemTheme))
}

// themePreviewCmd returns the command that shows a sample document in a
// theme.
func themePreviewCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "preview [THEME]...",
		Short: "Show a sample document in a theme",
		Long: `Show a sample document in each of the themes, on the paper of the theme.
Without a name, it shows the theme in use. With --all, it shows every theme.`,
		ValidArgsFunction: completeThemes,
		RunE: func(_ *cobra.Command, args []string) error {
			if all {
				args = args[:0]
				for _, info := range folio.Themes() {
					args = append(args, info.ID)
				}
			}
			if len(args) == 0 {
				args = []string{cfg.themeName(systemTheme)}
			}
			return previewThemes(args)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "show every theme")
	return cmd
}

// previewThemes prints the sample document in each of the themes.
func previewThemes(names []string) error {
	width := min(cfg.Width, 72)
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		width = min(width, folio.Measure(w, cfg.Width))
	}
	profile := colorProfile()
	doc := folio.Parse(sample)

	out := bufio.NewWriter(os.Stdout)
	defer out.Flush() //nolint:errcheck
	for i, name := range names {
		theme, err := loadTheme(name)
		if err != nil {
			return err
		}
		r, err := folio.New(
			folio.WithTheme(theme), folio.WithWidth(width), folio.WithColorProfile(profile),
			folio.WithPaper(true), folio.WithMargin(1), folio.WithTitle(theme.Name),
		)
		if err != nil {
			return fmt.Errorf("unable to use theme %s: %w", name, err)
		}
		page, err := r.RenderDocument(doc)
		if err != nil {
			return fmt.Errorf("unable to render the sample: %w", err)
		}
		if i > 0 {
			fmt.Fprintln(out)
		}
		for _, line := range page.Lines {
			fmt.Fprintln(out, r.Paint("  "+line, width+4))
		}
	}
	return nil
}

// themeNewCmd returns the command that starts a theme file in the themes
// directory of the user.
func themeNewCmd() *cobra.Command {
	var from string
	var force bool
	cmd := &cobra.Command{
		Use:   "new NAME",
		Short: "Start a theme of your own",
		Long: `Write a theme file with the name to the themes directory of the user. The
theme extends another theme, so the file holds only what you change.
Without --from, it extends the theme in use.`,
		Example: `  folio themes new "Night Shift" --from tokyo-night`,
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if from == "" {
				from = cfg.themeName(systemTheme)
			}
			base, err := folio.LoadTheme(from)
			if err != nil {
				return err //nolint:wrapcheck
			}
			name, _ := json.Marshal(args[0])
			extends, _ := json.Marshal(folio.ThemeID(base.Name))
			data := fmt.Sprintf(`{
  "$schema": %q,
  "name": %s,
  "appearance": %q,
  "extends": %s,

  // The palette gives names to the colors of the theme. Change a color
  // here, and each part of the page that uses it follows.
  "palette": {
    "accent": %q
  }

  // Each part of the page has a style of its own too. For example:
  //
  //   "h2": { "color": "blue", "rule": "below" },
  //   "code_block": { "line_numbers": true },
  //   "table": { "border": "rounded" }
  //
  // Run "folio themes show %s" to see every key.
}
`, folio.ThemeSchemaURL, name, base.Appearance, extends, base.Palette.Accent, folio.ThemeID(base.Name))

			file := filepath.Join(themesDir(), folio.ThemeID(args[0])+".json")
			if err := writeNewFile(file, []byte(data), force); err != nil {
				return err
			}
			fmt.Println(file)
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "the theme to extend")
	cmd.Flags().BoolVar(&force, "force", false, "write over a file that exists")
	_ = cmd.RegisterFlagCompletionFunc("from", completeThemes)
	return cmd
}

// themeSaveCmd returns the command that saves a whole theme from JSON.
func themeSaveCmd() *cobra.Command {
	var use bool
	cmd := &cobra.Command{
		Use:   "save NAME [FILE|-]",
		Short: "Save a theme of your own from JSON",
		Long: `Read a theme as JSON from the file, or from stdin, check it, and save it
in the themes directory of the user with the name. A theme with the same
name is written over. The JSON has the keys of a theme file, and can have
comments. Give it "extends" to start from a theme and set only what is
different.

Nothing is saved if the theme has a problem. With --use, the theme becomes
the theme of the settings, and a pager or a viewer that is open shows it.`,
		Example: `  folio themes save "Harbor Night" --use <<'EOF'
  {
    "extends": "tokyo-night",
    "palette": { "accent": "#F2A65A", "paper": "#0F1A24" },
    "h2": { "rule": "below" }
  }
  EOF`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			data, err := readInput(args[1:])
			if err != nil {
				return err
			}
			var theme map[string]any
			if err := jsonc.Unmarshal(data, &theme); err != nil {
				return fmt.Errorf("unable to read the theme: %w", err)
			}
			saved, err := saveTheme(args[0], theme, use)
			if err != nil {
				return err
			}
			if flags.json {
				return writeJSON(saved)
			}
			fmt.Println(saved.File)
			return nil
		},
	}
	cmd.Flags().BoolVar(&use, "use", false, "make it the theme of the settings")
	cmd.Flags().BoolVar(&flags.json, "json", false, "print where the theme is as JSON")
	return cmd
}

// readInput returns the content of the file that the arguments name, or
// of stdin if they name none or "-".
func readInput(args []string) ([]byte, error) {
	if len(args) == 0 || args[0] == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("unable to read stdin: %w", err)
		}
		return data, nil
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", args[0], errors.Unwrap(err))
	}
	return data, nil
}

// themeSchemaCmd returns the command that prints the JSON schema of theme
// files.
func themeSchemaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "schema",
		Short: "Print the JSON schema of theme files",
		Long: `Print the JSON schema of theme files. An editor uses it to complete and
check the keys of a theme file. A theme file names it in its "$schema" key.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return writeRaw(folio.ThemeSchema())
		},
	}
}

// themeCheckCmd returns the command that finds problems in theme files.
func themeCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check [THEME|FILE]...",
		Short: "Find problems in themes",
		Long: `Read each theme, and the themes that it extends, and tell what is wrong
with it: a key that folio does not know, a value of the wrong kind, or a
color that is not a color. Without a name, it checks the themes in the
themes directory of the user and the style of the config file.

The exit code is 1 if a theme has a problem.`,
		Example: `  folio themes check
  folio themes check ~/themes/harbor.json`,
		ValidArgsFunction: completeThemes,
		RunE: func(_ *cobra.Command, args []string) error {
			problems := checkThemes(args)
			for _, err := range problems {
				fmt.Fprintln(os.Stderr, err)
			}
			if len(problems) > 0 {
				return errSilent{code: 1}
			}
			return nil
		},
	}
}

// checkThemes checks the themes, and returns their problems. With no
// names, it checks the themes of the user and the style of the config
// file.
func checkThemes(names []string) []error {
	var problems []error
	if len(names) == 0 {
		dir := themesDir()
		if err := addUserThemes(); err != nil {
			problems = append(problems, err)
		}
		for _, info := range folio.Themes() {
			if info.Path != "" && filepath.Dir(info.Path) == dir {
				names = append(names, info.ID)
			}
		}
		if _, err := cfg.loadTheme(folio.DefaultDarkTheme); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", tildePath(configFile()), err))
		}
	}
	for _, name := range names {
		if err := checkTheme(name); err != nil {
			problems = append(problems, err)
			continue
		}
		fmt.Println("ok", name)
	}
	return problems
}

// checkTheme reads the theme with the name, or from the file at the path,
// and makes a renderer with it, which checks its colors.
func checkTheme(name string) error {
	theme, err := folio.LoadTheme(name)
	if err != nil {
		return err //nolint:wrapcheck
	}
	if _, err := folio.New(folio.WithTheme(theme)); err != nil {
		return fmt.Errorf("theme %s: %w", name, err)
	}
	return nil
}

// themeReferenceCmd returns the command that prints the reference of the
// keys of theme files.
func themeReferenceCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "reference",
		Short: "Print every key that a theme file can have",
		Long: `Print the reference of theme files: every key, the values that it takes,
and what it does. The style in the config file has the same keys.

In a pipe, the reference is printed as markdown.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			ref := []byte(folio.ThemeReference())
			tty := term.IsTerminal(int(os.Stdout.Fd()))
			if !tty {
				return writeRaw(ref)
			}
			return printPage(&source{content: ref}, folio.Parse(ref), tty)
		},
	}
}

// writeNewFile writes the file and the directories above it. It does not
// write over a file that exists, unless force is set.
func writeNewFile(file string, data []byte, force bool) error {
	if _, err := os.Stat(file); err == nil && !force {
		return fmt.Errorf("%s exists. Use --force to write over it", file)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("unable to write %s: %w", file, errors.Unwrap(err))
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec
		return fmt.Errorf("unable to make the directory of %s: %w", file, errors.Unwrap(err))
	}
	if err := os.WriteFile(file, data, 0o644); err != nil { //nolint:gosec
		return fmt.Errorf("unable to write %s: %w", file, errors.Unwrap(err))
	}
	return nil
}

// writeJSON writes the value to stdout as JSON.
func writeJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("unable to write JSON: %w", err)
	}
	return nil
}

// tildePath returns the path with the home directory of the user as "~".
func tildePath(file string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || !strings.HasPrefix(file, home+string(filepath.Separator)) {
		return file
	}
	return "~" + file[len(home):]
}

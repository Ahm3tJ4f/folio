// Package main provides the entry point for the Folio CLI application.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"charm.land/log/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/tui"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"
)

const (
	colorAuto   = "auto"
	colorAlways = "always"
	colorNever  = "never"
)

var (
	// Version as provided by goreleaser.
	Version = ""
	// CommitSHA as provided by goreleaser.
	CommitSHA = ""

	// cfg holds the settings: the defaults, the config file, the
	// environment, and the flags.
	cfg settings

	// cfgFlags are the flags of the command that runs, so the settings
	// can be read again with them.
	cfgFlags *pflag.FlagSet

	// flags holds the flags that are not settings.
	flags struct {
		print       bool
		color       string
		section     string
		lines       string
		raw         bool
		lineNumbers bool
		paper       bool
		json        bool
	}

	rootCmd = &cobra.Command{
		Use:   "folio [FILE|DIR|URL|-]",
		Short: "Read markdown in the terminal, set like a book",
		Long: `Read markdown in the terminal, set like a book.

Folio shows a document in a pager when it writes to a terminal, and prints
it as plain text when it writes to a pipe or a file. With no argument, it
reads the README of the working directory, or stdin if markdown is piped in.

Make it yours with "folio style set": your style is laid over every theme,
and the page that is open shows each change at once.`,
		Example: `  folio README.md                    read a file in the pager
  folio docs                         read the README of a directory
  cat notes.md | folio               read from stdin
  folio -p README.md                 print the page
  folio -t tokyo-night README.md     use a theme
  folio -s install README.md         show one section
  folio -s install --raw README.md   print the markdown of one section
  folio outline README.md            list the headings
  folio info --json README.md        describe the document as JSON
  folio themes                       list the themes
  folio style set h2.color=blue      change your style
  folio agents                       print the guide for coding agents`,
		SilenceErrors:    true,
		SilenceUsage:     true,
		TraverseChildren: true,
		Args:             cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return []string{"md", "markdown", "mdx"}, cobra.ShellCompDirectiveFilterFileExt
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			var err error
			cfgFlags = cmd.Flags()
			if cfg, err = loadSettings(cfgFlags); err != nil {
				// "folio config init --force" writes a new config file,
				// so a config file with an error must not stop it.
				if cmd.Name() != "init" || cmd.Parent() == nil || cmd.Parent().Name() != "config" {
					return err
				}
				warn(err)
				cfg = defaultSettings()
			}
			switch flags.color {
			case colorAuto, colorAlways, colorNever:
			default:
				return fmt.Errorf("color must be %q, %q, or %q, got %q", colorAuto, colorAlways, colorNever, flags.color)
			}
			// "folio themes check" reports the problems of the themes
			// itself.
			if err := addUserThemes(); err != nil && (cmd.Name() != "check" || cmd.Parent() == nil || cmd.Parent().Name() != "themes") {
				warn(err)
			}
			return nil
		},
		RunE: execute,
	}
)

// addUserThemes adds the themes in the themes directory of the user to the
// themes of folio, or reads them again. It returns the problems of the
// theme files that cannot be read. The others are still added.
func addUserThemes() error {
	// A directory that does not exist adds nothing.
	return folio.AddThemeDir(themesDir()) //nolint:wrapcheck
}

// warn writes the error to stderr. The work goes on.
func warn(err error) {
	fmt.Fprintln(os.Stderr, "folio: warning:", err)
}

// load reads the document that the arguments name, and returns it with the
// part that the --section and --lines flags select.
func load(ctx context.Context, args []string) (*source, *folio.Document, error) {
	var arg string
	if len(args) > 0 {
		arg = args[0]
	}
	src, err := sourceFromArg(ctx, arg)
	if err != nil {
		return nil, nil, err
	}
	doc, err := selectPart(folio.Parse(src.content))
	if err != nil {
		return nil, nil, err
	}
	return src, doc, nil
}

// selectPart returns the part of the document that the --section and
// --lines flags select, or the whole document.
func selectPart(doc *folio.Document) (*folio.Document, error) {
	if flags.section != "" {
		var err error
		if doc, err = doc.Section(flags.section); err != nil {
			return nil, err //nolint:wrapcheck
		}
	}
	if flags.lines != "" {
		return selectLines(doc)
	}
	return doc, nil
}

// selectLines returns the part of the document in the range of lines of
// the --lines flag. A range that is not in the document is an error.
func selectLines(doc *folio.Document) (*folio.Document, error) {
	from, to, err := parseLines(flags.lines)
	if err != nil {
		return nil, err
	}
	if to == 0 {
		to = doc.LastLine()
	}
	if from > doc.LastLine() || to < doc.FirstLine() {
		part := "document"
		if flags.section != "" {
			part = "section"
		}
		return nil, fmt.Errorf("lines %s are not in the %s, which has lines %d to %d",
			flags.lines, part, doc.FirstLine(), doc.LastLine())
	}
	return doc.Lines(max(from, doc.FirstLine()), min(to, doc.LastLine())), nil
}

// parseLines reads a range of lines, such as "10:20", "10:", ":20", or
// "10". An end of zero stands for the last line.
func parseLines(s string) (from, to int, err error) {
	first, last, isRange := strings.Cut(strings.ReplaceAll(s, "-", ":"), ":")
	number := func(text string, empty int) int {
		if text == "" {
			return empty
		}
		n, convErr := strconv.Atoi(text)
		if convErr != nil || n < 1 {
			err = fmt.Errorf("lines must be a range such as 10:20, got %q", s)
		}
		return n
	}
	if !isRange && first == "" {
		return 0, 0, fmt.Errorf("lines must be a range such as 10:20, got %q", s)
	}
	from = number(first, 1)
	if !isRange {
		return from, from, err
	}
	to = number(last, 0)
	if err == nil && to != 0 && to < from {
		err = fmt.Errorf("the first line of %q is after the last", s)
	}
	return from, to, err
}

// execute reads the document and shows it in the pager. With --print, or
// when the output is not a terminal, it prints the page instead. With
// --raw, it prints the markdown.
func execute(cmd *cobra.Command, args []string) error {
	src, doc, err := load(cmd.Context(), args)
	if err != nil {
		return err
	}
	if flags.raw {
		return writeRaw(doc.Source())
	}

	tty := term.IsTerminal(int(os.Stdout.Fd()))
	if flags.print || !tty {
		return printPage(src, doc, tty)
	}
	return runPager(src)
}

// writeRaw writes the markdown to stdout, with a line break at the end.
func writeRaw(markdown []byte) error {
	out := bufio.NewWriter(os.Stdout)
	_, _ = out.Write(markdown)
	if len(markdown) > 0 && markdown[len(markdown)-1] != '\n' {
		_ = out.WriteByte('\n')
	}
	if err := out.Flush(); err != nil {
		return fmt.Errorf("unable to write: %w", err)
	}
	return nil
}

// colorProfile returns the colors that the output can show, as the --color
// flag and the environment say.
func colorProfile() folio.ColorProfile {
	switch flags.color {
	case colorNever:
		return folio.NoTTY
	case colorAlways:
		environ := []string{"CLICOLOR_FORCE=1"}
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "NO_COLOR=") {
				environ = append(environ, v)
			}
		}
		return max(folio.DetectColorProfile(os.Stdout, environ), folio.ANSI)
	default:
		return folio.DetectColorProfile(os.Stdout, os.Environ())
	}
}

// newRenderer returns a renderer with the theme of the settings, for the
// width and the colors, and with the other options.
func newRenderer(width int, profile folio.ColorProfile, opts ...folio.Option) (*folio.Renderer, error) {
	appearance := systemTheme
	if profile <= folio.ASCII {
		// Without colors, a dark theme and a light theme look the same.
		appearance = func() string { return themeDark }
	}
	theme, err := loadTheme(cfg.themeName(appearance))
	if err != nil {
		return nil, err
	}

	all := []folio.Option{
		folio.WithTheme(theme),
		folio.WithWidth(width),
		folio.WithColorProfile(profile),
		folio.WithLinks(cfg.Links),
	}
	r, err := folio.New(append(all, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("unable to use the theme: %w", err)
	}
	return r, nil
}

// loadTheme returns the theme with the name, with the style of the
// settings and of the flags laid over it.
func loadTheme(name string) (*folio.Theme, error) {
	theme, err := cfg.loadTheme(name)
	if err != nil {
		return nil, err
	}
	if flags.lineNumbers {
		if theme, err = theme.Patch([]byte(`{"code_block": {"line_numbers": true}}`)); err != nil {
			return nil, fmt.Errorf("unable to turn line numbers on: %w", err)
		}
	}
	return theme, nil
}

// printPage prints the page. On a terminal, the text column is centered, as
// in the pager.
func printPage(src *source, doc *folio.Document, tty bool) error {
	var opts []folio.Option
	if tty && src.name != "" && flags.section == "" && flags.lines == "" {
		opts = append(opts, folio.WithTitle(src.name))
	}
	if flags.paper {
		opts = append(opts, folio.WithPaper(true), folio.WithMargin(1))
	}
	r, err := newRenderer(cfg.Width, colorProfile(), opts...)
	if err != nil {
		return err
	}
	// On a terminal, the column sits on the screen as the layout of the
	// theme says, as in the pager.
	screen, margin := 0, 0
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); tty && err == nil {
		screen = w
		width := r.Measure(w, cfg.Width)
		margin = r.Margin(w, width)
		if r, err = r.With(folio.WithWidth(width)); err != nil {
			return fmt.Errorf("unable to set the width: %w", err)
		}
	}
	page, renderErr := r.RenderDocument(doc)

	out := bufio.NewWriterSize(os.Stdout, 64<<10)
	pad := strings.Repeat(" ", margin)
	for _, line := range page.Lines {
		switch {
		case flags.paper && screen > 0:
			_, _ = out.WriteString(r.Paint(pad+line, screen))
		case line != "":
			_, _ = out.WriteString(pad)
			_, _ = out.WriteString(line)
		}
		_ = out.WriteByte('\n')
	}
	if err := out.Flush(); err != nil {
		return fmt.Errorf("unable to print the page: %w", err)
	}
	if renderErr != nil {
		return fmt.Errorf("unable to render a part of the document: %w", renderErr)
	}
	return nil
}

// runPager shows the document in the pager until the user quits.
//
// The pager is a viewer too: if no other viewer has its name, programs
// such as coding agents can show documents in it with "folio show".
func runPager(src *source) error {
	return runViewer(tui.Config{
		Path:   src.path,
		Title:  src.name,
		Viewer: viewerName(),
		Select: selectPart,
	}, src.content)
}

// runViewer runs the pager with the configuration, completed with the
// settings, until the user quits.
func runViewer(c tui.Config, content []byte) error {
	c.Theme = cfg.themeName(systemTheme)
	c.DarkTheme, c.LightTheme = cfg.DarkTheme, cfg.LightTheme
	c.MaxWidth = cfg.Width
	c.EnableMouse = cfg.Mouse
	c.PinHeadings = cfg.PinHeadings
	c.LoadTheme = loadTheme
	c.Options = []folio.Option{
		folio.WithColorProfile(colorProfile()),
		folio.WithLinks(cfg.Links),
	}
	// The pager takes a change to the config file or to a theme of the
	// user at once, so the user sees a new style as soon as it is set.
	if configDir() != "" {
		if err := os.MkdirAll(themesDir(), 0o755); err == nil { //nolint:gosec // the config directory
			c.Watch = []string{configFile(), themesDir()}
			c.Reload = reloadSettings
		}
	}

	prog, cleanup, err := tui.NewProgram(c, content)
	if err != nil {
		return err //nolint:wrapcheck
	}
	defer cleanup()
	if _, err := prog.Run(); err != nil {
		return fmt.Errorf("unable to run the pager: %w", err)
	}
	return nil
}

// reloadSettings reads the settings and the themes of the user again, for
// a pager that runs while they change.
func reloadSettings() (tui.Settings, error) {
	next, err := loadSettings(cfgFlags)
	if err != nil {
		return tui.Settings{}, err
	}
	// A bad theme file does not stop the others. If it is the theme in
	// use, the pager tells it when it reads the theme.
	if err := addUserThemes(); err != nil {
		log.Warn("unable to read a theme", "error", err)
	}
	cfg = next
	return tui.Settings{
		Theme:       cfg.themeName(systemTheme),
		DarkTheme:   cfg.DarkTheme,
		LightTheme:  cfg.LightTheme,
		MaxWidth:    cfg.Width,
		PinHeadings: cfg.PinHeadings,
	}, nil
}

func main() {
	closer, err := setupLog()
	if err != nil {
		fmt.Fprintln(os.Stderr, "folio:", err)
		os.Exit(1)
	}
	err = rootCmd.Execute()
	_ = closer()
	if err != nil {
		os.Exit(report(err))
	}
}

// report writes the error to stderr, with a hint if it has none, and
// returns the exit status for it.
func report(err error) int {
	var silent errSilent
	if errors.As(err, &silent) {
		return silent.code
	}
	fmt.Fprintln(os.Stderr, "folio:", err)
	// An error that names what is close needs no more help.
	hinted := strings.ContainsAny(err.Error(), "?\n")
	switch {
	case errors.Is(err, folio.ErrSectionNotFound), errors.Is(err, folio.ErrAmbiguousSection):
		if !hinted {
			fmt.Fprintln(os.Stderr, `Run "folio outline" on the document to list its headings.`)
		}
		return exitNotFound
	case errors.Is(err, folio.ErrThemeNotFound):
		if !hinted {
			fmt.Fprintln(os.Stderr, `Run "folio themes" to list the themes.`)
		}
		return exitNotFound
	default:
		return 1
	}
}

// exitNotFound is the exit status when a section or a theme is not found,
// or when more than one section matches. A script can tell it from other
// errors.
const exitNotFound = 3

func init() {
	rootCmd.Version = buildVersion()
	rootCmd.InitDefaultCompletionCmd()

	// The flags that select a theme, a part of the document, and the form
	// of the output count for the commands below the root too.
	pf := rootCmd.PersistentFlags()
	pf.StringP("theme", "t", themeAuto, "theme: a name, a file, or auto, dark, light")
	pf.IntP("width", "w", 78, "widest the text column gets")
	pf.StringVar(&flags.color, "color", colorAuto, "when to use colors: auto, always, or never")
	pf.StringVarP(&flags.section, "section", "s", "", "only the section of the heading: a slug, a text, or a path like 'Install > macOS'")
	pf.StringVarP(&flags.lines, "lines", "L", "", "only the lines of the source in the range, such as 10:20")

	f := rootCmd.Flags()
	f.BoolVarP(&flags.print, "print", "p", false, "print the page instead of opening the pager")
	f.BoolVar(&flags.raw, "raw", false, "print the markdown, not the page")
	f.BoolP("mouse", "m", true, "use the mouse in the pager to scroll and to select text")
	f.String("links", string(folio.LinksInline), "where links go: inline, hyperlink, or hidden")
	f.Bool(pinFlag, true, "keep the heading of the section that is read at the top of the pager")
	f.BoolVarP(&flags.lineNumbers, "line-numbers", "n", false, "number the lines of code blocks")
	f.BoolVar(&flags.paper, "paper", false, "print the page on the paper color of the theme")

	registerCompletions()
	rootCmd.AddCommand(showCmd(), viewerCmd(), themesCmd(), outlineCmd(), infoCmd(), linksCmd(), codeCmd(), grepCmd(), configCmd(), styleCmd(), agentsCmd(), manCmd())
}

// registerCompletions tells the shell what the values of the flags can be.
func registerCompletions() {
	fixed := func(values ...string) cobra.CompletionFunc {
		return cobra.FixedCompletions(values, cobra.ShellCompDirectiveNoFileComp)
	}
	_ = rootCmd.RegisterFlagCompletionFunc("color", fixed(colorAuto, colorAlways, colorNever))
	_ = rootCmd.RegisterFlagCompletionFunc("links", fixed(
		string(folio.LinksInline), string(folio.LinksHyperlink), string(folio.LinksHidden)))
	_ = rootCmd.RegisterFlagCompletionFunc("theme", completeThemes)
	_ = rootCmd.RegisterFlagCompletionFunc("section",
		func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			var arg string
			if len(args) > 0 {
				arg = args[0]
			}
			src, err := sourceFromArg(cmd.Context(), arg)
			if err != nil || arg == "" {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			var slugs []string
			for _, h := range folio.Parse(src.content).Outline() {
				slugs = append(slugs, h.Slug+"\t"+h.Text)
			}
			return slugs, cobra.ShellCompDirectiveNoFileComp
		})
}

// completeThemes returns the names of the themes, for the shell.
func completeThemes(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	_ = addUserThemes()
	themes := folio.Themes()
	names := make([]string, 0, 3+len(themes))
	names = append(names, themeAuto, themeDark, themeLight)
	for _, info := range themes {
		names = append(names, info.ID+"\t"+info.Name)
	}
	return names, cobra.ShellCompDirectiveDefault
}

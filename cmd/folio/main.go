// Package main provides the entry point for the Folio CLI application.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/ahm3tj4f/folio/render"
	"github.com/ahm3tj4f/folio/ui"
	"github.com/caarlos0/env/v11"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var (
	// Version as provided by goreleaser.
	Version = ""
	// CommitSHA as provided by goreleaser.
	CommitSHA = ""

	readmeNames = []string{"README.md", "README", "Readme.md", "Readme", "readme.md", "readme"}
	theme       string
	width       int
	printPage   bool
	mouse       bool

	// cfg is the configuration: the environment, overridden by the flags.
	cfg ui.Config

	rootCmd = &cobra.Command{
		Use:   "folio [FILE|DIR]",
		Short: "Read markdown in the terminal, set like a book",
		Long: paragraph(
			fmt.Sprintf("\nRead markdown in the terminal, %s.", keyword("set like a book")),
		),
		SilenceErrors:    false,
		SilenceUsage:     true,
		TraverseChildren: true,
		Args:             cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveDefault
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return validateOptions(cmd)
		},
		RunE: execute,
	}
)

// source is a markdown document.
type source struct {
	content []byte
	path    string // the absolute path of the file, or empty for stdin
}

// sourceFromArg reads the document that the argument names: a file, or the
// README of a directory. "-" reads stdin. With no argument, it reads stdin
// if stdin is a pipe or a file, and else the README of the working
// directory.
func sourceFromArg(arg string) (*source, error) {
	if arg == "-" || (arg == "" && stdinIsPipe()) {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("unable to read from stdin: %w", err)
		}
		return &source{content: b}, nil
	}

	path, err := filepath.Abs(arg)
	if err != nil {
		return nil, fmt.Errorf("unable to get absolute path: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("unable to stat file: %w", err)
	}
	if info.IsDir() {
		if path, err = findReadme(path); err != nil {
			return nil, err
		}
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("unable to open file: %w", err)
	}
	return &source{content: b, path: path}, nil
}

// findReadme returns the path of the README in the directory.
func findReadme(dir string) (string, error) {
	for _, name := range readmeNames {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("no README found in %s", dir)
}

// stdinIsPipe reports whether stdin is a pipe or a file. A device, such as a
// terminal or /dev/null, is neither, so a document is not read from it.
func stdinIsPipe() bool {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return stat.Mode()&os.ModeCharDevice == 0
}

// validateOptions reads the configuration from the environment and the
// flags, and checks it.
func validateOptions(cmd *cobra.Command) error {
	// Read the environment, then let the flags override it.
	var err error
	if cfg, err = env.ParseAs[ui.Config](); err != nil {
		return fmt.Errorf("error parsing config: %w", err)
	}
	if cmd.Flags().Changed("theme") {
		cfg.Theme = theme
	}
	if cmd.Flags().Changed("width") {
		cfg.MaxWidth = width
	}
	if cmd.Flags().Changed("mouse") {
		cfg.EnableMouse = mouse
	}

	if _, ok := render.Themes[cfg.Theme]; !ok && cfg.Theme != "auto" {
		return fmt.Errorf("specified theme does not exist: %s", cfg.Theme)
	}
	if cfg.MaxWidth < render.MinMeasure {
		return fmt.Errorf("width must be at least %d", render.MinMeasure)
	}
	return nil
}

// execute reads the document and shows it in the pager. With --print, or
// when the output is not a terminal, it prints the page instead.
func execute(_ *cobra.Command, args []string) error {
	var arg string
	if len(args) > 0 {
		arg = args[0]
	}
	src, err := sourceFromArg(arg)
	if err != nil {
		return err
	}

	cfg.Path = src.path
	if cfg.Theme == "auto" {
		cfg.Theme = systemTheme()
	}

	if printPage || !term.IsTerminal(int(os.Stdout.Fd())) {
		return executeCLI(src)
	}
	return runTUI(src)
}

// executeCLI prints the page. On a terminal, the text column is centered, as
// in the pager.
func executeCLI(src *source) error {
	measure, pad := cfg.MaxWidth, 0
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
		measure = render.Measure(w, cfg.MaxWidth)
		pad = render.Margin(w, measure)
	}

	page, err := render.Render(src.content, render.Options{
		Title:   cfg.Title(),
		Width:   measure,
		Palette: render.Themes[cfg.Theme],
	})
	if err != nil {
		return fmt.Errorf("unable to render markdown: %w", err)
	}

	var b strings.Builder
	for _, line := range page.Lines {
		if line != "" {
			b.WriteString(strings.Repeat(" ", pad) + line)
		}
		b.WriteString("\n")
	}
	if _, err := lipgloss.Print(b.String()); err != nil {
		return fmt.Errorf("unable to print page: %w", err)
	}
	return nil
}

// runTUI shows the document in the pager until the user quits.
func runTUI(src *source) error {
	prog, cleanup := ui.NewProgram(cfg, src.content)
	defer cleanup()
	if _, err := prog.Run(); err != nil {
		return fmt.Errorf("unable to run tui program: %w", err)
	}
	return nil
}

func main() {
	closer, err := setupLog()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if err := rootCmd.Execute(); err != nil {
		_ = closer()
		os.Exit(1)
	}
	_ = closer()
}

func init() {
	if len(CommitSHA) >= 7 {
		vt := rootCmd.VersionTemplate()
		rootCmd.SetVersionTemplate(vt[:len(vt)-1] + " (" + CommitSHA[0:7] + ")\n")
	}
	if Version == "" {
		Version = "unknown (built from source)"
	}
	rootCmd.Version = Version
	rootCmd.InitDefaultCompletionCmd()

	rootCmd.Flags().StringVarP(&theme, "theme", "t", "auto", "color theme: auto, dark, or light")
	rootCmd.Flags().IntVarP(&width, "width", "w", 78, "widest the text column gets")
	rootCmd.Flags().BoolVarP(&printPage, "print", "p", false, "print the page instead of opening the pager")
	rootCmd.Flags().BoolVarP(&mouse, "mouse", "m", true, "scroll with the mouse wheel")
}

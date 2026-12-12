package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/ahm3tj4f/folio/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const (
	launchTimeout = 5 * time.Second // how long to wait for a viewer that was opened
	defaultViewer = "default"
)

// viewerFlag is the name of the viewer that the --viewer flag gives.
var viewerFlag string

// noLaunch keeps "folio show" from opening a viewer.
var noLaunch bool

// viewerName returns the name of the viewer that this terminal uses: the
// --viewer flag, or $FOLIO_VIEWER, or a name for the window of the
// terminal multiplexer, so that each window has a viewer of its own.
func viewerName() string {
	if viewerFlag != "" {
		return viewerFlag
	}
	if name := os.Getenv("FOLIO_VIEWER"); name != "" {
		return name
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	switch {
	case os.Getenv("REX_BLOCK") != "":
		out, err := exec.CommandContext(ctx, "rex", "whoami", "--json").Output()
		var who struct {
			WindowID string `json:"window_id"`
		}
		if err == nil && json.Unmarshal(out, &who) == nil && who.WindowID != "" {
			return "rex-" + shortID(who.WindowID)
		}
	case os.Getenv("TMUX") != "":
		out, err := exec.CommandContext(ctx, "tmux", "display-message", "-p", "#{session_id}#{window_id}").Output()
		if err == nil && len(strings.TrimSpace(string(out))) > 0 {
			return "tmux-" + strings.Trim(strings.TrimSpace(string(out)), "$@")
		}
	case os.Getenv("ZELLIJ_SESSION_NAME") != "":
		return "zellij-" + os.Getenv("ZELLIJ_SESSION_NAME")
	}
	return defaultViewer
}

// shortID returns the first part of an ID, which is enough to tell the
// windows of one machine apart.
func shortID(id string) string {
	id = strings.TrimPrefix(id, "window:")
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

// viewerCmd returns the command that opens a viewer, with the commands
// that control it below it.
func viewerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "viewer",
		Short: "Open a viewer that shows the documents that agents send",
		Long: `Open a viewer: a pager that waits for documents. Coding agents and other
programs show documents in it with "folio show", and control it with the
commands below.

Each window of tmux, Rex, or zellij gets a viewer of its own, so an agent
shows its documents in the window where it runs. "folio show" opens the
viewer by itself if it is not open. A pager that reads a file is a viewer
too, if no other viewer has its name.`,
		Example: `  folio viewer                       open the viewer here
  folio viewer status --json         what the reader sees
  folio viewer goto "Install"        scroll to a section
  folio viewer theme tokyo-night     change the theme`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if !term.IsTerminal(int(os.Stdout.Fd())) {
				return errors.New("the viewer needs a terminal. To show a document in a viewer, use \"folio show\"")
			}
			return runViewer(tui.Config{Viewer: viewerName(), MustListen: true}, nil)
		},
	}
	cmd.PersistentFlags().StringVar(&viewerFlag, "viewer", "", "the name of the viewer (default: one for each window of the terminal)")
	cmd.AddCommand(viewerStatusCmd(), viewerGotoCmd(), viewerThemeCmd(), viewerCloseCmd())
	return cmd
}

// viewerStatusCmd returns the command that tells what the viewer shows.
func viewerStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Tell what the viewer shows and what the reader sees",
		Long: `Tell which documents the viewer has, and what the reader sees: the
document, the lines of the source on the screen, the section, and the text
that the reader selected with the mouse.

An agent can use it to answer a question about "this part" of a document.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return sendAndReport(remote.Request{Cmd: remote.CmdStatus}, false)
		},
	}
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

// viewerGotoCmd returns the command that moves the view.
func viewerGotoCmd() *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "goto SECTION|LINE",
		Short: "Scroll the viewer to a section or a line",
		Long: `Scroll the viewer to a section or to a line of the source. A section is a
slug, a text, or a path of headings, as with --section. With --id, the
viewer first shows that document.`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			req := remote.Request{Cmd: remote.CmdGoto, ID: id}
			if line, err := strconv.Atoi(args[0]); err == nil {
				req.Line = line
			} else {
				req.Section = args[0]
			}
			return sendAndReport(req, false)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "the document to show")
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

// viewerThemeCmd returns the command that changes the theme of the viewer.
func viewerThemeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "theme NAME",
		Short:             "Change the theme of the viewer",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeThemes,
		RunE: func(_ *cobra.Command, args []string) error {
			return sendAndReport(remote.Request{Cmd: remote.CmdTheme, Theme: args[0]}, false)
		},
	}
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

// viewerCloseCmd returns the command that takes a document out of the
// viewer.
func viewerCloseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "close [ID]",
		Short: "Take a document out of the viewer",
		Long:  "Take the document with the ID out of the viewer. Without an ID, take the document that the reader sees.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			req := remote.Request{Cmd: remote.CmdClose}
			if len(args) > 0 {
				req.ID = args[0]
			}
			return sendAndReport(req, false)
		},
	}
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

// showCmd returns the command that shows a document in the viewer.
func showCmd() *cobra.Command {
	var (
		req      remote.Request
		markdown string
	)
	cmd := &cobra.Command{
		Use:   "show [FILE|URL|-]",
		Short: "Show a document in the viewer, without a file",
		Long: `Show a markdown document to the reader, in the viewer of this terminal.
The markdown comes from stdin, from --markdown, or from a file or an
address. If the viewer is not open, folio opens it in a new pane of tmux,
Rex, zellij, WezTerm, or kitty.

A document has an ID: --id, or else the slug of its title, or else of its
first heading. Show a document with the same ID again to change it. The
reader stays at the same place. With --append, the markdown is added to the
end of the document, and a reader at the end follows it.

folio show returns at once. It prints the ID of the document, or with
--json, the status of the viewer.`,
		Example: `  folio show notes.md
  folio show <<'EOF'
  # Plan
  ...
  EOF
  folio show --id plan --append <<< "- one more step"
  folio show -s "Risks" design.md            show it at a section`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if markdown == "" {
				src, err := showSource(cmd.Context(), args)
				if err != nil {
					return err
				}
				markdown = string(src.content)
				if req.Title == "" && src.name != "" && folio.Parse(src.content).Title() == "" {
					req.Title = src.name
				}
			}
			req.Cmd = remote.CmdShow
			req.Markdown = markdown
			req.Section = flags.section
			if flags.lines != "" {
				from, _, err := parseLines(flags.lines)
				if err != nil {
					return err
				}
				req.Line = from
			}
			return sendAndReport(req, true)
		},
	}
	f := cmd.Flags()
	f.StringVar(&markdown, "markdown", "", "the markdown to show, instead of a file or stdin")
	f.StringVar(&req.Title, "title", "", "the title of the document (default: its first heading)")
	f.StringVar(&req.ID, "id", "", "the ID of the document: a document with the same ID is changed")
	f.BoolVarP(&req.Append, "append", "a", false, "add the markdown to the end of the document")
	f.BoolVar(&req.Background, "background", false, "add the document without showing it")
	f.BoolVar(&noLaunch, "no-launch", false, "do not open a viewer if none is open")
	f.StringVar(&viewerFlag, "viewer", "", "the name of the viewer (default: one for each window of the terminal)")
	f.BoolVar(&flags.json, "json", false, "print the status of the viewer as JSON")
	return cmd
}

// showSource reads the document that "folio show" shows. Unlike folio,
// it never reads a README without being asked.
func showSource(ctx context.Context, args []string) (*source, error) {
	if len(args) == 0 {
		if !stdinIsPipe() {
			return nil, errors.New("no document: give markdown on stdin, a file, or --markdown")
		}
		args = []string{"-"}
	}
	return sourceFromArg(ctx, args[0])
}

// sendAndReport sends the request to the viewer, and prints the answer:
// the ID of the document, or the status of the viewer. If launch is set
// and no viewer is open, it opens one.
func sendAndReport(req remote.Request, launch bool) error {
	name := viewerName()
	resp, err := remote.Send(name, req)
	if errors.Is(err, remote.ErrNoViewer) && launch && !noLaunch {
		if err = launchViewer(name); err == nil {
			resp, err = remote.Send(name, req)
		}
	}
	if errors.Is(err, remote.ErrNoViewer) {
		return fmt.Errorf("%w. Open one with \"folio viewer\" in a terminal", err)
	}
	if err != nil {
		return err //nolint:wrapcheck // the error of the viewer
	}

	if flags.json {
		return writeJSON(resp)
	}
	if req.Cmd == remote.CmdStatus {
		return printStatus(resp.Status)
	}
	if resp.ID != "" {
		fmt.Println(resp.ID)
	}
	return nil
}

// printStatus prints the status of the viewer for a person.
func printStatus(s *remote.Status) error {
	p, err := newPrinter()
	if err != nil {
		return err
	}
	fmt.Fprintf(p, "%s  %s\n", p.styled("theme", quiet), s.Theme)
	for _, d := range s.Documents {
		mark := "  "
		if d.Current {
			mark = p.styled("› ", accent)
		}
		fmt.Fprintf(p, "%s%s  %s  %s\n", mark, p.styled(d.ID, strong), d.Title, p.styled(strconv.Itoa(d.Lines)+" lines", quiet))
	}
	if v := s.View; v != nil {
		fmt.Fprintf(p, "%s  lines %d to %d, %d%%", p.styled("view ", quiet), v.FirstLine, v.LastLine, v.Percent)
		if len(v.Section) > 0 {
			fmt.Fprintf(p, ", in %s", printable(strings.Join(v.Section, " > ")))
		}
		fmt.Fprintln(p)
		if v.Selection != "" {
			fmt.Fprintf(p, "%s  %s\n", p.styled("selected", quiet), printable(strings.ReplaceAll(v.Selection, "\n", " ⏎ ")))
		}
	}
	return p.done()
}

// launchViewer opens a viewer with the name in a new pane of the terminal
// multiplexer, and waits until it listens.
func launchViewer(name string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("unable to find folio: %w", err)
	}
	argv, err := launchCommand(exe, name)
	if err != nil {
		return err
	}

	// The errors go to a file, not to a pipe: a viewer that the command
	// starts in the background keeps a pipe open, and the wait would not
	// end.
	errs, err := os.CreateTemp("", "folio-launch-*.txt")
	if err != nil {
		return fmt.Errorf("unable to open a viewer: %w", err)
	}
	defer os.Remove(errs.Name())              //nolint:errcheck
	defer errs.Close()                        //nolint:errcheck
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec,noctx // the command opens a pane and returns
	cmd.Stderr = errs
	if err := cmd.Run(); err != nil {
		message, _ := os.ReadFile(errs.Name())
		return fmt.Errorf("unable to open a viewer with %s: %w: %s", argv[0], err, strings.TrimSpace(string(message)))
	}

	deadline := time.Now().Add(launchTimeout)
	for time.Now().Before(deadline) {
		if remote.Running(name) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("the viewer that %s opened did not start", argv[0])
}

// launchCommand returns the command that opens a pane with a viewer, for
// the terminal that folio runs in. $FOLIO_LAUNCH can give the command: a
// shell command, in which {} stands for the command of the viewer.
func launchCommand(exe, name string) ([]string, error) {
	viewer := []string{exe, "viewer", "--viewer", name}
	if custom := os.Getenv("FOLIO_LAUNCH"); custom != "" {
		quoted := make([]string, len(viewer))
		for i, arg := range viewer {
			quoted[i] = shellQuote(arg)
		}
		return []string{"sh", "-c", strings.ReplaceAll(custom, "{}", strings.Join(quoted, " "))}, nil
	}

	switch {
	case os.Getenv("REX_BLOCK") != "":
		return append([]string{"rex", "split", "-b", os.Getenv("REX_BLOCK"), "--focus=false", "--label", "folio", "--"}, viewer...), nil
	case os.Getenv("TMUX") != "":
		return append([]string{"tmux", "split-window", "-h", "-d"}, viewer...), nil
	case os.Getenv("ZELLIJ") != "":
		return append([]string{"zellij", "run", "--direction", "right", "--"}, viewer...), nil
	case os.Getenv("WEZTERM_PANE") != "":
		return append([]string{"wezterm", "cli", "split-pane", "--right", "--"}, viewer...), nil
	case os.Getenv("KITTY_WINDOW_ID") != "":
		return append([]string{"kitten", "@", "launch", "--location=vsplit", "--keep-focus"}, viewer...), nil
	}
	return nil, errors.New("folio cannot open a pane in this terminal: run \"folio viewer\" in a terminal, " +
		"or set FOLIO_LAUNCH to a command that opens one, with {} for the command of the viewer")
}

// shellQuote returns the argument quoted for sh.
func shellQuote(arg string) string {
	if arg != "" && strings.Trim(arg, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:@") == "" {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

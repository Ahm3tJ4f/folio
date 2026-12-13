package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/ahm3tj4f/folio/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// viewerFlag is the name of the viewer that the --viewer flag gives.
var viewerFlag string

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

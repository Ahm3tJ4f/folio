package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/spf13/cobra"
)

// noLaunch keeps "folio show" from opening a viewer.
var noLaunch bool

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

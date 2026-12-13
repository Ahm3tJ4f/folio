package main

import (
	_ "embed"
	"os"

	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// agentGuide tells a coding agent how to read markdown with folio.
//
//go:embed agents.md
var agentGuide []byte

// agentsCmd returns the command that prints the guide for coding agents.
func agentsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "agents",
		Short: "Print a guide for coding agents that use folio",
		Long: `Print a guide for coding agents, such as Claude Code, that read markdown
with folio: how to look at the structure of a document first, and then read
only the part that is needed.

To let an agent know about folio, add the guide to the instructions of the
project:

  folio agents >> AGENTS.md`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			tty := term.IsTerminal(int(os.Stdout.Fd()))
			if !tty {
				return writeRaw(agentGuide)
			}
			return printPage(&source{content: agentGuide}, folio.Parse(agentGuide), tty)
		},
	}
}

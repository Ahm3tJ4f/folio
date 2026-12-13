package main

import (
	"fmt"

	mcobra "github.com/muesli/mango-cobra"
	"github.com/muesli/roff"
	"github.com/spf13/cobra"
)

// manCmd returns the hidden command that prints the manual page of folio,
// for the packages of a release.
func manCmd() *cobra.Command {
	return &cobra.Command{
		Use:                   "man",
		Short:                 "Print the manual page of folio",
		Hidden:                true,
		Args:                  cobra.NoArgs,
		DisableFlagsInUseLine: true,
		RunE: func(*cobra.Command, []string) error {
			page, err := mcobra.NewManPage(1, rootCmd)
			if err != nil {
				return fmt.Errorf("unable to make the manual page: %w", err)
			}
			page = page.WithSection("Copyright", "(C) 2026 Ahm3tJ4f.\nReleased under the MIT license.")
			fmt.Println(page.Build(roff.NewDocument()))
			return nil
		},
	}
}

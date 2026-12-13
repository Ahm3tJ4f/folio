package main

import (
	"github.com/ahm3tj4f/folio"
	"github.com/spf13/cobra"
)

// inspectCmd returns a command that reads a document and prints a list
// about it, as text or as JSON.
func inspectCmd(use, short, long string, run func(doc *folio.Document) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use + " [FILE|DIR|URL|-]",
		Short: short,
		Long:  long,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, doc, err := load(cmd.Context(), args)
			if err != nil {
				return err
			}
			return run(doc)
		},
	}
	cmd.Flags().BoolVar(&flags.json, "json", false, "print JSON")
	return cmd
}

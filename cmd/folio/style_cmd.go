package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio/internal/remote"
	"github.com/spf13/cobra"
)

// sampleID is the ID of the sample document in the viewer.
const sampleID = "style-sample"

// styleSample is the document that shows a style: it has an element of
// each kind, and names the keys of the style that change each one.
//
//go:embed style-sample.md
var styleSample string

// styleCmd returns the command that prints the style of the config file,
// with the commands that change it below it.
func styleCmd() *cobra.Command {
	var sample bool
	cmd := &cobra.Command{
		Use:   "style",
		Short: "Print your style, and change it",
		Long: `Print the style of the config file as JSON. The style is a part of a
theme that folio lays over every theme: your own look, such as the color of
headings, the bullets of lists, or the lines of tables. It keeps when you
change the theme.

The style has the keys of a theme file. Run "folio themes reference" to see
them all. A pager or a viewer that is open shows a change at once.`,
		Example: `  folio style
  folio style set h2.color=orange h2.rule=below
  folio style set 'list.bullets=["•","◦"]' table.border=rounded
  folio style set '{"heading": {"uppercase": true}, "palette": {"accent": "#E0AF68"}}'
  folio style reset h2.rule
  folio style reset`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			style, err := readStyle()
			if err != nil {
				return err
			}
			if err := writeJSON(style); err != nil {
				return err
			}
			return showSampleIf(sample)
		},
	}
	cmd.PersistentFlags().BoolVar(&sample, "sample", false, "show a sample document in the viewer")
	cmd.AddCommand(styleSetCmd(&sample), styleResetCmd(&sample))
	return cmd
}

// styleSetCmd returns the command that changes the style.
func styleSetCmd(sample *bool) *cobra.Command {
	return &cobra.Command{
		Use:   "set KEY=VALUE... | JSON | -",
		Short: "Change your style",
		Long: `Change the style of the config file, and keep the rest of it. Give pairs
such as h2.color=orange, or one JSON object, or - to read a JSON object from
stdin. A JSON object is a merge patch: objects merge key by key, and null
removes a key.

The value of a pair is read as JSON if it can be, such as true, 2, or
["•","◦"], and as text if not. The value null removes the key.

Folio checks the new style with each theme of the settings before it
writes it. An error names the key, and the key that is most like it.`,
		Example: `  folio style set heading.uppercase=true h1.align=center
  folio style set code_block.line_numbers=true table.border=rounded
  folio style set palette.accent=#E0AF68 link.underline=false
  folio style set - <<'EOF'
  {
    "blockquote": {"italic": true, "bar": "┃"},
    "rule": {"glyph": "§", "fill": false}
  }
  EOF`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 1 && args[0] == "-" {
				data, err := io.ReadAll(os.Stdin)
				if err != nil {
					return fmt.Errorf("unable to read stdin: %w", err)
				}
				args[0] = strings.TrimSpace(string(data))
			}
			patch, err := stylePatch(args)
			if err != nil {
				return err
			}
			style, err := changeStyle(patch)
			if err != nil {
				return err
			}
			if err := writeJSON(style); err != nil {
				return err
			}
			return showSampleIf(*sample)
		},
	}
}

// styleResetCmd returns the command that removes keys from the style.
func styleResetCmd(sample *bool) *cobra.Command {
	return &cobra.Command{
		Use:   "reset [KEY]...",
		Short: "Remove your style, or a part of it",
		Long: `Remove keys, such as h2 or h2.color, from the style of the config file.
Without a key, it removes the whole style, and folio shows the themes as
they are.`,
		Example: `  folio style reset h2.rule palette.accent
  folio style reset`,
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				if err := clearStyle(); err != nil {
					return err
				}
				return showSampleIf(*sample)
			}
			patch, err := resetPatch(args)
			if err != nil {
				return err
			}
			style, err := changeStyle(patch)
			if err != nil {
				return err
			}
			if err := writeJSON(style); err != nil {
				return err
			}
			return showSampleIf(*sample)
		},
	}
}

// showSampleIf shows the sample document in the viewer, if show is set,
// so the user sees the whole style.
func showSampleIf(show bool) error {
	if !show {
		return nil
	}
	_, err := sendToViewer(remote.Request{
		Cmd: remote.CmdShow, ID: sampleID, Markdown: styleSample,
	}, !noLaunch)
	if err != nil {
		return fmt.Errorf("unable to show the sample: %w", err)
	}
	return nil
}

package folio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDocExamples checks that the theme files in the docs are valid.
func TestDocExamples(t *testing.T) {
	for _, file := range []string{"README.md", filepath.Join("docs", "themes.md")} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		blocks := strings.Split(string(data), "```jsonc\n")[1:]
		if len(blocks) == 0 {
			t.Errorf("%s: expected theme examples", file)
		}
		for _, block := range blocks {
			block, _, _ = strings.Cut(block, "```")
			if !strings.Contains(block, `"name"`) {
				// A part of a config file.
				continue
			}
			theme, err := ParseTheme([]byte(block))
			if err != nil {
				t.Errorf("%s: %v\n%s", file, err, block)
				continue
			}
			if _, err := New(WithTheme(theme), WithColorProfile(ANSI256)); err != nil {
				t.Errorf("%s: %v", file, err)
			}
		}
	}
}

package folio

import (
	"strings"
	"testing"
)

// TestThemeReference checks that the reference names every key of the
// top level of a theme file, and every name of the palette.
func TestThemeReference(t *testing.T) {
	ref := ThemeReference()
	for _, key := range []string{"palette", "heading", "h2", "blockquote", "code_block", "syntax", "pager", "accent", "magenta", "rule_glyph"} {
		if !strings.Contains(ref, "`"+key+"`") {
			t.Errorf("expected the key %s in the reference", key)
		}
	}
}

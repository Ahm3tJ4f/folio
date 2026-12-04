package suggest

import "testing"

// TestClosest checks the names that are close enough to suggest.
func TestClosest(t *testing.T) {
	candidates := []string{"palette", "paper", "heading", "tokyo-night", "code_block", "Installation"}
	for name, want := range map[string]string{
		"palete":     "palette",
		"PALETTE":    "palette",
		"tokio-nite": "tokyo-night",
		"codeblock":  "code_block",
		"pape":       "paper",
		"instl":      "Installation",
		"tokio":      "tokyo-night",
		"zzz":        "",
		"":           "",
	} {
		if got := Closest(name, candidates); got != want {
			t.Errorf("Closest(%q): expected %q, got %q", name, want, got)
		}
	}
}

// TestEditDistance checks the distance between words, counted in
// letters and not in bytes.
func TestEditDistance(t *testing.T) {
	for _, v := range []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"kitten", "sitting", 3},
		{"frappé", "frappe", 1},
		{"日本", "日本語", 1},
	} {
		if got := editDistance(v.a, v.b); got != v.want {
			t.Errorf("editDistance(%q, %q): expected %d, got %d", v.a, v.b, v.want, got)
		}
	}
}

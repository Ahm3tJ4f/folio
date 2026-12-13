package jsonc

import (
	"reflect"
	"strings"
	"testing"
)

func TestUnmarshal(t *testing.T) {
	source := `{
  // a line comment
  "name": "a // b", /* a block
  comment */
  "list": [1, 2, ],
  "nested": {"key": "va\"lue", },
}`
	var got map[string]any
	if err := Unmarshal([]byte(source), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name":   "a // b",
		"list":   []any{1.0, 2.0},
		"nested": map[string]any{"key": `va"lue`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

func TestUnmarshalError(t *testing.T) {
	var got map[string]any
	err := Unmarshal([]byte("{\n  // comment\n  \"a\": tru\n}"), &got)
	if err == nil || !strings.HasPrefix(err.Error(), "line 3, column") {
		t.Errorf("expected an error on line 3, got %v", err)
	}
}

func TestMerge(t *testing.T) {
	dst := map[string]any{"a": 1.0, "b": map[string]any{"x": 1.0, "y": 2.0}, "c": 3.0}
	patch := map[string]any{"a": 2.0, "b": map[string]any{"y": nil, "z": 3.0}, "c": nil}
	want := map[string]any{"a": 2.0, "b": map[string]any{"x": 1.0, "z": 3.0}}
	if got := Merge(dst, patch); !reflect.DeepEqual(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

// TestDiff checks that the patch of Diff makes the target from the base.
func TestDiff(t *testing.T) {
	base := map[string]any{
		"same":  "x",
		"gone":  true,
		"moved": 1.0,
		"inner": map[string]any{"a": "1", "b": "2"},
		"whole": map[string]any{"a": "1"},
	}
	target := map[string]any{
		"same":  "x",
		"moved": 2.0,
		"inner": map[string]any{"a": "1", "b": "3", "c": "4"},
		"whole": "now a string",
		"new":   []any{"a"},
	}
	patch := Diff(base, target)
	want := map[string]any{
		"gone":  nil,
		"moved": 2.0,
		"inner": map[string]any{"b": "3", "c": "4"},
		"whole": "now a string",
		"new":   []any{"a"},
	}
	if !reflect.DeepEqual(patch, want) {
		t.Errorf("expected the patch %v, got %v", want, patch)
	}
	if got := Merge(deepCopy(base), patch); !reflect.DeepEqual(got, target) {
		t.Errorf("expected the patch to make the target %v, got %v", target, got)
	}
	if patch := Diff(target, target); len(patch) != 0 {
		t.Errorf("expected no patch between equal objects, got %v", patch)
	}
}

// TestSet checks that Set changes one key of an object and keeps the rest
// of the text, with its comments.
func TestSet(t *testing.T) {
	const config = `{
  // The theme.
  "theme": "auto",

  /* The width, in cells. */
  "width": 78,

  // A style.
  "style": {
    // "table": { "border": "rounded" },
  }
}
`
	tt := []struct {
		name, in, key string
		value         any
		want          string
	}{
		{"change", config, "theme", "dracula", strings.Replace(config, `"auto"`, `"dracula"`, 1)},
		{
			"object", config, "style",
			map[string]any{"h2": map[string]any{"rule": "below"}},
			strings.Replace(config, "{\n    // \"table\": { \"border\": \"rounded\" },\n  }", "{\n    \"h2\": {\n      \"rule\": \"below\"\n    }\n  }", 1),
		},
		{"add", config, "links", "hidden", strings.Replace(config, "  }\n}", "  },\n  \"links\": \"hidden\"\n}", 1)},
		{"trailing comma", "{\n\t\"a\": 1,\n}\n", "b", true, "{\n\t\"a\": 1,\n\t\"b\": true,\n}\n"},
		{"empty", "{}", "a", 1, "{\n  \"a\": 1\n}"},
		{"comments only", "{\n  // nothing yet\n}\n", "a", 1, "{\n  // nothing yet\n  \"a\": 1\n}\n"},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Set([]byte(tc.in), tc.key, tc.value)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("expected:\n%s\ngot:\n%s", tc.want, got)
			}
			var check map[string]any
			if err := Unmarshal(got, &check); err != nil {
				t.Errorf("expected JSON with comments, got %v", err)
			}
		})
	}

	if _, err := Set([]byte(`["a"]`), "a", 1); err == nil {
		t.Error("expected an error for data that is not an object")
	}
	if _, err := Set([]byte(`{"a": `), "a", 1); err == nil {
		t.Error("expected an error for data that is not JSON")
	}
}

// deepCopy returns a copy of the JSON object, so that Merge does not change
// the original.
func deepCopy(m map[string]any) map[string]any {
	c := make(map[string]any, len(m))
	for key, value := range m {
		if nested, ok := value.(map[string]any); ok {
			value = deepCopy(nested)
		}
		c[key] = value
	}
	return c
}

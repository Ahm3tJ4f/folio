package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/ahm3tj4f/folio/internal/jsonc"
)

// The style is the part of a theme in the config file that is laid over
// every theme. It is where the look of folio becomes personal, so an agent
// can change it for the user without a theme file of its own.

// readStyle returns the style of the config file, as a JSON object. It
// reads the file each time, because a viewer or an MCP server runs for a
// long time and the file can change.
func readStyle() (map[string]any, error) {
	data, err := os.ReadFile(configFile())
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("unable to read the config file: %w", err)
	}
	var file struct {
		Style map[string]any `json:"style"`
	}
	if err := jsonc.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", configFile(), err)
	}
	if file.Style == nil {
		file.Style = map[string]any{}
	}
	return file.Style, nil
}

// changeStyle lays the merge patch over the style of the config file,
// checks the result with each theme of the settings, and writes it. It
// returns the new style.
func changeStyle(patch map[string]any) (map[string]any, error) {
	style, err := readStyle()
	if err != nil {
		return nil, err
	}
	style = pruneEmpty(jsonc.Merge(style, patch))
	if err := setConfig(keyStyle, style); err != nil {
		return nil, err
	}
	return style, nil
}

// clearStyle removes the whole style from the config file.
func clearStyle() error {
	return setConfig(keyStyle, map[string]any{})
}

// stylePatch returns the merge patch that the arguments give: one JSON
// object, which can have comments, or pairs such as h2.color=orange. A
// value of a pair is read as JSON if it can be, such as true, 2, or
// ["•", "◦"], and as text if not. The value null removes the key.
func stylePatch(args []string) (map[string]any, error) {
	if len(args) == 1 && strings.HasPrefix(strings.TrimSpace(args[0]), "{") {
		var patch map[string]any
		if err := jsonc.Unmarshal([]byte(args[0]), &patch); err != nil {
			return nil, fmt.Errorf("unable to read the style: %w", err)
		}
		return patch, nil
	}
	patch := map[string]any{}
	for _, arg := range args {
		path, text, ok := strings.Cut(arg, "=")
		if !ok || path == "" {
			return nil, fmt.Errorf("expected KEY=VALUE, such as h2.color=orange, got %q", arg)
		}
		var value any
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			value = text
		}
		if err := setPath(patch, path, value); err != nil {
			return nil, err
		}
	}
	return patch, nil
}

// resetPatch returns the merge patch that removes the keys, such as h2 or
// h2.color, from the style.
func resetPatch(keys []string) (map[string]any, error) {
	patch := map[string]any{}
	for _, key := range keys {
		if err := setPath(patch, key, nil); err != nil {
			return nil, err
		}
	}
	return patch, nil
}

// setPath sets the value at the path of keys divided by dots, such as
// h2.color, and makes the objects on the way.
func setPath(object map[string]any, path string, value any) error {
	keys := strings.Split(path, ".")
	for i, key := range keys {
		if key == "" {
			return fmt.Errorf("the key %q has an empty part", path)
		}
		if i == len(keys)-1 {
			object[key] = value
			break
		}
		next, ok := object[key].(map[string]any)
		if !ok {
			if _, taken := object[key]; taken {
				return fmt.Errorf("the key %q sets %s to a value and to an object", path, key)
			}
			next = map[string]any{}
			object[key] = next
		}
		object = next
	}
	return nil
}

// pruneEmpty removes the objects with no keys from the object, at any
// depth, and returns it.
func pruneEmpty(object map[string]any) map[string]any {
	for key, value := range object {
		if nested, ok := value.(map[string]any); ok {
			if len(pruneEmpty(nested)) == 0 {
				delete(object, key)
			}
		}
	}
	return object
}

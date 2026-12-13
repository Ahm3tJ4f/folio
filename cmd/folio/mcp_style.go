package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/ahm3tj4f/folio"
)

// styleHelp tells an agent how the style works, in the answers of the
// style tools.
const styleHelp = "The style is laid over every theme, and is saved in the config file of the user. " +
	"An open viewer shows each change at once. Call style_reference to see every key."

// styleTools returns the tools that change how folio looks: the style of
// the user, the theme, and the theme files of the user.
func styleTools() []mcpTool {
	return []mcpTool{
		{
			Name: "get_style",
			Description: "Read how folio looks for the user: their style, which is a part of a theme that folio lays over every theme, " +
				"and the themes of their settings. Read it before you change the style.",
			InputSchema: object(nil, map[string]any{}),
			call: func(map[string]any) (string, error) {
				return describeStyle()
			},
		},
		{
			Name: "set_style",
			Description: "Change how folio looks for the user, for example when they ask for orange headings, a different " +
				"bullet, or rounded tables. The style is a JSON merge patch over the style that they have: objects merge key by " +
				"key, and null removes a key. It has the keys of a theme file, such as " +
				`{"h2": {"color": "orange", "rule": "below"}, "list": {"bullets": ["▸", "–"]}, "palette": {"accent": "#E0AF68"}}. ` +
				`The key layout sets the margins, the space between blocks and paragraphs, the indent of paragraphs, and justified text, ` +
				`such as {"layout": {"justify": true, "paragraph_indent": 3, "paragraph_spacing": 0}}. ` +
				"Colors are names of the palette (accent, red, muted, ...) or hex colors. Folio checks the style with each theme " +
				"of the settings before it saves it, and an error names the bad key and the one that is most like it. " +
				"The viewer shows the change at once. Call style_reference to see every key.",
			InputSchema: object([]string{"style"}, map[string]any{
				"style":       map[string]any{"type": "object", "description": "The merge patch of the style."},
				"show_sample": boolean("Show a sample document in the viewer, with an element of each kind, so the user sees the whole style."),
			}),
			call: func(args map[string]any) (string, error) {
				patch, ok := args["style"].(map[string]any)
				if !ok {
					return "", errors.New("style must be a JSON object")
				}
				return changeStyleTool(patch, argBool(args, "show_sample"))
			},
		},
		{
			Name:        "reset_style",
			Description: "Remove keys, such as h2 or h2.color, from the style of the user. Without keys, remove the whole style.",
			InputSchema: object(nil, map[string]any{
				"keys": map[string]any{
					"type": "array", "items": map[string]any{"type": "string"},
					"description": "The keys to remove, with dots between the levels, such as h2.color.",
				},
				"show_sample": boolean("Show a sample document in the viewer."),
			}),
			call: func(args map[string]any) (string, error) {
				keys, err := argStrings(args, "keys")
				if err != nil {
					return "", err
				}
				if len(keys) == 0 {
					if err := clearStyle(); err != nil {
						return "", err
					}
					return changeStyleTool(nil, argBool(args, "show_sample"))
				}
				patch, err := resetPatch(keys)
				if err != nil {
					return "", err
				}
				return changeStyleTool(patch, argBool(args, "show_sample"))
			},
		},
		{
			Name: "style_reference",
			Description: "Read every key of a theme file, with the values that it takes and what it does, as markdown. " +
				"The style has the same keys.",
			InputSchema: object(nil, map[string]any{}),
			call: func(map[string]any) (string, error) {
				return folio.ThemeReference(), nil
			},
		},
		{
			Name: "save_theme",
			Description: "Save a theme of the user's own in their themes directory, for a whole new look, such as a theme in the " +
				"colors of their editor or terminal. The theme has the keys of a theme file. Give it \"extends\" to start from a " +
				"theme, such as tokyo-night, and set only what is different; most themes need only a palette. With use, it becomes " +
				"the theme of the settings. A theme with the same name is written over.",
			InputSchema: object([]string{"name", "theme"}, map[string]any{
				"name":  str("The name of the theme, such as Harbor Night."),
				"theme": map[string]any{"type": "object", "description": "The keys of the theme file, such as extends, appearance, and palette."},
				"use":   boolean("Make it the theme of the settings."),
			}),
			call: func(args map[string]any) (string, error) {
				theme, ok := args["theme"].(map[string]any)
				if !ok {
					return "", errors.New("theme must be a JSON object")
				}
				return saveTheme(argString(args, "name"), theme, argBool(args, "use"))
			},
		},
	}
}

// describeStyle returns the style of the user and the themes of the
// settings, as JSON.
func describeStyle() (string, error) {
	s, err := loadSettings(nil)
	if err != nil {
		return "", err
	}
	style, err := readStyle()
	if err != nil {
		return "", err
	}
	return toolJSON(map[string]any{
		"style":       style,
		"theme":       s.themeName(systemTheme),
		"dark_theme":  s.DarkTheme,
		"light_theme": s.LightTheme,
		"config_file": configFile(),
		"themes_dir":  themesDir(),
		"help":        styleHelp,
	})
}

// changeStyleTool lays the patch over the style, and returns the new
// style as JSON. A nil patch changes nothing.
func changeStyleTool(patch map[string]any, sample bool) (string, error) {
	_ = addUserThemes() // a theme file that changed since the server started
	style, err := changeStyle(patch)
	if err != nil {
		return "", err
	}
	if sample {
		if err := showSampleIf(true); err != nil {
			return "", err
		}
	}
	return toolJSON(map[string]any{"style": style, "help": styleHelp})
}

// saveTheme writes the theme file of the user with the name, and returns
// where it is, as JSON. With use, the theme becomes the theme of the
// settings.
func saveTheme(name string, theme map[string]any, use bool) (string, error) {
	if folio.ThemeID(name) == "" {
		return "", errors.New("the theme needs a name")
	}
	theme["name"] = name
	delete(theme, "$schema")
	data, err := themeFile(theme)
	if err != nil {
		return "", err
	}

	_ = addUserThemes()
	parsed, err := folio.ParseTheme(data)
	if err != nil {
		return "", err //nolint:wrapcheck // the error names the key
	}
	if _, err := folio.New(folio.WithTheme(parsed)); err != nil {
		return "", fmt.Errorf("unable to use the theme: %w", err)
	}

	file := filepath.Join(themesDir(), folio.ThemeID(name)+".json")
	if err := writeFileAtomic(file, data); err != nil {
		return "", err
	}
	if err := addUserThemes(); err != nil {
		return "", err
	}
	if use {
		if err := setConfig(keyTheme, folio.ThemeID(name)); err != nil {
			return "", err
		}
	}
	return toolJSON(map[string]any{"id": folio.ThemeID(name), "file": file, "appearance": parsed.Appearance, "used": use})
}

// themeFile returns the theme as the text of a theme file: the schema,
// the name, and what it extends first, and then the other keys in order.
func themeFile(theme map[string]any) ([]byte, error) {
	first := []string{"name", "appearance", "author", "source", "extends"}
	keys := make([]string, 0, len(theme))
	for key := range theme {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, rj := rank(first, keys[i]), rank(first, keys[j])
		if ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})

	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"$schema\": %q", folio.ThemeSchemaURL)
	for _, key := range keys {
		value, err := json.MarshalIndent(theme[key], "  ", "  ")
		if err != nil {
			return nil, fmt.Errorf("unable to write the theme: %w", err)
		}
		name, _ := json.Marshal(key)
		fmt.Fprintf(&b, ",\n  %s: %s", name, value)
	}
	b.WriteString("\n}\n")
	return b.Bytes(), nil
}

// rank returns the place of the key in the list, or the length of the list
// if the key is not in it.
func rank(list []string, key string) int {
	for i, k := range list {
		if k == key {
			return i
		}
	}
	return len(list)
}

// toolJSON returns the value as the JSON answer of a tool.
func toolJSON(v any) (string, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", fmt.Errorf("unable to write the answer: %w", err)
	}
	return string(data), nil
}

// argStrings returns the list of strings argument with the key.
func argStrings(args map[string]any, key string) ([]string, error) {
	list, _ := args[key].([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a list of strings", key)
		}
		out = append(out, s)
	}
	return out, nil
}

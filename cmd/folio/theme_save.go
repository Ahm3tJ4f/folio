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

// A savedTheme tells where a theme of the user was saved.
type savedTheme struct {
	ID         string `json:"id"`
	File       string `json:"file"`
	Appearance string `json:"appearance"`
	Used       bool   `json:"used"`
}

// saveTheme checks the theme, writes it to the themes directory of the
// user as a theme file with the name, and returns where it is. With use,
// the theme becomes the theme of the settings. A theme with the same name
// is written over.
func saveTheme(name string, theme map[string]any, use bool) (savedTheme, error) {
	if folio.ThemeID(name) == "" {
		return savedTheme{}, errors.New("the theme needs a name")
	}
	theme["name"] = name
	delete(theme, "$schema")
	data, err := themeFile(theme)
	if err != nil {
		return savedTheme{}, err
	}

	_ = addUserThemes()
	parsed, err := folio.ParseTheme(data)
	if err != nil {
		return savedTheme{}, err //nolint:wrapcheck // the error names the key
	}
	if _, err := folio.New(folio.WithTheme(parsed)); err != nil {
		return savedTheme{}, fmt.Errorf("unable to use the theme: %w", err)
	}

	file := filepath.Join(themesDir(), folio.ThemeID(name)+".json")
	if err := writeFileAtomic(file, data); err != nil {
		return savedTheme{}, err
	}
	if err := addUserThemes(); err != nil {
		return savedTheme{}, err
	}
	if use {
		if err := setConfig(keyTheme, folio.ThemeID(name)); err != nil {
			return savedTheme{}, err
		}
	}
	return savedTheme{ID: folio.ThemeID(name), File: file, Appearance: parsed.Appearance, Used: use}, nil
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

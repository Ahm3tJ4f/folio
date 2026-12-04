package folio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"unicode"

	"github.com/ahm3tj4f/folio/internal/jsonc"
	"github.com/ahm3tj4f/folio/internal/suggest"
)

// ThemeSchemaURL is the address of the JSON schema of theme files.
const ThemeSchemaURL = "https://raw.githubusercontent.com/ahm3tj4f/folio/main/docs/schema/theme.schema.json"

// headingKey is a key of theme files that sets all levels of headings at
// one time. It is not a field of Theme.
const headingKey = "heading"

// ParseTheme reads a theme from JSON. The JSON can have comments and
// trailing commas.
//
// A theme file sets only what is different from the theme that it extends.
// Without "extends", that is the standard look of folio. This file is a
// full theme:
//
//	{
//	  "name": "Ink",
//	  "appearance": "light",
//	  "extends": "flexoki-light",
//	  "palette": {"accent": "#205EA6"},
//	  "h2": {"rule": "below"}
//	}
//
// The key "heading" sets all levels of headings at one time. The keys "h1"
// to "h6" then set what is different for one level. A value of null puts a
// key back to its default.
//
// ParseTheme checks the theme. The error tells where each problem is.
func ParseTheme(data []byte) (*Theme, error) {
	var patch map[string]any
	if err := jsonc.Unmarshal(data, &patch); err != nil {
		return nil, fmt.Errorf("unable to read theme: %w", err)
	}
	return themeFromPatch(patch, "", LookupTheme)
}

// LoadTheme returns the theme with the name, or the theme in the file at
// the path. A name with a path separator or a file extension is a path.
func LoadTheme(nameOrPath string) (*Theme, error) {
	if !isThemePath(nameOrPath) {
		return LookupTheme(nameOrPath)
	}

	data, err := os.ReadFile(nameOrPath)
	if err != nil {
		return nil, fmt.Errorf("unable to read theme: %w", err)
	}
	theme, err := ParseTheme(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", nameOrPath, err)
	}
	return theme, nil
}

// isThemePath reports whether the name of a theme is the path of a file.
func isThemePath(name string) bool {
	return strings.ContainsAny(name, `/\`) || strings.HasSuffix(strings.ToLower(name), ".json")
}

// Patch returns a copy of the theme with the changes of the JSON patch. The
// patch has the form of a theme file, and it sets only what is different:
//
//	theme, err := theme.Patch([]byte(`{"h1": {"uppercase": true}}`))
func (t *Theme) Patch(patch []byte) (*Theme, error) {
	var values map[string]any
	if err := jsonc.Unmarshal(patch, &values); err != nil {
		return nil, fmt.Errorf("unable to read theme patch: %w", err)
	}
	if _, ok := values["extends"]; ok {
		return nil, errors.New("a theme patch cannot have the key \"extends\"")
	}
	return t.patch(values)
}

// patch returns a copy of the theme with the changes of the patch.
func (t *Theme) patch(patch map[string]any) (*Theme, error) {
	base, err := t.toMap()
	if err != nil {
		return nil, err
	}
	return applyPatch(base, patch, t.Name)
}

// themeFromPatch returns the theme that the patch of a theme file makes. The
// name is the name of the theme if the file gives none. The lookup finds
// the theme that the file extends.
func themeFromPatch(patch map[string]any, name string, lookup func(string) (*Theme, error)) (*Theme, error) {
	var base *Theme
	switch extends := patch["extends"].(type) {
	case nil:
		base = baseTheme()
	case string:
		var err error
		if base, err = lookup(extends); err != nil {
			return nil, fmt.Errorf("extends: %w", err)
		}
	default:
		return nil, errors.New("extends: expected the name of a theme")
	}

	values, err := base.toMap()
	if err != nil {
		return nil, err
	}
	// A theme does not take the name of the theme that it extends, or the
	// credits of it.
	for _, key := range []string{"name", "author", "source", "extends"} {
		delete(values, key)
	}
	if _, ok := patch["name"]; !ok && name != "" {
		values["name"] = name
	}
	return applyPatch(values, patch, name)
}

// applyPatch merges the patch into the values of a theme, and returns the
// theme that the result makes.
func applyPatch(values, patch map[string]any, name string) (*Theme, error) {
	if errs := checkKeys(patch, reflect.TypeFor[Theme](), ""); len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	// The key "heading" sets all levels: put it below the level keys.
	if shared, ok := patch[headingKey].(map[string]any); ok {
		for _, level := range []string{"h1", "h2", "h3", "h4", "h5", "h6"} {
			old, _ := values[level].(map[string]any)
			values[level] = jsonc.Merge(old, cloneMap(shared))
		}
	}
	rest := make(map[string]any, len(patch))
	for key, value := range patch {
		if key != headingKey {
			rest[key] = value
		}
	}
	values = jsonc.Merge(values, rest)

	data, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("unable to read theme: %w", err)
	}
	theme := &Theme{}
	if err := json.Unmarshal(data, theme); err != nil {
		return nil, fmt.Errorf("unable to read theme: %w", cleanJSONError(err))
	}
	if theme.Name == "" {
		theme.Name = name
	}
	if theme.Name == "" {
		return nil, errors.New("name: a theme must have a name")
	}
	if theme.Appearance == "" {
		theme.Appearance = Dark
	}
	// The theme is whole now, so it does not need its base any more.
	theme.Extends = ""

	// Find the problems now, and not when the theme is first used.
	if _, err := compile(theme, TrueColor); err != nil {
		return nil, err
	}
	return theme, nil
}

// cloneMap returns a deep copy of the JSON object.
func cloneMap(m map[string]any) map[string]any {
	c := make(map[string]any, len(m))
	for key, value := range m {
		if nested, ok := value.(map[string]any); ok {
			value = cloneMap(nested)
		}
		c[key] = value
	}
	return c
}

// cleanJSONError makes an error of the JSON decoder easier to read: it
// names the key in the file and not the field in Go.
func cleanJSONError(err error) error {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		// The path has the names of embedded structs, such as "Style",
		// which a theme file does not have.
		var parts []string
		for _, part := range strings.Split(typeErr.Field, ".") {
			if part != "" && !unicode.IsUpper(rune(part[0])) {
				parts = append(parts, part)
			}
		}
		return fmt.Errorf("%s: expected %s, got %s", strings.Join(parts, "."), jsonTypeName(typeErr.Type), typeErr.Value)
	}
	return err
}

// jsonTypeName returns the name of the JSON type that fills a Go type.
func jsonTypeName(t reflect.Type) string {
	switch t.Kind() { //nolint:exhaustive
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int:
		return "a number"
	case reflect.Slice:
		return "a list"
	default:
		return "an object"
	}
}

// toMap returns the theme as a JSON object.
func (t *Theme) toMap() (map[string]any, error) {
	data, err := json.Marshal(t)
	if err != nil {
		return nil, fmt.Errorf("unable to write theme: %w", err)
	}
	var values map[string]any
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("unable to write theme: %w", err)
	}
	return values, nil
}

// JSON returns the theme as an indented JSON document that ParseTheme can
// read. It holds the whole theme, so it shows all that a theme file can
// set.
func (t *Theme) JSON() ([]byte, error) {
	values, err := t.toMap()
	if err != nil {
		return nil, err
	}
	// A theme file without "extends" changes the standard look. What the
	// standard look has and the theme does not must be in the file too,
	// so that the file makes the same theme.
	base, err := baseTheme().toMap()
	if err != nil {
		return nil, err
	}
	markRemoved(values, base)
	values["$schema"] = ThemeSchemaURL
	return encodeTheme(values), nil
}

// markRemoved adds to the values each key that only the base has: a plain
// value as the zero value of its kind, and an object as null.
func markRemoved(values, base map[string]any) {
	for key, old := range base {
		value, ok := values[key]
		if !ok {
			switch old.(type) {
			case bool:
				values[key] = false
			case string:
				values[key] = ""
			case float64:
				values[key] = 0
			default:
				values[key] = nil
			}
			continue
		}
		if nested, isObject := value.(map[string]any); isObject {
			if oldNested, oldIsObject := old.(map[string]any); oldIsObject {
				markRemoved(nested, oldNested)
			}
		}
	}
}

// DiffJSON returns the theme as a short theme file: an indented JSON
// document that holds only what is different from the theme base. The file
// extends the base by its name. If base is nil, it is the standard look of
// folio, and the file extends nothing.
//
// A short theme file is a good start for a theme of your own: it follows
// the base when the base gets better.
func (t *Theme) DiffJSON(base *Theme) ([]byte, error) {
	extends := ""
	if base == nil {
		base = baseTheme()
	} else {
		extends = ThemeID(base.Name)
	}

	from, err := base.toMap()
	if err != nil {
		return nil, err
	}
	to, err := t.toMap()
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"name", "appearance", "author", "source", "extends", "$schema"} {
		delete(from, key)
		delete(to, key)
	}

	values := jsonc.Diff(from, to)
	zeroNulls(values, from)
	values["$schema"] = ThemeSchemaURL
	values["name"] = t.Name
	values["appearance"] = t.Appearance
	if t.Author != "" {
		values["author"] = t.Author
	}
	if t.Source != "" {
		values["source"] = t.Source
	}
	if extends != "" {
		values["extends"] = extends
	}
	return encodeTheme(values), nil
}

// zeroNulls changes each null of the patch that takes a plain value of the
// base away into the zero value of its kind: false, zero, or the empty
// string. Both mean the same to a theme, and the zero value is clearer to
// a reader: "italic": false, not "italic": null.
func zeroNulls(patch, base map[string]any) {
	for key, value := range patch {
		switch old := base[key].(type) {
		case map[string]any:
			if nested, ok := value.(map[string]any); ok {
				zeroNulls(nested, old)
			}
		case bool:
			if value == nil {
				patch[key] = false
			}
		case string:
			if value == nil {
				patch[key] = ""
			}
		case float64:
			if value == nil {
				patch[key] = 0
			}
		}
	}
}

// encodeTheme returns the values of a theme as indented JSON, with the
// keys in the order of the fields of Theme.
func encodeTheme(values map[string]any) []byte {
	var b bytes.Buffer
	writeOrdered(&b, values, reflect.TypeFor[Theme](), "")
	b.WriteByte('\n')
	return b.Bytes()
}

// writeOrdered writes the JSON value, which fills the Go type t. The keys
// of an object are in the order of the fields of its struct type. A small
// object of plain values, such as a style, is on one line.
func writeOrdered(b *bytes.Buffer, value any, t reflect.Type, indent string) {
	object, ok := value.(map[string]any)
	if !ok {
		writeValue(b, value)
		return
	}
	if len(object) == 0 {
		b.WriteString("{}")
		return
	}

	// The keys that are fields come first, in the order of the fields.
	var keys []string
	types := map[string]reflect.Type{}
	var elem reflect.Type
	switch {
	case t != nil && t.Kind() == reflect.Struct:
		types = jsonFields(t)
		for _, name := range fieldOrder(t) {
			if _, ok := object[name]; ok {
				keys = append(keys, name)
			}
		}
		for _, key := range sortedKeys(object) {
			if _, ok := types[key]; !ok {
				keys = append(keys, key)
			}
		}
	case t != nil && t.Kind() == reflect.Map:
		elem = t.Elem()
		keys = sortedKeys(object)
	default:
		keys = sortedKeys(object)
	}

	inline := len(object) <= 5
	for _, v := range object {
		switch v.(type) {
		case map[string]any, []any:
			inline = false
		}
	}

	separator, inner := ",\n", indent+"  "
	if inline {
		separator, inner = ", ", ""
		b.WriteByte('{')
	} else {
		b.WriteString("{\n")
	}
	for i, key := range keys {
		if i > 0 {
			b.WriteString(separator)
		}
		b.WriteString(inner)
		writeValue(b, key)
		b.WriteString(": ")
		childType := elem
		if fieldType, ok := types[key]; ok {
			childType = fieldType
		} else if key == headingKey && t == reflect.TypeFor[Theme]() {
			childType = reflect.TypeFor[HeadingStyle]()
		}
		writeOrdered(b, object[key], childType, indent+"  ")
	}
	if inline {
		b.WriteByte('}')
	} else {
		b.WriteString("\n" + indent + "}")
	}
}

// writeValue writes a JSON value that is not an object, on one line.
func writeValue(b *bytes.Buffer, value any) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value) // strings, numbers, and lists do not fail
	text := bytes.TrimSpace(out.Bytes())
	if list, ok := value.([]any); ok && len(list) > 0 {
		// A space after each comma of a list reads better.
		text = bytes.ReplaceAll(text, []byte(`","`), []byte(`", "`))
	}
	b.Write(text)
}

// fieldOrder returns the names in JSON of the fields of the struct type,
// in the order of the fields. The fields of embedded structs count as
// fields of the struct.
func fieldOrder(t reflect.Type) []string {
	var names []string
	for i := range t.NumField() {
		field := t.Field(i)
		if field.Anonymous {
			names = append(names, fieldOrder(field.Type)...)
			continue
		}
		names = append(names, jsonName(field))
	}
	return names
}

// checkKeys reports the keys of the JSON value that are not fields of the
// type, with the key that the writer probably meant.
func checkKeys(value any, t reflect.Type, path string) []error {
	switch t.Kind() { //nolint:exhaustive
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return nil // the decoder reports wrong types
		}
		fields := jsonFields(t)
		if t == reflect.TypeFor[Theme]() {
			fields[headingKey] = reflect.TypeFor[HeadingStyle]()
		}

		var errs []error
		for _, key := range sortedKeys(object) {
			fieldType, ok := fields[key]
			if !ok {
				errs = append(errs, unknownKey(joinPath(path, key), key, sortedKeys(fields)))
				continue
			}
			errs = append(errs, checkKeys(object[key], fieldType, joinPath(path, key))...)
		}
		return errs

	case reflect.Map:
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		var errs []error
		for _, key := range sortedKeys(object) {
			errs = append(errs, checkKeys(object[key], t.Elem(), joinPath(path, key))...)
		}
		return errs

	default:
		return nil
	}
}

// unknownKey returns the error for a key that is not a field.
func unknownKey(path, key string, known []string) error {
	if best := suggest.Closest(key, known); best != "" {
		return fmt.Errorf("%s: unknown key. Did you mean %q?", path, best)
	}
	return fmt.Errorf("%s: unknown key", path)
}

// jsonFields returns the types of the fields of the struct type by their
// names in JSON. The fields of embedded structs count as fields of the
// struct.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	fields := map[string]reflect.Type{}
	for i := range t.NumField() {
		field := t.Field(i)
		if field.Anonymous {
			for name, fieldType := range jsonFields(field.Type) {
				fields[name] = fieldType
			}
			continue
		}
		fields[jsonName(field)] = field.Type
	}
	return fields
}

// sortedKeys returns the keys of the map in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

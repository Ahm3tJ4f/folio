package folio

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// ThemeSchema returns the JSON schema of theme files. Editors use it to
// complete and to check a theme file. The key "$schema" of a theme file
// gives its address.
func ThemeSchema() []byte {
	schema := schemaOf(reflect.TypeFor[Theme]())
	schema["$schema"] = "http://json-schema.org/draft-07/schema#"
	schema["$id"] = ThemeSchemaURL
	schema["title"] = "folio theme"
	schema["description"] = "A theme of folio, the markdown reader for the terminal. A theme file sets only what is different from the theme that it extends."

	properties := schema["properties"].(map[string]any)
	heading := schemaOf(reflect.TypeFor[HeadingStyle]())
	heading["description"] = "Headings of all levels. The keys h1 to h6 set what is different for one level."
	properties[headingKey] = heading

	// Name the syntax keys, so editors can complete them.
	syntax := properties["syntax"].(map[string]any)
	names := map[string]any{}
	for _, name := range SyntaxNames() {
		names[name] = schemaOf(reflect.TypeFor[Style]())
	}
	syntax["properties"] = names

	return marshalSchema(schema)
}

// marshalSchema returns the schema as indented JSON.
func marshalSchema(schema map[string]any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(schema) // a map of strings, numbers, and lists does not fail
	return b.Bytes()
}

// SchemaOf returns the JSON schema of the values of a Go type as indented
// JSON. The tags "desc" and "enum" of struct fields give the descriptions
// and the allowed values. Folio uses it for the schemas of its own files.
func SchemaOf(t reflect.Type, title, description string) []byte {
	schema := schemaOf(t)
	schema["$schema"] = "http://json-schema.org/draft-07/schema#"
	schema["title"] = title
	schema["description"] = description
	return marshalSchema(schema)
}

// schemaOf returns the JSON schema of the values of the type.
func schemaOf(t reflect.Type) map[string]any {
	if t == reflect.TypeFor[Color]() {
		return map[string]any{
			"type":        "string",
			"description": "A hex color such as #DA702C, the number of an ANSI color from 0 to 255, or the name of a color of the palette.",
		}
	}

	switch t.Kind() { //nolint:exhaustive
	case reflect.Pointer:
		return schemaOf(t.Elem())
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schemaOf(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schemaOf(t.Elem())}
	case reflect.Struct:
		properties := map[string]any{}
		addProperties(properties, t)
		return map[string]any{
			"type":                 "object",
			"properties":           properties,
			"additionalProperties": false,
		}
	case reflect.Interface:
		return map[string]any{}
	default:
		return map[string]any{"type": "string"}
	}
}

// addProperties adds the schemas of the fields of the struct type to the
// properties. The fields of embedded structs count as fields of the struct.
func addProperties(properties map[string]any, t reflect.Type) {
	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Anonymous {
			addProperties(properties, field.Type)
			continue
		}
		name := jsonName(field)
		if name == "-" {
			continue
		}

		schema := schemaOf(field.Type)
		if desc := field.Tag.Get("desc"); desc != "" {
			schema["description"] = desc
		}
		if enum := field.Tag.Get("enum"); enum != "" {
			schema["enum"] = strings.Split(enum, ",")
		}
		if low, high, ok := fieldRange(field); ok {
			schema["minimum"], schema["maximum"] = low, high
		}
		properties[name] = schema
	}
}

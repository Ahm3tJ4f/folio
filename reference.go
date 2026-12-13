package folio

import (
	"fmt"
	"reflect"
	"strings"
)

// A refSection is the table of the keys of one type of object in the
// theme reference.
type refSection struct {
	name   string
	intro  string
	fields []reflect.StructField
	embeds []string // the names of the types whose keys the object has too
}

// ThemeReference returns the reference of theme files in markdown: every
// key that a theme file can have, with the values that it takes and what it
// does. Like [ThemeSchema], it comes from the [Theme] type, so it is always
// in step with it.
func ThemeReference() string {
	var b strings.Builder
	b.WriteString(`# Theme reference

This reference lists all the keys of a theme file. For a guide to themes,
see [the themes guide](https://github.com/Ahm3tJ4f/folio/blob/main/docs/themes.md).

A theme file sets only what is different from the theme that it extends.
To see the value of each key in a theme, run ` + "`folio themes show NAME`" + `.

`)
	order, sections := refCollect(reflect.TypeFor[Theme]())
	for _, name := range order {
		writeRefSection(&b, sections[name])
	}

	b.WriteString("## Colors\n\n")
	b.WriteString("A color is one of these:\n\n")
	b.WriteString("- A name of the palette, such as `accent` or `red`.\n")
	b.WriteString("- A hex color: `#RGB`, `#RRGGBB`, or with alpha, `#RGBA` and `#RRGGBBAA`. Folio mixes a color that has alpha with the paper.\n")
	b.WriteString("- An ANSI color number from `0` to `255`. The terminal sets the value of the colors 0 to 15.\n")
	b.WriteString("- An empty string, for the default color of the terminal.\n\n")

	b.WriteString("## Syntax names\n\n")
	b.WriteString("The keys of `syntax` are these names. The name of a token type of\n")
	b.WriteString("[Chroma](https://github.com/alecthomas/chroma), such as `NameFunction`,\n")
	b.WriteString("can be a key too.\n\n")
	for _, name := range SyntaxNames() {
		fmt.Fprintf(&b, "- `%s`\n", name)
	}
	return b.String()
}

// refCollect returns the sections of the type and of the object types in it,
// in the order that they first appear.
func refCollect(root reflect.Type) ([]string, map[string]*refSection) {
	var order []string
	sections := map[string]*refSection{}
	var visit func(t reflect.Type)
	visit = func(t reflect.Type) {
		name := refTypeName(t)
		if _, ok := sections[name]; ok {
			return
		}
		s := &refSection{name: name}
		sections[name] = s
		order = append(order, name)
		for i := range t.NumField() {
			field := t.Field(i)
			if field.Anonymous {
				s.embeds = append(s.embeds, refTypeName(field.Type))
				visit(field.Type)
				continue
			}
			if refKey(field) == "" {
				continue
			}
			s.fields = append(s.fields, field)
			switch ft := field.Type; {
			case ft.Kind() == reflect.Struct:
				visit(ft)
			case ft.Kind() == reflect.Map && ft.Elem().Kind() == reflect.Struct:
				visit(ft.Elem())
			}
		}
	}
	visit(root)
	sections["Theme"].intro = "The keys at the top of a theme file. The key `heading` sets the keys of `h1` to `h6` at one time. The keys of each level then set what is different for that level."
	return order, sections
}

// writeRefSection writes the table of the keys of the section.
func writeRefSection(b *strings.Builder, s *refSection) {
	title := s.name
	if title == "Theme" {
		title = "Top level"
	}
	fmt.Fprintf(b, "## %s\n\n", title)
	if s.intro != "" {
		fmt.Fprintf(b, "%s\n\n", s.intro)
	}
	for _, embed := range s.embeds {
		fmt.Fprintf(b, "It has all the keys of [%s](#%s), and these keys:\n\n", embed, strings.ToLower(embed))
	}
	b.WriteString("| Key | Value | Description |\n| --- | --- | --- |\n")
	escape := strings.NewReplacer("|", "\\|", "<", "&lt;", ">", "&gt;")
	for _, field := range s.fields {
		if s.name == "Theme" && refKey(field) == "h1" {
			b.WriteString("| `heading` | [HeadingStyle](#headingstyle) | Headings of all levels. The keys `h1` to `h6` set what is different for one level. |\n")
		}
		fmt.Fprintf(b, "| `%s` | %s | %s |\n", refKey(field), refValue(field), escape.Replace(field.Tag.Get("desc")))
	}
	b.WriteString("\n")
}

// refValue returns the kind of value that the field takes, in words.
func refValue(field reflect.StructField) string {
	if enum := field.Tag.Get("enum"); enum != "" {
		values := strings.Split(enum, ",")
		for i, v := range values {
			values[i] = "`" + v + "`"
		}
		return strings.Join(values, ", ")
	}
	if low, high, ok := fieldRange(field); ok {
		return fmt.Sprintf("number from %d to %d", low, high)
	}
	t := field.Type
	switch {
	case t == reflect.TypeFor[Color]():
		return "[color](#colors)"
	case t.Kind() == reflect.Struct:
		return fmt.Sprintf("[%s](#%s)", refTypeName(t), strings.ToLower(refTypeName(t)))
	case t.Kind() == reflect.Map:
		return fmt.Sprintf("object of [%s](#%s)", refTypeName(t.Elem()), strings.ToLower(refTypeName(t.Elem())))
	case t.Kind() == reflect.Slice:
		return "list of strings"
	case t.Kind() == reflect.Bool:
		return "true or false"
	case t.Kind() == reflect.Int:
		return "number"
	default:
		return "string"
	}
}

// refTypeName returns the name of the type in the reference.
func refTypeName(t reflect.Type) string {
	return t.Name()
}

// refKey returns the key of the field in JSON, or the empty string if the
// field has none.
func refKey(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name == "-" {
		return ""
	}
	return name
}

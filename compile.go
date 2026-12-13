package folio

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
)

// paletteRoles lists the names of the colors of a palette, in the order of
// the fields of Palette.
var paletteRoles = func() []string {
	t := reflect.TypeFor[Palette]()
	roles := make([]string, t.NumField())
	for i := range roles {
		roles[i] = jsonName(t.Field(i))
	}
	return roles
}()

// syntaxTokens tells which tokens of chroma each syntax name styles. A name
// with a dot is a more specific kind of the name before the dot.
var syntaxTokens = map[string][]chroma.TokenType{
	"text":             {chroma.Text, chroma.Other},
	"error":            {chroma.Error},
	"comment":          {chroma.Comment},
	"comment.doc":      {chroma.CommentSpecial, chroma.LiteralStringDoc},
	"preproc":          {chroma.CommentPreproc, chroma.CommentPreprocFile},
	"keyword":          {chroma.Keyword},
	"keyword.import":   {chroma.KeywordNamespace},
	"keyword.operator": {chroma.OperatorWord},
	"boolean":          {chroma.KeywordConstant},
	"operator":         {chroma.Operator},
	"punctuation":      {chroma.Punctuation},
	"variable":         {chroma.Name, chroma.NameVariable},
	"variable.special": {chroma.NameBuiltinPseudo, chroma.NameVariableMagic},
	"function":         {chroma.NameFunction, chroma.NameFunctionMagic},
	"function.builtin": {chroma.NameBuiltin},
	"type":             {chroma.NameClass, chroma.KeywordType, chroma.NameException},
	"constant":         {chroma.NameConstant},
	"property":         {chroma.NameProperty},
	"attribute":        {chroma.NameAttribute, chroma.NameDecorator},
	"tag":              {chroma.NameTag},
	"label":            {chroma.NameLabel},
	"namespace":        {chroma.NameNamespace},
	"number":           {chroma.LiteralNumber},
	"string":           {chroma.LiteralString},
	"string.escape":    {chroma.LiteralStringEscape},
	"string.regex":     {chroma.LiteralStringRegex},
	"string.special":   {chroma.LiteralStringInterpol, chroma.LiteralStringSymbol, chroma.LiteralStringOther},
	"heading":          {chroma.GenericHeading, chroma.GenericSubheading},
	"emphasis":         {chroma.GenericEmph},
	"strong":           {chroma.GenericStrong},
	"inserted":         {chroma.GenericInserted},
	"deleted":          {chroma.GenericDeleted},
}

// SyntaxNames returns the names that the Syntax of a theme can style, in
// order. The name of a token type of chroma, such as "NameFunction", can
// be a key too.
func SyntaxNames() []string {
	names := make([]string, 0, len(syntaxTokens))
	for name := range syntaxTokens {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// A compiled theme is a theme that is ready to be drawn in one color
// profile: the colors of its palette are resolved, and its syntax styles
// are sorted by token. It does not change after it is made, so many
// renders can share it.
type compiled struct {
	theme   *Theme
	profile ColorProfile
	palette map[Color]rcolor
	paper   rcolor
	syntax  map[chroma.TokenType]cstyle

	text    cstyle   // body text
	code    cstyle   // code without a syntax style, on the panel
	quote   cstyle   // the text of quotes
	bullets []string // the bullets of lists, by level
}

// compile checks the theme and makes it ready to be drawn in the color
// profile.
func compile(theme *Theme, profile ColorProfile) (*compiled, error) {
	c := &compiled{
		theme:   theme,
		profile: profile,
		palette: map[Color]rcolor{},
		syntax:  map[chroma.TokenType]cstyle{},
	}

	if err := c.resolvePalette(); err != nil {
		return nil, err
	}
	if err := c.check(); err != nil {
		return nil, err
	}

	// Without styles, code looks like the text around it: mark it in the
	// way of markdown.
	if profile <= NoTTY {
		plain := *theme
		if plain.Code.Prefix == "" && plain.Code.Suffix == "" {
			plain.Code.Prefix, plain.Code.Suffix = "`", "`"
		}
		if strings.TrimSpace(plain.Key.Prefix) == "" && strings.TrimSpace(plain.Key.Suffix) == "" {
			plain.Key.Prefix, plain.Key.Suffix = "[", "]"
		}
		theme = &plain
		c.theme = theme
	}

	for name, style := range theme.Syntax {
		tokens, ok := syntaxTokens[name]
		if !ok {
			token, err := chroma.TokenTypeString(name)
			if err != nil {
				return nil, fmt.Errorf("theme %q: syntax.%s: not a syntax name. See SyntaxNames", theme.Name, name)
			}
			tokens = []chroma.TokenType{token}
		}
		for _, token := range tokens {
			c.syntax[token] = c.style(style)
		}
	}

	c.text = c.style(theme.Text)
	c.code = c.style(theme.CodeBlock.Style)
	c.quote = c.style(theme.Blockquote.Style)
	c.bullets = theme.List.Bullets
	if len(c.bullets) == 0 {
		c.bullets = []string{"•"}
	}
	return c, nil
}

// resolvePalette finds the value of each color of the palette. A color can
// refer to another color of the palette, but not to itself.
func (c *compiled) resolvePalette() error {
	v := reflect.ValueOf(c.theme.Palette)
	raw := map[Color]Color{}
	for i, role := range paletteRoles {
		raw[Color(role)] = v.Field(i).Interface().(Color)
	}

	var resolve func(role Color, seen []Color) (rcolor, float64, error)
	resolve = func(role Color, seen []Color) (rcolor, float64, error) {
		value := raw[role]
		if value == "" {
			return rcolor{}, 1, nil
		}
		if rc, alpha, ok := parseColor(string(value)); ok {
			return rc, alpha, nil
		}
		if _, ok := raw[value]; !ok {
			return rcolor{}, 0, fmt.Errorf("theme %q: palette.%s: %q is not a color or a name of the palette", c.theme.Name, role, value)
		}
		if slices.Contains(seen, value) {
			return rcolor{}, 0, fmt.Errorf("theme %q: palette.%s refers to itself", c.theme.Name, role)
		}
		return resolve(value, append(seen, role))
	}

	// The paper comes first: colors with an alpha part are mixed with it.
	paper, _, err := resolve("paper", nil)
	if err != nil {
		return err
	}
	c.paper = paper
	for _, role := range paletteRoles {
		rc, alpha, err := resolve(Color(role), nil)
		if err != nil {
			return err
		}
		if alpha < 1 {
			rc = paper.mix(rc, alpha)
		}
		c.palette[Color(role)] = rc
	}
	return nil
}

// check reports the colors in the styles of the theme that are not colors,
// the values that are not one of the values of their field, and the
// numbers that are out of the range of their field.
func (c *compiled) check() error {
	var errs []error
	walkFields(reflect.ValueOf(c.theme).Elem(), "", func(path string, field reflect.StructField, v reflect.Value) {
		switch value := v.Interface().(type) {
		case Color:
			if _, ok := c.lookup(value); !ok {
				errs = append(errs, fmt.Errorf("%s: %q is not a color: use a hex color, an ANSI number, or one of %s",
					path, value, strings.Join(paletteRoles, ", ")))
			}
		case string:
			if enum := field.Tag.Get("enum"); enum != "" && value != "" && !slices.Contains(strings.Split(enum, ","), value) {
				errs = append(errs, fmt.Errorf("%s: %q is not one of %s", path, value, strings.ReplaceAll(enum, ",", ", ")))
			}
		case int:
			if low, high, ok := fieldRange(field); ok && (value < low || value > high) {
				errs = append(errs, fmt.Errorf("%s: %d is not from %d to %d", path, value, low, high))
			}
		}
	})
	if len(errs) > 0 {
		return fmt.Errorf("theme %q: %w", c.theme.Name, errors.Join(errs...))
	}
	return nil
}

// fieldRange returns the least and the greatest value of a number field,
// from its tags min and max. It reports false if the field has no range.
func fieldRange(field reflect.StructField) (low, high int, ok bool) {
	minTag, maxTag := field.Tag.Get("min"), field.Tag.Get("max")
	if minTag == "" || maxTag == "" {
		return 0, 0, false
	}
	low, errLow := strconv.Atoi(minTag)
	high, errHigh := strconv.Atoi(maxTag)
	return low, high, errLow == nil && errHigh == nil
}

// walkFields calls fn for each field of the struct v that is not a struct
// or a map itself, with its path in the JSON form of the struct.
func walkFields(v reflect.Value, path string, fn func(path string, field reflect.StructField, v reflect.Value)) {
	t := v.Type()
	for i := range t.NumField() {
		field, value := t.Field(i), v.Field(i)
		name := path
		if !field.Anonymous {
			name = joinPath(path, jsonName(field))
		}

		switch {
		case value.Kind() == reflect.Struct:
			walkFields(value, name, fn)
		case value.Kind() == reflect.Map:
			keys := value.MapKeys()
			sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
			for _, key := range keys {
				// Map values are not addressable, but they are only read.
				walkFields(value.MapIndex(key), joinPath(name, key.String()), fn)
			}
		default:
			fn(name, field, value)
		}
	}
}

// joinPath adds a name to a path of JSON keys.
func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// jsonName returns the name of the field in JSON.
func jsonName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name == "" {
		return field.Name
	}
	return name
}

// lookup returns the value of a color of the theme: a color of the palette,
// a hex color, or an ANSI color. The empty color is no color.
func (c *compiled) lookup(color Color) (rcolor, bool) {
	if color == "" {
		return rcolor{}, true
	}
	if rc, ok := c.palette[color]; ok {
		return rc, true
	}
	rc, alpha, ok := parseColor(string(color))
	if ok && alpha < 1 {
		rc = c.paper.mix(rc, alpha)
	}
	return rc, ok
}

// color returns the value of a color of the theme. A color that is not
// valid is no color: compile has reported it.
func (c *compiled) color(color Color) rcolor {
	rc, _ := c.lookup(color)
	return rc
}

// style returns the style, ready to be drawn.
func (c *compiled) style(s Style) cstyle {
	cs := cstyle{fg: c.color(s.Color), bg: c.color(s.Background)}
	if s.Bold {
		cs.attrs |= attrBold
	}
	if s.Italic {
		cs.attrs |= attrItalic
	}
	if s.Underline {
		cs.attrs |= attrUnderline
	}
	if s.Strikethrough {
		cs.attrs |= attrStrikethrough
	}
	if s.Faint {
		cs.attrs |= attrFaint
	}
	return cs
}

// token returns the style of code of the token type, on the panel. A token
// type without a style of its own takes the style of the kind of token
// that it belongs to.
func (c *compiled) token(t chroma.TokenType) cstyle {
	for _, candidate := range []chroma.TokenType{t, t.SubCategory(), t.Category()} {
		if style, ok := c.syntax[candidate]; ok {
			return c.code.with(style)
		}
	}
	return c.code
}

// bullet returns the bullet of a list that is depth lists deep, from 0.
func (c *compiled) bullet(depth int) string {
	return c.bullets[depth%len(c.bullets)]
}

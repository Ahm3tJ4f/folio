// Package jsonc reads JSON with comments and trailing commas, as editors
// such as VS Code write it in their settings.
package jsonc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Standardize returns the JSON without its comments and trailing commas.
// The result has the same length and the same line breaks as the input, so
// the positions in error messages stay true.
func Standardize(data []byte) []byte {
	out := bytes.Clone(data)

	const (
		code = iota
		str
		lineComment
		blockComment
	)
	state := code
	lastComma := -1 // a comma that is trailing if a bracket closes after it

	for i := 0; i < len(out); i++ {
		c := out[i]
		switch state {
		case code:
			switch {
			case c == '"':
				state = str
				lastComma = -1
			case c == '/' && i+1 < len(out) && out[i+1] == '/':
				state = lineComment
				out[i], out[i+1] = ' ', ' '
				i++
			case c == '/' && i+1 < len(out) && out[i+1] == '*':
				state = blockComment
				out[i], out[i+1] = ' ', ' '
				i++
			case c == ',':
				lastComma = i
			case c == '}' || c == ']':
				if lastComma >= 0 {
					out[lastComma] = ' '
				}
				lastComma = -1
			case c != ' ' && c != '\t' && c != '\n' && c != '\r':
				lastComma = -1
			}
		case str:
			switch c {
			case '\\':
				i++
			case '"':
				state = code
			}
		case lineComment:
			if c == '\n' {
				state = code
			} else {
				out[i] = ' '
			}
		case blockComment:
			if c == '*' && i+1 < len(out) && out[i+1] == '/' {
				out[i], out[i+1] = ' ', ' '
				i++
				state = code
			} else if c != '\n' {
				out[i] = ' '
			}
		}
	}
	return out
}

// Unmarshal reads JSON with comments and trailing commas into v.
func Unmarshal(data []byte, v any) error {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	std := Standardize(data)
	if err := json.Unmarshal(std, v); err != nil {
		return locate(std, err)
	}
	return nil
}

// locate adds the line and the column to a syntax error of JSON.
func locate(data []byte, err error) error {
	var syntax *json.SyntaxError
	if !asSyntaxError(err, &syntax) {
		return err
	}
	// The offset is the number of bytes read, so the byte that is wrong is
	// the one before it.
	offset := int(min(max(syntax.Offset-1, 0), int64(len(data))))
	line := 1 + bytes.Count(data[:offset], []byte("\n"))
	column := offset - bytes.LastIndexByte(data[:offset], '\n')
	return fmt.Errorf("line %d, column %d: %w", line, column, err)
}

// asSyntaxError reports whether err is a syntax error of JSON.
func asSyntaxError(err error, target **json.SyntaxError) bool {
	se, ok := err.(*json.SyntaxError) //nolint:errorlint
	if ok {
		*target = se
	}
	return ok
}

// Merge puts the values of patch into dst, as a JSON merge patch does
// (RFC 7396): objects merge key by key, null removes a key, and every other
// value takes the place of the old one. Merge returns dst.
func Merge(dst, patch map[string]any) map[string]any {
	if dst == nil {
		dst = map[string]any{}
	}
	for key, value := range patch {
		switch value := value.(type) {
		case nil:
			delete(dst, key)
		case map[string]any:
			if old, ok := dst[key].(map[string]any); ok {
				dst[key] = Merge(old, value)
			} else {
				dst[key] = Merge(nil, value)
			}
		default:
			dst[key] = value
		}
	}
	return dst
}

// Diff returns the merge patch that makes the target from the base: the
// keys of the target that the base does not have or that are different,
// and null for the keys that only the base has. Merge(base, Diff(base,
// target)) is equal to the target.
func Diff(base, target map[string]any) map[string]any {
	patch := map[string]any{}
	for key, value := range target {
		old, ok := base[key]
		if !ok {
			patch[key] = value
			continue
		}
		oldObject, oldIsObject := old.(map[string]any)
		object, isObject := value.(map[string]any)
		if oldIsObject && isObject {
			if nested := Diff(oldObject, object); len(nested) > 0 {
				patch[key] = nested
			}
			continue
		}
		if !reflect.DeepEqual(old, value) {
			patch[key] = value
		}
	}
	for key := range base {
		if _, ok := target[key]; !ok {
			patch[key] = nil
		}
	}
	return patch
}

// Set returns the data of a JSON object with comments, with the value at
// the key. The rest of the data stays as it is, with its comments. If the
// object has no such key, Set adds the key at the end of the object. The
// value is written over more lines, with the indent of the keys around it.
func Set(data []byte, key string, value any) ([]byte, error) {
	// Standardize keeps the offsets, so they are true for data too.
	std := Standardize(data)
	dec := json.NewDecoder(bytes.NewReader(std))
	if tok, err := dec.Token(); err != nil {
		return nil, locate(std, err)
	} else if tok != json.Delim('{') {
		return nil, errors.New("the data is not a JSON object")
	}

	indent, lastEnd := "  ", -1
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, locate(std, err)
		}
		name, _ := tok.(string)
		indent = indentAt(data, int(dec.InputOffset()))
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, locate(std, err)
		}
		end := int(dec.InputOffset())
		if name == key {
			text, err := marshalIndented(value, indent)
			if err != nil {
				return nil, err
			}
			return splice(data, end-len(raw), end, text), nil
		}
		lastEnd = end
	}
	if _, err := dec.Token(); err != nil {
		return nil, locate(std, err)
	}
	closing := int(dec.InputOffset()) - 1

	name, _ := json.Marshal(key)
	text, err := marshalIndented(value, indent)
	if err != nil {
		return nil, err
	}
	member := indent + string(name) + ": " + text
	if lastEnd >= 0 {
		return splice(data, lastEnd, lastEnd, ",\n"+member), nil
	}
	// The object is empty, or has only comments.
	before := "\n"
	if bytes.HasSuffix(bytes.TrimRight(data[:closing], " \t"), []byte("\n")) {
		before = ""
	}
	return splice(data, closing, closing, before+member+"\n"), nil
}

// indentAt returns the white space at the start of the line that holds the
// offset.
func indentAt(data []byte, offset int) string {
	line := data[bytes.LastIndexByte(data[:offset], '\n')+1:]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

// marshalIndented returns the value as JSON over more lines. The lines
// after the first one start with the indent.
func marshalIndented(value any, indent string) (string, error) {
	unit := "  "
	if strings.HasPrefix(indent, "\t") {
		unit = "\t"
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent(indent, unit)
	if err := enc.Encode(value); err != nil {
		return "", fmt.Errorf("unable to write the value: %w", err)
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

// splice returns the data with the bytes from start to end in place of the
// text.
func splice(data []byte, start, end int, text string) []byte {
	out := make([]byte, 0, len(data)-(end-start)+len(text))
	out = append(out, data[:start]...)
	out = append(out, text...)
	return append(out, data[end:]...)
}

// Package jsonc reads JSON with comments and trailing commas, as editors
// such as Zed and VS Code write it in their settings.
package jsonc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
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

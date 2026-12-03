package folio

import (
	"fmt"
	"image/color"
	"io"
	"strconv"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// A Color is a color in a theme. It is one of these:
//
//   - a hex color, such as "#DA702C" or "#D72"
//   - the number of an ANSI color, from "0" to "255"
//   - the name of a color of the palette, such as "accent" or "muted"
//   - empty, which keeps the color of the text around it
//
// A hex color with an alpha part, such as "#DA702C80", is mixed with the
// paper of the palette.
type Color string

// A ColorProfile tells which colors the output can show.
type ColorProfile = colorprofile.Profile

// The color profiles, from the most colors to none.
const (
	// TrueColor shows 24-bit colors.
	TrueColor = colorprofile.TrueColor
	// ANSI256 shows the 256 colors of xterm.
	ANSI256 = colorprofile.ANSI256
	// ANSI shows the 16 colors of the terminal.
	ANSI = colorprofile.ANSI
	// ASCII shows no colors, but it shows bold, italic, and underlined
	// text.
	ASCII = colorprofile.ASCII
	// NoTTY shows plain text only, without escape sequences.
	NoTTY = colorprofile.NoTTY
)

// DetectColorProfile returns the color profile of the output, which is
// usually os.Stdout. The environment, which is usually os.Environ(), can
// change the result: NO_COLOR, CLICOLOR_FORCE, COLORTERM, and TERM all
// count.
func DetectColorProfile(output io.Writer, environ []string) ColorProfile {
	return colorprofile.Detect(output, environ)
}

// The kinds of resolved colors.
const (
	colorNone uint8 = iota // the default color of the terminal
	colorRGB               // a 24-bit color
	colorANSI              // one of the 256 colors of the terminal
)

// An rcolor is a color that is ready to be drawn: the palette names are
// gone. It is comparable, so styles can be keys of a map.
type rcolor struct {
	kind    uint8
	r, g, b uint8 // an ANSI color keeps its number in r
}

// rgb returns the 24-bit color.
func rgb(r, g, b uint8) rcolor {
	return rcolor{kind: colorRGB, r: r, g: g, b: b}
}

// isSet reports whether the color is not the default of the terminal.
func (c rcolor) isSet() bool {
	return c.kind != colorNone
}

// hex returns the color as "#RRGGBB". An ANSI color has no fixed value, so
// it is returned as its number, and no color as the empty string.
func (c rcolor) hex() string {
	switch c.kind {
	case colorRGB:
		return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b)
	case colorANSI:
		return strconv.Itoa(int(c.r))
	default:
		return ""
	}
}

// color returns the color as a color of the standard library, or nil if it
// is the default color of the terminal.
func (c rcolor) color() color.Color {
	switch c.kind {
	case colorRGB:
		return color.RGBA{R: c.r, G: c.g, B: c.b, A: 0xFF}
	case colorANSI:
		if c.r < 16 {
			return ansi.BasicColor(c.r)
		}
		return ansi.IndexedColor(c.r)
	default:
		return nil
	}
}

// mix returns the color that is t of the way from c to other. Colors that
// are not 24-bit colors do not mix: c is returned as it is.
func (c rcolor) mix(other rcolor, t float64) rcolor {
	if c.kind != colorRGB || other.kind != colorRGB {
		return c
	}
	lerp := func(a, b uint8) uint8 {
		return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5)
	}
	return rgb(lerp(c.r, other.r), lerp(c.g, other.g), lerp(c.b, other.b))
}

// parseColor reads a color that is not a name of the palette: a hex color
// or the number of an ANSI color. The second result is the alpha part of a
// hex color, from 0 to 1.
func parseColor(s string) (rcolor, float64, bool) {
	if strings.HasPrefix(s, "#") {
		return parseHex(s[1:])
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		return rcolor{kind: colorANSI, r: uint8(n)}, 1, true
	}
	return rcolor{}, 0, false
}

// parseHex reads the digits of a hex color: RGB, RGBA, RRGGBB, or RRGGBBAA.
func parseHex(digits string) (rcolor, float64, bool) {
	if len(digits) == 3 || len(digits) == 4 {
		var long strings.Builder
		for _, d := range digits {
			long.WriteRune(d)
			long.WriteRune(d)
		}
		digits = long.String()
	}
	if len(digits) != 6 && len(digits) != 8 {
		return rcolor{}, 0, false
	}
	n, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return rcolor{}, 0, false
	}
	alpha := 1.0
	if len(digits) == 8 {
		alpha = float64(n&0xFF) / 255
		n >>= 8
	}
	return rgb(uint8(n>>16), uint8(n>>8), uint8(n)), alpha, true //nolint:gosec // n has 24 bits
}

// writeSGR writes the SGR parameters that select the color, as the
// foreground or as the background, for the color profile. It writes nothing
// if the profile cannot show the color.
func (c rcolor) writeSGR(b *strings.Builder, profile ColorProfile, background bool) {
	if !c.isSet() || profile <= ASCII {
		return
	}

	switch v := profile.Convert(c.color()).(type) {
	case ansi.BasicColor:
		n := int(v)
		switch {
		case n < 8 && background:
			n += 40
		case n < 8:
			n += 30
		case background:
			n += 100 - 8
		default:
			n += 90 - 8
		}
		writeParam(b, strconv.Itoa(n))
	case ansi.IndexedColor:
		writeParam(b, layer(background)+";5;"+strconv.Itoa(int(v)))
	case nil:
	default:
		r, g, bl, _ := v.RGBA()
		writeParam(b, fmt.Sprintf("%s;2;%d;%d;%d", layer(background), r>>8, g>>8, bl>>8))
	}
}

// layer returns the SGR parameter that starts an extended color.
func layer(background bool) string {
	if background {
		return "48"
	}
	return "38"
}

// writeParam adds a parameter to a list of SGR parameters.
func writeParam(b *strings.Builder, param string) {
	if b.Len() > 0 {
		b.WriteByte(';')
	}
	b.WriteString(param)
}

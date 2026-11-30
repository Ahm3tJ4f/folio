package render

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
)

const (
	codeMargin = 2 // the space around code on its panel
	tabWidth   = 4 // the space between tab stops in code
)

// codeBlock renders code on a panel as wide as the column. The language, if
// the block names one, is a caption above the panel.
func (r *renderer) codeBlock(n ast.Node, language string, width int) []row {
	line := r.lineOf(n)
	segments := n.Lines()

	var rows []row
	if language != "" {
		caption := strings.Repeat(" ", codeMargin) + r.styles.caption.Render(language)
		rows = append(rows, row{text: caption, line: line})
	}
	rows = append(rows, row{text: r.panelLine("", width), line: line})

	var code strings.Builder
	for i := range segments.Len() {
		segment := segments.At(i)
		code.Write(segment.Value(r.source))
	}
	for i, styled := range r.highlight(code.String(), language) {
		codeLine := line
		if i < segments.Len() {
			codeLine = r.lineAt(segments.At(i).Start)
		}
		// Long lines wrap, so no code is out of sight.
		wrapped := lipgloss.Wrap(styled, max(1, width-2*codeMargin), "")
		for _, part := range strings.Split(wrapped, "\n") {
			rows = append(rows, row{text: r.panelLine(part, width), line: codeLine})
		}
	}

	last := rows[len(rows)-1].line
	return append(rows, row{text: r.panelLine("", width), line: last})
}

// panelLine puts a line of styled code on the panel, which fills the width.
func (r *renderer) panelLine(code string, width int) string {
	fill := max(0, width-codeMargin-ansi.StringWidth(code))
	return r.styles.panel.Render(strings.Repeat(" ", codeMargin)) +
		code +
		r.styles.panel.Render(strings.Repeat(" ", fill))
}

// highlight colors the code with chroma. It returns one styled line for each
// line of code.
func (r *renderer) highlight(code, language string) []string {
	tokens, err := chroma.Tokenise(r.lexer(code, language), nil, code)
	if err != nil {
		r.fail(fmt.Errorf("unable to highlight code: %w", err))
		tokens = []chroma.Token{{Type: chroma.Text, Value: code}}
	}

	tokenLines := chroma.SplitTokensIntoLines(tokens)
	lines := make([]string, 0, len(tokenLines))
	for _, tokens := range tokenLines {
		var line strings.Builder
		var column int
		for _, token := range tokens {
			value := expandTabs(strings.TrimSuffix(token.Value, "\n"), column)
			if value != "" {
				line.WriteString(r.styles.token(token.Type).Render(value))
				column += ansi.StringWidth(value)
			}
		}
		lines = append(lines, line.String())
	}
	return lines
}

// lexer returns the lexer for the code: the lexer of its language, or else
// the lexer that suits the code best. Looking up a language that chroma does
// not know is slow, so each language is looked up once.
func (r *renderer) lexer(code, language string) chroma.Lexer {
	lexer, ok := r.languages[language]
	if !ok {
		lexer = lexers.Get(language)
		r.languages[language] = lexer
	}
	if lexer == nil {
		lexer = lexers.Analyse(code)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	return chroma.Coalesce(lexer)
}

// expandTabs replaces each tab in the text with the spaces up to the next
// tab stop. The text starts at the column. A terminal would move to its own
// tab stops, which do not line up with the panel.
func expandTabs(text string, column int) string {
	if !strings.Contains(text, "\t") {
		return text
	}

	var b strings.Builder
	for _, r := range text {
		if r == '\t' {
			spaces := tabWidth - column%tabWidth
			b.WriteString(strings.Repeat(" ", spaces))
			column += spaces
			continue
		}
		b.WriteRune(r)
		column += ansi.StringWidth(string(r))
	}
	return b.String()
}

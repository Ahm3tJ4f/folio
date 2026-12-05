package folio

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark/ast"
)

// codeTokens holds the tokens of the code of a code block, by line.
type codeTokens struct {
	lines [][]chroma.Token
}

// lexerCache holds the lexers of the languages that were looked up. To
// look up a language that chroma does not know is slow, so each language
// is looked up one time.
var lexerCache sync.Map

// lexerFor returns the lexer of the language, or nil if chroma does not
// know the language.
func lexerFor(language string) chroma.Lexer {
	if language == "" {
		return nil
	}
	language = strings.ToLower(language)
	if cached, ok := lexerCache.Load(language); ok {
		lexer, _ := cached.(chroma.Lexer)
		return lexer
	}

	lexer := lexers.Get(language)
	if lexer == nil {
		lexer = lexers.Get(languageAliases[language])
	}
	if lexer != nil {
		lexer = chroma.Coalesce(lexer)
	}
	lexerCache.Store(language, lexer)
	return lexer
}

// languageAliases gives the language that chroma knows for the names of
// code blocks that it does not know.
var languageAliases = map[string]string{
	"jsonc":  jsonLanguage,
	"json5":  jsonLanguage,
	"jsonl":  jsonLanguage,
	"dotenv": "bash",
}

// jsonLanguage is the name of JSON in chroma.
const jsonLanguage = "json"

// Languages returns the names of the languages that folio can highlight in
// code blocks.
func Languages() []string {
	return lexers.Names(false)
}

// tokenize splits the code into the tokens of the language, by line. Code
// in a language that chroma does not know is one token for each line.
func tokenize(code, language string) ([][]chroma.Token, error) {
	var lines [][]chroma.Token
	var err error
	if lexer := lexerFor(language); lexer != nil {
		var tokens []chroma.Token
		if tokens, err = chroma.Tokenise(lexer, nil, code); err == nil {
			lines = chroma.SplitTokensIntoLines(tokens)
		} else {
			err = fmt.Errorf("unable to highlight %s: %w", language, err)
		}
	}
	if lines == nil {
		for _, text := range strings.SplitAfter(code, "\n") {
			lines = append(lines, []chroma.Token{{Type: chroma.Text, Value: text}})
		}
	}

	// The line break at the end of the code does not start a new line.
	for len(lines) > 0 {
		last := lines[len(lines)-1]
		empty := true
		for _, token := range last {
			empty = empty && token.Value == ""
		}
		if !empty {
			break
		}
		lines = lines[:len(lines)-1]
	}
	return lines, err
}

// tokens returns the tokens of the code block n. They are found one time
// for each document: a pager sets the same document again and again.
func (l *layout) tokens(n ast.Node, code, language string) [][]chroma.Token {
	sh := l.doc.shared
	sh.codeMu.Lock()
	cached := sh.code[n]
	sh.codeMu.Unlock()
	if cached != nil {
		return cached.lines
	}

	lines, err := tokenize(code, language)
	if err != nil {
		l.errorf(l.doc.lineOf(n), "unable to highlight %s code: %v", language, err)
	}
	sh.codeMu.Lock()
	sh.code[n] = &codeTokens{lines: lines}
	sh.codeMu.Unlock()
	return lines
}

// warm finds the tokens of the code blocks of the document, on all
// processors. Highlighting is most of the work of a render.
func (d *Document) warm() {
	type job struct {
		node     ast.Node
		code     string
		language string
	}
	var jobs []job
	d.walk(func(n ast.Node) {
		block, ok := n.(*ast.FencedCodeBlock)
		if !ok {
			return
		}
		language := string(block.Language(d.body))
		if lexerFor(language) == nil {
			return
		}
		d.shared.codeMu.Lock()
		_, done := d.shared.code[n]
		d.shared.codeMu.Unlock()
		if !done {
			jobs = append(jobs, job{node: n, code: d.codeOf(n), language: language})
		}
	})
	if len(jobs) < 2 {
		return // the layout does the work when it comes to the block
	}

	var wg sync.WaitGroup
	queue := make(chan job)
	for range min(len(jobs), runtime.GOMAXPROCS(0)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				lines, err := tokenize(j.code, j.language)
				if err != nil {
					continue // the layout tries again and reports the error
				}
				d.shared.codeMu.Lock()
				d.shared.code[j.node] = &codeTokens{lines: lines}
				d.shared.codeMu.Unlock()
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	wg.Wait()
}

// codeBlock sets code on a panel as wide as the column. The language, if
// the block names one, is a caption above the panel.
func (l *layout) codeBlock(n ast.Node, language string, f frame) []line {
	src := l.doc.lineOf(n)
	code := l.doc.codeOf(n)

	for _, key := range []string{strings.ToLower(language), "*"} {
		fn := l.cfg.code[key]
		if fn == nil {
			continue
		}
		block := CodeBlock{Language: language, Code: code, Line: src, EndLine: src + max(0, n.Lines().Len()-1)}
		if fenced, ok := n.(*ast.FencedCodeBlock); ok {
			block.Line, block.EndLine = l.doc.fenceLines(fenced)
			if fenced.Info != nil {
				block.Info = string(fenced.Info.Value(l.doc.body))
			}
		}
		if lines, ok := fn(l.context(f, n), block); ok {
			return l.customLines(lines, f, src)
		}
	}

	cs := &l.theme.CodeBlock
	panel := cstyle{bg: l.c.code.bg}
	hasPanel := panel.bg.isSet() && l.c.profile > ASCII
	padding := max(0, min(cs.Padding, (f.width-minNested)/2))

	tokenLines := l.tokens(n, code, language)
	gutter := 0
	numberStyle := l.c.code.with(l.c.style(cs.LineNumber))
	if cs.LineNumbers {
		gutter = len(strconv.Itoa(len(tokenLines))) + 2
		if f.width-2*padding-gutter < minNested {
			gutter = 0
		}
	}
	inner := max(1, f.width-2*padding-gutter)

	var lines []line
	if language != "" {
		caption := truncate(
			[]atom{{text: clean(language), width: ansi.StringWidth(language), style: cstyle{bg: f.base.bg}.with(l.c.style(cs.Caption))}},
			max(1, f.width-padding), atom{},
		)
		lines = append(lines, line{
			text:  strings.Repeat(" ", padding) + l.emit(caption.atoms),
			width: padding + caption.width,
			src:   src,
		})
	}
	blank := func(src int) {
		if hasPanel {
			lines = append(lines, line{text: l.spaces(f.width, panel), width: f.width, src: src})
		}
	}
	blank(src)

	segments := n.Lines()
	tail := atom{text: "…", width: 1, style: numberStyle}
	for i, tokens := range tokenLines {
		lineSrc := src
		if i < segments.Len() {
			lineSrc = l.doc.lineAt(segments.At(i).Start)
		}

		atoms := l.codeAtoms(tokens)
		var parts []textLine
		if cs.Wrap {
			// Long lines wrap, so no code is out of sight.
			parts = hardWrap(atoms, inner)
		} else {
			parts = []textLine{truncate(atoms, inner, tail)}
		}

		for k, part := range parts {
			if !hasPanel && part.width == 0 && gutter == 0 {
				lines = append(lines, line{src: lineSrc})
				continue
			}
			var b strings.Builder
			b.WriteString(l.spaces(padding, panel))
			switch {
			case gutter > 0 && k == 0:
				number := strconv.Itoa(i + 1)
				b.WriteString(l.styled(strings.Repeat(" ", gutter-2-len(number))+number+"  ", numberStyle))
			case gutter > 0:
				b.WriteString(l.spaces(gutter, panel))
			}
			b.WriteString(l.emit(part.atoms))

			width := padding + gutter + part.width
			if hasPanel && width < f.width {
				b.WriteString(l.spaces(f.width-width, panel))
				width = f.width
			}
			lines = append(lines, line{text: b.String(), width: width, src: lineSrc})
		}
	}

	last := src
	if len(lines) > 0 {
		last = lines[len(lines)-1].src
	}
	blank(last)
	return lines
}

// codeAtoms returns the tokens of a line of code as atoms in the styles of
// the theme. Tabs become the spaces up to the next tab stop: a terminal
// would move to its own tab stops, which do not line up with the panel.
func (l *layout) codeAtoms(tokens []chroma.Token) []atom {
	atoms := make([]atom, 0, len(tokens))
	column := 0
	for _, token := range tokens {
		value := strings.TrimRight(token.Value, "\r\n")
		if value == "" {
			continue
		}
		if !isASCII(value) {
			value = clean(expandTabs(value, column, l.cfg.tabWidth))
		}
		width := len(value)
		if !isASCII(value) {
			width = ansi.StringWidth(value)
		}
		if width == 0 {
			continue
		}
		atoms = append(atoms, atom{text: value, width: width, style: l.c.token(token.Type)})
		column += width
	}
	return atoms
}

// expandTabs replaces each tab in the text with the spaces up to the next
// tab stop. The text starts at the column.
func expandTabs(text string, column, tabWidth int) string {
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

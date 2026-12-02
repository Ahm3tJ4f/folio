package render

import "github.com/yuin/goldmark/ast"

const quoteIndent = 2 // the bar of a quote and the space after it

// blockquote renders a block quote: its blocks in the quiet style of quotes,
// beside a bar.
func (r *renderer) blockquote(n *ast.Blockquote, width int) []row {
	// A quote nested deep in a narrow column has no room for one more bar.
	// Its blocks are then only in the style of quotes.
	if nestIndent(width, quoteIndent) < quoteIndent {
		return r.stack(nil, n.FirstChild(), width, &r.styles.quote)
	}

	bar := r.styles.quoteBar.Render("▎")
	rows := r.stack(nil, n.FirstChild(), width-quoteIndent, &r.styles.quote)
	for i := range rows {
		if rows[i].text == "" {
			rows[i].text = bar
		} else {
			rows[i].text = bar + " " + rows[i].text
		}
	}
	return rows
}

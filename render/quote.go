package render

import "github.com/yuin/goldmark/ast"

// blockquote renders a block quote: its blocks in the quiet style of quotes,
// beside a bar.
func (r *renderer) blockquote(n *ast.Blockquote, width int) []row {
	bar := r.styles.quoteBar.Render("▎")

	rows := r.stack(nil, n.FirstChild(), width-2, &r.styles.quote)
	for i := range rows {
		if rows[i].text == "" {
			rows[i].text = bar
		} else {
			rows[i].text = bar + " " + rows[i].text
		}
	}
	return rows
}

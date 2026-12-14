package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/ahm3tj4f/folio"
	"github.com/ahm3tj4f/folio/internal/remote"
)

// welcome is the page of a viewer that has no document yet.
const welcome = `# folio

Waiting for a document.

A coding agent shows a document here with ` + "`folio show`" + `. The
markdown can come from a file, or from stdin, without a file:

` + "```sh" + `
folio show <<'EOF'
# Notes

Some *markdown*.
EOF
` + "```" + `

Each document that comes in is kept. Press <kbd>tab</kbd> to go to the
next one, <kbd>D</kbd> to list them, <kbd>T</kbd> to choose a theme, and
<kbd>?</kbd> for all the keys.
`

// An entry is a document in the pager.
type entry struct {
	id      string
	title   string // the title above the page and in the list of documents
	path    string // the file of the document, if it has one
	content []byte // the markdown
	part    bool   // the configuration selects a part of it

	// line and offset tell where the reader left the document: the line
	// of the source at the top of the screen, and how far into the lines
	// of the page that show it.
	line, offset int
}

// name returns the title of the document, or its ID if it has no title.
func (e *entry) name() string {
	if e.title != "" {
		return e.title
	}
	return e.id
}

// remoteMsg is a request of a program that controls the viewer. The
// answer goes to reply.
type remoteMsg struct {
	req   remote.Request
	reply chan remote.Response
}

// entry returns the document that the reader sees, or nil if the pager has
// none.
func (m *model) entry() *entry {
	if m.cur < 0 || m.cur >= len(m.docs) {
		return nil
	}
	return m.docs[m.cur]
}

// indexOf returns the index of the document with the ID, or -1.
func (m *model) indexOf(id string) int {
	for i, e := range m.docs {
		if e.id == id {
			return i
		}
	}
	return -1
}

// switchTo shows the document i, where the reader left it.
func (m *model) switchTo(i int) tea.Cmd {
	if i == m.cur || i < 0 || i >= len(m.docs) {
		return nil
	}
	m.savePlace()
	m.cur = i
	e := m.docs[i]
	m.gotoLine, m.gotoOffset = max(e.line, 1), e.offset
	m.parse()
	return m.renderPage()
}

// savePlace notes where the reader is in the document that they see.
func (m *model) savePlace() {
	e := m.entry()
	if e == nil || len(m.page.Lines) == 0 {
		return
	}
	top := m.viewport.YOffset()
	e.line = m.page.SourceLine(top)
	e.offset = top - m.page.LineOf(e.line)
}

// cycle shows the next document, or with a negative step, the previous
// one.
func (m *model) cycle(step int) tea.Cmd {
	if len(m.docs) < 2 {
		return nil
	}
	return m.switchTo(((m.cur+step)%len(m.docs) + len(m.docs)) % len(m.docs))
}

// closeEntry takes the document i out of the pager.
func (m *model) closeEntry(i int) tea.Cmd {
	if i < 0 || i >= len(m.docs) {
		return nil
	}
	m.savePlace()
	m.docs = append(m.docs[:i], m.docs[i+1:]...)
	switch {
	case i < m.cur:
		m.cur--
	case i == m.cur:
		m.cur = min(m.cur, len(m.docs)-1)
		if e := m.entry(); e != nil {
			m.gotoLine, m.gotoOffset = max(e.line, 1), e.offset
		} else {
			m.gotoLine, m.gotoOffset = 1, 0
		}
		m.parse()
		return m.renderPage()
	}
	return nil
}

// openDocs opens the list of the documents. The document that the reader
// sees is selected, and the page shows the selected document.
func (m *model) openDocs() tea.Cmd {
	if len(m.docs) == 0 {
		return m.showStatusMessage(statusMessage{"no documents yet", false})
	}
	m.docsBefore = m.cur
	items := make([]pickerItem, len(m.docs))
	for i, e := range m.docs {
		items[i] = pickerItem{label: e.name(), detail: strconv.Itoa(lineCount(e.content)) + " lines"}
	}
	return m.openPicker(stateDocs, items, m.cur, "go to a document")
}

// lineCount returns the number of lines of the markdown.
func lineCount(content []byte) int {
	n := strings.Count(string(content), "\n")
	if len(content) > 0 && content[len(content)-1] != '\n' {
		n++
	}
	return n
}

// REMOTE CONTROL

// handleRemote does what the request asks, and returns the answer.
func (m *model) handleRemote(req remote.Request) (remote.Response, tea.Cmd) {
	var (
		id  string
		cmd tea.Cmd
		err error
	)
	switch req.Cmd {
	case remote.CmdShow:
		id, cmd, err = m.remoteShow(req)
	case remote.CmdGoto:
		id, cmd, err = m.remoteGoto(req)
	case remote.CmdTheme:
		cmd, err = m.remoteTheme(req.Theme)
	case remote.CmdClose:
		id, cmd, err = m.remoteClose(req.ID)
	case remote.CmdStatus:
	default:
		err = fmt.Errorf("unknown command %q: use show, goto, theme, close, or status", req.Cmd)
	}
	if err != nil {
		return remote.Response{Error: err.Error(), Status: m.status()}, cmd
	}
	if id == "" && m.entry() != nil {
		id = m.entry().id
	}
	return remote.Response{OK: true, ID: id, Status: m.status()}, cmd
}

// remoteShow adds a document, or changes the document with the same ID.
func (m *model) remoteShow(req remote.Request) (string, tea.Cmd, error) {
	if req.Markdown == "" && !req.Append {
		return "", nil, errors.New("the document is empty")
	}
	title := req.Title
	if title == "" && !req.Append {
		title = folio.Parse([]byte(req.Markdown)).Title()
	}
	id := req.ID
	if id == "" {
		id = folio.ThemeID(title)
	}
	if id == "" {
		m.nextID++
		id = "document-" + strconv.Itoa(m.nextID)
	}

	i := m.indexOf(id)
	isNew := i < 0
	if isNew {
		if title == "" {
			title = id
		}
		m.docs = append(m.docs, &entry{id: id, title: title, line: 1})
		i = len(m.docs) - 1
	}
	e := m.docs[i]
	if req.Append {
		e.content = append(e.content, req.Markdown...)
	} else {
		e.content = []byte(req.Markdown)
	}
	if title != "" {
		e.title = title
	}

	var cmds []tea.Cmd
	switch {
	case i == m.cur:
		// The reader sees the document: show what it says now, at the same
		// place. A reader at the bottom follows the text that is added.
		atBottom := m.viewport.AtBottom() && len(m.page.Lines) > 0
		m.parse()
		cmds = append(cmds, m.renderPage())
		if req.Append && atBottom {
			m.gotoBottom()
		}
	case !req.Background || m.cur < 0:
		cmds = append(cmds, m.switchTo(i))
	}

	if (req.Section != "" || req.Line > 0) && i == m.cur {
		if err := m.moveTo(req.Section, req.Line); err != nil {
			return id, tea.Batch(cmds...), err
		}
	}

	verb := "updated"
	if isNew {
		verb = "new"
	}
	cmds = append(cmds, m.showStatusMessage(statusMessage{verb + ": " + e.title, false}))
	return id, tea.Batch(cmds...), nil
}

// remoteGoto moves the view to a section or a line of a document.
func (m *model) remoteGoto(req remote.Request) (string, tea.Cmd, error) {
	var cmd tea.Cmd
	if req.ID != "" {
		i := m.indexOf(req.ID)
		if i < 0 {
			return "", nil, fmt.Errorf("no document %q", req.ID)
		}
		cmd = m.switchTo(i)
	}
	if m.entry() == nil {
		return "", cmd, errors.New("the viewer has no document")
	}
	return m.entry().id, cmd, m.moveTo(req.Section, req.Line)
}

// moveTo scrolls to the heading that the section query selects, or to the
// line of the source.
func (m *model) moveTo(section string, line int) error {
	top := m.viewport.YOffset()
	if section != "" {
		h, err := m.doc.FindHeading(section)
		if err != nil {
			return err //nolint:wrapcheck // the error names the query
		}
		m.viewport.SetYOffset(m.headingOffset(h))
	} else if line > 0 {
		m.scrollToLine(m.page.LineOf(line))
	}
	m.followViewport(top)
	return nil
}

// remoteTheme sets the theme with the name.
func (m *model) remoteTheme(name string) (tea.Cmd, error) {
	_, err := m.cfg.loadTheme(name)
	if err != nil && m.cfg.Reload != nil {
		// The theme can be new: an agent saves a theme file and asks
		// for it before the change of the file is seen.
		if _, reloadErr := m.cfg.Reload(); reloadErr == nil {
			_, err = m.cfg.loadTheme(name)
		}
	}
	if err != nil {
		return nil, err
	}
	return m.setTheme(name), nil
}

// remoteClose takes the document with the ID out of the viewer. Without
// an ID, it takes the document that the reader sees.
func (m *model) remoteClose(id string) (string, tea.Cmd, error) {
	i := m.cur
	if id != "" {
		i = m.indexOf(id)
	}
	if i < 0 || i >= len(m.docs) {
		return "", nil, fmt.Errorf("no document %q", id)
	}
	closed := m.docs[i].id
	return closed, m.closeEntry(i), nil
}

// status tells what the viewer shows.
func (m *model) status() *remote.Status {
	s := &remote.Status{Theme: m.theme, Documents: make([]remote.Document, len(m.docs))}
	for i, e := range m.docs {
		s.Documents[i] = remote.Document{
			ID: e.id, Title: e.title, Path: e.path, Lines: lineCount(e.content), Current: i == m.cur,
		}
	}
	e := m.entry()
	if e == nil {
		return s
	}

	top := m.viewport.YOffset()
	bottom := min(top+m.viewport.Height(), len(m.page.Lines)) - 1
	view := &remote.View{
		ID: e.id,
		// The lines under the pinned headings are not seen.
		FirstLine: m.page.SourceLine(m.firstSeen()),
		LastLine:  m.page.SourceLine(max(bottom, top)),
		Section:   []string{},
		Percent:   int(m.viewport.ScrollPercent() * 100),
		Selection: m.selectedText(),
	}
	if h, ok := m.doc.HeadingAt(view.FirstLine); ok {
		view.Section, view.Slug = h.Path, h.Slug
	}
	s.View = view
	return s
}

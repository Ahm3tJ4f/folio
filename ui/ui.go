// Package ui provides the pager of the folio application.
package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/ahm3tj4f/folio/render"
	"github.com/fsnotify/fsnotify"
)

const statusMessageTimeout = time.Second * 3 // how long to show status messages like "copied markdown"

// NewProgram returns a Bubble Tea program that shows the markdown in the
// pager, and a function to call after the program has run, which stops
// watching the file.
func NewProgram(cfg Config, content []byte) (*tea.Program, func()) {
	log.Debug("Starting folio", "path", cfg.Path, "theme", cfg.Theme)

	watcher := newWatcher(cfg.Path)
	cleanup := func() {
		if watcher != nil {
			_ = watcher.Close()
		}
	}
	return tea.NewProgram(newModel(cfg, content, watcher)), cleanup
}

// state is what the pager is doing.
type state int

const (
	stateBrowse state = iota // reading the page
	stateSearch              // typing a search
)

// String returns the state in words, for the log.
func (s state) String() string {
	return map[state]string{
		stateBrowse: "browsing the page",
		stateSearch: "typing a search",
	}[s]
}

type (
	// statusMessageTimeoutMsg is sent when the status message with the id
	// has been shown long enough.
	statusMessageTimeoutMsg struct{ id int }

	// statusMessage is a message in the status bar, such as "copied
	// markdown".
	statusMessage struct {
		message string
		isError bool
	}
)

// model is the pager. It shows a document as a page in a column of text in
// the middle of the screen.
type model struct {
	cfg      Config
	styles   styles
	content  []byte       // the markdown of the document
	page     *render.Page // the document, set for the width of the screen
	viewport viewport.Model
	watcher  *fsnotify.Watcher // reports changes to the file, if any

	state    state
	showHelp bool
	width    int // the width of the screen
	height   int // the height of the screen

	search  textinput.Model
	query   string  // the text that the page is searched for
	matches []match // where the query is on the page
	current int     // the selected match, or -1
	origin  int     // the line of the page in view when the search started

	statusMessage statusMessage
	statusID      int // counts status messages, so only the last one times out
}

// newModel returns the pager for the markdown. The page is set when the
// pager learns the size of the screen.
func newModel(cfg Config, content []byte, watcher *fsnotify.Watcher) model {
	vp := viewport.New()
	vp.KeyMap.Left.SetEnabled(false)
	vp.KeyMap.Right.SetEnabled(false)

	ti := textinput.New()
	ti.Prompt = "/"
	ti.Placeholder = "search"

	m := model{
		cfg:      cfg,
		content:  content,
		page:     &render.Page{},
		viewport: vp,
		watcher:  watcher,
		search:   ti,
		current:  -1,
	}
	m.setStyles()
	return m
}

// Init starts to watch the file for changes, if there is a file.
func (m model) Init() tea.Cmd {
	if m.watcher == nil {
		return nil
	}
	return m.waitForChange
}

// Update handles a message. The methods that change the model run before
// the model is returned: Go does not say whether "return m, m.reload()"
// copies m before or after reload changes it.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cmds = append(cmds, m.setSize(msg.Width, msg.Height))

	case tea.KeyPressMsg:
		if m.state == stateSearch {
			return m.updateSearch(msg)
		}
		return m.updateBrowse(msg)

	case fileChangedMsg:
		cmds = append(cmds, m.reload(), m.waitForChange)

	case editorFinishedMsg:
		if msg.err != nil {
			log.Error("unable to run editor", "error", msg.err)
			cmds = append(cmds, m.showStatusMessage(statusMessage{"unable to open the editor", true}))
		} else {
			cmds = append(cmds, m.reload())
		}

	case statusMessageTimeoutMsg:
		if msg.id == m.statusID {
			m.statusMessage = statusMessage{}
		}

	default:
		// Other messages, such as the mouse wheel, go to the viewport. In a
		// search, they go to the search bar too, such as a paste.
		var cmd tea.Cmd
		top := m.viewport.YOffset()
		m.viewport, cmd = m.viewport.Update(msg)
		m.followViewport(top)
		cmds = append(cmds, cmd)
		if m.state == stateSearch {
			m.search, cmd = m.search.Update(msg)
			cmds = append(cmds, cmd)
			m.findQuery()
		}
	}

	return m, tea.Batch(cmds...)
}

// View returns the page in view, the help if it is open, and the status
// bar, on the paper of the theme.
func (m model) View() tea.View {
	parts := []string{m.viewport.View()}
	if m.showHelp {
		parts = append(parts, m.helpView())
	}
	parts = append(parts, m.statusBarView())

	v := tea.NewView(strings.Join(parts, "\n"))
	v.AltScreen = true
	v.BackgroundColor = m.styles.paper
	v.ForegroundColor = m.styles.text
	if m.cfg.EnableMouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// showStatusMessage shows a message in the status bar for a few seconds.
func (m *model) showStatusMessage(msg statusMessage) tea.Cmd {
	m.statusMessage = msg
	m.statusID++
	id := m.statusID
	return tea.Tick(statusMessageTimeout, func(time.Time) tea.Msg {
		return statusMessageTimeoutMsg{id}
	})
}

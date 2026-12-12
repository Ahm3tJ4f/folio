// Package remote lets programs, such as coding agents, control a folio
// viewer that runs in a terminal: show documents in it, move it to a
// section, change its theme, and ask what the reader sees.
//
// A viewer listens on a Unix socket. A client sends one request as a line
// of JSON, and the viewer answers with one line of JSON.
package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// The commands of a request.
const (
	CmdShow   = "show"   // show a document, or change one
	CmdGoto   = "goto"   // move the view to a section or a line
	CmdTheme  = "theme"  // change the theme
	CmdClose  = "close"  // take a document out of the viewer
	CmdStatus = "status" // tell what the viewer shows
)

// ErrNoViewer is the error when no viewer listens on the socket.
var ErrNoViewer = errors.New("no viewer is open")

// A Request asks the viewer to do one thing.
type Request struct {
	Cmd string `json:"cmd"`

	// ID selects a document. For CmdShow, a document with the same ID is
	// changed, and a new ID adds a document. Empty is the document that
	// the reader sees, except for CmdShow.
	ID string `json:"id,omitempty"`
	// Title is the title of the document, for CmdShow.
	Title string `json:"title,omitempty"`
	// Markdown is the document, for CmdShow.
	Markdown string `json:"markdown,omitempty"`
	// Append adds the markdown to the end of the document, for CmdShow.
	Append bool `json:"append,omitempty"`
	// Background keeps the view on the document that the reader sees,
	// for CmdShow.
	Background bool `json:"background,omitempty"`

	// Section and Line move the view, for CmdShow and CmdGoto. Section
	// is a query of folio.Document.Section.
	Section string `json:"section,omitempty"`
	Line    int    `json:"line,omitempty"`

	// Theme is the name of a theme, for CmdTheme.
	Theme string `json:"theme,omitempty"`
}

// A Response is the answer of the viewer.
type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	// ID is the document that the request was about.
	ID string `json:"id,omitempty"`
	// Status tells what the viewer shows. Every answer has it.
	Status *Status `json:"status,omitempty"`
}

// Status tells what a viewer shows.
type Status struct {
	Theme     string     `json:"theme"`
	Documents []Document `json:"documents"`
	// View is the place that the reader sees, or nil if the viewer has no
	// document.
	View *View `json:"view,omitempty"`
}

// A Document is a document in the viewer.
type Document struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Path    string `json:"path,omitempty"`
	Lines   int    `json:"lines"`
	Current bool   `json:"current"`
}

// A View is the place in a document that the reader sees.
type View struct {
	ID string `json:"id"`
	// FirstLine and LastLine are the lines of the source on the screen.
	FirstLine int `json:"first_line"`
	LastLine  int `json:"last_line"`
	// Section is the path of headings of the section at the top of the
	// screen, and Slug is the slug of its heading.
	Section []string `json:"section"`
	Slug    string   `json:"slug,omitempty"`
	Percent int      `json:"percent"`
	// Selection is the text that the reader selected with the mouse.
	Selection string `json:"selection,omitempty"`
}

// name matches the names of viewers that can be part of a file name.
var name = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// SocketPath returns the path of the socket of the viewer with the name:
// in $FOLIO_RUNTIME_DIR, or else in $XDG_RUNTIME_DIR/folio, or else in a
// directory of the user in the temporary directory.
func SocketPath(viewer string) string {
	dir := os.Getenv("FOLIO_RUNTIME_DIR")
	if dir == "" {
		if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" {
			dir = filepath.Join(runtime, "folio")
		} else {
			dir = filepath.Join(os.TempDir(), "folio-"+strconv.Itoa(os.Getuid()))
		}
	}
	viewer = name.ReplaceAllString(viewer, "-")
	if viewer == "" {
		viewer = "default"
	}
	return filepath.Join(dir, viewer+".sock")
}

// Listen opens the socket of the viewer with the name. A socket that is
// left from a viewer that ended is taken over. If another viewer listens
// on it, Listen returns an error.
func Listen(viewer string) (net.Listener, error) {
	path := SocketPath(viewer)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("unable to make the directory of the socket: %w", err)
	}
	if conn, err := dial(path, time.Second); err == nil {
		_ = conn.Close()
		return nil, fmt.Errorf("a viewer named %q is open already", viewer)
	}
	_ = os.Remove(path)
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, fmt.Errorf("unable to listen on %s: %w", path, err)
	}
	return l, nil
}

// Serve answers the requests that come to the listener, until it is
// closed. The handler answers each request.
func Serve(l net.Listener, handle func(Request) Response) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		go serveConn(conn, handle)
	}
}

// serveConn answers the requests of one connection.
func serveConn(conn net.Conn, handle func(Request) Response) {
	defer conn.Close() //nolint:errcheck
	reader := bufio.NewReaderSize(conn, 64<<10)
	enc := json.NewEncoder(conn)
	enc.SetEscapeHTML(false)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) == 0 && err != nil {
			return
		}
		var req Request
		var resp Response
		if jsonErr := json.Unmarshal(line, &req); jsonErr != nil {
			resp = Response{Error: "unable to read the request: " + jsonErr.Error()}
		} else {
			resp = handle(req)
		}
		if enc.Encode(resp) != nil || err != nil {
			return
		}
	}
}

// Send sends the request to the viewer with the name, and returns its
// answer. If no viewer listens, the error wraps ErrNoViewer. An answer
// with an error is returned as an error too.
func Send(viewer string, req Request) (Response, error) {
	conn, err := dial(SocketPath(viewer), 2*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %q", ErrNoViewer, viewer)
	}
	defer conn.Close() //nolint:errcheck
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	data, err := json.Marshal(req)
	if err != nil {
		return Response{}, fmt.Errorf("unable to write the request: %w", err)
	}
	if _, err := conn.Write(append(data, '\n')); err != nil {
		return Response{}, fmt.Errorf("unable to send the request: %w", err)
	}
	line, err := bufio.NewReaderSize(conn, 64<<10).ReadBytes('\n')
	if err != nil {
		return Response{}, fmt.Errorf("unable to read the answer of the viewer: %w", err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return Response{}, fmt.Errorf("unable to read the answer of the viewer: %w", err)
	}
	if !resp.OK {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

// Running reports whether a viewer with the name listens.
func Running(viewer string) bool {
	conn, err := dial(SocketPath(viewer), time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// dial connects to the socket at the path.
func dial(path string, timeout time.Duration) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(context.Background(), "unix", path)
	if err != nil {
		return nil, fmt.Errorf("unable to connect to %s: %w", path, err)
	}
	return conn, nil
}

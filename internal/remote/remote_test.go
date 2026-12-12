package remote

import (
	"errors"
	"strings"
	"testing"
)

// TestRoundTrip checks that a request reaches the viewer and its answer
// comes back, and that an error of the viewer is an error of Send.
func TestRoundTrip(t *testing.T) {
	t.Setenv("FOLIO_RUNTIME_DIR", t.TempDir())
	if _, err := Send("test", Request{Cmd: CmdStatus}); !errors.Is(err, ErrNoViewer) {
		t.Fatalf("expected ErrNoViewer, got %v", err)
	}

	l, err := Listen("test")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close() //nolint:errcheck
	go Serve(l, func(req Request) Response {
		if req.Cmd == CmdClose {
			return Response{Error: "no document " + req.ID}
		}
		return Response{OK: true, ID: req.ID, Status: &Status{Theme: req.Markdown}}
	})

	if !Running("test") {
		t.Error("expected the viewer to run")
	}
	if _, err := Listen("test"); err == nil || !strings.Contains(err.Error(), "open already") {
		t.Errorf("expected a second viewer with the name to fail, got %v", err)
	}

	markdown := strings.Repeat("# Big\n\nLong text.\n", 20000)
	resp, err := Send("test", Request{Cmd: CmdShow, ID: "a", Markdown: markdown})
	if err != nil || resp.ID != "a" || resp.Status.Theme != markdown {
		t.Errorf("expected the answer to the request, got %v", err)
	}
	if _, err := Send("test", Request{Cmd: CmdClose, ID: "x"}); err == nil || err.Error() != "no document x" {
		t.Errorf("expected the error of the viewer, got %v", err)
	}
}

// TestSocketPath checks that the name of a viewer cannot leave the
// directory of the sockets.
func TestSocketPath(t *testing.T) {
	t.Setenv("FOLIO_RUNTIME_DIR", "/run/folio")
	for viewer, want := range map[string]string{
		"default":   "/run/folio/default.sock",
		"rex-1a2b":  "/run/folio/rex-1a2b.sock",
		"../../etc": "/run/folio/..-..-etc.sock",
		"":          "/run/folio/default.sock",
	} {
		if got := SocketPath(viewer); got != want {
			t.Errorf("SocketPath(%q): expected %q, got %q", viewer, want, got)
		}
	}
}

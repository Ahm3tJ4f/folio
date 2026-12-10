package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	fetchTimeout = 20 * time.Second
	maxFetchSize = 32 << 20 // the largest document that is read from the web, in bytes
)

// readmeNames lists the names of the file that is read from a directory.
var readmeNames = []string{"README.md", "README", "Readme.md", "Readme", "readme.md", "readme", "README.markdown", "index.md"}

// source is a markdown document.
type source struct {
	content []byte
	path    string // the absolute path of the file, or empty if there is none
	name    string // a name for the document, or empty for stdin
}

// sourceFromArg reads the document that the argument names: a file, the
// README of a directory, or an address on the web. "-" reads stdin. With
// no argument, it reads stdin if stdin is a pipe or a file, and else the
// README of the working directory.
func sourceFromArg(ctx context.Context, arg string) (*source, error) {
	if arg == "-" || (arg == "" && stdinIsPipe()) {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("unable to read from stdin: %w", err)
		}
		return &source{content: b}, nil
	}
	if strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://") {
		return fetch(ctx, arg)
	}

	file, err := filepath.Abs(arg)
	if err != nil {
		return nil, fmt.Errorf("unable to get absolute path: %w", err)
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", arg, errors.Unwrap(err))
	}
	if info.IsDir() {
		if file, err = findReadme(file); err != nil && arg == "" {
			return nil, errors.New("no document: give a file, a directory, or an address, or pipe markdown in")
		} else if err != nil {
			return nil, err
		}
	}

	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", arg, errors.Unwrap(err))
	}
	return &source{content: b, path: file, name: filepath.Base(file)}, nil
}

// fetch reads the document at the address on the web.
func fetch(ctx context.Context, address string) (*source, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", address, err)
	}
	req.Header.Set("Accept", "text/markdown, text/plain;q=0.9, */*;q=0.5")
	req.Header.Set("User-Agent", "folio")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", address, err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unable to read %s: the server answered %s", address, resp.Status)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchSize))
	if err != nil {
		return nil, fmt.Errorf("unable to read %s: %w", address, err)
	}
	name := path.Base(resp.Request.URL.Path)
	if name == "/" || name == "." {
		name = resp.Request.URL.Host
	}
	return &source{content: b, name: name}, nil
}

// findReadme returns the path of the README in the directory.
func findReadme(dir string) (string, error) {
	for _, name := range readmeNames {
		file := filepath.Join(dir, name)
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			return file, nil
		}
	}
	return "", fmt.Errorf("no README found in %s", dir)
}

// stdinIsPipe reports whether stdin is a pipe or a file. A device, such as a
// terminal or /dev/null, is neither, so a document is not read from it.
func stdinIsPipe() bool {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return stat.Mode()&os.ModeCharDevice == 0
}

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"charm.land/log/v2"
	gap "github.com/muesli/go-app-paths"
)

// getLogFilePath returns the path of the log file, in the cache directory of
// the user.
func getLogFilePath() (string, error) {
	dir, err := gap.NewScope(gap.User, "folio").CacheDir()
	if err != nil {
		return "", fmt.Errorf("unable to get cache dir: %w", err)
	}
	return filepath.Join(dir, "folio.log"), nil
}

// setupLog sends the log to the log file, and returns a function that closes
// it. If the file cannot be opened, nothing is logged.
func setupLog() (func() error, error) {
	log.SetOutput(io.Discard)
	// Log to file, if set
	logFile, err := getLogFilePath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(logFile), 0o755); err != nil { //nolint:gosec
		// log disabled
		return func() error { return nil }, nil //nolint:nilerr
	}
	f, err := os.OpenFile(logFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644) //nolint:gosec
	if err != nil {
		// log disabled
		return func() error { return nil }, nil //nolint:nilerr
	}
	log.SetOutput(f)
	log.SetLevel(log.DebugLevel)
	return f.Close, nil
}

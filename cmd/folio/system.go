package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// systemTheme returns the theme that suits the system: "dark" or "light". On
// macOS, it follows the appearance of the system. Elsewhere, it follows the
// background color of the terminal.
func systemTheme() string {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		// The setting exists only in dark mode.
		out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleInterfaceStyle").Output()
		if err == nil && strings.TrimSpace(string(out)) == "Dark" {
			return "dark"
		}
		return "light"
	}

	if lipgloss.HasDarkBackground(os.Stdin, os.Stdout) {
		return "dark"
	}
	return "light"
}

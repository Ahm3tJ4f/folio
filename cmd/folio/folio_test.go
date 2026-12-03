package main

import (
	"os"
	"testing"

	"github.com/ahm3tj4f/folio/ui"
	"github.com/caarlos0/env/v11"
)

func TestFolioFlags(t *testing.T) {
	tt := []struct {
		args  []string
		check func() bool
	}{
		{
			args: []string{"-p"},
			check: func() bool {
				return printPage
			},
		},
		{
			args: []string{"-t", "light"},
			check: func() bool {
				return theme == "light"
			},
		},
		{
			args: []string{"-w", "60"},
			check: func() bool {
				return width == 60
			},
		},
		{
			args: []string{"--mouse=false"},
			check: func() bool {
				return !mouse
			},
		},
	}

	for _, v := range tt {
		err := rootCmd.ParseFlags(v.args)
		if err != nil {
			t.Fatal(err)
		}
		if !v.check() {
			t.Errorf("Parsing flag failed: %s", v.args)
		}
	}
}

// TestConfigEnv checks the environment variables that configure folio, and
// their defaults.
func TestConfigEnv(t *testing.T) {
	for _, key := range []string{"FOLIO_THEME", "FOLIO_WIDTH", "FOLIO_ENABLE_MOUSE"} {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}
	cfg, err := env.ParseAs[ui.Config]()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "auto" || cfg.MaxWidth != 78 || !cfg.EnableMouse {
		t.Errorf("expected the defaults auto, 78, and true, got %q, %d, and %t", cfg.Theme, cfg.MaxWidth, cfg.EnableMouse)
	}

	t.Setenv("FOLIO_THEME", "light")
	t.Setenv("FOLIO_WIDTH", "60")
	t.Setenv("FOLIO_ENABLE_MOUSE", "false")
	cfg, err = env.ParseAs[ui.Config]()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "light" || cfg.MaxWidth != 60 || cfg.EnableMouse {
		t.Errorf("expected light, 60, and false, got %q, %d, and %t", cfg.Theme, cfg.MaxWidth, cfg.EnableMouse)
	}
}

// TestValidateOptions checks that the flags override the environment, and
// that bad options are refused.
func TestValidateOptions(t *testing.T) {
	t.Setenv("FOLIO_THEME", "light")

	tt := []struct {
		args []string
		err  string
	}{
		{args: []string{"-t", "dark", "-w", "60"}},
		{args: []string{"-t", "sepia", "-w", "60"}, err: "specified theme does not exist: sepia"},
		{args: []string{"-t", "dark", "-w", "10"}, err: "width must be at least 20"},
	}

	for _, v := range tt {
		if err := rootCmd.ParseFlags(v.args); err != nil {
			t.Fatal(err)
		}
		err := validateOptions(rootCmd)
		switch {
		case v.err == "" && err != nil:
			t.Errorf("expected %s to be valid, got %q", v.args, err)
		case v.err == "" && cfg.Theme != "dark":
			t.Errorf("expected the flag to override the environment, got %q", cfg.Theme)
		case v.err != "" && (err == nil || err.Error() != v.err):
			t.Errorf("expected %s to fail with %q, got %v", v.args, v.err, err)
		}
	}
}

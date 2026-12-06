package main

import (
	"os"
	"testing"
)

// TestReference checks that the reference in the docs is the one that the
// Theme type makes now.
func TestReference(t *testing.T) {
	data, err := os.ReadFile("../../docs/theme-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != writeReference() {
		t.Error("docs/theme-reference.md is old. Run go generate")
	}
}

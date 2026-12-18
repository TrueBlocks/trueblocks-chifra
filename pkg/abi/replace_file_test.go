package abi

import (
	"os"
	"path/filepath"
	"testing"
)

// A shorter write must replace the whole file, not leave the tail of a longer one behind
func Test_ReplaceFileContents_Shorter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "known.bin")
	if err := replaceFileContents(path, []byte("a much longer first version")); err != nil {
		t.Fatal(err)
	}
	if err := replaceFileContents(path, []byte("short")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "short" {
		t.Fatalf("got %q, want %q", got, "short")
	}
}

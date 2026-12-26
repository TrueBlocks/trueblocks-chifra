package file

import (
	"os"
	"path/filepath"
	"testing"
)

// A shorter file copied over a longer one must leave nothing of the longer one behind (#4180).
func TestCopyOverLongerFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "short.txt")
	dest := filepath.Join(dir, "long.txt")
	if err := os.WriteFile(src, []byte("short\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("a much longer line of text\nand another\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := Copy(dest, src); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "short\n" {
		t.Errorf("got %q, want %q", got, "short\n")
	}
}

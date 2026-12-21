package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameTempFileDoesNotOverwriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(existing, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(dir, "book.epub.temp")
	if err := os.WriteFile(temp, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := renameTempFile(temp)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "book (2).epub"); got != want {
		t.Fatalf("renameTempFile() = %q, want %q", got, want)
	}
	contents, err := os.ReadFile(existing)
	if err != nil || string(contents) != "existing" {
		t.Fatalf("existing file was overwritten: %q, err=%v", contents, err)
	}
	contents, err = os.ReadFile(got)
	if err != nil || string(contents) != "new" {
		t.Fatalf("renamed file contents = %q, err=%v", contents, err)
	}
}

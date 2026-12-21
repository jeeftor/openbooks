package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathWithin(t *testing.T) {
	root := t.TempDir()

	got, err := ResolvePathWithin(root, "Author/Title/book.epub")
	if err != nil {
		t.Fatalf("ResolvePathWithin rejected valid path: %v", err)
	}
	want := filepath.Join(root, "Author", "Title", "book.epub")
	if got != want {
		t.Fatalf("ResolvePathWithin() = %q, want %q", got, want)
	}

	for _, path := range []string{"", "..", "../outside", "nested/../../outside", "/etc/passwd", "book\x00.epub"} {
		if _, err := ResolvePathWithin(root, path); err == nil {
			t.Fatalf("ResolvePathWithin(%q) unexpectedly succeeded", path)
		}
	}
}

func TestValidateDownloadFilename(t *testing.T) {
	if err := ValidateDownloadFilename("book.epub"); err != nil {
		t.Fatalf("valid filename rejected: %v", err)
	}
	for _, filename := range []string{"", ".", "..", "../book.epub", "nested/book.epub", `nested\book.epub`, "book\x00.epub"} {
		if err := ValidateDownloadFilename(filename); err == nil {
			t.Fatalf("ValidateDownloadFilename(%q) unexpectedly succeeded", filename)
		}
	}
}

func TestOpenUniqueTempFileDoesNotReplace(t *testing.T) {
	dir := t.TempDir()
	first, firstPath, err := OpenUniqueTempFile(dir, "book.epub")
	if err != nil {
		t.Fatal(err)
	}
	first.Close()

	second, secondPath, err := OpenUniqueTempFile(dir, "book.epub")
	if err != nil {
		t.Fatal(err)
	}
	second.Close()

	if firstPath != filepath.Join(dir, "book.epub.temp") {
		t.Fatalf("first path = %q", firstPath)
	}
	if secondPath != filepath.Join(dir, "book (2).epub.temp") {
		t.Fatalf("second path = %q", secondPath)
	}
	if _, err := os.Stat(firstPath); err != nil {
		t.Fatalf("first temp file missing: %v", err)
	}
}

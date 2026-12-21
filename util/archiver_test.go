package util

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func writeTestZip(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, contents := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeTestTarGz(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, contents := range entries {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(contents))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExtractArchiveFlattensRegularFile(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "book.zip.temp")
	writeTestZip(t, archivePath, map[string]string{"wrapper/book.epub": "epub contents"})

	got, err := ExtractArchive(archivePath)
	if err != nil {
		t.Fatalf("ExtractArchive() error = %v", err)
	}
	want := filepath.Join(dir, "book.epub.temp")
	if got != want {
		t.Fatalf("ExtractArchive() = %q, want %q", got, want)
	}
	contents, err := os.ReadFile(got)
	if err != nil || string(contents) != "epub contents" {
		t.Fatalf("extracted contents = %q, err=%v", contents, err)
	}
	if _, err := os.Stat(archivePath); !os.IsNotExist(err) {
		t.Fatalf("archive was not removed, stat err=%v", err)
	}
}

func TestExtractArchiveRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(filepath.Dir(dir), "evil.epub")
	archivePath := filepath.Join(dir, "book.zip.temp")
	writeTestZip(t, archivePath, map[string]string{"../evil.epub": "evil"})

	if _, err := ExtractArchive(archivePath); err == nil {
		t.Fatal("ExtractArchive() unexpectedly accepted traversal entry")
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("traversal entry created outside file, stat err=%v", err)
	}
	if _, err := os.Stat(archivePath); err != nil {
		t.Fatalf("rejected archive should remain for inspection: %v", err)
	}
}

func TestExtractArchiveDoesNotReplaceExistingTempFile(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "book.epub.temp")
	if err := os.WriteFile(existing, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(dir, "download.zip.temp")
	writeTestZip(t, archivePath, map[string]string{"book.epub": "new"})

	got, err := ExtractArchive(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "book (2).epub.temp"); got != want {
		t.Fatalf("ExtractArchive() = %q, want %q", got, want)
	}
	contents, err := os.ReadFile(existing)
	if err != nil || string(contents) != "existing" {
		t.Fatalf("existing file was replaced: %q, err=%v", contents, err)
	}
}

func TestExtractTarGzArchive(t *testing.T) {
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "book.tar.gz.temp")
	writeTestTarGz(t, archivePath, map[string]string{"wrapper/book.epub": "epub contents"})

	if !IsArchive(archivePath) {
		t.Fatal("IsArchive() did not recognize compressed tar archive")
	}
	got, err := ExtractArchive(archivePath)
	if err != nil {
		t.Fatalf("ExtractArchive() error = %v", err)
	}
	if want := filepath.Join(dir, "book.epub.temp"); got != want {
		t.Fatalf("ExtractArchive() = %q, want %q", got, want)
	}
}

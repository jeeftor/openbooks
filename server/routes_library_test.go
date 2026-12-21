package server

import (
	"archive/zip"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func writeLibraryTestEPUB(t *testing.T, filePath string) {
	t.Helper()
	file, err := os.Create(filePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entries := map[string]string{
		"META-INF/container.xml": `<?xml version="1.0"?><container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`,
		"OEBPS/content.opf":      `<?xml version="1.0"?><package><metadata><title>The Metadata Title</title><creator role="aut">Metadata Author</creator><meta name="calibre:series" content="Metadata Series"/><meta name="calibre:series_index" content="3"/></metadata><manifest></manifest></package>`,
	}
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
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

func TestLibraryFileFromPathUsesEPUBMetadata(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "book.epub")
	writeLibraryTestEPUB(t, filePath)
	modified := time.Date(2026, time.September, 1, 12, 0, 0, 0, time.UTC)

	book := libraryFileFromPath(filePath, filepath.Join("Fallback Author", "Fallback Title", "book.epub"), modified)

	if book.Author != "Metadata Author" || book.Title != "The Metadata Title" {
		t.Fatalf("expected EPUB metadata, got author=%q title=%q", book.Author, book.Title)
	}
	if book.Series != "Metadata Series" || book.SeriesIndex != "3" {
		t.Fatalf("expected series metadata, got series=%q index=%q", book.Series, book.SeriesIndex)
	}
	if book.Format != "epub" || book.Path != "Fallback Author/Fallback Title/book.epub" {
		t.Fatalf("unexpected library file details: %#v", book)
	}
}

func TestLibraryFileFromPathFallsBackToOrganizedPath(t *testing.T) {
	book := libraryFileFromPath(
		filepath.Join("library", "Writer", "Novel", "novel.mobi"),
		filepath.Join("Writer", "Novel", "novel.mobi"),
		time.Time{},
	)

	if book.Author != "Writer" || book.Title != "Novel" || book.Format != "mobi" {
		t.Fatalf("unexpected fallback details: %#v", book)
	}
}

func TestResolveLibraryPath(t *testing.T) {
	root := t.TempDir()

	valid, err := resolveLibraryPath(root, "Author/Title/book.epub")
	if err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
	want := filepath.Join(root, "Author", "Title", "book.epub")
	if valid != want {
		t.Fatalf("resolveLibraryPath() = %q, want %q", valid, want)
	}

	for _, path := range []string{
		"",
		"..",
		"../outside.txt",
		"nested/../../outside.txt",
		"/etc/passwd",
		"book\x00.epub",
	} {
		if _, err := resolveLibraryPath(root, path); err == nil {
			t.Fatalf("resolveLibraryPath(%q) unexpectedly succeeded", path)
		}
	}
}

func TestLibraryHandlersRejectEncodedTraversal(t *testing.T) {
	root := t.TempDir()
	books := filepath.Join(root, "books")
	if err := os.MkdirAll(filepath.Join(books, "Author"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside.txt"), []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(books, "Author", "book.epub"), []byte("book"), 0644); err != nil {
		t.Fatal(err)
	}

	s := &server{
		config: &Config{DownloadDir: books},
		log:    log.New(io.Discard, "", 0),
	}
	router := chi.NewRouter()
	router.Get("/library/*", s.getBookHandler())
	router.Delete("/library/*", s.deleteBooksHandler())

	// Go's HTTP layer decodes %25 to %, and the handler's explicit PathUnescape
	// then decodes %2e%2e%2f to ../. This used to escape the library root.
	traversalPath := "/library/%252e%252e%252foutside.txt"
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(method, traversalPath, nil))
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s traversal status = %d, want %d (body %q)", method, recorder.Code, http.StatusBadRequest, recorder.Body.String())
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "outside.txt")); err != nil || string(data) != "secret" {
		t.Fatalf("outside file was modified or removed: data=%q err=%v", data, err)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/library/Author/book.epub", nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "book" {
		t.Fatalf("valid library read status/body = %d/%q", recorder.Code, recorder.Body.String())
	}
}

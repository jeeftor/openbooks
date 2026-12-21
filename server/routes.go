package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jeeftor/openbooks/core"
)

//go:embed app/dist
var reactClient embed.FS

func (server *server) registerRoutes() *chi.Mux {
	router := chi.NewRouter()
	router.Handle("/*", server.staticFilesHandler("app/dist"))
	router.Get("/ws", server.serveWs())
	router.Get("/stats", server.statsHandler())
	router.Get("/servers", server.serverListHandler())
	router.Get("/version", server.versionHandler())

	router.Get("/logs", server.logsHandler())

	router.Group(func(r chi.Router) {
		r.Use(server.requireUser)
		r.Get("/library", server.getAllBooksHandler())
		r.Delete("/library/*", server.deleteBooksHandler())
		r.Get("/library/*", server.getBookHandler())
	})

	return router
}

// serveWs handles websocket requests from the peer.
func (server *server) serveWs() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("OpenBooks")
		if errors.Is(err, http.ErrNoCookie) {
			cookie = &http.Cookie{
				Name:     "OpenBooks",
				Value:    uuid.New().String(),
				Secure:   false,
				HttpOnly: true,
				Expires:  time.Now().Add(time.Hour * 24 * 7),
				SameSite: http.SameSiteLaxMode,
			}
			w.Header().Add("Set-Cookie", cookie.String())
		}

		userId, err := uuid.Parse(cookie.Value)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		upgrader.CheckOrigin = func(req *http.Request) bool {
			return true
		}

		conn, err := upgrader.Upgrade(w, r, w.Header())
		if err != nil {
			server.log.Println(err)
			return
		}

		// Get or create the persistent IRC session for this browser UUID.
		sess := server.getOrCreateSession(userId)

		tabID := strings.TrimSpace(r.URL.Query().Get("tab"))
		if tabID == "" {
			// Older clients do not send a tab identity. A per-connection fallback is
			// still safe: it simply cannot be matched to a later reconnect.
			tabID = uuid.NewString()
		}
		if len(tabID) > 128 {
			tabID = tabID[:128]
		}

		clientCtx, clientCancel := context.WithCancel(context.Background())
		client := &Client{
			conn:          conn,
			send:          make(chan interface{}, 128),
			uuid:          userId,
			tabID:         tabID,
			username:      sess.username,
			log:           log.New(os.Stdout, fmt.Sprintf("CLIENT (%s): ", sess.username), log.LstdFlags|log.Lmsgprefix),
			ctx:           clientCtx,
			cancel:        clientCancel,
			renameConfirm: make(chan RenameChoice, 1),
		}

		sess.attachClient(client)

		server.log.Printf("Client connected from %s\n", conn.RemoteAddr().String())
		client.log.Println("New client created.")

		server.register <- client

		go server.writePump(client)
		go server.readPump(client)
	}
}

// generateUniqueUsername generates a unique IRC username for the given user ID.
// Used only in tests — production code uses generateUniqueUsernameUnsafe under sessionsMu.
func (server *server) generateUniqueUsername(userID uuid.UUID) string {
	server.sessionsMu.Lock()
	defer server.sessionsMu.Unlock()
	return server.generateUniqueUsernameUnsafe(userID)
}

// generateUniqueUsernameUnsafe must be called with sessionsMu held.
func (server *server) generateUniqueUsernameUnsafe(userID uuid.UUID) string {
	baseUsername := strings.TrimSpace(server.config.UserName)
	if baseUsername != "" {
		return server.uniqueUsernameWithSuffix(userID, baseUsername)
	}

	baseUsername = guestNameFromUUID(userID)
	if !server.usernameInUseByAnotherSession(baseUsername, userID) {
		return baseUsername
	}

	return server.uniqueUsernameWithSuffix(userID, baseUsername)
}

func (server *server) uniqueUsernameWithSuffix(userID uuid.UUID, baseUsername string) string {
	suffix := guestNameCollisionSuffix(userID)
	username := usernameWithSuffix(baseUsername, suffix)
	if !server.usernameInUseByAnotherSession(username, userID) {
		return username
	}

	for {
		suffix = uuid.New().String()[:guestNameSuffixLength]
		username = usernameWithSuffix(baseUsername, suffix)
		if !server.usernameInUseByAnotherSession(username, userID) {
			return username
		}
	}
}

// usernameInUseByAnotherSession checks whether a username is already taken by a
// different session. Must be called with sessionsMu held (or from generateUniqueUsername
// which acquires it).
func (server *server) usernameInUseByAnotherSession(username string, userID uuid.UUID) bool {
	for sessID, sess := range server.sessions {
		if sessID != userID && sess.username == username {
			return true
		}
	}
	return false
}

func (server *server) staticFilesHandler(assetPath string) http.Handler {
	// update the embedded file system's tree so that index.html is at the root
	app, err := fs.Sub(reactClient, assetPath)
	if err != nil {
		server.log.Println(err)
	}

	// strip the predefined base path and serve the static file
	return http.StripPrefix(server.config.Basepath, http.FileServer(http.FS(app)))
}

func (server *server) statsHandler() http.HandlerFunc {
	type statsReponse struct {
		UUID string `json:"uuid"`
		IP   string `json:"ip"`
		Name string `json:"name"`
	}

	return func(w http.ResponseWriter, r *http.Request) {
		clients := server.allClients()
		result := make([]statsReponse, 0, len(clients))

		for _, client := range clients {
			details := statsReponse{
				UUID: client.uuid.String(),
				Name: client.username,
				IP:   client.conn.RemoteAddr().String(),
			}

			result = append(result, details)
		}

		json.NewEncoder(w).Encode(result)
	}
}

func (server *server) serverListHandler() http.HandlerFunc {
	type serverListResponse struct {
		Servers   []string  `json:"servers"`   // Elevated users (download servers)
		Timestamp time.Time `json:"timestamp"` // When the list was last updated
		Fresh     bool      `json:"fresh"`     // True if data is less than 2 minutes old
	}

	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("OpenBooks")
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		userId, err := uuid.Parse(cookie.Value)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		sess := server.getSession(userId)
		if sess == nil {
			// No session yet — return empty list with zero timestamp
			json.NewEncoder(w).Encode(serverListResponse{
				Servers:   []string{},
				Timestamp: time.Time{},
				Fresh:     false,
			})
			return
		}

		// Get session's server list with freshness check (2 minute threshold)
		servers, timestamp, fresh := sess.getServerList(2 * time.Minute)
		json.NewEncoder(w).Encode(serverListResponse{
			Servers:   servers.ElevatedUsers,
			Timestamp: timestamp,
			Fresh:     fresh,
		})
	}
}

func (server *server) versionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		info := newVersionInfo(
			server.config.Version,
			server.config.CommitSHA,
			server.config.BuildDate,
		)
		if server.updateChecker != nil {
			update := server.updateChecker.Check(r.Context(), info)
			info.Update = &update
		}
		json.NewEncoder(w).Encode(info)
	}
}

type libraryFile struct {
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	DownloadLink string    `json:"downloadLink"`
	Time         time.Time `json:"time"`
	Format       string    `json:"format"`
	Author       string    `json:"author"`
	Title        string    `json:"title"`
	Series       string    `json:"series,omitempty"`
	SeriesIndex  string    `json:"seriesIndex,omitempty"`
}

func libraryFileFromPath(filePath, relPath string, modified time.Time) libraryFile {
	name := filepath.Base(filePath)
	ext := filepath.Ext(name)
	parts := strings.Split(filepath.ToSlash(relPath), "/")
	title := strings.TrimSuffix(name, ext)
	author := "Unknown author"
	if len(parts) > 1 {
		title = parts[len(parts)-2]
	}
	if len(parts) > 2 {
		author = parts[0]
	}

	book := libraryFile{
		Name:         name,
		Path:         filepath.ToSlash(relPath),
		DownloadLink: path.Join("library", filepath.ToSlash(relPath)),
		Time:         modified,
		Format:       strings.TrimPrefix(strings.ToLower(ext), "."),
		Author:       author,
		Title:        title,
	}
	if strings.EqualFold(ext, ".epub") {
		if metadata, err := core.ReadEPUBMetadata(filePath); err == nil && metadata != nil {
			if metadata.Author != "" {
				book.Author = metadata.Author
			}
			if metadata.Title != "" {
				book.Title = metadata.Title
			}
			book.Series = metadata.Series
			book.SeriesIndex = metadata.SeriesIndex
		}
	}
	return book
}

func (server *server) getAllBooksHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		libraryDir := server.config.DownloadDir
		output := make([]libraryFile, 0)

		err := filepath.WalkDir(libraryDir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// Skip hidden directories (including .staging)
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || filepath.Ext(name) == ".temp" {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				server.log.Println(err)
				return nil
			}
			// relPath is relative to DownloadDir, e.g. "Author/Series/Title/file.epub"
			relPath, err := filepath.Rel(libraryDir, p)
			if err != nil {
				server.log.Println(err)
				return nil
			}
			output = append(output, libraryFileFromPath(p, relPath, info.ModTime()))
			return nil
		})
		if err != nil {
			server.log.Printf("Unable to list books. %s\n", err)
		}

		w.Header().Add("Content-Type", "application/json")
		json.NewEncoder(w).Encode(output)
	}
}

// resolveLibraryPath converts a user-supplied library-relative path into an
// absolute path while ensuring the result remains inside downloadDir.
func resolveLibraryPath(downloadDir, relPath string) (string, error) {
	if relPath == "" || strings.ContainsRune(relPath, 0) {
		return "", fmt.Errorf("invalid library path")
	}

	cleaned := filepath.Clean(filepath.FromSlash(relPath))
	if cleaned == "." || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("library path escapes download directory")
	}

	root, err := filepath.Abs(downloadDir)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(root, cleaned)
	relToRoot, err := filepath.Rel(root, candidate)
	if err != nil {
		return "", err
	}
	if relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
		return "", fmt.Errorf("library path escapes download directory")
	}
	return candidate, nil
}

func (server *server) getBookHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		relPath, err := url.PathUnescape(chi.URLParam(r, "*"))
		if err != nil {
			http.Error(w, "Invalid library path.", http.StatusBadRequest)
			return
		}
		bookPath, err := resolveLibraryPath(server.config.DownloadDir, relPath)
		if err != nil {
			http.Error(w, "Invalid library path.", http.StatusBadRequest)
			return
		}

		http.ServeFile(w, r, bookPath)
	}
}

func (server *server) logsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Content-Type", "application/json")
		json.NewEncoder(w).Encode(server.logBuf.all())
	}
}

func (server *server) deleteBooksHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		relPath, err := url.PathUnescape(chi.URLParam(r, "*"))
		if err != nil {
			server.log.Printf("Error unescaping path: %s\n", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		bookPath, err := resolveLibraryPath(server.config.DownloadDir, relPath)
		if err != nil {
			http.Error(w, "Invalid library path.", http.StatusBadRequest)
			return
		}
		err = os.Remove(bookPath)
		if err != nil {
			server.log.Printf("Error deleting book file: %s\n", err)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}
}

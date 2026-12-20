package server

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jeeftor/openbooks/mcp"
	"github.com/rs/cors"
)

type server struct {
	// Shared app configuration
	config *Config

	// ircHub owns the single shared IRC connection for all frontend sessions.
	ircHub *ircHub

	// Registered clients (active WebSocket connections), grouped by browser
	// session UUID. Multiple tabs can share one UUID and must all remain connected.
	clients   map[uuid.UUID]map[*Client]struct{}
	clientsMu sync.RWMutex

	// IRC sessions keyed by browser UUID — persist beyond WebSocket disconnects
	// so downloads continue in the background.
	sessions   map[uuid.UUID]*session
	sessionsMu sync.RWMutex

	// Register requests from the clients.
	register chan *Client

	// Unregister requests from clients.
	unregister chan *Client

	// broadcastCh sends a message to all currently connected clients.
	broadcastCh chan interface{}

	log *log.Logger

	// In-memory activity log (ring buffer)
	logBuf *logBuffer

	// Cached release update checker used by /version.
	updateChecker updateChecker

	// stagedBooks persists books that have been downloaded but not yet renamed.
	stagedBooks *StagedBookStore

	// seriesRegistry tracks known series names for autocomplete.
	seriesRegistry *SeriesRegistry

	// searchHistory records recent searches, persisted to disk.
	searchHistory *SearchHistoryStore

	// resultCache stores recent IRC search results so they can be served
	// to other sessions without hitting IRC again.
	resultCache *ResultCache
}

// Config contains settings for server
type Config struct {
	Log               bool
	Port              string
	UserName          string
	DownloadDir       string
	Basepath          string
	Server            string
	EnableTLS         bool
	SearchTimeout     time.Duration
	SearchBot         string
	SearchBotFallback string // used when the primary search bot is marked down
	// SearchResponseTimeout is the max wait for any bot signal after a query
	// is sent; SearchResultTimeout is the max wait for the final result once
	// the bot has acknowledged. Zero values get defaults in New().
	SearchResponseTimeout time.Duration
	SearchResultTimeout   time.Duration
	UserAgent             string
	Version               string
	CommitSHA             string
	BuildDate             string
	OrganizeDownloads     bool
	ReplaceSpace          string
	PostProcessCmd        []string // command + args; file path appended automatically
	DevMode               bool
	EnableMCP             bool          // mount MCP server at /mcp
	MCPFormats            []string      // file format filter for MCP searches (default: epub)
	ResultCacheTTL        time.Duration // how long cached search results are valid (default: 60m)
	ResultCacheSize       int           // max number of distinct queries to cache (default: 100)
	AutoRename            bool          // skip rename prompt and auto-select AutoRenameOption
	AutoRenameOption      string        // which option to auto-select when AutoRename is on (default: author-title-flat)
}

func New(config Config) *server {
	cacheTTL := config.ResultCacheTTL
	if cacheTTL == 0 {
		cacheTTL = 60 * time.Minute
	}
	cacheSize := config.ResultCacheSize
	if cacheSize == 0 {
		cacheSize = 100
	}
	if config.SearchResponseTimeout <= 0 {
		config.SearchResponseTimeout = 2 * time.Minute
	}
	if config.SearchResultTimeout <= 0 {
		config.SearchResultTimeout = 5 * time.Minute
	}
	return &server{
		config:      &config,
		logBuf:      newLogBuffer(500),
		register:    make(chan *Client),
		unregister:  make(chan *Client),
		broadcastCh: make(chan interface{}, 32),
		clients:     make(map[uuid.UUID]map[*Client]struct{}),
		sessions:    make(map[uuid.UUID]*session),
		log:         log.New(os.Stdout, "SERVER: ", log.LstdFlags|log.Lmsgprefix),
		updateChecker: newGitHubUpdateChecker(log.New(
			os.Stdout,
			"UPDATE: ",
			log.LstdFlags|log.Lmsgprefix,
		)),
		resultCache: NewResultCache(cacheTTL, cacheSize),
	}
}

// initStores initialises the staged book store and series registry.
// Called from Start() after the books directory is guaranteed to exist.
func (server *server) initStores() {
	store, err := newStagedBookStore(server.config.DownloadDir)
	if err != nil {
		server.log.Fatalf("staged store init: %v", err)
	}
	server.stagedBooks = store
	server.seriesRegistry = newSeriesRegistry(server.config.DownloadDir)

	hist, err := newSearchHistoryStore(server.config.DownloadDir)
	if err != nil {
		server.log.Fatalf("search history store init: %v", err)
	}
	server.searchHistory = hist
}

// broadcastStagedCount sends the current staged books count to all connected clients.
func (server *server) broadcastStagedCount() {
	select {
	case server.broadcastCh <- newStagedBooksNotifyResponse(server.stagedBooks.Count()):
	default:
	}
}

// allClients returns a snapshot of every active WebSocket client across all sessions.
func (server *server) allClients() []*Client {
	server.clientsMu.RLock()
	defer server.clientsMu.RUnlock()
	var out []*Client
	for _, bucket := range server.clients {
		for client := range bucket {
			out = append(out, client)
		}
	}
	return out
}

// evictSameTabReconnects removes older connections that claim the same browser
// tab identity. This preserves the old stale-connection cleanup for reconnects,
// but scopes it to one tab instead of incorrectly evicting every other tab that
// shares the same OpenBooks cookie.
func (server *server) evictSameTabReconnects(client *Client) {
	var stale []*Client

	server.clientsMu.Lock()
	if bucket := server.clients[client.uuid]; bucket != nil {
		for existing := range bucket {
			if existing != client && existing.tabID == client.tabID {
				delete(bucket, existing)
				stale = append(stale, existing)
			}
		}
		if len(bucket) == 0 {
			delete(server.clients, client.uuid)
		}
	}
	server.clientsMu.Unlock()

	if len(stale) == 0 {
		return
	}
	if sess := server.getSession(client.uuid); sess != nil {
		for _, old := range stale {
			sess.detachClient(old)
		}
	}
	for _, old := range stale {
		if old.cancel != nil {
			old.cancel()
		}
		if old.conn != nil {
			old.conn.Close()
		}
		close(old.send)
		server.log.Printf("Replaced stale connection for %s\n", old.username)
	}
}

// registerClient adds client to the active registry without displacing other
// connections for the same browser session.
func (server *server) registerClient(client *Client) {
	server.clientsMu.Lock()
	defer server.clientsMu.Unlock()
	bucket := server.clients[client.uuid]
	if bucket == nil {
		bucket = make(map[*Client]struct{})
		server.clients[client.uuid] = bucket
	}
	bucket[client] = struct{}{}
}

// unregisterClient removes client from the active registry and closes its send
// channel exactly once. Repeated unregisters are harmless.
func (server *server) unregisterClient(client *Client) {
	server.clientsMu.Lock()
	bucket, ok := server.clients[client.uuid]
	if !ok {
		server.clientsMu.Unlock()
		return
	}
	if _, ok := bucket[client]; !ok {
		server.clientsMu.Unlock()
		return
	}
	delete(bucket, client)
	if len(bucket) == 0 {
		delete(server.clients, client.uuid)
	}
	server.clientsMu.Unlock()
	close(client.send)
}

// closeAllClients atomically clears the registry and returns the clients whose
// send channels should be closed.
func (server *server) closeAllClients() []*Client {
	server.clientsMu.Lock()
	defer server.clientsMu.Unlock()
	var out []*Client
	for uuidKey, bucket := range server.clients {
		for client := range bucket {
			out = append(out, client)
		}
		delete(server.clients, uuidKey)
	}
	return out
}

// getOrCreateSession returns the IRC session for the given user UUID, creating one if needed.
func (server *server) getOrCreateSession(userID uuid.UUID) *session {
	server.sessionsMu.Lock()
	defer server.sessionsMu.Unlock()
	if sess, ok := server.sessions[userID]; ok {
		return sess
	}
	username := server.generateUniqueUsernameUnsafe(userID)
	sess := newSession(username)
	server.sessions[userID] = sess
	return sess
}

// getSession returns the IRC session for the given user UUID, or nil.
func (server *server) getSession(userID uuid.UUID) *session {
	server.sessionsMu.RLock()
	defer server.sessionsMu.RUnlock()
	return server.sessions[userID]
}

// Start instantiates the web server and opens the browser
func Start(config Config) {
	createBooksDirectory(config)

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)

	corsConfig := cors.Options{
		AllowCredentials: true,
		// Allow localhost and private network IPs for development
		AllowOriginFunc: func(origin string) bool {
			// Allow any localhost or private IP for development
			return true
		},
		AllowedHeaders: []string{"*"},
		AllowedMethods: []string{"GET", "DELETE"},
	}
	router.Use(cors.New(corsConfig).Handler)

	srv := New(config)
	srv.initStores()
	routes := srv.registerRoutes()

	ctx, cancel := context.WithCancel(context.Background())
	go srv.startClientHub(ctx)
	srv.registerGracefulShutdown(cancel)
	router.Mount(config.Basepath, routes)

	// Start the shared IRC hub. Runs the connect+reconnect loop in the background.
	srv.ircHub = newIrcHub(srv, ctx)
	go srv.ircHub.connectAndRun()
	go srv.startSessionReaper(ctx)

	if config.EnableMCP {
		mcpSession, err := mcp.Connect(ctx, mcp.Config{
			UserName:          config.UserName + "_mcp",
			UserAgent:         config.UserAgent,
			Server:            config.Server,
			EnableTLS:         config.EnableTLS,
			SearchBot:         config.SearchBot,
			SearchBotFallback: config.SearchBotFallback,
			DownloadDir:       config.DownloadDir,
			Formats:           config.MCPFormats,
			PostProcessCmd:    config.PostProcessCmd,
			ReplaceSpace:      config.ReplaceSpace,
			Log:               slog.New(slog.NewTextHandler(os.Stderr, nil)),
			ActivityLog: func(level, msg string) {
				switch level {
				case "error":
					srv.logBuf.error(msg)
				default:
					srv.logBuf.info(msg)
				}
			},
		})
		if err != nil {
			srv.log.Printf("MCP IRC connect failed: %v — MCP endpoint disabled", err)
		} else {
			router.Mount("/mcp", mcp.NewMCPHandler(mcpSession))
			srv.log.Printf("MCP endpoint:           http://127.0.0.1:%s%smcp", config.Port, config.Basepath)
		}
	}

	srv.log.Printf("Version: %s (commit: %s, built: %s)\n", config.Version, config.CommitSHA, config.BuildDate)
	srv.log.Printf("Listening on port:      %v", config.Port)
	srv.log.Printf("Base path:              %s", config.Basepath)
	srv.log.Printf("Download directory:     %s", config.DownloadDir)
	srv.log.Printf("Organize downloads:     %v", config.OrganizeDownloads)
	if config.AutoRename {
		srv.log.Printf("Auto-rename:            %v (option: %s)", config.AutoRename, config.AutoRenameOption)
	}
	srv.log.Printf("Dev mode:               %v", config.DevMode)
	srv.log.Printf("IRC server:             %s (TLS: %v)", config.Server, config.EnableTLS)
	srv.log.Printf("Username:               %s", config.UserName)
	srv.log.Printf("Search bot:             %s", config.SearchBot)
	if fb := config.SearchBotFallback; fb != "" {
		srv.log.Printf("Search bot fallback:    %s", fb)
	}
	if len(config.PostProcessCmd) > 0 {
		srv.log.Printf("Post-process command:   %v", config.PostProcessCmd)
		validatePostProcessCmd(config.PostProcessCmd, srv.log)
	}
	srv.log.Fatal(http.ListenAndServe(":"+config.Port, router))
}

// The client hub is to be run in a goroutine and handles management of
// websocket client registrations.
func (server *server) startClientHub(ctx context.Context) {
	for {
		select {
		case client := <-server.register:
			server.evictSameTabReconnects(client)
			server.registerClient(client)
		case client := <-server.unregister:
			server.unregisterClient(client)
		case msg := <-server.broadcastCh:
			for _, client := range server.allClients() {
				safeSend(client, msg)
			}
		case <-ctx.Done():
			for _, client := range server.closeAllClients() {
				close(client.send)
			}
			return
		}
	}
}

func (server *server) registerGracefulShutdown(cancel context.CancelFunc) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-c
		server.log.Println("Graceful shutdown.")
		// Close the shutdown channel. Triggering all reader/writer WS handlers to close.
		cancel()
		time.Sleep(time.Second)
		os.Exit(0)
	}()
}

func createBooksDirectory(config Config) {
	err := os.MkdirAll(config.DownloadDir, os.FileMode(0755))
	if err != nil {
		panic(err)
	}
}

// startSessionReaper periodically removes sessions that have been idle too long.
func (server *server) startSessionReaper(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			server.reapIdleSessions()
		case <-ctx.Done():
			return
		}
	}
}

// reapIdleSessions removes sessions that have no attached clients, no in-flight
// downloads, and have been idle longer than idleTTL.
func (server *server) reapIdleSessions() {
	const idleTTL = 15 * time.Minute
	server.sessionsMu.Lock()
	defer server.sessionsMu.Unlock()
	for id, sess := range server.sessions {
		if sess.idleSince() < idleTTL {
			continue
		}
		if sess.hasInFlightDownload() {
			continue
		}
		sess.cancel()
		server.log.Printf("SESSION: reaped idle session %s (%s)", id, sess.username)
		delete(server.sessions, id)
	}
}

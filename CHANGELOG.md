# Changelog

## Unreleased

## v0.4.20 - 2026-12-22

### Security

- **Eliminated the remaining npm audit findings in the frontend test toolchain.** Targeted dependency overrides update the vulnerable transitive `parse5`, `glob`, `editorconfig`, and `minimatch` packages used by `jsdom` and `@vue/test-utils`; `npm audit` now reports zero vulnerabilities across the complete frontend dependency tree.

## v0.4.19 - 2026-12-21

### Security

- **Fixed a library path traversal vulnerability.** Encoded and doubly-encoded `../` path segments can no longer escape the configured download directory through library file read or delete requests. Regression tests cover direct, nested, absolute, NUL-containing, and double-encoded traversal paths.
- **Hardened DCC download and archive extraction.** IRC-supplied filenames must now be single path segments, archive entry paths are validated against their full archive headers, non-regular archive entries are rejected, extraction is capped at 1 GiB, and downloaded/extracted files can no longer overwrite existing files. Duplicate names receive numbered suffixes instead.
- **Updated the Go toolchain and runtime dependencies.** The build now uses Go 1.27.5 instead of end-of-life Go 1.25. The unmaintained `mholt/archiver` package was replaced with `mholt/archives` and `rardecode/v2`; compression, crypto, system, text, router, and lz4 dependencies were refreshed. Frontend updates move Vue, Vite, Vitest, PostCSS, Autoprefixer, and test tooling to current compatible versions; production `npm audit` now reports zero vulnerabilities.

### Fixed

- **Vitest unit tests no longer collect Playwright browser specs.** `npm test` now runs only the frontend unit test suite, while Playwright tests remain available through `npm run test:e2e`.
- **Corrected stale documentation.** Docker and README documentation now describe the shared IRC connection model, current browser-download behavior, the `abo-pipeline` calibre post-processor, optional IRC nicknames, the actual linux/amd64 image platform, and the need to put the unauthenticated web interface behind a trusted network boundary.

### Changed

- **CI now verifies before publishing.** Pushes must pass Go tests with the race detector, `go vet`, frontend unit tests, a frontend production build, and a high-severity production dependency audit before the workflow creates a release tag or publishes Docker images.

## v0.4.18 - 2026-12-20

### Fixed

- **Multiple browser tabs can now stay open on the same OpenBooks session.** Tabs sharing the `OpenBooks` cookie no longer close each other as “stale” or trigger reconnect ping-pong. Each loaded tab now sends a stable tab identity with its WebSocket connection, so stale-connection cleanup applies only when that same tab reconnects.
- **Search and download activity is scoped to the tab that started it.** Search results and progress no longer overwrite whatever an unrelated tab is viewing, while same-tab automatic reconnects still receive their in-flight results. Download ownership is sticky and can fall back to another tab when the initiating tab disappears.
- **Rename prompts survive tab disconnects and handoff.** If the tab owning a rename prompt disconnects, the prompt moves to that tab's replacement connection or another open tab in the same session. If no tab remains, the downloaded book is safely staged instead of being lost.
- **WebSocket disconnect cancellation now works.** Client contexts are actually cancelled on disconnect, allowing pending operations to clean up or transfer instead of waiting until their long timeouts.

## v0.4.17 - 2026-12-20

### Added

- **Search-bot watchdog with automatic fallback.** Searches now have a two-phase response timeout (`--search-response-timeout`, default 2m for any bot signal; `--search-result-timeout`, default 5m after the bot acknowledges). Each search that times out on the primary `--searchbot` automatically retries once on `--searchbot-fallback` (default `searchook`) before failing. After 3 consecutive primary timeouts the hub marks the primary as down, warns all clients, and routes searches to the fallback for a 30-minute cooldown before probing the primary again; recovery is announced when the primary responds. Set `--searchbot-fallback ""` to disable failover.
- **Stale search-result detection.** Search-results DCC filenames embed the query (`*_results_for__*`); responses that can't belong to the in-flight query are ignored instead of being misattributed, and searches superseded by a newer query now notify their clients and release result-cache waiters. The MCP server applies the same check and retries once against the fallback bot on timeout.
- **Unhandled IRC NOTICE logging.** NOTICE lines that don't match known search-response patterns are now logged, making bot format changes visible during diagnosis.
- **Filename metadata quick-fill in rename dialogs.** When EPUB metadata is missing or incorrect, the live and staged rename dialogs now offer clickable author-first/title-first interpretations parsed from the IRC filename, plus a title-only fallback for unsplit filenames. Suggestions are never applied automatically.
- **Bundle audiobook-organizer (abo) in the `-calibre` image.** The calibre Dockerfile now fetches the static `audiobook-organizer` binary (`ABO_VERSION` build arg, defaults to v0.13.2) and ships a new `abo-pipeline` post-process script: each completed download is polished with `ebook-polish`, then organized into `/books` as `Author/Title/` via abo's flat mode. The default `CMD` now uses `abo-pipeline` for `--post-process-cmd`.
- **Persistent abo pipeline log.** The `-calibre` image tees post-processing output to `/books/.abo-pipeline.log`, making polish and organization failures auditable after the fact.

### Improved

- **New app icon.** The headphones-and-books emblem now sits on the cover of a leather-bound book. Used for the favicon (SVG + PNG), the search empty state, and new 192/512px PWA and Apple touch icons.

- **Redesign the downloaded library as metadata-driven book cards.** EPUB author, title, and series metadata now identify logical books; alternate files and formats are grouped under one responsive card with per-file download and delete actions. Organized folders reconcile minor metadata title differences, while non-EPUB files retain path-based fallbacks.

### Fixed

- **Shared IRC hub with dead-connection recovery.** Browser sessions now share one IRC connection instead of leaking one permanent connection per cookie/session. Idle sessions are reaped, dead sockets are detected, write failures are surfaced, and the hub reconnects automatically — preventing silently lost searches and IRCHighway per-IP connection exhaustion.
- **Rename filename field no longer rewrites itself while typing.** Editing the title in the live or staged rename dialog no longer replaces the current file name on every keystroke. Filename changes are now explicit via `Use title as filename` and `Use original filename` actions.
- **Stop flooding stdout with the full #ebooks nicklist every 30s.** The IRC hub refreshes NAMES on a 30-second ticker to track which download bots are online, and was logging all ~350 elevated + regular nicks on every refresh (~25 MB/day of identical log lines). The server list is now only logged when the elevated (bot) roster actually changes, and the regular-user list is no longer dumped to stdout.
- **Align the live IRC feed and prevent search UI bleed-through.** Timestamps now use a fixed column, wrapped messages align beneath their content, and the IRC and library overlays render above sticky search controls and table headers.

## v0.4.5 - 2026-09-02

### Fixed

- **IRC panel now shows ban and channel error messages in chat mode.** Previously, 474 (banned), 471 (channel full), 473 (invite-only), 475 (bad key), and 433 (nick in use) were categorized as generic "numeric" and hidden by the chat filter, making the panel look empty when the real issue was a ban or join error. These numerics now have dedicated types (`ban`, `chan_error`) that are always visible in chat mode, with red/amber styling and clear labels.
- **Fix tautological guard in ircParser.** `!line.startsWith(":") === false` was always true — simplified to `line.startsWith(":")`.
- **Fix unstable list keys in IrcPanel.** Using array index as `:key` caused rendering glitches when the message buffer was trimmed. Now uses `timestamp + raw` as a stable key.
- **Fix library panel showing empty in dev mode.** API `fetch` calls were missing `credentials: "include"`, so the `OpenBooks` auth cookie wasn't sent for cross-origin requests (vite on :5173, API on :5228). All fetch calls now include credentials. Also changed cookie `SameSite` from `Strict` to `Lax` so it's sent on cross-origin navigations and downloads.

## v0.4.0 - 2026-08-31

### Fixed

- **IRC JOIN timing race condition (root cause of search failures):** The `JOIN #ebooks` command was being sent 2 seconds after `NICK`/`USER`, but some irchighway.net servers take longer than 2s to complete registration. The server would reject the premature JOIN with `451 You have not registered`, leaving the client in a broken state — present in the NAMES list but unable to send messages (`404 Cannot send to channel`). Every search silently failed because `PRIVMSG #ebooks :@Search ...` was rejected. The JOIN is now sent by the IRC reader immediately after receiving the `001 RPL_WELCOME` message, guaranteeing the server has accepted our registration before we try to join.
- **Stop using predictable `openbooks_*` IRC nicks.** The Makefile no longer defaults `--name` to `openbooks_abs_dev` — when no name is set, the app generates random guest names (e.g. `eager_lion`). The MCP server no longer requires `--name` and generates a random nick if not provided. This prevents matching ban masks that channel operators have set on #ebooks.
- **E2e tests no longer match `openbooks_` text.** Playwright tests now wait for the connection indicator (non-empty header span) instead of matching a specific username prefix, since usernames are now random guest names.
- **Detect IRC channel ban (474) and surface clear error.** Previously, a 474 ERR_BANNEDFROMCHAN was logged to stdout but the UI hung silently at "Connecting...". Now the ban is detected as a `ChannelBanned` event and the user sees a toast: "You are banned from #ebooks. The app will not retry. Try again later or use a different network." No retry loop — retrying a banned channel can provoke operators into making the ban permanent.
- **Surface all IRC channel join errors to the user.** Previously, 471 (channel full), 473 (invite-only), 475 (bad channel key), and 433 (nick in use) were logged to stdout but the UI hung silently. Now all four are detected as events and surfaced as error toasts with clear messages explaining what went wrong.
- **Fix mock IRC server handshake.** The mock server was not sending `001 RPL_WELCOME`, which broke after the JOIN timing fix (the reader now waits for 001 before joining). The mock server now sends a proper handshake (001, MOTD, NAMES). Added `--ban` flag to simulate a 474 channel ban for testing the ban UI locally (`make dev-mock1-ban`). Also fixed NOTICE messages to include proper sender prefix so the IRC panel formats them correctly.

### Added

- **Live IRC panel:** A new "IRC" tab (mobile bottom nav) and Terminal button (header) opens a live view of the raw IRC channel feed, formatted like a real IRC client with timestamps, color-coded nicks, message type icons (→ join, ← quit, DCC highlight), and smart NOTICE coloring (amber for "search accepted", green for "N matches", red for errors). A chat/all filter toggle hides noisy server numerics in chat mode. Every IRC line the server receives is broadcast to the UI in real time. An input box at the bottom lets you send messages directly to `#ebooks`. The panel auto-scrolls with a pause-on-scroll-up + "new lines" jump button, retains the last 1000 lines, and has a clear button. IRC line delivery is opt-in: the server only broadcasts raw IRC lines to clients that have the panel open (via `IRC_SUBSCRIBE`), so closing the tab stops the traffic immediately and the buffer is cleared.

## v0.3.10 - 2026-08-31

### Fixed

- **File conflict prompt on rename:** Downloading a book whose rename destination already exists no longer silently overwrites the existing file. The web UI now shows a conflict banner with the existing file path and offers three options: edit the name to save elsewhere, overwrite the existing file, or save for later. The auto-rename mode automatically picks a unique filename (e.g. `book (2).epub`) and logs a warning. The MCP `confirm_book` tool returns a descriptive error when the destination exists; set `force=true` to overwrite.

### Changed

- **Improved IRC event logging:** All significant IRC events (search accepted, matches found, no results, server unavailable, DCC SEND) now log to stdout immediately — visible in Docker logs without needing `--log`. When a search result DCC arrives, the filename, IP, port, and byte size are logged to both stdout and the server log UI. Download failures also now appear in stdout.
- **IRC connection diagnostics:** Welcome (001), channel topic (332), MOTD (372/376), nick-in-use (433), banned (474), and server ERROR messages now all log to stdout on connect, making it possible to diagnose IRC-level issues without enabling `--log`.

## v0.3.5 - 2026-08-18

### Fixed

- **Autocomplete now triggers on 1 character:** Previously required 2+ characters before showing suggestions. Now a single letter will match previous searches.

## v0.3.4 - 2026-08-18

### Fixed

- **Autocomplete suggestion layout:** Age now appears inline right after the query text instead of being stretched to the far right edge of the dropdown.

## v0.3.3 - 2026-08-18

### Added

- **Search input autocomplete:** Typing in the search box now shows matching previous searches as a dropdown, each with relative age (e.g. "3d ago", "2h ago"). Clicking a suggestion (or navigating with arrow keys + Enter) instantly loads cached results if available, or re-runs the search if not. The dropdown dismisses on selection, blur, or Escape.

### Removed

- **"Staged Books Ready" popup removed:** The auto-popup modal that appeared on login/reconnect when staged books exist has been removed. The amber badge in the header already shows the staged book count and is clickable to review them — the popup was redundant and annoying on every login. The `justStagedBook` store flag (only used to suppress the popup) has also been cleaned up.

## v0.3.0 - 2026-08-18

### Removed

- **CLI mode deleted:** The entire `cli/` package and `cmd/openbooks/cli.go` have been removed. CLI mode was leftover from the upstream fork, had no tests, no documentation in the README, and no feature parity with server mode (missing metadata extraction, post-processing, staging, series registry). This fork is web-service-only.
- **`github.com/schollz/progressbar/v3` dependency removed:** Only used by the deleted CLI mode.
- **Dead Go code removed:** `server.Repository` struct (created but never read), `server.getClient()` function (never called), `server.userCtxKey` constant (never used), `server.usernameInUseByAnotherClient()` function (never called).
- **Dead frontend code removed:** `Sidebar.vue` component (never imported), `AgeBanner.vue` shared component (never used outside tests), `getActiveSearchQuery()` export (never called), `isSidebarOpen`/`toggleSidebar()` store properties (only used by deleted Sidebar), `@tanstack/vue-table` npm dependency (unused — `@tanstack/vue-virtual` is the one in use), stale tsconfig.json exclusions for deleted React directories.
- **Stale docs rewritten:** `docs/docs/developers/index.md` was entirely stale (referenced Task build system, React frontend, CLI mode — all removed/replaced). Rewritten to reflect the current Makefile + Vue 3 + server-only architecture.

### Changed

- **Docker docs updated to GHCR:** `docs/docs/setup/docker.md` and `docs/docs/getting-started.md` now reference `ghcr.io/jeeftor/openbooks-abs` instead of the upstream `evanbuss/openbooks` Docker Hub image. CLI mode references removed from configuration docs.

## v0.2.1 - 2026-08-18

### Added

- **`--auto-rename` flag:** Skip the rename prompt entirely and auto-save downloads using a configurable naming scheme. Perfect for headless / automated workflows where you just want books saved as `Author - Title.epub` without babysitting popups. Use with `--auto-rename-option` to choose the naming scheme (default: `author-title-flat`, i.e. `Author - Title.ext`). Other options: `keep`, `title`, `organized`, `series`.

### Fixed

- **Removed dead `--no-browser-downloads` and `--persist` docs:** These flags were leftover from the upstream fork and never existed in this fork's code. The docs configuration table, docker setup, getting-started, and binary setup pages no longer reference them. This fork is disk-first by design — downloads always save to the configured `--dir` directory.

## v0.2.0 - 2026-08-18

### Added

- **Shared result cache:** IRC search results are now cached server-side for 60 minutes (configurable via `--result-cache-ttl`). When a user searches for something recently searched by any session, cached results are returned instantly with an age indicator. Configurable capacity via `--result-cache-size` (default: 100 queries).
- **Age-aware stale results banner:** Results from the server cache show "Results from Xm ago" with a Refresh button. Results older than 30 minutes use a more prominent amber warning. The banner no longer just says "Showing saved results from a previous search."
- **Task manager:** Every search, download, and save operation is now a first-class Task with lifecycle stages (queued → active → done/failed/timed-out) and a timestamped event log.
- **Activity panel:** Replaces the raw Logs tab in the sidebar and mobile bottom nav. Shows active and completed tasks with expandable event timelines. Raw server logs still accessible via "Show server logs" toggle.
- **Download queue depth:** The waiting-for-bot banner now shows "+ N more queued" with a link to open the Activity panel.

### Removed

- Deleted 23 dead React/Redux/Mantine files (~2200 lines) that were superseded by the active Vue 3 frontend (`src/App.tsx`, `src/main.tsx`, `src/state/`, `src/utils/animation.ts`, `src/components/drawer/`, `src/components/sidebar/*.tsx`, `src/components/tables/`)

### Fixed

- **Parser detects and corrects swapped author/title fields:** IRC ebook search results have mixed field ordering — some entries use `Author - Title.ext`, others use `Title - Author.ext`. The parser previously assumed `Author - Title` always, so swapped entries displayed incorrectly (e.g., "Author: The Hobbit, Title: J. R. R. Tolkien"). A conservative heuristic now detects obvious swaps and corrects them. Signals: "et al" in title field, "Last, First" comma pattern in title, initials pattern in title (e.g., "J. R. R. Tolkien"), leading/trailing articles in author field ("The Hobbit", "Hobbit, The"), single-word author with multi-word name-like title, and large word-count asymmetry. Ambiguous cases are left as-is to avoid introducing new errors. The download string (`Full` field) is never modified.

### Improved

- **MCP search ranking prioritizes full-word matches:** `search_books` now ranks results with full-word matches (word-boundary) above substring matches. Searching `dan` will rank "Dan Brown" (full word) above "Danielle Steel" (substring) above "Jordan" (substring). New scoring tiers: full-word all-match (+9), full-word any-match (+6), substring all-match (+5), substring any-match (+3), applied independently to title and author. Existing ranking factors (copies, file size, clean-title bonus) are preserved.

### Fixed

- **MCP search returning zero results when IRC server list is empty:** Three compounding bugs caused `search_books` to report "No epub results from trusted servers found" (with `results=0 raw=23` in logs) even though the IRC search found real hits. (1) `core/reader.go` now separates multi-line IRC names replies (`353`) with a space so nicks at line boundaries don't merge and lose their elevated prefix. (2) `mcp/session.go` no longer overwrites a known-good server list with a transient empty update (e.g. netsplit, re-join, bots momentarily de-opped) — it keeps the previous list and logs a warning. (3) `mcp/tools.go` `buildSearchResponse` now falls back to returning all epub results when no trusted servers are known, so the agent always has something to show the user instead of silently discarding every result.

### Added

- **`list_library` pagination:** The `list_library` tool now accepts `offset` (default 0) and `limit` (default 50, max 200) parameters. The response includes `total`, `offset`, `limit`, and `has_more` so the agent can page through large libraries.

### Fixed

- **Fixed TOCTOU race in `confirm_book`:** `StagedBookStore.GetAndRemove` now atomically retrieves and removes a staged book under a single lock, preventing concurrent `ConfirmBook` calls from racing on the same staged ID.
- **`SanitizePathComponent` hardened:** Now trims leading/trailing dots (Windows hidden files), collapses consecutive dashes, and filters control characters. Prevents malformed directory names from extracted metadata.
- **`RewriteEPUBMetadata` errors on missing OPF:** Previously silently skipped metadata rewriting when an EPUB had no OPF file. Now returns an error so callers know the rewrite didn't happen.

### Improved

- **MCP docs fixed:** Updated stale "top 10" references to "top 20" in `docs/docs/mcp.md`. Documented the JSON naming convention (MCP API = snake_case, WebSocket API = camelCase).
- **Refactored staged book processing:** Extracted shared `processStagedBookChoice` helper for the three duplicated staged book handlers in `websocket_requests.go`, eliminating ~60 lines of copy-pasted logic. Removed the `server/staging.go` pass-through wrapper layer — callers now use `staging.*` directly.

### Changed

- **Module path renamed:** Go module path changed from `github.com/evan-buss/openbooks` to `github.com/jeeftor/openbooks`. All import paths, docs links, and config URLs updated. This is our own fork — no code references the upstream repo anymore (README retains a fork-origin mention).

## v3.1.0 - 2026-06-22

### Added

- **MCP `confirm_book` clear metadata fields:** `confirm_book` now accepts `clear_series` and `clear_series_index` boolean params. When true, the field is removed from both the filename path and (with `rewrite_metadata=true`) the EPUB's internal OPF — the `calibre:series` / `calibre:series_index` meta tags are stripped entirely. Use when extracted metadata is wrong (e.g. "The Hobbit" tagged as "The Lord of the Rings" series index 0) and the user wants it removed, not just changed. Previously, omitting a field fell back to the extracted value with no way to clear it.
- **MCP add missing series during confirm_book:** When extracted EPUB metadata has no series, the "series" naming option is now always generated (with a `[series]` placeholder preview) so the user can see it's available and provide a series name. The `download_book` description now explicitly instructs the agent to ask "is this book part of a series?" when series is missing. The `confirm_book` description clarifies that `option_id="series"` is always valid when author+title are available — pass the user-provided series name and index, and the server builds `Author/Series/Title/` and writes the series to the EPUB's OPF.
- **Frontend contract tests:** Go contract tests in `server/contract_test.go` verify that `EPUBMetadata`, `RenamePromptResponse`, `StagedBookSummary`, and `StagedBookResumeResponse` serialize to JSON field names matching the frontend's TypeScript types. Catches field name drift between backend and frontend (the exact class of bug from the PascalCase → lowercase rename).
- **Vitest for Vue components:** Set up vitest in `server/app/` with 8 tests covering the metadata field access pattern in `RenameModal.vue` and `StagedRenameModal.vue`. Includes a regression guard that verifies PascalCase field names would NOT populate the edit refs. Run with `npm --prefix server/app run test`.

### Improved

- **MCP response token efficiency:** Removed redundant summary text from `search_books`, `list_search_results`, and `download_book` responses — the JSON is self-describing (includes `total`, `truncated`, `has_more`, `staged_id`), so the prepended natural-language summaries were duplicating information and wasting ~150 tokens per call. Responses are now pure JSON.
- **MCP tool descriptions tightened:** The `download_book` CRITICAL block is now ~70 tokens (down from ~150) with the same behavioral instructions.
- **MCP `download_book` stronger agent guidance:** The `download_book` tool description now explicitly instructs the agent to ask about each metadata field individually (author, title, series, series_index) and offer to clear wrong fields via `clear_series`/`clear_series_index` rather than just presenting save format options.
- **EPUBMetadata JSON fields:** Added `omitempty` tags to `Series` and `SeriesIndex` so empty fields are no longer serialized as `"series":"","series_index":""`. Changed JSON field names from PascalCase (`Author`, `Title`, `Series`, `SeriesIndex`) to lowercase (`author`, `title`, `series`, `series_index`) for consistency with the rest of the MCP API. Web UI TypeScript types and Vue components updated to match.
- **Option `isOrganized` field:** Added `omitempty` so `"isOrganized":false` is no longer serialized on non-organized options.
- **MCP `stagedBookResponse`:** Dropped `replace_space` from the agent-facing response — it's internal config the agent never uses.
- **MCP `has_more` field:** Added `omitempty` to `paginatedSearchResponse.has_more` so `"has_more":false` is no longer serialized on the last page of results.
- **MCP search shows 20 results inline:** `search_books` now returns the top 20 ranked results (up from 10), so broad queries like "Hobbit" show more variants without needing a second call.
- **MCP `list_search_results` pagination:** `list_search_results` now accepts `offset` (default 0) and `limit` (default 20, max 50) parameters instead of dumping the full result set. The response includes `total`, `offset`, `limit`, and `has_more` so the agent can page through results naturally.
- **MCP search titles cleaned:** IRC file annotations (e.g. `(retail)`, `(epub)`, `(illus)`, `(v5)`, `(kepub)`, `(unabridged)`) and trailing file extensions are now stripped from displayed titles for readability. "The Hobbit (illus) (retail) (epub)" displays as "The Hobbit". Edition years like `(2011)` and series info like `[Series 01]` are preserved. The `dl` download string is never affected.
- **MCP search ranking boosts clean titles:** Titles with no IRC annotations get a +3 relevance bonus, so "The Hobbit" ranks above "The Hobbit (illus) (retail) (epub)" when all else is equal.
- **MCP tool call logging:** Every MCP tool call (`search_books`, `download_book`, `confirm_book`, `discard_staged`, `list_staged`, `list_servers`, `list_library`, `list_search_results`) now logs an entry and exit line to stderr via `slog`, with the tool name, key arguments, duration, and outcome (result count, staged ID, saved path, or error). Tool-layer errors are now logged server-side at `ERROR` level instead of only being returned to the agent.
- **MCP activity log mirrored to stderr:** The `🤖 MCP` activity lines (search results count, download status, post-processing, staged ID, saved path) are now written to stderr in addition to the web UI activity feed, so `docker logs` shows the full MCP narrative.

## v3.0.45 - 2026-06-21

### Added

- **MCP download→confirm→organize metadata flow:** `download_book` now downloads to a staging area, runs the post-processor, reads EPUB metadata (author/title/series/series_index), and builds rename `options[]` without saving to the library. The agent presents the metadata to the user for confirmation, then calls the new `confirm_book` tool to move the file to its final organized path (with optional EPUB internal metadata rewrite). New `list_staged` and `discard_staged` tools manage pending downloads.
- **MCP search results ranking:** `search_books` now ranks results by relevance (query word matches in author/title, source count, file size) and returns only the top 10 with `total` and `truncated` fields. New `list_search_results` tool returns the full cached result set from the last search.
- **MCP download progress notifications:** `download_book` now sends `notifications/message` SSE events to the client during the download — "DCC transfer started" when the IRC file transfer begins, and "Download complete" when post-processing and metadata extraction finish. This gives the agent real-time feedback instead of a silent blocking call.
- **Shared `staging` package:** download→rename→organize logic extracted from `server/` into a shared `staging/` package imported by both the web server and MCP server — no duplication.

### Changed

- **MCP `search_books` response shape:** now includes `total` (full deduplicated count) and `truncated` (true when more results are available via `list_search_results`).

## v3.0.38 - 2026-06-21

### Changed

- **`moveFile` delegates to `copyFile`** for the cross-device fallback — eliminates duplicated copy logic.
- **`filterByFormat` passthrough removed** — callers use `FilterResults` directly.
- **Dead V1 search parser removed** — `ParseSearch` and `parseLine` deleted from `core/search_parser.go` (unused since V2 was introduced).
- **`keepRunes` helper extracted** — `normalizeAuthor` and `normalizeTitle` in `mcp/tools.go` now share a single rune-filter helper.
- **`fileSizeMB` uses `formatBytes`** — consistent human-readable size output across the codebase.
- **`MockSession.isTrustedServer` no longer allocates** — iterates the package-level `mockServers` var directly instead of calling `Servers()`.
- **Stale `trusted[]` removed from MCP tool description** — `search_books` description no longer documents the removed field.
- **Leaked child contexts removed from client hub** — `startClientHub` no longer creates throwaway `context.WithCancel` children; closing the send channel is sufficient.

## v3.0.37 - 2026-06-21

### Changed

- **MCP transport switched from SSE to StreamableHTTP:** The MCP server now uses the StreamableHTTP transport (`mcp-go v0.55.0`) instead of the older SSE transport. This is compatible with Hermes and other modern MCP clients. The endpoint remains `/mcp` on the same port as the web UI — no separate port or container needed.
- **MCP search results deduplicated and token-optimised:** `search_books` now filters to EPUB format and online (trusted) servers only, then groups results by normalised author+title. Each unique title returns one representative entry (largest file). Server names are hoisted to a top-level `servers[]` array; each book carries an integer index `s` instead of repeating the full server name. This reduces response size dramatically for large IRC result sets.
- **MCP `list_library` now accepts a `query` filter:** Pass a `query` string to `list_library` to filter results by filename substring, avoiding the large responses that occur with full library listings.
- **`MCP_BASE_URL` env var removed:** No longer needed — StreamableHTTP does not require a base URL hint. Remove it from any Docker Compose files.
- **README updated with full MCP documentation:** Added MCP server section covering stdio and HTTP transports, all flags, tool descriptions, Claude Desktop config, Docker setup, and reverse proxy URL pattern.

## v3.0.36 - 2026-06-07

### Fixed

- **Book modal no longer dismisses on backdrop click:** Clicking outside the rename/save dialog no longer accidentally saves the book with the original IRC filename. The modal must now be explicitly dismissed via one of the action buttons.

### Changed

- **Notifications moved to bottom-right:** Download notifications now appear in the bottom-right corner instead of top-center, so they no longer obscure the book you are currently editing.
- **Download banner stays visible during file transfer:** The "waiting for bot" banner no longer disappears when the DCC transfer starts. It transitions to a "Transferring…" state with a shimmer progress bar and spinning indicator until the download completes.

## v3.0.32 - 2026-06-05

### Changed

- **Staged Books: delete button always visible:** The trash icon on staged book rows is now always visible instead of appearing only on hover, making it easier to dismiss books you don't want to save.

## v3.0.29 - 2026-05-23

### Fixed

- **Server list now auto-refreshes every 30 seconds:** The online server count wasn't updating regularly because IRC only sends NAMES list when joining the channel or when users join/quit. Added a background goroutine that requests fresh NAMES from IRC every 30 seconds, ensuring the server list stays current.

### Changed

- New `refreshServerList()` goroutine started with each IRC connection.

## v3.0.26 - 2026-05-22

### Fixed

- **Multiple browser windows now share the same IRC session correctly:** Previously, opening a second browser window would "steal" the session from the first, causing notifications to stop appearing in the first window. Now each session tracks all connected clients and broadcasts notifications to every window/tab.

### Changed

- `session.client` (single pointer) changed to `session.clients` (map of all connected WebSocket clients).
- All notifications now broadcast to all connected clients via `broadcastToClients()`.
- Rename prompts still go to only one client (arbitrary) to avoid duplicate dialogs.

## v3.0.25 - 2026-05-22

### Fixed

- **Server online status now session-scoped with real-time updates:** Previously, the global shared server list could get out of sync when multiple users were connected. Now each session tracks its own IRC server list with a timestamp, and updates are pushed via WebSocket in real-time. The UI shows a "(stale)" indicator when server list data is older than 2 minutes.

### Changed

- `/servers` API endpoint now returns `{servers: string[], timestamp: string, fresh: boolean}` instead of `{elevatedUsers: string[]}`.
- Server list polling interval reduced from 30s to 60s (WebSocket provides real-time updates).
- New WebSocket message type: `SERVER_LIST` — pushed whenever IRC sends a names list update.

## v3.0.18 - 2026-05-15

### Added

- **Staged books list view:** "Process Now" now opens a scrollable pick-list of all staged books (cover, title, author, IRC filename, staged time) instead of auto-queuing them one-by-one.
- Each staged book row has a **Delete** button with an inline confirmation, permanently removing the file from disk and the staging registry.
- Clicking **Save →** on a row opens the rename modal for just that one book; after saving, you return to the updated list.
- Closing the list (backdrop click or X) leaves all books staged for later.
- New backend message types: `GET_STAGED_LIST`, `STAGED_BOOKS_LIST`, `PROCESS_ONE_STAGED`.

### Changed

- `StagedRenameModal` backdrop click now triggers **Save Later** instead of silently dismissing.
- Delete option removed from the rename modal footer — it now lives exclusively on the list view where context is clearer.

## v3.0.15 - 2026-05-15

### Changed

- Author and title filter inputs now have autocorrect, autocomplete, autocapitalize, and spellcheck disabled so mobile/macOS does not mangle author names and book titles while filtering.
- Search bar placeholder now reflects the active search query while results are displayed (e.g. `Showing: "Susanna Clarke" — type to search again`), making it clear which search produced the current results.

### Fixed

- Download button state no longer bleeds between books when switching searches or deleting history items. Virtual list rows are now keyed by book identity (`book.full`) rather than row position, so Vue correctly destroys and recreates rows when the underlying book changes. Applied to both desktop table and mobile cards.

## v3.0.11 - 2026-05-15

### Changed

- Filter bar (server, format, author, title toggles) now mounts immediately when a search is issued, before results arrive. A spinner is shown in the table body while waiting so filters are always accessible.
- History entries no longer serialise full book result arrays to localStorage. Only `query`, `timestamp`, and `timedOut` are persisted, eliminating multi-MB localStorage writes on every search result (results remain available in-memory for the session).

### Fixed

- Eliminated a redundant full-list filter pass that was computing `hiddenBooks` separately from `matchedBooks` on every keystroke.

## v3.0.10 - 2026-05-15

### Added

- Generate silly readable IRC guest names for server clients when `--name` is not provided, with active-connection collision handling.
- Search requests are now queued per-session instead of rejected when the rate limit is active. Submitting multiple searches in quick succession queues them and fires them automatically one at a time with the configured cooldown between each (default 30 s). Queue position and countdown are shown in the UI.

### Changed

- Publish GHCR release images from semver tags only, with pushes to `master` automatically creating the next patch tag before publishing.
- Default search rate limit raised from 10 s to 30 s to reduce IRC bot strain.
- The search box is no longer disabled while a search is in-flight. The full-screen 60 s countdown spinner is replaced with a small non-blocking indicator in the stats bar, so you can keep searching without waiting.

### Fixed

- Download button state now persists correctly across filter and group-toggle changes. Previously, changing a filter could reset a "Downloading…" button back to "Download", or incorrectly mark a different book as already clicked due to virtual-list row recycling.
- Clicking a pending (already-queued) history item no longer re-queues the search — it just switches the view to that item.
- Search results now route to the correct history item even if the user navigated to a different item while waiting for results.

### Changed

- Show non-release builds with their branch or channel name, such as `master 15b38e1`, instead of the generic `dev` label.

## v2.0.2 - 2026-05-08

### Added

- Show release builds as clickable version links to the matching GitHub release notes while keeping dev builds as plain labels.
- Show a compact update indicator next to the UI version when a newer release is available.
- Added a repo-local OpenBooks issue flow skill for issue, branch, PR, changelog, release, and parallel worktree guidance.

### Fixed

- Updated browser favicon assets and metadata to match the bundled Audiobookshelf icon colors.

## v2.0.1 - 2026-05-08

### Fixed

- Improved search result parsing for additional IRC result formats, including Ashurbanipal metadata rows, uppercase extensions, PDB/M4B/OPF formats, filename-only archive rows, and author/title separators without a following space.

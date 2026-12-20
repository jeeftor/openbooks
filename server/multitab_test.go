package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

func websocketURL(httpURL string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http")
}

func registeredClientTotal(srv *server) int {
	srv.clientsMu.RLock()
	defer srv.clientsMu.RUnlock()
	total := 0
	for _, bucket := range srv.clients {
		total += len(bucket)
	}
	return total
}

func waitForCondition(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", description)
}

func readStatusResponse(t *testing.T, conn *websocket.Conn) StatusResponse {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	var msg StatusResponse
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read status response: %v", err)
	}
	return msg
}

// TestSameSessionTabsStayConnected reproduces the multi-tab regression: two
// browser tabs share the OpenBooks cookie and must both remain connected. The
// old client registry treated the second tab as a replacement for the first,
// while the frontend auto-reconnect logic could turn that into a ping-pong loop.
func TestSameSessionTabsStayConnected(t *testing.T) {
	srv := New(Config{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.startClientHub(ctx)

	httpServer := httptest.NewServer(srv.registerRoutes())
	defer httpServer.Close()

	baseWSURL := websocketURL(httpServer.URL) + "/ws"
	dialer := websocket.DefaultDialer

	first, resp, err := dialer.Dial(baseWSURL+"?tab=tab-one", nil)
	if err != nil {
		t.Fatalf("dial first tab: %v", err)
	}
	defer first.Close()

	var openBooksCookie *http.Cookie
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "OpenBooks" {
			openBooksCookie = cookie
			break
		}
	}
	if openBooksCookie == nil {
		t.Fatal("first websocket response did not set the OpenBooks cookie")
	}

	waitForCondition(t, time.Second, "first tab registration", func() bool {
		return registeredClientTotal(srv) == 1
	})

	header := http.Header{}
	header.Add("Cookie", openBooksCookie.String())
	second, _, err := dialer.Dial(baseWSURL+"?tab=tab-two", header)
	if err != nil {
		t.Fatalf("dial second tab with same session cookie: %v", err)
	}
	defer second.Close()

	waitForCondition(t, time.Second, "second tab registration", func() bool {
		return registeredClientTotal(srv) == 2
	})

	// A server-wide broadcast reaches both tabs. Under the old registry the
	// first socket had already been closed as "stale", so this read failed.
	srv.broadcastCh <- newStatusResponse(NOTIFY, "both tabs")
	if msg := readStatusResponse(t, first); msg.Title != "both tabs" {
		t.Fatalf("first tab got broadcast title %q", msg.Title)
	}
	if msg := readStatusResponse(t, second); msg.Title != "both tabs" {
		t.Fatalf("second tab got broadcast title %q", msg.Title)
	}

	// Closing either tab must not close the other one.
	first.Close()
	waitForCondition(t, time.Second, "first tab unregister", func() bool {
		return registeredClientTotal(srv) == 1
	})

	srv.broadcastCh <- newStatusResponse(NOTIFY, "second only")
	if msg := readStatusResponse(t, second); msg.Title != "second only" {
		t.Fatalf("surviving tab got broadcast title %q", msg.Title)
	}
}

func isNetTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// TestSameTabReconnectReplacesOnlyThatTab verifies the scoped form of the old
// stale-connection cleanup: a reconnecting tab replaces its own dead socket,
// while an unrelated tab sharing the same browser session remains connected.
func TestSameTabReconnectReplacesOnlyThatTab(t *testing.T) {
	srv := New(Config{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.startClientHub(ctx)

	httpServer := httptest.NewServer(srv.registerRoutes())
	defer httpServer.Close()

	baseWSURL := websocketURL(httpServer.URL) + "/ws"
	dialer := websocket.DefaultDialer

	original, resp, err := dialer.Dial(baseWSURL+"?tab=tab-one", nil)
	if err != nil {
		t.Fatalf("dial original tab: %v", err)
	}
	defer original.Close()

	var openBooksCookie *http.Cookie
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "OpenBooks" {
			openBooksCookie = cookie
			break
		}
	}
	if openBooksCookie == nil {
		t.Fatal("first websocket response did not set the OpenBooks cookie")
	}

	header := http.Header{}
	header.Add("Cookie", openBooksCookie.String())
	other, _, err := dialer.Dial(baseWSURL+"?tab=tab-two", header)
	if err != nil {
		t.Fatalf("dial unrelated tab: %v", err)
	}
	defer other.Close()

	waitForCondition(t, time.Second, "two tab registrations", func() bool {
		return registeredClientTotal(srv) == 2
	})

	replacement, _, err := dialer.Dial(baseWSURL+"?tab=tab-one", header)
	if err != nil {
		t.Fatalf("dial same-tab replacement: %v", err)
	}
	defer replacement.Close()

	// The original socket for tab-one is stale and must close. A healthy but
	// otherwise silent socket would reach this deadline instead.
	original.SetReadDeadline(time.Now().Add(time.Second))
	var ignored interface{}
	err = original.ReadJSON(&ignored)
	if err == nil || isNetTimeout(err) {
		t.Fatalf("original same-tab socket was not replaced; read err=%v", err)
	}

	waitForCondition(t, time.Second, "replacement registration", func() bool {
		return registeredClientTotal(srv) == 2
	})

	// The unrelated tab and the replacement both remain connected.
	srv.broadcastCh <- newStatusResponse(NOTIFY, "after reconnect")
	if msg := readStatusResponse(t, other); msg.Title != "after reconnect" {
		t.Fatalf("unrelated tab got broadcast title %q", msg.Title)
	}
	if msg := readStatusResponse(t, replacement); msg.Title != "after reconnect" {
		t.Fatalf("replacement tab got broadcast title %q", msg.Title)
	}
}

func newMultiTabTestClient(sessionID uuid.UUID, tabID string) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{
		uuid:          sessionID,
		tabID:         tabID,
		send:          make(chan interface{}, 4),
		ctx:           ctx,
		cancel:        cancel,
		renameConfirm: make(chan RenameChoice, 1),
	}
}

func readClientMessage(t *testing.T, c *Client) interface{} {
	t.Helper()
	select {
	case msg := <-c.send:
		return msg
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for client message")
		return nil
	}
}

func assertNoClientMessage(t *testing.T, c *Client) {
	t.Helper()
	select {
	case msg := <-c.send:
		t.Fatalf("unexpected client message: %v", msg)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSearchNotificationsStayWithOriginatingTab(t *testing.T) {
	sessionID := uuid.New()
	sess := newSession("test")
	owner := newMultiTabTestClient(sessionID, "tab-one")
	other := newMultiTabTestClient(sessionID, "tab-two")
	sess.attachClient(owner)
	sess.attachClient(other)

	if !sess.sendToTabOwner(owner, "search progress") {
		t.Fatal("expected search notification to be sent")
	}
	if got := readClientMessage(t, owner); got != "search progress" {
		t.Fatalf("owner got %v", got)
	}
	assertNoClientMessage(t, other)

	// An unrelated open tab is not a valid recipient for search state once the
	// owner disconnects.
	sess.detachClient(owner)
	if sess.sendToTabOwner(owner, "late search results") {
		t.Fatal("search notification should not fall back to an unrelated tab")
	}
	assertNoClientMessage(t, other)

	// A replacement connection with the same tab ID is the same logical owner,
	// so automatic reconnects can still receive their in-flight search results.
	reconnected := newMultiTabTestClient(sessionID, "tab-one")
	sess.attachClient(reconnected)
	if !sess.sendToTabOwner(owner, "late search results") {
		t.Fatal("expected search notification to reach same-tab reconnect")
	}
	if got := readClientMessage(t, reconnected); got != "late search results" {
		t.Fatalf("reconnected owner got %v", got)
	}
	assertNoClientMessage(t, other)
}

func TestDownloadOwnershipFallsBackAcrossTabs(t *testing.T) {
	sessionID := uuid.New()
	sess := newSession("test")
	owner := newMultiTabTestClient(sessionID, "tab-one")
	other := newMultiTabTestClient(sessionID, "tab-two")
	sess.attachClient(owner)
	sess.attachClient(other)

	if target := sendToOwnerOrFallback(sess, owner, "download progress"); target != owner {
		t.Fatalf("expected owner target, got %v", target)
	}
	if got := readClientMessage(t, owner); got != "download progress" {
		t.Fatalf("owner got %v", got)
	}
	assertNoClientMessage(t, other)

	// Unlike search state, a completed book still needs an owner. If the original
	// tab is gone, another tab in the same browser session may handle it.
	sess.detachClient(owner)
	if target := sendToOwnerOrFallback(sess, owner, "rename needed"); target != other {
		t.Fatalf("expected fallback target other tab, got %v", target)
	}
	if got := readClientMessage(t, other); got != "rename needed" {
		t.Fatalf("fallback tab got %v", got)
	}

	// Slot-handle ownership is sticky after fallback: with multiple surviving
	// tabs, lifecycle messages must not scatter randomly between them.
	third := newMultiTabTestClient(sessionID, "tab-three")
	sess.attachClient(third)
	handle := newSharedSlotHandle(sess, owner, nil)
	firstTarget := handle.notify("first fallback event")
	secondTarget := handle.notify("second fallback event")
	if firstTarget == nil || firstTarget != secondTarget {
		t.Fatalf("fallback ownership was not sticky: first=%v second=%v", firstTarget, secondTarget)
	}
}

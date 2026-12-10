package caddy_anycable

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anycable/anycable-go/config"
	"github.com/anycable/anycable-go/sse"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/gorilla/websocket"
)

// Caddy middleware such as `encode` (which since Caddy 2.11.8 wraps every
// response) hands later handlers a wrapper that only exposes Unwrap(), not
// http.Hijacker or http.Flusher. AnyCable's handlers assert those interfaces
// directly, so the handler must still work behind such a wrapper.
func newWrappedServer(t *testing.T) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{}
	handler := &AnyCableHandler{
		wsHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return // Upgrade already answered with an error status
			}
			defer conn.Close()
			_ = conn.WriteMessage(websocket.TextMessage, []byte("welcome"))
		}),
		sseHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			flusher, ok := w.(http.Flusher)
			if !ok {
				http.Error(w, "no flusher", http.StatusNotImplemented)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: hello\n\n"))
			flusher.Flush()
		}),
		config: &config.Config{Path: []string{"/cable"}, SSE: sse.Config{Enabled: true, Path: "/events"}},
	}
	next := caddyhttp.HandlerFunc(func(http.ResponseWriter, *http.Request) error { return nil })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrapped := &caddyhttp.ResponseWriterWrapper{ResponseWriter: w}
		if err := handler.ServeHTTP(wrapped, r, next); err != nil {
			t.Errorf("ServeHTTP: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWebSocketBehindWrappedWriter(t *testing.T) {
	srv := newWrappedServer(t)
	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/cable", nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial failed (status %d): %v", status, err)
	}
	defer conn.Close()
	_, msg, err := conn.ReadMessage()
	if err != nil || string(msg) != "welcome" {
		t.Fatalf("got %q, %v; want welcome", msg, err)
	}
}

func TestSSEBehindWrappedWriter(t *testing.T) {
	srv := newWrappedServer(t)
	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

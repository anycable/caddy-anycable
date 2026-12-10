package caddy_anycable

import (
	"bufio"
	"net"
	"net/http"
)

// controllerWriter exposes http.Hijacker and http.Flusher on a ResponseWriter
// that only offers them through Unwrap(), as Caddy's middleware wrappers do
// (e.g. `encode`, which wraps every response since Caddy 2.11.8).
// AnyCable's WebSocket upgrader and SSE handler type-assert these interfaces
// directly, so without this they answer 500 and 501 behind such middleware.
// Writes still go through the wrapped writer; only Hijack and Flush are
// resolved via http.ResponseController, which walks the Unwrap() chain.
type controllerWriter struct {
	http.ResponseWriter
	rc *http.ResponseController
}

func newControllerWriter(w http.ResponseWriter) *controllerWriter {
	return &controllerWriter{ResponseWriter: w, rc: http.NewResponseController(w)}
}

func (w *controllerWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.rc.Hijack()
}

func (w *controllerWriter) Flush() {
	_ = w.rc.Flush()
}

func (w *controllerWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

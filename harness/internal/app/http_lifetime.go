package app

import (
	"net/http"
	"sync"
)

// Drain closes admission before waiting; no handler can appear after the empty
// observation. Closing a socket alone does not prove its handler has returned.
type httpLifetime struct {
	next     http.Handler
	mu       sync.Mutex
	active   int
	draining bool
	joined   chan struct{}
}

func newHTTPLifetime(next http.Handler) *httpLifetime {
	return &httpLifetime{next: next, joined: make(chan struct{})}
}
func (h *httpLifetime) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.draining {
		h.mu.Unlock()
		http.Error(w, "daemon draining", http.StatusServiceUnavailable)
		return
	}
	h.active++
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.active--
		if h.draining && h.active == 0 {
			close(h.joined)
		}
	}()
	h.next.ServeHTTP(w, r)
}
func (h *httpLifetime) drain() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.draining {
		h.draining = true
		if h.active == 0 {
			close(h.joined)
		}
	}
	return h.joined
}

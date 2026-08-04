// Package sse implements a lightweight server-sent events hub for streaming
// deployment logs to the web UI.
package sse

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

type subscriber struct {
	ch   chan domain.LogLine
	done chan struct{}
}

// Hub fans log lines out to subscribers per deployment.
type Hub struct {
	mu   sync.RWMutex
	subs map[int64]map[chan domain.LogLine]*subscriber
	log  *slog.Logger
}

// NewHub creates an SSE hub.
func NewHub(log *slog.Logger) *Hub {
	return &Hub{subs: map[int64]map[chan domain.LogLine]*subscriber{}, log: log}
}

// Subscribe registers a new subscriber for a deployment and returns the
// channel of lines plus a cancel func the client calls when leaving.
func (h *Hub) Subscribe(deploymentID int64) (<-chan domain.LogLine, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan domain.LogLine, 256)
	done := make(chan struct{})
	s := &subscriber{ch: ch, done: done}
	if h.subs[deploymentID] == nil {
		h.subs[deploymentID] = map[chan domain.LogLine]*subscriber{}
	}
	h.subs[deploymentID][ch] = s

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if m, ok := h.subs[deploymentID]; ok {
				delete(m, ch)
				if len(m) == 0 {
					delete(h.subs, deploymentID)
				}
			}
			close(done)
		})
	}
	go func() {
		<-done
	}()
	return ch, cancel
}

// Publish broadcasts a log line to all subscribers of the deployment.
func (h *Hub) Publish(line domain.LogLine) {
	h.mu.RLock()
	m, ok := h.subs[line.DeploymentID]
	if !ok || len(m) == 0 {
		h.mu.RUnlock()
		return
	}
	targets := make([]*subscriber, 0, len(m))
	for _, s := range m {
		targets = append(targets, s)
	}
	h.mu.RUnlock()
	for _, s := range targets {
		select {
		case s.ch <- line:
		default:
			// slow consumer: drop the line rather than block the pipeline
		}
	}
}

// ServeHTTP implements the SSE endpoint for a deployment.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	deploymentID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || deploymentID == 0 {
		http.Error(w, `{"error":"missing deployment id"}`, http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := h.Subscribe(deploymentID)
	defer cancel()

	for {
		select {
		case <-r.Context().Done():
			return
		case line, ok := <-ch:
			if !ok {
				return
			}
			var payload []byte
			payload, err := json.Marshal(line)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
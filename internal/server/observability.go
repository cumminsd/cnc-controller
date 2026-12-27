package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// LogEntry represents a recent structured log record captured for diagnostics export.
type LogEntry struct {
	Time    time.Time      `json:"time"`
	Level   string         `json:"level"`
	Message string         `json:"message"`
	Attrs   map[string]any `json:"attrs,omitempty"`
}

// LogRingHandler wraps an slog.Handler and keeps the most recent N log entries in memory.
type LogRingHandler struct {
	next slog.Handler
	mu   *sync.Mutex
	buf  *[]LogEntry
	cap  int
}

// NewLogRingHandler wraps next and retains up to capacity recent entries.
func NewLogRingHandler(next slog.Handler, capacity int) *LogRingHandler {
	if capacity <= 0 {
		capacity = 100
	}
	entries := make([]LogEntry, 0, capacity)
	return &LogRingHandler{
		next: next,
		mu:   &sync.Mutex{},
		buf:  &entries,
		cap:  capacity,
	}
}

func (h *LogRingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *LogRingHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make(map[string]any)
	r.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})
	entry := LogEntry{
		Time:    r.Time,
		Level:   r.Level.String(),
		Message: r.Message,
	}
	if len(attrs) > 0 {
		entry.Attrs = attrs
	}
	h.mu.Lock()
	if len(*h.buf) >= h.cap {
		copy(*h.buf, (*h.buf)[1:])
		(*h.buf)[len(*h.buf)-1] = entry
	} else {
		*h.buf = append(*h.buf, entry)
	}
	h.mu.Unlock()
	return h.next.Handle(ctx, r)
}

func (h *LogRingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &LogRingHandler{next: h.next.WithAttrs(attrs), mu: h.mu, buf: h.buf, cap: h.cap}
}

func (h *LogRingHandler) WithGroup(name string) slog.Handler {
	return &LogRingHandler{next: h.next.WithGroup(name), mu: h.mu, buf: h.buf, cap: h.cap}
}

// Entries returns a copy of the retained log entries.
func (h *LogRingHandler) Entries() []LogEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]LogEntry, len(*h.buf))
	copy(out, *h.buf)
	return out
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

var reqCounter atomic.Uint64

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("http handler panic",
					"method", r.Method,
					"path", r.URL.Path,
					"panic", fmt.Sprintf("%v", rec),
					"stack", string(debug.Stack()),
				)
				writeErr(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requestLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		reqID := reqCounter.Add(1)
		next.ServeHTTP(sr, r)

		if strings.HasPrefix(r.URL.Path, "/api/") && (r.Method != http.MethodGet || sr.status >= 400) {
			durMs := time.Since(start).Milliseconds()
			if sr.status >= 500 {
				s.logger.Error("http request", "reqId", reqID, "method", r.Method, "path", r.URL.Path, "status", sr.status, "durationMs", durMs)
			} else if sr.status >= 400 {
				s.logger.Warn("http request", "reqId", reqID, "method", r.Method, "path", r.URL.Path, "status", sr.status, "durationMs", durMs)
			} else {
				s.logger.Info("http request", "reqId", reqID, "method", r.Method, "path", r.URL.Path, "status", sr.status, "durationMs", durMs)
			}
		}
	})
}

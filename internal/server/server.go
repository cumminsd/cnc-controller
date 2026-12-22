package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
)

// Config holds required dependencies for the embedded HTTP/WebSocket server.
type Config struct {
	Addr    string
	Version string
	Assets  fs.FS
}

// Server serves the CNC controller API and static web UI.
type Server struct {
	cfg Config
	mux *http.ServeMux
}

// New validates Config and constructs a Server.
func New(cfg Config) (*Server, error) {
	if cfg.Version == "" {
		return nil, fmt.Errorf("server version is required")
	}
	if cfg.Addr == "" {
		return nil, fmt.Errorf("server listen addr is required")
	}
	if cfg.Assets == nil {
		return nil, fmt.Errorf("server static assets fs is required")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":  "ok",
			"version": cfg.Version,
		})
	})
	mux.Handle("GET /", http.FileServerFS(cfg.Assets))

	return &Server{cfg: cfg, mux: mux}, nil
}

// Handler returns the configured HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// ListenAndServe starts the HTTP server on the configured address.
func (s *Server) ListenAndServe() error {
	return http.ListenAndServe(s.cfg.Addr, s.mux)
}

package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/cumminsd/cnc-controller/internal/server"
)

func TestNewServerFailsFastOnMissingConfig(t *testing.T) {
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}}

	if _, err := server.New(server.Config{Addr: ":8080", Assets: assets}); err == nil {
		t.Fatal("expected error when Version is empty")
	}
	if _, err := server.New(server.Config{Version: "0.1.0-dev", Assets: assets}); err == nil {
		t.Fatal("expected error when Addr is empty")
	}
	if _, err := server.New(server.Config{Version: "0.1.0-dev", Addr: ":8080"}); err == nil {
		t.Fatal("expected error when Assets is nil")
	}
}

func TestHealthEndpoint(t *testing.T) {
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}}
	srv, err := server.New(server.Config{
		Addr:    "127.0.0.1:0",
		Version: "0.1.0-dev",
		Assets:  assets,
	})
	if err != nil {
		t.Fatalf("server.New() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/health status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["status"] != "ok" || body["version"] != "0.1.0-dev" {
		t.Fatalf("unexpected health payload: %+v", body)
	}
}

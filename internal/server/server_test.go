package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/cumminsd/cnc-controller/internal/server"
)

func newTestServer(t *testing.T) *server.Server {
	t.Helper()
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}}
	srv, err := server.New(server.Config{
		Addr:      "127.0.0.1:0",
		Version:   "0.1.0-dev",
		Assets:    assets,
		ListPorts: func() ([]string, error) { return []string{"/dev/ttyUSB0"}, nil },
	})
	if err != nil {
		t.Fatalf("server.New() error = %v", err)
	}
	return srv
}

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

func TestHealthAndPortsEndpoints(t *testing.T) {
	srv := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/health status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if body["status"] != "ok" || body["version"] != "0.1.0-dev" {
		t.Fatalf("unexpected health payload: %+v", body)
	}

	reqPorts := httptest.NewRequest(http.MethodGet, "/api/ports", nil)
	recPorts := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recPorts, reqPorts)
	if recPorts.Code != http.StatusOK {
		t.Fatalf("GET /api/ports status = %d, want 200", recPorts.Code)
	}
}

func TestParseAndSimulateEndpoint(t *testing.T) {
	srv := newTestServer(t)

	payload := `{
		"gcode": "G21 G90\nG0 X0 Y0 Z5\nG1 Z-2 F200\nG1 X20 Y20 F600\n",
		"stock": {"widthX": 50, "depthY": 50, "heightZ": 10, "resolutionMm": 2},
		"toolRadiusMm": 3.0,
		"limits": {"enabled": true, "min": {"x": 0, "y": 0, "z": -50}, "max": {"x": 100, "y": 100, "z": 10}}
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/gcode/parse", bytes.NewBufferString(payload))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/gcode/parse status = %d, body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		BoundsOK   bool   `json:"boundsOk"`
		BoundsErr  string `json:"boundsError"`
		Simulation struct {
			Cols      int   `json:"cols"`
			Rows      int   `json:"rows"`
			Toolpaths []any `json:"toolpaths"`
		} `json:"simulation"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode parse response: %v", err)
	}
	if !resp.BoundsOK {
		t.Fatalf("expected boundsOk=true, got err=%s", resp.BoundsErr)
	}
	if resp.Simulation.Cols == 0 || len(resp.Simulation.Toolpaths) != 3 {
		t.Fatalf("unexpected simulation response: %+v", resp.Simulation)
	}
}

func TestMachineEndpointsRejectWhenDisconnected(t *testing.T) {
	srv := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/machine/realtime", bytes.NewBufferString(`{"sessionId":"s1","cmd":"!"}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when machine disconnected, got %d", rec.Code)
	}
}

func TestRecoverGCodeEndpoint(t *testing.T) {
	srv := newTestServer(t)

	payload := `{"gcode":"G21 G90\nS10000 M3\nG0 X10 Y20\nG1 Z-2 F300\nG1 X50 Y60\n","targetLine":5,"safeZ":12}`
	req := httptest.NewRequest(http.MethodPost, "/api/gcode/recover", bytes.NewBufferString(payload))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/gcode/recover status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

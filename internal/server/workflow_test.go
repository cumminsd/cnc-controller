package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/grblsim"
	"github.com/cumminsd/cnc-controller/internal/macro"
	"github.com/cumminsd/cnc-controller/internal/server"
	"github.com/cumminsd/cnc-controller/internal/stats"
)

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWorkflowConnectedMachineProbingHeightMapRemoteAndStats(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	sim := grblsim.New(grblsim.Config{
		TickInterval:  5 * time.Millisecond,
		SpeedPct:      500,
		ProbeSurfaceZ: -5.0,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	tmp := t.TempDir()
	macroStore, err := macro.NewFileStore(filepath.Join(tmp, "macros.json"))
	if err != nil {
		t.Fatal(err)
	}
	statsStore, err := stats.NewFileStore(filepath.Join(tmp, "stats.json"))
	if err != nil {
		t.Fatal(err)
	}

	srv, err := server.New(server.Config{
		Addr:      "127.0.0.1:8080",
		Version:   "0.1.0-test",
		Assets:    fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}},
		Macros:    macroStore,
		Stats:     statsStore,
		DialTCP:   controller.OpenTCP,
		ListPorts: func() ([]string, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Connect to virtual GRBL simulator
	rec := doJSON(t, h, http.MethodPost, "/api/machine/connect", map[string]any{
		"sessionId": "s-e2e",
		"kind":      "tcp",
		"target":    ln.Addr().String(),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("connect failed (%d): %s", rec.Code, rec.Body.String())
	}
	defer func() {
		_ = doJSON(t, h, http.MethodPost, "/api/machine/disconnect", map[string]any{"sessionId": "s-e2e"})
	}()

	// 2. Macros CRUD
	rec = doJSON(t, h, http.MethodGet, "/api/macros", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Home") {
		t.Fatalf("GET /api/macros failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/macros", map[string]any{
		"id": "test-m", "name": "Test Macro", "gcode": "G90 G0 X0 Y0",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/macros failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodDelete, "/api/macros/test-m", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/macros failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. MDI, Jog, Overrides, Remote Actions
	for _, ep := range []struct {
		path string
		body any
	}{
		{"/api/machine/mdi", map[string]any{"sessionId": "s-e2e", "command": "G90 G0 Z5"}},
		{"/api/machine/jog", map[string]any{"sessionId": "s-e2e", "x": 1, "y": 1, "a": 15, "feed": 1200}},
		{"/api/machine/realtime", map[string]any{"sessionId": "s-e2e", "cmd": "feed+10"}},
		{"/api/machine/realtime", map[string]any{"sessionId": "s-e2e", "cmd": "jog-cancel"}},
		{"/api/remote/action", map[string]any{"sessionId": "s-e2e", "action": "jog-a+", "stepMm": 5}},
		{"/api/remote/action", map[string]any{"sessionId": "s-e2e", "action": "zero-all"}},
		{"/api/machine/trace-outline", map[string]any{
			"sessionId": "s-e2e",
			"config":    map[string]any{"minX": 0, "minY": 0, "maxX": 20, "maxY": 20, "safeZ": 5, "feedMmPerMin": 1200},
		}},
	} {
		r := doJSON(t, h, http.MethodPost, ep.path, ep.body)
		if r.Code != http.StatusOK {
			t.Fatalf("POST %s failed (%d): %s", ep.path, r.Code, r.Body.String())
		}
	}

	// 4. Probing workflows (Z, Corner, Bore, Rotary)
	rec = doJSON(t, h, http.MethodPost, "/api/machine/mdi", map[string]any{"sessionId": "s-e2e", "command": "G90 G0 Z0"})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/machine/probe-z", map[string]any{
		"sessionId": "s-e2e",
		"config":    map[string]any{"maxTravelMm": 15, "feedMmPerMin": 100, "plateThickness": 12.7, "retractMm": 5},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("probe-z failed (%d): %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/machine/probe-corner", map[string]any{
		"sessionId": "s-e2e",
		"config":    map[string]any{"corner": "BL", "probeDiameterMm": 6, "plateThicknessXy": 10, "plateThicknessZ": 12.7, "maxTravelMm": 20, "feedMmPerMin": 100, "includeZ": false},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("probe-corner failed (%d): %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/machine/probe-bore", map[string]any{
		"sessionId": "s-e2e",
		"config":    map[string]any{"approxDiameterMm": 20, "probeDiameterMm": 6, "maxTravelMm": 25, "feedMmPerMin": 120},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("probe-bore failed (%d): %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/machine/probe-rotary", map[string]any{
		"sessionId": "s-e2e",
		"config":    map[string]any{"approxDiamMm": 30, "probeDiameterMm": 6, "dropZ": 5, "maxTravelMm": 40, "feedMmPerMin": 120},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("probe-rotary failed (%d): %s", rec.Code, rec.Body.String())
	}

	// 5. Height-map probe -> export -> import -> apply
	rec = doJSON(t, h, http.MethodPost, "/api/machine/mdi", map[string]any{"sessionId": "s-e2e", "command": "G90 G0 Z0"})
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/heightmap/probe", map[string]any{
		"sessionId": "s-e2e",
		"config":    map[string]any{"minX": 0, "maxX": 20, "minY": 0, "maxY": 20, "cols": 2, "rows": 2, "safeZ": 2, "maxTravelMm": 15, "feedMmPerMin": 150},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("heightmap/probe failed (%d): %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/api/heightmap/export", nil)
	if rec.Code != http.StatusOK || len(rec.Body.String()) == 0 {
		t.Fatalf("heightmap/export failed: %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPost, "/api/heightmap/import", map[string]any{"xyz": rec.Body.String()})
	if rec.Code != http.StatusOK {
		t.Fatalf("heightmap/import failed (%d): %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/api/heightmap/apply", map[string]any{
		"gcode":        "G21 G90\nG0 Z5\nG1 X0 Y0 Z-1 F400\nG1 X20 Y20 Z-1 F400\nM30\n",
		"segmentMaxMm": 5,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("heightmap/apply failed (%d): %s", rec.Code, rec.Body.String())
	}

	// 6. Remote info, Stats, Diagnostics
	rec = doJSON(t, h, http.MethodGet, "/api/remote/info", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "primaryUrl") {
		t.Fatalf("remote/info failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/api/diagnostics/export", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "0.1.0-test") {
		t.Fatalf("diagnostics/export failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestWorkflow3DMeshTextTransformTileBacklashAndSTLOpen(t *testing.T) {
	tmp := t.TempDir()
	// Create a valid binary STL file on disk to verify handleFileOpen base64 preservation.
	var stlBuf bytes.Buffer
	stlBuf.Write(make([]byte, 80))
	_ = binary.Write(&stlBuf, binary.LittleEndian, uint32(1))
	_ = binary.Write(&stlBuf, binary.LittleEndian, [3]float32{0, 0, 1})
	_ = binary.Write(&stlBuf, binary.LittleEndian, [3]float32{0, 0, 0})
	_ = binary.Write(&stlBuf, binary.LittleEndian, [3]float32{20, 0, 0})
	_ = binary.Write(&stlBuf, binary.LittleEndian, [3]float32{0, 20, 5})
	_ = binary.Write(&stlBuf, binary.LittleEndian, uint16(0))

	stlPath := filepath.Join(tmp, "part.stl")
	if err := os.WriteFile(stlPath, stlBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	srv, err := server.New(server.Config{
		Addr:           "127.0.0.1:0",
		Version:        "0.1.0-test",
		Assets:         fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}},
		OpenFileDialog: func(server.OpenFileOptions) (string, error) { return stlPath, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Open .stl via native dialog -> must return base64, not corrupted UTF-8 string
	rec := doJSON(t, h, http.MethodPost, "/api/files/open", map[string]any{"category": "design"})
	if rec.Code != http.StatusOK {
		t.Fatalf("files/open failed (%d): %s", rec.Code, rec.Body.String())
	}
	var openResp struct {
		Base64 string `json:"base64"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &openResp); err != nil || openResp.Base64 == "" {
		t.Fatalf("expected non-empty base64 for .stl, got %s", rec.Body.String())
	}

	// 2. Import binary STL + generate DropCutter & Waterline
	rec = doJSON(t, h, http.MethodPost, "/api/cam/mesh-import", map[string]any{
		"fileName":   "part.stl",
		"dataBase64": base64.StdEncoding.EncodeToString(stlBuf.Bytes()),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("mesh-import failed (%d): %s", rec.Code, rec.Body.String())
	}
	for _, strat := range []string{"drop-grid", "waterline"} {
		rec = doJSON(t, h, http.MethodPost, "/api/cam/mesh-generate", map[string]any{
			"strategy":     strat,
			"cutter":       map[string]any{"type": "toroidal", "radiusMm": 3, "cornerRadiusMm": 1},
			"stepoverMm":   5,
			"stepdownMm":   2.5,
			"safeZ":        10,
			"feedMmPerMin": 1000,
			"plungeMmMin":  250,
			"spindleRpm":   12000,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("mesh-generate(%s) failed (%d): %s", strat, rec.Code, rec.Body.String())
		}
	}

	// 3. Single-line text + 2D transform + Rotary surfacing + Tile + Backlash
	rec = doJSON(t, h, http.MethodPost, "/api/cam/text", map[string]any{"text": "CNC", "heightMm": 20})
	if rec.Code != http.StatusOK {
		t.Fatalf("cam/text failed (%d): %s", rec.Code, rec.Body.String())
	}
	var txtResp struct {
		Shapes []any `json:"shapes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &txtResp)

	rec = doJSON(t, h, http.MethodPost, "/api/cam/transform", map[string]any{
		"shapes":    txtResp.Shapes,
		"transform": map[string]any{"scaleX": 1.5, "scaleY": 1.5, "rotateDeg": 15, "alignOrigin": true},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cam/transform failed (%d): %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodPost, "/api/cam/rotary-surfacing", map[string]any{
		"config": map[string]any{"lengthXMm": 50, "startDiamMm": 40, "targetDiamMm": 36, "stepdownMm": 2, "stepoverMm": 5, "toolDiamMm": 6, "feedMmPerMin": 800},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "G93") {
		t.Fatalf("rotary-surfacing failed (%d): %s", rec.Code, rec.Body.String())
	}

	sampleNC := "G21 G90\nG0 Z5\nG1 X0 Y0 Z-1 F400\nG1 X100 Y0 F800\nG1 X100 Y100\nG1 X0 Y100\nG1 X0 Y0\nM30\n"
	rec = doJSON(t, h, http.MethodPost, "/api/gcode/tile", map[string]any{
		"gcode":  sampleNC,
		"config": map[string]any{"tileWidthMm": 50, "tileHeightMm": 50, "rezeroOrigin": true},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("gcode/tile failed (%d): %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodPost, "/api/gcode/backlash", map[string]any{
		"gcode":  sampleNC,
		"config": map[string]any{"xMm": 0.2, "yMm": 0.1},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("gcode/backlash failed (%d): %s", rec.Code, rec.Body.String())
	}
}

func TestSessionLockEnforcementAndInputValidation(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	sim := grblsim.New(grblsim.Config{TickInterval: 5 * time.Millisecond, SpeedPct: 500})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go func() { _ = sim.Serve(ctx, ln) }()

	srv, err := server.New(server.Config{
		Addr:      "127.0.0.1:0",
		Version:   "0.1.0-test",
		Assets:    fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}},
		DialTCP:   controller.OpenTCP,
		ListPorts: func() ([]string, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	rec := doJSON(t, h, http.MethodPost, "/api/machine/connect", map[string]any{
		"sessionId": "owner-sess",
		"kind":      "tcp",
		"target":    ln.Addr().String(),
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("connect failed (%d): %s", rec.Code, rec.Body.String())
	}

	// Missing or mismatched sessionId must be rejected on remote/action, sd list, and disconnect.
	if r := doJSON(t, h, http.MethodPost, "/api/remote/action", map[string]any{"action": "zero-all"}); r.Code == http.StatusOK {
		t.Fatalf("expected remote/action without sessionId to be rejected, got 200")
	}
	if r := doJSON(t, h, http.MethodPost, "/api/remote/action", map[string]any{"sessionId": "wrong", "action": "zero-all"}); r.Code == http.StatusOK {
		t.Fatalf("expected remote/action with wrong sessionId to be rejected, got 200")
	}
	if r := doJSON(t, h, http.MethodGet, "/api/machine/sd", nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected GET /api/machine/sd without sessionId to return 403, got %d", r.Code)
	}
	if r := doJSON(t, h, http.MethodPost, "/api/machine/disconnect", map[string]any{"sessionId": "wrong"}); r.Code != http.StatusForbidden {
		t.Fatalf("expected disconnect with wrong sessionId to return 403, got %d", r.Code)
	}

	// Control characters in SD filename must be rejected.
	if r := doJSON(t, h, http.MethodPost, "/api/machine/sd/run", map[string]any{"sessionId": "owner-sess", "file": "job.nc\n$H"}); r.Code != http.StatusBadRequest {
		t.Fatalf("expected sd/run with newline to return 400, got %d", r.Code)
	}

	// Owner session passes SessionLock on SD list (grblsim returns GRBL error:3 for $F) and disconnects cleanly.
	if r := doJSON(t, h, http.MethodGet, "/api/machine/sd?sessionId=owner-sess", nil); r.Code == http.StatusForbidden {
		t.Fatalf("expected GET /api/machine/sd with owner sessionId to pass SessionLock, got 403: %s", r.Body.String())
	}
	if r := doJSON(t, h, http.MethodPost, "/api/machine/disconnect", map[string]any{"sessionId": "owner-sess"}); r.Code != http.StatusOK {
		t.Fatalf("expected disconnect with owner sessionId to return 200, got %d: %s", r.Code, r.Body.String())
	}
}

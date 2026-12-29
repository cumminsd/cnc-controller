package server_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/server"
	"github.com/cumminsd/cnc-controller/internal/tool"
	"github.com/cumminsd/cnc-controller/internal/updater"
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
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if body["status"] != "ok" || body["version"] != "0.1.0-dev" {
		t.Fatalf("unexpected health payload: %+v", body)
	}
	if _, ok := body["machineConnected"].(bool); !ok {
		t.Fatalf("expected machineConnected bool in health payload: %+v", body)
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

func TestCAMImportAndGenerateEndpoints(t *testing.T) {
	srv := newTestServer(t)

	impPayload := `{"format":"svg","content":"<svg width='50mm' height='50mm' viewBox='0 0 50 50'><rect id='r1' x='10' y='10' width='20' height='20'/></svg>"}`
	reqImp := httptest.NewRequest(http.MethodPost, "/api/cam/import", bytes.NewBufferString(impPayload))
	recImp := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recImp, reqImp)
	if recImp.Code != http.StatusOK {
		t.Fatalf("POST /api/cam/import status = %d, body=%s", recImp.Code, recImp.Body.String())
	}

	genPayload := `{
		"job": {
			"safeZ": 10,
			"shapes": [{"id":"r1","closed":true,"points":[{"x":10,"y":10},{"x":30,"y":10},{"x":30,"y":30},{"x":10,"y":30}]}],
			"operations": [{
				"kind": "profile",
				"profileSide": "outside",
				"shapeIds": ["r1"],
				"targetDepthMm": 3,
				"tool": {"number":1,"name":"6mm","type":"flat","diameterMm":6,"stepdownMm":3,"stepoverPct":50,"feedMmPerMin":800,"plungeMmPerMin":200,"spindleRpm":12000}
			}]
		},
		"stock": {"widthX": 60, "depthY": 60, "heightZ": 10, "resolutionMm": 2}
	}`
	reqGen := httptest.NewRequest(http.MethodPost, "/api/cam/generate", bytes.NewBufferString(genPayload))
	recGen := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recGen, reqGen)
	if recGen.Code != http.StatusOK {
		t.Fatalf("POST /api/cam/generate status = %d, body=%s", recGen.Code, recGen.Body.String())
	}
}

func TestToolsEndpoints(t *testing.T) {
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}}
	tools, err := tool.NewFileStore(filepath.Join(t.TempDir(), "tools.json"))
	if err != nil {
		t.Fatalf("tool.NewFileStore() error = %v", err)
	}
	srv, err := server.New(server.Config{
		Addr:    "127.0.0.1:0",
		Version: "0.1.0-dev",
		Assets:  assets,
		Tools:   tools,
	})
	if err != nil {
		t.Fatalf("server.New() error = %v", err)
	}

	reqList := httptest.NewRequest(http.MethodGet, "/api/tools", nil)
	recList := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /api/tools status = %d", recList.Code)
	}

	savePayload := `{"id":"test-endmill","number":90,"name":"Test 4mm","type":"flat","diameterMm":4,"stepdownMm":2,"stepoverPct":45,"feedMmPerMin":900,"plungeMmPerMin":250,"spindleRpm":16000}`
	reqSave := httptest.NewRequest(http.MethodPost, "/api/tools", bytes.NewBufferString(savePayload))
	recSave := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSave, reqSave)
	if recSave.Code != http.StatusOK {
		t.Fatalf("POST /api/tools status = %d, body=%s", recSave.Code, recSave.Body.String())
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/api/tools/test-endmill", nil)
	recDel := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/tools/test-endmill status = %d, body=%s", recDel.Code, recDel.Body.String())
	}
}

func TestInspectGCodeSourceReload(t *testing.T) {
	srv := newTestServer(t)
	srcPath := filepath.Join(t.TempDir(), "sign.svg")
	svgBody := `<svg width="40mm" height="40mm"><rect x="5" y="5" width="30" height="30"/></svg>`
	if err := os.WriteFile(srcPath, []byte(svgBody), 0o644); err != nil {
		t.Fatalf("write svg: %v", err)
	}

	payload, _ := json.Marshal(map[string]string{
		"gcode": "(cnc-controller:generator=cnc-controller 0.1.1-dev)\n(cnc-controller:source=" + srcPath + ")\nG21 G90\nG0 X10 Y10\n",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/gcode/inspect", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/gcode/inspect status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode inspect: %v", err)
	}
	if out["sourceExists"] != true || out["format"] != "svg" || !strings.Contains(out["content"].(string), "<rect") {
		t.Fatalf("unexpected inspect response: %+v", out)
	}
}

func TestFileDialogsAndLastDirMemory(t *testing.T) {
	tmp := t.TempDir()
	jobDir := filepath.Join(tmp, "jobs")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	savePath := filepath.Join(jobDir, "part.nc")

	settings, err := config.NewStore(filepath.Join(tmp, "settings.json"))
	if err != nil {
		t.Fatalf("config.NewStore: %v", err)
	}
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}}

	var seenSaveDir, seenOpenDir string
	srv, err := server.New(server.Config{
		Addr:     "127.0.0.1:0",
		Version:  "0.1.1-dev",
		Assets:   assets,
		Settings: settings,
		SaveFileDialog: func(opts server.SaveFileOptions) (string, error) {
			seenSaveDir = opts.Directory
			return savePath, nil
		},
		OpenFileDialog: func(opts server.OpenFileOptions) (string, error) {
			seenOpenDir = opts.Directory
			return savePath, nil
		},
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	saveReq := `{"category":"gcode","title":"Save G-Code","defaultFilename":"part.nc","content":"G21 G90\nG0 X10\n"}`
	recSave := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSave, httptest.NewRequest(http.MethodPost, "/api/files/save", bytes.NewBufferString(saveReq)))
	if recSave.Code != http.StatusOK {
		t.Fatalf("POST /api/files/save status = %d, body=%s", recSave.Code, recSave.Body.String())
	}
	_ = seenSaveDir

	openReq := `{"category":"gcode","title":"Open G-Code"}`
	recOpen := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOpen, httptest.NewRequest(http.MethodPost, "/api/files/open", bytes.NewBufferString(openReq)))
	if recOpen.Code != http.StatusOK {
		t.Fatalf("POST /api/files/open status = %d, body=%s", recOpen.Code, recOpen.Body.String())
	}
	if seenOpenDir != jobDir {
		t.Fatalf("expected remembered directory %q, got %q", jobDir, seenOpenDir)
	}
}

func TestProjectsSaveAndOpenYAMLAndDiagnostics(t *testing.T) {
	srv := newTestServer(t)

	// Open project from YAML content
	yamlPayload := `{"content":"schemaVersion: 1\nname: TestProj\nstock:\n  shape: rectangle\n  widthX: 150\n  depthY: 120\n  thicknessZ: 12\n  originXy: front-left\n  originZ: top\n"}`
	recOpen := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOpen, httptest.NewRequest(http.MethodPost, "/api/projects/open", bytes.NewBufferString(yamlPayload)))
	if recOpen.Code != http.StatusOK {
		t.Fatalf("POST /api/projects/open status=%d body=%s", recOpen.Code, recOpen.Body.String())
	}
	if !strings.Contains(recOpen.Body.String(), "TestProj") {
		t.Fatalf("expected TestProj in open response: %s", recOpen.Body.String())
	}

	// Diagnostics export includes uptimeSec & goroutines
	recDiag := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recDiag, httptest.NewRequest(http.MethodGet, "/api/diagnostics/export", nil))
	if recDiag.Code != http.StatusOK {
		t.Fatalf("GET /api/diagnostics/export status=%d", recDiag.Code)
	}
	if !strings.Contains(recDiag.Body.String(), `"uptimeSec"`) || !strings.Contains(recDiag.Body.String(), `"goroutines"`) {
		t.Fatalf("expected uptimeSec and goroutines in diagnostics: %s", recDiag.Body.String())
	}
	if recDiag.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options=nosniff, got %q", recDiag.Header().Get("X-Content-Type-Options"))
	}
}

func TestWebSocketOriginCheck(t *testing.T) {
	srv := newTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Cross-origin WebSocket upgrade must be rejected.
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	req.Header.Set("Origin", "https://evil.example.com")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected cross-origin /ws to return 403, got %d", resp.StatusCode)
	}

	// Wails desktop origins must be allowed to upgrade.
	for _, origin := range []string{"wails://wails", "wails://wails.localhost"} {
		wReq, err := http.NewRequest(http.MethodGet, ts.URL+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		wReq.Header.Set("Connection", "Upgrade")
		wReq.Header.Set("Upgrade", "websocket")
		wReq.Header.Set("Sec-WebSocket-Version", "13")
		wReq.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
		wReq.Header.Set("Origin", origin)
		wResp, err := http.DefaultClient.Do(wReq)
		if err != nil {
			t.Fatal(err)
		}
		_ = wResp.Body.Close()
		if wResp.StatusCode != http.StatusSwitchingProtocols {
			t.Fatalf("expected /ws with Origin %q to upgrade (101), got %d", origin, wResp.StatusCode)
		}
	}
}

type mockUpdaterHTTP func(*http.Request) (*http.Response, error)

func (f mockUpdaterHTTP) Do(req *http.Request) (*http.Response, error) { return f(req) }

func TestUpdaterApplyHTTP(t *testing.T) {
	// 1. Unconfigured updater returns 501.
	srvNoUp := newTestServer(t)
	rec := httptest.NewRecorder()
	srvNoUp.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/updater/apply", nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 when updater nil, got %d", rec.Code)
	}

	// 2. Configured updater applies update cleanly.
	newBin := []byte("updated-binary")
	sum := sha256.Sum256(newBin)
	assetName := updater.AssetName(runtime.GOOS, runtime.GOARCH)
	relJSON, _ := json.Marshal(map[string]any{
		"tag_name": "v9.9.9",
		"assets": []map[string]string{
			{"name": assetName, "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v9.9.9/" + assetName},
			{"name": "checksums.txt", "browser_download_url": "https://github.com/cumminsd/cnc-controller/releases/download/v9.9.9/checksums.txt"},
		},
	})
	client := mockUpdaterHTTP(func(req *http.Request) (*http.Response, error) {
		var body []byte
		switch {
		case strings.HasSuffix(req.URL.Path, "/releases/latest"):
			body = relJSON
		case strings.HasSuffix(req.URL.Path, "/checksums.txt"):
			body = []byte(hex.EncodeToString(sum[:]) + "  " + assetName + "\n")
		case strings.HasSuffix(req.URL.Path, "/"+assetName):
			body = newBin
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(bytes.NewReader(nil)), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
	})

	exePath := filepath.Join(t.TempDir(), "cnc-controller")
	_ = os.WriteFile(exePath, []byte("old"), 0o755)
	up, err := updater.New(updater.Config{
		Repo:          "cumminsd/cnc-controller",
		CurrentVer:    "0.1.0",
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		Executable:    exePath,
		HTTP:          client,
		MachineActive: func() bool { return false },
	})
	if err != nil {
		t.Fatal(err)
	}
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>ok</h1>")}}
	srv, err := server.New(server.Config{Addr: "127.0.0.1:0", Version: "0.1.0", Assets: assets, Updater: up})
	if err != nil {
		t.Fatal(err)
	}

	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/updater/apply", nil))
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), `"updated":true`) {
		t.Fatalf("expected 200 updated=true, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestParseGCodeMultiToolSimulation(t *testing.T) {
	srv := newTestServer(t)
	payload, _ := json.Marshal(map[string]any{
		"gcode": "G21 G90\nT1 M6\nG0 X10 Y10 Z5\nG1 Z-2 F200\nG1 X20 F600\nT2 M6\nG0 X30 Y10 Z5\nG1 Z-2 F200\nG1 X40 F600\nM30\n",
		"stock": map[string]any{"widthX": 60, "depthY": 40, "heightZ": 10, "resolutionMm": 1},
		"tool":  map[string]any{"type": "flat", "diameterMm": 3.0},
		"tools": map[string]any{
			"1": map[string]any{"type": "flat", "diameterMm": 3.0},
			"2": map[string]any{"type": "vbit", "diameterMm": 12.7, "angleDeg": 60},
		},
	})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/gcode/parse", bytes.NewReader(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/gcode/parse status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Simulation struct {
			Toolpaths []struct {
				ToolNumber int `json:"toolNumber"`
			} `json:"toolpaths"`
		} `json:"simulation"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	seenT1, seenT2 := false, false
	for _, tp := range out.Simulation.Toolpaths {
		if tp.ToolNumber == 1 {
			seenT1 = true
		}
		if tp.ToolNumber == 2 {
			seenT2 = true
		}
	}
	if !seenT1 || !seenT2 {
		t.Fatalf("expected polylines tagged with toolNumber 1 and 2, got %+v", out.Simulation.Toolpaths)
	}
}

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/cumminsd/cnc-controller/internal/cam"
	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/importer"
	"github.com/cumminsd/cnc-controller/internal/machine"
	"github.com/cumminsd/cnc-controller/internal/profile"
	"github.com/cumminsd/cnc-controller/internal/raster"
	"github.com/cumminsd/cnc-controller/internal/sim"
	"github.com/cumminsd/cnc-controller/internal/tool"
	"github.com/cumminsd/cnc-controller/internal/updater"
)

// Config holds required dependencies for the embedded HTTP/WebSocket server.
type Config struct {
	Addr       string
	Version    string
	Assets     fs.FS
	Settings   *config.Store
	Profiles   profile.Store
	Tools      tool.Store
	Updater    *updater.Updater
	ListPorts  func() ([]string, error)
	DialSerial func(port string, baud int) (controller.Transport, error)
	DialTCP    func(addr string, timeout time.Duration) (controller.Transport, error)
}

// Server serves the CNC controller REST/WebSocket API and static web UI.
type Server struct {
	cfg Config
	mux *http.ServeMux

	mu        sync.Mutex
	ctrl      *controller.Controller
	transport controller.Transport
	cancel    context.CancelFunc

	wsMu    sync.Mutex
	clients map[*websocket.Conn]struct{}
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

	s := &Server{
		cfg:     cfg,
		mux:     http.NewServeMux(),
		clients: make(map[*websocket.Conn]struct{}),
	}
	s.registerRoutes()
	return s, nil
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/updater/check", s.handleUpdaterCheck)
	s.mux.HandleFunc("POST /api/updater/apply", s.handleUpdaterApply)
	s.mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	s.mux.HandleFunc("PUT /api/settings", s.handleUpdateSettings)
	s.mux.HandleFunc("GET /api/ports", s.handlePorts)
	s.mux.HandleFunc("GET /api/profiles", s.handleListProfiles)
	s.mux.HandleFunc("POST /api/profiles", s.handleSaveProfile)
	s.mux.HandleFunc("DELETE /api/profiles/{id}", s.handleDeleteProfile)
	s.mux.HandleFunc("GET /api/tools", s.handleListTools)
	s.mux.HandleFunc("POST /api/tools", s.handleSaveTool)
	s.mux.HandleFunc("DELETE /api/tools/{id}", s.handleDeleteTool)
	s.mux.HandleFunc("POST /api/gcode/parse", s.handleParseGCode)
	s.mux.HandleFunc("POST /api/gcode/recover", s.handleRecoverGCode)
	s.mux.HandleFunc("POST /api/gcode/inspect", s.handleInspectGCode)
	s.mux.HandleFunc("POST /api/cam/import", s.handleCAMImport)
	s.mux.HandleFunc("POST /api/cam/generate", s.handleCAMGenerate)
	s.mux.HandleFunc("POST /api/cam/raster", s.handleCAMRaster)
	s.mux.HandleFunc("POST /api/machine/connect", s.handleConnect)
	s.mux.HandleFunc("POST /api/machine/disconnect", s.handleDisconnect)
	s.mux.HandleFunc("POST /api/machine/realtime", s.handleRealtime)
	s.mux.HandleFunc("POST /api/machine/jog", s.handleJog)
	s.mux.HandleFunc("POST /api/machine/probe-z", s.handleProbeZ)
	s.mux.HandleFunc("POST /api/machine/go-xy-zero", s.handleGoXYZero)
	s.mux.HandleFunc("POST /api/machine/toolchange/resume", s.handleResumeToolChange)
	s.mux.HandleFunc("POST /api/machine/stream", s.handleStream)
	s.mux.HandleFunc("GET /ws", s.handleWS)
	s.mux.Handle("GET /", http.FileServerFS(s.cfg.Assets))
}

// Handler returns the configured HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// ListenAndServe starts the HTTP server on the configured address.
func (s *Server) ListenAndServe() error {
	return http.ListenAndServe(s.cfg.Addr, s.mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": s.cfg.Version,
		"wsAddr":  s.cfg.Addr,
	})
}

// IsMachineActive reports whether a CNC machine is currently connected.
func (s *Server) IsMachineActive() bool {
	return s.activeController() != nil
}

func (s *Server) handleUpdaterCheck(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Updater == nil {
		writeErr(w, http.StatusNotImplemented, "updater not configured")
		return
	}
	info, err := s.cfg.Updater.Check(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleUpdaterApply(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Updater == nil {
		writeErr(w, http.StatusNotImplemented, "updater not configured")
		return
	}
	if s.IsMachineActive() {
		writeErr(w, http.StatusConflict, "cannot update while machine is connected")
		return
	}
	if err := s.cfg.Updater.Apply(r.Context()); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true, "restartRequired": true})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Settings == nil {
		writeJSON(w, http.StatusOK, config.DefaultSettings())
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Settings.Get())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Settings == nil {
		writeErr(w, http.StatusNotImplemented, "settings store not configured")
		return
	}
	var req struct {
		Theme config.Theme `json:"theme"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cur := s.cfg.Settings.Get()
	cur.Theme = req.Theme
	if err := s.cfg.Settings.Update(cur); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cur)
}

func (s *Server) handlePorts(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.ListPorts == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ports": []string{}})
		return
	}
	ports, err := s.cfg.ListPorts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ports": ports})
}

type parseRequest struct {
	GCode        string         `json:"gcode"`
	Stock        sim.Stock      `json:"stock"`
	ToolRadiusMM float64        `json:"toolRadiusMm"`
	Limits       machine.Limits `json:"limits"`
	WCO          machine.Axes   `json:"wco"`
}

func (s *Server) handleParseGCode(w http.ResponseWriter, r *http.Request) {
	var req parseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	prog, err := gcode.Parse(strings.NewReader(req.GCode))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Stock.WidthX <= 0 {
		req.Stock = sim.Stock{WidthX: 200, DepthY: 200, HeightZ: 15, ResolutionMM: 1.0}
	}
	if req.ToolRadiusMM <= 0 {
		req.ToolRadiusMM = 3.175
	}
	simRes, err := sim.Simulate(prog, req.Stock, req.ToolRadiusMM)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	boundsOK := true
	boundsErr := ""
	if err := gcode.CheckBounds(prog, req.Limits, req.WCO); err != nil {
		boundsOK = false
		boundsErr = err.Error()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"program":     prog,
		"simulation":  simRes,
		"boundsOk":    boundsOK,
		"boundsError": boundsErr,
	})
}

type connectRequest struct {
	SessionID string `json:"sessionId"`
	Kind      string `json:"kind"` // "serial" or "tcp"
	Target    string `json:"target"`
	BaudRate  int    `json:"baudRate"`
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req connectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.SessionID == "" {
		writeErr(w, http.StatusBadRequest, "sessionId is required")
		return
	}

	var (
		tr  controller.Transport
		err error
	)
	switch req.Kind {
	case "tcp":
		if s.cfg.DialTCP == nil {
			writeErr(w, http.StatusNotImplemented, "TCP transport not configured")
			return
		}
		tr, err = s.cfg.DialTCP(req.Target, 5*time.Second)
	default:
		if s.cfg.DialSerial == nil {
			writeErr(w, http.StatusNotImplemented, "Serial transport not configured")
			return
		}
		if req.BaudRate <= 0 {
			req.BaudRate = 115200
		}
		tr, err = s.cfg.DialSerial(req.Target, req.BaudRate)
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}

	s.mu.Lock()
	if s.ctrl != nil {
		s.mu.Unlock()
		_ = tr.Close()
		writeErr(w, http.StatusConflict, "machine is already connected")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	ctrl := controller.New(tr)
	if err := ctrl.AcquireLock(req.SessionID); err != nil {
		cancel()
		_ = tr.Close()
		s.mu.Unlock()
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	ctrl.OnEvent(s.broadcastEvent)
	ctrl.Start(ctx)

	// Poll GRBL status periodically while connected so UI DRO stays live.
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = ctrl.SendRealtime("", controller.CmdStatusReport)
			}
		}
	}()

	s.ctrl = ctrl
	s.transport = tr
	s.cancel = cancel
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"connected": true, "state": ctrl.State()})
}

func (s *Server) handleDisconnect(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	if s.transport != nil {
		_ = s.transport.Close()
	}
	s.ctrl = nil
	s.transport = nil
	s.cancel = nil
	s.mu.Unlock()
	s.broadcastEvent(controller.Event{
		Type:  controller.EventStatus,
		State: machine.State{Status: machine.StatusDisconnected},
	})
	writeJSON(w, http.StatusOK, map[string]any{"connected": false})
}

func (s *Server) activeController() *controller.Controller {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctrl
}

func (s *Server) handleRealtime(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Cmd       string `json:"cmd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Cmd) == 0 {
		writeErr(w, http.StatusBadRequest, "sessionId and cmd are required")
		return
	}
	var b byte
	switch req.Cmd {
	case "reset":
		if err := ctrl.SoftReset(req.SessionID); err != nil {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	case "?", "!", "~":
		b = req.Cmd[0]
	default:
		writeErr(w, http.StatusBadRequest, "unsupported realtime command")
		return
	}
	if err := ctrl.SendRealtime(req.SessionID, b); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleJog(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string  `json:"sessionId"`
		X         float64 `json:"x"`
		Y         float64 `json:"y"`
		Z         float64 `json:"z"`
		A         float64 `json:"a"`
		Feed      float64 `json:"feed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Feed <= 0 {
		req.Feed = 1000
	}
	line := fmt.Sprintf("$J=G91 G21 X%.3f Y%.3f Z%.3f A%.3f F%.1f", req.X, req.Y, req.Z, req.A, req.Feed)
	if err := ctrl.StreamLines(r.Context(), req.SessionID, []string{line}); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string   `json:"sessionId"`
		Lines     []string `json:"lines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Lines) == 0 {
		writeErr(w, http.StatusBadRequest, "sessionId and lines are required")
		return
	}
	go func() {
		if err := ctrl.StreamLines(context.Background(), req.SessionID, req.Lines); err != nil {
			s.broadcastEvent(controller.Event{Type: controller.EventError, Message: err.Error()})
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) handleRecoverGCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GCode      string  `json:"gcode"`
		TargetLine int     `json:"targetLine"`
		SafeZ      float64 `json:"safeZ"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	plan, err := gcode.BuildRecoveryHeader(strings.NewReader(req.GCode), req.TargetLine, req.SafeZ)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleProbeZ(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                  `json:"sessionId"`
		Config    controller.ProbeZConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pos, err := ctrl.ProbeZ(r.Context(), req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"probed": pos})
}

func (s *Server) handleGoXYZero(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string  `json:"sessionId"`
		SafeZ     float64 `json:"safeZ"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ctrl.SafeGoToXYZero(r.Context(), req.SessionID, req.SafeZ); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResumeToolChange(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ctrl.ResumeToolChange(req.SessionID); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resumed": true})
}

func (s *Server) handleListProfiles(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Profiles == nil {
		writeJSON(w, http.StatusOK, map[string]any{"profiles": []profile.MachineProfile{}})
		return
	}
	list, err := s.cfg.Profiles.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": list})
}

func (s *Server) handleSaveProfile(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Profiles == nil {
		writeErr(w, http.StatusNotImplemented, "profile store not configured")
		return
	}
	var p profile.MachineProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.cfg.Profiles.Save(p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": p})
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Profiles == nil {
		writeErr(w, http.StatusNotImplemented, "profile store not configured")
		return
	}
	id := r.PathValue("id")
	if err := s.cfg.Profiles.Delete(id); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleListTools(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Tools == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tools": []tool.ToolDefinition{}})
		return
	}
	list, err := s.cfg.Tools.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": list})
}

func (s *Server) handleSaveTool(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Tools == nil {
		writeErr(w, http.StatusNotImplemented, "tool store not configured")
		return
	}
	var tl tool.ToolDefinition
	if err := json.NewDecoder(r.Body).Decode(&tl); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.cfg.Tools.Save(tl); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tool": tl})
}

func (s *Server) handleDeleteTool(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Tools == nil {
		writeErr(w, http.StatusNotImplemented, "tool store not configured")
		return
	}
	id := r.PathValue("id")
	if err := s.cfg.Tools.Delete(id); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleCAMImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Format      string  `json:"format"` // "svg" or "dxf"
		Content     string  `json:"content"`
		DPI         float64 `json:"dpi"`
		UnitScaleMM float64 `json:"unitScaleMm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var (
		doc importer.Document
		err error
	)
	switch strings.ToLower(req.Format) {
	case "svg":
		doc, err = importer.ParseSVG(strings.NewReader(req.Content), importer.SVGOptions{DPI: req.DPI})
	case "dxf":
		doc, err = importer.ParseDXF(strings.NewReader(req.Content), importer.DXFOptions{UnitScaleMM: req.UnitScaleMM})
	default:
		writeErr(w, http.StatusBadRequest, "format must be svg or dxf")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) handleCAMGenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Job        cam.Job   `json:"job"`
		Stock      sim.Stock `json:"stock"`
		SourcePath string    `json:"sourcePath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	nc, err := cam.GenerateGCode(req.Job)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	nc = gcode.FormatHeader(s.cfg.Version, req.SourcePath) + nc
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Stock.WidthX <= 0 {
		req.Stock = sim.Stock{WidthX: 200, DepthY: 200, HeightZ: 15, ResolutionMM: 1.0}
	}
	toolR := req.Job.Operations[0].Tool.DiameterMM * 0.5
	simRes, err := sim.Simulate(prog, req.Stock, toolR)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"program":    prog,
		"simulation": simRes,
	})
}

func (s *Server) handleCAMRaster(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ImageBase64 string           `json:"imageBase64"`
		Options     raster.Options   `json:"options"`
		Job         raster.JobConfig `json:"job"`
		SourcePath  string           `json:"sourcePath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.ImageBase64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid base64 image: "+err.Error())
		return
	}
	hm, err := raster.LoadHeightMap(bytes.NewReader(raw), req.Options)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	nc, err := raster.GenerateGCode(hm, req.Job)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	nc = gcode.FormatHeader(s.cfg.Version, req.SourcePath) + nc
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	stock := sim.Stock{
		WidthX:       hm.WidthMM,
		DepthY:       hm.HeightMM,
		HeightZ:      mathMax(req.Job.MaxDepthMM+2, 12),
		ResolutionMM: mathMax(0.5, mathMax(hm.WidthMM, hm.HeightMM)/200),
	}
	simRes, err := sim.Simulate(prog, stock, req.Job.FinishTool.DiameterMM*0.5)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"program":    prog,
		"simulation": simRes,
	})
}

func (s *Server) handleInspectGCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GCode string `json:"gcode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	meta := gcode.ParseMetadata(strings.NewReader(req.GCode))
	resp := map[string]any{
		"metadata":     meta,
		"sourceExists": false,
	}
	if meta.SourcePath != "" {
		if info, err := os.Stat(meta.SourcePath); err == nil && info.Mode().IsRegular() {
			ext := strings.ToLower(filepath.Ext(meta.SourcePath))
			switch ext {
			case ".svg", ".dxf":
				if data, err := os.ReadFile(meta.SourcePath); err == nil {
					resp["sourceExists"] = true
					resp["format"] = strings.TrimPrefix(ext, ".")
					resp["fileName"] = filepath.Base(meta.SourcePath)
					resp["content"] = string(data)
				}
			case ".png", ".jpg", ".jpeg":
				if data, err := os.ReadFile(meta.SourcePath); err == nil {
					resp["sourceExists"] = true
					resp["format"] = "raster"
					resp["fileName"] = filepath.Base(meta.SourcePath)
					resp["imageBase64"] = base64.StdEncoding.EncodeToString(data)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	s.wsMu.Lock()
	s.clients[conn] = struct{}{}
	s.wsMu.Unlock()

	defer func() {
		s.wsMu.Lock()
		delete(s.clients, conn)
		s.wsMu.Unlock()
		_ = conn.CloseNow()
	}()

	for {
		if _, _, err := conn.Read(r.Context()); err != nil {
			return
		}
	}
}

func (s *Server) broadcastEvent(ev controller.Event) {
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	s.wsMu.Lock()
	conns := make([]*websocket.Conn, 0, len(s.clients))
	for c := range s.clients {
		conns = append(conns, c)
	}
	s.wsMu.Unlock()

	for _, c := range conns {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = c.Write(ctx, websocket.MessageText, payload)
		cancel()
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

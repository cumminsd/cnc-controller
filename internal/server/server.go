package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/cumminsd/cnc-controller/internal/cam"
	"github.com/cumminsd/cnc-controller/internal/cam3d"
	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/heightmap"
	"github.com/cumminsd/cnc-controller/internal/importer"
	"github.com/cumminsd/cnc-controller/internal/machine"
	"github.com/cumminsd/cnc-controller/internal/macro"
	"github.com/cumminsd/cnc-controller/internal/mesh3d"
	"github.com/cumminsd/cnc-controller/internal/profile"
	"github.com/cumminsd/cnc-controller/internal/project"
	"github.com/cumminsd/cnc-controller/internal/raster"
	"github.com/cumminsd/cnc-controller/internal/sim"
	"github.com/cumminsd/cnc-controller/internal/stats"
	"github.com/cumminsd/cnc-controller/internal/tool"
	"github.com/cumminsd/cnc-controller/internal/updater"
)

// FileFilter describes an OS file dialog filter.
type FileFilter struct {
	DisplayName string `json:"displayName"`
	Pattern     string `json:"pattern"`
}

// OpenFileOptions configures a native open-file dialog.
type OpenFileOptions struct {
	Title     string       `json:"title"`
	Directory string       `json:"directory"`
	Filters   []FileFilter `json:"filters"`
}

// SaveFileOptions configures a native save-file dialog.
type SaveFileOptions struct {
	Title           string       `json:"title"`
	Directory       string       `json:"directory"`
	DefaultFilename string       `json:"defaultFilename"`
	Filters         []FileFilter `json:"filters"`
}

// Config holds required dependencies for the embedded HTTP/WebSocket server.
type Config struct {
	Addr           string
	Version        string
	Assets         fs.FS
	Settings       *config.Store
	Profiles       profile.Store
	Tools          tool.Store
	Macros         macro.Store
	Stats          stats.Store
	Updater        *updater.Updater
	ListPorts      func() ([]string, error)
	DialSerial     func(port string, baud int) (controller.Transport, error)
	DialTCP        func(addr string, timeout time.Duration) (controller.Transport, error)
	OpenFileDialog func(OpenFileOptions) (string, error)
	SaveFileDialog func(SaveFileOptions) (string, error)
}

// Server serves the CNC controller REST/WebSocket API and static web UI.
type Server struct {
	cfg Config
	mux *http.ServeMux

	mu              sync.Mutex
	ctrl            *controller.Controller
	transport       controller.Transport
	cancel          context.CancelFunc
	activeSessionID string
	heightMap       *heightmap.Grid
	loadedMesh *mesh3d.Mesh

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
	s.mux.HandleFunc("GET /api/macros", s.handleListMacros)
	s.mux.HandleFunc("POST /api/macros", s.handleSaveMacro)
	s.mux.HandleFunc("DELETE /api/macros/{id}", s.handleDeleteMacro)
	s.mux.HandleFunc("POST /api/gcode/parse", s.handleParseGCode)
	s.mux.HandleFunc("POST /api/gcode/recover", s.handleRecoverGCode)
	s.mux.HandleFunc("POST /api/gcode/inspect", s.handleInspectGCode)
	s.mux.HandleFunc("POST /api/gcode/tile", s.handleTileGCode)
	s.mux.HandleFunc("POST /api/gcode/backlash", s.handleBacklashGCode)
	s.mux.HandleFunc("POST /api/cam/import", s.handleCAMImport)
	s.mux.HandleFunc("POST /api/cam/generate", s.handleCAMGenerate)
	s.mux.HandleFunc("POST /api/cam/raster", s.handleCAMRaster)
	s.mux.HandleFunc("POST /api/cam/transform", s.handleCAMTransform)
	s.mux.HandleFunc("POST /api/cam/text", s.handleCAMText)
	s.mux.HandleFunc("POST /api/cam/mesh-import", s.handleMeshImport)
	s.mux.HandleFunc("POST /api/cam/mesh-generate", s.handleMeshGenerate)
	s.mux.HandleFunc("POST /api/machine/connect", s.handleConnect)
	s.mux.HandleFunc("POST /api/machine/disconnect", s.handleDisconnect)
	s.mux.HandleFunc("POST /api/machine/test-connection", s.handleTestConnection)
	s.mux.HandleFunc("POST /api/machine/realtime", s.handleRealtime)
	s.mux.HandleFunc("POST /api/machine/jog", s.handleJog)
	s.mux.HandleFunc("POST /api/machine/probe-z", s.handleProbeZ)
	s.mux.HandleFunc("POST /api/machine/probe-corner", s.handleProbeCorner)
	s.mux.HandleFunc("POST /api/machine/probe-bore", s.handleProbeBore)
	s.mux.HandleFunc("POST /api/machine/trace-outline", s.handleTraceOutline)
	s.mux.HandleFunc("POST /api/heightmap/probe", s.handleHeightMapProbe)
	s.mux.HandleFunc("GET /api/heightmap", s.handleHeightMapGet)
	s.mux.HandleFunc("POST /api/heightmap/import", s.handleHeightMapImport)
	s.mux.HandleFunc("GET /api/heightmap/export", s.handleHeightMapExport)
	s.mux.HandleFunc("POST /api/heightmap/apply", s.handleHeightMapApply)
	s.mux.HandleFunc("DELETE /api/heightmap", s.handleHeightMapDelete)
	s.mux.HandleFunc("POST /api/machine/go-xy-zero", s.handleGoXYZero)
	s.mux.HandleFunc("POST /api/machine/toolchange/resume", s.handleResumeToolChange)
	s.mux.HandleFunc("POST /api/machine/toolchange/rezero", s.handleReZeroToolChange)
	s.mux.HandleFunc("POST /api/machine/mdi", s.handleMDI)
	s.mux.HandleFunc("POST /api/machine/stream", s.handleStream)
	s.mux.HandleFunc("GET /api/machine/settings", s.handleGetMachineSettings)
	s.mux.HandleFunc("PUT /api/machine/settings", s.handlePutMachineSettings)
	s.mux.HandleFunc("POST /api/machine/detect-limits", s.handleDetectLimits)
	s.mux.HandleFunc("POST /api/machine/probe-rotary", s.handleProbeRotary)
	s.mux.HandleFunc("POST /api/cam/rotary-surfacing", s.handleRotarySurfacing)
	s.mux.HandleFunc("GET /api/stats", s.handleGetStats)
	s.mux.HandleFunc("POST /api/stats/maintenance", s.handleResetMaintenance)
	s.mux.HandleFunc("DELETE /api/stats", s.handleClearStats)
	s.mux.HandleFunc("GET /api/diagnostics/export", s.handleDiagnosticsExport)
	s.mux.HandleFunc("GET /api/remote/info", s.handleRemoteInfo)
	s.mux.HandleFunc("POST /api/remote/action", s.handleRemoteAction)
	s.mux.HandleFunc("GET /api/machine/sd", s.handleSDList)
	s.mux.HandleFunc("POST /api/machine/sd/run", s.handleSDRun)
	s.mux.HandleFunc("POST /api/files/open", s.handleFileOpen)
	s.mux.HandleFunc("POST /api/files/save", s.handleFileSave)
	s.mux.HandleFunc("POST /api/projects/save", s.handleProjectSave)
	s.mux.HandleFunc("POST /api/projects/open", s.handleProjectOpen)
	s.mux.HandleFunc("GET /ws", s.handleWS)
	s.mux.Handle("GET /", http.FileServerFS(s.cfg.Assets))
}

// Handler returns the configured HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// ListenAndServe starts the HTTP server on the configured address.
func (s *Server) ListenAndServe() error {
	srv := &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return srv.ListenAndServe()
}

type compactSimulation struct {
	Stock            sim.Stock          `json:"stock"`
	Cols             int                `json:"cols"`
	Rows             int                `json:"rows"`
	HeightsB64       string             `json:"heightsB64,omitempty"`
	Toolpaths        []sim.Polyline     `json:"toolpaths"`
	GougeWarnings    []sim.GougeWarning `json:"gougeWarnings,omitempty"`
	BreakageWarnings []sim.GougeWarning `json:"breakageWarnings,omitempty"`
	TotalDurationSec float64            `json:"totalDurationSec"`
}

func compactSimPayload(res *sim.Result) compactSimulation {
	if res == nil {
		return compactSimulation{}
	}
	var b64 string
	if len(res.Heights) > 0 {
		raw := make([]byte, len(res.Heights)*4)
		for i, v := range res.Heights {
			binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
		}
		b64 = base64.StdEncoding.EncodeToString(raw)
	}
	return compactSimulation{
		Stock:            res.Stock,
		Cols:             res.Cols,
		Rows:             res.Rows,
		HeightsB64:       b64,
		Toolpaths:        res.Toolpaths,
		GougeWarnings:    res.GougeWarnings,
		BreakageWarnings: res.BreakageWarnings,
		TotalDurationSec: res.TotalDurationSec,
	}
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
	GCode        string          `json:"gcode"`
	Stock        sim.Stock       `json:"stock"`
	ToolRadiusMM float64         `json:"toolRadiusMm"`
	Tool         sim.ToolProfile `json:"tool"`
	Limits       machine.Limits  `json:"limits"`
	WCO          machine.Axes    `json:"wco"`
}

func (s *Server) handleParseGCode(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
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
	tool := req.Tool
	if tool.DiameterMM <= 0 {
		if req.ToolRadiusMM <= 0 {
			req.ToolRadiusMM = 3.175
		}
		tool.DiameterMM = req.ToolRadiusMM * 2.0
		if tool.Type == "" {
			tool.Type = "flat"
		}
	}
	simRes, err := sim.SimulateWithToolContext(r.Context(), prog, req.Stock, tool)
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
		"simulation":  compactSimPayload(simRes),
		"boundsOk":    boundsOK,
		"boundsError": boundsErr,
	})
}

type connectRequest struct {
	SessionID string `json:"sessionId"`
	ProfileID string `json:"profileId,omitempty"`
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
	ctrl.OnEvent(func(ev controller.Event) {
		if ev.Type == controller.EventStatus && ev.State.Status == machine.StatusDisconnected {
			s.mu.Lock()
			if s.ctrl == ctrl {
				if s.cancel != nil {
					s.cancel()
				}
				if s.transport != nil {
					_ = s.transport.Close()
				}
				s.ctrl = nil
				s.transport = nil
				s.cancel = nil
			}
			s.mu.Unlock()
		}
		s.broadcastEvent(ev)
	})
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
				if err := ctrl.SendRealtime("", controller.CmdStatusReport); err != nil {
					_ = tr.Close()
					return
				}
			}
		}
	}()

	s.ctrl = ctrl
	s.transport = tr
	s.cancel = cancel
	s.activeSessionID = req.SessionID
	s.mu.Unlock()

	if s.cfg.Settings != nil {
		baud := req.BaudRate
		if baud <= 0 {
			baud = 115200
		}
		_ = s.cfg.Settings.UpdateLastConnection(&config.LastConnectionSettings{
			ProfileID:   req.ProfileID,
			Kind:        req.Kind,
			Target:      req.Target,
			BaudRate:    baud,
			AutoConnect: true,
		})
	}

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
	if s.cfg.Settings != nil {
		if prev := s.cfg.Settings.Get().LastConnection; prev != nil {
			prevCopy := *prev
			prevCopy.AutoConnect = false
			_ = s.cfg.Settings.UpdateLastConnection(&prevCopy)
		}
	}
	s.broadcastEvent(controller.Event{
		Type:  controller.EventStatus,
		State: machine.State{Status: machine.StatusDisconnected},
	})
	writeJSON(w, http.StatusOK, map[string]any{"connected": false})
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind     string `json:"kind"`
		Target   string `json:"target"`
		BaudRate int    `json:"baudRate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Target) == "" {
		writeErr(w, http.StatusBadRequest, "target port or host is required")
		return
	}
	if s.activeController() != nil {
		if s.cfg.Settings != nil {
			if lc := s.cfg.Settings.Get().LastConnection; lc != nil && lc.Target == req.Target && lc.Kind == req.Kind {
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Already connected to " + req.Target})
				return
			}
		}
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
		tr, err = s.cfg.DialTCP(req.Target, 3*time.Second)
	default:
		if s.cfg.DialSerial == nil {
			writeErr(w, http.StatusNotImplemented, "Serial transport not configured")
			return
		}
		baud := req.BaudRate
		if baud <= 0 {
			baud = 115200
		}
		tr, err = s.cfg.DialSerial(req.Target, baud)
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	defer tr.Close()
	_, _ = tr.Write([]byte{controller.CmdStatusReport})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Connection succeeded (" + req.Target + ")"})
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
	case "jog-cancel":
		b = controller.CmdJogCancel
	case "feed-reset":
		b = controller.CmdFeedReset
	case "feed+10":
		b = controller.CmdFeedCoarseInc
	case "feed-10":
		b = controller.CmdFeedCoarseDec
	case "feed+1":
		b = controller.CmdFeedFineInc
	case "feed-1":
		b = controller.CmdFeedFineDec
	case "rapid-100":
		b = controller.CmdRapidReset
	case "rapid-50":
		b = controller.CmdRapid50
	case "rapid-25":
		b = controller.CmdRapid25
	case "spindle-reset":
		b = controller.CmdSpindleReset
	case "spindle+10":
		b = controller.CmdSpindleCoarseInc
	case "spindle-10":
		b = controller.CmdSpindleCoarseDec
	case "spindle+1":
		b = controller.CmdSpindleFineInc
	case "spindle-1":
		b = controller.CmdSpindleFineDec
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
		FileName  string   `json:"fileName"`
		Lines     []string `json:"lines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Lines) == 0 {
		writeErr(w, http.StatusBadRequest, "sessionId and lines are required")
		return
	}
	go func() {
		started := time.Now()
		err := ctrl.StreamLines(context.Background(), req.SessionID, req.Lines)
		dur := time.Since(started).Seconds()
		status := "completed"
		if err != nil {
			status = "aborted"
			s.broadcastEvent(controller.Event{Type: controller.EventError, Message: err.Error()})
		}
		if s.cfg.Stats != nil {
			fname := req.FileName
			if fname == "" {
				fname = "stream-job.nc"
			}
			_ = s.cfg.Stats.RecordJob(stats.JobEntry{
				FileName:    fname,
				Lines:       len(req.Lines),
				DurationSec: dur,
				Status:      status,
			})
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) handleGetMachineSettings(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	raw, err := ctrl.QuerySettings(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	type settingRow struct {
		ID    int     `json:"id"`
		Value float64 `json:"value"`
		Name  string  `json:"name"`
		Unit  string  `json:"unit,omitempty"`
	}
	ids := make([]int, 0, len(raw))
	for id := range raw {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	rows := make([]settingRow, 0, len(ids))
	for _, id := range ids {
		meta := controller.DescribeSetting(id)
		rows = append(rows, settingRow{
			ID:    id,
			Value: raw[id],
			Name:  meta.Name,
			Unit:  meta.Unit,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": rows})
}

func (s *Server) handlePutMachineSettings(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string             `json:"sessionId"`
		Settings  map[string]float64 `json:"settings"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Settings) == 0 {
		writeErr(w, http.StatusBadRequest, "sessionId and settings map are required")
		return
	}
	ids := make([]int, 0, len(req.Settings))
	parsed := make(map[int]float64, len(req.Settings))
	for k, v := range req.Settings {
		id, err := strconv.Atoi(k)
		if err != nil || id < 0 {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("invalid setting id %q", k))
			return
		}
		ids = append(ids, id)
		parsed[id] = v
	}
	sort.Ints(ids)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	for _, id := range ids {
		if err := ctrl.WriteSetting(ctx, req.SessionID, id, parsed[id]); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": len(ids)})
}

func (s *Server) handleDetectLimits(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                       `json:"sessionId"`
		Config    controller.LimitDetectConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	lim, err := ctrl.DetectLimits(ctx, req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"limits": lim})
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

func (s *Server) handleProbeCorner(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                       `json:"sessionId"`
		Config    controller.ProbeCornerConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pos, err := ctrl.ProbeCorner(r.Context(), req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"probed": pos})
}

func (s *Server) handleProbeBore(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                     `json:"sessionId"`
		Config    controller.ProbeBoreConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ctrl.ProbeBoreCenter(r.Context(), req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTraceOutline(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                        `json:"sessionId"`
		Config    controller.TraceOutlineConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ctrl.TraceOutline(r.Context(), req.SessionID, req.Config); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleHeightMapProbe(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                          `json:"sessionId"`
		Config    controller.HeightMapProbeConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	grid, err := ctrl.ProbeHeightMap(r.Context(), req.SessionID, req.Config, func(done, total int) {
		s.broadcastJSON(map[string]any{
			"type":  "heightmap_progress",
			"done":  done,
			"total": total,
		})
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	s.heightMap = grid
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"grid": grid})
}

func (s *Server) handleHeightMapGet(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	grid := s.heightMap
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"grid": grid})
}

func (s *Server) handleHeightMapImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		XYZ string `json:"xyz"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	grid, err := heightmap.ParseXYZ([]byte(req.XYZ))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	s.heightMap = grid
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"grid": grid})
}

func (s *Server) handleHeightMapExport(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	grid := s.heightMap
	s.mu.Unlock()
	if grid == nil {
		writeErr(w, http.StatusNotFound, "no height-map loaded")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="heightmap.xyz"`)
	_, _ = w.Write(grid.FormatXYZ())
}

func (s *Server) handleHeightMapApply(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	grid := s.heightMap
	s.mu.Unlock()
	if grid == nil {
		writeErr(w, http.StatusBadRequest, "no height-map loaded")
		return
	}
	var req struct {
		GCode        string  `json:"gcode"`
		SegmentMaxMM float64 `json:"segmentMaxMm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	leveled, err := heightmap.ApplyToGCode(req.GCode, grid, req.SegmentMaxMM)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	prog, err := gcode.Parse(strings.NewReader(leveled))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":   leveled,
		"program": prog,
	})
}

func (s *Server) handleHeightMapDelete(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.heightMap = nil
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMeshImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	var fileName string
	var scale float64
	var reader io.Reader

	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/octet-stream") {
		fileName = r.URL.Query().Get("fileName")
		scale, _ = strconv.ParseFloat(r.URL.Query().Get("scale"), 64)
		reader = r.Body
	} else {
		var req struct {
			FileName    string  `json:"fileName"`
			DataBase64  string  `json:"dataBase64"`
			TextContent string  `json:"textContent"`
			Scale       float64 `json:"scale"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		fileName = req.FileName
		scale = req.Scale
		if req.DataBase64 != "" {
			raw, err := base64.StdEncoding.DecodeString(req.DataBase64)
			if err != nil {
				writeErr(w, http.StatusBadRequest, "invalid base64 mesh data: "+err.Error())
				return
			}
			reader = bytes.NewReader(raw)
		} else {
			reader = strings.NewReader(req.TextContent)
		}
	}
	low := strings.ToLower(fileName)
	var m *mesh3d.Mesh
	var err error
	if strings.HasSuffix(low, ".obj") {
		m, err = mesh3d.ParseOBJ(reader)
	} else {
		m, err = mesh3d.ParseSTL(reader)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.NormalizeToWorkOrigin(scale)
	s.mu.Lock()
	s.loadedMesh = m
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"triangleCount": len(m.Triangles),
		"min":           m.Min,
		"max":           m.Max,
	})
}

func (s *Server) handleMeshGenerate(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	m := s.loadedMesh
	s.mu.Unlock()
	if m == nil {
		writeErr(w, http.StatusBadRequest, "no 3D mesh loaded")
		return
	}
	var req struct {
		Strategy     string          `json:"strategy"`
		Cutter       cam3d.Cutter    `json:"cutter"`
		StepoverMM   float64         `json:"stepoverMm"`
		StepdownMM   float64         `json:"stepdownMm"`
		SafeZ        float64         `json:"safeZ"`
		FeedMMPerMin float64         `json:"feedMmPerMin"`
		PlungeMMMin  float64         `json:"plungeMmPerMin"`
		SpindleRPM   float64         `json:"spindleRpm"`
		SourcePath   string          `json:"sourcePath"`
		Transform    cam.Transform2D `json:"transform"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	tr := req.Transform
	if tr.ScaleX != 0 && tr.ScaleX != 1 || tr.RotateDeg != 0 || tr.MirrorX || tr.MirrorY || tr.AlignOrigin || tr.TranslateX != 0 || tr.TranslateY != 0 {
		m = m.Transformed(tr.ScaleX, tr.RotateDeg, tr.MirrorX, tr.MirrorY, tr.AlignOrigin, tr.TranslateX, tr.TranslateY)
	}

	var nc string
	var err error
	if req.Strategy == "waterline" {
		nc, err = cam3d.GenerateWaterlineContext(r.Context(), m, cam3d.WaterlineConfig{
			Cutter:       req.Cutter,
			StepdownMM:   req.StepdownMM,
			SafeZ:        req.SafeZ,
			FeedMMPerMin: req.FeedMMPerMin,
			PlungeMMMin:  req.PlungeMMMin,
			SpindleRPM:   req.SpindleRPM,
		})
	} else {
		pat := cam3d.PatternGrid
		if req.Strategy == "drop-spiral" {
			pat = cam3d.PatternSpiral
		}
		nc, err = cam3d.GenerateDropCutterContext(r.Context(), m, cam3d.DropCutterConfig{
			Cutter:       req.Cutter,
			Pattern:      pat,
			StepoverMM:   req.StepoverMM,
			StepdownMM:   req.StepdownMM,
			SampleStepMM: req.StepoverMM,
			SafeZ:        req.SafeZ,
			FeedMMPerMin: req.FeedMMPerMin,
			PlungeMMMin:  req.PlungeMMMin,
			SpindleRPM:   req.SpindleRPM,
		})
	}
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
	stockW := mathMax(10, m.Max.X-m.Min.X)
	stockD := mathMax(10, m.Max.Y-m.Min.Y)
	stockH := mathMax(5, m.Max.Z-m.Min.Z)
	stock := sim.Stock{
		WidthX:       stockW,
		DepthY:       stockD,
		HeightZ:      stockH,
		ResolutionMM: mathMax(0.5, mathMax(stockW, stockD)/180),
	}
	meshToolType := "flat"
	if req.Cutter.Type == cam3d.CutterSpherical {
		meshToolType = "ball"
	}
	simRes, err := sim.SimulateWithToolContext(r.Context(), prog, stock, sim.ToolProfile{
		Type:       meshToolType,
		DiameterMM: mathMax(0.5, req.Cutter.RadiusMM*2.0),
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"simulation": compactSimPayload(simRes),
	})
}

func (s *Server) handleCAMTransform(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Shapes    []importer.VectorShape `json:"shapes"`
		Transform cam.Transform2D        `json:"transform"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out := cam.TransformShapes(req.Shapes, req.Transform)
	writeJSON(w, http.StatusOK, map[string]any{"shapes": out})
}

func (s *Server) handleCAMText(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text     string  `json:"text"`
		HeightMM float64 `json:"heightMm"`
		CXF      string  `json:"cxf"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	font := cam.DefaultSingleLineFont()
	if strings.TrimSpace(req.CXF) != "" {
		parsed, err := cam.ParseCXF(strings.NewReader(req.CXF))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		font = parsed
	}
	shapes := font.LayoutText(req.Text, req.HeightMM)
	writeJSON(w, http.StatusOK, map[string]any{"shapes": shapes})
}

func (s *Server) handleTileGCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GCode  string           `json:"gcode"`
		Config gcode.TileConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	tiles, err := gcode.TileGCode(req.GCode, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tiles": tiles})
}

func (s *Server) handleBacklashGCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GCode  string               `json:"gcode"`
		Config gcode.BacklashConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := gcode.ApplyBacklash(req.GCode, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	prog, err := gcode.Parse(strings.NewReader(out))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":   out,
		"program": prog,
	})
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

func (s *Server) handleReZeroToolChange(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID  string                 `json:"sessionId"`
		Config     controller.ProbeZConfig `json:"config"`
		SafeZ      float64                `json:"safeZ"`
		SavedXY    machine.Axes           `json:"savedXY"`
		SpindleRPM float64                `json:"spindleRpm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.SafeZ <= 0 {
		req.SafeZ = 15
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := ctrl.CompleteToolChangeReZero(ctx, req.SessionID, req.Config, req.SafeZ, req.SavedXY, req.SpindleRPM); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resumed": true})
}

func (s *Server) handleMDI(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Command   string `json:"command"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Command) == "" {
		writeErr(w, http.StatusBadRequest, "sessionId and command are required")
		return
	}
	lines := strings.Split(req.Command, "\n")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := ctrl.StreamLines(ctx, req.SessionID, lines); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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

func (s *Server) handleListMacros(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Macros == nil {
		writeJSON(w, http.StatusOK, map[string]any{"macros": []macro.Macro{}})
		return
	}
	list, err := s.cfg.Macros.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"macros": list})
}

func (s *Server) handleSaveMacro(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Macros == nil {
		writeErr(w, http.StatusNotImplemented, "macro store not configured")
		return
	}
	var m macro.Macro
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.cfg.Macros.Save(m); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"macro": m})
}

func (s *Server) handleDeleteMacro(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Macros == nil {
		writeErr(w, http.StatusNotImplemented, "macro store not configured")
		return
	}
	id := r.PathValue("id")
	if err := s.cfg.Macros.Delete(id); err != nil {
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
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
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
	opTool := req.Job.Operations[0].Tool
	simRes, err := sim.SimulateWithToolContext(r.Context(), prog, req.Stock, sim.ToolProfile{
		Type:          string(opTool.Type),
		DiameterMM:    opTool.DiameterMM,
		AngleDeg:      opTool.AngleDeg,
		FluteLengthMM: opTool.FluteLengthMM,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"simulation": compactSimPayload(simRes),
	})
}

func (s *Server) handleCAMRaster(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	var req struct {
		ImageBase64 string           `json:"imageBase64"`
		Options     raster.Options   `json:"options"`
		Job         raster.JobConfig `json:"job"`
		SourcePath  string           `json:"sourcePath"`
		Transform   cam.Transform2D  `json:"transform"`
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
	tr := req.Transform
	hm.Transform(tr.ScaleX, tr.RotateDeg, tr.MirrorX, tr.MirrorY)
	req.Job.OffsetXMM += tr.TranslateX
	req.Job.OffsetYMM += tr.TranslateY
	nc, err := raster.GenerateGCodeContext(r.Context(), hm, req.Job)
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
	simRes, err := sim.SimulateWithToolContext(r.Context(), prog, stock, sim.ToolProfile{
		Type:       "ball",
		DiameterMM: req.Job.FinishTool.DiameterMM,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"simulation": compactSimPayload(simRes),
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

func (s *Server) resolveInitialDir(category string) string {
	if s.cfg.Settings != nil && category != "" {
		if dir := s.cfg.Settings.Get().LastDirs[category]; dir != "" {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				return dir
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return ""
}

func (s *Server) rememberDir(category, filePath string) {
	if s.cfg.Settings == nil || category == "" || filePath == "" {
		return
	}
	_ = s.cfg.Settings.UpdateLastDir(category, filepath.Dir(filePath))
}

func (s *Server) handleFileOpen(w http.ResponseWriter, r *http.Request) {
	if s.cfg.OpenFileDialog == nil {
		writeErr(w, http.StatusNotImplemented, "native file dialog not available")
		return
	}
	var req struct {
		Category string       `json:"category"`
		Title    string       `json:"title"`
		Filters  []FileFilter `json:"filters"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	path, err := s.cfg.OpenFileDialog(OpenFileOptions{
		Title:     req.Title,
		Directory: s.resolveInitialDir(req.Category),
		Filters:   req.Filters,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.rememberDir(req.Category, path)
	ext := strings.ToLower(filepath.Ext(path))
	resp := map[string]any{
		"canceled": false,
		"path":     path,
		"fileName": filepath.Base(path),
		"ext":      ext,
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".stl":
		resp["base64"] = base64.StdEncoding.EncodeToString(data)
	default:
		resp["content"] = string(data)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleFileSave(w http.ResponseWriter, r *http.Request) {
	if s.cfg.SaveFileDialog == nil {
		writeErr(w, http.StatusNotImplemented, "native file dialog not available")
		return
	}
	var req struct {
		Category        string       `json:"category"`
		Title           string       `json:"title"`
		DefaultFilename string       `json:"defaultFilename"`
		Filters         []FileFilter `json:"filters"`
		Content         string       `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	path, err := s.cfg.SaveFileDialog(SaveFileOptions{
		Title:           req.Title,
		Directory:       s.resolveInitialDir(req.Category),
		DefaultFilename: req.DefaultFilename,
		Filters:         req.Filters,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
		return
	}
	if err := os.WriteFile(path, []byte(req.Content), 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.rememberDir(req.Category, path)
	writeJSON(w, http.StatusOK, map[string]any{
		"canceled": false,
		"path":     path,
		"fileName": filepath.Base(path),
	})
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
	if s.cfg.Stats != nil && ev.Type == controller.EventAlarm {
		_ = s.cfg.Stats.RecordAlarm(stats.AlarmEntry{
			Code:    ev.Code,
			Message: ev.Message,
		})
	}
	s.broadcastJSON(ev)
}

func (s *Server) broadcastJSON(v any) {
	payload, err := json.Marshal(v)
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

func (s *Server) handleProbeRotary(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string                       `json:"sessionId"`
		Config    controller.ProbeRotaryConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	midY, err := ctrl.ProbeRotaryCenterline(r.Context(), req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"midY": midY})
}

func (s *Server) handleRotarySurfacing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config     cam.RotarySurfacingConfig `json:"config"`
		SourcePath string                    `json:"sourcePath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	nc, err := cam.GenerateRotarySurfacing(req.Config)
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
		WidthX:       mathMax(20, req.Config.LengthXMM),
		DepthY:       mathMax(20, req.Config.StartDiamMM),
		HeightZ:      mathMax(10, req.Config.StartDiamMM*0.5+5),
		ResolutionMM: 1.0,
	}
	simRes, err := sim.SimulateWithToolContext(r.Context(), prog, stock, sim.ToolProfile{
		Type:       "flat",
		DiameterMM: mathMax(2, req.Config.ToolDiamMM),
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"simulation": compactSimPayload(simRes),
	})
}

func (s *Server) handleGetStats(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Stats == nil {
		writeJSON(w, http.StatusOK, stats.Snapshot{})
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Stats.Snapshot())
}

func (s *Server) handleResetMaintenance(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Stats == nil {
		writeErr(w, http.StatusNotImplemented, "stats store unavailable")
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeErr(w, http.StatusBadRequest, "id is required")
		return
	}
	if err := s.cfg.Stats.ResetMaintenance(req.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Stats.Snapshot())
}

func (s *Server) handleClearStats(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Stats == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if err := s.cfg.Stats.Clear(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Stats.Snapshot())
}

func (s *Server) handleDiagnosticsExport(w http.ResponseWriter, r *http.Request) {
	bundle := map[string]any{
		"exportedAt": time.Now().UTC(),
		"version":    s.cfg.Version,
		"connected":  s.activeController() != nil,
	}
	if ctrl := s.activeController(); ctrl != nil {
		bundle["machineState"] = ctrl.State()
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		if raw, err := ctrl.QuerySettings(ctx); err == nil {
			bundle["grblSettings"] = raw
		}
		cancel()
	}
	if s.cfg.Stats != nil {
		bundle["stats"] = s.cfg.Stats.Snapshot()
	}
	if s.cfg.Profiles != nil {
		if list, err := s.cfg.Profiles.List(); err == nil {
			bundle["profiles"] = list
		}
	}
	data, _ := json.MarshalIndent(bundle, "", "  ")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="cnc-diagnostics.json"`)
	_, _ = w.Write(data)
}

func (s *Server) handleRemoteInfo(w http.ResponseWriter, r *http.Request) {
	_, port, _ := net.SplitHostPort(s.cfg.Addr)
	if port == "" {
		port = "8080"
	}
	if reqHost := r.Host; strings.Contains(reqHost, ":") {
		if _, p, err := net.SplitHostPort(reqHost); err == nil && p != "" {
			port = p
		}
	}
	var urls []string
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				var ip net.IP
				switch v := a.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip != nil && ip.To4() != nil && !ip.IsLoopback() {
					urls = append(urls, fmt.Sprintf("http://%s:%s/?remote=1", ip.String(), port))
				}
			}
		}
	}
	if len(urls) == 0 {
		urls = append(urls, fmt.Sprintf("http://127.0.0.1:%s/?remote=1", port))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"urls":        urls,
		"primaryUrl":  urls[0],
		"streamDeck":  []string{"hold", "resume", "stop", "home", "unlock", "zero-all", "jog-x+", "jog-x-", "jog-y+", "jog-y-", "jog-z+", "jog-z-", "jog-a+", "jog-a-"},
	})
}

func (s *Server) handleRemoteAction(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string  `json:"sessionId"`
		Action    string  `json:"action"`
		StepMM    float64 `json:"stepMm"`
		Feed      float64 `json:"feed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.StepMM <= 0 {
		req.StepMM = 1.0
	}
	if req.Feed <= 0 {
		req.Feed = 1000
	}
	if req.SessionID == "" {
		s.mu.Lock()
		req.SessionID = s.activeSessionID
		s.mu.Unlock()
	}

	var err error
	switch req.Action {
	case "hold":
		err = ctrl.SendRealtime(req.SessionID, controller.CmdFeedHold)
	case "resume":
		err = ctrl.SendRealtime(req.SessionID, controller.CmdCycleStart)
	case "stop":
		err = ctrl.SoftReset(req.SessionID)
	case "home":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{"$H"})
	case "unlock":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{"$X"})
	case "zero-all":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{"G10 L20 P1 X0 Y0 Z0"})
	case "jog-x+":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 X%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-x-":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 X-%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-y+":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 Y%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-y-":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 Y-%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-z+":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 Z%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-z-":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 Z-%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-a+":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 A%.3f F%.1f", req.StepMM, req.Feed)})
	case "jog-a-":
		err = ctrl.StreamLines(r.Context(), req.SessionID, []string{fmt.Sprintf("$J=G91 G21 A-%.3f F%.1f", req.StepMM, req.Feed)})
	default:
		writeErr(w, http.StatusBadRequest, "unknown remote action: "+req.Action)
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "action": req.Action})
}

func (s *Server) handleSDList(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	s.mu.Lock()
	sid := s.activeSessionID
	s.mu.Unlock()
	if err := ctrl.StreamLines(r.Context(), sid, []string{"$F"}); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"queried": true, "note": "SD file list ($F) sent to controller console"})
}

func (s *Server) handleSDRun(w http.ResponseWriter, r *http.Request) {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		File      string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.File) == "" {
		writeErr(w, http.StatusBadRequest, "file is required")
		return
	}
	if err := ctrl.StreamLines(r.Context(), req.SessionID, []string{"$F=" + strings.TrimSpace(req.File)}); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": req.File})
}

func (s *Server) handleProjectSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project project.Project `json:"project"`
		SaveAs  bool            `json:"saveAs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	targetPath := strings.TrimSpace(req.Project.FilePath)
	if targetPath == "" || req.SaveAs {
		if s.cfg.SaveFileDialog == nil {
			yamlBytes, err := project.MarshalYAML(req.Project)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"supported": false,
				"yaml":      string(yamlBytes),
			})
			return
		}
		defName := strings.TrimSpace(req.Project.Name)
		if defName == "" {
			defName = "project"
		}
		if !strings.HasSuffix(strings.ToLower(defName), ".cncproj") {
			defName += ".cncproj"
		}
		chosen, err := s.cfg.SaveFileDialog(SaveFileOptions{
			Title:           "Save CNC Project",
			Directory:       s.resolveInitialDir("project"),
			DefaultFilename: defName,
			Filters:         []FileFilter{{DisplayName: "CNC Project (*.cncproj)", Pattern: "*.cncproj"}},
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if chosen == "" {
			writeJSON(w, http.StatusOK, map[string]any{"supported": true, "canceled": true})
			return
		}
		targetPath = chosen
	}
	if !strings.HasSuffix(strings.ToLower(targetPath), ".cncproj") {
		targetPath += ".cncproj"
	}
	if err := project.SaveFile(targetPath, req.Project); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Project.FilePath = targetPath
	s.rememberDir("project", targetPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"supported": true,
		"canceled":  false,
		"path":      targetPath,
		"project":   req.Project,
	})
}

func (s *Server) handleProjectOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Content) != "" {
		proj, err := project.UnmarshalYAML([]byte(req.Content))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"supported": true,
			"canceled":  false,
			"project":   proj,
		})
		return
	}
	targetPath := strings.TrimSpace(req.Path)
	if targetPath == "" {
		if s.cfg.OpenFileDialog == nil {
			writeJSON(w, http.StatusOK, map[string]any{"supported": false})
			return
		}
		chosen, err := s.cfg.OpenFileDialog(OpenFileOptions{
			Title:     "Open CNC Project",
			Directory: s.resolveInitialDir("project"),
			Filters:   []FileFilter{{DisplayName: "CNC Project (*.cncproj)", Pattern: "*.cncproj"}},
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if chosen == "" {
			writeJSON(w, http.StatusOK, map[string]any{"supported": true, "canceled": true})
			return
		}
		targetPath = chosen
	}
	proj, err := project.LoadFile(targetPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.rememberDir("project", targetPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"supported": true,
		"canceled":  false,
		"project":   proj,
	})
}

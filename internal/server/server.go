package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/heightmap"
	"github.com/cumminsd/cnc-controller/internal/machine"
	"github.com/cumminsd/cnc-controller/internal/macro"
	"github.com/cumminsd/cnc-controller/internal/mesh3d"
	"github.com/cumminsd/cnc-controller/internal/profile"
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
	QuitApp        func()
	Logger         *slog.Logger
	LogRing        *LogRingHandler
}

// Server serves the CNC controller REST/WebSocket API and static web UI.
type Server struct {
	cfg             Config
	mux             *http.ServeMux
	handler         http.Handler
	httpSrv         *http.Server
	logger          *slog.Logger
	logRing         *LogRingHandler
	startedAt       time.Time
	lifecycleCtx    context.Context
	lifecycleCancel context.CancelFunc
	dirtyProjects   atomic.Bool

	mu              sync.Mutex
	ctrl            *controller.Controller
	transport       controller.Transport
	cancel          context.CancelFunc
	activeSessionID string

	heightMapMu sync.Mutex
	heightMap   *heightmap.Grid

	meshMu     sync.Mutex
	loadedMesh *mesh3d.Mesh

	wsMu    sync.Mutex
	clients map[*wsClient]struct{}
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
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	lctx, lcancel := context.WithCancel(context.Background())

	s := &Server{
		cfg:             cfg,
		mux:             http.NewServeMux(),
		logger:          logger,
		logRing:         cfg.LogRing,
		startedAt:       time.Now(),
		lifecycleCtx:    lctx,
		lifecycleCancel: lcancel,
		clients:         make(map[*wsClient]struct{}),
	}
	s.registerRoutes()
	s.handler = s.recoverMiddleware(s.requestLogMiddleware(s.mux))
	s.httpSrv = &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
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
	s.mux.HandleFunc("POST /api/machine/toolchange/manual", s.handleManualToolChange)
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
	s.mux.HandleFunc("POST /api/projects/dirty", s.handleProjectDirty)
	s.mux.HandleFunc("POST /api/app/confirm-close", s.handleAppConfirmClose)
	s.mux.HandleFunc("GET /ws", s.handleWS)
	s.mux.Handle("GET /", http.FileServerFS(s.cfg.Assets))
}

// Handler returns the configured HTTP handler wrapped with recovery and request logging.
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe starts the HTTP server on the configured address.
func (s *Server) ListenAndServe() error {
	err := s.httpSrv.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Serve accepts incoming connections on ln.
func (s *Server) Serve(ln net.Listener) error {
	err := s.httpSrv.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Shutdown gracefully stops active streams, disconnects hardware, closes WebSockets, and drains HTTP.
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down server")
	s.lifecycleCancel()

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
	s.activeSessionID = ""
	s.mu.Unlock()

	s.closeAllWS()
	return s.httpSrv.Shutdown(ctx)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	ctrl := s.activeController()
	connected := ctrl != nil
	status := string(machine.StatusDisconnected)
	if connected {
		status = string(ctrl.State().Status)
	}
	s.wsMu.Lock()
	wsCount := len(s.clients)
	s.wsMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"status":           "ok",
		"version":          s.cfg.Version,
		"wsAddr":           s.cfg.Addr,
		"machineConnected": connected,
		"machineStatus":    status,
		"wsClients":        wsCount,
		"uptimeSec":        int64(time.Since(s.startedAt).Seconds()),
	})
}

// IsMachineActive reports whether a CNC machine is currently connected.
func (s *Server) IsMachineActive() bool {
	return s.activeController() != nil
}

// HasDirtyProjects reports whether the active UI has unsaved project changes.
func (s *Server) HasDirtyProjects() bool {
	return s.dirtyProjects.Load()
}

// RequestAppClose notifies connected UI clients to prompt the user about unsaved projects.
func (s *Server) RequestAppClose() {
	s.broadcastJSON(map[string]any{"type": "confirm_close"})
}

func (s *Server) requireController(w http.ResponseWriter) *controller.Controller {
	ctrl := s.activeController()
	if ctrl == nil {
		writeErr(w, http.StatusConflict, "machine is not connected")
		return nil
	}
	return ctrl
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func decodeJSONOptional(w http.ResponseWriter, r *http.Request, dst any) error {
	err := json.NewDecoder(r.Body).Decode(dst)
	if err != nil && err != io.EOF {
		writeErr(w, http.StatusBadRequest, err.Error())
		return err
	}
	return err
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

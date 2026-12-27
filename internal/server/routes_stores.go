package server

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"time"

	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/macro"
	"github.com/cumminsd/cnc-controller/internal/profile"
	"github.com/cumminsd/cnc-controller/internal/stats"
	"github.com/cumminsd/cnc-controller/internal/tool"
)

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
		Theme string `json:"theme"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	cur := s.cfg.Settings.Get()
	cur.Theme = config.Theme(req.Theme)
	if err := s.cfg.Settings.Update(cur); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cur)
}

func handleStoreList[T any](w http.ResponseWriter, key string, configured bool, listFn func() ([]T, error)) {
	if !configured {
		writeJSON(w, http.StatusOK, map[string]any{key: []T{}})
		return
	}
	list, err := listFn()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{key: list})
}

func handleStoreSave[T any](w http.ResponseWriter, r *http.Request, storeName, key string, configured bool, saveFn func(T) error) {
	if !configured {
		writeErr(w, http.StatusNotImplemented, storeName+" store not configured")
		return
	}
	var item T
	if !decodeJSON(w, r, &item) {
		return
	}
	if err := saveFn(item); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{key: item})
}

func handleStoreDelete(w http.ResponseWriter, r *http.Request, storeName string, configured bool, delFn func(string) error) {
	if !configured {
		writeErr(w, http.StatusNotImplemented, storeName+" store not configured")
		return
	}
	id := r.PathValue("id")
	if err := delFn(id); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleListProfiles(w http.ResponseWriter, _ *http.Request) {
	var fn func() ([]profile.MachineProfile, error)
	if s.cfg.Profiles != nil {
		fn = s.cfg.Profiles.List
	}
	handleStoreList(w, "profiles", s.cfg.Profiles != nil, fn)
}

func (s *Server) handleSaveProfile(w http.ResponseWriter, r *http.Request) {
	var fn func(profile.MachineProfile) error
	if s.cfg.Profiles != nil {
		fn = s.cfg.Profiles.Save
	}
	handleStoreSave(w, r, "profile", "profile", s.cfg.Profiles != nil, fn)
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	var fn func(string) error
	if s.cfg.Profiles != nil {
		fn = s.cfg.Profiles.Delete
	}
	handleStoreDelete(w, r, "profile", s.cfg.Profiles != nil, fn)
}

func (s *Server) handleListTools(w http.ResponseWriter, _ *http.Request) {
	var fn func() ([]tool.ToolDefinition, error)
	if s.cfg.Tools != nil {
		fn = s.cfg.Tools.List
	}
	handleStoreList(w, "tools", s.cfg.Tools != nil, fn)
}

func (s *Server) handleSaveTool(w http.ResponseWriter, r *http.Request) {
	var fn func(tool.ToolDefinition) error
	if s.cfg.Tools != nil {
		fn = s.cfg.Tools.Save
	}
	handleStoreSave(w, r, "tool", "tool", s.cfg.Tools != nil, fn)
}

func (s *Server) handleDeleteTool(w http.ResponseWriter, r *http.Request) {
	var fn func(string) error
	if s.cfg.Tools != nil {
		fn = s.cfg.Tools.Delete
	}
	handleStoreDelete(w, r, "tool", s.cfg.Tools != nil, fn)
}

func (s *Server) handleListMacros(w http.ResponseWriter, _ *http.Request) {
	var fn func() ([]macro.Macro, error)
	if s.cfg.Macros != nil {
		fn = s.cfg.Macros.List
	}
	handleStoreList(w, "macros", s.cfg.Macros != nil, fn)
}

func (s *Server) handleSaveMacro(w http.ResponseWriter, r *http.Request) {
	var fn func(macro.Macro) error
	if s.cfg.Macros != nil {
		fn = s.cfg.Macros.Save
	}
	handleStoreSave(w, r, "macro", "macro", s.cfg.Macros != nil, fn)
}

func (s *Server) handleDeleteMacro(w http.ResponseWriter, r *http.Request) {
	var fn func(string) error
	if s.cfg.Macros != nil {
		fn = s.cfg.Macros.Delete
	}
	handleStoreDelete(w, r, "macro", s.cfg.Macros != nil, fn)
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
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ID == "" {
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
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s.wsMu.Lock()
	wsCount := len(s.clients)
	s.wsMu.Unlock()

	bundle := map[string]any{
		"exportedAt": time.Now().UTC(),
		"version":    s.cfg.Version,
		"goos":       runtime.GOOS,
		"goarch":     runtime.GOARCH,
		"uptimeSec":  int64(time.Since(s.startedAt).Seconds()),
		"goroutines": runtime.NumGoroutine(),
		"memAllocMB": ms.Alloc / (1024 * 1024),
		"wsClients":  wsCount,
		"connected":  s.activeController() != nil,
	}
	if s.logRing != nil {
		bundle["recentLogs"] = s.logRing.Entries()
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
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="cnc-diagnostics.json"`)
	_, _ = w.Write(data)
}

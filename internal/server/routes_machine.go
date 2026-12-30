package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cumminsd/cnc-controller/internal/config"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/machine"
	"github.com/cumminsd/cnc-controller/internal/stats"
)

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

type connectRequest struct {
	SessionID string `json:"sessionId"`
	ProfileID string `json:"profileId,omitempty"`
	Kind      string `json:"kind"` // "serial" or "tcp"
	Target    string `json:"target"`
	BaudRate  int    `json:"baudRate"`
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req connectRequest
	if !decodeJSON(w, r, &req) {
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
					s.logger.Warn("status polling stopped", "err", err)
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
	s.logger.Info("machine connected", "kind", req.Kind, "target", req.Target, "sessionId", req.SessionID)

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

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if r != nil && r.Body != nil && r.ContentLength != 0 {
		if !decodeJSON(w, r, &req) {
			return
		}
	}
	s.mu.Lock()
	if s.activeSessionID != "" && req.SessionID != s.activeSessionID {
		s.mu.Unlock()
		writeErr(w, http.StatusForbidden, "session lock held by another client")
		return
	}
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
	s.logger.Info("machine disconnected")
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
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Target) == "" {
		writeErr(w, http.StatusBadRequest, "target port or host is required")
		return
	}
	if s.activeController() != nil && s.cfg.Settings != nil {
		if lc := s.cfg.Settings.Get().LastConnection; lc != nil && lc.Target == req.Target && lc.Kind == req.Kind {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Already connected to " + req.Target})
			return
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Cmd       string `json:"cmd"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Cmd) == 0 {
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
	ctrl := s.requireController(w)
	if ctrl == nil {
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
	if !decodeJSON(w, r, &req) {
		return
	}
	if !allFinite(req.X, req.Y, req.Z, req.A, req.Feed) {
		writeErr(w, http.StatusBadRequest, "jog coordinates and feed must be finite numbers")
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string   `json:"sessionId"`
		FileName  string   `json:"fileName"`
		Lines     []string `json:"lines"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Lines) == 0 {
		writeErr(w, http.StatusBadRequest, "sessionId and lines are required")
		return
	}
	fname := req.FileName
	if fname == "" {
		fname = "stream-job.nc"
	}
	s.logger.Info("streaming job started", "fileName", fname, "lines", len(req.Lines), "sessionId", req.SessionID)
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("stream goroutine panic", "fileName", fname, "panic", rec)
				s.broadcastEvent(controller.Event{Type: controller.EventError, Message: fmt.Sprintf("stream panic: %v", rec)})
			}
		}()
		started := time.Now()
		err := ctrl.StreamLines(s.lifecycleCtx, req.SessionID, req.Lines)
		dur := time.Since(started).Seconds()
		status := "completed"
		if err != nil {
			status = "aborted"
			if errors.Is(err, context.Canceled) {
				s.logger.Info("streaming job stopped", "fileName", fname, "durationSec", dur)
			} else {
				s.logger.Warn("streaming job aborted", "fileName", fname, "durationSec", dur, "err", err)
				s.broadcastEvent(controller.Event{Type: controller.EventError, Message: err.Error()})
			}
		} else {
			s.logger.Info("streaming job completed", "fileName", fname, "lines", len(req.Lines), "durationSec", dur)
		}
		if s.cfg.Stats != nil {
			if recErr := s.cfg.Stats.RecordJob(stats.JobEntry{
				FileName:    fname,
				Lines:       len(req.Lines),
				DurationSec: dur,
				Status:      status,
			}); recErr != nil {
				s.logger.Warn("record job stats failed", "err", recErr)
			}
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) handleGetMachineSettings(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string             `json:"sessionId"`
		Settings  map[string]float64 `json:"settings"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Settings) == 0 {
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                       `json:"sessionId"`
		Config    controller.LimitDetectConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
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

func (s *Server) handleProbeZ(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                  `json:"sessionId"`
		Config    controller.ProbeZConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                       `json:"sessionId"`
		Config    controller.ProbeCornerConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                     `json:"sessionId"`
		Config    controller.ProbeBoreConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := ctrl.ProbeBoreCenter(r.Context(), req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleProbeRotary(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                       `json:"sessionId"`
		Config    controller.ProbeRotaryConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	midY, err := ctrl.ProbeRotaryCenterline(r.Context(), req.SessionID, req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"midY": midY})
}

func (s *Server) handleTraceOutline(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                        `json:"sessionId"`
		Config    controller.TraceOutlineConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := ctrl.TraceOutline(r.Context(), req.SessionID, req.Config); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGoXYZero(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string  `json:"sessionId"`
		SafeZ     float64 `json:"safeZ"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := ctrl.SafeGoToXYZero(r.Context(), req.SessionID, req.SafeZ); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResumeToolChange(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := ctrl.ResumeToolChange(req.SessionID); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resumed": true})
}

func (s *Server) handleReZeroToolChange(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID  string                  `json:"sessionId"`
		Config     controller.ProbeZConfig `json:"config"`
		SafeZ      float64                 `json:"safeZ"`
		SavedXY    machine.Axes            `json:"savedXY"`
		SpindleRPM float64                 `json:"spindleRpm"`
	}
	if !decodeJSON(w, r, &req) {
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

func (s *Server) handleManualToolChange(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID  string       `json:"sessionId"`
		NewWorkZ   float64      `json:"newWorkZ"`
		SafeZ      float64      `json:"safeZ"`
		SavedXY    machine.Axes `json:"savedXY"`
		SpindleRPM float64      `json:"spindleRpm"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.SafeZ <= 0 {
		req.SafeZ = 15
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := ctrl.CompleteToolChangeManual(ctx, req.SessionID, req.NewWorkZ, req.SafeZ, req.SavedXY, req.SpindleRPM); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resumed": true})
}

func (s *Server) handleMDI(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Command   string `json:"command"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Command) == "" {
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
		"urls":       urls,
		"primaryUrl": urls[0],
		"streamDeck": []string{"hold", "resume", "stop", "home", "unlock", "zero-all", "jog-x+", "jog-x-", "jog-y+", "jog-y-", "jog-z+", "jog-z-", "jog-a+", "jog-a-"},
	})
}

func (s *Server) handleRemoteAction(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string  `json:"sessionId"`
		Action    string  `json:"action"`
		StepMM    float64 `json:"stepMm"`
		Feed      float64 `json:"feed"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !allFinite(req.StepMM, req.Feed) {
		writeErr(w, http.StatusBadRequest, "stepMm and feed must be finite numbers")
		return
	}
	if req.StepMM <= 0 {
		req.StepMM = 1.0
	}
	if req.Feed <= 0 {
		req.Feed = 1000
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
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	sid := r.URL.Query().Get("sessionId")
	if err := ctrl.StreamLines(r.Context(), sid, []string{"$F"}); err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "session") {
			status = http.StatusForbidden
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"queried": true, "note": "SD file list ($F) sent to controller console"})
}

func (s *Server) handleSDRun(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string `json:"sessionId"`
		File      string `json:"file"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.ContainsAny(req.File, "\r\n") {
		writeErr(w, http.StatusBadRequest, "invalid file name")
		return
	}
	if strings.TrimSpace(req.File) == "" {
		writeErr(w, http.StatusBadRequest, "file is required")
		return
	}
	if err := ctrl.StreamLines(r.Context(), req.SessionID, []string{"$F=" + strings.TrimSpace(req.File)}); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": req.File})
}

func allFinite(vals ...float64) bool {
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

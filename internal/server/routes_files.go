package server

import (
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/project"
)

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
	if !decodeJSON(w, r, &req) {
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
	if !decodeJSON(w, r, &req) {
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

func (s *Server) handleProjectSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project project.Project `json:"project"`
		SaveAs  bool            `json:"saveAs"`
	}
	if !decodeJSON(w, r, &req) {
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
	if r.Body != nil {
		if err := decodeJSONOptional(w, r, &req); err != nil && err != io.EOF {
			return
		}
	}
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

func (s *Server) handleProjectDirty(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dirty bool `json:"dirty"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	s.dirtyProjects.Store(req.Dirty)
	writeJSON(w, http.StatusOK, map[string]any{"dirty": req.Dirty})
}

func (s *Server) handleAppConfirmClose(w http.ResponseWriter, _ *http.Request) {
	s.dirtyProjects.Store(false)
	writeJSON(w, http.StatusOK, map[string]any{"closing": true})
	if s.cfg.QuitApp != nil {
		go s.cfg.QuitApp()
	}
}

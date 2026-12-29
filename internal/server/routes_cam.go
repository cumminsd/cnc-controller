package server

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cumminsd/cnc-controller/internal/cam"
	"github.com/cumminsd/cnc-controller/internal/cam3d"
	"github.com/cumminsd/cnc-controller/internal/controller"
	"github.com/cumminsd/cnc-controller/internal/gcode"
	"github.com/cumminsd/cnc-controller/internal/heightmap"
	"github.com/cumminsd/cnc-controller/internal/importer"
	"github.com/cumminsd/cnc-controller/internal/machine"
	"github.com/cumminsd/cnc-controller/internal/mesh3d"
	"github.com/cumminsd/cnc-controller/internal/raster"
	"github.com/cumminsd/cnc-controller/internal/sim"
)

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

func (s *Server) finalizeAndSimulate(
	w http.ResponseWriter,
	r *http.Request,
	nc string,
	sourcePath string,
	stock sim.Stock,
	defaultTool sim.ToolProfile,
	toolsByNum map[int]sim.ToolProfile,
) {
	started := time.Now()
	nc = gcode.FormatHeader(s.cfg.Version, sourcePath) + nc
	prog, err := gcode.Parse(strings.NewReader(nc))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	simRes, err := sim.SimulateWithToolsContext(r.Context(), prog, stock, defaultTool, toolsByNum)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.logger.Info("cam toolpath simulated",
		"source", sourcePath,
		"segments", len(prog.Segments),
		"resolutionMm", stock.ResolutionMM,
		"durationMs", time.Since(started).Milliseconds(),
	)
	writeJSON(w, http.StatusOK, map[string]any{
		"gcode":      nc,
		"simulation": compactSimPayload(simRes),
	})
}

type parseRequest struct {
	GCode        string                  `json:"gcode"`
	Stock        sim.Stock               `json:"stock"`
	ToolRadiusMM float64                 `json:"toolRadiusMm"`
	Tool         sim.ToolProfile         `json:"tool"`
	Tools        map[int]sim.ToolProfile `json:"tools,omitempty"`
	Limits       machine.Limits          `json:"limits"`
	WCO          machine.Axes            `json:"wco"`
}

func (s *Server) handleParseGCode(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	var req parseRequest
	if !decodeJSON(w, r, &req) {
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
	toolsByNum := make(map[int]sim.ToolProfile)
	if s.cfg.Tools != nil {
		if list, listErr := s.cfg.Tools.List(); listErr == nil {
			for _, t := range list {
				toolsByNum[t.Number] = sim.ToolProfile{
					Name:          t.Name,
					Type:          string(t.Type),
					DiameterMM:    t.DiameterMM,
					AngleDeg:      t.AngleDeg,
					FluteLengthMM: t.FluteLengthMM,
					MaxCutDepthMM: t.MaxCutDepthMM,
				}
			}
		}
	}
	for num, prof := range req.Tools {
		if prof.DiameterMM > 0 {
			toolsByNum[num] = prof
		}
	}
	simRes, err := sim.SimulateWithToolsContext(r.Context(), prog, req.Stock, tool, toolsByNum)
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

func (s *Server) handleRecoverGCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GCode      string  `json:"gcode"`
		TargetLine int     `json:"targetLine"`
		SafeZ      float64 `json:"safeZ"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	plan, err := gcode.BuildRecoveryHeader(strings.NewReader(req.GCode), req.TargetLine, req.SafeZ)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleHeightMapProbe(w http.ResponseWriter, r *http.Request) {
	ctrl := s.requireController(w)
	if ctrl == nil {
		return
	}
	var req struct {
		SessionID string                          `json:"sessionId"`
		Config    controller.HeightMapProbeConfig `json:"config"`
	}
	if !decodeJSON(w, r, &req) {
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
	s.heightMapMu.Lock()
	s.heightMap = grid
	s.heightMapMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"grid": grid})
}

func (s *Server) handleHeightMapGet(w http.ResponseWriter, _ *http.Request) {
	s.heightMapMu.Lock()
	grid := s.heightMap
	s.heightMapMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"grid": grid})
}

func (s *Server) handleHeightMapImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		XYZ string `json:"xyz"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	grid, err := heightmap.ParseXYZ([]byte(req.XYZ))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.heightMapMu.Lock()
	s.heightMap = grid
	s.heightMapMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"grid": grid})
}

func (s *Server) handleHeightMapExport(w http.ResponseWriter, _ *http.Request) {
	s.heightMapMu.Lock()
	grid := s.heightMap
	s.heightMapMu.Unlock()
	if grid == nil {
		writeErr(w, http.StatusNotFound, "no height-map loaded")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="heightmap.xyz"`)
	_, _ = w.Write(grid.FormatXYZ())
}

func (s *Server) handleHeightMapApply(w http.ResponseWriter, r *http.Request) {
	s.heightMapMu.Lock()
	grid := s.heightMap
	s.heightMapMu.Unlock()
	if grid == nil {
		writeErr(w, http.StatusBadRequest, "no height-map loaded")
		return
	}
	var req struct {
		GCode        string  `json:"gcode"`
		SegmentMaxMM float64 `json:"segmentMaxMm"`
	}
	if !decodeJSON(w, r, &req) {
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
	s.heightMapMu.Lock()
	s.heightMap = nil
	s.heightMapMu.Unlock()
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
		if !decodeJSON(w, r, &req) {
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
	s.meshMu.Lock()
	s.loadedMesh = m
	s.meshMu.Unlock()
	s.logger.Info("3d mesh imported", "fileName", fileName, "triangles", len(m.Triangles))
	writeJSON(w, http.StatusOK, map[string]any{
		"triangleCount": len(m.Triangles),
		"min":           m.Min,
		"max":           m.Max,
	})
}

func (s *Server) handleMeshGenerate(w http.ResponseWriter, r *http.Request) {
	s.meshMu.Lock()
	m := s.loadedMesh
	s.meshMu.Unlock()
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
	if !decodeJSON(w, r, &req) {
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
	stockW := math.Max(10, m.Max.X-m.Min.X)
	stockD := math.Max(10, m.Max.Y-m.Min.Y)
	stockH := math.Max(5, m.Max.Z-m.Min.Z)
	stock := sim.Stock{
		WidthX:       stockW,
		DepthY:       stockD,
		HeightZ:      stockH,
		ResolutionMM: math.Max(0.5, math.Max(stockW, stockD)/180),
	}
	meshToolType := "flat"
	if req.Cutter.Type == cam3d.CutterSpherical {
		meshToolType = "ball"
	}
	s.finalizeAndSimulate(w, r, nc, req.SourcePath, stock, sim.ToolProfile{
		Type:       meshToolType,
		DiameterMM: math.Max(0.5, req.Cutter.RadiusMM*2.0),
	}, nil)
}

func (s *Server) handleCAMTransform(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Shapes    []importer.VectorShape `json:"shapes"`
		Transform cam.Transform2D        `json:"transform"`
	}
	if !decodeJSON(w, r, &req) {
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
	if !decodeJSON(w, r, &req) {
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
	if !decodeJSON(w, r, &req) {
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
	if !decodeJSON(w, r, &req) {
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

func (s *Server) handleCAMImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Format      string  `json:"format"` // "svg" or "dxf"
		Content     string  `json:"content"`
		DPI         float64 `json:"dpi"`
		UnitScaleMM float64 `json:"unitScaleMm"`
	}
	if !decodeJSON(w, r, &req) {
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
	if !decodeJSON(w, r, &req) {
		return
	}
	nc, err := cam.GenerateGCode(req.Job)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Stock.WidthX <= 0 {
		req.Stock = sim.Stock{WidthX: 200, DepthY: 200, HeightZ: 15, ResolutionMM: 1.0}
	}
	opTool := req.Job.Operations[0].Tool
	toolsByNum := make(map[int]sim.ToolProfile, len(req.Job.Operations))
	for _, op := range req.Job.Operations {
		toolsByNum[op.Tool.Number] = sim.ToolProfile{
			Name:          op.Tool.Name,
			Type:          string(op.Tool.Type),
			DiameterMM:    op.Tool.DiameterMM,
			AngleDeg:      op.Tool.AngleDeg,
			FluteLengthMM: op.Tool.FluteLengthMM,
			MaxCutDepthMM: op.Tool.MaxCutDepthMM,
		}
	}
	s.finalizeAndSimulate(w, r, nc, req.SourcePath, req.Stock, sim.ToolProfile{
		Name:          opTool.Name,
		Type:          string(opTool.Type),
		DiameterMM:    opTool.DiameterMM,
		AngleDeg:      opTool.AngleDeg,
		FluteLengthMM: opTool.FluteLengthMM,
		MaxCutDepthMM: opTool.MaxCutDepthMM,
	}, toolsByNum)
}

func (s *Server) handleCAMRaster(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	var req struct {
		ImageBase64 string           `json:"imageBase64"`
		Options     raster.Options   `json:"options"`
		Job         raster.JobConfig `json:"job"`
		Stock       sim.Stock        `json:"stock"`
		SourcePath  string           `json:"sourcePath"`
		Transform   cam.Transform2D  `json:"transform"`
	}
	if !decodeJSON(w, r, &req) {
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
	stock := req.Stock
	if stock.WidthX <= 0 || stock.DepthY <= 0 || stock.HeightZ <= 0 {
		stock = sim.Stock{
			WidthX:       hm.WidthMM,
			DepthY:       hm.HeightMM,
			HeightZ:      math.Max(req.Job.MaxDepthMM+2, 12),
			ResolutionMM: math.Max(0.5, math.Max(hm.WidthMM, hm.HeightMM)/200),
		}
	}
	toolsByNum := make(map[int]sim.ToolProfile)
	addRasterTool := func(tc raster.ToolConfig, defType string) {
		if tc.Number <= 0 || tc.DiameterMM <= 0 {
			return
		}
		typ := tc.Type
		if typ == "" {
			typ = defType
		}
		toolsByNum[tc.Number] = sim.ToolProfile{
			Name:          tc.Name,
			Type:          typ,
			DiameterMM:    tc.DiameterMM,
			MaxCutDepthMM: tc.MaxCutDepthMM,
		}
	}
	if req.Job.RoughTool != nil {
		addRasterTool(*req.Job.RoughTool, "flat")
	}
	for _, rt := range req.Job.RoughTools {
		addRasterTool(rt, "flat")
	}
	addRasterTool(req.Job.FinishTool, "ball")

	finishType := req.Job.FinishTool.Type
	if finishType == "" {
		finishType = "ball"
	}
	s.finalizeAndSimulate(w, r, nc, req.SourcePath, stock, sim.ToolProfile{
		Name:          req.Job.FinishTool.Name,
		Type:          finishType,
		DiameterMM:    req.Job.FinishTool.DiameterMM,
		MaxCutDepthMM: req.Job.FinishTool.MaxCutDepthMM,
	}, toolsByNum)
}

func (s *Server) handleInspectGCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GCode string `json:"gcode"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	meta := gcode.ParseMetadata(strings.NewReader(req.GCode))
	resp := map[string]any{
		"metadata":     meta,
		"sourceExists": false,
	}
	if prog, err := gcode.Parse(strings.NewReader(req.GCode)); err == nil {
		resp["bounds"] = map[string]float64{
			"minX": prog.MinBounds.X,
			"maxX": prog.MaxBounds.X,
			"minY": prog.MinBounds.Y,
			"maxY": prog.MaxBounds.Y,
			"minZ": prog.MinBounds.Z,
			"maxZ": prog.MaxBounds.Z,
		}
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

func (s *Server) handleRotarySurfacing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config     cam.RotarySurfacingConfig `json:"config"`
		SourcePath string                    `json:"sourcePath"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	nc, err := cam.GenerateRotarySurfacing(req.Config)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	stock := sim.Stock{
		WidthX:       math.Max(20, req.Config.LengthXMM),
		DepthY:       math.Max(20, req.Config.StartDiamMM),
		HeightZ:      math.Max(10, req.Config.StartDiamMM*0.5+5),
		ResolutionMM: 1.0,
	}
	s.finalizeAndSimulate(w, r, nc, req.SourcePath, stock, sim.ToolProfile{
		Type:       "flat",
		DiameterMM: math.Max(2, req.Config.ToolDiamMM),
	}, nil)
}

package controller

import (
	"context"
	"fmt"

	"github.com/cumminsd/cnc-controller/internal/heightmap"
	"github.com/cumminsd/cnc-controller/internal/machine"
)

// ProbeZConfig configures a G38.2 Z touch-plate probe sequence.
type ProbeZConfig struct {
	MaxTravelMM    float64 `json:"maxTravelMm"`
	FeedMMPerMin   float64 `json:"feedMmPerMin"`
	PlateThickness float64 `json:"plateThickness"`
	RetractMM      float64 `json:"retractMm"`
}

// ProbeZ runs G38.2 downward, verifies contact, zeros G54 Z to PlateThickness, and retracts.
func (c *Controller) ProbeZ(ctx context.Context, sessionID string, cfg ProbeZConfig) (machine.Axes, error) {
	if err := c.lock.Require(sessionID); err != nil {
		return machine.Axes{}, err
	}
	if cfg.MaxTravelMM <= 0 || cfg.FeedMMPerMin <= 0 {
		return machine.Axes{}, fmt.Errorf("maxTravelMm and feedMmPerMin must be positive")
	}
	if cfg.RetractMM <= 0 {
		cfg.RetractMM = 5.0
	}

	// Drain any stale probe results.
	for len(c.probeCh) > 0 {
		<-c.probeCh
	}

	cmd := fmt.Sprintf("G38.2 G91 Z-%.3f F%.1f", cfg.MaxTravelMM, cfg.FeedMMPerMin)
	if err := c.StreamLines(ctx, sessionID, []string{cmd}); err != nil {
		return machine.Axes{}, err
	}

	var pr probeResult
	select {
	case <-ctx.Done():
		return machine.Axes{}, ctx.Err()
	case pr = <-c.probeCh:
	}

	if !pr.success {
		return pr.pos, fmt.Errorf("probe failed: did not contact touch plate within %.3fmm", cfg.MaxTravelMM)
	}

	post := []string{
		fmt.Sprintf("G10 L20 P1 Z%.3f", cfg.PlateThickness),
		fmt.Sprintf("G0 G91 Z%.3f", cfg.RetractMM),
		"G90",
	}
	if err := c.StreamLines(ctx, sessionID, post); err != nil {
		return pr.pos, err
	}
	return pr.pos, nil
}

// SafeGoToXYZero retracts Z to safeZ before rapid-moving to X0 Y0.
func (c *Controller) SafeGoToXYZero(ctx context.Context, sessionID string, safeZ float64) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}
	lines := []string{
		fmt.Sprintf("G90 G0 Z%.3f", safeZ),
		"G90 G0 X0 Y0",
	}
	return c.StreamLines(ctx, sessionID, lines)
}

// ComputeTLSOffset calculates the Z tool-length delta and updated G54 WCO.Z
// given the reference tool's TLS MPos.Z, the new tool's TLS MPos.Z, and current WCO.Z.
func ComputeTLSOffset(refTLSMPosZ, newTLSMPosZ, currentWCOZ float64) (deltaZ, newWCOZ float64) {
	deltaZ = newTLSMPosZ - refTLSMPosZ
	newWCOZ = currentWCOZ + deltaZ
	return deltaZ, newWCOZ
}

// CompleteToolChangeReZero probes the new tool on the stock, retracts to safeZ,
// returns to savedXY, restores spindle RPM if > 0, and resumes the paused M6 stream.
func (c *Controller) CompleteToolChangeReZero(
	ctx context.Context,
	sessionID string,
	probeCfg ProbeZConfig,
	safeZ float64,
	savedXY machine.Axes,
	spindleRPM float64,
) error {
	if _, err := c.ProbeZ(ctx, sessionID, probeCfg); err != nil {
		return err
	}
	restore := []string{
		fmt.Sprintf("G90 G0 Z%.3f", safeZ),
		fmt.Sprintf("G90 G0 X%.3f Y%.3f", savedXY.X, savedXY.Y),
	}
	if spindleRPM > 0 {
		restore = append(restore, fmt.Sprintf("M3 S%.0f", spindleRPM))
	}
	if err := c.StreamLines(ctx, sessionID, restore); err != nil {
		return err
	}
	return c.ResumeToolChange(sessionID)
}

// CompleteToolChangeManual updates the active work Z coordinate (e.g. from a feeler gauge
// or tool-length offset calculation), retracts Z to safeZ, returns to savedXY, restores
// spindle RPM if > 0, and resumes the paused M6 stream.
func (c *Controller) CompleteToolChangeManual(
	ctx context.Context,
	sessionID string,
	newWorkZ float64,
	safeZ float64,
	savedXY machine.Axes,
	spindleRPM float64,
) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}
	if safeZ <= 0 {
		return fmt.Errorf("safeZ must be positive")
	}
	c.mu.Lock()
	waiting := c.waitingM6
	c.mu.Unlock()
	if !waiting {
		return fmt.Errorf("controller is not waiting for a tool change")
	}
	lines := []string{
		fmt.Sprintf("G10 L20 P0 Z%.3f", newWorkZ),
		fmt.Sprintf("G90 G0 Z%.3f", safeZ),
		fmt.Sprintf("G90 G0 X%.3f Y%.3f", savedXY.X, savedXY.Y),
	}
	if spindleRPM > 0 {
		lines = append(lines, fmt.Sprintf("M3 S%.0f", spindleRPM))
	}
	if err := c.StreamLines(ctx, sessionID, lines); err != nil {
		return err
	}
	return c.ResumeToolChange(sessionID)
}

// CornerID identifies which corner of the stock/touch plate is being probed.
type CornerID string

const (
	CornerBL CornerID = "BL"
	CornerTL CornerID = "TL"
	CornerTR CornerID = "TR"
	CornerBR CornerID = "BR"
)

// ProbeCornerConfig configures an XYZ corner probe sequence.
type ProbeCornerConfig struct {
	Corner           CornerID `json:"corner"`
	ProbeDiameterMM  float64  `json:"probeDiameterMm"`
	PlateThicknessZ  float64  `json:"plateThicknessZ"`
	PlateThicknessXY float64  `json:"plateThicknessXy"`
	StepOverXY       float64  `json:"stepOverXy"`
	DropZ            float64  `json:"dropZ"`
	MaxTravelMM      float64  `json:"maxTravelMm"`
	FeedMMPerMin     float64  `json:"feedMmPerMin"`
	RetractMM        float64  `json:"retractMm"`
	IncludeZ         bool     `json:"includeZ"`
}

// ProbeBoreConfig configures an internal hole/bore center-finding sequence.
type ProbeBoreConfig struct {
	ApproxDiameterMM float64 `json:"approxDiameterMm"`
	ProbeDiameterMM  float64 `json:"probeDiameterMm"`
	MaxTravelMM      float64 `json:"maxTravelMm"`
	FeedMMPerMin     float64 `json:"feedMmPerMin"`
}

// ProbeBoreResult reports the measured bore center (MPos) and diameters.
type ProbeBoreResult struct {
	Center    machine.Axes `json:"center"`
	DiameterX float64      `json:"diameterX"`
	DiameterY float64      `json:"diameterY"`
}

// TraceOutlineConfig configures a bounding-box perimeter trace on the machine.
type TraceOutlineConfig struct {
	MinX         float64 `json:"minX"`
	MinY         float64 `json:"minY"`
	MaxX         float64 `json:"maxX"`
	MaxY         float64 `json:"maxY"`
	SafeZ        float64 `json:"safeZ"`
	FeedMMPerMin float64 `json:"feedMmPerMin"`
	LaserPower   float64 `json:"laserPower"`
}

func (c *Controller) probeSingleAxis(ctx context.Context, sessionID string, axis string, distMM, feedMMPerMin float64) (machine.Axes, error) {
	for len(c.probeCh) > 0 {
		<-c.probeCh
	}
	cmd := fmt.Sprintf("G38.2 G91 %s%.3f F%.1f", axis, distMM, feedMMPerMin)
	if err := c.StreamLines(ctx, sessionID, []string{cmd}); err != nil {
		return machine.Axes{}, err
	}
	var pr probeResult
	select {
	case <-ctx.Done():
		return machine.Axes{}, ctx.Err()
	case pr = <-c.probeCh:
	}
	if !pr.success {
		return pr.pos, fmt.Errorf("probe failed: no contact on %s within %.3fmm", axis, distMM)
	}
	return pr.pos, nil
}

// ProbeCorner probes Z (if IncludeZ), X, and Y for the given stock corner and sets G54 zero.
func (c *Controller) ProbeCorner(ctx context.Context, sessionID string, cfg ProbeCornerConfig) (machine.Axes, error) {
	if err := c.lock.Require(sessionID); err != nil {
		return machine.Axes{}, err
	}
	if cfg.MaxTravelMM <= 0 || cfg.FeedMMPerMin <= 0 {
		return machine.Axes{}, fmt.Errorf("maxTravelMm and feedMmPerMin must be positive")
	}
	if cfg.StepOverXY <= 0 {
		cfg.StepOverXY = 15.0
	}
	if cfg.DropZ <= 0 {
		cfg.DropZ = 5.0
	}
	if cfg.RetractMM <= 0 {
		cfg.RetractMM = 5.0
	}
	var dirX, dirY float64
	switch cfg.Corner {
	case CornerBL, "":
		dirX, dirY = 1, 1
	case CornerTL:
		dirX, dirY = 1, -1
	case CornerTR:
		dirX, dirY = -1, -1
	case CornerBR:
		dirX, dirY = -1, 1
	default:
		return machine.Axes{}, fmt.Errorf("invalid corner %q", cfg.Corner)
	}

	var outPos machine.Axes
	if cfg.IncludeZ {
		zPos, err := c.probeSingleAxis(ctx, sessionID, "Z", -cfg.MaxTravelMM, cfg.FeedMMPerMin)
		if err != nil {
			return zPos, err
		}
		outPos.Z = zPos.Z
		if err := c.StreamLines(ctx, sessionID, []string{
			fmt.Sprintf("G10 L20 P1 Z%.3f", cfg.PlateThicknessZ),
			fmt.Sprintf("G0 G91 Z%.3f", cfg.RetractMM),
			"G90",
		}); err != nil {
			return outPos, err
		}
	}

	xyOffset := cfg.PlateThicknessXY + cfg.ProbeDiameterMM*0.5

	// Probe X edge: move outside by -dirX*StepOverXY, drop Z, probe +dirX*MaxTravelMM.
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G0 G91 X%.3f", -dirX*cfg.StepOverXY),
		fmt.Sprintf("G0 G91 Z-%.3f", cfg.DropZ+cfg.RetractMM),
		"G90",
	}); err != nil {
		return outPos, err
	}
	xPos, err := c.probeSingleAxis(ctx, sessionID, "X", dirX*cfg.MaxTravelMM, cfg.FeedMMPerMin)
	if err != nil {
		return outPos, err
	}
	outPos.X = xPos.X
	// If probing +X (left edge), tool center is at -xyOffset; if probing -X (right edge), +xyOffset.
	setX := -dirX * xyOffset
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G10 L20 P1 X%.3f", setX),
		fmt.Sprintf("G0 G91 X%.3f", -dirX*2.0),
		fmt.Sprintf("G0 G91 Z%.3f", cfg.DropZ+cfg.RetractMM),
		"G90",
		"G0 X0 Y0",
	}); err != nil {
		return outPos, err
	}

	// Probe Y edge: move outside by -dirY*StepOverXY, drop Z, probe +dirY*MaxTravelMM.
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G0 G91 Y%.3f", -dirY*cfg.StepOverXY),
		fmt.Sprintf("G0 G91 Z-%.3f", cfg.DropZ+cfg.RetractMM),
		"G90",
	}); err != nil {
		return outPos, err
	}
	yPos, err := c.probeSingleAxis(ctx, sessionID, "Y", dirY*cfg.MaxTravelMM, cfg.FeedMMPerMin)
	if err != nil {
		return outPos, err
	}
	outPos.Y = yPos.Y
	setY := -dirY * xyOffset
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G10 L20 P1 Y%.3f", setY),
		fmt.Sprintf("G0 G91 Y%.3f", -dirY*2.0),
		fmt.Sprintf("G0 G91 Z%.3f", cfg.DropZ+cfg.RetractMM),
		"G90",
		"G0 X0 Y0",
	}); err != nil {
		return outPos, err
	}

	return outPos, nil
}

// ProbeBoreCenter probes +X, -X, +Y, -Y inside a hole/bore, moves to center, and zeros G54 X/Y.
func (c *Controller) ProbeBoreCenter(ctx context.Context, sessionID string, cfg ProbeBoreConfig) (ProbeBoreResult, error) {
	if err := c.lock.Require(sessionID); err != nil {
		return ProbeBoreResult{}, err
	}
	if cfg.FeedMMPerMin <= 0 {
		return ProbeBoreResult{}, fmt.Errorf("feedMmPerMin must be positive")
	}
	travel := cfg.MaxTravelMM
	if travel <= 0 {
		if cfg.ApproxDiameterMM > 0 {
			travel = cfg.ApproxDiameterMM + 5.0
		} else {
			travel = 30.0
		}
	}

	startWCO := c.State().WCO
	posXP, err := c.probeSingleAxis(ctx, sessionID, "X", travel, cfg.FeedMMPerMin)
	if err != nil {
		return ProbeBoreResult{}, err
	}
	if err := c.StreamLines(ctx, sessionID, []string{"G91 G0 X-1.000", "G90"}); err != nil {
		return ProbeBoreResult{}, err
	}
	posXM, err := c.probeSingleAxis(ctx, sessionID, "X", -travel, cfg.FeedMMPerMin)
	if err != nil {
		return ProbeBoreResult{}, err
	}
	midX := (posXP.X + posXM.X) * 0.5
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G90 G0 X%.3f", midX-startWCO.X),
	}); err != nil {
		return ProbeBoreResult{}, err
	}

	posYP, err := c.probeSingleAxis(ctx, sessionID, "Y", travel, cfg.FeedMMPerMin)
	if err != nil {
		return ProbeBoreResult{}, err
	}
	if err := c.StreamLines(ctx, sessionID, []string{"G91 G0 Y-1.000", "G90"}); err != nil {
		return ProbeBoreResult{}, err
	}
	posYM, err := c.probeSingleAxis(ctx, sessionID, "Y", -travel, cfg.FeedMMPerMin)
	if err != nil {
		return ProbeBoreResult{}, err
	}
	midY := (posYP.Y + posYM.Y) * 0.5
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G90 G0 Y%.3f", midY-startWCO.Y),
		"G10 L20 P1 X0 Y0",
	}); err != nil {
		return ProbeBoreResult{}, err
	}

	return ProbeBoreResult{
		Center:    machine.Axes{X: midX, Y: midY, Z: posXP.Z},
		DiameterX: (posXP.X - posXM.X) + cfg.ProbeDiameterMM,
		DiameterY: (posYP.Y - posYM.Y) + cfg.ProbeDiameterMM,
	}, nil
}

// TraceOutline retracts to SafeZ and traces the XY bounding box on the machine.
func (c *Controller) TraceOutline(ctx context.Context, sessionID string, cfg TraceOutlineConfig) error {
	if err := c.lock.Require(sessionID); err != nil {
		return err
	}
	if cfg.MaxX <= cfg.MinX || cfg.MaxY <= cfg.MinY {
		return fmt.Errorf("invalid outline bounds: X[%.3f..%.3f] Y[%.3f..%.3f]", cfg.MinX, cfg.MaxX, cfg.MinY, cfg.MaxY)
	}
	feed := cfg.FeedMMPerMin
	if feed <= 0 {
		feed = 1200
	}
	lines := []string{
		fmt.Sprintf("G90 G0 Z%.3f", cfg.SafeZ),
		fmt.Sprintf("G90 G0 X%.3f Y%.3f", cfg.MinX, cfg.MinY),
	}
	if cfg.LaserPower > 0 {
		lines = append(lines, fmt.Sprintf("M3 S%.0f", cfg.LaserPower))
	}
	lines = append(lines,
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", cfg.MaxX, cfg.MinY, feed),
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", cfg.MaxX, cfg.MaxY, feed),
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", cfg.MinX, cfg.MaxY, feed),
		fmt.Sprintf("G1 X%.3f Y%.3f F%.1f", cfg.MinX, cfg.MinY, feed),
	)
	if cfg.LaserPower > 0 {
		lines = append(lines, "M5")
	}
	return c.StreamLines(ctx, sessionID, lines)
}

// HeightMapProbeConfig configures a grid G38.2 surface scan.
type HeightMapProbeConfig struct {
	MinX         float64 `json:"minX"`
	MaxX         float64 `json:"maxX"`
	MinY         float64 `json:"minY"`
	MaxY         float64 `json:"maxY"`
	Cols         int     `json:"cols"`
	Rows         int     `json:"rows"`
	SafeZ        float64 `json:"safeZ"`
	MaxTravelMM  float64 `json:"maxTravelMm"`
	FeedMMPerMin float64 `json:"feedMmPerMin"`
}

// ProbeHeightMap probes a Cols x Rows grid over [MinX..MaxX] x [MinY..MaxY]
// and returns Z deviations relative to the first probed point (0,0).
func (c *Controller) ProbeHeightMap(ctx context.Context, sessionID string, cfg HeightMapProbeConfig, onPoint func(done, total int)) (*heightmap.Grid, error) {
	if err := c.lock.Require(sessionID); err != nil {
		return nil, err
	}
	if cfg.MaxTravelMM <= 0 || cfg.FeedMMPerMin <= 0 {
		return nil, fmt.Errorf("maxTravelMm and feedMmPerMin must be positive")
	}
	if cfg.SafeZ <= 0 {
		cfg.SafeZ = 5.0
	}
	grid, err := heightmap.NewGrid(cfg.MinX, cfg.MaxX, cfg.MinY, cfg.MaxY, cfg.Cols, cfg.Rows)
	if err != nil {
		return nil, err
	}

	total := cfg.Cols * cfg.Rows
	done := 0
	var refZ float64
	hasRef := false

	for r := 0; r < cfg.Rows; r++ {
		for colIdx := 0; colIdx < cfg.Cols; colIdx++ {
			// Serpentine scan order to minimize rapid travel.
			cIdx := colIdx
			if r%2 == 1 {
				cIdx = cfg.Cols - 1 - colIdx
			}
			x, y := grid.CoordAt(cIdx, r)
			if err := c.StreamLines(ctx, sessionID, []string{
				fmt.Sprintf("G90 G0 Z%.3f", cfg.SafeZ),
				fmt.Sprintf("G90 G0 X%.3f Y%.3f", x, y),
			}); err != nil {
				return nil, err
			}
			pos, err := c.probeSingleAxis(ctx, sessionID, "Z", -cfg.MaxTravelMM, cfg.FeedMMPerMin)
			if err != nil {
				return nil, err
			}
			if !hasRef {
				refZ = pos.Z
				hasRef = true
			}
			grid.Set(cIdx, r, pos.Z-refZ)
			done++
			if onPoint != nil {
				onPoint(done, total)
			}
		}
	}

	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G90 G0 Z%.3f", cfg.SafeZ),
	}); err != nil {
		return nil, err
	}
	return grid, nil
}

// ProbeRotaryConfig configures 4th-axis rotary Y-centerline probing across cylindrical stock.
type ProbeRotaryConfig struct {
	ApproxDiamMM    float64 `json:"approxDiamMm"`
	ProbeDiameterMM float64 `json:"probeDiameterMm"`
	DropZ           float64 `json:"dropZ"`
	MaxTravelMM     float64 `json:"maxTravelMm"`
	FeedMMPerMin    float64 `json:"feedMmPerMin"`
	SafeZ           float64 `json:"safeZ"`
}

// ProbeRotaryCenterline probes +Y and -Y sides of round stock, moves to midpoint Y, and zeros G54 Y0.
func (c *Controller) ProbeRotaryCenterline(ctx context.Context, sessionID string, cfg ProbeRotaryConfig) (float64, error) {
	if err := c.lock.Require(sessionID); err != nil {
		return 0, err
	}
	if cfg.FeedMMPerMin <= 0 {
		return 0, fmt.Errorf("feedMmPerMin must be positive")
	}
	if cfg.ApproxDiamMM <= 0 {
		cfg.ApproxDiamMM = 50.0
	}
	if cfg.DropZ <= 0 {
		cfg.DropZ = 10.0
	}
	if cfg.MaxTravelMM <= 0 {
		cfg.MaxTravelMM = cfg.ApproxDiamMM + 20.0
	}
	if cfg.SafeZ <= 0 {
		cfg.SafeZ = 15.0
	}

	startWCO := c.State().WCO
	halfStep := cfg.ApproxDiamMM*0.5 + cfg.ProbeDiameterMM + 8.0

	// Move to -Y side, drop Z, probe +Y
	if err := c.StreamLines(ctx, sessionID, []string{
		fmt.Sprintf("G91 G0 Y-%.3f", halfStep),
		fmt.Sprintf("G91 G0 Z-%.3f", cfg.DropZ),
		"G90",
	}); err != nil {
		return 0, err
	}
	posNeg, err := c.probeSingleAxis(ctx, sessionID, "Y", cfg.MaxTravelMM, cfg.FeedMMPerMin)
	if err != nil {
		return 0, err
	}
	// Retract, cross over to +Y side, drop Z, probe -Y
	if err := c.StreamLines(ctx, sessionID, []string{
		"G91 G0 Y-2.000",
		fmt.Sprintf("G91 G0 Z%.3f", cfg.DropZ),
		fmt.Sprintf("G91 G0 Y%.3f", halfStep*2.0+2.0),
		fmt.Sprintf("G91 G0 Z-%.3f", cfg.DropZ),
		"G90",
	}); err != nil {
		return 0, err
	}
	posPos, err := c.probeSingleAxis(ctx, sessionID, "Y", -cfg.MaxTravelMM, cfg.FeedMMPerMin)
	if err != nil {
		return 0, err
	}

	midY := (posNeg.Y + posPos.Y) * 0.5
	if err := c.StreamLines(ctx, sessionID, []string{
		"G91 G0 Y2.000",
		fmt.Sprintf("G91 G0 Z%.3f", cfg.DropZ),
		fmt.Sprintf("G90 G0 Y%.3f", midY-startWCO.Y),
		"G10 L20 P1 Y0",
	}); err != nil {
		return 0, err
	}
	return midY, nil
}

package controller

import (
	"context"
	"fmt"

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

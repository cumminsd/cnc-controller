package controller

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

// LimitDetectConfig configures the guided limit-switch measurement routine.
type LimitDetectConfig struct {
	StepMM      float64 `json:"stepMm"`
	FeedMMMin   float64 `json:"feedMmPerMin"`
	MaxSearchMM float64 `json:"maxSearchMm"`
	PullOffMM   float64 `json:"pullOffMm"`
}

// DetectedLimits reports the measured axis travel in mm.
type DetectedLimits struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// DetectLimits homes the machine ($H), steps each axis toward its far limit switch
// while watching `Pn:` pin reports, backs off, writes $130/$131/$132, and restores $20/$21.
func (c *Controller) DetectLimits(ctx context.Context, sessionID string, cfg LimitDetectConfig) (DetectedLimits, error) {
	if err := c.lock.Require(sessionID); err != nil {
		return DetectedLimits{}, err
	}
	if cfg.StepMM <= 0 {
		cfg.StepMM = 2.0
	}
	if cfg.FeedMMMin <= 0 {
		cfg.FeedMMMin = 600
	}
	if cfg.MaxSearchMM <= 0 {
		cfg.MaxSearchMM = 2000
	}

	origSettings, err := c.QuerySettings(ctx)
	if err != nil {
		return DetectedLimits{}, fmt.Errorf("read initial settings: %w", err)
	}
	origSoft := origSettings[20]
	origHard := origSettings[21]
	pullOff := cfg.PullOffMM
	if pullOff <= 0 {
		pullOff = origSettings[27]
	}
	if pullOff <= 0 {
		pullOff = 2.0
	}

	// Always restore soft/hard limit enables even if aborted.
	defer func() {
		rCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = c.WriteSetting(rCtx, sessionID, 20, origSoft)
		_ = c.WriteSetting(rCtx, sessionID, 21, origHard)
	}()

	if err := c.WriteSetting(ctx, sessionID, 20, 0); err != nil {
		return DetectedLimits{}, fmt.Errorf("disable soft limits: %w", err)
	}
	if err := c.WriteSetting(ctx, sessionID, 21, 0); err != nil {
		return DetectedLimits{}, fmt.Errorf("disable hard limits: %w", err)
	}

	// Home machine first to establish origin and clear switches.
	if err := c.StreamLines(ctx, sessionID, []string{"$H"}); err != nil {
		return DetectedLimits{}, fmt.Errorf("homing ($H) failed: %w", err)
	}

	measureAxis := func(axis string, dir float64) (float64, error) {
		steps := int(math.Ceil(cfg.MaxSearchMM / cfg.StepMM))
		for i := 0; i < steps; i++ {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			cmd := fmt.Sprintf("$J=G91 G21 %s%.3f F%.0f", axis, dir*cfg.StepMM, cfg.FeedMMMin)
			if err := c.StreamLines(ctx, sessionID, []string{cmd}); err != nil {
				return 0, fmt.Errorf("step %s: %w", axis, err)
			}
			if err := c.waitIdleAndPoll(ctx, sessionID); err != nil {
				return 0, err
			}
			st := c.State()
			if strings.Contains(st.Pins, axis) {
				var rawPos float64
				switch axis {
				case "X":
					rawPos = math.Abs(st.MPos.X)
				case "Y":
					rawPos = math.Abs(st.MPos.Y)
				case "Z":
					rawPos = math.Abs(st.MPos.Z)
				}
				// Back off switch and return axis to home.
				backCmd := fmt.Sprintf("$J=G91 G21 %s%.3f F%.0f", axis, -dir*pullOff, cfg.FeedMMMin)
				_ = c.StreamLines(ctx, sessionID, []string{backCmd})
				_ = c.waitIdleAndPoll(ctx, sessionID)
				retCmd := fmt.Sprintf("$J=G90 G53 G21 %s0 F%.0f", axis, cfg.FeedMMMin*2)
				_ = c.StreamLines(ctx, sessionID, []string{retCmd})
				_ = c.waitIdleAndPoll(ctx, sessionID)
				travel := math.Max(1, math.Round((rawPos-pullOff)*10)/10)
				return travel, nil
			}
		}
		return 0, fmt.Errorf("%s limit switch not detected within %.0fmm", axis, cfg.MaxSearchMM)
	}

	zTravel, err := measureAxis("Z", -1)
	if err != nil {
		return DetectedLimits{}, err
	}
	xTravel, err := measureAxis("X", 1)
	if err != nil {
		return DetectedLimits{}, err
	}
	yTravel, err := measureAxis("Y", 1)
	if err != nil {
		return DetectedLimits{}, err
	}

	if err := c.WriteSetting(ctx, sessionID, 130, xTravel); err != nil {
		return DetectedLimits{}, err
	}
	if err := c.WriteSetting(ctx, sessionID, 131, yTravel); err != nil {
		return DetectedLimits{}, err
	}
	if err := c.WriteSetting(ctx, sessionID, 132, zTravel); err != nil {
		return DetectedLimits{}, err
	}

	return DetectedLimits{X: xTravel, Y: yTravel, Z: zTravel}, nil
}

func (c *Controller) waitIdleAndPoll(ctx context.Context, sessionID string) error {
	c.mu.Lock()
	beforeSeq := c.statusSeq
	c.mu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_ = c.SendRealtime(sessionID, CmdStatusReport)
		for i := 0; i < 5; i++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Millisecond):
			}
			c.mu.Lock()
			seq := c.statusSeq
			st := c.state
			c.mu.Unlock()
			if seq > beforeSeq {
				if st.Status == machine.StatusIdle {
					return nil
				}
				if st.Status == machine.StatusAlarm {
					return fmt.Errorf("machine entered ALARM:%d during limit detection", st.AlarmCode)
				}
			}
		}
	}
	return fmt.Errorf("timed out waiting for machine Idle")
}

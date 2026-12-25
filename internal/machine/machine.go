package machine

import (
	"fmt"
	"math"
)

// Axes represents a generalized 6-axis machine coordinate (linear in mm, rotary in degrees).
type Axes struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
	A float64 `json:"a"`
	B float64 `json:"b"`
	C float64 `json:"c"`
}

// Add returns the component-wise sum a + b.
func (a Axes) Add(b Axes) Axes {
	return Axes{
		X: a.X + b.X,
		Y: a.Y + b.Y,
		Z: a.Z + b.Z,
		A: a.A + b.A,
		B: a.B + b.B,
		C: a.C + b.C,
	}
}

// Sub returns the component-wise difference a - b.
func (a Axes) Sub(b Axes) Axes {
	return Axes{
		X: a.X - b.X,
		Y: a.Y - b.Y,
		Z: a.Z - b.Z,
		A: a.A - b.A,
		B: a.B - b.B,
		C: a.C - b.C,
	}
}

// Distance3D returns the Euclidean distance across X, Y, Z.
func (a Axes) Distance3D(b Axes) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	dz := a.Z - b.Z
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// EqualApprox checks whether all 6 axes match within tolerance eps.
func (a Axes) EqualApprox(b Axes, eps float64) bool {
	return math.Abs(a.X-b.X) <= eps &&
		math.Abs(a.Y-b.Y) <= eps &&
		math.Abs(a.Z-b.Z) <= eps &&
		math.Abs(a.A-b.A) <= eps &&
		math.Abs(a.B-b.B) <= eps &&
		math.Abs(a.C-b.C) <= eps
}

// IsFinite returns true if all 6 axis values are finite numbers.
func (a Axes) IsFinite() bool {
	return !(math.IsNaN(a.X) || math.IsInf(a.X, 0) ||
		math.IsNaN(a.Y) || math.IsInf(a.Y, 0) ||
		math.IsNaN(a.Z) || math.IsInf(a.Z, 0) ||
		math.IsNaN(a.A) || math.IsInf(a.A, 0) ||
		math.IsNaN(a.B) || math.IsInf(a.B, 0) ||
		math.IsNaN(a.C) || math.IsInf(a.C, 0))
}

// ToolHeadType identifies the active end-effector profile.
type ToolHeadType string

const (
	HeadSpindle ToolHeadType = "spindle"
	HeadLaser   ToolHeadType = "laser"
	HeadPlasma  ToolHeadType = "plasma"
)

// Status represents GRBL/grblHAL machine states.
type Status string

const (
	StatusDisconnected Status = "Disconnected"
	StatusIdle         Status = "Idle"
	StatusRun          Status = "Run"
	StatusHold         Status = "Hold"
	StatusJog          Status = "Jog"
	StatusAlarm        Status = "Alarm"
	StatusDoor         Status = "Door"
	StatusCheck        Status = "Check"
	StatusHome         Status = "Home"
	StatusSleep        Status = "Sleep"
)

// Limits defines the machine travel envelope in machine coordinates (mm).
type Limits struct {
	Enabled bool `json:"enabled"`
	Min     Axes `json:"min"`
	Max     Axes `json:"max"`
}

// CheckPoint verifies that pos is finite and within machine XYZ soft limits when enabled.
func (l Limits) CheckPoint(pos Axes) error {
	if !pos.IsFinite() {
		return fmt.Errorf("non-finite machine coordinate: %+v", pos)
	}
	if !l.Enabled {
		return nil
	}
	const eps = 1e-6
	if pos.X < l.Min.X-eps || pos.X > l.Max.X+eps {
		return fmt.Errorf("X=%.3fmm exceeds soft limits [%.3f, %.3f]", pos.X, l.Min.X, l.Max.X)
	}
	if pos.Y < l.Min.Y-eps || pos.Y > l.Max.Y+eps {
		return fmt.Errorf("Y=%.3fmm exceeds soft limits [%.3f, %.3f]", pos.Y, l.Min.Y, l.Max.Y)
	}
	if pos.Z < l.Min.Z-eps || pos.Z > l.Max.Z+eps {
		return fmt.Errorf("Z=%.3fmm exceeds soft limits [%.3f, %.3f]", pos.Z, l.Min.Z, l.Max.Z)
	}
	return nil
}

// WorkToMachine converts Work Coordinates (WPos) to Machine Coordinates (MPos) using WCO.
func WorkToMachine(wpos, wco Axes) Axes {
	return wpos.Add(wco)
}

// MachineToWork converts Machine Coordinates (MPos) to Work Coordinates (WPos) using WCO.
func MachineToWork(mpos, wco Axes) Axes {
	return mpos.Sub(wco)
}

// State captures a point-in-time snapshot of the CNC machine.
type State struct {
	Status     Status       `json:"status"`
	MPos       Axes         `json:"mpos"`
	WPos       Axes         `json:"wpos"`
	WCO        Axes         `json:"wco"`
	FeedRate   float64      `json:"feedRate"`
	SpindleRPM float64      `json:"spindleRpm"`
	HeadType   ToolHeadType `json:"headType"`
	ToolNumber int          `json:"toolNumber"`
	Pins       string       `json:"pins,omitempty"`
	FeedOv     int          `json:"feedOv,omitempty"`
	RapidOv    int          `json:"rapidOv,omitempty"`
	SpindleOv  int          `json:"spindleOv,omitempty"`
	AlarmCode  int          `json:"alarmCode,omitempty"`
}

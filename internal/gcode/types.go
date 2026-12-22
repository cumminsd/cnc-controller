package gcode

import "github.com/cumminsd/cnc-controller/internal/machine"

// SegmentType classifies a parsed Toolpath IR step.
type SegmentType string

const (
	SegRapid      SegmentType = "rapid"
	SegLinear     SegmentType = "linear"
	SegArcCW      SegmentType = "arc_cw"
	SegArcCCW     SegmentType = "arc_ccw"
	SegToolChange SegmentType = "tool_change"
	SegDwell      SegmentType = "dwell"
	SegProbe      SegmentType = "probe"
)

// Plane identifies the active arc interpolation plane.
type Plane string

const (
	PlaneXY Plane = "G17"
	PlaneZX Plane = "G18"
	PlaneYZ Plane = "G19"
)

// Segment represents a single motion or machine-control action in canonical mm/deg units.
type Segment struct {
	LineNumber   int          `json:"lineNumber"`
	RawLine      string       `json:"rawLine"`
	Type         SegmentType  `json:"type"`
	Start        machine.Axes `json:"start"`
	End          machine.Axes `json:"end"`
	Center       machine.Axes `json:"center,omitempty"`
	Radius       float64      `json:"radius,omitempty"`
	SweepRad     float64      `json:"sweepRad,omitempty"`
	Plane        Plane        `json:"plane,omitempty"`
	FeedMMPerMin float64      `json:"feedMmPerMin"`
	SpindleRPM   float64      `json:"spindleRpm"`
	ToolNumber   int          `json:"toolNumber,omitempty"`
	LengthMM     float64      `json:"lengthMm"`
	DurationSec  float64      `json:"durationSec"`
}

// Program holds the parsed Toolpath IR and summary bounds/duration.
type Program struct {
	Segments      []Segment    `json:"segments"`
	MinBounds     machine.Axes `json:"minBounds"`
	MaxBounds     machine.Axes `json:"maxBounds"`
	TotalLengthMM float64      `json:"totalLengthMm"`
	TotalDuration float64      `json:"totalDurationSec"`
}

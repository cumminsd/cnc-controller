package cam

import (
	"github.com/cumminsd/cnc-controller/internal/geometry/clipper2"
	"github.com/cumminsd/cnc-controller/internal/importer"
)

// ToolType identifies cutter geometry.
type ToolType string

const (
	ToolFlat      ToolType = "flat"
	ToolBall      ToolType = "ball"
	ToolVBit      ToolType = "vbit"
	ToolDrill     ToolType = "drill"
	ToolSurfacing ToolType = "surfacing"
)

// Tool defines cutter parameters and cutting feeds/speeds.
type Tool struct {
	Number        int      `json:"number"`
	Name          string   `json:"name"`
	Type          ToolType `json:"type"`
	DiameterMM    float64  `json:"diameterMm"`
	FluteLengthMM float64  `json:"fluteLengthMm"`
	MaxCutDepthMM float64  `json:"maxCutDepthMm,omitempty"`
	AngleDeg      float64  `json:"angleDeg"`
	StepdownMM    float64  `json:"stepdownMm"`
	StepoverPct   float64  `json:"stepoverPct"`
	FeedMMMin     float64  `json:"feedMmPerMin"`
	PlungeMMMin   float64  `json:"plungeMmPerMin"`
	SpindleRPM    float64  `json:"spindleRpm"`
}

// OperationKind identifies the 2.5D CAM strategy.
type OperationKind string

const (
	OpProfile OperationKind = "profile"
	OpPocket  OperationKind = "pocket"
	OpFacing  OperationKind = "facing"
	OpDrill   OperationKind = "drill"
	OpVCarve  OperationKind = "vcarve"
)

// ProfileSide controls tool offset side for profile operations.
type ProfileSide string

const (
	SideOutside ProfileSide = "outside"
	SideInside  ProfileSide = "inside"
	SideOn      ProfileSide = "on"
)

// TabConfig configures holding bridges on profile cutouts.
type TabConfig struct {
	Count    int     `json:"count"`
	WidthMM  float64 `json:"widthMm"`
	HeightMM float64 `json:"heightMm"`
}

// Operation configures a single CAM pass over selected shapes or coordinates.
type Operation struct {
	Kind           OperationKind    `json:"kind"`
	ProfileSide    ProfileSide      `json:"profileSide,omitempty"`
	ShapeIDs       []string         `json:"shapeIds,omitempty"`
	DrillPoints    []clipper2.Point `json:"drillPoints,omitempty"`
	WidthMM        float64          `json:"widthMm,omitempty"`
	HeightMM       float64          `json:"heightMm,omitempty"`
	Tool           Tool             `json:"tool"`
	TargetDepthMM  float64          `json:"targetDepthMm"`
	StockToLeaveMM float64          `json:"stockToLeaveMm,omitempty"`
	Tabs           TabConfig        `json:"tabs,omitempty"`
	RampLengthMM    float64          `json:"rampLengthMm,omitempty"`
	Climb           bool             `json:"climb,omitempty"`
	RestRoughDiamMM float64          `json:"restRoughDiamMm,omitempty"`
	Fillet          FilletKind       `json:"fillet,omitempty"`
}

// Job combines imported shapes, clearance height, and ordered operations.
type Job struct {
	SafeZ      float64                `json:"safeZ"`
	Shapes     []importer.VectorShape `json:"shapes"`
	Operations []Operation            `json:"operations"`
}

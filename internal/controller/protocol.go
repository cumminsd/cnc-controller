package controller

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

// GRBL real-time single-byte commands.
const (
	CmdStatusReport byte = '?'
	CmdFeedHold     byte = '!'
	CmdCycleStart   byte = '~'
	CmdSoftReset    byte = 0x18
	CmdJogCancel    byte = 0x85

	CmdFeedReset     byte = 0x90
	CmdFeedCoarseInc byte = 0x91
	CmdFeedCoarseDec byte = 0x92
	CmdFeedFineInc   byte = 0x93
	CmdFeedFineDec   byte = 0x94

	CmdRapidReset byte = 0x95
	CmdRapid50    byte = 0x96
	CmdRapid25    byte = 0x97

	CmdSpindleReset     byte = 0x99
	CmdSpindleCoarseInc byte = 0x9A
	CmdSpindleCoarseDec byte = 0x9B
	CmdSpindleFineInc   byte = 0x9C
	CmdSpindleFineDec   byte = 0x9D
)

// StatusReport represents a parsed GRBL/grblHAL `<...>` status line.
type StatusReport struct {
	Status     machine.Status
	HasMPos    bool
	MPos       machine.Axes
	HasWPos    bool
	WPos       machine.Axes
	HasWCO     bool
	WCO        machine.Axes
	FeedRate   float64
	SpindleRPM float64
	Pins       string
	HasOv      bool
	FeedOv     int
	RapidOv    int
	SpindleOv  int
}

// ParseStatusReport parses a GRBL/grblHAL `<State|MPos:...|FS:...>` status report.
func ParseStatusReport(line string) (StatusReport, error) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "<") || !strings.HasSuffix(line, ">") {
		return StatusReport{}, fmt.Errorf("not a status report: %q", line)
	}
	body := line[1 : len(line)-1]
	parts := strings.Split(body, "|")
	if len(parts) == 0 {
		return StatusReport{}, fmt.Errorf("empty status report")
	}

	stateName := parts[0]
	if idx := strings.IndexByte(stateName, ':'); idx >= 0 {
		stateName = stateName[:idx]
	}

	rep := StatusReport{
		Status: parseMachineStatus(stateName),
	}

	for _, field := range parts[1:] {
		k, v, ok := strings.Cut(field, ":")
		if !ok {
			continue
		}
		switch k {
		case "MPos":
			if axes, err := parseAxesCSV(v); err == nil {
				rep.HasMPos = true
				rep.MPos = axes
			}
		case "WPos":
			if axes, err := parseAxesCSV(v); err == nil {
				rep.HasWPos = true
				rep.WPos = axes
			}
		case "WCO":
			if axes, err := parseAxesCSV(v); err == nil {
				rep.HasWCO = true
				rep.WCO = axes
			}
		case "FS":
			fStr, sStr, hasS := strings.Cut(v, ",")
			if f, err := strconv.ParseFloat(fStr, 64); err == nil {
				rep.FeedRate = f
			}
			if hasS {
				if s, err := strconv.ParseFloat(sStr, 64); err == nil {
					rep.SpindleRPM = s
				}
			}
		case "F":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				rep.FeedRate = f
			}
		case "Pn":
			rep.Pins = strings.TrimSpace(v)
		case "Ov":
			parts := strings.Split(v, ",")
			if len(parts) == 3 {
				fOv, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				rOv, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				sOv, err3 := strconv.Atoi(strings.TrimSpace(parts[2]))
				if err1 == nil && err2 == nil && err3 == nil {
					rep.HasOv = true
					rep.FeedOv = fOv
					rep.RapidOv = rOv
					rep.SpindleOv = sOv
				}
			}
		}
	}
	return rep, nil
}

func parseMachineStatus(s string) machine.Status {
	switch strings.ToLower(s) {
	case "idle":
		return machine.StatusIdle
	case "run":
		return machine.StatusRun
	case "hold":
		return machine.StatusHold
	case "jog":
		return machine.StatusJog
	case "alarm":
		return machine.StatusAlarm
	case "door":
		return machine.StatusDoor
	case "check":
		return machine.StatusCheck
	case "home":
		return machine.StatusHome
	case "sleep":
		return machine.StatusSleep
	default:
		return machine.StatusIdle
	}
}

func parseAxesCSV(csv string) (machine.Axes, error) {
	parts := strings.Split(csv, ",")
	if len(parts) < 3 {
		return machine.Axes{}, fmt.Errorf("expected at least 3 axes, got %d", len(parts))
	}
	vals := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return machine.Axes{}, err
		}
		vals[i] = v
	}
	var out machine.Axes
	out.X, out.Y, out.Z = vals[0], vals[1], vals[2]
	if len(vals) > 3 {
		out.A = vals[3]
	}
	if len(vals) > 4 {
		out.B = vals[4]
	}
	if len(vals) > 5 {
		out.C = vals[5]
	}
	return out, nil
}

// ParseSetting parses a GRBL `$$` setting line like `$130=300.000`.
func ParseSetting(line string) (id int, val float64, ok bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "$") {
		return 0, 0, false
	}
	k, v, found := strings.Cut(line[1:], "=")
	if !found {
		return 0, 0, false
	}
	idVal, err := strconv.Atoi(k)
	if err != nil {
		return 0, 0, false
	}
	fVal, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, 0, false
	}
	return idVal, fVal, true
}

// SettingMeta describes a standard GRBL/grblHAL EEPROM setting.
type SettingMeta struct {
	Name string `json:"name"`
	Unit string `json:"unit,omitempty"`
}

var grblSettingsMeta = map[int]SettingMeta{
	0:   {Name: "Step pulse time", Unit: "µs"},
	1:   {Name: "Step idle delay", Unit: "ms"},
	2:   {Name: "Step pulse invert", Unit: "mask"},
	3:   {Name: "Step direction invert", Unit: "mask"},
	4:   {Name: "Invert step enable pin", Unit: "bool"},
	5:   {Name: "Invert limit pins", Unit: "bool"},
	6:   {Name: "Invert probe pin", Unit: "bool"},
	10:  {Name: "Status report options", Unit: "mask"},
	11:  {Name: "Junction deviation", Unit: "mm"},
	12:  {Name: "Arc tolerance", Unit: "mm"},
	13:  {Name: "Report in inches", Unit: "bool"},
	20:  {Name: "Soft limits enable", Unit: "bool"},
	21:  {Name: "Hard limits enable", Unit: "bool"},
	22:  {Name: "Homing cycle enable", Unit: "bool"},
	23:  {Name: "Homing direction invert", Unit: "mask"},
	24:  {Name: "Homing locate feed rate", Unit: "mm/min"},
	25:  {Name: "Homing search seek rate", Unit: "mm/min"},
	26:  {Name: "Homing switch debounce delay", Unit: "ms"},
	27:  {Name: "Homing switch pull-off distance", Unit: "mm"},
	30:  {Name: "Maximum spindle speed", Unit: "RPM"},
	31:  {Name: "Minimum spindle speed", Unit: "RPM"},
	32:  {Name: "Laser-mode enable", Unit: "bool"},
	100: {Name: "X-axis travel resolution", Unit: "step/mm"},
	101: {Name: "Y-axis travel resolution", Unit: "step/mm"},
	102: {Name: "Z-axis travel resolution", Unit: "step/mm"},
	103: {Name: "A-axis travel resolution", Unit: "step/deg"},
	110: {Name: "X-axis maximum rate", Unit: "mm/min"},
	111: {Name: "Y-axis maximum rate", Unit: "mm/min"},
	112: {Name: "Z-axis maximum rate", Unit: "mm/min"},
	113: {Name: "A-axis maximum rate", Unit: "deg/min"},
	120: {Name: "X-axis acceleration", Unit: "mm/sec²"},
	121: {Name: "Y-axis acceleration", Unit: "mm/sec²"},
	122: {Name: "Z-axis acceleration", Unit: "mm/sec²"},
	123: {Name: "A-axis acceleration", Unit: "deg/sec²"},
	130: {Name: "X-axis maximum travel", Unit: "mm"},
	131: {Name: "Y-axis maximum travel", Unit: "mm"},
	132: {Name: "Z-axis maximum travel", Unit: "mm"},
	133: {Name: "A-axis maximum travel", Unit: "deg"},
}

// DescribeSetting returns a human-readable label and unit for a GRBL `$` setting ID.
func DescribeSetting(id int) SettingMeta {
	if m, ok := grblSettingsMeta[id]; ok {
		return m
	}
	return SettingMeta{Name: fmt.Sprintf("Setting $%d", id)}
}

// ParseProbe parses `[PRB:x,y,z:1]` probe feedback.
func ParseProbe(line string) (pos machine.Axes, success bool, ok bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[PRB:") || !strings.HasSuffix(line, "]") {
		return machine.Axes{}, false, false
	}
	body := line[5 : len(line)-1]
	coords, flag, found := strings.Cut(body, ":")
	if !found {
		return machine.Axes{}, false, false
	}
	axes, err := parseAxesCSV(coords)
	if err != nil {
		return machine.Axes{}, false, false
	}
	return axes, flag == "1", true
}

var alarmDescriptions = map[int]string{
	1:  "Hard limit triggered: machine hit a limit switch; inspect switches and re-home ($H).",
	2:  "Soft limit alarm: commanded move exceeds machine travel ($130-$132); check work zero.",
	3:  "Reset while in motion: position may be lost; re-home ($H) before continuing.",
	4:  "Probe fail: probe was not in expected initial state before starting.",
	5:  "Probe fail: probe did not contact workpiece within maximum travel.",
	6:  "Homing fail: reset during active homing cycle.",
	7:  "Homing fail: safety door opened during homing.",
	8:  "Homing fail: pull-off did not clear limit switch.",
	9:  "Homing fail: could not find limit switch within search distance.",
	10: "Homing fail: second dual-motor gantry switch failed to trigger.",
}

var errorDescriptions = map[int]string{
	1:  "Expected command letter in G-code block.",
	2:  "Bad number format in G-code block.",
	9:  "G-code locked out during alarm or jog state (unlock with $X or home with $H).",
	20: "Unsupported or invalid G-code command.",
	22: "Feed rate has not yet been set or is undefined.",
	24: "Multiple G-code commands using axis words in one block.",
	33: "Invalid motion target for arc (radius mismatch or zero radius).",
	34: "Arc radius calculation failed; check I/J/K or R values.",
}

// DescribeAlarm returns a plain-English explanation for a GRBL alarm code.
func DescribeAlarm(code int) string {
	if msg, ok := alarmDescriptions[code]; ok {
		return msg
	}
	return fmt.Sprintf("GRBL Alarm %d: check machine limits, switches, and work coordinates.", code)
}

// DescribeError returns a plain-English explanation for a GRBL error code.
func DescribeError(code int) string {
	if msg, ok := errorDescriptions[code]; ok {
		return msg
	}
	return fmt.Sprintf("GRBL Error %d: invalid command or machine state.", code)
}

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

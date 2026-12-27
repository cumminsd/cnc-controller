package gcode

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

const (
	mmPerInch          = 25.4
	defaultRapidMMMin  = 3000.0
)

type word struct {
	letter byte
	value  float64
}

type modalState struct {
	motion     SegmentType
	plane      Plane
	unitScale  float64 // 1.0 for mm (G21), 25.4 for inches (G20)
	absolute   bool    // true=G90, false=G91
	feedMMMin  float64
	spindleRPM float64
	tool       int
	pos        machine.Axes
}

// Parse reads GRBL/grblHAL G-code from r and returns a canonical Toolpath IR Program.
func Parse(r io.Reader) (Program, error) {
	scanner := bufio.NewScanner(r)
	state := modalState{
		motion:    SegRapid,
		plane:     PlaneXY,
		unitScale: 1.0,
		absolute:  true,
	}

	prog := Program{}
	hasBounds := false
	lineNum := 0
	words := make([]word, 0, 16)

	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		cleaned, err := stripComments(raw)
		if err != nil {
			return Program{}, fmt.Errorf("line %d: %w", lineNum, err)
		}
		if cleaned == "" || cleaned == "%" {
			continue
		}

		words, err = tokenizeWordsInto(cleaned, words[:0])
		if err != nil {
			return Program{}, fmt.Errorf("line %d: %w", lineNum, err)
		}
		if len(words) == 0 {
			continue
		}

		segs, err := applyLine(&state, lineNum, raw, words)
		if err != nil {
			return Program{}, fmt.Errorf("line %d: %w", lineNum, err)
		}
		for _, seg := range segs {
			prog.Segments = append(prog.Segments, seg)
			prog.TotalLengthMM += seg.LengthMM
			prog.TotalDuration += seg.DurationSec
			if seg.Type != SegToolChange && seg.Type != SegDwell {
				updateBounds(&prog, &hasBounds, seg)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Program{}, fmt.Errorf("read gcode: %w", err)
	}
	return prog, nil
}

func stripComments(line string) (string, error) {
	if strings.IndexByte(line, ';') < 0 && strings.IndexByte(line, '(') < 0 && strings.IndexByte(line, ')') < 0 {
		return strings.TrimSpace(line), nil
	}
	var b strings.Builder
	b.Grow(len(line))
	inParen := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if !inParen && ch == ';' {
			break
		}
		if ch == '(' {
			if inParen {
				return "", fmt.Errorf("nested '(' comment")
			}
			inParen = true
			continue
		}
		if ch == ')' {
			if !inParen {
				return "", fmt.Errorf("unexpected ')'")
			}
			inParen = false
			continue
		}
		if !inParen {
			b.WriteByte(ch)
		}
	}
	if inParen {
		return "", fmt.Errorf("unclosed '(' comment")
	}
	return strings.TrimSpace(b.String()), nil
}

func tokenizeWords(line string) ([]word, error) {
	return tokenizeWordsInto(line, nil)
}

func tokenizeWordsInto(line string, words []word) ([]word, error) {
	i := 0
	for i < len(line) {
		for i < len(line) && unicode.IsSpace(rune(line[i])) {
			i++
		}
		if i >= len(line) {
			break
		}
		letter := byte(unicode.ToUpper(rune(line[i])))
		if letter < 'A' || letter > 'Z' {
			return nil, fmt.Errorf("unexpected character %q", line[i])
		}
		i++
		start := i
		for i < len(line) && (line[i] == '+' || line[i] == '-' || line[i] == '.' || (line[i] >= '0' && line[i] <= '9')) {
			i++
		}
		if i == start {
			return nil, fmt.Errorf("missing numeric value after %c", letter)
		}
		val, err := strconv.ParseFloat(line[start:i], 64)
		if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || math.Abs(val) > 1e9 {
			return nil, fmt.Errorf("invalid or out-of-range number for %c: %q", letter, line[start:i])
		}
		words = append(words, word{letter: letter, value: val})
	}
	return words, nil
}

func applyLine(st *modalState, lineNum int, raw string, words []word) ([]Segment, error) {
	var (
		hasAxis    bool
		hasMotion  bool
		toolChange bool
		dwell      bool
		dwellSec   float64

		hasX, hasY, hasZ, hasA, hasB, hasC bool
		xVal, yVal, zVal, aVal, bVal, cVal float64
		hasI, hasJ, hasK, hasR             bool
		iVal, jVal, kVal, rVal             float64
	)

	for _, w := range words {
		switch w.letter {
		case 'N':
			// Line number ignored for modal state.
		case 'G':
			code := int(math.Round(w.value))
			switch code {
			case 0:
				st.motion, hasMotion = SegRapid, true
			case 1:
				st.motion, hasMotion = SegLinear, true
			case 2:
				st.motion, hasMotion = SegArcCW, true
			case 3:
				st.motion, hasMotion = SegArcCCW, true
			case 4:
				dwell = true
			case 17:
				st.plane = PlaneXY
			case 18:
				st.plane = PlaneZX
			case 19:
				st.plane = PlaneYZ
			case 20:
				st.unitScale = mmPerInch
			case 21:
				st.unitScale = 1.0
			case 90:
				st.absolute = true
			case 91:
				st.absolute = false
			}
		case 'M':
			if int(math.Round(w.value)) == 6 {
				toolChange = true
			}
		case 'T':
			st.tool = int(math.Round(w.value))
		case 'S':
			st.spindleRPM = w.value
		case 'F':
			st.feedMMMin = w.value * st.unitScale
		case 'P':
			dwellSec = w.value
		case 'X':
			hasX, xVal, hasAxis = true, w.value*st.unitScale, true
		case 'Y':
			hasY, yVal, hasAxis = true, w.value*st.unitScale, true
		case 'Z':
			hasZ, zVal, hasAxis = true, w.value*st.unitScale, true
		case 'A':
			hasA, aVal, hasAxis = true, w.value, true
		case 'B':
			hasB, bVal, hasAxis = true, w.value, true
		case 'C':
			hasC, cVal, hasAxis = true, w.value, true
		case 'I':
			hasI, iVal = true, w.value*st.unitScale
		case 'J':
			hasJ, jVal = true, w.value*st.unitScale
		case 'K':
			hasK, kVal = true, w.value*st.unitScale
		case 'R':
			hasR, rVal = true, w.value*st.unitScale
		}
	}

	var out []Segment
	if toolChange {
		out = append(out, Segment{
			LineNumber: lineNum,
			RawLine:    raw,
			Type:       SegToolChange,
			Start:      st.pos,
			End:        st.pos,
			ToolNumber: st.tool,
		})
	}
	if dwell {
		out = append(out, Segment{
			LineNumber:  lineNum,
			RawLine:     raw,
			Type:        SegDwell,
			Start:       st.pos,
			End:         st.pos,
			DurationSec: math.Max(0, dwellSec),
		})
	}

	if !hasAxis && !hasMotion && !hasI && !hasJ && !hasK && !hasR {
		return out, nil
	}
	if !hasAxis && !(st.motion == SegArcCW || st.motion == SegArcCCW) {
		return out, nil
	}

	start := st.pos
	end := start
	applyCoord := func(cur, v float64, set bool) float64 {
		if !set {
			return cur
		}
		if st.absolute {
			return v
		}
		return cur + v
	}
	end.X = applyCoord(start.X, xVal, hasX)
	end.Y = applyCoord(start.Y, yVal, hasY)
	end.Z = applyCoord(start.Z, zVal, hasZ)
	end.A = applyCoord(start.A, aVal, hasA)
	end.B = applyCoord(start.B, bVal, hasB)
	end.C = applyCoord(start.C, cVal, hasC)

	seg := Segment{
		LineNumber:   lineNum,
		RawLine:      raw,
		Type:         st.motion,
		Start:        start,
		End:          end,
		Plane:        st.plane,
		FeedMMPerMin: st.feedMMMin,
		SpindleRPM:   st.spindleRPM,
		ToolNumber:   st.tool,
	}

	switch st.motion {
	case SegArcCW, SegArcCCW:
		center, radius, sweep, length, err := resolveArc(
			st.plane,
			st.motion == SegArcCW,
			start, end,
			hasI, hasJ, hasK, iVal, jVal, kVal,
			hasR, rVal,
		)
		if err != nil {
			return nil, err
		}
		seg.Center = center
		seg.Radius = radius
		seg.SweepRad = sweep
		seg.LengthMM = length
	default:
		seg.LengthMM = start.Distance3D(end)
	}

	speed := st.feedMMMin
	if st.motion == SegRapid || speed <= 0 {
		speed = defaultRapidMMMin
	}
	if seg.LengthMM > 0 && speed > 0 {
		seg.DurationSec = (seg.LengthMM / speed) * 60.0
	}

	st.pos = end
	out = append(out, seg)
	return out, nil
}

func updateBounds(prog *Program, hasBounds *bool, seg Segment) {
	pts := []machine.Axes{seg.Start, seg.End}
	if seg.Type == SegArcCW || seg.Type == SegArcCCW {
		pts = DiscretizeArc(seg, 0.05)
	}
	for _, pt := range pts {
		if !*hasBounds {
			prog.MinBounds = pt
			prog.MaxBounds = pt
			*hasBounds = true
			continue
		}
		prog.MinBounds.X = math.Min(prog.MinBounds.X, pt.X)
		prog.MinBounds.Y = math.Min(prog.MinBounds.Y, pt.Y)
		prog.MinBounds.Z = math.Min(prog.MinBounds.Z, pt.Z)
		prog.MaxBounds.X = math.Max(prog.MaxBounds.X, pt.X)
		prog.MaxBounds.Y = math.Max(prog.MaxBounds.Y, pt.Y)
		prog.MaxBounds.Z = math.Max(prog.MaxBounds.Z, pt.Z)
	}
}

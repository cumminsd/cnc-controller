package gcode

import (
	"bufio"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// TileConfig configures oversized G-code splitting into machine-sized tiles.
type TileConfig struct {
	TileWidthMM  float64 `json:"tileWidthMm"`
	TileHeightMM float64 `json:"tileHeightMm"`
	OverlapMM    float64 `json:"overlapMm"`
	SafeZ        float64 `json:"safeZ"`
	RezeroOrigin bool    `json:"rezeroOrigin"`
}

// TileOutput represents a single generated tile program.
type TileOutput struct {
	Col   int     `json:"col"`
	Row   int     `json:"row"`
	MinX  float64 `json:"minX"`
	MinY  float64 `json:"minY"`
	MaxX  float64 `json:"maxX"`
	MaxY  float64 `json:"maxY"`
	GCode string  `json:"gcode"`
}

// TileGCode parses G-code into segments and clips them into a grid of tiles.
func TileGCode(nc string, cfg TileConfig) ([]TileOutput, error) {
	if cfg.TileWidthMM <= 0 || cfg.TileHeightMM <= 0 {
		return nil, fmt.Errorf("tileWidthMm and tileHeightMm must be positive")
	}
	if cfg.SafeZ <= 0 {
		cfg.SafeZ = 10.0
	}
	prog, err := Parse(strings.NewReader(nc))
	if err != nil {
		return nil, err
	}
	minB, maxB := prog.MinBounds, prog.MaxBounds
	if maxB.X <= minB.X || maxB.Y <= minB.Y {
		return nil, fmt.Errorf("program has no XY extent to tile")
	}

	stepX := math.Max(1.0, cfg.TileWidthMM-cfg.OverlapMM)
	stepY := math.Max(1.0, cfg.TileHeightMM-cfg.OverlapMM)
	cols := int(math.Ceil((maxB.X - minB.X) / stepX))
	rows := int(math.Ceil((maxB.Y - minB.Y) / stepY))
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}

	// Expand arcs into linear segments once and bucket all cut segments into overlapping tiles (O(S)).
	type linearSeg struct {
		ax, ay, az, bx, by, bz float64
		feed, spindle          float64
	}
	buckets := make([][]linearSeg, rows*cols)
	addSegToBuckets := func(s linearSeg) {
		sMinX, sMaxX := math.Min(s.ax, s.bx), math.Max(s.ax, s.bx)
		sMinY, sMaxY := math.Min(s.ay, s.by), math.Max(s.ay, s.by)
		c0 := int(math.Floor((sMinX - minB.X - cfg.TileWidthMM) / stepX))
		c1 := int(math.Floor((sMaxX - minB.X) / stepX))
		r0 := int(math.Floor((sMinY - minB.Y - cfg.TileHeightMM) / stepY))
		r1 := int(math.Floor((sMaxY - minB.Y) / stepY))
		if c0 < 0 {
			c0 = 0
		}
		if c1 >= cols {
			c1 = cols - 1
		}
		if r0 < 0 {
			r0 = 0
		}
		if r1 >= rows {
			r1 = rows - 1
		}
		for r := r0; r <= r1; r++ {
			for c := c0; c <= c1; c++ {
				buckets[r*cols+c] = append(buckets[r*cols+c], s)
			}
		}
	}

	for _, seg := range prog.Segments {
		if seg.Type == SegRapid || seg.Type == SegToolChange || seg.Type == SegDwell {
			continue
		}
		if seg.Type == SegArcCW || seg.Type == SegArcCCW {
			pts := DiscretizeArc(seg, 0.25)
			for i := 1; i < len(pts); i++ {
				addSegToBuckets(linearSeg{
					ax: pts[i-1].X, ay: pts[i-1].Y, az: pts[i-1].Z,
					bx: pts[i].X, by: pts[i].Y, bz: pts[i].Z,
					feed: seg.FeedMMPerMin, spindle: seg.SpindleRPM,
				})
			}
		} else {
			addSegToBuckets(linearSeg{
				ax: seg.Start.X, ay: seg.Start.Y, az: seg.Start.Z,
				bx: seg.End.X, by: seg.End.Y, bz: seg.End.Z,
				feed: seg.FeedMMPerMin, spindle: seg.SpindleRPM,
			})
		}
	}

	var tiles []TileOutput
	for r := 0; r < rows; r++ {
		minY := minB.Y + float64(r)*stepY
		maxY := minY + cfg.TileHeightMM
		for c := 0; c < cols; c++ {
			tileSegs := buckets[r*cols+c]
			if len(tileSegs) == 0 {
				continue
			}
			minX := minB.X + float64(c)*stepX
			maxX := minX + cfg.TileWidthMM

			offX, offY := 0.0, 0.0
			if cfg.RezeroOrigin {
				offX, offY = minX, minY
			}

			var sb strings.Builder
			sb.Grow(len(tileSegs) * 32)
			fmt.Fprintf(&sb, "(Tile col=%d row=%d X[%.2f..%.2f] Y[%.2f..%.2f])\n", c, r, minX, maxX, minY, maxY)
			sb.WriteString("G21 G90 G17\n")
			fmt.Fprintf(&sb, "G0 Z%.3f\n", cfg.SafeZ)

			hasSeg := false
			curX, curY, curZ := math.NaN(), math.NaN(), cfg.SafeZ
			lastSpindle := 0.0

			for _, seg := range tileSegs {
				t0, t1, ok := clipSegmentXY(seg.ax, seg.ay, seg.bx, seg.by, minX, minY, maxX, maxY)
				if !ok {
					continue
				}
				hasSeg = true
				sx := seg.ax + t0*(seg.bx-seg.ax) - offX
				sy := seg.ay + t0*(seg.by-seg.ay) - offY
				sz := seg.az + t0*(seg.bz-seg.az)
				ex := seg.ax + t1*(seg.bx-seg.ax) - offX
				ey := seg.ay + t1*(seg.by-seg.ay) - offY
				ez := seg.az + t1*(seg.bz-seg.az)

				if seg.spindle > 0 && seg.spindle != lastSpindle {
					fmt.Fprintf(&sb, "S%.0f M3\n", seg.spindle)
					lastSpindle = seg.spindle
				}

				if math.IsNaN(curX) || math.Hypot(sx-curX, sy-curY) > 0.01 {
					if curZ < cfg.SafeZ-0.01 {
						fmt.Fprintf(&sb, "G0 Z%.3f\n", cfg.SafeZ)
					}
					fmt.Fprintf(&sb, "G0 X%.3f Y%.3f\n", sx, sy)
					fmt.Fprintf(&sb, "G1 Z%.3f F%.1f\n", sz, math.Max(100, seg.feed))
				} else if math.Abs(sz-curZ) > 0.005 {
					fmt.Fprintf(&sb, "G1 Z%.3f F%.1f\n", sz, math.Max(100, seg.feed))
				}
				fmt.Fprintf(&sb, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", ex, ey, ez, math.Max(100, seg.feed))
				curX, curY, curZ = ex, ey, ez
			}

			if !hasSeg {
				continue
			}
			fmt.Fprintf(&sb, "G0 Z%.3f\n", cfg.SafeZ)
			sb.WriteString("M5\nM30\n")
			tiles = append(tiles, TileOutput{
				Col:   c,
				Row:   r,
				MinX:  minX,
				MinY:  minY,
				MaxX:  maxX,
				MaxY:  maxY,
				GCode: sb.String(),
			})
		}
	}
	return tiles, nil
}

func clipSegmentXY(ax, ay, bx, by, minX, minY, maxX, maxY float64) (float64, float64, bool) {
	dx := bx - ax
	dy := by - ay
	t0, t1 := 0.0, 1.0
	p := [4]float64{-dx, dx, -dy, dy}
	q := [4]float64{ax - minX, maxX - ax, ay - minY, maxY - ay}
	for i := 0; i < 4; i++ {
		if math.Abs(p[i]) < 1e-12 {
			if q[i] < 0 {
				return 0, 0, false
			}
			continue
		}
		r := q[i] / p[i]
		if p[i] < 0 {
			if r > t1 {
				return 0, 0, false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return 0, 0, false
			}
			if r < t1 {
				t1 = r
			}
		}
	}
	return t0, t1, true
}

// BacklashConfig specifies mechanical backlash (mm) per axis.
type BacklashConfig struct {
	XMM float64 `json:"xMm"`
	YMM float64 `json:"yMm"`
	ZMM float64 `json:"zMm"`
}

// ApplyBacklash offsets commanded X/Y/Z coordinates when moving in the negative direction
// to compensate for mechanical leadscrew/belt backlash.
func ApplyBacklash(nc string, cfg BacklashConfig) (string, error) {
	if cfg.XMM == 0 && cfg.YMM == 0 && cfg.ZMM == 0 {
		return nc, nil
	}
	var out strings.Builder
	out.Grow(len(nc))
	absMode := true
	motion := 0
	curX, curY, curZ := 0.0, 0.0, 0.0
	dirX, dirY, dirZ := 1, 1, 1

	scanner := bufio.NewScanner(strings.NewReader(nc))
	words := make([]word, 0, 12)
	numBuf := make([]byte, 0, 32)
	for scanner.Scan() {
		rawLine := scanner.Text()
		trimmed, err := stripComments(rawLine)
		if err != nil || trimmed == "" || trimmed == "%" {
			out.WriteString(rawLine)
			out.WriteByte('\n')
			continue
		}

		words, err = tokenizeWordsInto(trimmed, words[:0])
		if err != nil {
			out.WriteString(rawLine)
			out.WriteByte('\n')
			continue
		}
		var hasX, hasY, hasZ, hasF, hasNonMotion bool
		var xV, yV, zV, fV float64
		var otherG int
		hasOtherG := false

		for _, w := range words {
			switch w.letter {
			case 'G':
				g := int(math.Round(w.value))
				switch g {
				case 0, 1:
					motion = g
				case 90:
					absMode = true
					hasOtherG, otherG = true, g
				case 91:
					absMode = false
					hasOtherG, otherG = true, g
				default:
					hasNonMotion = true
				}
			case 'X':
				hasX, xV = true, w.value
			case 'Y':
				hasY, yV = true, w.value
			case 'Z':
				hasZ, zV = true, w.value
			case 'F':
				hasF, fV = true, w.value
			default:
				hasNonMotion = true
			}
		}

		if (!hasX && !hasY && !hasZ) || hasNonMotion || !absMode {
			out.WriteString(rawLine)
			out.WriteByte('\n')
			continue
		}

		nx, ny, nz := curX, curY, curZ
		if hasX {
			nx = xV
		}
		if hasY {
			ny = yV
		}
		if hasZ {
			nz = zV
		}

		if nx > curX+1e-6 {
			dirX = 1
		} else if nx < curX-1e-6 {
			dirX = -1
		}
		if ny > curY+1e-6 {
			dirY = 1
		} else if ny < curY-1e-6 {
			dirY = -1
		}
		if nz > curZ+1e-6 {
			dirZ = 1
		} else if nz < curZ-1e-6 {
			dirZ = -1
		}

		cx, cy, cz := nx, ny, nz
		if dirX < 0 {
			cx -= cfg.XMM
		}
		if dirY < 0 {
			cy -= cfg.YMM
		}
		if dirZ < 0 {
			cz -= cfg.ZMM
		}

		if hasOtherG {
			out.WriteByte('G')
			numBuf = strconv.AppendInt(numBuf[:0], int64(otherG), 10)
			out.Write(numBuf)
			out.WriteByte(' ')
		}
		out.WriteByte('G')
		numBuf = strconv.AppendInt(numBuf[:0], int64(motion), 10)
		out.Write(numBuf)
		if hasX {
			out.WriteString(" X")
			numBuf = strconv.AppendFloat(numBuf[:0], cx, 'f', 3, 64)
			out.Write(numBuf)
		}
		if hasY {
			out.WriteString(" Y")
			numBuf = strconv.AppendFloat(numBuf[:0], cy, 'f', 3, 64)
			out.Write(numBuf)
		}
		if hasZ {
			out.WriteString(" Z")
			numBuf = strconv.AppendFloat(numBuf[:0], cz, 'f', 3, 64)
			out.Write(numBuf)
		}
		if hasF {
			out.WriteString(" F")
			numBuf = strconv.AppendFloat(numBuf[:0], fV, 'f', 1, 64)
			out.Write(numBuf)
		}
		out.WriteByte('\n')

		curX, curY, curZ = nx, ny, nz
	}
	return out.String(), nil
}

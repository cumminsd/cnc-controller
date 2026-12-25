package gcode

import (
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

	var tiles []TileOutput
	for r := 0; r < rows; r++ {
		minY := minB.Y + float64(r)*stepY
		maxY := minY + cfg.TileHeightMM
		for c := 0; c < cols; c++ {
			minX := minB.X + float64(c)*stepX
			maxX := minX + cfg.TileWidthMM

			offX, offY := 0.0, 0.0
			if cfg.RezeroOrigin {
				offX, offY = minX, minY
			}

			var sb strings.Builder
			fmt.Fprintf(&sb, "(Tile col=%d row=%d X[%.2f..%.2f] Y[%.2f..%.2f])\n", c, r, minX, maxX, minY, maxY)
			sb.WriteString("G21 G90 G17\n")
			fmt.Fprintf(&sb, "G0 Z%.3f\n", cfg.SafeZ)

			hasSeg := false
			curX, curY, curZ := math.NaN(), math.NaN(), cfg.SafeZ
			lastSpindle := 0.0

			for _, seg := range prog.Segments {
				if seg.Type == SegRapid {
					continue
				}
				ax, ay, az := seg.Start.X, seg.Start.Y, seg.Start.Z
				bx, by, bz := seg.End.X, seg.End.Y, seg.End.Z
				t0, t1, ok := clipSegmentXY(ax, ay, bx, by, minX, minY, maxX, maxY)
				if !ok {
					continue
				}
				hasSeg = true
				sx := ax + t0*(bx-ax) - offX
				sy := ay + t0*(by-ay) - offY
				sz := az + t0*(bz-az)
				ex := ax + t1*(bx-ax) - offX
				ey := ay + t1*(by-ay) - offY
				ez := az + t1*(bz-az)

				if seg.SpindleRPM > 0 && seg.SpindleRPM != lastSpindle {
					fmt.Fprintf(&sb, "S%.0f M3\n", seg.SpindleRPM)
					lastSpindle = seg.SpindleRPM
				}

				if math.IsNaN(curX) || math.Hypot(sx-curX, sy-curY) > 0.01 {
					if curZ < cfg.SafeZ-0.01 {
						fmt.Fprintf(&sb, "G0 Z%.3f\n", cfg.SafeZ)
					}
					fmt.Fprintf(&sb, "G0 X%.3f Y%.3f\n", sx, sy)
					fmt.Fprintf(&sb, "G1 Z%.3f F%.1f\n", sz, math.Max(100, seg.FeedMMPerMin))
				} else if math.Abs(sz-curZ) > 0.005 {
					fmt.Fprintf(&sb, "G1 Z%.3f F%.1f\n", sz, math.Max(100, seg.FeedMMPerMin))
				}
				fmt.Fprintf(&sb, "G1 X%.3f Y%.3f Z%.3f F%.1f\n", ex, ey, ez, math.Max(100, seg.FeedMMPerMin))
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
	absMode := true
	motion := 0
	curX, curY, curZ := 0.0, 0.0, 0.0
	dirX, dirY, dirZ := 1, 1, 1

	for _, rawLine := range strings.Split(nc, "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "(") || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "%") {
			out.WriteString(rawLine)
			out.WriteByte('\n')
			continue
		}

		tokens := strings.Fields(strings.ToUpper(trimmed))
		var hasX, hasY, hasZ, hasF, hasNonMotion bool
		var xV, yV, zV, fV float64
		var others []string

		for _, tok := range tokens {
			if len(tok) < 2 {
				continue
			}
			val, err := strconv.ParseFloat(tok[1:], 64)
			if err != nil {
				hasNonMotion = true
				others = append(others, tok)
				continue
			}
			switch tok[0] {
			case 'G':
				g := int(math.Round(val))
				switch g {
				case 0, 1:
					motion = g
				case 90:
					absMode = true
					others = append(others, tok)
				case 91:
					absMode = false
					others = append(others, tok)
				default:
					others = append(others, tok)
				}
			case 'X':
				hasX, xV = true, val
			case 'Y':
				hasY, yV = true, val
			case 'Z':
				hasZ, zV = true, val
			case 'F':
				hasF, fV = true, val
			default:
				hasNonMotion = true
				others = append(others, tok)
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

		var line strings.Builder
		if len(others) > 0 {
			line.WriteString(strings.Join(others, " "))
			line.WriteByte(' ')
		}
		fmt.Fprintf(&line, "G%d", motion)
		if hasX {
			fmt.Fprintf(&line, " X%.3f", cx)
		}
		if hasY {
			fmt.Fprintf(&line, " Y%.3f", cy)
		}
		if hasZ {
			fmt.Fprintf(&line, " Z%.3f", cz)
		}
		if hasF {
			fmt.Fprintf(&line, " F%.1f", fV)
		}
		out.WriteString(line.String())
		out.WriteByte('\n')

		curX, curY, curZ = nx, ny, nz
	}
	return out.String(), nil
}

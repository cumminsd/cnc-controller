package gcode_test

import (
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/gcode"
)

func TestTileGCodeSplitsIntoTiles(t *testing.T) {
	nc := `G21 G90
G0 Z5.000
G0 X0.000 Y0.000
G1 Z-1.000 F200
G1 X120.000 Y0.000 F800
G1 X120.000 Y120.000 F800
G1 X0.000 Y120.000 F800
G1 X0.000 Y0.000 F800
G0 Z5.000
M30
`
	tiles, err := gcode.TileGCode(nc, gcode.TileConfig{
		TileWidthMM:  60,
		TileHeightMM: 60,
		OverlapMM:    0,
		SafeZ:        5.0,
		RezeroOrigin: true,
	})
	if err != nil {
		t.Fatalf("TileGCode error: %v", err)
	}
	if len(tiles) != 4 {
		t.Fatalf("expected 2x2 = 4 tiles for 120x120 over 60x60, got %d", len(tiles))
	}
	// Tile (row=1, col=1) covers X[60..120], Y[60..120]; with RezeroOrigin, X120 becomes X60.000!
	last := tiles[3]
	if !strings.Contains(last.GCode, "X60.000") || !strings.Contains(last.GCode, "Y60.000") {
		t.Fatalf("expected re-zeroed tile[3] to contain X60.000 Y60.000, got:\n%s", last.GCode)
	}
}

func TestApplyBacklashInsertsCompensationOnReversal(t *testing.T) {
	nc := `G21 G90
G0 X0.000 Y0.000
G1 X10.000 Y0.000 F600
G1 X5.000 Y0.000 F600
M30
`
	out, err := gcode.ApplyBacklash(nc, gcode.BacklashConfig{
		XMM: 0.25,
		YMM: 0.15,
	})
	if err != nil {
		t.Fatalf("ApplyBacklash error: %v", err)
	}
	// Moving +X then -X should shift -X target by -0.25 -> X4.750!
	if !strings.Contains(out, "X4.750") {
		t.Fatalf("expected -X reversal backlash compensation X4.750, got:\n%s", out)
	}
}

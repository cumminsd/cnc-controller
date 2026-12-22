package machine_test

import (
	"math"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/machine"
)

func TestAxesArithmeticAndDistance(t *testing.T) {
	a := machine.Axes{X: 10, Y: 20, Z: 5, A: 90}
	b := machine.Axes{X: 13, Y: 24, Z: 5, A: 180}

	sum := a.Add(b)
	if sum != (machine.Axes{X: 23, Y: 44, Z: 10, A: 270}) {
		t.Fatalf("Add() = %+v", sum)
	}

	diff := b.Sub(a)
	if diff != (machine.Axes{X: 3, Y: 4, Z: 0, A: 90}) {
		t.Fatalf("Sub() = %+v", diff)
	}

	if d := a.Distance3D(b); math.Abs(d-5.0) > 1e-9 {
		t.Fatalf("Distance3D() = %v, want 5.0", d)
	}
}

func TestLimitsCheckBounds(t *testing.T) {
	limits := machine.Limits{
		Enabled: true,
		Min:     machine.Axes{X: 0, Y: 0, Z: -100},
		Max:     machine.Axes{X: 300, Y: 300, Z: 0},
	}

	tests := []struct {
		name    string
		pos     machine.Axes
		wantErr bool
	}{
		{name: "inside bounds", pos: machine.Axes{X: 150, Y: 150, Z: -10}, wantErr: false},
		{name: "exact boundary", pos: machine.Axes{X: 300, Y: 0, Z: -100}, wantErr: false},
		{name: "exceeds X max", pos: machine.Axes{X: 300.001, Y: 10, Z: -10}, wantErr: true},
		{name: "below Z min", pos: machine.Axes{X: 10, Y: 10, Z: -100.1}, wantErr: true},
		{name: "NaN rejected", pos: machine.Axes{X: math.NaN(), Y: 10, Z: -10}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := limits.CheckPoint(tc.pos)
			if (err != nil) != tc.wantErr {
				t.Fatalf("CheckPoint(%+v) error = %v, wantErr %v", tc.pos, err, tc.wantErr)
			}
		})
	}
}

func TestWorkCoordinateConversion(t *testing.T) {
	wco := machine.Axes{X: -200, Y: -150, Z: -20}
	wpos := machine.Axes{X: 10, Y: 25, Z: -5}

	mpos := machine.WorkToMachine(wpos, wco)
	if mpos != (machine.Axes{X: -190, Y: -125, Z: -25}) {
		t.Fatalf("WorkToMachine() = %+v", mpos)
	}

	roundTrip := machine.MachineToWork(mpos, wco)
	if !roundTrip.EqualApprox(wpos, 1e-9) {
		t.Fatalf("MachineToWork() = %+v, want %+v", roundTrip, wpos)
	}
}

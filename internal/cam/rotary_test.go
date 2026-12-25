package cam_test

import (
	"strings"
	"testing"

	"github.com/cumminsd/cnc-controller/internal/cam"
)

func TestGenerateRotarySurfacingG93(t *testing.T) {
	nc, err := cam.GenerateRotarySurfacing(cam.RotarySurfacingConfig{
		LengthXMM:    100,
		StartDiamMM:  54,
		TargetDiamMM: 50,
		StepdownMM:   2.0,
		StepoverMM:   5.0,
		ToolDiamMM:   6.35,
		FeedMMPerMin: 800,
		SpindleRPM:   14000,
		SafeZ:        35,
	})
	if err != nil {
		t.Fatalf("GenerateRotarySurfacing error: %v", err)
	}
	for _, want := range []string{"G93", "G94", "A360.000", "Z25.000", "M30"} {
		if !strings.Contains(nc, want) {
			t.Fatalf("missing %q in rotary surfacing output:\n%s", want, nc)
		}
	}
}

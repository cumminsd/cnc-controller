package version_test

import (
	"testing"

	"github.com/cumminsd/cnc-controller/internal/version"
)

func TestValidateBuildVersion(t *testing.T) {
	tests := []struct {
		name    string
		ver     string
		wantErr bool
	}{
		{name: "valid dev version", ver: "0.1.0-dev", wantErr: false},
		{name: "valid release version", ver: "1.2.3", wantErr: false},
		{name: "empty version fails fast", ver: "", wantErr: true},
		{name: "v prefix rejected", ver: "v0.1.0", wantErr: true},
		{name: "invalid semver rejected", ver: "0.1", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := version.Validate(tc.ver)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate(%q) error = %v, wantErr %v", tc.ver, err, tc.wantErr)
			}
		})
	}
}

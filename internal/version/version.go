package version

import (
	"fmt"
	"regexp"
)

// BuildVersion is injected at build time via -ldflags from VERSION.
var BuildVersion string

var semverPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)

// Validate ensures a build version is present and matches bare X.Y.Z or X.Y.Z-suffix.
func Validate(v string) error {
	if v == "" {
		return fmt.Errorf("build version is required (must be injected via Taskfile build)")
	}
	if !semverPattern.MatchString(v) {
		return fmt.Errorf("invalid build version %q: expected X.Y.Z or X.Y.Z-dev", v)
	}
	return nil
}

// Current returns the validated build version or an error if not injected.
func Current() (string, error) {
	if err := Validate(BuildVersion); err != nil {
		return "", err
	}
	return BuildVersion, nil
}

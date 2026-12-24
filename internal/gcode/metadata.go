package gcode

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

const (
	MetaGeneratorPrefix = "cnc-controller:generator="
	MetaSourcePrefix    = "cnc-controller:source="
)

// Metadata holds embedded provenance comments from cnc-controller generated G-code.
type Metadata struct {
	GeneratedByMe bool   `json:"generatedByMe"`
	Generator     string `json:"generator,omitempty"`
	SourcePath    string `json:"sourcePath,omitempty"`
}

func sanitizeCommentValue(s string) string {
	r := strings.NewReplacer("(", "[", ")", "]", "\r", " ", "\n", " ")
	return strings.TrimSpace(r.Replace(s))
}

// FormatHeader builds GRBL-safe provenance comments for generated G-code.
func FormatHeader(version, sourcePath string) string {
	var b strings.Builder
	gen := "cnc-controller"
	if strings.TrimSpace(version) != "" {
		gen += " " + sanitizeCommentValue(version)
	}
	fmt.Fprintf(&b, "(%s%s)\n", MetaGeneratorPrefix, gen)
	if strings.TrimSpace(sourcePath) != "" {
		fmt.Fprintf(&b, "(%s%s)\n", MetaSourcePrefix, sanitizeCommentValue(sourcePath))
	}
	return b.String()
}

// ParseMetadata extracts cnc-controller provenance comments from a G-code stream.
func ParseMetadata(r io.Reader) Metadata {
	var meta Metadata
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
			line = strings.TrimSpace(line[1 : len(line)-1])
		} else if strings.HasPrefix(line, ";") {
			line = strings.TrimSpace(line[1:])
		} else {
			continue
		}

		if strings.HasPrefix(line, MetaGeneratorPrefix) {
			meta.GeneratedByMe = true
			meta.Generator = strings.TrimSpace(strings.TrimPrefix(line, MetaGeneratorPrefix))
		} else if strings.HasPrefix(line, MetaSourcePrefix) {
			meta.SourcePath = strings.TrimSpace(strings.TrimPrefix(line, MetaSourcePrefix))
		}
	}
	return meta
}

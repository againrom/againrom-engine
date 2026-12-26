package main

import (
	_ "embed"
	"strings"

	"againrom/internal/buildinfo"
)

// versionFile is the program's tracked VERSION file, one MAJOR.MINOR.PATCH
// line, embedded so a plain "go build" carries it.
//
//go:embed VERSION
var versionFile string

var program = buildinfo.Program{Name: "starter", Source: versionFile}

func versionLine() string { return program.Line() }

// shortVersion is a version as the front page shows it: 1.0 for 1.0.0.
func shortVersion(v string) string {
	if strings.Count(v, ".") == 2 {
		return strings.TrimSuffix(v, ".0")
	}
	return v
}

func shortRevision() string { return buildinfo.Short(7) }

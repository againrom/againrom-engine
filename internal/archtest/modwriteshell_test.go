package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The row writing and the read-back check of a written mod file live in one
// shell, writeRowFile; no other file of the package compares written rows
// itself (sameRows, slices.EqualFunc or maps.Equal) or calls writeRows.
func TestModFilesAreWrittenByOneShell(t *testing.T) {
	files, err := filepath.Glob("../../pkg/mod/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || filepath.Base(file) == "missionwrite.go" {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range []string{"sameRows(", "writeRows(", "slices.EqualFunc(", "maps.Equal("} {
			if strings.Contains(string(src), call) {
				t.Errorf("%s uses %s outside the shared shell", file, call)
			}
		}
	}
}

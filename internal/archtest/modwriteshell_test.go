package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The read-back check of a written mod file lives in one shell,
// writeRowFile; no other writer compares rows itself.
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
		if strings.Contains(string(src), "sameRows(") {
			t.Errorf("%s compares written rows outside the shared shell", file)
		}
	}
}

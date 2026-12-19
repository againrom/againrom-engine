package archtest

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestWindowRowReadOnlyBySelector: the selected window row of the object
// window is touched in pkg/ui only by the rule selector in mapeditorobject.go
// and its field in mapeditormode.go.
func TestWindowRowReadOnlyBySelector(t *testing.T) {
	dir := filepath.Join(moduleRootForTest(t), "pkg", "ui")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "mapeditorobject.go" || name == "mapeditormode.go" {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, ".windowRow") {
				hits = append(hits, name+":"+strconv.Itoa(i+1))
			}
		}
	}
	if len(hits) != 0 {
		t.Fatalf("window row read outside the rule selector: %v", hits)
	}
}

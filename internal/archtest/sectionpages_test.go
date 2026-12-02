package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestSectionPagesReadOnlyByTheStore: the workspace's section text file is
// read in pkg/game only by the row's page store in mapmessagestore.go.
func TestSectionPagesReadOnlyByTheStore(t *testing.T) {
	dir := filepath.Join(moduleRootForTest(t), "pkg", "game")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	read := regexp.MustCompile(`\.Sections\b`)
	var hits []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "mapmessagestore.go" {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if read.MatchString(line) {
				hits = append(hits, name+":"+strconv.Itoa(i+1))
			}
		}
	}
	if len(hits) != 0 {
		t.Fatalf("section pages read outside the page store: %v", hits)
	}
}

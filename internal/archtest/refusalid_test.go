package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRefusalWordsAreNotChosenByIdInTheWindow keeps the rewrite of a refusal's
// word and figures with the refusal (mod.WordRefusal.ReadWith): the window
// never branches on a refusal's id.
func TestRefusalWordsAreNotChosenByIdInTheWindow(t *testing.T) {
	files, err := filepath.Glob("../../pkg/game/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, ".ID == \"editor.mod.") || strings.Contains(line, "case \"editor.mod.warn.") {
				t.Errorf("%s:%d branches on a refusal id: %s", filepath.Base(name), i+1, strings.TrimSpace(line))
			}
		}
	}
}

package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTalkWithRepliesHasOneWalk keeps the walk of a talk whose pages offer
// replies in one file: a map and a town give it their rules as functions and
// build no walk or reply row of their own.
func TestTalkWithRepliesHasOneWalk(t *testing.T) {
	files, err := filepath.Glob("../../pkg/game/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	for _, name := range files {
		if base := filepath.Base(name); base == "dialoguereplies.go" || strings.HasSuffix(base, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, lit := range []string{"talkWalk{", "dialogueReply{"} {
			if strings.Contains(string(b), lit) {
				t.Errorf("%s builds %s}; a talk with replies is walked by newTalkWalk", name, lit)
			}
		}
	}
}

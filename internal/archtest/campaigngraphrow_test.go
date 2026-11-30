package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCampaignGraphLayoutHasNoGameBranch keeps the campaign graph one layout:
// where its nodes come from is the campaign's graph row, not a bank test.
func TestCampaignGraphLayoutHasNoGameBranch(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "pkg", "game", "campaigngraph.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "hasBank()") {
		t.Error("campaigngraph.go branches on hasBank(); supply it in graphRowOf")
	}
}

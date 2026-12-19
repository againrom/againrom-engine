package game

import (
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// Deleting a tavern quest row removes the row's voice file only when no other
// dialogue of the mod names it, and a copy of the same install path held in a
// language folder stays; one undo restores the row's files.
func TestDeletingATavernQuestRowKeepsVoicesTheModStillUses(t *testing.T) {
	e, _, dir := handoutEditFixture(t, "english", "")
	tool, must := editorMCP(t, e)
	h := modHarness{e: e, dir: dir, tool: tool, must: must}
	h.x = h.edits().inspector
	scope := ui.ModTownsScope
	added, speaker, voice := tavernQuestPage(t, h)
	pageWrite(t, h, scope, []any{row(added, "talk", "ford")})
	wavs := func() []string {
		var out []string
		for name, b := range h.edits().workspace.Project.Files {
			if b != nil && strings.HasSuffix(strings.ToLower(name), "/quest.wav") {
				out = append(out, name)
			}
		}
		return out
	}
	common := "files/common/" + voice
	h.edits().workspace.Project.Files["files/en/"+voice] = h.edits().workspace.Project.Files[common]
	pageWrite(t, h, scope, []any{map[string]any{"key": added, "remove": true}})
	if left := wavs(); len(left) != 1 || left[0] != "files/en/"+voice {
		t.Fatalf("deleting the row left %v, want only the language copy", left)
	}
	h.must("undo", map[string]any{})
	if back := wavs(); len(back) != 2 {
		t.Fatalf("undo left %v", back)
	}
	h.must("write_dialogue", map[string]any{"name": "other", "folder": mod.ModDialogs, "nodes": []map[string]any{
		{"id": 1, "speaker": atoiOK(t, speaker), "voice": voice, "text": map[string]string{"en": "x", "ru": "x"}}}})
	pageWrite(t, h, scope, []any{map[string]any{"key": added, "remove": true}})
	if left := wavs(); len(left) != 2 {
		t.Fatalf("deleting the row removed a voice another dialogue names: %v", left)
	}
}

func atoiOK(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

package game

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// A page write over a held picture asks, then replaces it with confirmed.
func TestPageWriteOverAHeldPictureAsksThenReplaces(t *testing.T) {
	h := filesMod(t)
	scope := ui.ModFilesScope
	text, _ := assetFile(t, "event02.txt", []byte("Page two, English"))
	h.set(t, scope, importKey("en", filesText), text)
	first, _ := assetFile(t, "a.bmp", filesBMP(4, 3))
	pageWrite(t, h, scope, []any{row("install."+filesPicture, "common", first)})

	bytesB := filesBMP(4, 3)
	bytesB[len(bytesB)-1] ^= 0x7f
	again, _ := assetFile(t, "b.bmp", bytesB)
	heldText, rel := "held.files/en/"+filesText, "files/common/"+filesPicture
	rows := []any{row("install."+filesPicture, "common", again), map[string]any{"key": heldText, "remove": true}}

	noQuestion := toolError(t, h.tool("write_files", map[string]any{"rows": rows, "confirmed": true}))
	if !strings.Contains(noQuestion, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("a confirmed write with no question was refused with %q", noQuestion)
	}
	pageRefuses(t, h, scope, rel, rows)
	if bytes.Equal(h.edits().workspace.Project.Files[rel], bytesB) {
		t.Fatal("the write that asked replaced the file")
	}

	s := h.edits()
	steps := len(s.undoWorkspace)
	h.must("write_files", map[string]any{"rows": rows, "confirmed": true})
	s = h.edits()
	if len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the answered write took %d undo steps", len(s.undoWorkspace)-steps)
	}
	if !bytes.Equal(s.workspace.Project.Files[rel], bytesB) || s.workspace.Project.Files["files/en/"+filesText] != nil {
		t.Fatal("the answered write did not replace the picture and drop the held file in one step")
	}
	h.must("undo", map[string]any{})
	if bytes.Equal(h.edits().workspace.Project.Files[rel], bytesB) || h.edits().workspace.Project.Files["files/en/"+filesText] == nil {
		t.Fatal("one undo did not take the picture and the page's other row back")
	}
	again2 := toolError(t, h.tool("write_files", map[string]any{"rows": rows, "confirmed": true}))
	if !strings.Contains(again2, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("the answer was taken twice: %q", again2)
	}
}

// A ground added over a held strip file asks, then replaces it.
func TestTerrainGroundOverHeldStripsAsks(t *testing.T) {
	s, dir := terrainPage(t)
	stale := filepath.Join(dir, filepath.FromSlash(modStripFile(13, 0)))
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	steps := len(s.undoWorkspace)
	_, err := s.SetWorkspaceField(ui.ModTerrainScope, terrainAddKey, groundPNG(t, "Glacier.png", groupPictureOf(t)))
	var ask *ui.WorkspaceConfirmation
	if !errors.As(err, &ask) || ask.Action != modAssetReplaceKey || !strings.Contains(ask.Message, modStripFile(13, 0)) {
		t.Fatalf("the ground over a held strip answered %v", err)
	}
	if len(s.undoWorkspace) != steps {
		t.Fatal("the question changed the project")
	}
	if _, err := s.SetWorkspaceField(ui.ModTerrainScope, modAssetReplaceKey, "confirmed"); err != nil {
		t.Fatal(err)
	}
	if len(s.undoWorkspace) != steps+1 {
		t.Fatalf("the answer took %d undo steps", len(s.undoWorkspace)-steps)
	}
	if got := s.workspace.Project.Files[modStripFile(13, 0)]; len(got) < 5 || bytes.Equal(got, []byte("held")) {
		t.Fatalf("the answer left the strip as %d bytes", len(got))
	}
}

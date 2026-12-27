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

	noQuestion := toolError(t, h.tool("set", map[string]any{"at": "mod/files", "rows": rows, "confirmed": true}))
	if !strings.Contains(noQuestion, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("a confirmed write with no question was refused with %q", noQuestion)
	}
	pageRefuses(t, h, scope, rel, rows)
	if msg := toolError(t, h.tool("set", map[string]any{"at": "mod/files", "rows": rows[:1], "confirmed": true})); !strings.Contains(msg, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("a different batch answered the question: %s", msg)
	}
	if bytes.Equal(h.edits().workspace.Project.Files[rel], bytesB) {
		t.Fatal("the write that asked replaced the file")
	}

	s := h.edits()
	steps := len(s.undoWorkspace)
	h.must("set", map[string]any{"at": "mod/files", "rows": rows, "confirmed": true})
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
	again2 := toolError(t, h.tool("set", map[string]any{"at": "mod/files", "rows": rows, "confirmed": true}))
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

func TestRowReplacementNamesBothFilesBeforeConfirmation(t *testing.T) {
	h := filesMod(t)
	first, _ := assetFile(t, "first.txt", []byte("Original"))
	for _, lang := range []string{"common", "en"} {
		h.set(t, ui.ModFilesScope, importKey(lang, filesText), first)
	}
	common, _ := assetFile(t, "common.txt", []byte("Common"))
	en, _ := assetFile(t, "english.txt", []byte("English"))
	args := map[string]any{"at": "mod/files", "rows": []any{row("install."+filesText, "common", common, "en", en)}}
	before := workspaceBytes(h.edits().workspace)
	question := toolError(t, h.tool("set", args))
	for _, path := range []string{"files/common/" + filesText, "files/en/" + filesText} {
		if !strings.Contains(question, path) {
			t.Fatalf("missing %s in %q", path, question)
		}
	}
	toolError(t, h.tool("set", map[string]any{"at": "mod/package", "fields": map[string]string{ui.ModAssetReplaceKey: "confirmed"}}))
	toolError(t, h.tool("add", map[string]any{"at": "mod/assets", "confirmed": true}))
	toolError(t, h.tool("set", map[string]any{"at": "tabs/0/mod/files", "rows": args["rows"], "confirmed": true}))
	if !bytes.Equal(before, workspaceBytes(h.edits().workspace)) {
		t.Fatal("a different command replaced files")
	}
	args["confirmed"] = true
	h.must("set", args)
	files := h.edits().workspace.Project.Files
	if string(files["files/common/"+filesText]) != "Common" || string(files["files/en/"+filesText]) != "English" {
		t.Fatal("the matching answer did not replace both files")
	}
	h.must("undo", map[string]any{})
	if !bytes.Equal(before, workspaceBytes(h.edits().workspace)) {
		t.Fatal("one undo did not restore both files")
	}
	delete(args, "confirmed")
	toolError(t, h.tool("set", args))
	if _, err := h.edits().SetWorkspaceField("package", "title", "Changed draft"); err != nil {
		t.Fatal(err)
	}
	args["confirmed"] = true
	if msg := toolError(t, h.tool("set", args)); !strings.Contains(msg, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("a different draft answered the question: %s", msg)
	}
}

package game

import (
	"bytes"
	"encoding/json"
	"image/color"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/ui"
)

// filesMod is an editor over the files page's fixture install with a new
// mod made in its mods folder, which the starter does not enable.
func filesMod(t *testing.T) modHarness {
	t.Helper()
	return modFieldsMod(t, func(t *testing.T, x *MapInspector) string { return filesInstall(t, x, &[]string{}) })
}

// The files page reads whole as rows: each install path it lists by its
// filter, a field a language folder, and each file the mod holds. The read
// takes the page's filter, which the page then shows. One write imports a
// replacement and drops a held file as one undo step, and the saved mod
// loads as the read shows it; an import over a held file and an import the
// folder's rule refuses are refused in the page's words, the mod, its
// history and its folder as they were.
func TestReadWriteFilesPage(t *testing.T) {
	h := filesMod(t)
	scope := ui.ModFilesScope
	text, _ := assetFile(t, "event02.txt", []byte("Page two, English"))
	h.set(t, scope, importKey("en", filesText), text)
	read := nestedReadShowsPage(t, h, scope)
	heldText := "held.files/en/" + filesText
	escaped := "mod/files/" + strings.ReplaceAll(heldText, "/", "~1")
	if got := commandReport(t, h.must("read", map[string]any{"at": escaped})); got["key"] != heldText {
		t.Fatalf("escaped path %s gives %v", escaped, got)
	}
	for _, key := range []string{"install." + filesPicture, "install." + filesText, "install." + filesSound, heldText} {
		if _, ok := read.rows[key]; !ok {
			t.Fatalf("read mod/files has no row %s: %v", key, slices.Sorted(maps.Keys(read.rows)))
		}
	}
	if read.rows["install."+filesPicture].Group != filesPicture || read.value(t, heldText, "drop") != "" {
		t.Fatalf("read mod/files rows: %+v", read.Rows)
	}

	r := h.must("read", map[string]any{"at": "mod/files", "filter": ".WAV"})
	var filtered nestedPageRead
	if err := json.Unmarshal([]byte(r.Content[0].Text), &filtered); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, row := range filtered.Rows {
		keys = append(keys, row.Key)
	}
	if !slices.Equal(keys, []string{heldText, "install." + filesSound}) {
		t.Fatalf("read mod/files filter .WAV gives rows %v", keys)
	}
	if _, ok := filesField(h.edits(), importKey("common", filesPicture)); ok {
		t.Fatal("the page does not show the filter the read set")
	}
	h.must("read", map[string]any{"at": "mod/files", "filter": ""})

	picture, _ := assetFile(t, "a.bmp", filesBMP(4, 3))
	w := pageWrite(t, h, scope, []any{row("install."+filesPicture, "common", picture), map[string]any{"key": heldText, "remove": true}})
	heldPicture := "held.files/common/" + filesPicture
	if got := w["rows"].([]any); got[0] != "install."+filesPicture || got[1] != "" {
		t.Fatalf("the write names its rows %v", got)
	}
	read = nestedReadShowsPage(t, h, scope)
	if _, ok := read.rows[heldText]; ok {
		t.Fatal("the dropped file is still held")
	}
	if _, ok := read.rows[heldPicture]; !ok {
		t.Fatalf("the imported file is not held: %v", slices.Sorted(maps.Keys(read.rows)))
	}

	again, _ := assetFile(t, "b.bmp", filesBMP(4, 3))
	disk := tree(t, h.dir)
	pageRefuses(t, h, scope, strings.SplitN(h.x.word("editor.asset.replace"), "%s", 2)[0], []any{row("install."+filesPicture, "common", again)})
	wide, _ := assetFile(t, "wide.bmp", filesBMP(5, 3))
	pageRefuses(t, h, scope, "the picture is 5x3; the install's is 4x3", []any{row("install."+filesSound, "common", text), row("install."+filesPicture, "en", wide)})
	if !reflect.DeepEqual(disk, tree(t, h.dir)) {
		t.Fatal("a refused write changed the mod's folder")
	}

	h.set(t, "package", "save", "")
	_, res := h.loaded(t)
	var saved []string
	for _, f := range res.Files.Files {
		saved = append(saved, "held."+f.File)
	}
	if !slices.Equal(saved, []string{heldPicture}) {
		t.Fatalf("the mod reader finds files %v, the page shows %s", saved, heldPicture)
	}
}

// add at mod/assets makes the import W's package route makes: the same draft
// in one undo step; a file the mod holds under that name asks first and
// changes nothing until confirmed answers it; a file the kind's reader
// refuses is refused in its words. move at mod/assets presses W's Move old
// paths: refused over unsaved changes, and after a save it answers W's note.
func TestImportModAssetIsTheWindowsImport(t *testing.T) {
	h := filesMod(t)
	source, data := assetFile(t, "Sword.PNG", assetPNG(t, 8, 8, color.RGBA{R: 200, A: 255}))
	const rel = "assets/items/sword.png"
	s := h.edits()
	before, steps := workspaceBytes(s.workspace), len(s.undoWorkspace)
	r := commandReport(t, h.must("add", map[string]any{"at": "mod/assets/items", "path": source}))
	s = h.edits()
	if len(s.undoWorkspace) != steps+1 || !bytes.Equal(s.workspace.Project.Files[rel], data) || !strings.Contains(r["imported"].(string), rel) {
		t.Fatalf("add at mod/assets: %d steps, %v", len(s.undoWorkspace)-steps, r)
	}
	typed := workspaceBytes(s.workspace)
	h.must("undo", map[string]any{})
	if s = h.edits(); !bytes.Equal(before, workspaceBytes(s.workspace)) {
		t.Fatal("one undo did not take the import back")
	}
	if _, err := s.SetWorkspaceField("package", modAssetImportKey+"items", source); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(typed, workspaceBytes(h.edits().workspace)) {
		t.Fatal("add at mod/assets and W's import leave different drafts")
	}

	next, other := assetFile(t, "sword.png", assetPNG(t, 9, 9, color.RGBA{G: 200, A: 255}))
	s = h.edits()
	before, steps = workspaceBytes(s.workspace), len(s.undoWorkspace)
	r = commandReport(t, h.must("add", map[string]any{"at": "mod/assets/items", "path": next}))
	asks, _ := r["asks"].(map[string]any)
	if s = h.edits(); asks["key"] != modAssetReplaceKey || !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("an import over a held file: %v", r)
	}
	if msg := toolError(t, h.tool("add", map[string]any{"at": "mod/assets/items", "path": next, "confirmed": true})); !strings.Contains(msg, "answer its question alone") {
		t.Fatalf("confirmed with a path: %q", msg)
	}
	h.must("add", map[string]any{"at": "mod/assets", "confirmed": true})
	if s = h.edits(); len(s.undoWorkspace) != steps+1 || !bytes.Equal(s.workspace.Project.Files[rel], other) {
		t.Fatal("confirmed did not replace the file in one step")
	}
	if msg := toolError(t, h.tool("add", map[string]any{"at": "mod/assets", "confirmed": true})); !strings.Contains(msg, h.x.word("editor.mod.noquestion")) {
		t.Fatalf("confirmed with no question: %q", msg)
	}

	bad, _ := assetFile(t, "notes.txt", []byte("words"))
	before, steps = workspaceBytes(s.workspace), len(s.undoWorkspace)
	msg := toolError(t, h.tool("add", map[string]any{"at": "mod/assets/items", "path": bad}))
	if s = h.edits(); !strings.Contains(msg, "notes.txt") || !bytes.Equal(before, workspaceBytes(s.workspace)) || len(s.undoWorkspace) != steps {
		t.Fatalf("a text as an item picture: %q", msg)
	}

	if msg := toolError(t, h.tool("move", map[string]any{"at": "mod/assets"})); !strings.Contains(msg, h.x.word("editor.mod.err.movedirty")) {
		t.Fatalf("move at mod/assets over unsaved changes: %q", msg)
	}
	h.set(t, "package", "save", "")
	if r := commandReport(t, h.must("move", map[string]any{"at": "mod/assets"})); r["moved"] != h.x.word("editor.mod.nomove") {
		t.Fatalf("move at mod/assets after a save: %v", r)
	}
}

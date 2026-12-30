package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
)

func inPlaceEdits(t *testing.T, source string) *mapInspectionEdits {
	t.Helper()
	m := built(t, cleanOptions(), nil, nil)
	return &mapInspectionEdits{inspector: checkInspector(), model: m, source: source, saved: m.Bytes()}
}

func TestSaveInPlaceWritesTheOwnFileAndLeavesNoTemporary(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "map.alm")
	if err := os.WriteFile(source, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := inPlaceEdits(t, source)
	if p, ok := s.OwnFile(); !ok || p != source {
		t.Fatalf("OwnFile %q %v", p, ok)
	}
	if err := s.model.SetUnitField(0, "owner", 1); err != nil {
		t.Fatal(err)
	}
	got, err := s.SaveInPlace()
	if err != nil || got != source {
		t.Fatalf("SaveInPlace %q %v", got, err)
	}
	if b, err := os.ReadFile(source); err != nil || string(b) != string(mustSaveBytes(t, s)) {
		t.Fatalf("written map: %v", err)
	}
	if s.Dirty() {
		t.Fatal("dirty after Save")
	}
	if names, _ := filepath.Glob(filepath.Join(dir, ".map-*")); len(names) != 0 {
		t.Fatalf("temporary left: %v", names)
	}
}

func TestSaveInPlaceIsRefusedWhereThereIsNoOwnFile(t *testing.T) {
	dir := t.TempDir()
	for _, source := range []string{"new/80x80", "scenario/20.alm", "loose/a.alm", filepath.Join(dir, "missing.alm")} {
		s := inPlaceEdits(t, source)
		if _, ok := s.OwnFile(); ok {
			t.Fatalf("%q has an own file", source)
		}
		if _, err := s.SaveInPlace(); err == nil {
			t.Fatalf("%q saved in place", source)
		}
	}
	// A first Save As makes the chosen file the own file.
	s := inPlaceEdits(t, "scenario/20.alm")
	target := filepath.Join(dir, "out.alm")
	if _, err := s.SaveAs(target); err != nil {
		t.Fatal(err)
	}
	if p, ok := s.OwnFile(); !ok || p != target {
		t.Fatalf("after Save As: %q %v", p, ok)
	}
	// Save As onto the map's own file overwrites it as Save does.
	if err := s.model.SetUnitField(0, "hp", 100); err != nil {
		t.Fatal(err)
	}
	want := mustSaveBytes(t, s)
	if got, err := s.SaveAs(target); err != nil || got != target || s.Dirty() {
		t.Fatalf("Save As over the own file: %q %v, dirty %v", got, err, s.Dirty())
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != string(want) {
		t.Fatalf("Save As over the own file wrote %d bytes, %v", len(b), err)
	}
}

func TestSaveInPlaceWritesAMapWithErrors(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "map.alm")
	if err := os.WriteFile(source, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := errorEdits(t, source)
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(source); string(b) != string(mustSaveBytes(t, s)) {
		t.Fatal("the save did not write the file")
	}
}

func TestSaveInPlaceNeverWritesIntoAnInstall(t *testing.T) {
	base := t.TempDir()
	en, ru := filepath.Join(base, "gameversions", "en"), filepath.Join(base, "gameversions", "ru")
	for _, dir := range []string{en, ru} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{en, ru} {
		path := filepath.Join(dir, "own.alm")
		if err := os.WriteFile(path, []byte("sentinel"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := writeEditedMap(en, path, path, []byte("changed"), true, nil); err == nil {
			t.Fatalf("overwrite into %s accepted", dir)
		}
		if b, _ := os.ReadFile(path); string(b) != "sentinel" {
			t.Fatalf("%s changed", path)
		}
	}
	if _, err := writeEditedMap(en, "x", filepath.Join(base, "none.txt"), nil, true, nil); err == nil {
		t.Fatal("non-.alm accepted")
	}
	dirTarget := filepath.Join(base, "d.alm")
	if err := os.Mkdir(dirTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := writeEditedMap(en, dirTarget, dirTarget, []byte("x"), true, nil); err == nil {
		t.Fatal("directory replaced")
	}
}

func TestSaveInPlaceRewritesOwnTextsFolderOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "map.alm")
	folder := filepath.Join(dir, "map.text")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "stale.txt"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(folder+".old", "translation")
	if err := os.Mkdir(filepath.Dir(backup), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	pages := map[string][]byte{"title.txt": []byte("fresh")}
	if _, err := writeEditedMapPages("", path, path, []byte("new"), mapCompanions{pages: pages, own: true}, "en", true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "title.txt")); string(b) != "fresh" {
		t.Fatalf("pages %q", b)
	}
	if _, err := os.Stat(filepath.Join(folder, "stale.txt")); err == nil {
		t.Fatal("stale page kept")
	}
	if err := checkWritten(backup, []byte("keep")); err != nil {
		t.Fatal(err)
	}
	drafts := filepath.Join(folder, "en", "drafts")
	if err := os.MkdirAll(drafts, 0700); err != nil {
		t.Fatal(err)
	}
	if err := readPageTree(dir, "map.text", map[string][]byte{}, true, "en"); err == nil {
		t.Fatal("strict export skipped nested drafts")
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("map %q", b)
	}
	// A texts path that is a file is not the map's own folder: not replaced,
	// the map still saves and the note says what was not written.
	other := filepath.Join(dir, "two.alm")
	if err := os.WriteFile(other, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.text"), []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := writeEditedMapPages("", other, other, []byte("new"), mapCompanions{pages: pages, own: true}, "en", true); err == nil {
		t.Fatal("a texts path that is a file was replaced")
	}
	s := inPlaceEdits(t, other)
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "two.text")); string(b) != "file" {
		t.Fatal("texts path changed")
	}
}

// detachSource removes the host file an editor opened, so its map has no file
// of its own and Save asks for a name.
func detachSource(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// damagedSacksMap is a map whose header counts two sacks and whose sack
// section holds one, with 50 gold.
func damagedSacksMap() []byte {
	b, le := synth.ALM(synth.ALMOptions{Width: 24, Height: 24}), binary.LittleEndian
	at := alm.FileHeaderSize
	le.PutUint32(b[at+alm.RecordHeaderSize+alm.MetaLootCount:], 2)
	for le.Uint32(b[at+alm.RecordTypeID:]) != 8 {
		at += alm.RecordHeaderSize + int(le.Uint32(b[at+alm.RecordPayloadSize:]))
	}
	sack := make([]byte, alm.LootHeadWide)
	le.PutUint32(sack[alm.LootGold:], 50)
	le.PutUint32(b[at+alm.RecordPayloadSize:], uint32(len(sack)))
	at += alm.RecordHeaderSize
	return append(append(bytes.Clone(b[:at]), sack...), b[at:]...)
}

// A map with a damaged sack section opens with a note and is saved with the
// sacks that read; the file it was opened from stays as a copy, once.
func TestSaveOfAMapWithDamagedSacksKeepsTheEditAndTheOldFile(t *testing.T) {
	f, e := workspaceFixture(t)
	path, damaged := filepath.Join(t.TempDir(), "old.alm"), damagedSacksMap()
	writeFileAll(t, path, damaged)
	if err := e.Open(path); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.Message(), f.x.word("editor.open.sacks")) {
		t.Fatalf("the open says %q", e.Message())
	}
	s := formHost(e)
	if rows := ofRule(s.Report(), "sack-unreadable"); len(rows) != 0 {
		t.Errorf("repeated the open note after repair: %+v", rows)
	}
	for _, name := range []string{"First", "Second"} {
		if _, err := s.SetWorkspaceField("metadata", "name", name); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SaveInPlace(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := alm.Open(b)
		if err != nil {
			t.Fatal(err)
		}
		if loot, err := m.Loot(); err != nil || len(loot.Records) != 1 || loot.Records[0].Gold != 50 || !bytes.Contains(b, []byte(name)) {
			t.Fatalf("%s: the saved map holds sacks %+v, %v", name, loot, err)
		}
		copies, _ := filepath.Glob(path + ".disk-*")
		if len(copies) != 1 {
			t.Fatalf("%s: copies %v", name, copies)
		}
		if b, err := os.ReadFile(copies[0]); err != nil || !bytes.Equal(b, damaged) {
			t.Fatalf("%s: the copy is not the old file: %v", name, err)
		}
	}
}

func TestModMapWithDamagedSacksKeepsOriginalWithoutArchives(t *testing.T) {
	f, _ := workspaceFixture(t)
	x := f.x
	x.archives = nil
	dir := writeEditorMod(t, t.TempDir(), treeModMissions)
	file := filepath.Join(dir, "maps", "en", "map.alm")
	damaged := damagedSacksMap()
	writeFileAll(t, file, damaged)
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	doc, err := x.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	s := doc.Edits.(*mapInspectionEdits)
	if _, err := s.SetWorkspaceField("metadata", "name", "Kept"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveInPlace(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || damagedSacks(b) || !bytes.Contains(b, []byte("Kept")) {
		t.Fatalf("map after save: %v", err)
	}
	copies, _ := filepath.Glob(file + ".disk-*")
	if len(copies) != 1 || !strings.Contains(s.SaveNote(), copies[0]) {
		t.Fatalf("copies %v, note %q", copies, s.SaveNote())
	}
	if b, err := os.ReadFile(copies[0]); err != nil || !bytes.Equal(b, damaged) {
		t.Fatalf("original map not kept: %v", err)
	}
}

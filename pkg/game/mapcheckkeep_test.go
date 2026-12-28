package game

import (
	"path/filepath"
	"testing"
	"time"

	"againrom/pkg/vfs"
)

func TestInstallPagesKeepReadsOncePerSetAndMission(t *testing.T) {
	var k installPagesKeep
	a, b := &vfs.FS{}, &vfs.FS{}
	for range 50 {
		got, err := k.pages(a, 3)
		if err != nil {
			t.Fatal(err)
		}
		got["own.txt"] = []byte("x") // the caller's map is its own
	}
	if k.reads != 1 {
		t.Fatalf("reads=%d, want 1 over many calls", k.reads)
	}
	if got, _ := k.pages(a, 3); len(got) != 0 {
		t.Fatalf("a caller's write reached the keep: %v", got)
	}
	_, _ = k.pages(a, 4)
	_, _ = k.pages(b, 4)
	if k.reads != 3 {
		t.Fatalf("reads=%d after another mission and another archive set, want 3", k.reads)
	}
}

func TestMapReportStampKeptUntilEditOrSecond(t *testing.T) {
	f, e := workspaceFixture(t)
	workspacePage(t, e, "event01.txt", "Before")
	dir := t.TempDir()
	source := filepath.Join(dir, "map.alm")
	if _, err := e.Document().Edits.(*mapInspectionEdits).SaveAs(source); err != nil {
		t.Fatal(err)
	}
	d, err := f.x.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Edits.(*mapInspectionEdits)
	now := time.Unix(1000, 0)
	s.clock = func() time.Time { return now }
	f.x.rules = []mapRule{{ID: "page", run: func(c *mapCheck) []mapHit { return []mapHit{{Text: string(c.pages.Files()["event01.txt"])}} }}}
	if got := s.Report(); len(got) != 1 || got[0].Text != "Before" {
		t.Fatalf("initial report=%v", got)
	}
	writeTestPlayInput(t, filepath.Join(dir, "map.text", "en", "event01.txt"), []byte("After!"))
	now = now.Add(900 * time.Millisecond)
	if got := s.Report(); got[0].Text != "Before" {
		t.Fatalf("a disk change inside the second changed the report: %v", got)
	}
	now = now.Add(200 * time.Millisecond)
	if got := s.Report(); got[0].Text != "After!" {
		t.Fatalf("a disk change was not seen after a second: %v", got)
	}
	// An edit made in the editor shows on the next call, inside the second.
	if _, err := s.SetWorkspaceField("pages", "page", "event01.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("pages", "body", "Workspace"); err != nil {
		t.Fatal(err)
	}
	if got := s.Report(); got[0].Text != "Workspace" {
		t.Fatalf("workspace edit not seen at once: %v", got)
	}
}

func TestSelectorKeepReadsOnceUntilArchivesOrModChange(t *testing.T) {
	var ruReads, enReads int
	ruFS, enFS := &vfs.FS{}, &vfs.FS{}
	ruFS.Overlay(LanguagePath, func() ([]byte, error) { ruReads++; return []byte("russian 1"), nil })
	enFS.Overlay(LanguagePath, func() ([]byte, error) { enReads++; return []byte("english 0"), nil })
	x := &MapInspector{archives: &Archives{Containers: ruFS}}
	wantRU := encodeHostText("Привет", 1, hostLatinWithoutCodePage)
	for range 50 {
		if got := x.faceEncode("Привет"); got != wantRU {
			t.Fatalf("ru faceEncode = %q, want %q", got, wantRU)
		}
		_ = x.faceEncode("Мир")
	}
	if ruReads != 1 || x.selectorKeep.reads != 1 {
		t.Fatalf("ruReads=%d keep.reads=%d over many strings, want 1", ruReads, x.selectorKeep.reads)
	}
	x.archives = &Archives{Containers: enFS}
	wantEN := encodeHostText("Привет", 0, hostLatinWithoutCodePage)
	if got := x.faceEncode("Привет"); got != wantEN {
		t.Fatalf("en faceEncode = %q, want %q", got, wantEN)
	}
	if enReads != 1 || x.selectorKeep.reads != 2 {
		t.Fatalf("enReads=%d keep.reads=%d after archives change, want 1 and 2", enReads, x.selectorKeep.reads)
	}
	x.setEditorMod(&editorMod{id: "m"})
	_ = x.faceEncode("Привет")
	if enReads != 2 || x.selectorKeep.reads != 3 {
		t.Fatalf("enReads=%d keep.reads=%d after mod change, want 2 and 3", enReads, x.selectorKeep.reads)
	}
}

func TestModStatusKeptWhileIdleAndRebuiltAfterEdit(t *testing.T) {
	_, s := contextEditor(t)
	n := firstModMapEdits(t, openInW(t, s, copyFixture(t, "reniesta")))
	first := n.ModStatus()
	if len(first.Warnings) == 0 {
		t.Fatal("expected initial warning on fixture mod")
	}
	first.Warnings[0].Text = "mutated"
	for range 20 {
		got := n.ModStatus()
		if len(got.Warnings) != len(first.Warnings) || got.Warnings[0].Text == "mutated" {
			t.Fatalf("idle ModStatus changed or leaked caller write: %+v", got)
		}
	}
	if n.statusKeep.builds != 1 {
		t.Fatalf("builds=%d over idle calls, want 1", n.statusKeep.builds)
	}
	if _, err := n.SetWorkspaceField("package", "remove", "confirmed"); err != nil {
		t.Fatal(err)
	}
	if after := n.ModStatus(); len(after.Warnings) != 0 {
		t.Fatalf("warnings after edit = %+v, want none", after.Warnings)
	}
	if n.statusKeep.builds != 2 {
		t.Fatalf("builds=%d after edit, want 2", n.statusKeep.builds)
	}
	if _, err := n.Undo(); err != nil {
		t.Fatal(err)
	}
	if undone := n.ModStatus(); len(undone.Warnings) != len(first.Warnings) {
		t.Fatalf("warnings after undo = %+v, want %d", undone.Warnings, len(first.Warnings))
	}
	if n.statusKeep.builds != 3 {
		t.Fatalf("builds=%d after undo, want 3", n.statusKeep.builds)
	}
}

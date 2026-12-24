package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// Unsaved work of a large mod reaches the recovery copy by the clock and by
// the panic path, the next start names it and opens it, and a save removes it.
func TestUnsavedWorkReachesTheDiskByTheClock(t *testing.T) {
	f, e := workspaceFixture(t)
	dir := writeEditorProjectFixture(t, e)
	const extra, size = 400, 64 << 10
	for i := range extra {
		writeTestPlayInput(t, filepath.Join(dir, "extra", fmt.Sprintf("%03d.txt", i)), bytes.Repeat([]byte{byte('a' + i%26)}, size))
	}
	if err := workspaceField(e, "package", 0, dir); err != nil {
		t.Fatal(err)
	}
	_ = e.Key("escape")
	s := e.Document().Edits.(*mapInspectionEdits)
	x := s.inspector
	now := time.Now()
	e.SetClock(func() time.Time { return now })
	tick := func(d time.Duration) time.Duration {
		now = now.Add(d)
		start := time.Now()
		if err := e.Update(); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	edit := func(name string) {
		if err := workspaceField(e, "metadata", 0, name); err != nil {
			t.Fatal(err)
		}
		workspacePage(t, e, "event01.txt", "Typed page")
		_ = e.Key("escape")
	}
	record := func() string {
		b, err := os.ReadFile(filepath.Join(x.recovery, recoveryRecordName))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	edit("First")
	tick(time.Second)
	tick(ui.ClockCopyEvery - time.Minute)
	if x.recovery != "" {
		t.Fatal("the copy is written before its time")
	}
	took := tick(time.Minute)
	start := time.Now()
	x.awaitCopy()
	t.Logf("first copy of %d files, %d MB: %v in the frame, %v more beside it", extra, extra*size>>20, took, time.Since(start))
	first := record()
	took = tick(ui.ClockCopyEvery)
	if x.awaitCopy(); record() != first {
		t.Fatal("unchanged work is written again")
	}
	t.Logf("unchanged work: %v in the frame", took)
	edit("Second")
	took = tick(ui.ClockCopyEvery)
	start = time.Now()
	x.awaitCopy()
	t.Logf("copy of changed work: %v in the frame, %v more beside it", took, time.Since(start))
	if record() == first {
		t.Fatal("changed work is not written")
	}

	// The panic path, as the frame loop takes it.
	edit("Third")
	g := e.Guarded()
	g.Draw(nil)
	err := g.Update()
	if err == nil || !strings.Contains(err.Error(), x.recovery) {
		t.Fatalf("the panic answered %v", err)
	}
	j, err := s.stageRecovery()
	if err != nil {
		t.Fatal(err)
	}
	holdsWork(t, f, j.folder, mustSaveBytes(t, s))

	next := func() *MapInspector {
		return &MapInspector{archives: f.x.archives, tiles: f.x.tiles, font: f.x.font, testPlay: f.x.testPlay}
	}
	if left := next().leftWork(); left != nil {
		t.Fatalf("a second editor is offered the work of the first, which runs: %+v", left)
	}
	_ = x.copies.hold.Close() // as the end of the process does
	x.copies.hold = nil
	later := next().Editor()
	left := next().leftWork()
	if left == nil || !strings.HasPrefix(left.Open, x.recovery) {
		t.Fatalf("the next start names %+v", left)
	}
	if err := later.Key("enter"); err != nil || later.Document() == nil || !strings.HasPrefix(later.Document().Source, x.recovery) {
		t.Fatalf("one press opened nothing of the copy: %v, %q", err, later.Message())
	}

	run := x.recovery
	if _, err := s.SaveIntoMod(); err != nil || e.Dirty() {
		t.Fatalf("the save: %v", err)
	}
	if _, err := os.Stat(run); !os.IsNotExist(err) || next().leftWork() != nil {
		t.Fatalf("the copy stays after a whole save: %v", err)
	}
}

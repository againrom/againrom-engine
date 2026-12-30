package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"againrom/pkg/formats/alm"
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
	// The end of the editor waits for the writer of a copy the author was told of.
	edit("Promised")
	x.copies.promised = true
	s.ClockCopy()
	s.DropClockCopy()
	if x.copies.done != nil {
		t.Fatal("the end of the editor leaves the copy being written")
	}
	x.copies.promised = false

	// The panic path, as the frame loop takes it.
	crash := func(t *testing.T, e *ui.MapEditor, x *MapInspector) {
		t.Helper()
		g := e.Guarded()
		g.Draw(nil)
		if err := g.Update(); err == nil || x.recovery == "" || !strings.Contains(err.Error(), x.recovery) {
			t.Fatalf("the panic answered %v", err)
		}
	}
	edit("Third")
	crash(t, e, x)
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

	t.Run("second format", func(t *testing.T) {
		start := func() *MapInspector {
			x := secondTestInspector(t)
			x.SetTestPlay(TestPlayHost{Profile: f.x.testPlay.Profile})
			t.Cleanup(x.leaveRecovery)
			return x
		}
		x := start()
		path := filepath.Join(t.TempDir(), "second.alm")
		original := secondFixtureMap()
		writeTestPlayInput(t, path, original)
		e := x.Editor()
		e.Layout(1280, 800)
		if err := e.Open(path); err != nil {
			t.Fatal(err)
		}
		s := e.Document().Edits.(*mapInspectionEdits)
		if _, err := s.SetField(ui.KindUnit, 0, "owner", 2); err != nil {
			t.Fatal(err)
		}
		want := mustSaveBytes(t, s)
		crash(t, e, x)
		run := x.recovery
		x.leaveRecovery()
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
			t.Fatalf("the crash changed the original map: %v", err)
		}
		next := start()
		left := next.leftWork()
		if left == nil || !strings.HasPrefix(left.Open, run) {
			t.Fatalf("the next start names %+v", left)
		}
		got, err := os.ReadFile(left.Open)
		if err != nil || alm.FormatOf(got) != alm.SecondFormat || !bytes.Equal(got, want) || bytes.Equal(got, original) {
			t.Fatalf("the recovery copy lacks the edited second-format map: %v", err)
		}
		later := next.Editor()
		if err := later.Key("enter"); err != nil || later.Document() == nil || !bytes.Equal(later.Document().SourceBytes, want) {
			t.Fatalf("the next start did not reopen the edited map: %v, %q", err, later.Message())
		}
	})

	// A file the work lost between two copies leaves the copy, of any kind.
	var c recoveryState
	run = t.TempDir()
	at := filepath.Join(run, "work")
	const kept = "maps/one.almx"
	lost := []string{"maps/one.dialogs/elder.toml", "maps/one.labels.toml", "maps/two.almx", "text/en/event01.txt"}
	whole := map[string][]byte{kept: []byte("one")}
	for _, name := range lost {
		whole[name] = []byte(name)
	}
	for _, files := range []map[string][]byte{whole, {kept: []byte("changed")}} {
		j := recoveryJob{run: run, folder: at, files: files, gone: c.lay("work", files)}
		if err := j.write(); err != nil {
			t.Fatal(err)
		}
		for _, name := range append([]string{kept}, lost...) {
			got, err := os.ReadFile(filepath.Join(at, filepath.FromSlash(name)))
			if want, holds := files[name]; holds != (err == nil) || !bytes.Equal(got, want) {
				t.Fatalf("the copy of %d files holds %q as %q, %v", len(files), name, got, err)
			}
		}
	}
}

func TestRecoveryKeepsTheOpenMapAmongIdenticalCopies(t *testing.T) {
	const own, twin = "maps/mill.almx", "maps/amill.almx"
	dir := filepath.Join(t.TempDir(), "ambush")
	for _, name := range millModFiles {
		writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(name)), millFile(t, name))
	}
	writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(twin)), millFile(t, own))
	_, start := contextEditor(t)
	project := openInW(t, start, dir)
	doc, err := project.openModMap(1, "")
	if err != nil || doc == nil {
		t.Fatalf("open mill: %v", err)
	}
	s := doc.Edits.(*mapInspectionEdits)
	talk, err := s.ReadDialogue("mill")
	if err != nil {
		t.Fatal(err)
	}
	talk.Nodes[0].Text["en"] = "Help the mill."
	if _, err := s.WriteDialogue("mill", talk); err != nil {
		t.Fatal(err)
	}
	job, err := s.stageRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if len(job.files[own]) == 0 || !bytes.Equal(job.files[twin], job.files[own]) ||
		!bytes.Equal(s.recoveryMap(), job.files[own]) || !bytes.Contains(job.files[millDialogueFile], []byte("Help the mill.")) {
		t.Fatal("expected identical maps and the edited mill dialogue")
	}
	if want := filepath.Join(job.folder, filepath.FromSlash(own)); job.record.Open != want {
		t.Fatalf("recovery opens %q, want %q", job.record.Open, want)
	}
}

func TestSecondRecoveryOpensWithTheEditedMessage(t *testing.T) {
	s, _ := secondEventTextHost(t, eventTextFixture)
	x := s.inspector
	x.testPlay = newTestPlayFixture(t).x.testPlay
	t.Cleanup(x.leaveRecovery)
	for _, field := range [][2]string{{"page", "event5"}, {"body", "Stop."}} {
		if _, err := s.SetWorkspaceField("pages", field[0], field[1]); err != nil {
			t.Fatal(err)
		}
	}
	clock, ok := ui.Seam[ui.InspectionClockCopy](s)
	if !ok {
		t.Fatal("no clock copy")
	}
	rescue, ok := ui.Seam[ui.InspectionRecovery](s)
	if !ok {
		t.Fatal("no crash copy")
	}
	clock.ClockCopy()
	x.awaitCopy()
	if err := clock.ClockCopyError(); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		x.leaveRecovery()
		left := x.leftWork()
		if left == nil {
			t.Fatal("missing recovery record")
		}
		if b, err := os.ReadFile(left.Open); err != nil || !bytes.Equal(b, mustSaveBytes(t, s)) {
			t.Fatalf("recovered map %q: %v", left.Open, err)
		}
		next := secondTestInspector(t)
		next.archives, next.testPlay = x.archives, x.testPlay
		d, err := next.Open(left.Open)
		if err != nil {
			t.Fatal(err)
		}
		back := d.Edits.(*mapInspectionEdits)
		if err := back.prepareWorkspace(); err != nil {
			t.Fatal(err)
		}
		if got := back.workspace.Pages[s.workspace.Sections]; !bytes.Equal(got, s.workspace.Pages[s.workspace.Sections]) {
			t.Fatalf("restored text %q, note %q", got, d.OpenNote)
		}
		left.Forget()
	}
	check()
	clock.ClockCopy()
	run := x.recovery
	clock.DropClockCopy()
	if _, err := os.Stat(run); run == "" || !os.IsNotExist(err) {
		t.Fatalf("discard left %q: %v", run, err)
	}
	if _, err := rescue.WriteRecovery(); err != nil {
		t.Fatal(err)
	}
	check()
}

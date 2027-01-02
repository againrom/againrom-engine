package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// gatedSaveFiles blocks the first temporary-file creation until released, which
// holds an automatic save inside its write.
type gatedSaveFiles struct {
	osSaveFileOps
	entered chan struct{}
	gate    chan struct{}
	once    sync.Once
}

func newGatedSaveFiles() *gatedSaveFiles {
	return &gatedSaveFiles{entered: make(chan struct{}), gate: make(chan struct{})}
}

func (g *gatedSaveFiles) CreateTemp(dir, pattern string) (saveTempFile, error) {
	g.once.Do(func() { close(g.entered) })
	<-g.gate
	return g.osSaveFileOps.CreateTemp(dir, pattern)
}

func asyncExport(t *testing.T, f *FrontEnd, s Snapshot, label string) []byte {
	t.Helper()
	view, detached := f.detachedExporter(s)
	q := newAutosaveQueue()
	var raw []byte
	q.submit(false, false, "", func() autosaveResult {
		var err error
		raw, _, err = view.playerMissionSave(detached, label)
		return autosaveResult{err: err}
	})
	q.wait()
	if q.busy() {
		t.Fatal("queue busy after wait")
	}
	if r := q.take(false); len(r) != 1 || r[0].err != nil {
		t.Fatalf("worker result %+v", r)
	}
	return raw
}

func TestAutosaveWorkerBytesEqualFrameThreadBytesInMission(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("async bytes")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	for _, ticks := range []int{0, 16, 37} {
		for range ticks {
			f.live.tick()
		}
		s, _, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := f.playerMissionSave(s, "timed autosave 1")
		if err != nil {
			t.Fatal(err)
		}
		if got := asyncExport(t, f, s, "timed autosave 1"); !bytes.Equal(got, want) {
			t.Fatalf("mission worker bytes differ from the frame-thread export after %d ticks", ticks)
		}
	}
}

func TestAutosaveWorkerBytesEqualFrameThreadBytesInTown(t *testing.T) {
	f := currentTrainingCity(t)
	s, _, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := f.playerMissionSave(s, "timed autosave 2")
	if err != nil {
		t.Fatal(err)
	}
	if got := asyncExport(t, f, s, "timed autosave 2"); !bytes.Equal(got, want) {
		t.Fatal("town worker bytes differ from the frame-thread export")
	}
}

// The export reads the captured value and the detached front end only. Running
// the mission, spending the purse and replacing the live driver while the
// worker holds the export leaves its bytes those of the capture.
func TestAutosaveExportIgnoresLaterFrameThreadChanges(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("async isolation")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		f.live.tick()
	}
	s, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := f.playerMissionSave(s, "timed autosave 1")
	if err != nil {
		t.Fatal(err)
	}
	view, detached := f.detachedExporter(s)
	q := newAutosaveQueue()
	started, release := make(chan struct{}), make(chan struct{})
	var got []byte
	q.submit(false, false, "", func() autosaveResult {
		close(started)
		<-release
		var err error
		got, _, err = view.playerMissionSave(detached, "timed autosave 1")
		return autosaveResult{err: err}
	})
	<-started
	for range 300 {
		f.live.tick()
	}
	if f.Town != nil {
		f.Town.gold += 5000
	}
	f.Carried = nil
	f.live = nil
	close(release)
	q.wait()
	if !bytes.Equal(got, want) {
		t.Fatal("later frame-thread changes reached the exported bytes")
	}
}

// The export runs on a worker while the frame thread keeps stepping the
// mission and taking new captures. Every worker output equals the export the
// frame thread made of the same capture before the worker started, and the Go
// runtime's concurrent map access check stays silent.
func TestAutosaveExportWhileTheFrameThreadKeepsRunning(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("async stress")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	q := newAutosaveQueue()
	for round := range 12 {
		s, _, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := f.playerMissionSave(s, "timed autosave 1")
		if err != nil {
			t.Fatal(err)
		}
		view, detached := f.detachedExporter(s)
		var got []byte
		q.submit(false, false, "", func() autosaveResult {
			var err error
			got, _, err = view.playerMissionSave(detached, "timed autosave 1")
			return autosaveResult{err: err}
		})
		for range 40 + round {
			f.live.tick()
			if _, _, err := f.Snapshot(true); err != nil {
				t.Fatal(err)
			}
		}
		q.wait()
		for _, r := range q.take(false) {
			if r.err != nil {
				t.Fatal(r.err)
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("round %d: worker bytes differ from the capture's frame-thread export", round)
		}
	}
}

func TestAutosaveQueueReleasesFinishedCaptures(t *testing.T) {
	q := newAutosaveQueue()
	started, release := make(chan struct{}), make(chan struct{})
	q.submit(false, true, "", func() autosaveResult {
		close(started)
		<-release
		return autosaveResult{}
	})
	<-started
	for range 3 {
		q.submit(false, true, "", func() autosaveResult { return autosaveResult{} })
	}
	q.mu.Lock()
	jobs := q.pending
	q.mu.Unlock()
	close(release)
	q.wait()
	for i, job := range jobs {
		if job != nil {
			t.Errorf("finished capture %d still held", i)
		}
	}
	if q.pending != nil || len(q.take(false)) != 4 {
		t.Fatal("idle queue should hold only the four results")
	}
}

func TestAutosaveQueueRunsJobsInOrderAndRecoversPanics(t *testing.T) {
	q := newAutosaveQueue()
	var mu sync.Mutex
	var order []int
	for i := range 5 {
		q.submit(false, false, "", func() autosaveResult {
			time.Sleep(time.Millisecond)
			mu.Lock()
			order = append(order, i)
			mu.Unlock()
			return autosaveResult{}
		})
	}
	q.submit(false, false, "", func() autosaveResult { panic("boom") })
	q.wait()
	for i, v := range order {
		if v != i {
			t.Fatal("jobs ran out of order", order)
		}
	}
	results := q.take(false)
	if len(results) != 6 || results[5].err == nil {
		t.Fatalf("results %+v", results)
	}
	// Inline jobs complete before submit returns.
	done := false
	q.submit(true, false, "", func() autosaveResult { done = true; return autosaveResult{} })
	if !done {
		t.Fatal("inline job did not run before submit returned")
	}
}

func missionStartOrderFixture(t *testing.T) (*FrontEnd, *ui.App, SaveStore, *gatedSaveFiles) {
	t.Helper()
	f := currentPoolFixtureFront(t, 91, 92)
	f.SetDeterministicFrames(false)
	gate := newGatedSaveFiles()
	store := SaveStore{Dir: t.TempDir(), files: gate}
	app := f.App("autosave order")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	return f, app, store, gate
}

func blocked(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
		t.Fatal("operation finished while an automatic save was in flight")
	case <-time.After(150 * time.Millisecond):
	}
}

// Quick load, the load list and exit wait for a save in flight, so none of
// them can finish before it or be overtaken by it.
func TestAutosaveInFlightOrdersLaterSavesLoadAndExit(t *testing.T) {
	for _, step := range []struct {
		name string
		run  func(app *ui.App)
	}{
		{"quick load", func(app *ui.App) { _ = app.HeadlessKey("f3") }},
		{"load list", func(app *ui.App) { _ = app.HeadlessKey("ctrl-f3") }},
		{"exit", func(app *ui.App) { app.FlushBackground() }},
	} {
		t.Run(step.name, func(t *testing.T) {
			f, app, store, gate := missionStartOrderFixture(t)
			if err := app.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			<-gate.entered
			done := make(chan struct{})
			go func() { step.run(app); close(done) }()
			blocked(t, done)
			close(gate.gate)
			<-done
			if step.name == "load list" && (app.Screen() != ui.ScreenLoad || len(app.HeadlessRows()) == 0) {
				t.Fatal("Load did not list the completed restart save")
			}
			rows, err := store.List()
			if err != nil || len(rows) == 0 || rows[len(rows)-1].Name != "game9999.sav" && rows[0].Name != "game9999.sav" {
				t.Fatalf("automatic save missing after %s: %v %v", step.name, rows, err)
			}
			raw, err := store.Read("game9999.sav")
			if err != nil || len(raw) == 0 {
				t.Fatal("automatic save unreadable", err)
			}
		})
	}
}

// An automatic save that finishes late never replaces a file the player wrote
// after it began: it only ever writes the restart save.
func TestAutosaveFinishingLateKeepsEarlierPlayerFiles(t *testing.T) {
	f, app, store, gate := missionStartOrderFixture(t)
	manual := filepath.Join(store.Dir, "game0000.sav")
	if err := os.WriteFile(manual, []byte("player file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	<-gate.entered
	close(gate.gate)
	app.FlushBackground()
	if got, err := os.ReadFile(manual); err != nil || string(got) != "player file" {
		t.Fatal("automatic save replaced a player file", err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "game9999.sav")); err != nil {
		t.Fatal("automatic save did not write the restart save", err)
	}
}

// Mission end while the write is in flight changes nothing the worker reads,
// and the next mission's start replaces the one restart save.
func TestAutosaveInFlightSurvivesLeavingTheMission(t *testing.T) {
	f, app, store, gate := missionStartOrderFixture(t)
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	<-gate.entered
	for range 120 {
		f.live.tick()
	}
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	close(gate.gate)
	app.FlushBackground()
	rows, err := store.List()
	if err != nil || len(rows) != 1 || rows[0].Name != "game9999.sav" {
		t.Fatal("two mission starts did not leave the one restart save", rows, err)
	}
	if _, err := store.Read("game9999.sav"); err != nil {
		t.Fatal("the restart save is unreadable", err)
	}
}

type panickingSaveFiles struct{ osSaveFileOps }

// CreateTemp runs with the transaction's lock held, which the panic releases.
func (panickingSaveFiles) CreateTemp(dir, pattern string) (saveTempFile, error) {
	panic("injected write panic")
}

func messageText(app *ui.App, f *FrontEnd) string {
	var out string
	for _, line := range f.live.view.MessageLines() {
		out += line.Text
	}
	return out
}

// A job that panics reaches the player through the ordinary failure path.
func TestAutosaveMissionStartPanicIsShownToThePlayer(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	f.SetDeterministicFrames(false)
	store := SaveStore{Dir: t.TempDir(), files: panickingSaveFiles{}}
	app := f.App("mission start panic")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	app.FlushBackground()
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if got := messageText(app, f); !strings.Contains(got, "cannot autosave mission start: autosave stopped: injected write panic") {
		t.Fatalf("panic not shown: %q", got)
	}
}

// SAVE is never refused (owner): a step that panics on the worker costs what
// it writes, and the file is there.
func TestAutosaveTimedPanicStillSaves(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	f.SetDeterministicFrames(false)
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	app := f.App("timed panic")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	app.FlushBackground()
	if err := app.HeadlessKey("0"); err != nil {
		t.Fatal(err)
	}
	// Dropping the cell-plane base from the live driver's map makes the
	// worker's export dereference nil.
	f.Table.Units = nil
	now = now.Add(5 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	app.FlushBackground()
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if got := messageText(app, f); strings.Contains(got, "failed") {
		t.Fatalf("the timed save failed: %q", got)
	}
	if slots := testTimedKind.scan(store.Dir); slots[0].sequence == 0 {
		t.Fatalf("no timed save: %+v", slots)
	}
}

// A quick save and a timed save take the moment on their frame and leave the
// projection, the build and the write to the queue: with its writer held the
// presses return, the mission plays on, and each file then holds the moment of
// its own press. The answer comes after the file, a failure once, and a quick
// load waits for the save asked for before it and is held once by its failure.
func TestQuickAndTimedSavesLeaveTheFrameAndHoldTheMomentOfThePress(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	f.SetDeterministicFrames(false)
	store := SaveStore{Dir: t.TempDir()}
	dir := store.Dir
	app := f.App("saves off the frame")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	app.FlushBackground()
	inPlace := func(label string) []byte {
		t.Helper()
		s, _, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		raw, _, err := f.playerMissionSave(s, label)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	key := func(name string) {
		t.Helper()
		if err := app.HeadlessKey(name); err != nil {
			t.Fatal(err)
		}
	}
	step := func() {
		t.Helper()
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	play := func(ticks int) {
		t.Helper()
		from := f.live.world.Tick()
		for range ticks {
			f.live.tick()
		}
		if f.live.world.Tick() <= from {
			t.Fatal("the mission stood still")
		}
	}
	// A loaded mission is the one that retains a document to project.
	open, _, err := f.RestoreOriginal(inPlace("loaded"))
	if err != nil || open == nil {
		t.Fatal(err)
	}
	if err := app.OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if f.live.mission.state.savedDocument == nil {
		t.Fatal("the loaded mission retains no document")
	}
	key("0")

	q := newAutosaveQueue()
	f.configureQuickSave(app, &store, nil, q)
	app.SetBackgroundFlush(q.wait)
	gate := make(chan struct{})
	play(20)
	var timed []byte
	err = f.queueSave(queuedSave{mode: captureTimer, route: "timed", timed: true, write: func(view *FrontEnd, s Snapshot) (err error) {
		<-gate
		timed, _, err = view.playerMissionSave(s, "timed autosave 1")
		return err
	}}, true, q, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantTimed := inPlace("timed autosave 1")
	err = f.captureSave(captureTimer|captureQueued, true, func(s Snapshot, _ string) error {
		if s.SavedDocument != nil || s.unprojected == nil {
			t.Error("the frame projected the retained document")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var want [2][]byte
	for i, label := range []string{"quicksave 1", "quicksave 2"} {
		play(7)
		key("f2")
		want[i] = inPlace(label)
	}
	play(40)
	step()
	acknowledged := f.Words.SaveAcknowledgement
	if acknowledged == "" {
		acknowledged = ui.AuthoredWords().SaveAcknowledgement
	}
	if slots := testQuickKind.scan(dir); !slots[0].free || !slots[1].free {
		t.Fatal("a quick save wrote its file on the frame")
	}
	if got := messageText(app, f); strings.Contains(got, acknowledged) {
		t.Fatalf("a save was acknowledged before its file: %q", got)
	}
	close(gate)
	q.wait()
	written := testQuickKind.scan(dir)
	for i, slot := range written[:2] {
		if slot.sequence != uint64(i+1) || !bytes.Equal(slot.raw, want[i]) {
			t.Errorf("quick save %d (sequence %d) does not hold the moment of its press", i+1, slot.sequence)
		}
	}
	if r := q.take(true); len(r) != 1 || r[0].err != nil || !bytes.Equal(timed, wantTimed) {
		t.Errorf("the timed save does not hold its moment: %+v", r)
	}
	step()
	if got := messageText(app, f); !strings.Contains(got, acknowledged) {
		t.Fatalf("the written save was not acknowledged: %q", got)
	}

	store.Dir = t.TempDir()
	for slot := range 3 {
		if err := os.Mkdir(filepath.Join(store.Dir, string(quickSaveBase(slot)))+".sav", 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// The older saves are in reach of the load that follows the failed save.
	held := f.live
	key("f2")
	store.Dir = dir
	key("f3")
	if f.live != held {
		t.Fatal("a quick load opened an older save in place of the one that failed")
	}
	for range 2 {
		step()
		if got := messageText(app, f); strings.Count(got, "Quicksave failed: ") != 1 {
			t.Fatalf("the failed save was not told once: %q", got)
		}
	}

	key("f3")
	if f.live == held {
		t.Fatal("a failure told before the press held the quick load")
	}

	play(5)
	hold, done, left := make(chan struct{}), make(chan struct{}), f.live
	q.submit(false, false, "", func() autosaveResult { <-hold; return autosaveResult{} })
	key("f2")
	pressed := f.live.world.Tick()
	play(40)
	late := f.live.world.Tick()
	go func() { defer close(done); _ = app.HeadlessKey("f3") }()
	blocked(t, done)
	close(hold)
	<-done
	if f.live == left || f.live.world.Tick() < pressed || f.live.world.Tick() >= late {
		t.Fatalf("quick load did not open the save asked for before it: tick %d, pressed at %d", f.live.world.Tick(), pressed)
	}
}

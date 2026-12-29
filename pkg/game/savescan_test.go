package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/hostfile"
	"againrom/pkg/savename"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// A save deleted or spoilt while the Load page lists it leaves the mission
// whole, and the page says why (SAV-2113).
func TestLoadOfAGoneOrSpoiltSaveKeepsTheMission(t *testing.T) {
	for reason, spoil := range map[string]func(string) error{
		"load.failure.gone":    os.Remove,
		"load.failure.damaged": func(path string) error { return os.Truncate(path, 64) },
	} {
		f := currentPoolFixtureFront(t, 91, 92)
		store := SaveStore{Dir: t.TempDir()}
		app := f.App("a save that goes")
		app.SetSaveSeams(f.SaveSeams(store, OriginalStore{}, nil))
		if err := app.OpenMission(f.MissionOpener(10)); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessGameMenuAction("save"); err != nil {
			t.Fatal(err)
		}
		rows := f.saveRows(store, OriginalStore{}, true)
		if len(rows) != 1 {
			t.Fatalf("saved rows %v: %s", rows, app.HeadlessMessage())
		}
		if err := headlessOpenLoad(app); err != nil {
			t.Fatal(err)
		}
		live, town, hash := f.live, f.Town, f.live.world.Hash()
		file, _ := localOriginalSaveName(rows[0].Name)
		if err := spoil(filepath.Join(store.Dir, file)); err != nil {
			t.Fatal(err)
		}
		if err := app.HeadlessActivate(rows[0].Label); err != nil {
			t.Fatal(err)
		}
		if want := file + ": " + words.For("").Text(reason); app.Screen() != ui.ScreenLoad || app.HeadlessMessage() != want {
			t.Errorf("%s: screen %s says %q, want %q", reason, app.Screen(), app.HeadlessMessage(), want)
		}
		if f.live != live || f.Town != town || f.live.world.Hash() != hash {
			t.Errorf("%s: the refused load changed the mission", reason)
		}
	}
}

// labelledSave is a synthetic whole save whose label region holds label.
func labelledSave(mission uint32, label string) []byte {
	b := savedFile(mission, nil)
	end := binary.LittleEndian.Uint32(b[4:])
	copy(b[end:], label)
	return b
}

func writeScanSave(t *testing.T, dir, name string, data []byte, age time.Duration) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

// referenceLocalRows lists dir as the first game's load window did before the
// label reader was shared: every file read and opened on every call.
func referenceLocalRows(dir string, selector int) []ui.SaveEntry {
	ents, _ := os.ReadDir(dir)
	type row struct {
		name, label, stored string
		mod                 time.Time
	}
	var rows []row
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), savename.Original) {
			continue
		}
		fi, err := e.Info()
		if err != nil || fi.Size() > sav.MaxSaveFile {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		label, err := OriginalSaveLabel(b, selector)
		if err != nil {
			continue
		}
		rows = append(rows, row{e.Name(), label, string(sav.LabelAt(b)), fi.ModTime()})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].mod.Equal(rows[j].mod) {
			return rows[i].name > rows[j].name
		}
		return rows[i].mod.After(rows[j].mod)
	})
	var out []ui.SaveEntry
	for _, r := range rows {
		out = append(out, ui.SaveEntry{Name: localOriginalSaveToken(r.name), Label: drawableLabel(r.label), LabelBytes: r.stored})
	}
	return out
}

func TestMenuLoadGateReadsOnlyUntilTheFirstOpeningSave(t *testing.T) {
	dir := t.TempDir()
	writeScanSave(t, dir, "a.sav", []byte("not a save at all"), 5*time.Hour)
	for i, name := range []string{"b.sav", "c.sav", "d.sav", "e.sav"} {
		writeScanSave(t, dir, name, labelledSave(uint32(i), name), time.Duration(i)*time.Hour)
	}
	f := &FrontEnd{}
	store := SaveStore{Dir: dir}
	before := saveFactsReads()
	for i := 0; i < 3; i++ {
		if !f.anyLoadableSaveRow(store, OriginalStore{}) {
			t.Fatal("the gate reported no save")
		}
	}
	if got := saveFactsReads() - before; got != 2 {
		t.Fatalf("three gate checks read %d files in full; want 2 (the corrupt one and the first save)", got)
	}
	empty := t.TempDir()
	writeScanSave(t, empty, "x.sav", []byte("junk"), 0)
	if f.anyLoadableSaveRow(SaveStore{Dir: empty}, OriginalStore{}) {
		t.Fatal("a directory with only a corrupt file offered Load")
	}
	if f.anyLoadableSaveRow(SaveStore{Dir: filepath.Join(dir, "missing")}, OriginalStore{}) {
		t.Fatal("a missing directory offered Load")
	}
}

func TestSaveListRefreshesReplacedFileWithSameSizeAndTime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sync.sav")
	when := time.Unix(1000000000, 0)
	for i, label := range []string{"First", "Other"} {
		if i > 0 {
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(path, labelledSave(3, label), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
		installed := OriginalStore{Dir: dir}
		if rows := installed.List(); len(rows) != 1 || rows[0].Label != label {
			t.Fatalf("installed label: want %q, got %v", label, rows)
		}
		rows := ownGameSaves(dir, 0, base.GameROM1)
		if len(rows) != 1 || rows[0].Label != label {
			t.Fatalf("want %q, got %v", label, rows)
		}
	}
}

func TestLoadPageRowsMatchTheUncachedListing(t *testing.T) {
	dir := t.TempDir()
	writeScanSave(t, dir, "game0001.sav", labelledSave(3, "First"), 3*time.Hour)
	writeScanSave(t, dir, "game0002.sav", labelledSave(0, "Between \xe9"), 2*time.Hour)
	writeScanSave(t, dir, "broken.sav", []byte("corrupt"), time.Hour)
	writeScanSave(t, dir, "notes.txt", []byte("not a save"), time.Hour)
	if err := os.Mkdir(filepath.Join(dir, "sub.sav"), 0o700); err != nil {
		t.Fatal(err)
	}
	f := &FrontEnd{}
	store := SaveStore{Dir: dir}
	check := func(stage string) {
		t.Helper()
		want := referenceLocalRows(dir, store.Selector)
		for pass := 0; pass < 2; pass++ {
			if got := f.saveRows(store, OriginalStore{}, true); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s pass %d: rows %v, uncached listing %v", stage, pass, got, want)
			}
		}
	}
	check("first listing")
	reads := saveFactsReads()
	f.saveRows(store, OriginalStore{}, true)
	if saveFactsReads() != reads {
		t.Fatalf("a repeat listing read %d files", saveFactsReads()-reads)
	}
	// A save written after the first listing appears with its label, at the top.
	writeScanSave(t, dir, "game0003.sav", labelledSave(7, "Fresh"), 0)
	check("new save")
	rows := f.saveRows(store, OriginalStore{}, true)
	if len(rows) == 0 || rows[0].Name != localOriginalSaveToken("game0003.sav") || !strings.Contains(rows[0].Label, "Fresh") {
		t.Fatalf("new save row = %v", rows)
	}
	// The same file rewritten with the same size and a new time is read again.
	writeScanSave(t, dir, "game0003.sav", labelledSave(8, "Fresh"), time.Minute)
	check("rewritten save")
	// A broken file repaired in place joins the list.
	writeScanSave(t, dir, "broken.sav", labelledSave(1, "Mended"), 30*time.Minute)
	check("mended save")
	if err := os.Remove(filepath.Join(dir, "game0001.sav")); err != nil {
		t.Fatal(err)
	}
	check("deleted save")
}

func TestLoadPageKeepsStoredLabelsWithoutAMangleSecondListing(t *testing.T) {
	dir := t.TempDir()
	writeScanSave(t, dir, "game0001.sav", labelledSave(2, "Plain"), time.Hour)
	f := &FrontEnd{}
	store := SaveStore{Dir: dir}
	before := saveFactsReads()
	raw := f.saveRows(store, OriginalStore{}, false)
	f.saveRows(store, OriginalStore{}, true)
	if got := saveFactsReads() - before; got != 1 {
		t.Fatalf("two listings of one file read %d files in full", got)
	}
	if len(raw) != 1 || raw[0].Label != "Plain" {
		t.Fatalf("rows = %v", raw)
	}
}

// A save that lost its end has a row in the list of the game its first bytes
// name, by its label or, cut before the label, by its file name. One whose
// state store declares more bytes than the file holds does not open. One that
// another program holds closed keeps a row, by its file name and the words that
// it cannot be read now, and LOAD says who has it. So does a recovery copy,
// behind the saves, but not the file a save of this program is writing.
func TestDamagedSaveHasARow(t *testing.T) {
	// A store header of five nodes with none behind it.
	cut := append(labelledSave(3, "Cut"), make([]byte, 20)...)
	cut[len(cut)-8] = 5
	if sf, err := sav.Open(cut); err != nil || !sf.LostEnd() {
		t.Fatalf("the cut store gave %v, want an open file with a lost end", err)
	}
	short := labelledSave(3, "Short")
	short = short[:len(short)-100]
	second := append([]byte(sav.SecondGame.Magic), cut[4:]...)
	for _, tc := range []struct {
		name, label string
		data        []byte
		game, other base.Game
	}{
		{"cut.sav", "Cut", cut, base.GameROM1, base.GameROM2},
		{"short.sav", "short.sav", short, base.GameROM1, base.GameROM2},
		{"second.sav", "Cut", second, base.GameROM2, base.GameROM1},
	} {
		dir := t.TempDir()
		writeScanSave(t, dir, tc.name, tc.data, time.Hour)
		if rows := ownGameSaves(dir, 0, tc.game); len(rows) != 1 || rows[0].Label != tc.label {
			t.Errorf("%s: rows %+v, want %q", tc.name, rows, tc.label)
		}
		if rows := ownGameSaves(dir, 0, tc.other); len(rows) != 0 {
			t.Errorf("%s: the other game lists %+v", tc.name, rows)
		}
	}
	f, dir := &FrontEnd{}, t.TempDir()
	writeScanSave(t, dir, "game0001.sav", labelledSave(3, "First"), 2*time.Hour)
	writeScanSave(t, dir, "game0002.sav", labelledSave(3, "Second"), time.Hour)
	if rows := f.saveRows(SaveStore{Dir: dir}, OriginalStore{}, false); len(rows) != 2 || rows[0].Label != "Second" {
		t.Fatalf("before the hold: rows %+v", rows)
	}
	reads := saveFactsReads()
	free := closeToReaders(t, filepath.Join(dir, "game0002.sav"))
	rows := f.saveRows(SaveStore{Dir: dir}, OriginalStore{}, false)
	if len(rows) != 2 || !rows[0].Unread || rows[0].Label != "game0002.sav: cannot be read now" || rows[1].Unread || rows[1].Label != "First" {
		t.Fatalf("a held save: rows %+v", rows)
	}
	if runtime.GOOS == "windows" {
		var refused *ui.SaveFileError
		if _, _, err := f.loadSaveFile("game0002.sav", (SaveStore{Dir: dir}).Read); !errors.As(err, &refused) || refused.Reason != ui.SaveFileHeld {
			t.Fatalf("LOAD of a held save: %v", err)
		}
	}
	const copied = ".save-dialog-12345"
	writeScanSave(t, dir, copied, labelledSave(3, "Kept"), 0)
	freeCopy := closeToReaders(t, filepath.Join(dir, copied))
	if rows := f.saveRows(SaveStore{Dir: dir}, OriginalStore{}, false); len(rows) != 3 || !rows[2].Unread || rows[2].Label != "[Recovery] "+copied+": cannot be read now" {
		t.Fatalf("a held recovery copy: rows %+v", rows)
	}
	freeCopy()
	if err := os.Remove(filepath.Join(dir, copied)); err != nil {
		t.Fatal(err)
	}
	at, err := resolveSaveDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	staged := 0
	_, err = hostfile.Commit(hostfile.Set{Dir: at.path, DirInfo: at.info, Temp: namedSaveStage,
		Files: []hostfile.File{{Path: filepath.Join(at.path, "game0003.sav"), Data: labelledSave(3, "Third"), Overwrite: hostfile.Refuse}},
		Check: func(step hostfile.Step, _ int) error {
			if step != hostfile.StepPublish {
				return nil
			}
			files, _ := filepath.Glob(filepath.Join(dir, namedSaveStage))
			staged = len(files)
			for _, file := range files {
				defer closeToReaders(t, file)()
			}
			if rows := f.saveRows(SaveStore{Dir: dir}, OriginalStore{}, false); len(rows) != 2 {
				t.Errorf("under a running save: rows %+v", rows)
			}
			return nil
		}})
	if err != nil || staged != 1 {
		t.Fatalf("the save: %d staged, %v", staged, err)
	}
	if err := os.Remove(filepath.Join(dir, "game0003.sav")); err != nil {
		t.Fatal(err)
	}
	free()
	if rows := f.saveRows(SaveStore{Dir: dir}, OriginalStore{}, false); len(rows) != 2 || rows[0].Unread || rows[0].Label != "Second" {
		t.Fatalf("a freed save: rows %+v", rows)
	}
	if n := saveFactsReads() - reads; n != 0 {
		t.Fatalf("the hold and release read %d files in full", n)
	}
}

// TestSharedLabelReaderMatchesOpen pins that a cached label is the label
// OriginalSaveLabel gives for the same bytes.
func TestSharedLabelReaderMatchesOpen(t *testing.T) {
	for _, mission := range []uint32{0, 1, 29} {
		b := labelledSave(mission, fmt.Sprintf("Row %d", mission))
		want, err := OriginalSaveLabel(b, 0)
		if err != nil {
			t.Fatal(err)
		}
		sf, err := sav.Open(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := originalSaveLabelOf(sf.Label, 0); got != want {
			t.Fatalf("mission %d: %q, want %q", mission, got, want)
		}
	}
}

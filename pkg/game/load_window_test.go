package game

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/ui"
)

func prepareLoadDelete(dir, token string, fences []string, profiles ...*runtimeProfileAccess) (func() error, error) {
	return prepareLoadDeleteFiles(dir, token, fences, osNamedSaveFiles{}, profiles...)
}

func prepareLoadDeleteFiles(dir, token string, fences []string, files namedSaveFileOps, profiles ...*runtimeProfileAccess) (func() error, error) {
	return (&FrontEnd{}).prepareLoadDelete(dir, token, fences, nil, files, profiles...)
}

type failTimedDelete struct{ osNamedSaveFiles }

func (f failTimedDelete) Remove(path string) error {
	if filepath.Ext(path) == timedSlots.ownerExt {
		return errors.New("injected companion deletion failure")
	}
	return f.osNamedSaveFiles.Remove(path)
}

func TestLoadDeleteTimedPairAuthorityAndRollback(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("delete ownership")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	snapshot, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := f.playerMissionSave(snapshot, "timed autosave 1")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"changed SAV", "changed owner", "foreign owner", "ordinary name", "second remove failure"} {
		t.Run(kind, func(t *testing.T) {
			store := SaveStore{Dir: t.TempDir()}
			if err := writeTimedSave(store, nil, 0, 1, raw, nil); err != nil {
				t.Fatal(err)
			}
			base := filepath.Join(store.Dir, string(timedSaveBase(0)))
			owner, err := os.ReadFile(base + timedSlots.ownerExt)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "ordinary name" {
				base = filepath.Join(store.Dir, "manual")
				if err := os.WriteFile(base+".sav", raw, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(base+timedSlots.ownerExt, owner, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "foreign owner" {
				owner = []byte("foreign marker")
				if err := os.WriteFile(base+timedSlots.ownerExt, owner, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var files namedSaveFileOps = osNamedSaveFiles{}
			if kind == "second remove failure" {
				files = failTimedDelete{}
			}
			remove, err := prepareLoadDeleteFiles(store.Dir, saveDialogDeleteToken(filepath.Base(base)+".sav"), nil, files)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "changed owner" {
				owner = append(owner, ' ')
				if err := os.WriteFile(base+timedSlots.ownerExt, owner, 0600); err != nil {
					t.Fatal(err)
				}
			}
			want := raw
			if kind == "changed SAV" {
				want = append(bytes.Clone(raw), 0)
				if err := os.WriteFile(base+".sav", want, 0600); err != nil {
					t.Fatal(err)
				}
			}
			err = remove()
			if kind == "foreign owner" || kind == "ordinary name" {
				if err != nil {
					t.Fatal("ordinary file delete", err)
				}
				if _, err := os.Stat(base + ".sav"); !os.IsNotExist(err) {
					t.Fatal("SAV retained", err)
				}
			} else {
				if err == nil {
					t.Fatal("changed or failed pair deletion succeeded")
				}
				if got, err := os.ReadFile(base + ".sav"); err != nil || !bytes.Equal(got, want) {
					t.Fatal("SAV lost during refused deletion", err)
				}
			}
			if got, err := os.ReadFile(base + timedSlots.ownerExt); err != nil || !bytes.Equal(got, owner) {
				t.Fatal("companion lost or altered", err)
			}
			entries, err := os.ReadDir(store.Dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if len(entry.Name()) > 0 && entry.Name()[0] == '.' {
					t.Fatal("delete leaked backup", entry.Name())
				}
			}
		})
	}
}

func TestLoadDeletePreservesOriginalAndChangedSave(t *testing.T) {
	for _, game := range []string{"first", "second"} {
		cases := []string{"load", "save", "quick", "timed", missionStartSlot}
		if game == "second" {
			cases = append(cases, townLeaveSlot)
		}
		for _, name := range cases {
			t.Run(game+"/"+name, func(t *testing.T) {
				var f *FrontEnd
				var app *ui.App
				if game == "second" {
					f, app, _ = secondMissionLoadFile(t, secondMissionFile(secondMissionFixtureHero(), secondMissionStore(4, 0, -1)))
				} else {
					f = currentPoolFixtureFront(t, 91, 92)
					app = f.App("delete")
					if err := app.OpenMission(f.MissionOpener(10)); err != nil {
						t.Fatal(err)
					}
				}
				checkListedDelete(t, f, app, name)
			})
		}
	}
	dir := t.TempDir()
	fence := t.TempDir()
	for _, root := range []string{dir, fence} {
		if err := os.WriteFile(filepath.Join(root, "game0001.sav"), []byte("snapshot"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := prepareLoadDelete(dir, "game0001.sav", []string{fence}); err == nil {
		t.Fatal("an install token was allowed to delete a local namesake")
	}
	for _, name := range []string{"local-sav:game0001.sav", "installed-sav:local-sav:game0001.sav"} {
		if _, err := prepareLoadDelete(dir, installedSaveToken(name), []string{fence}); err == nil {
			t.Fatalf("installed %q targeted a local file", name)
		}
	}
	if _, err := prepareLoadDelete(fence, localOriginalSaveToken("game0001.sav"), []string{fence}); err == nil {
		t.Fatal("the install directory was writable")
	}
	remove, err := prepareLoadDelete(dir, localOriginalSaveToken("game0001.sav"), []string{fence})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "game0001.sav")
	if err := os.WriteFile(path, []byte("changed snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := remove(); err == nil {
		t.Fatal("changed save was deleted after confirmation")
	}
	remove, err = prepareLoadDeleteFiles(dir, localOriginalSaveToken("game0001.sav"), []string{fence}, faults(map[string]int{"create": 1}))
	if err != nil {
		t.Fatal(err)
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("confirmed save still exists", err)
	}
	if got, err := os.ReadFile(filepath.Join(fence, "game0001.sav")); err != nil || string(got) != "snapshot" {
		t.Fatal("preserved original changed")
	}
}

func checkListedDelete(t *testing.T, f *FrontEnd, app *ui.App, name string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	store := SaveStore{Dir: t.TempDir()}
	f.Words = ui.AuthoredWords()
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	s, _, err := f.Snapshot(true)
	must(err)
	var slot ownedSlotKind
	path := filepath.Join(store.Dir, "camp.sav")
	switch name {
	case "save":
		path = filepath.Join(store.Dir, "camp.savx")
	case "quick":
		slot = quickSlots.forGame(f.savedGame())
	case "timed":
		slot = timedSlots.forGame(f.savedGame())
	case missionStartSlot, townLeaveSlot:
		path = filepath.Join(store.Dir, name+".sav")
	}
	var owner string
	write := func(label string, sequence uint64) []byte {
		t.Helper()
		raw, _, err := f.playerMissionSave(s, label)
		must(err)
		if slot.ownerExt != "" {
			base := filepath.Join(store.Dir, string(slot.slotBase(0)))
			path, owner = base+saveExtOf(raw), base+slot.ownerExt
			must(slot.write(store, nil, 0, sequence, raw, nil, slot.scan(store.Dir)[0]))
		} else {
			must(os.WriteFile(path, raw, 0600))
		}
		return raw
	}
	write("First", 1)
	info, err := os.Stat(path)
	must(err)
	row := 0
	if name == "save" {
		must(app.HeadlessKey("ctrl-f2"))
		row = 1
		must(app.HeadlessSaveSelect(row))
	} else {
		must(app.HeadlessKey("ctrl-f3"))
	}
	check := func(label string) {
		t.Helper()
		rows := app.HeadlessRows()
		if len(rows) != row+1 || rows[row].Text != label || app.HeadlessListSelection() != row {
			t.Fatalf("want %q chosen on row %d, got %+v", label, row, rows)
		}
	}
	check("First")
	other := write("Other", 2)
	must(os.Chtimes(path, info.ModTime(), info.ModTime()))
	if name == "save" {
		if app.HeadlessSaveAction("delete") == nil {
			t.Fatal("delete accepted a replaced file")
		}
	} else {
		must(app.HeadlessKey("delete"))
	}
	refused := func(label string, want []byte) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) || app.HeadlessMessageText() != f.Words.Engine.Text("save.refused.changed") {
			t.Fatalf("changed file kept %v, error %v, message %q", bytes.Equal(got, want), err, app.HeadlessMessageText())
		}
		check(label)
	}
	refused("Other", other)
	if owner != "" && slot.scan(store.Dir)[0].sequence != 2 {
		t.Fatal("the replacement lost its companion")
	}
	if name == "save" {
		must(app.HeadlessSaveAction("delete"))
		third := write("Third", 3)
		if app.HeadlessSaveAction("confirm") == nil {
			t.Fatal("confirmation accepted a replaced file")
		}
		refused("Third", third)
		must(app.HeadlessSaveAction("delete"))
		must(app.HeadlessSaveAction("confirm"))
	} else {
		must(app.HeadlessKey("delete"))
		must(app.HeadlessKey("enter"))
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the refreshed row was not deleted", err)
	}
	if owner != "" {
		if _, err := os.Stat(owner); !os.IsNotExist(err) {
			t.Fatal("the deleted row left its companion", err)
		}
	}
}

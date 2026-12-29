package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func loadedGroupFrontForDialog(t *testing.T, words ...uint32) *FrontEnd {
	t.Helper()
	f := newGroupFront(t, -1)
	raw := newGroupLiteral(t, f, false, words...)
	open, town, err := f.RestoreOriginal(raw)
	if err != nil || town {
		t.Fatal("LOAD", town, err)
	}
	if err := f.App("dialog").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	return f
}

func groupListsForDialog(f *FrontEnd) string {
	groups, _, _ := f.live.world.SavedGroups()
	s := ""
	for _, g := range groups {
		s += fmt.Sprintf("[id%d sel%d n%d]", g.ID, g.Selector, len(g.Members))
	}
	return s
}

func TestSaveDialogRechecksTheChosenFile(t *testing.T) {
	first, _ := cityRosterFixture(t, 3)
	one, two := labelledSave(3, "Foreign"), secondTownSave(t)
	second := coldSecondTown(t, two)
	defer recordOnSquare(second)()
	for _, game := range []struct {
		f                   *FrontEnd
		own, other, damaged []byte
	}{{first, one, two, []byte(sav.FirstGame.Magic)}, {second, two, one, []byte(sav.SecondGame.Magic)}} {
		f := game.f
		for _, tc := range []struct {
			name          string
			before, after []byte
			hold          bool
			refusal       string
		}{
			{"held", game.own, nil, true, "held"},
			{"released foreign", game.other, nil, true, "load.failure.other_game"},
			{"released own", game.own, nil, true, ""},
			{"released garbage", []byte("garbage"), nil, true, ""},
			{"empty", nil, nil, false, ""},
			{"garbage", []byte("garbage"), nil, false, ""},
			{"changed to garbage", game.own, []byte("garbage"), false, "save.refused.changed"},
			{"replaced by foreign", game.own, game.other, false, "load.failure.other_game"},
			{"changed", append(bytes.Clone(game.damaged), 1), append(bytes.Clone(game.damaged), 2), false, "save.refused.changed"},
			{"changed while unread", game.own, game.damaged, true, "save.refused.changed"},
			{"removed", game.own, nil, false, ""},
			{"damaged", game.damaged, nil, false, ""},
			{"ordinary", game.own, nil, false, ""},
		} {
			t.Run(string(f.savedGame().Normal())+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				const name = "game0001.sav"
				path := filepath.Join(dir, name)
				writeScanSave(t, dir, name, tc.before, 0)
				dialog := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{})
				release := func() {}
				if tc.hold {
					release = closeToReaders(t, path)
				}
				rows, err := dialog.List(dir)
				if tc.name == "empty" || tc.name == "garbage" {
					if err != nil || len(rows.Entries) != 0 {
						t.Fatalf("unrecognised file in SAVE list %+v, %v", rows, err)
					}
				} else if err != nil || len(rows.Entries) != 1 || rows.Entries[0].Name != name || rows.Entries[0].Unread != tc.hold {
					t.Fatalf("SAVE list %+v, %v", rows, err)
				}
				if tc.name != "held" {
					release()
				}
				want := tc.before
				if tc.after != nil {
					info, err := os.Stat(path)
					if err != nil {
						t.Fatal(err)
					}
					writeScanSave(t, dir, name, tc.after, 0)
					if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
						t.Fatal(err)
					}
					want = tc.after
				}
				if tc.name == "removed" {
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
				req := ui.SaveRequest{Directory: dir, Name: name, Label: "Camp", Format: ui.SaveSAV}
				p, err := dialog.Prepare(req)
				if tc.name == "held" {
					release()
				}
				if tc.refusal != "" {
					if err == nil {
						_, err = p.Commit(len(p.Existing) != 0)
					}
					if got, readErr := os.ReadFile(path); readErr != nil || !bytes.Equal(got, want) {
						t.Fatalf("file lost, SAVE %v, read %v", err, readErr)
					}
					if tc.refusal == "held" {
						held := words.Said(f.Words.Engine, words.Refuse("save.refused.file_held", name))
						denied := words.Said(f.Words.Engine, words.Refuse("save.refused.read_only", name))
						if err == nil || err.Error() != held && err.Error() != denied {
							t.Fatalf("no reason for held file: %v", err)
						}
					} else if err == nil || err.Error() != f.Words.Engine.Text(tc.refusal) {
						t.Fatalf("SAVE gave %v, want %s", err, tc.refusal)
					}
					if tc.name != "changed" {
						return
					}
					rows, err = dialog.List(dir)
					if err != nil || len(rows.Entries) != 1 || rows.Entries[0].Name != name || rows.Entries[0].Unread {
						t.Fatalf("reopened SAVE list %+v, %v", rows, err)
					}
					p, err = dialog.Prepare(req)
				}
				exists := tc.name != "removed"
				if err != nil || (len(p.Existing) != 0) != exists {
					t.Fatal("prepare", p.Existing, err)
				}
				if exists {
					if _, err := p.Commit(false); err == nil {
						t.Fatal("unconfirmed overwrite")
					}
				}
				paths, err := p.Commit(exists)
				if err != nil || len(paths) != 1 || paths[0] != path {
					t.Fatal("commit", paths, err)
				}
				if got, err := os.ReadFile(path); err != nil || bytes.Equal(got, want) || listedSave(got, f.savedGame()) != nil {
					t.Fatal("no new save of this game", err)
				}
				if tc.hold {
					if got, err := os.ReadFile(filepath.Join(dir, "game0001 2.sav")); err != nil || !bytes.Equal(got, want) {
						t.Fatal("no copy of the previously unread file", err)
					}
				}
			})
		}
	}
}

func TestNewSlotKeepsFileArrivingDuringCapture(t *testing.T) {
	f := loadedGroupFrontForDialog(t, 0, 1)
	dir := t.TempDir()
	path := filepath.Join(dir, "Bridge.sav")
	seams := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{}, func(string, Snapshot) {
		if err := os.WriteFile(path, []byte("restored"), 0600); err != nil {
			t.Fatal(err)
		}
	})
	p, err := seams.Prepare(ui.SaveRequest{OnMap: true, NewSlot: true, Directory: dir, Name: "Bridge.sav", Format: ui.SaveSAV})
	if err != nil {
		t.Fatal(err)
	}
	paths, err := p.Commit(true)
	if err != nil || len(paths) != 1 || filepath.Base(paths[0]) != "Bridge 2.sav" {
		t.Fatalf("new save %v, %v", paths, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "restored" {
		t.Fatalf("restored save %q, %v", b, err)
	}
}

// A SAVE prunes where it writes (SAV-1251): a dialog SAVE whose overwrite is
// cancelled writes nothing and leaves the live World and its hash alone; a
// confirmed one prunes and writes the file a LOAD reads back as that World.
func TestSaveDialogPrunesOnlyWhenTheFileIsWritten(t *testing.T) {
	for _, words := range [][]uint32{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprint(words), func(t *testing.T) {
			f := loadedGroupFrontForDialog(t, words...)
			dir := t.TempDir()
			slot := filepath.Join(dir, "slot.sav")
			if err := os.WriteFile(slot, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			request := ui.SaveRequest{OnMap: true, Directory: dir, Name: "slot", Label: "slot", Format: ui.SaveSAV}
			beforeLists, beforeHash := groupListsForDialog(f), f.live.world.Hash()
			seams := f.SaveDialogSeams(SaveStore{Dir: dir}, OriginalStore{})

			cancelled, err := seams.Prepare(request)
			if err != nil {
				t.Fatal(err)
			}
			if len(cancelled.Existing) != 1 {
				t.Fatalf("existing %v", cancelled.Existing)
			}
			if _, err := cancelled.Commit(false); err == nil {
				t.Fatal("an unconfirmed overwrite committed")
			}
			if groupListsForDialog(f) != beforeLists || f.live.world.Hash() != beforeHash {
				t.Fatalf("cancelled overwrite changed the World: %s -> %s", beforeLists, groupListsForDialog(f))
			}
			if raw, _ := os.ReadFile(slot); string(raw) != "old" {
				t.Fatalf("cancelled overwrite wrote %q", raw)
			}

			confirmed, err := seams.Prepare(request)
			if err != nil {
				t.Fatal(err)
			}
			if groupListsForDialog(f) != beforeLists || f.live.world.Hash() != beforeHash {
				t.Fatalf("Prepare changed the World: %s -> %s", beforeLists, groupListsForDialog(f))
			}
			if _, err := confirmed.Commit(true); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(slot)
			if err != nil || string(raw) == "old" {
				t.Fatalf("confirmed save wrote %q %v", raw, err)
			}
			afterLists, afterHash := groupListsForDialog(f), f.live.world.Hash()
			g := loadedGroupFrontForDialog(t, words...)
			g.live.world.PruneGroupsForSave()
			if afterLists != groupListsForDialog(g) || afterHash != g.live.world.Hash() {
				t.Fatalf("written SAVE left %s, the pruning entry point gives %s", afterLists, groupListsForDialog(g))
			}
			if words[0] == 0 && afterLists == beforeLists {
				t.Fatalf("a confirmed SAVE pruned nothing: %s", afterLists)
			}
			open, town, err := f.RestoreOriginal(raw)
			if err != nil || town {
				t.Fatal("LOAD of the written file", town, err)
			}
			if err := f.App("dialog").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			if groupListsForDialog(f) != afterLists || f.live.world.Hash() != afterHash {
				t.Fatalf("LOAD of the file %s, World after SAVE %s", groupListsForDialog(f), afterLists)
			}
		})
	}
}

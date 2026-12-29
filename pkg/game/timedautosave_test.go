package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/launch"
	"againrom/pkg/ui"
)

type failTimedPublish struct {
	osNamedSaveFiles
	failAt, calls int
}

func (f *failTimedPublish) Publish(a, b string) (savePublishResult, error) {
	f.calls++
	if f.calls == f.failAt {
		return savePublishResult{}, errors.New("injected timed publication failure")
	}
	return f.osNamedSaveFiles.Publish(a, b)
}

func (f *failTimedPublish) Replace(a, b string) error {
	f.calls++
	if f.calls == f.failAt {
		return errors.New("injected timed replacement failure")
	}
	return f.osNamedSaveFiles.Replace(a, b)
}

func TestTestPlayKeepsCampaignTimedSavesAndOwnerRecords(t *testing.T) {
	for _, tc := range []struct {
		game    base.Game
		mission func(*testing.T) (*FrontEnd, *ui.App)
		cold    func(*testing.T) *FrontEnd
	}{
		{base.GameROM1, func(t *testing.T) (*FrontEnd, *ui.App) {
			f := currentPoolFixtureFront(t, 91, 92)
			app := f.App("timer")
			if err := app.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			return f, app
		}, func(t *testing.T) *FrontEnd { return currentPoolFixtureFront(t, 91, 92) }},
		{base.GameROM2, func(t *testing.T) (*FrontEnd, *ui.App) {
			f, app, town, _ := secondBagFront(t, nil)
			secondBagEnter(t, f, app, town)
			return f, app
		}, func(t *testing.T) *FrontEnd { return secondMissionFrontOf(t, secondMissionContent{side: 128}) }},
	} {
		t.Run(string(tc.game), func(t *testing.T) {
			root, config := profileInstall(t), t.TempDir()
			program := filepath.Join(t.TempDir(), "againrom.exe")
			t.Setenv(launch.ProfileEnv, t.TempDir())
			kind := timedSlots.forGame(tc.game)
			rotate := func(t *testing.T, p RuntimeProfile, intervals int) {
				t.Helper()
				f, app := tc.mission(t)
				f.Options = p.Options
				f.SetDeterministicFrames(true)
				now := time.Unix(100, 0)
				f.ConfigureSaveSeams(app, p.Saves, OriginalStore{Dir: root}, func() time.Time { return now })
				for range intervals {
					now = now.Add(5 * time.Minute)
					if err := app.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
					app.FlushBackground()
				}
			}
			campaign, err := ResolveRuntimeProfile("", program, config, root)
			if err != nil {
				t.Fatal(err)
			}
			rotate(t, campaign, 3)
			for i, slot := range kind.scan(campaign.Saves.Dir) {
				if slot.sequence != uint64(i+1) {
					t.Fatalf("campaign %s sequence %d", kind.slotBase(i), slot.sequence)
				}
			}
			for _, placement := range []string{"outside", "inside"} {
				t.Run(placement, func(t *testing.T) {
					exe := program
					t.Setenv(launch.ProfileEnv, t.TempDir())
					if placement == "inside" {
						t.Setenv(launch.ProfileEnv, "")
						exe = filepath.Join(root, "againrom.exe")
					}
					player, err := ResolveRuntimeProfile("", exe, config, root)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.CopyFS(player.Saves.Dir, os.DirFS(campaign.Saves.Dir)); err != nil {
						t.Fatal(err)
					}
					before := testPlayPathSnapshot(t, player.Saves.Dir)
					args, err := TestPlayArgs(root, filepath.Join(player.Directory, TestPlayModID), 10, "male-fighter")
					if err != nil || launch.RequestsFlag(args, launch.Saves.Flag) {
						t.Fatalf("test play arguments %q: %v", args, err)
					}
					start := ProfileLaunch{TestPlay: launch.RequestsFlag(args, launch.TestPlay.Flag)}
					child, err := start.Resolve(exe, config, root)
					if err != nil {
						t.Fatal(err)
					}
					rotate(t, child, 4)
					after := testPlayPathSnapshot(t, player.Saves.Dir)
					if !maps.Equal(before, after) {
						t.Errorf("campaign save files or contents changed: before %q, after %q", keys(before), keys(after))
					}
					next, err := start.Resolve(exe, config, root)
					if err != nil {
						t.Fatal(err)
					}
					slots := kind.scan(next.Saves.Dir)
					for i, want := range []uint64{4, 2, 3} {
						if slots[i].sequence != want {
							t.Fatalf("%s sequence %d, want %d", kind.slotBase(i), slots[i].sequence, want)
						}
					}
					orig := OriginalStore{Dir: root}
					f := tc.cold(t)
					app := f.App("reload")
					app.Layout(1024, 768)
					dialog := f.SaveDialogSeams(next.Saves, orig)
					name := string(kind.slotBase(0)) + slots[0].ext
					if _, err := dialog.List(player.Saves.Dir); err == nil || dialog.CanDelete(player.Saves.Dir, name) {
						t.Fatal("SAVE reached campaign directory", player.Saves.Dir)
					}
					_, _, load := f.SaveSeams(next.Saves, orig, nil)
					open, town, err := load(localOriginalSaveToken(name))
					if err != nil || town || open == nil {
						t.Fatalf("LOAD %s: town %v, error %v", name, town, err)
					}
					if err := app.OpenMission(open); err != nil || f.liveMission != 10 || f.live == nil || f.live.mission == nil || !f.live.mission.resumed {
						t.Fatalf("LOAD %s: mission %d, error %v", name, f.liveMission, err)
					}
				})
			}
		})
	}
}

func TestTimedAutosaveClockExpiry(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	app := f.App("timed autosave")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessKey("0"); err != nil {
		t.Fatal(err)
	}
	hash := f.live.world.Hash()
	now = now.Add(5*time.Minute - time.Nanosecond)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")); !os.IsNotExist(err) {
		t.Fatal("early save", err)
	}
	if f.live.world.Hash() != hash {
		t.Fatal("clock changed the paused simulation hash")
	}
	now = now.Add(time.Nanosecond)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")); err != nil {
		t.Fatal("expired wall clock did not publish timed SAV", err)
	}
	if f.live.world.Hash() != hash {
		t.Fatal("saving changed the simulation hash")
	}
}

func TestTimedAutosaveSuspendsOnUnreadableOptions(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	if err := os.WriteFile(f.Options.Path, []byte("TimedAutosave=0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	app := f.App("timed autosave")
	prev := optionsReadFile
	optionsReadFile = func(string) ([]byte, error) { return nil, os.ErrPermission }
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	optionsReadFile = prev
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(messageText(app, f), "Cannot read settings") {
		t.Fatal("silent options read failure", f.live.view.MessageLines())
	}
	f.live.view.ClearMessages()
	now = now.Add(5 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")
	if _, err := os.Stat(path); !os.IsNotExist(err) || strings.Contains(messageText(app, f), "Cannot read settings") {
		t.Fatal("unreadable options armed the timer or repeated the warning", err, f.live.view.MessageLines())
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"game-options", "timed-autosave", "page-return"} {
		if err := app.HeadlessGameMenuAction(action); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(5 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("explicit choice did not restart timed saves", err)
	}
}

func TestTimedAutosaveDeletedSlotRecovery(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	app := f.App("delete timed slot")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		now = now.Add(5 * time.Minute)
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.HeadlessKey("ctrl-f3"); err != nil {
		t.Fatal(err)
	}
	rows := app.HeadlessRows()
	want := -1
	for i, row := range rows {
		if row.Text == "timed autosave 2" {
			want = i
		}
	}
	if want < 0 {
		t.Fatal("missing slot in ordinary LOAD chooser", rows)
	}
	if err := app.HeadlessKey("home"); err != nil {
		t.Fatal(err)
	}
	for range want {
		if err := app.HeadlessKey("down"); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"delete", "enter", "escape"} {
		if err := app.HeadlessKey(key); err != nil {
			t.Fatal(err)
		}
	}
	if app.Screen() == ui.ScreenGameMenu {
		if err := app.HeadlessGameMenuAction("return"); err != nil {
			t.Fatal(err)
		}
	}
	if app.Screen() != ui.ScreenMap {
		t.Fatal("delete did not return to the live map", app.Screen())
	}
	base := filepath.Join(store.Dir, string(timedSaveBase(1)))
	for _, ext := range []string{".sav", timedSlots.ownerExt} {
		if _, err := os.Stat(base + ext); !os.IsNotExist(err) {
			t.Errorf("owned delete retained %s: %v", ext, err)
		}
	}
	for range 6 {
		now = now.Add(5 * time.Minute)
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	for slot := range 3 {
		base := filepath.Join(store.Dir, string(timedSaveBase(slot)))
		raw, err := os.ReadFile(base + ".sav")
		if err != nil {
			t.Fatal("rotation did not recover after player deletion", err)
		}
		owner, err := os.ReadFile(base + timedSlots.ownerExt)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := validateTimedSavePair(slot, raw, owner); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTimedAutosaveProtectedSlotRecovery(t *testing.T) {
	for _, kind := range []string{"foreign", "corrupt", "orphan", "mismatched"} {
		t.Run(kind, func(t *testing.T) {
			f := currentPoolFixtureFront(t, 91, 92)
			store := SaveStore{Dir: t.TempDir()}
			now := time.Unix(100, 0)
			app := f.App("protected slot")
			f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
			if err := app.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			base := filepath.Join(store.Dir, string(timedSaveBase(1)))
			raw := []byte("foreign bytes")
			owner, err := json.Marshal(timedSaveOwner{"againrom-timed-sav", 1, 1, fmt.Sprintf("%x", sha256.Sum256(raw))})
			if err != nil {
				t.Fatal(err)
			}
			if kind != "orphan" {
				if err := os.WriteFile(base+".sav", raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "mismatched" {
				owner = []byte("foreign companion")
			}
			if kind != "foreign" {
				if err := os.WriteFile(base+timedSlots.ownerExt, owner, 0600); err != nil {
					t.Fatal(err)
				}
			}
			for sequence := uint64(1); sequence <= 7; sequence++ {
				now = now.Add(5 * time.Minute)
				if err := app.HeadlessStep(); err != nil {
					t.Fatal(err)
				}
				slot := []int{0, 2, 1}[(sequence-1)%3]
				path := filepath.Join(store.Dir, string(timedSaveBase(slot)))
				data, err := os.ReadFile(path + ".sav")
				if err != nil {
					t.Fatal("healthy slot did not receive current save", sequence, err)
				}
				marker, err := os.ReadFile(path + timedSlots.ownerExt)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := validateTimedSavePair(slot, data, marker); err != nil || got != sequence {
					t.Fatal("rotation did not take the free slots, then the broken pair", got, sequence, err)
				}
			}
			if kind != "orphan" {
				if got, err := os.ReadFile(base + " 2.sav"); err != nil || !bytes.Equal(got, raw) {
					t.Fatal("the old SAV is not kept as a copy", err)
				}
			}
			if kind != "foreign" {
				if got, err := os.ReadFile(base + " 2" + timedSlots.ownerExt); err != nil || !bytes.Equal(got, owner) {
					t.Fatal("the old companion is not kept as a copy", err)
				}
			}
		})
	}
}

func TestTimedAutosaveDraftPersistenceAndDeferral(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	dir := t.TempDir()
	f.Options = OptionsStore{Path: filepath.Join(dir, "options.txt")}
	store := SaveStore{Dir: filepath.Join(dir, "saves")}
	now := time.Unix(100, 0)
	app := f.App("autosave options")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	key := func(name string) {
		t.Helper()
		if err := app.HeadlessKey(name); err != nil {
			t.Fatal(err)
		}
	}
	action := func(name string) {
		t.Helper()
		if err := app.HeadlessGameMenuAction(name); err != nil {
			t.Fatal(err)
		}
	}
	key("escape")
	action("game-options")
	action("timed-autosave")
	action("autosave-minutes")
	action("options-cancel")
	key("escape")
	v, err := f.Options.timedAutosave()
	if err != nil || !v.Enabled || v.Minutes != 5 {
		t.Fatal("Cancel persisted draft", v, err)
	}
	action("game-options")
	action("timed-autosave")
	action("autosave-minutes")
	action("page-return")
	v, err = f.Options.timedAutosave()
	if err != nil || v.Enabled || v.Minutes != 6 {
		t.Fatal("OK did not persist both settings", v, err)
	}
	now = now.Add(time.Hour)
	action("return")
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")); !os.IsNotExist(err) {
		t.Fatal("disabled timer wrote", err)
	}
	key("escape")
	action("game-options")
	action("timed-autosave")
	action("page-return")
	key("escape")
	now = now.Add(6 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")); !os.IsNotExist(err) {
		t.Fatal("menu did not defer timer", err)
	}
	for range 9 {
		f.live.tick()
	}
	action("return")
	raw, err := store.Read("rom1-timed-autosave-1.sav")
	if err != nil {
		t.Fatal("resume did not write", err)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil || doc.Head.CounterA != 10 {
		t.Fatal("deferred save captured stale state", doc.Head, err)
	}
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-2.sav")); !os.IsNotExist(err) {
		t.Fatal("catch-up burst", err)
	}
	g := currentPoolFixtureFront(t, 91, 92)
	g.Options = f.Options
	fresh, err := g.Options.timedAutosave()
	if err != nil || !fresh.Enabled || fresh.Minutes != 6 {
		t.Fatal("fresh process preferences", fresh, err)
	}
}

func TestTimedAutosaveOwnedRotationAndRollback(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("owned slots")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	s, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := f.playerMissionSave(s, "timed autosave 1")
	if err != nil {
		t.Fatal(err)
	}
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "overwrite"}[existing], func(t *testing.T) {
			store := SaveStore{Dir: t.TempDir()}
			manual := filepath.Join(store.Dir, "manual.sav")
			if err := os.WriteFile(manual, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if existing {
				if err := writeTimedSave(store, nil, 0, 1, raw, nil); err != nil {
					t.Fatal(err)
				}
			}
			files := &failTimedPublish{failAt: 2}
			if err := writeTimedSave(store, nil, 0, 2, raw, files); err == nil {
				t.Fatal("second publication did not fail")
			}
			path := filepath.Join(store.Dir, string(timedSaveBase(0)))
			if existing {
				owner, err := os.ReadFile(path + timedSlots.ownerExt)
				if err != nil {
					t.Fatal(err)
				}
				if seq, err := validateTimedSavePair(0, raw, owner); err != nil || seq != 1 {
					t.Fatal("overwrite did not retain old pair", seq, err)
				}
			} else {
				if _, err := os.Stat(path + ".sav"); !os.IsNotExist(err) {
					t.Fatal("partial new save", err)
				}
			}
			if got, err := os.ReadFile(manual); err != nil || !bytes.Equal(got, raw) {
				t.Fatal("manual file changed", err)
			}
			for seq := uint64(1); seq <= 7; seq++ {
				if existing && seq == 1 {
					continue
				}
				slot := int((seq - 1) % 3)
				if err := writeTimedSave(store, nil, slot, seq, raw, nil); err != nil {
					t.Fatal(err)
				}
			}
			if slot, seq, err := testTimedKind.position(testTimedKind.scan(store.Dir)); err != nil || slot != 1 || seq != 8 {
				t.Fatal("rotation", slot, seq, err)
			}
			if err := writeTimedSave(store, nil, 0, 7, raw, nil); err == nil {
				t.Fatal("stale rotation replaced a newer slot")
			}
			if rows, err := store.List(); err != nil || len(rows) != 4 {
				t.Fatal("not three separate slots plus manual", rows, err)
			}
			entries, err := os.ReadDir(store.Dir)
			if err != nil || len(entries) != 7 {
				t.Fatal("temporary or extra slot leaked", entries, err)
			}
		})
	}
	for _, kind := range []string{"unowned", "corrupt", "changed owner"} {
		t.Run(kind, func(t *testing.T) {
			store := SaveStore{Dir: t.TempDir()}
			path := filepath.Join(store.Dir, string(timedSaveBase(0)))
			if kind != "unowned" {
				if err := writeTimedSave(store, nil, 0, 1, raw, nil); err != nil {
					t.Fatal(err)
				}
			}
			data := raw
			if kind == "corrupt" {
				data = []byte("broken")
				owner, err := json.Marshal(timedSaveOwner{"againrom-timed-sav", 0, 1, fmt.Sprintf("%x", sha256.Sum256(data))})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path+timedSlots.ownerExt, owner, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(path+".sav", data, 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "changed owner" {
				if err := os.WriteFile(path+timedSlots.ownerExt, []byte("unowned"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "unowned" {
				for range 2 {
					if err := writeTimedSave(store, nil, 0, 2, raw, &failTimedPublish{failAt: 2}); err == nil {
						t.Fatal("orphan replacement did not fail")
					}
					if entries, err := os.ReadDir(store.Dir); err != nil || len(entries) != 1 {
						t.Fatal("failed rotation left copies", entries, err)
					}
					if b, err := os.ReadFile(path + ".sav"); err != nil || !bytes.Equal(b, data) {
						t.Fatal("failed rotation lost the original", err)
					}
				}
			}
			if err := writeTimedSave(store, nil, 0, 2, raw, nil); err != nil {
				t.Fatal("a broken pair refused a save", err)
			}
			if got, err := os.ReadFile(path + " 2.sav"); err != nil || !bytes.Equal(data, got) {
				t.Fatal("the old SAV is not kept as a copy", err)
			}
			if slots := testTimedKind.scan(store.Dir); slots[0].sequence != 2 {
				t.Fatal("the slot is not written again", slots[0].sequence)
			}
		})
	}
}

func TestTimedAutosavePreferenceBoundsAndRawMap(t *testing.T) {
	dir := t.TempDir()
	options := OptionsStore{Path: filepath.Join(dir, "options.txt")}
	for _, text := range []string{"", "TimedAutosaveMinutes=0\n", "TimedAutosaveMinutes=-1\n", "TimedAutosaveMinutes=99999999999999999999\n"} {
		if err := os.WriteFile(options.Path, []byte(text+"Keep=untouched\n"), 0600); err != nil {
			t.Fatal(err)
		}
		v, err := options.timedAutosave()
		if err != nil || v != (ui.TimedAutosaveSettings{Enabled: true, Minutes: 5}) {
			t.Fatal("old preference defaults", v, err)
		}
	}
	before, err := os.ReadFile(options.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, minutes := range []int{0, -1, ui.MaxAutosaveMinutes + 1} {
		if err := options.setTimedAutosave(ui.TimedAutosaveSettings{Enabled: true, Minutes: minutes}); err == nil {
			t.Fatal("accepted invalid interval", minutes)
		}
	}
	if after, err := os.ReadFile(options.Path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("invalid interval changed preferences", err)
	}
	if err := options.setTimedAutosave(ui.TimedAutosaveSettings{Enabled: true, Minutes: ui.MaxAutosaveMinutes}); err != nil {
		t.Fatal(err)
	}
	if v, err := options.timedAutosave(); err != nil || v.Minutes != ui.MaxAutosaveMinutes {
		t.Fatal("largest complete minute overflowed", v, err)
	}
	if data, err := os.ReadFile(options.Path); err != nil || !strings.Contains(string(data), "Keep=untouched") {
		t.Fatal("unknown preference lost", err)
	}
	f := currentPoolFixtureFront(t, 91, 92)
	g := currentPoolFixtureFront(t, 91, 92)
	app := f.App("unowned map")
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(g.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if rows, err := store.List(); err != nil || len(rows) != 0 {
		t.Fatal("raw foreign viewer wrote a SAV", rows, err)
	}
}

func TestTimedAutosaveFollowsManualSaveDestination(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	store := SaveStore{Dir: t.TempDir()}
	other := t.TempDir()
	now := time.Unix(100, 0)
	app := f.App("manual destination")
	app.SetSavePages(ui.SavePages{}) // the file window picks the folder
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	start, err := store.Read("game9999.sav")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessGameMenuAction("save"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessSaveEdit(other, "manual", ui.SaveSAV); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessSaveAction("save"); err != nil {
		t.Fatal(err)
	}
	manual, err := os.ReadFile(filepath.Join(other, "manual.sav"))
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, "rom1-timed-autosave-1.sav")); err != nil {
		t.Fatal("timed save did not follow successful manual SAVE", err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")); !os.IsNotExist(err) {
		t.Fatal("timed save used old destination", err)
	}
	if after, err := os.ReadFile(filepath.Join(other, "manual.sav")); err != nil || !bytes.Equal(after, manual) {
		t.Fatal("timed save changed manual", err)
	}
	if after, err := store.Read("game9999.sav"); err != nil || !bytes.Equal(after, start) {
		t.Fatal("timed save changed start SAV", err)
	}
}

func TestTimedAutosaveVisibleFailureRetryAndLoadReset(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	store := SaveStore{Dir: t.TempDir()}
	now := time.Unix(100, 0)
	app := f.App("retry and reset")
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return now })
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Dir, "rom1-timed-autosave-1.sav")
	for slot := range 3 {
		if err := os.Mkdir(filepath.Join(store.Dir, string(timedSaveBase(slot))+".sav"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(5 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprint(f.live.view.MessageLines()), "Timed autosave failed") {
		t.Fatal("write failure invisible", f.live.view.MessageLines())
	}
	for slot := range 3 {
		blocked := filepath.Join(store.Dir, string(timedSaveBase(slot))+".sav")
		if at, err := os.Stat(blocked); err != nil || !at.IsDir() {
			t.Fatal("all-blocked failure changed the folders in the slots' place", err)
		}
		if err := os.Remove(blocked); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unbounded immediate retry", err)
	}
	now = now.Add(time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("retry did not recover", err)
	}
	now = now.Add(4 * time.Minute)
	if err := app.HeadlessKey("escape"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessGameMenuAction("load"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("autosave start mission 10"); err != nil || app.Screen() != ui.ScreenMap {
		t.Fatal("accepted LOAD", err, app.Screen())
	}
	now = now.Add(time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-2.sav")); !os.IsNotExist(err) {
		t.Fatal("LOAD retained old deadline", err)
	}
	now = now.Add(4 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-2.sav")); err != nil {
		t.Fatal("LOAD did not start fresh deadline", err)
	}
	now = now.Add(4 * time.Minute)
	if err := app.OpenMission(f.DirectNewGame(10)); err != nil {
		t.Fatal("accepted new game", err)
	}
	now = now.Add(time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-3.sav")); !os.IsNotExist(err) {
		t.Fatal("NEW GAME retained old deadline", err)
	}
	now = now.Add(4 * time.Minute)
	if err := app.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "rom1-timed-autosave-3.sav")); err != nil {
		t.Fatal("NEW GAME did not start fresh deadline", err)
	}
}

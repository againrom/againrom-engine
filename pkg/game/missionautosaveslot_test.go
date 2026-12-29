package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mod"
	"againrom/pkg/savename"
)

// Every mission start of either game replaces its own restart save and leaves
// the player's numbered saves and the restart saves of other mods as they were.
func TestMissionStartAutosaveReplacesOneSlotInBothGames(t *testing.T) {
	for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
		if filesOf(game).missionAutosaveLabel == nil {
			t.Fatalf("%s: no mission-start label", game)
		}
		dir := t.TempDir()
		own := filepath.Join(dir, "game0000.sav")
		if err := os.WriteFile(own, []byte("own"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{"first", "second"} {
			if err := writeRestartSlot(missionStartSlot, game, mod.Set{}, SaveStore{Dir: dir}, OriginalStore{Dir: t.TempDir()}, []byte(raw)); err != nil {
				t.Fatalf("%s: %v", game, err)
			}
			if got, err := os.ReadFile(filepath.Join(dir, "game9999.sav")); err != nil || string(got) != raw {
				t.Fatalf("%s: restart save %q, %v; want %q", game, got, err, raw)
			}
		}
		if got, err := os.ReadFile(own); err != nil || string(got) != "own" {
			t.Fatalf("%s: the player's save is %q, %v", game, got, err)
		}
		if files, _ := filepath.Glob(filepath.Join(dir, "*.sav")); len(files) != 2 {
			t.Fatalf("%s: saves %v, want the player's and the restart save", game, files)
		}
	}
	alpha := mod.Set{Mods: []mod.SetEntry{{ID: "alpha"}}}
	beta := mod.Set{Mods: []mod.SetEntry{{ID: "beta"}, {ID: "pictures", StateFree: true}}}
	for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
		dir, original := t.TempDir(), OriginalStore{Dir: t.TempDir()}
		names := map[validatedSaveName]bool{}
		for _, mods := range []mod.Set{alpha, {}, beta, alpha, {}} {
			raw := markedSave(t, game, mods)
			name := restartSlotName(dir, missionStartSlot, game, mods, sav.LabelAt(raw), nil)
			names[name] = true
			if err := writeRestartSlot(missionStartSlot, game, mods, SaveStore{Dir: dir}, original, raw); err != nil {
				t.Fatal(err)
			}
			if again := restartSlotName(dir, missionStartSlot, game, mods, sav.LabelAt(raw), nil); again != name {
				t.Fatalf("the restart save moved from %q to %q", name, again)
			}
			if page := (string(name) + ".sav"); !slices.ContainsFunc(saveHidden(missionStartSlot), func(h string) bool { return savename.Match(h, page) }) {
				t.Fatalf("the save page lists %s", page)
			}
		}
		if len(names) != 3 || !names[missionStartSlot] {
			t.Fatalf("restart saves %v, want one for each set of mods", names)
		}
	}
}

func withSlotLabel(t *testing.T, raw []byte, label string) []byte {
	t.Helper()
	raw = bytes.Clone(raw)
	copy(raw[binary.LittleEndian.Uint32(raw[4:]):], label+"\x00")
	if got := string(sav.LabelAt(raw)); got != label {
		t.Fatalf("the save is labelled %q", got)
	}
	return raw
}

// A restart save never takes a file the player named or one of the other game,
// not even under a name of its own, and the names it takes instead are the ones
// the Save page hides.
func TestARestartSaveLeavesTheFileThePlayerNamed(t *testing.T) {
	alpha := mod.Set{Mods: []mod.SetEntry{{ID: "alpha"}}}
	for _, c := range []struct {
		name  string
		game  base.Game
		mods  mod.Set
		first []byte // what game9999 holds
		held  func(own string) []byte
	}{
		{"the first game's own label", base.GameROM1, alpha, markedSave(t, base.GameROM1, mod.Set{}),
			func(own string) []byte { return withSlotLabel(t, markedSave(t, base.GameROM1, alpha), own) }},
		{"the second game's own label", base.GameROM2, alpha, markedSave(t, base.GameROM2, mod.Set{}),
			func(own string) []byte { return withSlotLabel(t, markedSave(t, base.GameROM2, alpha), own) }},
		{"another label of the player's", base.GameROM2, mod.Set{}, markedSave(t, base.GameROM1, mod.Set{}),
			func(string) []byte { return withSlotLabel(t, markedSave(t, base.GameROM2, mod.Set{}), "Bridge") }},
		{"a save of the other game", base.GameROM1, mod.Set{}, markedSave(t, base.GameROM2, mod.Set{}),
			func(string) []byte { return markedSave(t, base.GameROM2, mod.Set{}) }},
	} {
		dir, original := t.TempDir(), OriginalStore{Dir: t.TempDir()}
		write := func(name string, raw []byte) {
			if err := os.WriteFile(filepath.Join(dir, name+".sav"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(missionStartSlot, c.first)
		raw := markedSave(t, c.game, c.mods)
		own := string(restartSlotName(dir, missionStartSlot, c.game, c.mods, sav.LabelAt(raw), nil))
		held := c.held(own)
		write(own, held)
		for range 2 {
			if got := string(restartSlotName(dir, missionStartSlot, c.game, c.mods, sav.LabelAt(raw), nil)); got != own+"-2" {
				t.Fatalf("%s: the restart save is %q beside %q", c.name, got, own)
			}
			if err := writeRestartSlot(missionStartSlot, c.game, c.mods, SaveStore{Dir: dir}, original, raw); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		if got, err := os.ReadFile(filepath.Join(dir, own+".sav")); err != nil || !bytes.Equal(got, held) {
			t.Fatalf("%s: the restart save replaced %s: %v", c.name, own, err)
		}
		hides := func(name string) bool {
			return slices.ContainsFunc(saveHidden(missionStartSlot), func(h string) bool { return savename.Match(h, name+".sav") })
		}
		if !hides(own) || !hides(own+"-2") || hides("game9999-river") || hides(own+" 2") {
			t.Fatalf("%s: the save page hides other names than a restart writes", c.name)
		}
	}
}

func TestRestartSlotsKeepRenamedManualSaves(t *testing.T) {
	for _, row := range []struct {
		game                        base.Game
		slot, manual, first, second string
	}{
		{base.GameROM1, missionStartSlot, "Bridge", "autosave start mission 9", "autosave start mission 10"},
		{base.GameROM2, missionStartSlot, "Bridge", "Restart last mission", "Restart last mission"},
		{base.GameROM2, townLeaveSlot, "Town2", "Town", "Town"},
	} {
		store := SaveStore{Dir: t.TempDir()}
		original := OriginalStore{Dir: t.TempDir()}
		raw := markedSave(t, row.game, mod.Set{})
		manual := withSlotLabel(t, raw, row.manual)
		path := filepath.Join(store.Dir, row.slot+saveExtOf(manual))
		if err := os.WriteFile(path, manual, 0600); err != nil {
			t.Fatal(err)
		}
		for _, label := range []string{row.first, row.second} {
			next := withSlotLabel(t, raw, label)
			if err := writeRestartSlot(row.slot, row.game, mod.Set{}, store, original, next); err != nil {
				t.Fatal(err)
			}
			spare := row.slot + "-" + row.game.Edition().SlotWord + saveExtOf(next)
			if got, err := store.Read(spare); err != nil || !bytes.Equal(got, next) {
				t.Fatalf("restart save %s was not updated: %v", spare, err)
			}
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, manual) {
			t.Fatalf("manual save %s changed: %v", path, err)
		}
	}
}

// markedSave is a town save of game g under mods. The second game's file holds
// the mark in its engine document only.
func markedSave(t *testing.T, g base.Game, mods mod.Set) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(modTestSAV(t))
	if err != nil {
		t.Fatal(err)
	}
	if marked := mods.Marked(); !marked.Empty() {
		if err := markDocumentForMods(&doc, marked, nil, nil, nil, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	if g != base.GameROM2 {
		return raw
	}
	second, _, err := sav.DocumentInProfile(doc, sav.SecondGame, sav.ProfileKeeps{})
	if err != nil {
		t.Fatal(err)
	}
	second.SecondTail = &sav.SecondTail{Pairs: [][2]uint32{{1, 1}}, Locations: []sav.SecondLocation{{ID: 1, Kind: 2}}}
	stored, err := sav.StoreEngineDocument(second, raw)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err = sav.EncodeDocumentData(stored); err != nil {
		t.Fatal(err)
	}
	return raw
}

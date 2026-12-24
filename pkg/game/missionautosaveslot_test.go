package game

import (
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
			name := restartSlotName(dir, missionStartSlot, game, mods)
			names[name] = true
			if err := writeRestartSlot(missionStartSlot, game, mods, SaveStore{Dir: dir}, original, markedSave(t, game, mods)); err != nil {
				t.Fatal(err)
			}
			if again := restartSlotName(dir, missionStartSlot, game, mods); again != name {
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

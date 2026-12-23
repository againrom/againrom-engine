package game

import (
	"path/filepath"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

const (
	formationOff, formationAuto, formationOn = 0, 1, 2
)

// A mission LOAD of the second game keeps the running program's formation,
// retreat and automatic casting; a town file carries the first two between a
// SAVE and a LOAD; a network session leaves the player's formation alone; the
// first game takes all three from the file.
func TestSecondLoadKeepsTheProgramsOptions(t *testing.T) {
	t.Run("mission", missionLoadKeepsTheProgramsOptions)
	t.Run("town", townFileCarriesTheProgramsOptions)
	t.Run("first game", firstGameLoadTakesTheFilesOptions)
}

func stateLeaf(t *testing.T, doc *sav.DocumentData, path string) int32 {
	t.Helper()
	v, present, err := doc.State.ReadLeaf(path)
	if err != nil || !present {
		t.Fatalf("%s: present %v, %v", path, present, err)
	}
	return v.Int32
}

// The party marches and retreats by the program's settings while Game Options
// shows the saved ones, the next SAVE writes both, and the key or a later
// LOAD in the same program takes the shown ones up.
func missionLoadKeepsTheProgramsOptions(t *testing.T) {
	const low = 1
	c := secondCommandMission()
	saved := editSecondRecordsOnly(t, secondCommandFresh(t, c), func(doc *sav.DocumentData) {
		p := documentRawBytes(t, secondPlayerRecords(doc)[0], sav.PlayerPreferenceName)
		p[sav.PlayerTailFormationByte] = sim.FormationModeOfSetting(formationOn)
		p[sav.PlayerAutoCastByte] = byte(sim.AutoCastMinimum | sim.AutoCastOwn)
		sav.PutOrderWithdrawalThresholds(secondCommandBlock(secondHeroCommandRecord(t, doc)), 77, 66)
		for path, value := range map[string]int32{"/GameOptions/Formation": formationOn, "/GameOptions/Wimpy": low} {
			if _, err := patchStateLeaf(doc.State.RootKind, doc.State.DirectoryRecords, doc.State.ValueRecords, path, func(v *sav.CityStateValueData) error {
				v.Int32 = value
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	})
	f, app := casterLoad(t, c, saved)
	percent := int64(0)
	check := func(when string, marches, shown int, cast sim.AutoCastSetting) {
		t.Helper()
		values := f.gameOptionValues(true)
		if mode := f.live.world.FormationMode(sim.SelfSlot); mode != sim.FormationModeOfSetting(int32(marches)) || values[ui.GameOptionFormation] != shown {
			t.Fatalf("%s: marches by mode %d and shows %d, want setting %d and %d", when, mode, values[ui.GameOptionFormation], marches, shown)
		}
		if got := f.live.world.AutoCast(sim.SelfSlot); got != cast || values[ui.GameOptionAutoCast] != cast.LevelNumber() {
			t.Fatalf("%s: casts by %#x and shows level %d, want %#x", when, got, values[ui.GameOptionAutoCast], cast)
		}
		own := 0
		for _, e := range f.live.world.Entities() {
			if e.Owner != sim.SelfSlot {
				continue
			}
			own++
			if want := int32(int64(e.MaxHP) * percent / 100); e.Wimpy != want {
				t.Fatalf("%s: unit %d leaves the fight at %d of %d, want %d", when, e.ID, e.Wimpy, e.MaxHP, want)
			}
		}
		if own == 0 || values[ui.GameOptionRetreat] != low {
			t.Fatalf("%s: %d own units, retreat shows %d", when, own, values[ui.GameOptionRetreat])
		}
		doc := checkSecondMissionFile(t, secondPageSave(t, f, app), 10)
		p := documentRawBytes(t, secondPlayerRecords(&doc)[0], sav.PlayerPreferenceName)
		formation, retreat := stateLeaf(t, &doc, "/GameOptions/Formation"), stateLeaf(t, &doc, "/GameOptions/Wimpy")
		if p[sav.PlayerTailFormationByte] != sim.FormationModeOfSetting(int32(marches)) || p[sav.PlayerAutoCastByte] != byte(cast) || formation != int32(shown) || retreat != low {
			t.Fatalf("%s: the SAVE holds formation %d, mask %#x and options %d and %d", when, p[sav.PlayerTailFormationByte], p[sav.PlayerAutoCastByte], formation, retreat)
		}
	}
	again := func() {
		t.Helper()
		open, town, err := f.RestoreOriginal(saved)
		if err != nil || town {
			t.Fatal("second LOAD", town, err)
		}
		if err := app.OpenMission(open); err != nil {
			t.Fatal(err)
		}
	}
	check("a LOAD in a program just started", formationAuto, formationOn, sim.DefaultAutoCast)
	if err := f.setGameOption(true, ui.GameOptionAutoCast, 3); err != nil {
		t.Fatal(err)
	}
	f.live.tick()
	again()
	percent = 10
	check("the LOAD after it", formationOn, formationOn, sim.AutoCastMaximum|sim.AutoCastOwn)
	f.cycleFormation(f.live)
	f.live.tick()
	check("the key", formationOff, formationOff, sim.AutoCastMaximum|sim.AutoCastOwn)
	again()
	check("a LOAD after the key", formationOff, formationOn, sim.AutoCastMaximum|sim.AutoCastOwn)
	if err := f.setGameOption(true, ui.GameOptionFormation, formationOn); err != nil {
		t.Fatal(err)
	}
	f.live.tick()
	check("OK in Game Options", formationOn, formationOn, sim.AutoCastMaximum|sim.AutoCastOwn)

	// A network session's fresh door over a World in Auto.
	mw := f.live
	mw.world.ImportPlayerFormation(sim.SelfSlot, sim.FormationModeOfSetting(formationAuto))
	if err := f.enterFreshGameOptions(mw); err != nil {
		t.Fatal(err)
	}
	f.installCandidate(&restoreCandidate{newGame: true, town: f.Town, activate: func() { f.live = mw }})
	if got := f.labels.formation.setting(); got != formationOn {
		t.Fatalf("a network session leaves the program with formation %d, want the player's %d", got, formationOn)
	}
}

// A town SAVE writes the formation and the retreat the program holds, before
// and after a mission, and a LOAD of it gives them back.
func townFileCarriesTheProgramsOptions(t *testing.T) {
	const high = 2
	f, app, screen, _ := secondBagFrontOf(t, nil, secondGuardMission())
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	f.LoadOptions()
	choose := func(o ui.GameOption, v int) {
		t.Helper()
		if err := f.setGameOption(false, o, v); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, formation int) []byte {
		t.Helper()
		raw := exportTown(t, f)
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		mode := documentRawBytes(t, secondPlayerRecords(&doc)[0], sav.PlayerPreferenceName)[sav.PlayerTailFormationByte]
		leaf, retreat := stateLeaf(t, &doc, "/GameOptions/Formation"), stateLeaf(t, &doc, "/GameOptions/Wimpy")
		if leaf != int32(formation) || retreat != high || mode != sim.FormationModeOfSetting(int32(formation)) {
			t.Fatalf("%s: the town SAVE holds formation %d, Player byte %d and retreat %d, want setting %d and %d", when, leaf, mode, retreat, formation, high)
		}
		held := f.labels
		f.labels = sessionLabels{}
		if _, town, err := f.RestoreOriginal(raw); err != nil || !town {
			t.Fatal(when, town, err)
		}
		if f.labels.formation.setting() != formation || f.labels.retreat != high {
			t.Fatalf("%s: the town LOAD gives %+v, want %+v", when, f.labels, held)
		}
		return raw
	}
	choose(ui.GameOptionFormation, formationOn)
	choose(ui.GameOptionRetreat, high)
	secondBagEnter(t, f, app, screen)
	f.live.tick()
	f.cycleFormation(f.live)
	f.live.tick()
	secondBagWin(t, f, 10)
	c := f.Town.second
	c.current, c.room = partyPlace{2, 1}, secondTownSquare
	if len(c.available) == 0 || c.available[0] != c.current {
		c.available = append([]partyPlace{c.current}, c.available...)
	}
	f.endLive()
	check("after a won mission", formationOff)
	choose(ui.GameOptionFormation, formationOn)
	check("after OK in the town", formationOn)
}

// A first-game LOAD gives the World and the program the file's settings,
// whatever the program held (DIV-1290), and its towns take no mission Groups.
func firstGameLoadTakesTheFilesOptions(t *testing.T) {
	f := savedFormationFront(t)
	raw := savedFormationLiteral(t, f)
	app := f.App("first-game options")
	load := func() (uint64, int) {
		t.Helper()
		open, town, err := f.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatal("first-game LOAD", town, err)
		}
		if err := app.OpenMission(open); err != nil {
			t.Fatal(err)
		}
		return uint64(f.live.world.Hash()), f.labels.formation.setting()
	}
	hash, formation := load()
	f.live.world.SetAutoCast(f.live.localSlot, sim.AutoCastMaximum|sim.AutoCastOwn)
	for _, held := range []int{formationOff, formationAuto, formationOn} {
		f.labels = sessionLabels{retreat: wimpyModeHigh, formation: holdSetting(held)}
		if again, shown := load(); again != hash || shown != formation {
			t.Fatalf("a program holding %d changes the first game's LOAD: hash %x and %x, formation %d and %d", held, again, hash, shown, formation)
		}
	}
	if tableCampaign(f.Table).carriesMissionGroups() {
		t.Fatal("a first-game town takes the mission's Groups")
	}
}

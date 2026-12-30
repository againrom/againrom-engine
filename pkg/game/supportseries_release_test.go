package game

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// seriesRun is one game's run of a support series: the marks in their order,
// none of them the order of the numbers, and the profile every front reads.
type seriesRun struct {
	options         OptionsStore
	marked, changed []uint16
}

// newSeriesRun marks ids; the change made later takes the first of them out
// and puts it at the end. The support setting stands at the lowest level the
// game offers: Off in the first game, Minimum in the second, which has no Off.
func newSeriesRun(t *testing.T, f *FrontEnd, ids ...uint16) seriesRun {
	t.Helper()
	s := seriesRun{options: OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}, marked: ids}
	s.changed = append(slices.Clone(ids[1:]), ids[0])
	if err := s.options.setGameOption(ui.GameOptionAutoCast, seriesLevel(f)); err != nil {
		t.Fatal(err)
	}
	s.profile(f)
	return s
}

func seriesLevel(f *FrontEnd) int { return slices.Min(ui.GameOptionAutoCast.Offers(f.optionColumn())) }

func (s seriesRun) profile(f *FrontEnd) {
	f.Options = s.options
	f.LoadOptions()
}

// load opens raw in the fresh front f from the main menu's LOAD page.
func (s seriesRun) load(t *testing.T, f *FrontEnd, raw []byte, screen ui.Screen) *ui.App {
	t.Helper()
	f.SetDeterministicFrames(true)
	s.profile(f)
	store := SaveStore{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(store.Dir, "game0001.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	app := f.App("support series LOAD")
	t.Cleanup(app.StopAudio)
	app.SetCutscenes(nil)
	app.Layout(1024, 768)
	f.ConfigureSaveSeams(app, store, OriginalStore{}, nil)
	if err := headlessOpenLoad(app); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("@first"); err != nil || app.Screen() != screen {
		t.Fatalf("LOAD: %v, screen %v, %q", err, app.Screen(), app.HeadlessMessage())
	}
	return app
}

// seriesSteps runs the live mission n frames and closes what it says.
func seriesSteps(t *testing.T, f *FrontEnd, app *ui.App, n int) {
	t.Helper()
	f.live.stopped = false
	for i := 0; ; i++ {
		for page := 0; page < 64 && app.HeadlessNoticeOpen(); page++ {
			if err := app.HeadlessActivate("notice"); err != nil {
				t.Fatal(err)
			}
		}
		if i == n {
			return
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
}

// seriesTeach gives id the spells of the run and spell 1, by which
// spellbookShow finds the open book.
func seriesTeach(t *testing.T, f *FrontEnd, id sim.EntityID, spells ...uint16) {
	t.Helper()
	for _, spell := range append([]uint16{1}, spells...) {
		if !f.live.world.CheatSpell(id, spell) {
			t.Fatalf("entity %d does not learn spell %d", id, spell)
		}
	}
}

// seriesChord pauses and presses Ctrl and the right button on each spell of
// id's book in turn.
func seriesChord(t *testing.T, f *FrontEnd, app *ui.App, id sim.EntityID, spells ...uint16) {
	t.Helper()
	f.live.stopped = true
	spellbookShow(t, app, f.live, id)
	for _, spell := range spells {
		x, y, err := app.HeadlessSpellPoint(uint32(spell))
		if err != nil {
			t.Fatal(err)
		}
		for _, edge := range []string{"ctrl-right-press", "right-release"} {
			if err := app.HeadlessPointer(edge, x, y); err != nil {
				t.Fatal(err)
			}
		}
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
}

// seriesWant checks the order id's entity holds and the order the book shows
// him with, and that the support setting stands where the run put it.
func seriesWant(t *testing.T, step string, f *FrontEnd, id sim.EntityID, world, shown []uint16) {
	t.Helper()
	e := releaseEntity(t, f.live, id)
	got, seen := e.AutoSpells.IDs(), f.live.autocastShown(e).IDs()
	level := f.live.autoCastSetting(f.live.localSlot).LevelNumber()
	t.Logf("%s: mission %d, entity %d holds %v, the book shows %v, setting %d", step, f.liveMission, id, got, seen, level)
	if !slices.Equal(got, world) || !slices.Equal(seen, shown) {
		t.Fatalf("%s: holds %v and shows %v, want %v and %v", step, got, seen, world, shown)
	}
	if level != seriesLevel(f) {
		t.Fatalf("%s: the support setting is %d, want %d", step, level, seriesLevel(f))
	}
}

// seriesMember checks the order of the party member npc, 0 for the hero.
func seriesMember(t *testing.T, step string, party []mapload.PartyMember, npc int, want []uint16) {
	t.Helper()
	i := seriesPlace(t, party, npc)
	got := party[i].AutoSpells.IDs()
	t.Logf("%s: member %q holds %v", step, party[i].ID, got)
	if !slices.Equal(got, want) {
		t.Fatalf("%s: member %q holds %v, want %v", step, party[i].ID, got, want)
	}
}

func seriesPlace(t *testing.T, party []mapload.PartyMember, npc int) int {
	t.Helper()
	i := slices.IndexFunc(party, func(p mapload.PartyMember) bool { return p.CompanionNPC == npc })
	if i < 0 {
		t.Fatalf("no member of NPC %d in %v", npc, partyIDs(party))
	}
	return i
}

func seriesMissionSave(t *testing.T, f *FrontEnd) []byte {
	t.Helper()
	f.live.world.PruneGroupsForSave() // SAVE prunes first; the rest of it changes nothing
	return guestMissionSave(t, f)
}

// seriesActions is the JSON a save holds its automatic spells in.
func seriesActions(t *testing.T, raw []byte) (sav.DocumentData, []byte) {
	t.Helper()
	doc := engineSaveDocument(t, raw)
	leaf, present, err := sav.NativeActions(doc.State)
	if err != nil || !present {
		t.Fatal("the save has no action record", err)
	}
	return doc, leaf
}

// TestReleaseASupportSeriesSurvivesSavesAndTowns proves, on either install,
// that a series of three support spells keeps the order of the player's
// marks: through a SAVE in a pause that also holds a change not carried out
// yet, the cold LOAD, the mission's end, the town, its SAVE and LOAD and the
// next mission. A single mark is saved in the form of the saves before a
// series, and a list no series can have refuses the file. In the first game
// a companion who leaves the party for a mod's mission and returns keeps
// hers, and so does the hero who waits.
func TestReleaseASupportSeriesSurvivesSavesAndTowns(t *testing.T) {
	f := autoCastLevelFront(t)
	second := f.Archives.Game() == base.GameROM2
	ids := []uint16{18, 23, 6}
	if second {
		ids = []uint16{24, 27, 20}
	}
	s := newSeriesRun(t, f, ids...)
	app := f.App("support series")
	t.Cleanup(app.StopAudio)
	app.SetCutscenes(nil)
	app.Layout(1024, 768)
	party := MissionPartyAs(true, f.StartWeapon.Value(), f.Bodies, f.Table)
	if second {
		secondLaterChoose(t, app, "new game")
		f.Carried = party
		secondLaterChoose(t, app, "TAVERN", "TALK 517")
		secondInnNotice(t, app)
		secondLaterChoose(t, app, "EXIT", "GATES", "mission 10")
	} else if err := app.OpenMission(f.MissionOpenerWith(f.NewGameMission(), party)); err != nil {
		t.Fatal(err)
	}
	if f.live == nil || f.liveMission != 10 {
		t.Fatalf("mission %d opened, want 10", f.liveMission)
	}
	if err := f.setGameOption(true, ui.GameOptionAutoCast, seriesLevel(f)); err != nil {
		t.Fatal(err)
	}
	seriesSteps(t, f, app, 20)
	hero := f.live.mission.ids[0]
	seriesTeach(t, f, hero, ids...)

	seriesChord(t, f, app, hero, s.marked...)
	seriesWant(t, "marked in a pause", f, hero, nil, s.marked)
	seriesSteps(t, f, app, 4)
	seriesWant(t, "marked and resumed", f, hero, s.marked, s.marked)

	seriesChord(t, f, app, hero, ids[0], ids[0])
	seriesWant(t, "changed in a pause", f, hero, s.marked, s.changed)
	paused := seriesMissionSave(t, f)
	g := autoCastLevelFront(t)
	gapp := s.load(t, g, paused, ui.ScreenMap)
	assertCurrentWorldEqual(t, f.live.world, g.live.world, "LOAD of the changed series")
	loaded := g.live.mission.ids[0]
	seriesWant(t, "mission LOAD in the pause", g, loaded, s.marked, s.changed)
	seriesSteps(t, f, app, 4)
	seriesSteps(t, g, gapp, 4)
	seriesWant(t, "played on without the LOAD", f, hero, s.changed, s.changed)
	seriesWant(t, "played on after the LOAD", g, loaded, s.changed, s.changed)

	seriesRefused(t, paused, s.marked)
	s.oneMark(t, f, app, hero)

	s.townRoute(t, g, gapp, second)
	if !second {
		t.Run("companion", s.companion)
	}
}

// seriesRefused gives the save raw, whose record holds the series marked, a
// list no series can have and wants the LOAD refused in one short line.
func seriesRefused(t *testing.T, raw []byte, marked []uint16) {
	t.Helper()
	const field = `"AutoSpell":`
	list, err := json.Marshal(marked)
	if err != nil {
		t.Fatal(err)
	}
	f := autoCastLevelFront(t)
	for name, bad := range map[string][]uint16{
		"twice": {marked[0], marked[1], marked[0]}, "zero": {marked[0], 0}, "past the last spell": {marked[0], sim.SpellIDLimit},
	} {
		doc, leaf := seriesActions(t, raw)
		wrong, err := json.Marshal(bad)
		if err != nil {
			t.Fatal(err)
		}
		changed := bytes.ReplaceAll(leaf, append([]byte(field), list...), append([]byte(field), wrong...))
		if bytes.Equal(changed, leaf) {
			t.Fatalf("the save does not hold the series %s", list)
		}
		if err := sav.SetNativeActions(&doc.State, changed); err != nil {
			t.Fatal(err)
		}
		file, err := sav.EncodeDocumentData(doc)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = f.RestoreOriginal(file)
		if err == nil || !strings.Contains(err.Error(), "automatic spells: spell ") || len(err.Error()) > 300 {
			t.Fatalf("%s: the LOAD of %s answers %v", name, wrong, err)
		}
		t.Logf("%s: %s refused: %v", name, wrong, err)
	}
}

// oneMark sets one attacking spell with the right button alone. Its record is
// the number the saves before a series hold, and it opens as a list of one.
func (s seriesRun) oneMark(t *testing.T, f *FrontEnd, app *ui.App, hero sim.EntityID) {
	t.Helper()
	const fireArrow = 1
	one := []uint16{fireArrow}
	f.live.stopped = true
	spellbookShow(t, app, f.live, hero)
	pausedAutocastRightClick(t, app, fireArrow)
	seriesSteps(t, f, app, 4)
	seriesWant(t, "one mark", f, hero, one, one)
	raw := seriesMissionSave(t, f)
	_, leaf := seriesActions(t, raw)
	if !bytes.Contains(leaf, []byte(`"AutoSpell":1,`)) || bytes.Contains(leaf, []byte(`"AutoSpell":[`)) {
		t.Fatal("one mark is not saved as a number")
	}
	cold := autoCastLevelFront(t)
	s.load(t, cold, raw, ui.ScreenMap)
	assertCurrentWorldEqual(t, f.live.world, cold.live.world, "LOAD of one mark")
	seriesWant(t, "one mark after LOAD", cold, cold.live.mission.ids[0], one, one)
}

// townRoute ends missions 10 and 20 of f, saves the town they lead to, loads
// it cold and opens the mission after it.
func (s seriesRun) townRoute(t *testing.T, f *FrontEnd, app *ui.App, second bool) {
	t.Helper()
	if second {
		secondContinuedWin(t, f, app)
		secondLaterChoose(t, app, "notice")
	} else {
		if next, line, err := f.LiveCompleteCampaign(); err != nil || next != 20 {
			t.Fatal("the end of mission 10 leads to", next, line, err)
		}
		if err := app.OpenMission(f.MissionOpener(20)); err != nil {
			t.Fatal(err)
		}
	}
	if f.live == nil || f.liveMission != 20 {
		t.Fatalf("mission %d follows mission 10, want 20", f.liveMission)
	}
	seriesWant(t, "the next mission", f, f.live.mission.ids[0], s.changed, s.changed)
	if second {
		seriesSteps(t, f, app, 20)
		secondContinuedWin(t, f, app)
		secondLaterChoose(t, app, "notice", "town 2")
	} else if next, line, err := f.LiveCompleteCampaign(); err != nil || next != 0 {
		t.Fatal("the end of mission 20 leads to", next, line, err)
	}
	seriesMember(t, "the town", f.NextParty(), 0, s.changed)

	cold := autoCastLevelFront(t)
	coldApp := s.load(t, cold, exportTown(t, f), ui.ScreenTown)
	seriesMember(t, "the town after LOAD", cold.NextParty(), 0, s.changed)
	if second {
		screen := cold.TownScreen().(*townScreen)
		coldApp.SetTown(screen)
		screen.TownSquareActive(true)
		secondLaterChoose(t, coldApp, "TAVERN")
		secondPageTalk(t, cold, coldApp, "TALK 22")
		secondLaterChoose(t, coldApp, "EXIT", "GATES")
		secondLaterEnter(t, cold, coldApp, 30)
	} else if err := coldApp.OpenMission(cold.MissionOpener(cold.Town.Chapter())); err != nil {
		t.Fatal(err)
	}
	if cold.liveMission != 30 {
		t.Fatalf("mission %d follows the town, want 30", cold.liveMission)
	}
	seriesWant(t, "the mission after the town", cold, cold.live.mission.ids[0], s.changed, s.changed)
}

// companion lets companion 22 leave the party for a mod's mission after
// mission 30 while the hero waits, each with a series of another order.
func (s seriesRun) companion(t *testing.T) {
	dir := guestMods(t, guestModID)
	writeModFile(t, dir, guestModID, "data/missions.toml", "[[mission]]\nkey = \"joined\"\nnumber = 35\n"+
		"map = \"maps/{lang}/m10.alm\"\nafter = 30\nparty = \"npc22\"\n")
	f := landingModFront(t, dir, guestModID)
	s.profile(f)
	app, next := guestRoute(t, f, []int{0, 1, 0})
	t.Cleanup(app.StopAudio)
	app.SetCutscenes(nil)
	app.Layout(1024, 768)
	if next != 0 || f.Town.Chapter() != 30 {
		t.Fatalf("mission 20's win answered %d in chapter %d", next, f.Town.Chapter())
	}
	if err := app.OpenMission(f.MissionOpener(30)); err != nil {
		t.Fatal(err)
	}
	orders := map[int][]uint16{0: s.marked, guestCompanion: s.changed}
	live := f.live.mission
	seriesSteps(t, f, app, 20)
	for npc, order := range orders {
		id := live.ids[seriesPlace(t, live.party, npc)]
		seriesTeach(t, f, id, order...)
		seriesChord(t, f, app, id, order...)
	}
	seriesSteps(t, f, app, 4)
	for npc, order := range orders {
		seriesWant(t, "before she leaves", f, live.ids[seriesPlace(t, live.party, npc)], order, order)
	}
	if next, line, err := f.LiveCompleteCampaign(); err != nil || next != registryReleaseNo {
		t.Fatal("the end of mission 30 leads to", next, line, err)
	}
	if err := app.OpenMission(f.MissionOpener(registryReleaseNo)); err != nil {
		t.Fatal(err)
	}
	if party := f.LiveParty(); len(party) != 1 || party[0].CompanionNPC != guestCompanion {
		t.Fatalf("the mod's mission is played by %v", partyIDs(party))
	}
	seriesWant(t, "she plays alone", f, f.live.mission.ids[0], s.changed, s.changed)

	raw := seriesMissionSave(t, f)
	g := landingModFront(t, dir, guestModID)
	s.load(t, g, raw, ui.ScreenMap)
	assertCurrentWorldEqual(t, f.live.world, g.live.world, "LOAD while she plays alone")
	seriesWant(t, "she plays alone after LOAD", g, g.live.mission.ids[0], s.changed, s.changed)
	if _, line, err := g.LiveCompleteCampaign(); err != nil {
		t.Fatal(line, err)
	}
	cold := landingModFront(t, dir, guestModID)
	coldApp := s.load(t, cold, exportTown(t, g), ui.ScreenTown)
	for npc, order := range orders {
		seriesMember(t, "back in the town", g.NextParty(), npc, order)
		seriesMember(t, "back in the town after LOAD", cold.NextParty(), npc, order)
	}
	if err := coldApp.OpenMission(cold.MissionOpener(cold.Town.Chapter())); err != nil {
		t.Fatal(err)
	}
	live = cold.live.mission
	for npc, order := range orders {
		seriesWant(t, "the mission after her return", cold, live.ids[seriesPlace(t, live.party, npc)], order, order)
	}
}

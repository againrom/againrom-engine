package game

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/intmath"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// TestReleaseSecondGameInnInterceptUnitSetsOutForTheInn takes the intercept
// quest an installed second-game session map offers a levelled hero and
// reads that the unit it names walks toward the Inn.
func TestReleaseSecondGameInnInterceptUnitSetsOutForTheInn(t *testing.T) {
	f := secondGameFront(t)
	app := f.App("intercept")
	app.Layout(640, 480)
	f.ConfigureSaveSeams(app, SaveStore{Dir: t.TempDir()}, OriginalStore{}, nil)
	f.ConfigureCharacters(app, CharacterStore{Dir: filepath.Join(t.TempDir(), "characters")})
	if err := app.HeadlessActivate("multi player"); err != nil {
		t.Fatal(err)
	}
	sessionKey(t, app, "enter")
	st, _ := app.HeadlessChargenState()
	for range len(st.Name) {
		_ = app.HeadlessType("", true)
	}
	_ = app.HeadlessType("Zed", false)
	routeChargenPress(t, app, ui.ChargenControlForward)
	routeChargenPress(t, app, ui.ChargenControlPlay)
	sessionKey(t, app, "enter", "enter", "enter")
	rows := filledMapRows(t, app, 2)
	entered, did11, did12 := false, false, false
	for m, row := range rows {
		if !row.Choosable {
			continue
		}
		if entered {
			sessionEnd(t, f, app, "leave")
			app.OpenCharacters()
			sessionKey(t, app, "enter", "enter", "enter", "enter")
			filledMapRows(t, app, len(rows))
		}
		for range m {
			sessionKey(t, app, "down")
		}
		sessionKey(t, app, "enter")
		entered = true
		if f.live == nil {
			continue
		}
		w := f.live.world
		hero := secondMissionActor(t, w)
		w.SetSkillLevels(hero.ID, [6]int32{0, 30, 30, 30, 30, 30})
		for _, s := range w.Structures() {
			if s.Kind != 67 {
				continue
			}
			if f.townUI == nil {
				f.townUI = f.TownScreen().(*townScreen)
				app.SetTown(f.townUI)
			}
			f.live.useStructure(uint32(hero.ID), uint32(s.ID))
			for range 6000 {
				if err := app.HeadlessStep(); err != nil {
					t.Fatal(err)
				}
				if e, _ := w.Entity(hero.ID); e.OffMap {
					break
				}
			}
			seats, _ := f.townUI.innPageSeats()
			tookHere := false
			for i := range seats {
				if did11 || seats[i].quest == nil || seats[i].quest.Kind != 11 {
					continue
				}
				unit, _ := w.Entity(sim.EntityID(seats[i].quest.Subject))
				before := max(intmath.Abs(unit.X-s.Col), intmath.Abs(unit.Y-s.Row))
				f.townUI.questAction(&seats[i], innGet)
				f.townUI.Back()
				for range 3 {
					if err := app.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
				}
				if !slices.Contains(f.live.view.QuestTargets(), seats[i].quest.Subject) {
					t.Fatalf("map %q: the taken intercept's unit is not marked, marks %v", row.Text, f.live.view.QuestTargets())
				}
				for range 600 {
					sim.Step(w, nil)
				}
				unit, _ = w.Entity(sim.EntityID(seats[i].quest.Subject))
				after := max(intmath.Abs(unit.X-s.Col), intmath.Abs(unit.Y-s.Row))
				if after >= before {
					t.Fatalf("map %q: the intercept unit stood %d cells from the Inn, then %d", row.Text, before, after)
				}
				did11, tookHere = true, true
				break
			}
			for i := range seats {
				if tookHere || did12 || seats[i].quest == nil || seats[i].quest.Kind != 12 {
					continue
				}
				q := *seats[i].quest
				f.townUI.questAction(&seats[i], innGet)
				f.townUI.Back()
				for range 3 {
					if err := app.HeadlessStep(); err != nil {
						t.Fatal(err)
					}
				}
				members := sim.BuildingVisit{}.InnTargets(w, q)
				if len(members) == 0 {
					t.Fatalf("map %q: the taken raid names no living member", row.Text)
				}
				for _, id := range members {
					if !slices.Contains(f.live.view.QuestTargets(), uint32(id)) {
						t.Fatalf("map %q: raid member %d is not marked after the order, marks %v", row.Text, id, f.live.view.QuestTargets())
					}
				}
				for _, id := range members {
					sim.Step(w, []sim.Command{sim.TerminalKill(id)})
				}
				for range 3 {
					sim.Step(w, nil)
				}
				if slices.ContainsFunc(sim.BuildingVisit{}.InnOpenQuests(w, hero.Owner), func(o sim.InnOption) bool { return o.Kind == 12 && o.Subject == q.Subject }) {
					t.Fatalf("map %q: the raid stays open after its group died", row.Text)
				}
				did12 = true
				break
			}
			if did11 && did12 {
				return
			}
		}
	}
	if did11 || did12 {
		t.Logf("intercept driven %v, raid driven %v", did11, did12)
		return
	}
	t.Skip("no installed session map offered an intercept quest")
}

package game

import (
	"maps"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// secondHiresContent is the guard mission with the rows of two hires, a Bowman
// and a Swordsman, and of the companion.
func secondHiresContent() secondMissionContent {
	c := secondGuardMission()
	c.humans[30] = identityTable().Humans.(dbCollection)[30]
	for i, typ := range []int32{15, 7} {
		p := mercenaryHumanRow(typ, 1, 0, 10)
		p[0], p[1], p[2], p[3], p[4], p[5] = 25, 20, 15, 10, 100, 0
		p[24] = 10010 + int32(10*i)
		c.humans[257+i] = dbEntry{name: []string{"Bowman", "Swordsman"}[i], params: p}
	}
	return c
}

// hireSecondHires hires both in the campaign of f, whose hero has a companion.
func hireSecondHires(f *FrontEnd) {
	f.Carried[1].DefinitionRow = 30
	bank := &f.Town.second.bank
	bank[768] = 70
	for i := range 2 {
		bank[512+i], bank[532+i] = 1, 1
	}
}

// fell kills the members dead of f's mission and steps its World until their
// bodies are done, or until they are gone. Nobody else falls; first are the
// commands of the first step.
func fell(t *testing.T, f *FrontEnd, dead []sim.EntityID, gone bool, first ...sim.Command) {
	t.Helper()
	w := f.live.world
	for _, id := range dead {
		if err := w.HeadlessKill(id); err != nil {
			t.Fatal(err)
		}
	}
	for n := 0; ; n++ {
		waits := slices.ContainsFunc(dead, func(id sim.EntityID) bool {
			e, stands := w.Entity(id)
			return stands && (gone || !e.CorpseDecayed)
		})
		if !waits {
			return
		}
		if n == 100000 {
			t.Fatalf("the bodies %v stand", dead)
		}
		for _, other := range w.EntityView() {
			if other.Alive() {
				_ = w.HeadlessHeal(other.ID)
			}
		}
		sim.Step(w, first)
		first = nil
	}
}

// slotCells are the cells whose footprint slot names id.
func slotCells(w *sim.World, id sim.EntityID) (cells []uint16) {
	for _, r := range w.SavedCellRecords() {
		if r.FootGround.Bound && r.FootGround.Entity == id {
			cells = append(cells, r.Cell)
		}
	}
	return cells
}

func editMissionRows(t *testing.T, raw []byte, change func(*currentMissionRows)) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _, err := sav.NativeActions(doc.State)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readMissionRows(leaf)
	if err != nil {
		t.Fatal(err)
	}
	change(a.Mission)
	if err := writeTownRows(&doc, a); err != nil {
		t.Fatal(err)
	}
	if raw, err = sav.EncodeDocumentData(doc); err != nil {
		t.Fatal(err)
	}
	return raw
}

// A hire who fell stays in the party after a LOAD of the records, at his place
// and with his number, while his body lies on the field and after it has left,
// and the members behind him keep their numbers, in the slots of the cells too.
// An order after the LOAD does what it does in the game played on. A party that
// is dead to the last member stays so.
func TestAMissionFileKeepsTheMembersWhoFell(t *testing.T) {
	content := secondHiresContent()
	content.terrain, content.costs = true, true
	content.conditions = []alm.ScriptNode{
		{Label: "Hero", ID: 21, Opcode: uint32(sim.ScriptCheckAlive), Type: [10]uint32{4}, Value: [10]uint32{10001}},
		{Label: "Knight", ID: 22, Opcode: uint32(sim.ScriptCheckAlive), Type: [10]uint32{4}, Value: [10]uint32{7}}}
	for name, gone := range map[string]bool{"a body": false, "no body": true} {
		t.Run(name, func(t *testing.T) {
			f, app, screen, _ := secondBagFrontOf(t, nil, content)
			hireSecondHires(f)
			secondBagEnter(t, f, app, screen)
			for range 4 {
				f.live.tick()
			}
			w, m := f.live.world, f.live.mission
			at := slices.IndexFunc(m.party, func(p mapload.PartyMember) bool { return p.ID == "hire:1" })
			if len(m.ids) != 4 || at < 1 || at == len(m.ids)-1 {
				t.Fatalf("the party %v has the hire at %d", m.ids, at)
			}
			dead, behind := m.ids[at], m.ids[at+1]
			walk := func() sim.Command {
				e, _ := w.Entity(behind)
				return sim.MoveTo(behind, sim.CellPoint{X: e.X + 2, Y: e.Y + 2})
			}
			fell(t, f, []sim.EntityID{dead}, gone, walk())
			// The hero came to his cell after the last refresh: it is not uncovered.
			fog := f.live.fog
			hero, _ := w.Entity(m.ids[0])
			under := int(hero.Y)*fog.cols + int(hero.X)
			fog.explored[under], fog.visible[under] = 0, 0
			raw := savedMission(t, f)
			load := func(file []byte) *mapWorld {
				t.Helper()
				return secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, file)).live
			}
			cold := load(raw)
			if !slices.Equal(cold.mission.ids, m.ids) || len(cold.mission.party) != len(m.party) {
				t.Fatalf("%d members with the numbers %v, want %v", len(cold.mission.party), cold.mission.ids, m.ids)
			}
			// A companion enters a mission without a row of his own, and the row
			// hireSecondHires gives him is for the town: LOAD keeps none.
			doc, err := sav.DecodeDocumentData(raw)
			if err != nil {
				t.Fatal(err)
			}
			older, err := sav.EncodeDocumentData(asOlderBuild(doc))
			if err != nil {
				t.Fatal(err)
			}
			byCopy := secondMissionLoadBytesOf(t, content, older).live.mission.party
			if len(byCopy) != len(m.party) {
				t.Fatalf("the LOAD by the copy has %d members, want %d", len(byCopy), len(m.party))
			}
			for i, p := range m.party {
				if p.Hired() && byCopy[i].DefinitionRow != p.DefinitionRow {
					t.Errorf("the hire %d is of row %d by the copy, want %d", i, byCopy[i].DefinitionRow, p.DefinitionRow)
				}
				if got, row := cold.mission.party[i], byCopy[i].DefinitionRow; got.ID != p.ID || got.Hired() != p.Hired() || got.DefinitionRow != row {
					t.Errorf("member %d is %q of row %d, want %q of row %d", i, got.ID, got.DefinitionRow, p.ID, row)
				}
			}
			men := bankHires.count(cold.mission.party, cold.mission.ids, cold.world)
			if want := bankHires.count(m.party, m.ids, w); !maps.Equal(men, want) || gone && men[1].fallen != 1 {
				t.Errorf("LOAD counts the hires %v, want %v", men, want)
			}
			if got, want := slotCells(cold.world, behind), slotCells(w, behind); len(want) == 0 || !slices.Equal(got, want) {
				t.Errorf("the member %d behind him has the slots %v, want %v and one at least", behind, got, want)
			}
			assertMissionWorldEqual(t, w, cold.world, "LOAD")
			if !slices.Equal(cold.fog.explored, fog.explored) || !slices.Equal(cold.fog.visible, fog.visible) {
				t.Error("LOAD gives other explored cells or other cells in sight than the game saved")
			}
			orders := []sim.Command{walk(), sim.Attack(m.ids[0], knightOf(t, f))}
			for range 40 {
				sim.Step(w, orders)
				sim.Step(cold.world, orders)
				orders = nil
			}
			assertMissionWorldEqual(t, w, cold.world, "40 ticks after LOAD and two orders")

			// Without the row he is out of the party, as in a file of an earlier
			// build. A number that a unit of the LOAD has is not his.
			before := load(editMissionRows(t, raw, func(r *currentMissionRows) {
				if len(r.Apart) != 1 || r.Apart[0].At != at || r.Apart[0].Member.Entity != dead {
					t.Fatalf("the rows of the party are %+v", r.Apart)
				}
				r.Numbers, r.Apart = nil, nil
			}))
			if n := len(before.mission.party); n != len(m.party)-1 {
				t.Errorf("without the row the party has %d members, want %d", n, len(m.party)-1)
			}
			if !gone {
				return
			}
			taken := before.mission.ids[0]
			other := load(editMissionRows(t, raw, func(r *currentMissionRows) { r.Numbers, r.Apart[0].Member.Entity = nil, taken }))
			ids := other.mission.ids
			if len(ids) != len(m.ids) || other.mission.party[at].ID != "hire:1" {
				t.Fatalf("with a taken number the party has the numbers %v", ids)
			}
			if _, stands := other.world.Entity(ids[at]); stands || ids[at] == taken || slices.Index(ids, ids[at]) != at {
				t.Errorf("the fallen hire has the number %d of a unit in %v", ids[at], ids)
			}
		})
	}
	t.Run("all members", func(t *testing.T) {
		f, app, screen, _ := secondBagFrontOf(t, nil, content)
		hireSecondHires(f)
		secondBagEnter(t, f, app, screen)
		for range 4 {
			f.live.tick()
		}
		w, m := f.live.world, f.live.mission
		// The table of the test has no weapons, and no sheet of a member who
		// holds one derives. In a game each has the part from the start.
		for _, id := range m.ids {
			w.SeedItemSpeed(id, 0)
		}
		hero, _ := w.Entity(m.ids[0])
		sim.Step(w, []sim.Command{sim.GroupMoveTo(hero.ID, sim.CellPoint{X: hero.X + 2, Y: hero.Y + 2}, 1)})
		fell(t, f, m.ids, false)
		if hero, _ = w.Entity(hero.ID); hero.CommandGroup == 0 {
			t.Fatal("the hero fell in no command Group")
		}
		if checks := w.Script().Checks(); len(checks) != 2 || !checks[0].HasUnit || checks[0].Unit != hero.ID {
			t.Fatalf("the script of the mission does not name the hero: %+v", checks)
		}
		cold := secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, savedMission(t, f))).live
		if !slices.Equal(cold.mission.ids, m.ids) {
			t.Fatalf("the dead party has the numbers %v, want %v", cold.mission.ids, m.ids)
		}
		for i, p := range m.party {
			if e, stands := cold.world.Entity(m.ids[i]); cold.mission.party[i].ID != p.ID || stands && e.Alive() {
				t.Errorf("member %d is %q and lives %v, want a dead %q", i, cold.mission.party[i].ID, stands && e.Alive(), p.ID)
			}
		}
		if got, _ := cold.world.Entity(hero.ID); got.CommandGroup != hero.CommandGroup {
			t.Errorf("the dead hero is in the Group %d, want %d", got.CommandGroup, hero.CommandGroup)
		}
		if got, want := cold.world.Script().Checks(), w.Script().Checks(); !slices.Equal(got, want) {
			t.Errorf("the script has the checks %+v, want %+v", got, want)
		}
		assertMissionWorldEqual(t, w, cold.world, "a dead party")
	})
}

// A living member whose record the tables do not know is of the party again,
// after the member before him. A body, a unit of another Player, one with a row
// in Apart and one without a unit are not seated.
func TestALivingMemberNoTableKnowsStaysInTheParty(t *testing.T) {
	units := []sim.Entity{{ID: 1, HP: 9, MaxHP: 9, Owner: 1}, {ID: 2, HP: 9, MaxHP: 9, Owner: 1}, {ID: 3, HP: 9, MaxHP: 9, Owner: 1},
		{ID: 4, HP: 9, MaxHP: 9, Owner: 1}, {ID: 5, HP: 9, MaxHP: 9, Owner: 2}, {ID: 6, HP: 9, MaxHP: 9, Owner: 1}, {ID: 7, HP: 9, MaxHP: 9, Owner: 1}}
	for i := range units {
		units[i].X, units[i].Y = int32(i), 1
	}
	w, err := sim.NewWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, make([]byte, 64), units)
	if err != nil {
		t.Fatal(err)
	}
	rows := currentMissionRows{Apart: []currentMissionMember{{Unit: 16}}}
	by := missionUnits{actors: map[uint32]sim.EntityID{}, fallen: map[uint32]bool{14: true}}
	for _, e := range units {
		key := 10 + uint32(e.ID)
		by.actors[key] = e.ID
		rows.Party = append(rows.Party, currentMissionPerson{Unit: key})
	}
	rows.Party = append(rows.Party, currentMissionPerson{Unit: 99})
	party, ids := rows.seatOwn(by, w, []mapload.PartyMember{{ID: "hero"}, {ID: "third"}}, []sim.EntityID{1, 3})
	if !slices.Equal(ids, []sim.EntityID{1, 2, 3, 7}) || len(party) != 4 || party[0].ID != "hero" || party[2].ID != "third" || party[1].ID+party[3].ID != "" {
		t.Errorf("the party has the numbers %v and the members %+v", ids, party)
	}
	if party, ids = rows.seatOwn(by, w, party, ids); len(party) != 4 || !slices.Equal(ids, []sim.EntityID{1, 2, 3, 7}) {
		t.Errorf("a whole party becomes %v", ids)
	}
}

// A unit with a negative maximum of health, which a row of a mod gave, loads by
// the records before its fall and after it, with a maximum of 0, and the SAVE
// after the LOAD loads too. The great maximum of a living unit stays.
func TestAUnitOfANegativeMaximumLoadsByItsRecords(t *testing.T) {
	content := secondGuardMission()
	content.terrain, content.costs = true, true
	for _, ticks := range []int{0, 40} {
		f, app, screen, _ := secondBagFrontOf(t, nil, content)
		secondBagEnter(t, f, app, screen)
		id := knightOf(t, f)
		field := fieldOfWorld(f.live.world, "entities")
		for i := range field.Len() {
			if e := field.Index(i).Addr().Interface().(*sim.Entity); e.ID == id {
				e.HP, e.MaxHP, e.CheatKilled = -9, -9, true
			}
		}
		for range ticks {
			f.live.tick()
		}
		for round := 1; round <= 2; round++ {
			before, stood := f.live.world.Entity(id)
			f = secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, savedMission(t, f)))
			back, stands := f.live.world.Entity(id)
			if stands != stood || back.HP != before.HP || back.MaxHP != 0 || back.Decay != before.Decay || back.CheatKilled != before.CheatKilled {
				t.Errorf("%d ticks, LOAD %d: %v with %d/%d at stage %d, to fall %v; want %v with %d/0 at stage %d, to fall %v", ticks, round,
					stands, back.HP, back.MaxHP, back.Decay, back.CheatKilled, stood, before.HP, before.Decay, before.CheatKilled)
			}
		}
	}
	for _, tc := range []struct{ health, most, want uint32 }{{10, 40000, 40000}, {0xfff7, 0xfff7, 0}, {0, 0xfff7, 0}, {0xfff7, 30, 30}} {
		doc := sav.DocumentData{Objects: []sav.DocumentRecordData{{Class: "Unit", Values: []sav.DocumentValueData{{Name: "Health", Value: tc.health}, {Name: "HealthMax", Value: tc.most}}}}}
		changed := settleRecordedMaximum(&doc)
		if got, _ := savedStructureValue(&doc.Objects[0], "HealthMax"); got != tc.want || changed != (tc.want != tc.most) {
			t.Errorf("health %#x: the maximum %#x becomes %#x, want %#x", tc.health, tc.most, got, tc.want)
		}
	}
}

// The sight of a mission comes back cell by cell, inside the explored cells the
// file has. Runs that do not fill the map give no plane.
func TestTheRowsKeepTheCellsInSight(t *testing.T) {
	for _, plane := range [][]byte{{0, 0, 1, 1, 0, 1}, {1, 1, 1, 0, 0, 0}, {0, 0, 0, 0, 0, 0}, {1, 1, 1, 1, 1, 1}} {
		f := sightOf(&currentMissionFog{Cols: 3, Rows: 2, Visible: plane}).fog()
		if f.Cols != 3 || f.Rows != 2 || !slices.Equal(f.Visible, plane) {
			t.Errorf("the plane %v comes back as %+v", plane, f)
		}
		f.within([]byte{1, 1, 1, 0, 1, 1})
		if err := f.validate(); err != nil || f.Visible[3] != 0 {
			t.Errorf("the plane %v is %v inside the explored cells: %v", plane, f.Visible, err)
		}
	}
	for _, s := range []missionSight{{Cols: 3, Rows: 2, Runs: []int32{2, 3}}, {Cols: 3, Rows: 2, Runs: []int32{2, 5}}, {Cols: 3, Rows: 2, Runs: []int32{-1, 7}}, {Cols: 257, Rows: 2}, {}} {
		f := s.fog()
		f.within(make([]byte, s.Cols*s.Rows))
		if f.validate() == nil {
			t.Errorf("the runs %+v give a plane", s)
		}
	}
}

// The rows name a member who serves another Player, whom the records do not
// give to the party, and each run of numbers once.
func TestTheRowsNameAMemberOfAnotherPlayer(t *testing.T) {
	f, app, screen, _ := secondBagFrontOf(t, nil, secondHiresContent())
	hireSecondHires(f)
	secondBagEnter(t, f, app, screen)
	s, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	given := new(sim.World)
	if err := given.UnmarshalBinary(marshalWorld(t, f.live.world)); err != nil {
		t.Fatal(err)
	}
	const at, key = 2, 900
	id := s.CurrentPartyIDs[at]
	held, keys := &currentActionData{}, map[sim.EntityID]uint32{}
	for i, member := range s.CurrentPartyIDs {
		held.Party, keys[member] = append(held.Party, currentPartyMember{Entity: member}), key+uint32(i)
	}
	var rows currentMissionRows
	if rows.stateApart(s, given, f.Table, held, keys); len(rows.Apart) != 0 {
		t.Fatalf("a whole party has the rows %+v", rows.Apart)
	}
	field := fieldOfWorld(given, "entities")
	for i := range field.Len() {
		if e := field.Index(i).Addr().Interface().(*sim.Entity); e.ID == id {
			e.Owner = 2
		}
	}
	rows.stateApart(s, given, f.Table, held, keys)
	if len(rows.Apart) != 1 || rows.Apart[0].At != at || rows.Apart[0].Unit != key+at || rows.Apart[0].Member.Entity != id || rows.Apart[0].Member.Template != nil {
		t.Errorf("the rows are %+v, want the member %d at %d", rows.Apart, id, at)
	}

	numbers := missionNumbers(map[sim.EntityID]uint32{5: 50, 6: 60, 7: 0, 8: 80, 9: 90}, map[uint32]archiveIndex{50: 1, 60: 2, 80: 3})
	if len(numbers) != 2 || numbers[0].First != 5 || !slices.Equal(numbers[0].Units, []uint32{50, 60}) || numbers[1].First != 8 || !slices.Equal(numbers[1].Units, []uint32{80}) {
		t.Errorf("the numbers are %+v", numbers)
	}
}

// A Catapult summoned in the second game is no hire: it stands beside the party
// after a LOAD by the records too. What lowered its statistics for good is kept,
// and a permanent potion gives it what it gives in the game played on.
func TestASummonedCatapultIsNoMemberAfterALoad(t *testing.T) {
	content := secondSlotCreatureMission()
	content.terrain, content.costs = true, true
	row := content.creatures[2]
	row.name, row.params[4] = siegeHireName(1), 50
	content.creatures[2] = row
	f, app, screen, _ := secondBagFrontOf(t, nil, content)
	secondBagEnter(t, f, app, screen)
	w, party := f.live.world, slices.Clone(f.live.mission.ids)
	hero, _ := w.Entity(party[0])
	c, err := mapload.CheatCreature(row.name, false, f.Table, mapload.DifficultyNormal)
	if err != nil {
		t.Fatal(err)
	}
	c.Actor.Owner, c.Actor.ActorLoad.Source.HasOwner = hero.Owner, true
	id, err := w.ChatSummon(c.Actor, c.Pack, c.Worn, hero.X, hero.Y, c.Positions...)
	if err != nil {
		t.Fatal(err)
	}
	f.live.rememberCreatedActor(id, c.Name)
	if !w.ChangeStat(id, 1, -3) || !w.ChangeStat(id, 2, -4) {
		t.Fatal("no statistic is lowered")
	}
	if e, _ := w.Entity(id); e.PotionStats != [4]int32{0, -3, -4} || e.PotionHeadroom != [4]int32{0, 3, 4} {
		t.Fatalf("the creature has the gains %v and the room %v", e.PotionStats, e.PotionHeadroom)
	}
	back := secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, savedMission(t, f)))
	summoned := func(f *FrontEnd) sim.EntityID {
		var ids []sim.EntityID
		for _, e := range f.live.world.Entities() {
			if e.Owner == hero.Owner && e.Class == secondCatapultClass {
				ids = append(ids, e.ID)
			}
		}
		if len(ids) != 1 {
			t.Fatalf("the creatures of the hero's Player are %v, want one", ids)
		}
		if e, _ := f.live.world.Entity(ids[0]); e.ActorLoad.Source.Class != 1 {
			t.Fatalf("the summoned creature is of source class %d, want 1", e.ActorLoad.Source.Class)
		}
		return ids[0]
	}
	if ids := back.live.mission.ids; len(ids) != len(party) || slices.Contains(ids, summoned(back)) {
		t.Errorf("the party of %d has the numbers %v after the LOAD, the summoned creature is %d", len(party), ids, summoned(back))
	}
	for _, potion := range []int32{0, 5} {
		var got [2][2][4]int32
		for i, f := range []*FrontEnd{f, back} {
			id := summoned(f)
			for slot := range 4 {
				if potion != 0 && !f.live.world.ChangeStat(id, slot, potion) {
					t.Fatalf("no change of statistic %d", slot)
				}
			}
			e, _ := f.live.world.Entity(id)
			got[i] = [2][4]int32{e.PotionStats, e.PotionHeadroom}
		}
		if got[0] != got[1] {
			t.Errorf("after potions of %d the creature has the gains and the room %v, after the LOAD %v", potion, got[0], got[1])
		}
	}
}

// A person brought into the mission for the hero's Player is no member of the
// party, whatever his row's name says, and a LOAD by the records does not make
// him one: not at once and not by the next step, which takes the heroes of the
// Roster. The members keep their numbers and their order.
func TestAPersonBroughtIntoTheMissionIsNoMemberAfterALoad(t *testing.T) {
	content := secondHiresContent()
	content.terrain, content.costs = true, true
	names := []string{"PC_Stranger", "NPC10_1"}
	for i, typ := range []int32{sim.HeroTypeID(false, false), 9} {
		p := humansParams(40, 0, 2)
		p[16], p[18], p[24] = typ, 0, []int32{7302, 10}[i]
		content.humans[259+i] = dbEntry{name: names[i], params: p}
	}
	f, app, screen, _ := secondBagFrontOf(t, nil, content)
	hireSecondHires(f)
	secondBagEnter(t, f, app, screen)
	w, m := f.live.world, f.live.mission
	hero, _ := w.Entity(m.ids[0])
	// beside is the row Beside of a file, and keys those of the persons' records.
	beside := func(raw []byte) (stated, keys []uint32) {
		doc, err := sav.DecodeDocumentData(raw)
		if err != nil {
			t.Fatal(err)
		}
		for i := range doc.Objects {
			r := &doc.Objects[i]
			if row, _ := savedStructureValue(r, "T0C"); r.Class == "Human" && (row == 259 || row == 260) {
				key, _ := savedStructureValue(r, "Identity")
				keys = append(keys, key)
			}
		}
		editMissionRows(t, raw, func(r *currentMissionRows) { stated = slices.Clone(r.Beside) })
		slices.Sort(stated)
		slices.Sort(keys)
		return stated, keys
	}
	if stated, keys := beside(savedMission(t, f)); len(stated) != 0 || len(keys) != 0 {
		t.Fatalf("a mission with its party alone names %#x beside it and has the records %#x", stated, keys)
	}
	var brought []sim.EntityID
	for _, name := range names {
		c, err := mapload.CheatCreature(name, false, f.Table, mapload.DifficultyNormal)
		if err != nil {
			t.Fatal(err)
		}
		c.Actor.Owner, c.Actor.ActorLoad.Source.HasOwner = hero.Owner, true
		id, err := w.ChatSummon(c.Actor, c.Pack, c.Worn, hero.X, hero.Y, c.Positions...)
		if err != nil {
			t.Fatal(err)
		}
		f.live.rememberCreatedActor(id, name)
		brought = append(brought, id)
	}
	f.live.tick()
	if len(m.ids) != 4 {
		t.Fatalf("the party in play has the numbers %v, want 4", m.ids)
	}
	raw := savedMission(t, f)
	if stated, keys := beside(raw); len(keys) != len(names) || !slices.Equal(stated, keys) {
		t.Errorf("the file names %#x beside the party, want the two persons %#x", stated, keys)
	}
	back := secondMissionLoadBytesOf(t, content, withoutEngineLeaf(t, raw)).live
	for range 2 {
		if got := back.mission; !slices.Equal(got.ids, m.ids) || !slices.EqualFunc(got.party, m.party, func(a, b mapload.PartyMember) bool { return a.ID == b.ID }) {
			t.Fatalf("the party after the LOAD has the numbers %v, want %v", got.ids, m.ids)
		}
		for i, id := range brought {
			if e, stands := back.world.Entity(id); !stands || e.Owner != hero.Owner || !e.Humanoid {
				t.Errorf("%s does not stand beside the party: %t, Player %d", names[i], stands, e.Owner)
			}
		}
		back.tick()
	}
}

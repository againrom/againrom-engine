package game

import (
	"encoding/binary"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func TestSecondMissionRecordsResumeCombatAndHires(t *testing.T) {
	c := secondGuardMission()
	c.humans[30] = identityTable().Humans.(dbCollection)[30]
	for i, typ := range []int32{15, 7} {
		p := mercenaryHumanRow(typ, 1, 0, 10)
		p[0], p[1], p[2], p[3], p[4], p[5] = 25, 20, 15, 10, 100, 0
		p[24] = 10010 + int32(10*i)
		c.humans[257+i] = dbEntry{name: []string{"Bowman", "Swordsman"}[i], params: p}
	}
	f, app, screen, _ := secondBagFrontOf(t, nil, c)
	f.Carried[1].DefinitionRow = 30
	bank := &f.Town.second.bank
	bank[768] = 70
	for i := range 2 {
		bank[512+i], bank[532+i] = 1, 1
	}
	state := hireState{bank: bank, table: f.Table}
	for _, tc := range []struct {
		name string
		row  uint16
		join bool
	}{
		{"", 257, true},
		{"", 15, false},
		{"", 258, false},
		{"Bowman", 257, true},
		{"Bowman", 15, true},
		{"Bowman", 258, false},
		{"Swordsman", 257, false},
	} {
		actor := sav.Character{Off: 10, Class: "Human", DisplayBacking: 1, Name: tc.name, DefRow: tc.row}
		m := missionHireRecords([]sav.Character{actor}, &bankHires, state)[actor.Off]
		if m.Hired() != tc.join || tc.join && (m.CampaignHireID() != 1 || m.DefinitionRow != 257) {
			t.Fatalf("name %q row %d: got hire %d row %d, want join %t", tc.name, tc.row, m.CampaignHireID(), m.DefinitionRow, tc.join)
		}
	}
	candidates := []sav.Character{
		{Off: 10, Class: "Human", DisplayBacking: 1, Name: "Bowman", DefRow: 15},
		{Off: 20, Class: "Human", DisplayBacking: 1, Name: "Bowman", DefRow: 257},
		{Off: 30, Class: "Human", DisplayBacking: 2, Name: "Bowman", DefRow: 258},
	}
	for _, m := range missionHireRecords(candidates, &bankHires, state) {
		if m.Hired() {
			t.Fatal("ambiguous or mismatched hire joined the party")
		}
	}
	secondBagEnter(t, f, app, screen)
	mw := f.live
	if len(mw.mission.ids) != 4 {
		t.Fatalf("entry party %v", mw.mission.ids)
	}
	knight := func(w *sim.World, id uint16) sim.Entity {
		t.Helper()
		for _, e := range w.EntityView() {
			if e.MapUnitID == id {
				return e
			}
		}
		t.Fatalf("missing knight %d", id)
		return sim.Entity{}
	}
	member := func(live *mapWorld, name string) sim.EntityID {
		t.Helper()
		for i, m := range live.mission.party {
			if m.ID == name {
				return live.mission.ids[i]
			}
		}
		t.Fatalf("missing member %q", name)
		return 0
	}
	hero, walker := member(mw, "hero"), member(mw, "npc:22")
	start, _ := mw.world.Entity(walker)
	goal := sim.CellPoint{X: start.X, Y: start.Y + 12}
	mw.pending = append(mw.pending, sim.MoveTo(walker, goal), sim.Attack(hero, knight(mw.world, 7).ID))
	moving := func() bool {
		a, _ := mw.world.Entity(hero)
		b, _ := mw.world.Entity(walker)
		k := knight(mw.world, 7)
		return a.Pursuit.Held && b.HasTarget && b.Transit > 1 && !k.Turning() && k.Transit == 0 && !mw.world.ActorMotionActive(k.ID)
	}
	tickUntil(mw, 160, moving)
	if !moving() {
		t.Fatal("no simultaneous pursuit and walk")
	}
	arm := func(w *sim.World) {
		t.Helper()
		a, b := knight(w, 7), knight(w, 8)
		if err := w.ImportOriginalActorActions([]sim.OriginalActorAction{{
			Entity: a.ID, Target: b.ID, HasTarget: true, Phase: sim.AttackCharging, Countdown: 1,
			Struck: b.ID, HasStruck: true, Credit: b.ID, HasCredit: true, CreditSpell: a.KillCreditSpell,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	arm(mw.world)
	if err := mw.world.ImportOriginalActorActions([]sim.OriginalActorAction{{Entity: member(mw, "hire:1"), CastWait: 16}}); err != nil {
		t.Fatal(err)
	}
	raw := secondPageSave(t, f, app)
	direct := secondMissionLoadBytesOf(t, c, withoutEngineDocument(t, raw)).live
	if direct == nil || len(direct.mission.ids) != 4 || len(direct.mission.party) != 4 {
		t.Fatal("the unedited records lost the party")
	}
	pairs := map[sim.EntityID]sim.EntityID{}
	for i, m := range mw.mission.party {
		if direct.mission.party[i].ID != m.ID {
			t.Fatalf("party slot %d got %q want %q", i, direct.mission.party[i].ID, m.ID)
		}
		pairs[member(mw, m.ID)] = member(direct, m.ID)
	}
	for _, id := range []uint16{7, 8} {
		pairs[knight(mw.world, id).ID] = knight(direct.world, id).ID
	}
	if len(pairs) != 6 {
		t.Fatal("incomplete actor pairing")
	}
	for _, name := range []string{"hire:1", "hire:2"} {
		want, _ := mw.world.Entity(member(mw, name))
		got, _ := direct.world.Entity(member(direct, name))
		if got.ActorState != want.ActorState || got.CastWait != want.CastWait {
			t.Fatalf("%s state/wait %d/%d want %d/%d", name, got.ActorState, got.CastWait, want.ActorState, want.CastWait)
		}
	}
	striker := knight(direct.world, 7)
	if !striker.HasAttackTarget || striker.AttackTarget != knight(direct.world, 8).ID ||
		striker.AttackPhase != sim.AttackCharging || striker.AttackCountdown != 1 {
		t.Fatalf("the unedited records lost the blow %+v", striker)
	}
	// Both arms start with the same archive coordinates and command block.
	// One gets a charge and credit directly, the other only through the file.
	load := func(charge bool) *FrontEnd {
		t.Helper()
		bare := editSecondRecordsOnly(t, raw, func(doc *sav.DocumentData) {
			for i := range doc.World.Cells {
				cell := &doc.World.Cells[i]
				if cell.GroundActor != 0 && cell.Building == 0 {
					if cell.Cost == 0 || cell.Static&0x20 != 0 {
						t.Fatalf("cell %04x base cost %d static %02x", cell.Cell, cell.Cost, cell.Static)
					}
					cell.Cost, cell.Static = 0, 0
				}
			}
			for i := range doc.Objects {
				actor := &doc.Objects[i]
				word, _ := savedStructureValue(actor, "U148")
				if actor.Class == "Human" && (uint16(word) == 1 || uint16(word) == 2) {
					row, _ := savedStructureValue(actor, "T0C")
					if row != 256+uint32(uint16(word)) {
						t.Fatalf("hire %d row %d", uint16(word), row)
					}
					typ, _ := savedStructureValue(actor, "T0E")
					mustSetValue(actor, "T0C", typ)
				}
			}
			r := secondKnightRecord(t, doc, 7)
			command := secondCommandBlock(r)
			mustSetValue(r, "U138", 17)
			mustSetValue(r, "UA2", 37)
			mustSetValue(r, "UA3", 19)
			sav.PutOrderWithdrawalThresholds(command, 3, 5)
			if !charge {
				binary.LittleEndian.PutUint32(secondRecordRaw(r, "U58"), 7)
				mustSetValue(r, "U6C", 2)
				mustSetValue(r, "U40", 0)
			}
		})
		loaded := secondMissionLoadBytesOf(t, c, bare)
		if loaded.live == nil || len(loaded.live.mission.ids) != 4 {
			t.Fatal("the four members did not return")
		}
		for _, id := range []int{1, 2} {
			found := false
			for _, m := range loaded.live.mission.party {
				found = found || m.CampaignHireID() == id && int(m.DefinitionRow) == 256+id
			}
			if !found {
				t.Fatalf("hire %d absent", id)
			}
		}
		_, cells, _, _ := loaded.live.world.SavedActorMotions()
		for _, cell := range cells {
			if cell.Ground.Key != 0 && cell.Payload[0] == 0 {
				t.Fatalf("cell %04x has no restored cost", cell.Cell)
			}
		}
		return loaded
	}
	control, cold := load(false).live.world, load(true).live.world
	a, b := knight(control, 7), knight(control, 8)
	if a.AttackPhase != sim.AttackRelaxing || a.AttackCountdown != 2 || a.HasKillCredit {
		t.Fatalf("recovery %v wait %d credit %t", a.AttackPhase, a.AttackCountdown, a.HasKillCredit)
	}
	arm(control)
	e := knight(cold, 7)
	if !e.HasAttackTarget || e.AttackTarget != b.ID || e.AttackPhase != sim.AttackCharging || e.AttackCountdown != 1 ||
		!e.HasKillCredit || e.KillCreditSource != b.ID || !e.ActionClock.Known || e.ActionClock.End != 17 ||
		e.HealthHundredths != 37 || e.ManaHundredths != 19 || e.Withdraw != 3 || e.Wimpy != 5 {
		t.Fatalf("knight after LOAD %+v", e)
	}
	chaserID, walkerID := pairs[hero], pairs[walker]
	chasing, _ := direct.world.Entity(chaserID)
	walking, _ := direct.world.Entity(walkerID)
	if !chasing.Pursuit.Held || chasing.Pursuit.Victim != striker.ID || !walking.HasTarget ||
		walking.TargetX != goal.X || walking.TargetY != goal.Y || !slices.Equal(direct.world.Route(walkerID), mw.world.Route(walker)) {
		t.Fatalf("pursuit %+v walk %d/%d route %v", chasing.Pursuit, walking.TargetX, walking.TargetY, direct.world.Route(walkerID))
	}
	cold.SetRandom(control.RandomMode(), control.RandomState())
	direct.world.SetRandom(mw.world.RandomMode(), mw.world.RandomState())
	for range 640 {
		sim.Step(mw.world, nil)
		sim.Step(direct.world, nil)
		sim.Step(control, nil)
		sim.Step(cold, nil)
	}
	matches := func(want, got sim.EntityID) bool {
		id, found := pairs[want]
		return found && id == got
	}
	for id, loaded := range pairs {
		before, present := mw.world.Entity(id)
		after, found := direct.world.Entity(loaded)
		if !present || !found {
			t.Fatalf("missing actor %d after 640 ticks", id)
		}
		if before.X != after.X || before.Y != after.Y || before.HP != after.HP || before.Mana != after.Mana ||
			before.HealthHundredths != after.HealthHundredths || before.ManaHundredths != after.ManaHundredths ||
			before.HasAttackTarget != after.HasAttackTarget || before.HasAttackTarget && (before.AttackTargetKind != after.AttackTargetKind || !matches(before.AttackTarget, after.AttackTarget)) ||
			before.HasTarget != after.HasTarget || before.HasTarget && (before.TargetX != after.TargetX || before.TargetY != after.TargetY) ||
			before.Pursuit.Held != after.Pursuit.Held || before.Pursuit.Held && !matches(before.Pursuit.Victim, after.Pursuit.Victim) ||
			before.AttackPhase != after.AttackPhase || before.Stall != after.Stall {
			t.Errorf("actor %d after 640 ticks: uninterrupted %+v records %+v", before.ID, before, after)
		}
	}
	if got, want := cold.Hash(), control.Hash(); got != want {
		t.Fatalf("world after 640 ticks %x, want %x", got, want)
	}
}

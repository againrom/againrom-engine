package game

import (
	"bytes"
	"encoding/binary"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/savedclass"
	"againrom/pkg/sim"
)

// castOrderFront opens the fixture mission with a mage (1) who knows Heal (6)
// and an area row (3), and a wounded ally (2) two cells east.
func castOrderFront(t *testing.T) *FrontEnd {
	t.Helper()
	f := currentPoolFixtureFront(t, 91, 92)
	if err := f.App("cast order flag").OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	spells := make(dbCollection, 7)
	for i := 1; i < len(spells); i++ {
		spells[i] = dbEntry{name: "synthetic spell", params: make([]int32, 19)}
	}
	heal, area := spells[6].params, spells[3].params
	heal[1], heal[2], heal[4], heal[6], heal[8], heal[16], heal[17] = 5, 1, 1, 8, 1, 10, 20
	area[1], area[2], area[6], area[8], area[9], area[11], area[16], area[17] = 5, 1, 8, 4, 2, 15, 4, 4
	f.Table.Spells = spells
	rules := mapload.SpellRules(f.Table)
	actors := []sim.Entity{
		{ID: 1, X: 10, Y: 10, HP: 100, MaxHP: 100, Mind: 60, Mana: 900, MaxMana: 900,
			KnownSpells: 1<<6 | 1<<3, ScanRange: 19, AttackCharge: 4, AttackRelax: 2},
		{ID: 2, X: 12, Y: 10, HP: 40, MaxHP: 100},
	}
	for i := range actors {
		actors[i].Owner, actors[i].TokenSize, actors[i].TypeID, actors[i].Speed = 1, 1, 1, 10
		actors[i].HealthRegenPeriod, actors[i].ManaRegenPeriod, actors[i].Capacity = 1, 1, data.UnitCapacity()
	}
	w, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, insertFixtureRuntimeIDs(w))
	return f
}

func castOrderHP(w *sim.World, id sim.EntityID) int32 {
	for _, e := range w.Entities() {
		if e.ID == id {
			return e.HP
		}
	}
	return 0
}

func TestCurrentSAVFireBallAimedAtMovingUnit(t *testing.T) {
	f := castOrderFront(t)
	const fireBall = 2
	p := f.Table.Spells.(dbCollection)[fireBall].params
	p[1], p[2], p[5], p[6], p[7] = 5, 1, 2, 20, 16
	p[8], p[9], p[16], p[17] = 3, 1, 5, 5
	actors := f.live.world.Entities()
	actors[0].KnownSpells, actors[0].Mana, actors[0].ManaRegenPeriod = 1<<fireBall, 5, 0
	actors[1].HP = actors[1].MaxHP
	live, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, insertFixtureRuntimeIDs(live))
	stepUntilOrderRead(live, 1, sim.Cast(1, 2, fireBall))
	sim.Step(live, []sim.Command{sim.MoveTo(2, sim.CellPoint{X: 27, Y: 10})})
	for step := 0; step < 64 && live.PendingSpellDeliveries() == 0; step++ {
		sim.Step(live, nil)
	}
	sim.Step(live, nil)
	rows := live.NativeSpellDeliverySaveStates()
	if len(rows) != 1 || rows[0].Area.Spell != fireBall || rows[0].Released || rows[0].Remaining == 0 {
		t.Fatal("expected one Fire Ball in flight", rows)
	}
	aimX, aimY := int32(byte(rows[0].Area.Key)), int32(rows[0].Area.Key>>8)
	raw, _, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw).live.world
	for range int(rows[0].Remaining) + 1 {
		sim.Step(live, nil)
		sim.Step(cold, nil)
	}
	for _, w := range []*sim.World{live, cold} {
		target, ok := w.Entity(2)
		if !ok || target.X <= aimX+1 || target.HP != actors[1].HP {
			t.Fatalf("target did not escape the blast at (%d,%d): position (%d,%d), HP %d", aimX, aimY, target.X, target.Y, target.HP)
		}
		bursts := 0
		for _, p := range w.SavedProjectiles().Items {
			if p.Picture == 13 {
				bursts++
				if p.X != aimX*256+128 || p.Y != aimY*256+128 {
					t.Fatalf("burst at (%d,%d), want centre of (%d,%d)", p.X, p.Y, aimX, aimY)
				}
			}
		}
		if bursts != 1 {
			t.Fatalf("got %d Fire Ball bursts, want one", bursts)
		}
	}
	if live.Hash() != cold.Hash() {
		t.Fatalf("post-impact World.Hash live=%016x loaded=%016x", live.Hash(), cold.Hash())
	}
	t.Logf("SAV bytes=%d, impact=(%d,%d), post-impact hashes %016x / %016x", len(raw), aimX, aimY, live.Hash(), cold.Hash())
}

// A victim saved between cells keeps its sub-cell position: SAVE writes it
// from the step it pays, a cold LOAD restores that step, and both run on alike.
func TestASaveCarriesAWalkingVictimsSubCellPosition(t *testing.T) {
	f := castOrderFront(t)
	live := f.live.world
	sim.Step(live, []sim.Command{sim.MoveTo(2, sim.CellPoint{X: 27, Y: 10})})
	sim.Step(live, []sim.Command{sim.Attack(1, 2)})
	var v sim.Entity
	for step := 0; ; step++ {
		v, _ = live.Entity(2)
		if v.Stride.Present && v.Stride.StepY == 0 && v.Transit > 0 && v.Transit < v.TransitTotal-1 {
			break
		}
		if step == 64 {
			t.Fatalf("the victim never stood between cells: %+v", v)
		}
		sim.Step(live, nil)
	}
	// An east step adds its stride to the start centre once per paid tick.
	fineX := v.Stride.FromX*256 + 0x80 + int32(v.TransitTotal-v.Transit)*int32(v.Stride.StepX)
	if fineX&255 == 0x80 || fineX>>8 != v.X {
		t.Fatalf("the fixture's victim stands at fine x %#x in cell %d", fineX, v.X)
	}
	raw, doc, actions := saveCurrentEffect(t, f)
	record := castOrderRecord(t, doc, actions, 2)
	block, err := savedMotionRaw(&record, "Block12", 12)
	if err != nil {
		t.Fatal(err)
	}
	if block[0] != byte(v.X) || block[1] != byte(v.Y) || block[4] != byte(fineX) || block[5] != 0x80 {
		t.Fatalf("SAV Position %x, want cell (%d,%d) and sub-cell (%#x,0x80)", block[:6], v.X, v.Y, byte(fineX))
	}
	cold := openCurrentEffectSave(t, f, raw).live.world
	if cold.Hash() != live.Hash() {
		t.Fatalf("cold LOAD World.Hash %016x, saved world %016x", cold.Hash(), live.Hash())
	}
	if got, _ := cold.Entity(2); got.Stride != v.Stride || got.Transit != v.Transit || got.TransitTotal != v.TransitTotal {
		t.Fatalf("loaded victim step %+v %d/%d, want %+v %d/%d", got.Stride, got.Transit, got.TransitTotal, v.Stride, v.Transit, v.TransitTotal)
	}
	for tick := 1; tick <= 24; tick++ {
		sim.Step(live, nil)
		sim.Step(cold, nil)
		if cold.Hash() != live.Hash() {
			t.Fatalf("the loaded pursuit diverged at tick %d", tick)
		}
	}
}

// An effect laid in the walk that has not run yet is a PointEffect with its
// first run ahead (SAV-1989). A SAVE and a LOAD keep it, and both worlds run
// it in the same next step.
func TestASaveCarriesALaidEffectThatHasNotRun(t *testing.T) {
	const haste = 5
	f := castOrderFront(t)
	rows := f.Table.Spells.(dbCollection)
	p := rows[haste].params
	p[1], p[2], p[4], p[5], p[6], p[8], p[14], p[18] = 1, 1, 1, 1, 8, 1, 10, 1
	rows[haste].strings = []string{"speed=8:duration 0"}
	actors := f.live.world.Entities()
	actors[0].KnownSpells = 1 << haste
	live, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, insertFixtureRuntimeIDs(live))
	w := f.live.world
	sim.Step(w, []sim.Command{sim.Cast(1, 2, haste)})
	for step := 0; step < 64 && w.PendingSpellDeliveries() == 0; step++ {
		sim.Step(w, nil)
	}
	speed := func(w *sim.World) int32 {
		e, _ := w.Entity(2)
		return e.Speed
	}
	plain := speed(w)
	if w.PendingSpellDeliveries() != 1 || actors[1].Speed != plain {
		t.Fatalf("%d effects wait, speed %d: want one and %d", w.PendingSpellDeliveries(), plain, actors[1].Speed)
	}
	raw, doc, _ := saveCurrentEffect(t, f)
	laid := 0
	for _, r := range doc.Objects {
		if r.Class == savedclass.PointEffectName {
			laid++
		}
	}
	if laid != 1 {
		t.Fatalf("the SAVE holds %d laid effects, want 1", laid)
	}
	cold := openCurrentEffectSave(t, f, raw)
	assertCurrentWorldEqual(t, w, cold.live.world, "laid effect cold LOAD")
	sim.Step(w, nil)
	sim.Step(cold.live.world, nil)
	if speed(w) <= plain || speed(cold.live.world) != speed(w) || w.Hash() != cold.live.world.Hash() {
		t.Fatalf("speed after the next step = %d live, %d loaded", speed(w), speed(cold.live.world))
	}
}

func castOrderRecord(t *testing.T, doc sav.DocumentData, a *currentActionData, id sim.EntityID) sav.DocumentRecordData {
	t.Helper()
	for _, b := range a.Bindings {
		if !b.Structure && !b.Missing && b.ID == id && b.Object != 0 && int(b.Object) <= len(doc.Objects) {
			return doc.Objects[b.Object-1]
		}
	}
	t.Fatalf("actor %d has no SAV object", id)
	return sav.DocumentRecordData{}
}

// A SAV written while a book cast charges restores that cast in the original:
// progress 2 selects action 0xd or 0xe from order byte +0x5c (AI-RETREAT-272),
// 1 at a unit and 0 at a cell. Cold LOAD then lands it unchanged.
func TestCurrentCastOrderCarriesItsUnitCastFlag(t *testing.T) {
	for _, tc := range []struct {
		name          string
		cast          sim.Command
		action        uint32
		pending, flag byte
		landed        func(hpBefore int32, after *sim.World) bool
	}{
		// Heal's smallest roll is 10; regeneration never adds that in one tick.
		{"unit", sim.Cast(1, 2, 6), 0xd, 8, 1, func(hpBefore int32, after *sim.World) bool {
			return hpBefore+10 <= castOrderHP(after, 2)
		}},
		{"cell", sim.CastAt(1, 3, sim.CellPoint{X: 14, Y: 10}), 0xe, 9, 0, func(_ int32, after *sim.World) bool {
			return len(after.CellEffects()) != 0
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := castOrderFront(t)
			w := f.live.world
			sim.Step(w, []sim.Command{tc.cast})
			for tick := 0; tick < 16 && (len(w.Actions().Books) != 1 || w.Actions().Books[0].Phase != 1); tick++ {
				sim.Step(w, nil)
			}
			if books := w.Actions().Books; len(books) != 1 || books[0].Phase != 1 || books[0].Remaining == 0 {
				t.Fatalf("player cast did not reach its charge: %+v", books)
			}
			raw, doc, a := saveCurrentEffect(t, f)
			r := castOrderRecord(t, doc, a, 1)
			spells, _ := savedObjectRefs(&r, "Spells")
			spell := uint16(6)
			if tc.flag == 0 {
				spell = 3
			}
			if spell == 0 || int(spell) > len(spells) || spells[spell-1] == 0 {
				t.Fatal("current cast lacks exact sparse-book Spell node")
			}
			if got := savedRecordValueForTest(t, r, "U44"); got != 0 {
				t.Fatalf("U44=%#x while the cast charges, want 0", got)
			}
			order := savedRecordRawForTest(t, r, "U158")
			target := uint32(0)
			if tc.flag == 1 {
				target = savedRecordValueForTest(t, castOrderRecord(t, doc, a, 2), "Identity")
			}
			if got := binary.LittleEndian.Uint32(savedRecordRawForTest(t, r, "U54")); got != tc.action || order[8] != tc.pending || order[9] != 2 ||
				binary.LittleEndian.Uint32(order[0x28:]) != target {
				t.Fatalf("cast wire action %#x order %#x/%d target %#x", got, order[8], order[9], binary.LittleEndian.Uint32(order[0x28:]))
			}
			if order[0x5c] != tc.flag {
				t.Fatalf("order +0x5c = %d, want %d: the original restores the wrong cast action", order[0x5c], tc.flag)
			}
			// A mission that ends here leaves the same Order in the town (SAV-1990).
			kept := keptMotions(w, nil).kept[1]
			for at := range order[:144] {
				if key := at >= 0x28 && at < 0x2c || at >= orderSpellAt && at < orderSpellAt+4; !key && kept.Order[at] != order[at] {
					t.Fatalf("kept order +%#x = %#x, a mission SAVE writes %#x", at, kept.Order[at], order[at])
				}
			}
			if uint32(kept.Timer) != savedRecordValueForTest(t, r, "U6C") || uint16(kept.OrderSpell) != spell {
				t.Fatalf("kept countdown %d and Spell slot %d", kept.Timer, kept.OrderSpell)
			}
			cold := openCurrentEffectSave(t, f, raw)
			assertCurrentWorldEqual(t, w, cold.live.world, "mid-cast cold LOAD")
			_, second, b := saveCurrentEffect(t, cold)
			if again := savedRecordRawForTest(t, castOrderRecord(t, second, b, 1), "U158"); !bytes.Equal(again, order) {
				t.Fatal("second SAVE changed the cast order block")
			}
			for tick := 0; ; tick++ {
				if tick == 64 {
					t.Fatal("cast did not land within 64 ticks")
				}
				before, coldBefore := castOrderHP(w, 2), castOrderHP(cold.live.world, 2)
				sim.Step(w, nil)
				sim.Step(cold.live.world, nil)
				if w.Hash() != cold.live.world.Hash() {
					t.Fatalf("cold continuation diverged at tick %d", tick)
				}
				if landed := tc.landed(before, w); landed || tc.landed(coldBefore, cold.live.world) {
					if !landed || !tc.landed(coldBefore, cold.live.world) {
						t.Fatalf("cast landed out of step at tick %d", tick)
					}
					break
				}
			}
		})
	}
}

func TestCompletedBookAdmissionKeepsTheSelectionOfAKeylessSpellRecord(t *testing.T) {
	f := castOrderFront(t)
	initial, _, _ := saveCurrentEffect(t, f)
	f = openCurrentEffectSave(t, f, initial)
	w := f.live.world
	sim.Step(w, []sim.Command{sim.Cast(1, 2, 6)})
	for tick := 0; len(w.Actions().Books) != 0 || w.Entities()[0].PendingOrder.Kind != sim.PendingNone; tick++ {
		if tick == 96 {
			t.Fatal("cast did not complete")
		}
		sim.Step(w, nil)
	}
	_, doc, actions := saveCurrentEffect(t, f)
	// The slot's Spell record is new this session and has no key yet.
	r := castOrderRecord(t, doc, actions, 1)
	spells, _ := savedObjectRefs(&r, "Spells")
	savedObjectSetValue(&doc.Objects[spells[5]-1], "This", 0)
	for _, finalize := range []bool{false, true} {
		keyed, err := sav.CompleteDocumentKeys(doc)
		if err != nil {
			t.Fatal(err)
		}
		if finalize {
			if err := finalizeCurrentBookSelection(&keyed); err != nil {
				t.Fatal(err)
			}
		}
		saved := castOrderRecord(t, keyed, actions, 1)
		want := savedRecordValueForTest(t, keyed.Objects[spells[5]-1], "This")
		if got := savedRecordValueForTest(t, saved, "U44"); want == 0 || finalize != (got == want) {
			t.Fatalf("finalize %v: U44=%#x, slot 6 key %#x", finalize, got, want)
		}
		raw, err := sav.EncodeDocumentData(keyed)
		if err != nil {
			t.Fatal(err)
		}
		cold := openCurrentEffectSave(t, f, raw)
		// The actions leaf alone states the selection of the first game.
		assertCurrentWorldEqual(t, w, cold.live.world, "completed key selection cold LOAD")
	}
}

// setHandOver is doc with the key of book slot spell in U44 of actor 1.
func setHandOver(t *testing.T, doc sav.DocumentData, a *currentActionData, spell uint16) []byte {
	t.Helper()
	doc, err := sav.CloneDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range a.Bindings {
		if b.ID == 1 && !b.Structure && !b.Missing {
			r := &doc.Objects[b.Object-1]
			key := bookSpellKey(&doc, r, spell)
			if key == 0 {
				t.Fatalf("book slot %d has no key", spell)
			}
			savedObjectSetValue(r, "U44", key)
		}
	}
	raw, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Each SAVE of a book cast writes 0 in U44; the leaf has the Spell (SAV-1545).
// An older save opens the same. What a refused order left stays until a cast.
func TestABookCastLeavesTheHandOverSpellEmptyInEverySave(t *testing.T) {
	handOver := func(t *testing.T, f *FrontEnd) ([]byte, sav.DocumentData, *currentActionData, uint16) {
		t.Helper()
		raw, doc, a := saveCurrentEffect(t, f)
		r := castOrderRecord(t, doc, a, 1)
		key := savedRecordValueForTest(t, r, "U44")
		slot := savedSpellSlot(&doc, &r, key)
		if key != 0 && slot == 0 {
			t.Fatalf("U44=%#x names no Spell of the book", key)
		}
		return raw, doc, a, slot
	}
	for _, cell := range []bool{false, true} {
		f, spell := castEntryFront(t, cell), uint16(6)
		if cell {
			spell = 3
		}
		raw, _, _, _ := handOver(t, f)
		f = openCurrentEffectSave(t, f, raw)
		w := f.live.world
		moments := map[uint8]string{sim.BookPhaseApproach: "walk", 1: "wind-up"}
		seen := map[string]bool{}
		for tick := 0; !seen["idle"]; tick++ {
			if tick == 2000 {
				t.Fatalf("cell %v: the cast showed only %v", cell, seen)
			}
			at := ""
			if books := w.Actions().Books; len(books) != 0 {
				at = moments[books[0].Phase]
			} else if e := w.Entities()[0]; seen["wind-up"] && e.CastWait != 0 {
				at = "recovery"
			} else if seen["recovery"] && e.PendingOrder.Kind == sim.PendingNone {
				at = "idle"
			}
			if at != "" && !seen[at] {
				seen[at] = true
				raw, doc, a, slot := handOver(t, f)
				if admitted := w.Entities()[0].AdmittedBookSpell; slot != 0 || at != "walk" && admitted != spell {
					t.Fatalf("cell %v, %s: U44 names slot %d with Spell %d admitted, want 0 and %d", cell, at, slot, admitted, spell)
				}
				// With no cell planes the LOAD refuses a cloud here.
				if len(w.CellEffects()) == 0 {
					assertCurrentWorldEqual(t, w, openCurrentEffectSave(t, f, raw).live.world, at+" cold LOAD")
					older := openCurrentEffectSave(t, f, setHandOver(t, doc, a, spell))
					assertCurrentWorldEqual(t, w, older.live.world, at+" LOAD of an older save")
					if _, _, _, slot := handOver(t, older); slot != 0 {
						t.Fatalf("cell %v, %s: an older save keeps slot %d in U44", cell, at, slot)
					}
				}
			}
			sim.Step(w, nil)
		}
		if !seen["walk"] || !seen["wind-up"] {
			t.Fatalf("cell %v: the cast showed only %v", cell, seen)
		}
	}

	f := castOrderFront(t)
	_, doc, a, _ := handOver(t, f)
	f = openCurrentEffectSave(t, f, setHandOver(t, doc, a, 6))
	for cycle := range 2 {
		raw, _, _, slot := handOver(t, f)
		if admitted := f.live.world.Entities()[0].AdmittedBookSpell; slot != 6 || admitted != 0 {
			t.Fatalf("SAVE %d: a left Spell 6 became slot %d, Spell %d admitted", cycle, slot, admitted)
		}
		f = openCurrentEffectSave(t, f, raw)
	}
	stepUntilCastBegins(f.live.world, 1, sim.CastAt(1, 3, sim.CellPoint{X: 14, Y: 10}))
	if _, _, _, slot := handOver(t, f); slot != 0 {
		t.Fatalf("a cast order left slot %d in U44", slot)
	}
}

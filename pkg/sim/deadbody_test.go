package sim

import (
	"bytes"
	"hash/fnv"
	"reflect"
	"slices"
	"testing"
)

func deadBodyWorld(t *testing.T, stocked bool) *World {
	t.Helper()
	unplaced, placed := spEnt(3, 4, 4), spEnt(4, 6, 6)
	placed.MapUnitID = 24
	for _, e := range []*Entity{&unplaced, &placed} {
		e.HP, e.Decay = decayGoneHP-1, decayLast
	}
	var stock []Stock
	if stocked {
		stock = []Stock{
			{ID: 3, Items: []uint16{0x1234, 0x1235}, Equipped: [EquipSlots]uint16{0x2345, 0, 0, 0x2346}},
			{ID: 4, Equipped: [EquipSlots]uint16{0x2347}},
		}
	}
	w, err := NewStockedWorld(9, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{unplaced, placed, spEnt(8, 1, 1)}, nil, Relations{}, nil, stock)
	if err != nil {
		t.Fatal(err)
	}
	toLadderSubTick(w)
	return w
}

// A departed actor's worn and carried items survive its removal, a cold LOAD
// of the byte form and stay out of the digest of play.
func TestDeadBodyKeepsDepartedContents(t *testing.T) {
	w := deadBodyWorld(t, true)
	// A thing in a place a mod adds stays in its place, not in the bag.
	if !w.SetPositions(3, []Position{{Key: "gambeson", Slot: 15, Item: PlainItem(0x2348)}}) {
		t.Fatal("fixture refused an added place")
	}
	Step(w, nil)
	if _, held := w.Entity(3); held || len(w.CurrentTerminalActors()) != 2 {
		t.Fatal("fixture did not remove both bodies")
	}
	got := w.DeadBodies()
	if len(got) != 2 || got[0].ID != 3 || got[1].ID != 4 {
		t.Fatalf("dead bodies %+v", got)
	}
	unplaced, placed := got[0], got[1]
	if unplaced.Worn[0].Code != 0x2345 || unplaced.Worn[3].Code != 0x2346 || len(unplaced.Carried) != 2 ||
		unplaced.Carried[0].Code != 0x1234 || unplaced.Carried[1].Code != 0x1235 {
		t.Fatalf("unplaced contents %+v", unplaced)
	}
	if unplaced.Body == nil || unplaced.Body.ID != 3 || unplaced.Body.MapUnitID != 0 {
		t.Fatal("unplaced departed actor lost its body")
	}
	if placed.Worn[0].Code != 0x2347 || placed.Body == nil || placed.Body.MapUnitID != 24 || len(placed.Carried) != 0 {
		t.Fatalf("placed contents %+v", placed)
	}
	if len(unplaced.Positions) != 1 || unplaced.Positions[0].Item.Code != 0x2348 || len(w.Positions(3)) != 0 {
		t.Fatalf("added places of the body %+v", unplaced.Positions)
	}
	got[0].Carried[0].Code, got[0].Positions[0].Item.Code = 1, 1
	if w.DeadBodies()[0].Carried[0].Code != 0x1234 || w.DeadBodies()[0].Positions[0].Item.Code != 0x2348 {
		t.Fatal("getter aliases retained contents")
	}
	bare := *w
	bare.deadBodies = nil
	plain, err := bare.MarshalBinary()
	if err != nil || bare.Hash() != fnvOf(plain) {
		t.Fatalf("a World without dead bodies changed its digest: %x", bare.Hash())
	}
	form, err := w.MarshalBinary()
	if err != nil || w.Hash() != fnvOf(form) || w.Hash() == bare.Hash() {
		t.Fatalf("dead bodies left the digest: %x / %x", bare.Hash(), w.Hash())
	}
	if form[0] != deadBodyFormVersion || !bytes.Equal(form[len(form)-4:], []byte("PBC1")) || !bytes.HasPrefix(form[1:], plain[1:]) {
		t.Fatal("dead bodies are not the outermost form")
	}
	var cold World
	if err := cold.UnmarshalBinary(form); err != nil || cold.Hash() != w.Hash() || !reflect.DeepEqual(cold.DeadBodies(), w.DeadBodies()) {
		t.Fatal("cold LOAD lost dead bodies", err)
	}
	again, err := cold.MarshalBinary()
	if err != nil || !bytes.Equal(again, form) {
		t.Fatal("cold form is not canonical", err)
	}
	// A dead record of twelve places gives the body back without the added
	// place; the LOAD puts it there from the mod mark.
	kept := w.DeadBodies()[0].Positions
	if err := cold.RestoreBodyPositions(3, nil); err != nil || len(cold.DeadBodies()[0].Positions) != 0 || cold.Hash() == w.Hash() {
		t.Fatal("the added place did not leave the body", err)
	}
	if err := cold.RestoreBodyPositions(3, kept); err != nil || cold.Hash() != w.Hash() {
		t.Fatal("the added place did not return to the body", err)
	}
	Step(&cold, nil)
	Step(w, nil)
	if cold.Hash() != w.Hash() || len(cold.DeadBodies()) != 2 {
		t.Fatal("dead bodies changed play after LOAD")
	}
}

func TestDeadBodyRestoreBoundaries(t *testing.T) {
	w := deadBodyWorld(t, true)
	Step(w, nil)
	rows := w.DeadBodies()
	before, _ := w.MarshalBinary()
	stray := rows[1].Clone()
	stray.ID = 8
	if err := w.RestoreDeadBodies([]DeadBody{stray}); err == nil {
		t.Fatal("live entity admitted as a dead body")
	}
	stray.ID = 40
	if err := w.RestoreDeadBodies([]DeadBody{stray}); err == nil {
		t.Fatal("dead body without a terminal row admitted")
	}
	other := rows[1].Clone()
	other.Body.ID = 3
	if err := w.RestoreDeadBodies([]DeadBody{other}); err == nil {
		t.Fatal("body of another actor admitted")
	}
	if after, _ := w.MarshalBinary(); !bytes.Equal(before, after) {
		t.Fatal("refused restore changed the World")
	}
	replaced := rows[1].Clone()
	replaced.Worn[0].ObjectID = 77
	replaced.Worn[2] = ItemInstance{Code: 0x2348}
	if err := w.RestoreDeadBodies([]DeadBody{replaced}); err != nil {
		t.Fatal(err)
	}
	got := w.DeadBodies()
	if len(got) != 2 || got[1].Worn[0].ObjectID != 0 || got[1].Worn[2].Code != 0x2348 || got[0].Worn[0].Code != 0x2345 {
		t.Fatalf("restore did not replace exactly one row: %+v", got)
	}
	if err := w.RestoreDeadBodies([]DeadBody{{ID: 4}}); err != nil || len(w.DeadBodies()) != 1 || w.DeadBodies()[0].ID != 3 {
		t.Fatal("a row without items did not remove exactly its own row", err)
	}
}

func TestDeadBodyFollowsActorIdentity(t *testing.T) {
	w := deadBodyWorld(t, true)
	Step(w, nil)
	ids := map[EntityID]EntityID{}
	for _, id := range w.ActorIdentityReferences() {
		ids[id] = id + 100
	}
	if err := w.RestoreActorIdentities(ids, nil); err != nil {
		t.Fatal(err)
	}
	got := w.DeadBodies()
	if len(got) != 2 || got[0].ID != 103 || got[0].Body == nil || got[0].Body.ID != 103 || got[1].ID != 104 {
		t.Fatalf("dead bodies kept old identities: %+v", got)
	}
	if _, err := w.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
}

// A script gives an item to a body that left the field, finds it and takes it
// back; the item before it and the worn ones stay.
func TestScriptReachesTheBagOfADepartedBody(t *testing.T) {
	const code = 0x1236
	w := deadBodyWorld(t, true)
	Step(w, nil)
	before := w.DeadBodies()[0]
	run := func(op int32) {
		w.runInstant(ScriptInstant{Op: op, HasUnit: true, Unit: 3, HasItem: true, Item: code})
	}
	run(ScriptInstantAddItem)
	run(ScriptInstantAddItem)
	if got := w.DeadBodies()[0].Carried; len(got) != 3 || got[2].Code != code || got[2].Count != 2 || !w.scriptUnitHolds(3, code) {
		t.Fatalf("bag after two gifts %+v", got)
	}
	if _, err := w.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
	run(ScriptInstantTakeItem)
	run(ScriptInstantTakeItem)
	run(ScriptInstantTakeItem)
	if got := w.DeadBodies()[0]; w.scriptUnitHolds(3, code) || !reflect.DeepEqual(got.Carried, before.Carried) || !reflect.DeepEqual(got.Worn, before.Worn) {
		t.Fatalf("body after the takes %+v, want %+v", got, before)
	}

	// Actions 11 and 28 move goods between the body and a unit, and action 20
	// drops the bag on the body's cell.
	const unit = EntityID(8)
	move := func(op int32, from, to EntityID) {
		w.runInstant(ScriptInstant{Op: op, HasUnit: true, Unit: from, HasUnit2: true, Unit2: to, HasItem: true, Item: 0x1234})
	}
	codes := func(c []ItemStack) (out []uint16) {
		for _, st := range c {
			out = append(out, st.Code)
		}
		return out
	}
	want := func(step string, body, held, sack []uint16) {
		t.Helper()
		stacks, _ := w.CarriedStacks(unit)
		bag, _ := w.scriptBag(3)
		var ground []uint16
		if at := w.savedGroundIndex(4, 4); at >= 0 {
			ground = w.sacks[at].Items
		}
		if !slices.Equal(codes(bag.Carried), body) || !slices.Equal(codes(stacks), held) || !slices.Equal(ground, sack) {
			t.Fatalf("%s: body %x, unit %x, sack %x, want %x, %x, %x", step, codes(bag.Carried), codes(stacks), ground, body, held, sack)
		}
		if _, err := w.MarshalBinary(); err != nil {
			t.Fatal(err)
		}
	}
	move(ScriptInstantMoveItem, 3, unit)
	want("one item to the unit", []uint16{0x1235}, []uint16{0x1234}, nil)
	move(ScriptInstantMoveItem, unit, 3)
	want("the item back", []uint16{0x1235, 0x1234}, nil, nil)
	move(ScriptInstantGiveAll, 3, unit)
	want("the bag to the unit", nil, []uint16{0x1235, 0x1234}, nil)
	move(ScriptInstantGiveAll, unit, 3)
	want("the bag back", []uint16{0x1235, 0x1234}, nil, nil)
	w.runInstant(ScriptInstant{Op: ScriptInstantDropAll, HasUnit: true, Unit: 3})
	want("the bag dropped", nil, nil, []uint16{0x1235, 0x1234})
}

// One dead body item moves the digest, beyond SAV bytes.
func TestDeadBodyItemMovesHash(t *testing.T) {
	a, b := deadBodyWorld(t, true), deadBodyWorld(t, true)
	Step(a, nil)
	Step(b, nil)
	if a.Hash() != b.Hash() {
		t.Fatal("fixture Worlds differ before the item change")
	}
	rows := b.DeadBodies()
	rows[1].Worn[0].Code = 0x2349
	if err := b.RestoreDeadBodies(rows[1:]); err != nil {
		t.Fatal(err)
	}
	pa, pb := *a, *b
	pa.deadBodies, pb.deadBodies = nil, nil
	if !bytes.Equal(mustMarshal(t, &pa), mustMarshal(t, &pb)) {
		t.Fatal("Worlds differ outside the dead bodies")
	}
	if a.Hash() == b.Hash() {
		t.Fatalf("one dead body item left the digest unchanged: %x", a.Hash())
	}
}

// A kept item's loaded bytes are not in the digest.
func TestDeadBodyItemDropsLoadedBytes(t *testing.T) {
	a, b := deadBodyWorld(t, true), deadBodyWorld(t, true)
	Step(a, nil)
	Step(b, nil)
	rows := a.DeadBodies()
	if got, _ := a.bodyItem(ItemInstance{Code: 0x2345, LoadedWord: 0x65012d}); got.LoadedWord != 0 {
		t.Fatalf("kept item holds loaded bytes %x", got.LoadedWord)
	}
	withBytes := slices.Clone(rows[1:])
	withBytes[0].Worn[0] = ItemInstance{Code: 0x2345, LoadedWord: 0x65012d}
	plain := slices.Clone(rows[1:])
	plain[0].Worn[0] = ItemInstance{Code: 0x2345}
	if err := a.RestoreDeadBodies(withBytes); err != nil {
		t.Fatal(err)
	}
	if err := b.RestoreDeadBodies(plain); err != nil {
		t.Fatal(err)
	}
	if a.Hash() != b.Hash() {
		t.Fatalf("loaded bytes moved the digest: %x %x", a.Hash(), b.Hash())
	}
}

// An item the Inn marked keeps the mark on a kept body, worn or carried, and
// the World's form gives it back beside a mark on the field.
func TestDeadBodyKeepsTheInnMark(t *testing.T) {
	w := deadBodyWorld(t, true)
	w.equipment[0][3].innMarked = true
	w.carried[0][1].innMarked = true
	// The second actor lives, so his marked item stays in the field's section.
	living := spEnt(4, 6, 6)
	w.entities[1].HP, w.entities[1].Decay = living.HP, living.Decay
	w.equipment[1][0].innMarked = true
	Step(w, nil)
	got := w.DeadBodies()
	if len(got) != 1 || !got[0].Worn[3].innMarked || got[0].Worn[0].innMarked || !got[0].Carried[1].innMarked || got[0].Carried[0].innMarked {
		t.Fatalf("the kept bodies lost the mark: %+v", got)
	}
	form := mustMarshal(t, w)
	var cold World
	if err := cold.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cold.DeadBodies(), got) || !cold.equipment[0][0].innMarked || cold.Hash() != w.Hash() || !bytes.Equal(mustMarshal(t, &cold), form) {
		t.Fatalf("the form changed the marked bodies: %+v", cold.DeadBodies())
	}
}

func fnvOf(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	return h.Sum64()
}

// A template's item is a new one: a stated weight, no weapon definition, and a
// stack no wider than one record's count.
func TestOutpostMemberItemsAreNew(t *testing.T) {
	w := deadBodyWorld(t, false)
	weapon := PlainItem(0x2345)
	weapon.SourceEquipment.Class = SourceWeapon
	weapon.SourceEquipment.Definition = SourceWeaponDefinition{Present: true, AttackType: 5, Hands: -1}
	weapon.SourceEquipment.EffectsUnsupported = true
	got := w.memberItem(weapon)
	if !got.WeightPresent || got.SourceEquipment.Definition != (SourceWeaponDefinition{}) || got.SourceEquipment.EffectsUnsupported {
		t.Fatalf("template weapon %+v", got)
	}
	if again := w.memberItem(got); !reflect.DeepEqual(again, got) {
		t.Fatal("template item form is not a fixed point")
	}
	stacks := w.memberStacks([]ItemStack{PlainStack(0x1234, 70000), PlainStack(0x1235, 2)})
	if len(stacks) != 3 || stacks[0].Count != 65535 || stacks[1].Count != 4465 || stacks[2].Count != 2 {
		t.Fatalf("template stacks %+v", stacks)
	}
}

// A departed actor's kept body is off the dead list, as the body a cold LOAD
// rebuilds is.
func TestDeadBodyKeepsNoDeadRank(t *testing.T) {
	w := deadBodyWorld(t, true)
	w.entities[0].deadRank = 5
	Step(w, nil)
	got := w.DeadBodies()
	if len(got) == 0 || got[0].Body == nil {
		t.Fatal("fixture kept no body")
	}
	if got[0].Body.deadRank != 0 {
		t.Fatalf("kept body holds dead rank %d", got[0].Body.deadRank)
	}
}

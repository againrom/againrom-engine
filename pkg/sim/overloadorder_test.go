package sim

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// overloadHuman is a native Humanoid whose load is twenty times its capacity,
// so the overload penalty reaches the floor of six whatever its base.
func overloadHuman(t *testing.T, load int32) (*World, int) {
	t.Helper()
	w := mustWorld(t, 1, fmBounds, []Entity{{ID: 1, X: 4, Y: 4, HP: 30, MaxHP: 30, Humanoid: true,
		Speed: 20, Capacity: 301, RotationSpeed: 99}})
	w.entities[0].Load = load // construction recomputes Load from an empty inventory
	return w, 0
}

func rearmSpeed(t *testing.T, w *World, speed, modifier int32) {
	t.Helper()
	if !w.SetDerived(1, DerivedBlock{MaxHP: 30, Speed: speed, SpeedModifier: modifier, Capacity: 301, Combat: CombatBlock{Reach: 1}}) {
		t.Fatal("SetDerived refused")
	}
}

func assertNativeSpeed(t *testing.T, e Entity, speed, modifier, word int32, turn uint8) {
	t.Helper()
	if e.Speed != speed || e.SpeedModifier != modifier || aloneSpeed(e) != word || e.RotationSpeed != int32(turn) || e.SpeedWord() != word {
		t.Fatalf("speed %d modifier %d word %d turn %d; want %d, %d, %d, %d",
			e.Speed, e.SpeedModifier, aloneSpeed(e), e.RotationSpeed, speed, modifier, word, turn)
	}
}

func TestNativeHumanFloorBindsBeforeAPositiveModifier(t *testing.T) {
	w, i := overloadHuman(t, 6020)
	rearmSpeed(t, w, 25, 5)
	// Base 20 less 6020/301 floors at 6; the modifier then adds 5. The old
	// order floored 25 less 20 at 6.
	assertNativeSpeed(t, w.entities[i], 25, 5, 11, 11)
	if rate, _, adj, ok := w.StepRate(1, 5, 4); !ok || !adj || rate != (gameProfile{}).rateOf(DomainGround, shippedSpeedMultiplier, 11, 0, 0, 0, 0) {
		t.Fatalf("step rate %d, want the rate of speed 11", rate)
	}
}

func TestNativeHumanZeroLoadKeepsBasePlusModifier(t *testing.T) {
	w, i := overloadHuman(t, 0)
	rearmSpeed(t, w, 25, 5)
	assertNativeSpeed(t, w.entities[i], 25, 5, 25, 25)
}

func TestSlowOnAnOverloadedHumanKeepsTheModifier(t *testing.T) {
	w, i := overloadHuman(t, 6020)
	rearmSpeed(t, w, 20, 0)
	assertNativeSpeed(t, w.entities[i], 20, 0, 6, 6)
	if landed, ok := w.applyEffectDelta(i, EffectSpeed, -15); !ok || landed != -15 {
		t.Fatal("Slow did not land", landed, ok)
	}
	// 6 - 15 = -9 reads as the floor, for the walk and for the turn, and the
	// slowing effect keeps its modifier (DIV-036).
	e := w.entities[i]
	assertNativeSpeed(t, e, 5, -15, 1, 1)
	if !rated(e) {
		t.Fatal("a floored word lost its rate")
	}
	if rate, _, adj, ok := w.StepRate(1, 5, 4); !ok || !adj || rate != rateFloor {
		t.Fatalf("step rate %d, want the rate floor %d", rate, rateFloor)
	}
	if landed, ok := w.applyEffectDelta(i, EffectSpeed, 15); !ok || landed != 15 {
		t.Fatal("expiry did not land", landed, ok)
	}
	assertNativeSpeed(t, w.entities[i], 20, 0, 6, 6)
}

func TestLoadChangeRederivesTheNativeWord(t *testing.T) {
	w, i := overloadHuman(t, 0)
	rearmSpeed(t, w, 25, 5)
	before := w.beginLoadMutation(i)
	w.entities[i].ActorLoad = ActorLoad{Present: true, OwnWeight: 6020}
	if !w.finishLoadMutation(i, before) {
		t.Fatal("load mutation refused")
	}
	assertNativeSpeed(t, w.entities[i], 25, 5, 11, 11)
}

func TestSpeedModifierByteForm(t *testing.T) {
	w, _ := overloadHuman(t, 6020)
	plain, err := w.MarshalBinary()
	if err != nil || plain[0] == speedModifierFormVersion {
		t.Fatal("a world without a modifier carries the section", err)
	}
	rearmSpeed(t, w, 25, -3)
	// The rearm stores the item part -3, which the ISP1 form carries over
	// the modifier's SPM1 form (DIV-2760).
	stored, err := w.MarshalBinary()
	if err != nil || stored[0] != itemSpeedFormVersion || CheckSaveForm(stored) != nil {
		t.Fatal("item speed section", err)
	}
	var back World
	if err := back.UnmarshalBinary(stored); err != nil || back.Hash() != w.Hash() || back.entities[0].itemSpeed != -3 || !back.entities[0].itemSpeedSet {
		t.Fatal("item speed round trip", err)
	}
	foreign := bytes.Clone(stored)
	binary.LittleEndian.PutUint32(foreign[len(foreign)-17:], 77)
	if back.UnmarshalBinary(foreign) == nil {
		t.Fatal("an item speed on an absent entity accepted")
	}
	w.entities[0].itemSpeedSet = false
	form, err := w.MarshalBinary()
	if err != nil || form[0] != speedModifierFormVersion || CheckSaveForm(form) != nil {
		t.Fatal("modifier section", err)
	}
	var cold World
	if err := cold.UnmarshalBinary(form); err != nil || cold.Hash() != w.Hash() || cold.entities[0].SpeedModifier != -3 || cold.entities[0].itemSpeedSet {
		t.Fatal("modifier round trip", err)
	}
	start := len(form) - 9 - int(binary.LittleEndian.Uint32(form[len(form)-9:]))
	for _, mutate := range []func([]byte){
		func(b []byte) { binary.LittleEndian.PutUint32(b[start+4:], 77) },
		func(b []byte) { binary.LittleEndian.PutUint32(b[start+8:], 0) },
	} {
		bad := bytes.Clone(form)
		mutate(bad)
		var c World
		if c.UnmarshalBinary(bad) == nil {
			t.Fatal("corrupt speed modifier accepted")
		}
	}
	unit, err := NewWorld(1, fmBounds, ModeCanonical, nil, []Entity{{ID: 1, X: 4, Y: 4, HP: 30, MaxHP: 30, Speed: 20, SpeedModifier: 4}})
	if err == nil {
		_, err = unit.MarshalBinary()
	}
	if err == nil {
		t.Fatal("a Unit's speed modifier marshalled")
	}
}

// A native Human loaded from a SAV reads its modifier from the ordinary
// modifier speed word. Without an operand (a SAV written before the split)
// the speed word is the whole Speed; an operand applies while its wires match.
func TestNativeHumanSpeedSplitOnLOAD(t *testing.T) {
	loaded := func(speed int32, modifier uint16) Entity {
		e := Entity{Humanoid: true, Speed: speed}
		e.ActorLoad = ActorLoad{Present: true, Source: SourceActor{Class: 2}}
		binary.LittleEndian.PutUint16(e.ActorLoad.Source.Modifier[4:], modifier)
		return e
	}
	split := &ActorSpeedSplit{SpeedWire: 11, ModifierWire: 5, Speed: 22, Modifier: 5}
	for _, tc := range []struct {
		name            string
		e               Entity
		split           *ActorSpeedSplit
		speed, modifier int32
	}{
		{"an old SAV splits by the modifier word", loaded(22, 5), nil, 22, 5},
		{"a negative modifier word is signed", loaded(5, 0xfff1), nil, 5, -15},
		{"the operand restores Speed", loaded(11, 5), split, 22, 5},
		{"an edited speed word wins", loaded(14, 5), split, 14, 5},
		{"an edited modifier word wins", loaded(11, 2), split, 22, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.e
			if err := e.restoreValues(ActorValues{LoadPresent: true, SpeedSplit: tc.split}); err != nil {
				t.Fatal(err)
			}
			if e.Speed != tc.speed || e.SpeedModifier != tc.modifier || e.ActorLoad.Source.Class != 0 {
				t.Fatalf("restored speed %d modifier %d source %d; want %d, %d, 0", e.Speed, e.SpeedModifier, e.ActorLoad.Source.Class, tc.speed, tc.modifier)
			}
		})
	}
	// A Human restored as source-backed holds its modifier in the source
	// record; a modifier left from its spawn is dropped.
	stale := loaded(22, 5)
	stale.SpeedModifier = 4
	if err := stale.restoreValues(ActorValues{LoadPresent: true, SourceClass: 2}); err != nil || stale.SpeedModifier != 0 {
		t.Fatal("a source-backed restore kept a native modifier", err, stale.SpeedModifier)
	}
	unit := Entity{Speed: 10, ActorLoad: ActorLoad{Present: true, Source: SourceActor{Class: 1}}}
	if unit.restoreValues(ActorValues{LoadPresent: true, SourceClass: 1, SpeedSplit: split}) == nil {
		t.Fatal("a speed split on a source Unit was accepted")
	}
	// The saved item part of the modifier is stored as the rearm stored it
	// (DIV-2760); an actor LOAD does not restore as a native Human, such as a
	// Unit, takes none.
	item := int32(-9)
	carried := loaded(22, 0)
	if err := carried.restoreValues(ActorValues{LoadPresent: true, ItemSpeed: &item}); err != nil || carried.itemSpeed != -9 || !carried.itemSpeedSet {
		t.Fatal("the saved item speed was not restored", err)
	}
	if err := unit.restoreValues(ActorValues{LoadPresent: true, SourceClass: 1, ItemSpeed: &item}); err != nil || unit.itemSpeedSet {
		t.Fatal("a source Unit took an item speed", err)
	}
}

// An engine SAV written before the split holds an overloaded hasted Human's
// unencumbered sum 19 as its speed word and the former order's byte 6 as its
// mover byte. LOAD derives once: word 10, turn rate 10. A Human whose word
// equals its Speed keeps the saved turn rate.
func TestPreSplitSAVDerivesTheTurnRateAtLOAD(t *testing.T) {
	loaded := func(speed int32, load int32) Entity {
		e := Entity{Humanoid: true, Speed: speed, Load: load, Capacity: 261, RotationSpeed: 6}
		e.ActorLoad = ActorLoad{Present: true, Source: SourceActor{Class: 2}}
		binary.LittleEndian.PutUint16(e.ActorLoad.Source.Modifier[4:], 4)
		return e
	}
	e := loaded(19, 4680)
	if err := e.restoreValues(ActorValues{LoadPresent: true}); err != nil {
		t.Fatal(err)
	}
	assertNativeSpeed(t, e, 19, 4, 10, 10)
	free := loaded(19, 0)
	if err := free.restoreValues(ActorValues{LoadPresent: true}); err != nil {
		t.Fatal(err)
	}
	if free.RotationSpeed != 6 || free.SpeedWord() != 19 {
		t.Fatalf("an unencumbered Human re-derived at LOAD: turn %d word %d", free.RotationSpeed, free.SpeedWord())
	}
}

// SAV-1116: a negative sum zeroes the stored modifier, so the modifier word a
// SAVE writes is zero, not the basis byte the cleared modifier came from.
func TestClearedModifierClearsTheBasisWord(t *testing.T) {
	w, i := overloadHuman(t, 6020)
	rearmSpeed(t, w, 20, 0)
	e := &w.entities[i]
	e.NativeBasis.ModifierPresent, e.NativeBasis.ModifierKnown = true, 1<<4|1<<5
	binary.LittleEndian.PutUint16(e.NativeBasis.Modifier[4:], 0)
	if landed, ok := w.applyEffectDelta(i, EffectSpeed, -9); !ok || landed != -9 {
		t.Fatal("Slow did not land", landed, ok)
	}
	// A slowing effect keeps its modifier (DIV-036), and the saved word says
	// the same, so the effect's end brings both back to zero.
	if got := w.entities[i].SpeedModifierWord(); got != 0xfff7 || w.entities[i].SpeedModifier != -9 {
		t.Fatalf("slowed modifier word %#04x, live %d; want 0xfff7, -9", got, w.entities[i].SpeedModifier)
	}
	if _, ok := w.applyEffectDelta(i, EffectSpeed, 9); !ok || w.entities[i].SpeedModifierWord() != 0 {
		t.Fatalf("after the slow the modifier word is %#04x", w.entities[i].SpeedModifierWord())
	}
	// A negative sum of the items alone clears the modifier and its word.
	w.markSpeedSlowed(i)
	rearmSpeed(t, w, 11, -9)
	if got := w.entities[i].SpeedModifierWord(); got != 0 || w.entities[i].SpeedModifier != 0 {
		t.Fatalf("cleared modifier word %#04x, live %d; want 0, 0", got, w.entities[i].SpeedModifier)
	}
}

// SAV-1116, MOVE-RATE-053: a negative sum clears the stored modifier, and the
// next rearm adds the change of the item part to that zero. The prior item
// part is the loadout the earlier rearm stored.
func TestRearmCarriesTheClearedModifier(t *testing.T) {
	w, i := overloadHuman(t, 6020)
	rearmSpeed(t, w, 20, 0)
	rearmSpeed(t, w, 11, -9) // floor 6 less 9 is negative: the modifier clears
	assertNativeSpeed(t, w.entities[i], 20, 0, -3, 253)
	rearmSpeed(t, w, 16, -4) // the item part moves from -9 to -4: 0 + 5
	assertNativeSpeed(t, w.entities[i], 25, 5, 11, 11)
}

// A LOAD stores the item part of the modifier from the worn items, so the
// rearm after it carries the cleared modifier as an unloaded one does.
func TestSeededItemSpeedCarriesTheClearedModifierAfterLoad(t *testing.T) {
	w, i := overloadHuman(t, 6020)
	rearmSpeed(t, w, 20, 0)
	rearmSpeed(t, w, 11, -9)
	if v := w.entities[i].Values(); v.ItemSpeed == nil || *v.ItemSpeed != -9 {
		t.Fatal("SAVE does not write the stored item speed", v.ItemSpeed)
	}
	w.entities[i].itemSpeed, w.entities[i].itemSpeedSet = 0, false
	if !w.SeedItemSpeed(w.entities[i].ID, -9) || w.SeedItemSpeed(w.entities[i].ID, 5) {
		t.Fatal("the seed must store once and refuse an actor that holds one")
	}
	rearmSpeed(t, w, 16, -4)
	assertNativeSpeed(t, w.entities[i], 25, 5, 11, 11)
}

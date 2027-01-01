package sim

import (
	"reflect"
	"slices"
	"testing"
)

// kindWorlds is a World as it was played and the same World as a LOAD of its
// records has it: actor 1 is a Human of its own, 2 a bound Unit, 3 a Human
// joined out of a save of the original, 4 a bound Human whose profile retired.
func kindWorlds(t *testing.T) (played, loaded *World) {
	t.Helper()
	build := func() *World {
		return mustWorldGrid(t, 17, Bounds{Width: 8, Height: 8}, ModeCanonical, nil, []Entity{
			{ID: 1, HP: 20, MaxHP: 20, Speed: 10, Humanoid: true}, {ID: 2, X: 2, HP: 20, MaxHP: 20, Speed: 10},
			{ID: 3, X: 4, HP: 20, MaxHP: 20, Speed: 10, Humanoid: true}, {ID: 4, X: 6, HP: 20, MaxHP: 20, Speed: 10, Humanoid: true}})
	}
	played, loaded = build(), build()
	own := &played.entities[0]
	own.NativeBasis = recordBasis
	own.NativeBasis.Base[4], own.NativeBasis.Base[8], own.NativeBasis.Modifier[4] = 5, 7, 5
	own.NativeBasis.Body, own.NativeBasis.Defence[recordDefenceByte] = 12, 9
	own.NativeBasis.ModifierKnown &^= 3 << 40
	own.NativeClass = NativeClass{Present: true, Fighter: true}
	own.NativeTraining = NativeTraining{Present: true, Levels: [skillSlots]int32{90, 5, 0, 7}}
	own.SkillXP, own.PotionHeadroom = [skillSlots]int32{5312022, 40}, [4]int32{24, 29, 11, 16}
	own.SpeedModifier, own.itemSpeed, own.itemSpeedSet, own.PackIndex = 5, 2, true, 4
	own.KnownSpells, own.Class = 1<<3, 9
	bind := func(e *Entity, played Entity, class uint8) {
		e.Speed = played.SpeedWord()
		e.SourceBinding = SourceBinding{Class: class, Identity: uint32(e.ID) << 16, RuntimeID: 7}
		e.ActorLoad = ActorLoad{Present: true, ContainerPresent: true, InsertIndex: 3, OwnWeight: 6, Source: SourceActor{Class: class,
			Fighter: true, EquipmentRuntimePresent: true, Base: played.NativeBasis.Base, Modifier: played.NativeBasis.Modifier,
			Defence: played.NativeBasis.Defence}}
		e.ActorLoad.Source.SetNumber(NumberBody, played.NativeBasis.Body)
		e.HumanMovement = HumanMovement{Present: true, RawSpeed: int16(e.Speed), NativeSpeed: e.Speed}
		e.CurrentProfileBasis = ProfileOriginalCurrent
	}
	bind(&loaded.entities[0], *own, 2)
	first := &loaded.entities[0]
	first.SkillXP, first.KindWord = [skillSlots]int32{0, 40}, 22
	first.KnownSpells, first.Book.State = 1<<3, BookPresent
	for i, class := range []uint8{1, 2, 2} {
		for _, w := range []*World{played, loaded} {
			e := &w.entities[i+1]
			bind(e, *e, class)
		}
	}
	// Thing 0x0101 weighs 4 and a record states it for each. Played, actor 1
	// has plain pieces but for the second, actor 4 stated ones but for it.
	stated := func(code uint16) ItemInstance {
		return ItemInstance{Code: code, WeightPresent: true, Weight: 4, SourceEquipment: SourceEquipment{Class: 1}}
	}
	for _, w := range []*World{played, loaded} {
		w.itemWeights = []ItemWeight{{Code: 0x0101, Weight: 4}}
		w.equipment[0][1], w.equipment[3][0] = stated(0x0101), stated(0x0101)
		w.carried[0] = []ItemStack{StackItem(stated(0x0101), 2), StackItem(stated(0x0101), 1)}
		w.carried[3] = []ItemStack{StackItem(stated(0x0101), 1)}
		w.sacks = []Sack{makeSack(1, 2, 0, []ItemInstance{stated(0x0101), stated(0x0101)}), makeSack(3, 2, 0, []ItemInstance{stated(0x0101)})}
	}
	plain := ItemInstance{Code: 0x0101}
	played.equipment[0][1], played.carried[0][1].ItemInstance, played.carried[3][0].ItemInstance = plain, plain, plain
	played.sacks[0].ItemInstances[1], played.sacks[1].ItemInstances[0] = plain, plain
	// A record is built with the kind of a weapon.
	loaded.sacks[0].ItemInstances[1].Kind, loaded.sacks[1].ItemInstances[0].Kind = 2, 2
	joined, retired := &played.entities[2], &played.entities[3]
	joined.SourceBinding, joined.CurrentProfileBasis = SourceBinding{RuntimeID: 7}, ProfileNative
	retired.CurrentProfileBasis = ProfileNativeRetired
	retired.PotionStats, retired.PotionHeadroom = [4]int32{0, -3, -4}, [4]int32{0, 3, 4}
	return played, loaded
}

func TestRecordedActorsTakeTheKindsTheyWerePlayedWith(t *testing.T) {
	played, loaded := kindWorlds(t)
	var rows []ActorKindRow
	for _, row := range played.ActorKinds() {
		if (row.ID == 1 || row.ID == 4) != slices.Equal(row.Kind.Pieces, []int{1}) {
			t.Errorf("actor %d has the odd pieces %v", row.ID, row.Kind.Pieces)
		}
		if row.Recorded != (row.ID == 2) {
			t.Fatalf("actor %d: the record gives his kind: %t", row.ID, row.Recorded)
		}
		if !row.Recorded {
			rows = append(rows, row)
		}
	}
	if len(rows) != 3 || !rows[0].Kind.Own() || rows[1].Kind.Own() || rows[2].Kind.Own() {
		t.Fatalf("kinds %+v", rows)
	}
	before := slices.Clone(loaded.entities)
	for name, bad := range map[string]ActorKindRow{
		"an absent actor":              {ID: 9},
		"an actor named twice":         rows[0],
		"an unknown profile":           {ID: 2, Kind: ActorKind{Profile: ProfileNativeRetired + 1}},
		"a class the record lacks":     {ID: 2, Kind: ActorKind{Values: ActorValues{SourceBound: true, LoadPresent: true, SourceClass: 2}}},
		"a bound actor with own words": {ID: 2, Kind: ActorKind{Values: ActorValues{SourceBound: true, LoadPresent: true, SourceClass: 1}, Basis: &NativeActorBasis{}}},
	} {
		if err := loaded.RestoreActorKinds(append(slices.Clone(rows), bad)); err == nil {
			t.Errorf("%s: the rows are taken", name)
		}
		if !reflect.DeepEqual(loaded.entities, before) {
			t.Fatalf("%s: refused rows changed the World", name)
		}
	}
	if err := loaded.RestoreActorKinds(rows); err != nil {
		t.Fatal(err)
	}
	loaded.RestorePlainSacks(played.PlainSacks())
	if !reflect.DeepEqual(loaded.equipment, played.equipment) || !reflect.DeepEqual(loaded.carried, played.carried) || !reflect.DeepEqual(loaded.sacks, played.sacks) {
		t.Errorf("the pieces are worn %+v, carried %+v, on the ground %+v,\nwant %+v, %+v, %+v", loaded.equipment, loaded.carried, loaded.sacks,
			played.equipment, played.carried, played.sacks)
	}
	for i := range played.entities {
		want, got := &played.entities[i], &loaded.entities[i]
		if got.SourceBinding.Class != want.SourceBinding.Class || got.ActorLoad != want.ActorLoad || got.CurrentProfileBasis != want.CurrentProfileBasis {
			t.Errorf("actor %d: class %d profile %d load %+v, want %d %d %+v", want.ID, got.SourceBinding.Class, got.CurrentProfileBasis,
				got.ActorLoad, want.SourceBinding.Class, want.CurrentProfileBasis, want.ActorLoad)
		}
		if got.HumanMovement.Present != want.HumanMovement.Present || got.Speed != want.Speed || got.SpeedModifier != want.SpeedModifier ||
			got.itemSpeed != want.itemSpeed || got.itemSpeedSet != want.itemSpeedSet {
			t.Errorf("actor %d: movement %t speed %d modifier %d items %d", want.ID, got.HumanMovement.Present, got.Speed, got.SpeedModifier, got.itemSpeed)
		}
		if got.NativeBasis != want.NativeBasis || got.NativeClass != want.NativeClass || got.NativeTraining != want.NativeTraining {
			t.Errorf("actor %d: basis %+v class %+v training %+v", want.ID, got.NativeBasis, got.NativeClass, got.NativeTraining)
		}
		if got.Class != want.Class {
			t.Errorf("actor %d: class %d, want %d", want.ID, got.Class, want.Class)
		}
		if got.SkillXP != want.SkillXP || got.PotionStats != want.PotionStats || got.PotionHeadroom != want.PotionHeadroom || got.PackIndex != want.PackIndex ||
			got.KindWord != want.KindWord || got.Book != want.Book || got.KnownSpells != want.KnownSpells {
			t.Errorf("actor %d: experience %v gains %v room %v pack %d kind %d book %d spells %#x", want.ID, got.SkillXP, got.PotionStats, got.PotionHeadroom,
				got.PackIndex, got.KindWord, got.Book.State, got.KnownSpells)
		}
	}
}

// An actor slowed below the least speed walks after LOAD as he walked before.
// A speed below it without the mark is read as none, the fastest walk.
func TestASlowedActorOfItsOwnWalksAsPlayedAfterItsKindReturns(t *testing.T) {
	build := func() *World {
		return mustWorldGrid(t, 17, Bounds{Width: 8, Height: 40}, ModeCanonical, nil, []Entity{{ID: 1, HP: 20, MaxHP: 20, Speed: 5}})
	}
	played, loaded := build(), build()
	if !played.attachEffect(1, 0, SpellRule{ID: 28}, EffectSpeed, -9, 5000, EffectDuration) {
		t.Fatal("the slowing effect is refused")
	}
	e := &loaded.entities[0]
	e.Speed = played.entities[0].Speed
	e.SourceBinding = SourceBinding{Class: 1, Identity: 1 << 16, RuntimeID: 7}
	e.ActorLoad = ActorLoad{Present: true, ContainerPresent: true, Source: SourceActor{Class: 1, EquipmentRuntimePresent: true}}
	loaded.attached = slices.Clone(played.attached)
	loaded.markAllSpeedSlowed()
	if err := loaded.RestoreActorKinds(played.ActorKinds()); err != nil {
		t.Fatal(err)
	}
	if got, want := loaded.entities[0].OwnSpeed(), played.entities[0].OwnSpeed(); got != want || want != minEffectSpeed {
		t.Fatalf("the speed is %d after LOAD and %d before, want %d", got, want, minEffectSpeed)
	}
	for tick := range 200 {
		var orders []Command
		if tick == 0 {
			orders = []Command{MoveTo(1, CellPoint{Y: 35})}
		}
		Step(played, orders)
		Step(loaded, orders)
		if a, b := played.entities[0], loaded.entities[0]; a.Y != b.Y || a.X != b.X {
			t.Fatalf("tick %d: the actor is at %d/%d, want %d/%d", tick, b.X, b.Y, a.X, a.Y)
		}
	}
	if played.entities[0].Y == 0 {
		t.Fatal("the actor did not walk")
	}
}

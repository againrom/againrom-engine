package mapload

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

func wornTestWorld(t *testing.T, fighter bool, hp, mp, maxMP int32) *sim.World {
	t.Helper()
	e := sim.Entity{ID: 1, X: 1, Y: 1, Humanoid: true, HP: hp, MaxHP: 40, Mana: mp, MaxMana: maxMP, Speed: 10,
		NativeClass: sim.NativeClass{Present: true, Fighter: fighter},
		NativeBasis: sim.NativeActorBasis{}.WithModifier([64]byte{}),
		Book:        sim.Spellbook{State: sim.BookAbsent}}
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: 8, Height: 8}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{e}, nil, sim.Relations{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func wornTestCoat(effects ...sim.ItemEffect) sim.ItemInstance {
	return sim.ItemInstance{Code: 0x701, Kind: 1, WeightPresent: true, Effects: effects,
		SourceEquipment: sim.SourceEquipment{Class: sim.SourceArmor, DefinitionRow: 1, OwnKind: 7}}
}

func TestWornEffectCarriers(t *testing.T) {
	if sim.ItemEffectCount != 50 || len(effectKinds) != 49 {
		t.Fatalf("rows %d, words %d", sim.ItemEffectCount, len(effectKinds))
	}
	for key := range sim.ItemEffectCount {
		row := sim.WornEffectOf(uint8(key))
		if row.Field == 0 || key != 0 && (row.Word == "" || int(effectKinds[row.Word]) != key) {
			t.Fatalf("missing effect %d: %+v", key, row)
		}
		for _, fighter := range []bool{false, true} {
			s := classTwoHero(0)
			s.Fighter, s.Attack[16], s.Stats[0] = fighter, 0, 30
			s.Stats[8], s.Stats[9], s.Stats[11], s.Stats[12] = 5, 40, 5, 40
			party, source := townEquipmentPair(t, s, sim.ItemEffect{Kind: uint8(key), Operand: 2})
			native := wornTestWorld(t, fighter, 5, 5, 40)
			hero := SourceHumanState(s, 406).Hero()
			profile := data.Profile{Fighter: fighter, HealthColumn: true, ManaColumn: true}
			item := party.Carry.ItemInstances[0]
			var prev [sim.EquipSlots]sim.ItemInstance
			for _, puttingOn := range []bool{true, false} {
				change := item
				if puttingOn {
					if !source.EquipSourceCarried(1, 0) {
						t.Fatalf("source refused key %d", key)
					}
				} else {
					if _, ok := source.UnequipSource(1, 7, false); !ok {
						t.Fatalf("source removal refused key %d", key)
					}
					// Replace with an empty coat to take it off without a clock tick.
					change.Effects = nil
				}
				if !native.ReceiveStockItem(1, change, 7, 0, true) {
					t.Fatalf("native refused key %d", key)
				}
				items, _ := native.EquippedItems(1)
				if !sim.ItemEqual(items[6], change) {
					t.Fatalf("key %d: native coat missing", key)
				}
				e, _ := native.Entity(1)
				var l data.Loadout
				ApplyKeptSecondaryDamage(&l, e, prev, items, nil, nil)
				if _, ok := ApplyRearmLoadout(native, 1, hero, profile, l, items, &Table{}); !ok {
					t.Fatalf("rearm refused key %d", key)
				}
				prev = items
				a, _ := source.Entity(1)
				b, _ := native.Entity(1)
				raw := a.SourceNow()
				if raw.Modifier != b.NativeBasis.Modifier || b.NativeBasis.ModifierKnown != ^uint64(0) {
					t.Errorf("key %d fighter %t attach %t: source %x native %x known %x", key, fighter, puttingOn,
						raw.Modifier, b.NativeBasis.Modifier, b.NativeBasis.ModifierKnown)
				}
				if raw.Number(sim.NumberBody) != b.NativeBasis.Body || a.Reaction != b.Reaction || a.Mind != b.Mind ||
					a.Spirit != b.Spirit || a.Capacity != b.Capacity || a.HP != b.HP || a.MaxHP != b.MaxHP ||
					a.Mana != b.Mana || a.MaxMana != b.MaxMana || a.HealthRegeneration != b.HealthRegeneration ||
					a.ManaRegeneration != b.ManaRegeneration || a.Speed != b.Speed || a.RotationSpeed != b.RotationSpeed ||
					a.ScanRange != b.ScanRange || a.ToHit != b.ToHit || a.DamageBase != b.DamageBase ||
					a.DamageSpread != b.DamageSpread || a.Defence != b.Defence || a.Absorption != b.Absorption ||
					a.Protection != b.Protection || a.Skill != b.Skill || a.SecondaryDamage != b.SecondaryDamage ||
					a.KnownSpells != b.KnownSpells {
					t.Errorf("key %d fighter %t attach %t: derived fields differ, source %+v native %+v",
						key, fighter, puttingOn, SourceHumanState(raw, 406), b)
				}
			}
		}
	}
}

func TestWornEffectOrderAndLimits(t *testing.T) {
	for _, tc := range []struct {
		name                                               string
		effects                                            []sim.ItemEffect
		keepSpeed, fighter, emptyMana, remove              bool
		laterSlot                                          []sim.ItemEffect
		absorption, speed, body, modifier, physical, toHit int32
		hpDelta, manaDelta                                 int32
		element                                            uint8
	}{
		{name: "absorption floor before next bonus", effects: []sim.ItemEffect{{Kind: 16, Operand: ^uint32(4)}, {Kind: 16, Operand: 3}}, absorption: 3},
		{name: "speed before hit on same item", effects: []sim.ItemEffect{{Kind: 17, Operand: 30}, {Kind: 12, Operand: 1}}, toHit: 1},
		{name: "speed put on last in earlier slot", effects: []sim.ItemEffect{{Kind: 17, Operand: 30}}, laterSlot: []sim.ItemEffect{{Kind: 12, Operand: 1}}, speed: 30, toHit: 1},
		{name: "speed before empty arm", effects: []sim.ItemEffect{{Kind: 17, Operand: 30}, {Kind: 41}}},
		{name: "speed kept by build", effects: []sim.ItemEffect{{Kind: 17, Operand: 30}, {Kind: 41}}, keepSpeed: true, speed: 30},
		{name: "speed last", effects: []sim.ItemEffect{{Kind: 41}, {Kind: 17, Operand: 30}}, speed: 30},
		{name: "single use plus ordinary", effects: []sim.ItemEffect{{Kind: 2, Mode: 8, Operand: 2}, {Kind: 2, Operand: 3}}, body: 5, modifier: 3},
		{name: "physical record", effects: []sim.ItemEffect{{Kind: 20, Operand: ^uint32(1)}, {Kind: 20, Operand: 5}}, physical: 5},
		{name: "health cap before loss", effects: []sim.ItemEffect{{Kind: 6, Operand: 10}, {Kind: 6, Operand: ^uint32(4)}}, hpDelta: -5},
		{name: "health lift before gain", effects: []sim.ItemEffect{{Kind: 7, Operand: 5}, {Kind: 6, Operand: 10}}, hpDelta: 5},
		{name: "mana lift removed at full mana", effects: []sim.ItemEffect{{Kind: 10, Operand: 5}}, remove: true},
		{name: "mana lift at maximum", effects: []sim.ItemEffect{{Kind: 10, Operand: 5}}, manaDelta: 5},
		{name: "mana cap before loss", effects: []sim.ItemEffect{{Kind: 9, Operand: 10}, {Kind: 9, Operand: ^uint32(4)}}, manaDelta: -5},
		{name: "earlier armour removed after another element", effects: []sim.ItemEffect{{Kind: 44, Operand: 5}, {Kind: 45, Operand: 7}}, element: 2},
		{name: "mana after removal and world reload", fighter: true, emptyMana: true, effects: []sim.ItemEffect{{Kind: 9, Operand: 10}}, remove: true, manaDelta: -10},
		{name: "mana debit at zero maximum", fighter: true, emptyMana: true, effects: []sim.ItemEffect{{Kind: 9, Operand: ^uint32(2)}}, manaDelta: -3},
		{name: "fighter with pool", fighter: true, effects: []sim.ItemEffect{{Kind: 10, Operand: 5}, {Kind: 9, Operand: ^uint32(2)}}, manaDelta: -3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mp := int32(40)
			if tc.emptyMana {
				mp = 0
			}
			w := wornTestWorld(t, tc.fighter, 40, mp, mp)
			table := &Table{Build: sim.BuildRules{SpeedModifierKept: tc.keepSpeed}}
			w.SetBuildRules(table.Build)
			if tc.laterSlot != nil {
				later := wornTestCoat(tc.laterSlot...)
				later.Code, later.SourceEquipment.OwnKind = 0x901, 9
				if !w.ReceiveStockItem(1, later, 9, 0, true) {
					t.Fatal("later slot refused")
				}
			}
			if !w.ReceiveStockItem(1, wornTestCoat(tc.effects...), 7, 0, true) {
				t.Fatal("coat refused")
			}
			if tc.remove {
				if !w.ReceiveStockItem(1, wornTestCoat(), 7, 0, true) {
					t.Fatal("removal refused")
				}
				raw, err := w.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				w = new(sim.World)
				if err := w.UnmarshalBinary(raw); err != nil {
					t.Fatal(err)
				}
			}
			items, _ := w.EquippedItems(1)
			if tc.laterSlot != nil && len(items[8].Effects) != 1 {
				t.Fatal("later slot lost its enchantment")
			}
			var l data.Loadout
			caps, physical := ApplyItemEffects(table, &l, items, tc.fighter)
			e, _ := w.Entity(1)
			if tc.remove && e.MaxMana != mp {
				t.Fatalf("maximum mana after removal %d", e.MaxMana)
			}
			if tc.element != 0 {
				items[8] = wornTestCoat(sim.ItemEffect{Kind: 46, Operand: 9})
				remaining := items
				remaining[6] = sim.ItemInstance{}
				e.SecondaryDamage = sim.SecondaryDamage{Base: 9, Selector: 2}
				d, ok := KeepSecondaryDamage(e, items, remaining, nil, nil)
				if !ok || d.Base != 7 || d.Selector+1 != tc.element {
					t.Fatalf("removed coat element %+v, kept %t", d, ok)
				}
			}
			m := l.Mod
			if speed := int16(binary.LittleEndian.Uint16(e.NativeBasis.Modifier[4:])); int32(speed) != tc.speed || m.ToHit != tc.toHit {
				t.Fatalf("block speed %d, live to-hit %d, want %d and %d", speed, m.ToHit, tc.speed, tc.toHit)
			}
			if m.Absorption != tc.absorption || m.Speed != tc.speed || m.Body != tc.body ||
				caps[0] != tc.modifier || physical != tc.physical || e.HP != 40+tc.hpDelta || e.Mana != mp+tc.manaDelta {
				t.Fatalf("absorption %d speed %d body %d modifier %d physical %d health %d mana %d",
					m.Absorption, m.Speed, m.Body, caps[0], physical, e.HP, e.Mana)
			}
		})
	}
}

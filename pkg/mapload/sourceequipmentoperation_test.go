package mapload

import (
	"reflect"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

func townEquipmentPair(t *testing.T, s sim.SourceActor, effects ...sim.ItemEffect) (PartyMember, *sim.World) {
	t.Helper()
	item := sim.ItemInstance{Code: 0x701, WeightPresent: true, Weight: 2, Effects: effects, SourceEquipment: sim.SourceEquipment{Class: sim.SourceArmor, DefinitionRow: 1, OwnKind: 7}}
	w := sourceWorld1110(t, s, []sim.ItemInstance{item})
	p := PartyMember{ID: "hero", Carry: &Carry{Items: []uint16{item.Code}, ItemInstances: []sim.ItemInstance{item}, OrderedStacks: []sim.ItemStack{sim.StackItem(item, 1)}, LiveLoad: w.Entities()[0].CurrentActorLoad()}}
	return p, w
}

func TestSourceTownEquipmentUsesMissionRules(t *testing.T) {
	for _, tc := range []struct {
		limit      int32
		base, want uint16
		live       int32
	}{
		{150, 120, 122, 122},
		{100, 100, 100, 102},
		{60, 80, 60, 62},
	} {
		r, err := sim.NewRules(sim.RulesParams{SkillCap: tc.limit})
		if err != nil {
			t.Fatal(err)
		}
		for _, keep := range []bool{false, true} {
			table := &Table{Rules: r, Build: sim.BuildRules{SpeedModifierKept: keep}}
			s := classTwoHero(tc.base)
			s.Modifier[22], s.Modifier[4] = 2, 15
			p, w := townEquipmentPair(t, s, sim.ItemEffect{Kind: 17, Operand: 13})
			table.bindTableInputs(w, &alm.Map{})
			check := func(action string, modifier int16) {
				t.Helper()
				load := p.Carry.LiveLoad.Inventory
				town := SourceHumanState(load.Source, load.Accumulator)
				e := w.Entities()[0]
				mission := SourceHumanState(e.SourceNow(), e.ActorLoad.Accumulator)
				if mission.Attack.Skill[1] != tc.want || p.Hero.Skill[1] != int32(tc.want) || town.Attack != mission.Attack {
					t.Fatalf("cap %d after %s: town attack %+v, mission %+v, want skill %d", tc.limit, action, town.Attack, mission.Attack, tc.want)
				}
				sheet, _, _ := PartyDisplayWithTable(p, table)
				if c := sheet.Combat; e.Skill[1] != tc.live || sheet.Skill != e.Skill || c.ToHit != e.ToHit || c.DamageBase != e.DamageBase || c.DamageSpread != e.DamageSpread {
					t.Fatalf("cap %d after %s: town sheet %v hit %d damage %d+%d, mission %v hit %d damage %d+%d, want level %d", tc.limit, action,
						sheet.Skill, c.ToHit, c.DamageBase, c.DamageSpread, e.Skill, e.ToHit, e.DamageBase, e.DamageSpread, tc.live)
				}
				if int16(mission.Modifier.Speed) != modifier || town.Modifier.Speed != mission.Modifier.Speed || town.Speed != mission.Speed {
					t.Fatalf("keep=%t after %s: town speed %d (%d), mission %d (%d), want modifier %d", keep, action, town.Speed, int16(town.Modifier.Speed), mission.Speed, int16(mission.Modifier.Speed), modifier)
				}
			}
			var ok bool
			p, _, ok = SourceTownEquipment(p, table, 0, 7, sim.ItemInstance{}, false)
			if !ok || !w.EquipSourceCarried(1, 0) {
				t.Fatal("armor refused")
			}
			check("equip", 28)
			p, _, ok = SourceTownEquipment(p, table, -1, 7, sim.ItemInstance{}, true)
			if _, removed := w.UnequipSource(1, 7, true); !ok || !removed {
				t.Fatal("removal refused")
			}
			if keep {
				check("remove", 15)
			} else {
				check("remove", -13)
			}
		}
	}
}

func TestSourceTownEquipmentOperationPublishesOnlySuccessfulOutput(t *testing.T) {
	p, _ := townEquipmentPair(t, sourceLiteral1110())
	before := CloneParty([]PartyMember{p})[0]
	r := sim.SourceEquipmentReceipt{Events: []sim.SourceEquipmentEvent{{Ticket: 91, Count: 4}}, Reservation: 92}
	prior := r
	prior.Events = append([]sim.SourceEquipmentEvent(nil), r.Events...)
	topology := sim.SourceEquipmentTopology{}
	operation := sim.SourceEquipmentOperation{Topology: &topology, Receipt: &r}
	if next, _, ok := SourceTownEquipment(p, nil, 0, 7, sim.ItemInstance{}, false, operation); ok || !reflect.DeepEqual(p, before) || !reflect.DeepEqual(next, before) || !reflect.DeepEqual(r, prior) {
		t.Fatal("failed town operation changed input or published receipt")
	}
	topology.Pack = []uint64{7}
	next, _, ok := SourceTownEquipment(p, nil, 0, 7, sim.ItemInstance{}, false, operation)
	if !ok || !reflect.DeepEqual(p, before) || len(r.Events) != 2 || r.Events[0].Count != 1 || r.Events[1].Place.Kind != sim.SourceEquipmentWorn || r.Reservation != 0 || len(next.Carry.OrderedStacks) != 0 || next.Carry.EquippedItems[6].Code != before.Carry.Items[0] || next.Carry.EquippedItems[6].ObjectID != 0 {
		t.Fatal("successful town operation lost current values or explicit output", r)
	}
}

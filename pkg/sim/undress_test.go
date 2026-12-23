package sim

import (
	"bytes"
	"testing"
)

// undressOp is the undress action's opcode.
const undressOp = 0x410e

// The undress action moves worn things to the pack in slot order, as an
// unequip order for each slot does, and the next action of the same trigger
// sees them there. A creature, a dead unit and a unit with nothing worn keep
// what they hold; the action needs no unit on the map (DIV-6908).
func TestUndressActionPutsWornThingsInThePack(t *testing.T) {
	undress := func(unit EntityID) ScriptInstant {
		return ScriptInstant{Op: undressOp, Unit: unit, HasUnit: true}
	}
	actions := []ScriptInstant{undress(1), {Op: ScriptInstantGiveAll, Unit: 1, HasUnit: true, Unit2: 6, HasUnit2: true},
		undress(2), undress(3), undress(4), undress(5), undress(9), {Op: undressOp}}
	worn := [EquipSlots]uint16{0: 0x101, 3: 0x204, 11: 0x30c}
	body := PlainItem(0x102)
	body.SourceEquipment.Class, body.SourceEquipment.Definition.Present = SourceWeapon, true
	if !body.innateWeapon() {
		t.Fatal("the fixture's weapon is not part of the body")
	}
	for name, script := range map[string]*Script{
		"first game":  mustScript(t, nil, actions, []ScriptTrigger{{Instants: acts(0, 1), Once: true}}),
		"second game": secondGameScript(t, nil, actions, []ScriptTrigger{{Instants: acts(0, 1), Once: true}}),
	} {
		t.Run(name, func(t *testing.T) {
			if gaps := script.Unsupported(); len(gaps) != 0 {
				t.Fatalf("the actions are reported as gaps: %+v", gaps)
			}
			person := func(id EntityID) Entity {
				return Entity{ID: id, X: int32(id), Y: 2, HP: 10, MaxHP: 10, Humanoid: true}
			}
			creature, dead, off := person(2), person(3), person(4)
			creature.Humanoid, dead.HP, off.OffMap = false, 0, true
			build := func(s *Script) *World {
				w, err := NewStockedWorld(1, cyBounds, ModeCanonical, Terrain{}, []Entity{person(1), creature, dead, off, person(5), person(6)}, s, Relations{}, nil,
					[]Stock{{ID: 1, Items: []uint16{0x204, 7}, Equipped: worn}, {ID: 2, Equipped: worn}, {ID: 3, Equipped: worn}, {ID: 4, Equipped: worn}, {ID: 5, Items: []uint16{7}}})
				if err != nil {
					t.Fatal(err)
				}
				return w
			}
			w, byHand := build(script), build(nil)
			classed := 0
			w.SetEquipmentClassRule(func(_ *World, id EntityID, script bool) (int32, bool) {
				if id == 1 && script {
					classed++
				}
				return 40, id == 1
			})
			for range 40 {
				if report := StepReported(w, nil); len(report.Undressed) > 0 {
					if u := report.Undressed[0]; len(report.Undressed) != 1 || u.Unit != 1 || equipmentCodes(u.Worn) != worn {
						t.Fatalf("the step reports %+v", report.Undressed)
					}
				}
			}
			for _, slot := range []EquipSlot{1, 4, 12} {
				Step(byHand, []Command{Unequip(1, slot)})
			}
			want, _ := byHand.Carried(1)
			got, _ := w.Carried(6)
			slots, _ := w.Equipped(1)
			if left, _ := w.Carried(1); !equalCodes(got, want) || len(want) != 5 || len(left) != 0 || slots != [EquipSlots]uint16{} {
				t.Errorf("the receiver holds %#x and the giver %#x wearing %#x, want %#x and nothing", got, left, slots, want)
			}
			if e, _ := w.Entity(1); classed != 1 || e.Class != 40 {
				t.Errorf("the class rule ran %d times and left class %d, want 1 and 40", classed, e.Class)
			}
			var commands []Command
			for i := 2; i < len(actions); i++ {
				commands = append(commands, RunInstant(int32(i)))
			}
			Step(w, commands)
			for id, bare := range map[EntityID]bool{2: false, 3: false, 4: true} {
				slots, _ := w.Equipped(id)
				if bare != (slots == [EquipSlots]uint16{}) || !bare && slots != worn {
					t.Errorf("unit %d wears %#x, want it bare: %v", id, slots, bare)
				}
			}
			if pack, _ := w.Carried(5); !equalCodes(pack, []uint16{7}) {
				t.Errorf("the unit with nothing worn holds %#x, want its own item alone", pack)
			}
			armed := build(nil)
			armed.equipment[4][0] = body
			armed.undress(4)
			if pack, _ := armed.Carried(5); !equalCodes(pack, []uint16{7}) || armed.equipment[4][0].Empty() {
				t.Errorf("the unit with a weapon of its body holds %#x, want the weapon worn", pack)
			}
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var back World
			if err := back.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			if again, err := back.MarshalBinary(); err != nil || !bytes.Equal(again, form) {
				t.Errorf("the World's byte form changes on a round trip (%v)", err)
			}
		})
	}
}

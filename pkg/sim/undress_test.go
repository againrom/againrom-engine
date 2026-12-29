package sim

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

const (
	undressOp = 0x410e
	wearOp    = 0x410f
)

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
				if report := StepReported(w, nil); len(report.ScriptEquipment) > 0 {
					if u := report.ScriptEquipment[0]; len(report.ScriptEquipment) != 1 || u.Unit != 1 || equipmentCodes(u.Worn) != worn {
						t.Fatalf("the step reports %+v", report.ScriptEquipment)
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

func TestWearActionEquipsTheFirstMatchingPackItem(t *testing.T) {
	const blade, shield, bow, coat, layer = 0x101, 0x201, 0x102, 0x401, 0x71f
	wear := func(code uint16) ScriptInstant {
		return ScriptInstant{Op: wearOp, Unit: 1, HasUnit: true, Item: code, HasItem: true}
	}
	give := wear(coat)
	give.Op = ScriptInstantAddItem
	takeOff := ScriptInstant{Op: undressOp, Unit: 1, HasUnit: true}
	actor := Entity{ID: 1, X: 2, Y: 2, HP: 20, MaxHP: 20, Humanoid: true}
	first := PlainItem(blade)
	first.Effects = []ItemEffect{{Kind: 15, Operand: 4}}
	for _, d := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		t.Run(fmt.Sprint(d), func(t *testing.T) {
			build := func(script *Script, e Entity, stock Stock) *World {
				t.Helper()
				stock.ID = 1
				w, err := NewStockedWorld(1, cyBounds, ModeCanonical, Terrain{}, []Entity{e}, script, Relations{}, nil, []Stock{stock})
				if err != nil {
					t.Fatal(err)
				}
				w.SetWearRule(func(mage bool, item ItemInstance) WearItem {
					if mage && item.Code == blade || !mage && item.Code == 0x501 {
						return WearItem{}
					}
					return WearItem{Slot: map[uint16]int{blade: 1, shield: 2, bow: 1, coat: 4, layer: 15, 0x501: 5}[item.Code], TwoHanded: item.Code == bow}
				})
				w.SetEquipmentDisplacementRule(func(slot int, item ItemInstance, worn [EquipSlots]ItemInstance) int {
					if slot == 1 && item.Code == bow {
						return 2
					}
					if slot == 2 && worn[0].Code == bow {
						return 1
					}
					return 0
				})
				w.SetPositionRule(func(_ EntityID, item ItemInstance) (string, int) {
					if item.Code == layer {
						return "coat", 15
					}
					return "", 0
				})
				return w
			}
			for _, tc := range []struct {
				name    string
				stock   Stock
				actions []ScriptInstant
				slot    int
				want    ItemInstance
				pack    []uint16
				off     bool
			}{
				{"first enchanted blade", Stock{ItemInstances: []ItemInstance{PlainItem(7), first, PlainItem(blade), PlainItem(8)}}, []ScriptInstant{wear(blade)}, 1, first, []uint16{7, blade, 8}, false},
				{"stack", Stock{Items: []uint16{coat, coat}}, []ScriptInstant{wear(coat)}, 4, PlainItem(coat), []uint16{coat}, false},
				{"replace", Stock{Items: []uint16{blade}, Equipped: [EquipSlots]uint16{bow}}, []ScriptInstant{wear(blade)}, 1, PlainItem(blade), []uint16{bow}, false},
				{"bow", Stock{Items: []uint16{bow}, Equipped: [EquipSlots]uint16{1: shield}}, []ScriptInstant{wear(bow)}, 1, PlainItem(bow), []uint16{shield}, false},
				{"shield", Stock{Items: []uint16{shield}, Equipped: [EquipSlots]uint16{bow}}, []ScriptInstant{wear(shield)}, 2, PlainItem(shield), []uint16{bow}, false},
				{"added position", Stock{Items: []uint16{layer}}, []ScriptInstant{wear(layer)}, 15, PlainItem(layer), nil, false},
				{"give then wear", Stock{}, []ScriptInstant{give, wear(coat)}, 4, PlainItem(coat), nil, false},
				{"undress then wear", Stock{EquippedItems: [EquipSlots]ItemInstance{first}}, []ScriptInstant{takeOff, wear(blade)}, 1, first, nil, false},
				{"off map", Stock{Items: []uint16{coat}}, []ScriptInstant{wear(coat)}, 4, PlainItem(coat), nil, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					tr := ScriptTrigger{Instants: acts(), Once: true}
					for i := range tc.actions {
						tr.Actions = append(tr.Actions, int32(i))
					}
					script, err := NewExtendedScript(d, 100, nil, tc.actions, []ScriptTrigger{tr})
					if err != nil || len(script.Unsupported()) != 0 || !script.WearsItems() {
						t.Fatal("extended script", err)
					}
					e := actor
					e.OffMap = tc.off
					w := build(script, e, tc.stock)
					before, _ := w.EquippedItems(1)
					classed := 0
					w.SetEquipmentClassRule(func(_ *World, id EntityID, script bool) (int32, bool) {
						if script && id == 1 {
							classed++
						}
						return 40, true
					})
					var changes []ScriptEquipment
					for range 40 {
						changes = StepReported(w, nil).ScriptEquipment
						if len(changes) != 0 {
							break
						}
					}
					if len(changes) != 1 || changes[0].Unit != 1 || !reflect.DeepEqual(changes[0].Worn, before) || classed == 0 {
						t.Fatalf("before %+v, class calls %d", changes, classed)
					}
					got := w.WornAt(1, tc.slot)
					pack, _ := w.Carried(1)
					if !ItemEqual(got, tc.want) || !equalCodes(pack, tc.pack) {
						t.Fatalf("worn %+v, pack %x", got, pack)
					}
					if tc.slot == 1 && !w.WornAt(1, 2).Empty() || tc.slot == 2 && !w.WornAt(1, 1).Empty() {
						t.Fatal("other hand still occupied")
					}
					raw, err := w.MarshalBinary()
					if err != nil {
						t.Fatal(err)
					}
					var back World
					if err := back.UnmarshalBinary(raw); err != nil {
						t.Fatal(err)
					}
					again, err := back.MarshalBinary()
					if err != nil || !bytes.Equal(raw, again) || !ItemEqual(back.WornAt(1, tc.slot), got) {
						t.Fatal("round trip", err)
					}
				})
			}
			for _, tc := range []struct {
				name string
				code uint16
			}{
				{"original", blade}, {"unbound", blade}, {"missing unit", blade}, {"no unit", blade}, {"creature", blade}, {"dead", blade},
				{"missing item", blade}, {"no item", blade}, {"potion", 0xe01}, {"scroll", 0xe02}, {"book", 0xe03}, {"quest", 0xe04},
				{"mage", blade}, {"fighter", 0x501}, {"innate", blade}, {"innate other hand", shield},
			} {
				t.Run(tc.name, func(t *testing.T) {
					e, in := actor, wear(tc.code)
					st := Stock{Items: []uint16{tc.code}}
					switch tc.name {
					case "creature":
						e.Humanoid = false
					case "dead":
						e.HP = 0
					case "missing item":
						st.Items = []uint16{coat}
					case "no item":
						in.HasItem = false
					case "missing unit":
						in.Unit = 7
					case "no unit":
						in.HasUnit = false
					case "mage":
						e.NativeClass = NativeClass{Present: true}
					}
					actions := []ScriptInstant{in}
					script, err := NewExtendedScript(d, 100, nil, actions, nil)
					if tc.name == "original" {
						script, err = newScript(d, nil, actions, nil)
						if err == nil && (len(script.Unsupported()) != 1 || script.WearsItems()) {
							t.Fatal("original supports wear")
						}
					}
					if err != nil {
						t.Fatal(err)
					}
					w := build(script, e, st)
					if tc.name == "unbound" {
						w.SetWearRule(nil)
					}
					if tc.name == "innate" || tc.name == "innate other hand" {
						body := PlainItem(bow)
						body.SourceEquipment.Class, body.SourceEquipment.Definition.Present = SourceWeapon, true
						w.equipment[0][0] = body
					}
					before, err := w.MarshalBinary()
					if err != nil {
						t.Fatal(err)
					}
					w.runInstant(in)
					after, err := w.MarshalBinary()
					if err != nil || !bytes.Equal(before, after) {
						t.Fatalf("refused wear changed the world: %v", err)
					}
				})
			}
		})
	}
}

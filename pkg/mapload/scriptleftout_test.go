package mapload_test

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A record left out for one name that resolves to nothing still wakes the
// Groups its other names reach, a group-count check excepted (TRIG-277,
// AI-452). A check wakes the Group of its first unit alone, an action those of
// both. The mark outlives the byte form, which holds no such record.
func TestALeftOutRecordWakesTheGroupsItNames(t *testing.T) {
	src := alm.Script{
		Actions: []alm.ScriptNode{
			node("message", 2, 1, par(1, 7)),
			node("take from nobody, unit 5", 13, 2, par(4, 99), par(4, 5), par(8, 11)),
		},
		Conditions: []alm.ScriptNode{
			node("const 0", 0x10002, 1, par(1, 0)),
			node("nobody near group 21", 5, 2, par(4, 99), par(2, 21)),
			node("count of group 22, nobody", 1, 3, par(4, 99), par(2, 22)),
			node("unit 5 near unit 6, nobody", 6, 4, par(4, 5), par(4, 6), par(4, 99)),
		},
		Triggers: []alm.ScriptTrigger{
			trg("t", [3]uint32{1, 1, 0}, [3]uint32{0, 0, 0}, [3]uint32{0, 0, 0}, [4]uint32{1, 2, 0, 0}, 1),
			trg("u", [3]uint32{4, 1, 0}, [3]uint32{0, 0, 0}, [3]uint32{0, 0, 0}, [4]uint32{1, 0, 0, 0}, 1),
		},
	}
	refs := mapload.ScriptRefs{Records: true, Units: map[uint16]sim.EntityID{5: 1, 6: 4},
		Groups: map[uint32]bool{20: true, 21: true, 22: true, 23: true}}
	for name, c := range map[string]mapload.ScriptCompiler{"first game": mapload.FirstGameScript, "second game": mapload.SecondGameScript} {
		s, rep := compileWith(t, c, src, refs)
		if len(rep.OmittedActions) != 1 || len(rep.OmittedChecks) != 3 {
			t.Fatalf("%s: omitted %v %v", name, rep.OmittedActions, rep.OmittedChecks)
		}
		var units []sim.Entity
		for k := range 4 {
			units = append(units, sim.Entity{ID: sim.EntityID(k + 1), Owner: 2, Group: uint32(20 + k), X: int32(10 + 2*k), Y: 10, HP: 10, MaxHP: 10})
		}
		w, err := sim.NewScriptedWorld(1, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical, nil, units, s)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := w.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		var cold sim.World
		if err := cold.UnmarshalBinary(raw); err != nil {
			t.Fatal(err)
		}
		if cold.Hash() != w.Hash() {
			t.Errorf("%s: the marks are not the same after the byte form", name)
		}
		for _, held := range []*sim.World{w, &cold} {
			groups, _, _ := held.SavedGroups()
			for _, g := range groups {
				marked := binary.LittleEndian.Uint32(g.AI[0x48:]) != 0
				if want := g.Selector == 20 || g.Selector == 21; marked != want {
					t.Errorf("%s: Group %d marked %v, want %v", name, g.Selector, marked, want)
				}
			}
		}
	}
}

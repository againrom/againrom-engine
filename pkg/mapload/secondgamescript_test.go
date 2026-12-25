package mapload_test

import (
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"testing"
)

func TestSpecialActionAssignsPackedCoordinates(t *testing.T) {
	src := alm.Script{Actions: []alm.ScriptNode{node("pair", 65538, 1, par(5, 267), par(6, 297))}}
	for _, tc := range []struct {
		name     string
		compiler mapload.ScriptCompiler
	}{
		{"first game", mapload.FirstGameScript},
		{"second game", mapload.SecondGameScript},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rep, err := tc.compiler.CompileFrom(src, mapload.ScriptRefs{})
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.PackedCoordinates) != 1 || rep.PackedCoordinates[0] != 0x290b {
				t.Fatalf("packed collection = %x", rep.PackedCoordinates)
			}
		})
	}
}

func TestSecondGameCompilerPreservesBankAndObjectiveOperands(t *testing.T) {
	src := alm.Script{
		Actions: []alm.ScriptNode{
			node("set", 35, 20, par(1, 779), par(1, 0xfffffff9)), node("goal", 36, 21, par(1, 1), par(1, 2)),
			node("bad", 37, 22, par(5, 8), par(6, 9), par(1, 1), par(1, 2), par(1, 3), par(1, 4), par(1, 5), par(1, 6)),
			node("take", 38, 23, par(8, 6)), node("clear", 39, 24, par(2, 9)),
		},
		Conditions: []alm.ScriptNode{
			node("constant", 65538, 2, par(1, 0xfffffffe)), node("bank", 23, 4, par(1, 779)),
			node("goal", 24, 6, par(1, 1)), node("layer", 25, 7, par(5, 3), par(6, 4), par(1, 2)),
			node("effect", 26, 8, par(4, 12), par(1, 44)), node("center", 27, 9, par(4, 12), par(5, 3), par(6, 4)),
		},
		Triggers: []alm.ScriptTrigger{trg("compare", [3]uint32{2}, [3]uint32{4}, [3]uint32{uint32(sim.ScriptCmpLT)}, [4]uint32{20, 21, 22, 23}, 1)},
	}
	s, rep, err := mapload.SecondGameScript.CompileFrom(src, mapload.ScriptRefs{Units: map[uint16]sim.EntityID{12: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if s.Dialect() != sim.ScriptROM2 || len(s.Unsupported()) != 0 || !rep.Empty() {
		t.Fatalf("program/compile=%+v/%+v", s.Unsupported(), rep)
	}
	checks := s.Checks()
	if checks[0].Op != 65538 || checks[0].Args[0] != -2 || checks[4].Args[0] != 44 || checks[5].Args[0] != 3 || checks[5].Args[1] != 4 || checks[5].Args[2] != 0 {
		t.Fatalf("compiled checks=%+v", checks)
	}
	instants := s.Instants()
	if instants[0].Args[1] != -7 || instants[1].Args[0] != 1 || instants[2].Args[7] != 6 || instants[3].Item != 0xe1e || !instants[3].HasItem || !instants[4].HasGroup || instants[4].Group != 9 {
		t.Fatalf("compiled instants=%+v", instants)
	}
	triggers := s.Triggers()
	if triggers[0].Pairs[0].Left != 0 || triggers[0].Pairs[0].Right != 1 || triggers[0].Instants != ([4]int32{0, 1, 2, 3}) || !triggers[0].Once {
		t.Fatalf("trigger=%+v", triggers)
	}
}

func TestSecondGameCompilerOmitsUnresolvedReferencesAndKeepsTheirTriggers(t *testing.T) {
	src := alm.Script{Conditions: []alm.ScriptNode{node("constant", 65538, 2, par(1, 0)), node("missing", 26, 7, par(4, 6), par(1, 12)), node("dynamic", 27, 8, par(4, 8001), par(5, 3), par(6, 4))}, Actions: []alm.ScriptNode{node("missing", 12, 6, par(4, 7), par(8, 6))}, Triggers: []alm.ScriptTrigger{trg("missing condition", [3]uint32{7}, [3]uint32{2}, [3]uint32{0}, [4]uint32{6}, 1)}}
	for _, tc := range []struct {
		name     string
		compiler mapload.ScriptCompiler
		late     int
	}{
		{"first game", mapload.FirstGameScript, 0},
		{"second game", mapload.SecondGameScript, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refs := mapload.ScriptRefs{Units: map[uint16]sim.EntityID{8001: 1}, Records: true}
			s, rep, err := tc.compiler.CompileFrom(src, refs)
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Checks()) != 2 || len(s.Instants()) != 0 || len(s.Triggers()) != 1 || len(rep.Unresolved) != 2 || len(rep.Late) != tc.late || len(rep.OmittedActions) != 1 || len(rep.OmittedChecks) != 1 || len(rep.OmittedTriggers) != 0 {
				t.Fatalf("program arrays%d/%d/%d report%+v", len(s.Checks()), len(s.Instants()), len(s.Triggers()), rep)
			}
			tr := s.Triggers()[0]
			if tr.Pairs[0].Left != 0 || tr.Pairs[0].Right != 0 {
				t.Fatalf("the trigger pair reads %+v, want register 0", tr.Pairs[0])
			}
		})
	}
}

// A late reference, 8000..9999 under a group, player or unit parameter, keeps
// its node and trigger: the reference stays absent and a check carrying one is
// marked to be skipped (R2-ENGINE-1697, R2-ENGINE-1684).
func TestSecondGameCompilerKeepsLateReferencesAndTheirTriggers(t *testing.T) {
	src := alm.Script{
		Conditions: []alm.ScriptNode{
			node("late unit", 26, 1, par(4, 8001), par(1, 3)),
			node("late group", 1, 2, par(2, 9000)),
			node("late player", 8, 3, par(3, 8500)),
			node("constant", 65538, 4, par(1, 0)),
			node("named player", 8, 5, par(3, 2)),
		},
		Actions:  []alm.ScriptNode{node("late move", 11, 6, par(4, 8001), par(4, 9999), par(8, 6))},
		Triggers: []alm.ScriptTrigger{trg("late", [3]uint32{1, 2, 3}, [3]uint32{4, 4, 5}, [3]uint32{0, 0, 0}, [4]uint32{6}, 1)},
	}
	s, rep, err := mapload.SecondGameScript.CompileFrom(src, mapload.ScriptRefs{Units: map[uint16]sim.EntityID{8001: 1, 9999: 2}})
	if err != nil {
		t.Fatal(err)
	}
	checks, instants := s.Checks(), s.Instants()
	if len(checks) != 5 || len(instants) != 1 || len(s.Triggers()) != 1 || len(rep.Unresolved) != 0 || len(rep.Late) != 5 ||
		len(rep.OmittedActions) != 0 || len(rep.OmittedChecks) != 0 || len(rep.OmittedTriggers) != 0 {
		t.Fatalf("program arrays %d/%d/%d report %+v", len(checks), len(instants), len(s.Triggers()), rep)
	}
	for i, want := range []bool{true, true, true, false, false} {
		if checks[i].Late != want {
			t.Fatalf("check %d Late=%v, want %v", i, checks[i].Late, want)
		}
	}
	if c := checks[0]; c.HasUnit || c.Args[0] != 3 {
		t.Fatalf("late unit check %+v", c)
	}
	if checks[1].HasGroup || checks[2].HasPlayer || !checks[4].HasPlayer || checks[4].Player != 2 {
		t.Fatalf("late group/player checks %+v %+v %+v", checks[1], checks[2], checks[4])
	}
	if in := instants[0]; in.HasUnit || in.HasUnit2 || !in.HasItem {
		t.Fatalf("late action %+v", in)
	}
	kinds := map[string]int{}
	for _, r := range rep.Late {
		kinds[r.Kind.String()]++
	}
	if kinds["unit"] != 3 || kinds["group"] != 1 || kinds["player"] != 1 {
		t.Fatalf("late reference kinds %v", kinds)
	}
}

func TestSecondGameCompilerPartyBridgeUsesOnlyExplicitBindings(t *testing.T) {
	src := alm.Script{Conditions: []alm.ScriptNode{node("hero", 26, 1, par(4, 10001), par(1, 12)), node("missing", 26, 2, par(4, 10003), par(1, 12))}}
	s, rep, err := mapload.SecondGameScript.CompileFrom(src, mapload.ScriptRefs{Hero: 1, HasHero: true, Records: true})
	if err != nil {
		t.Fatal(err)
	}
	if checks := s.Checks(); len(checks) != 1 || checks[0].Unit != 1 || len(rep.OmittedChecks) != 1 {
		t.Fatalf("party bridge=%+v report%+v", checks, rep)
	}
	s, _, err = mapload.SecondGameScript.CompileFrom(src, mapload.ScriptRefs{Hero: 1, HasHero: true, Records: true, Units: map[uint16]sim.EntityID{10001: 9}, Roles: map[uint32]sim.EntityID{10003: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if checks := s.Checks(); len(checks) != 2 || checks[0].Unit != 1 || checks[1].Unit != 2 {
		t.Fatalf("a map unit numbered 10001 took the main hero's name: %+v", checks)
	}
}

func TestInitializerCopiesRawFirstOperandBeforeReferenceBinding(t *testing.T) {
	src := alm.Script{Conditions: []alm.ScriptNode{node("raw", 65538, 1, par(4, 8001), par(1, 9))}, Actions: []alm.ScriptNode{node("raw pair", 65538, 2, par(4, 267), par(4, 297))}}
	s, rep := compileBoth(t, src, mapload.ScriptRefs{Records: true})
	if got := s.Checks()[0]; got.Args[0] != 8001 || got.HasUnit {
		t.Fatalf("initializer=%+v", got)
	}
	if len(rep.Unresolved) != 0 || len(rep.PackedCoordinates) != 1 || rep.PackedCoordinates[0] != 0x290b {
		t.Fatalf("initializer bound references: %+v", rep)
	}
}

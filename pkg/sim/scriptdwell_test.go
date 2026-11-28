package sim

import "testing"

// The second game's action 6 selector 18 is the Guard setter at programme
// 18: each member holds its own cell, the group circle is the widest sum
// raised to the range when the range is nonzero, else to 20 below the floor
// (R2-ENGINE-1893). The first game's dispatcher stores and calls nothing for
// it (AI-830).
func TestSecondGameDwellIsTheGuardSetterAtProgramme18(t *testing.T) {
	for _, tc := range []struct {
		name   string
		par1   int32
		radius uint8
	}{
		{"n=0 below the floor", 0, 20},
		{"n low byte 0", 0x100, 20},
		{"n=2 below the sum", 2, 3},
		{"n=6", 6, 6},
		{"n=12", 12, 12},
	} {
		w := scriptGuardWorld(t, true)
		for i := range w.entities {
			w.entities[i].PostX, w.entities[i].PostY = 0, 0
		}
		in := ScriptInstant{Op: ScriptInstantGroupOrder, HasGroup: true, Group: 19, Args: [scriptParams]int32{18, tc.par1}}
		if !w.scriptInstantRuns(in) {
			t.Fatalf("%s: the second game does not run sub-command 18", tc.name)
		}
		w.runInstant(in)
		g := w.savedGroupFor(10)
		if g.AI[0x20] != 0x12 || g.AI[0x2c] != 3 || g.AI[0x2d] != tc.radius || g.AI[0x38] != tc.radius || g.AI[0x39] != 0 {
			t.Errorf("%s: +0x20=%d +0x2c=%d +0x2d=%d +0x38=%d +0x39=%d, want 18 3 %d %d 0", tc.name, g.AI[0x20],
				g.AI[0x2c], g.AI[0x2d], g.AI[0x38], g.AI[0x39], tc.radius, tc.radius)
		}
		for _, e := range w.entities {
			if e.PostX != e.X || e.PostY != e.Y {
				t.Errorf("%s: member %d post (%d,%d), want its own cell (%d,%d)", tc.name, e.ID, e.PostX, e.PostY, e.X, e.Y)
			}
		}
	}
}

func TestFirstGameDwellChangesNothing(t *testing.T) {
	w := scriptGuardWorld(t, false)
	in := ScriptInstant{Op: ScriptInstantGroupOrder, HasGroup: true, Group: 19, Args: [scriptParams]int32{18, 12}}
	if w.scriptInstantRuns(in) {
		t.Fatal("the first game runs sub-command 18")
	}
	before := w.Hash()
	w.runInstant(in)
	if w.Hash() != before {
		t.Fatal("sub-command 18 changed the first game's world")
	}
}

func TestDwellIsAGapOnlyInTheFirstGame(t *testing.T) {
	instants := []ScriptInstant{{Op: ScriptInstantGroupOrder, Group: 1, HasGroup: true, Args: [scriptParams]int32{18, 5}}}
	first, err := NewScript(nil, instants, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewROM2Script(nil, instants, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := first.Unsupported(); len(got) != 1 || got[0].Sub != 18 {
		t.Errorf("first game gaps %+v, want sub-command 18", got)
	}
	if got := second.Unsupported(); len(got) != 0 {
		t.Errorf("second game gaps %+v, want none", got)
	}
}

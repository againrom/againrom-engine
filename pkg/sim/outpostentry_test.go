package sim

import (
	"reflect"
	"testing"
)

func TestDeclareOutpostsFollowsTheEntryValues(t *testing.T) {
	w := outpostWorld(t)
	w.DeclareOutposts(OutpostMap{Entries: []OutpostEntry{{Group: 7, Percent: 5}}})
	if len(w.Outposts()) != 0 {
		t.Fatalf("map values with a shut gate declared %+v", w.Outposts())
	}
	// A session group returns after the map's own number, or 120 where the map
	// gives none, each at the host's percent (R2-ENGINE-4955).
	for scale, want := range map[int32][2]int32{0: {55, 120}, 20: {11, 24}, 33: {18, 39}, 500: {275, 600}} {
		w.DeclareOutposts(OutpostMap{Rule: SessionOutpostRule, Scale: scale, Entries: []OutpostEntry{{Group: 7, Percent: 55, Flags: 2}}})
		named, other := outpostOf(t, w, 2, 7), outpostOf(t, w, 2, 8)
		if len(w.Outposts()) != 3 || named.Reload != want[0] || named.Countdown != want[0] || other.Reload != want[1] || !named.KeepsID || named.Radius != 0 {
			t.Fatalf("at %d percent the session declared %+v, want returns after %v", scale, w.Outposts(), want)
		}
	}
	w.DeclareOutposts(OutpostMap{Runs: true, Entries: []OutpostEntry{{Group: 7, Percent: 5}}})
	if o := outpostOf(t, w, 2, 7); o.Reload != 5 || o.KeepsID {
		t.Fatalf("campaign values declared %+v", o)
	}
}

func TestOutpostKeepsIDSurvivesTheByteForm(t *testing.T) {
	w := outpostWorld(t)
	w.DeclareOutposts(OutpostMap{Rule: SessionOutpostRule})
	data, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if !outpostOf(t, &back, 2, 7).KeepsID || !reflect.DeepEqual(back.Outposts(), w.Outposts()) || back.Hash() != w.Hash() {
		t.Fatal("the id rule did not survive the byte form")
	}
}

// A session keeps a map entry's action and runs it at the build and after a
// return; a first-game action naming the group second is linked too
// (R2-ENGINE-4503, R2-ENGINE-4504, MISSION-099, TRIG-REC-011).
func TestSessionOutpostRunsItsActionAtBuildAndReturn(t *testing.T) {
	for _, game := range []struct {
		name   string
		script *Script
		in     OutpostMap
	}{
		{"second", secondGameScript(t, nil, []ScriptInstant{{Op: ScriptInstantWin, Slot: 3}}, nil),
			OutpostMap{Rule: SessionOutpostRule, Entries: []OutpostEntry{{Group: 8, Flags: outpostRunsAction, Action: 3}}}},
		{"first", mustScript(t, nil, []ScriptInstant{{Op: ScriptInstantWin, Group: 30, HasGroup: true}}, nil),
			OutpostMap{Rule: SessionOutpostRule, SecondRefs: []OutpostRef{{Group: 8}}}},
	} {
		w, err := NewSpelledWorld(1, Bounds{Width: 32, Height: 32}, ModeCanonical, nil,
			[]Entity{outpostActor(1, 2, 8, 10, 10)}, game.script, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.DeclareOutposts(game.in)
		if w.won != 1 {
			t.Fatalf("%s build ran the action %d times", game.name, w.won)
		}
		w.returnOutpostMembers(0)
		if w.won != 2 {
			t.Fatalf("%s return left the count %d", game.name, w.won)
		}
	}
}

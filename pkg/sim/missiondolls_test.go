package sim

import (
	"reflect"
	"testing"
)

// changeDollOp is the change-doll action's opcode, 0x410c.
const changeDollOp = 0x410c

// The change-doll action gives a unit a doll and a second one replaces it;
// 0 gives the unit its own doll back. A World holding a doll keeps it across
// its byte form, and one holding none writes no doll form.
func TestChangeDollActionGivesResetsAndKeepsTheDoll(t *testing.T) {
	doll := func(unit EntityID, value int32) ScriptInstant {
		return ScriptInstant{Op: changeDollOp, Unit: unit, HasUnit: true, Args: [scriptParams]int32{value}}
	}
	w := scriptWorld(t, mustScript(t, nil, []ScriptInstant{doll(2, 3070), doll(2, 1071), doll(2, 0), doll(9, 1070)}, nil),
		[]Entity{{ID: 1, X: 1, Y: 1, HP: 5, MaxHP: 5}, {ID: 2, X: 3, Y: 3, HP: 5, MaxHP: 5}})
	for _, c := range []struct {
		instant int32
		want    []MissionDoll
	}{
		{0, []MissionDoll{{Unit: 2, Doll: 3070}}},
		{1, []MissionDoll{{Unit: 2, Doll: 1071}}},
		{3, []MissionDoll{{Unit: 2, Doll: 1071}}}, // unit 9 is not in the world
	} {
		Step(w, []Command{RunInstant(c.instant)})
		if got := w.MissionDolls(); !reflect.DeepEqual(got, c.want) || w.MissionDollOf(1) != 0 {
			t.Fatalf("after instant %d the dolls are %v, want %v", c.instant, got, c.want)
		}
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var back World
	if err := back.UnmarshalBinary(raw); err != nil || raw[0] != missionDollFormVersion || back.MissionDollOf(2) != 1071 || back.Hash() != w.Hash() {
		t.Fatalf("the decoded World holds doll %d (%v)", back.MissionDollOf(2), err)
	}
	Step(w, []Command{RunInstant(2)})
	after, err := w.MarshalBinary()
	if err != nil || w.MissionDolls() != nil || after[0] == missionDollFormVersion {
		t.Fatalf("after the reset the dolls are %v and the form has version %d (%v)", w.MissionDolls(), after[0], err)
	}
}

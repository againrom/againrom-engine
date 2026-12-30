package sim

import (
	"reflect"
	"testing"
)

// The marks that decide nothing at a tick are not in the byte form: IdleMarks
// names them and SetIdleMarks puts them into the copy, whose hash stays.
func TestIdleMarksAreWhatTheByteFormLeavesOut(t *testing.T) {
	w := refusedMove(t, 3)
	for k := 0; k < 20*scriptCycle && !w.savedOrder(1).stoodDown; k++ {
		Step(w, nil)
	}
	if !w.savedOrder(1).stoodDown {
		t.Fatal("the walker never stood down")
	}
	if got := w.IdleMarks(); len(got.Owners)+len(got.Blessed)+len(got.StoodDown) != 0 {
		t.Fatalf("idle marks %+v of a stood-down walk", got)
	}
	i := indexOfEntity(w.entities, 1)
	w.savedOrder(1).State, w.entities[i].blessPrepared = uint32(actorStateGuard), 1
	for w.blessPaused(i) {
		w.tick++
	}
	w.savedWorldEffects = &SavedWorldEffects{}
	if _, ok := w.ReleaseCast(CastRecord{Caster: 1, Picture: 10, Phases: 4, X: 384, Y: 1152, AimX: 1408, AimY: 1152, Segments: 8, Owner: 3}); !ok {
		t.Fatal("no projectile flies")
	}
	marks := w.IdleMarks()
	if len(marks.Owners) != 1 || marks.Owners[0].Owner != 3 || marks.Blessed[1] != 1 || len(marks.StoodDown) != 1 {
		t.Fatalf("idle marks %+v", marks)
	}

	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if got := cold.IdleMarks(); len(got.Owners)+len(got.Blessed)+len(got.StoodDown) != 0 {
		t.Errorf("the byte form holds the marks %+v", got)
	}
	cold.SetIdleMarks(marks)
	if got := cold.IdleMarks(); !reflect.DeepEqual(got, marks) {
		t.Errorf("the copy has the marks %+v, want %+v", got, marks)
	}
	if cold.Hash() != w.Hash() {
		t.Error("the marks change the hash of the World")
	}

	// A restore edits a copy made through that form and puts it back.
	next, err := w.formCopy()
	if err != nil {
		t.Fatal(err)
	}
	if got := next.IdleMarks(); !reflect.DeepEqual(got, marks) {
		t.Errorf("the copy a restore edits has the marks %+v, want %+v", got, marks)
	}
	if err := cold.commitForm(next); err != nil {
		t.Fatal(err)
	}
	if got := cold.IdleMarks(); !reflect.DeepEqual(got, marks) {
		t.Errorf("a restore leaves the marks %+v, want %+v", got, marks)
	}
}

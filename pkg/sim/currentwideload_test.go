package sim

import (
	"reflect"
	"testing"
)

const (
	loadField     = 19
	capacityField = 20
)

func wideLoadValues(w *World, id EntityID, widths ...ActorNumericResidue) map[EntityID]ActorValues {
	values := make(map[EntityID]ActorValues)
	for _, e := range w.Entities() {
		v := e.Values()
		v.Widths = nil
		values[e.ID] = v
	}
	v := values[id]
	v.Widths = widths
	values[id] = v
	return values
}

// A wide Load or Capacity without an actor-load record round-trips.
func TestCurrentWideLoadAndCapacityRoundTripWithoutActorLoad(t *testing.T) {
	widths := []ActorNumericResidue{
		{Field: loadField, Wire: 7, Lift: 65536},
		{Field: capacityField, Wire: 9, Lift: -131072},
	}
	w := deadWorld(t)
	w.entities[1].Load, w.entities[1].Capacity = 7, 9
	if err := w.RestoreCurrentContinuation(nil, wideLoadValues(w, 2, widths...), w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	e, _ := w.Entity(2)
	if e.Load != 65543 || e.Capacity != -131063 {
		t.Fatalf("wide load/capacity = %d/%d", e.Load, e.Capacity)
	}
	want := []ActorNumericResidue{
		{Field: loadField, Wire: 32767, Lift: 32776},
		{Field: capacityField, Wire: 32768, Lift: -98295},
	}
	if got := e.Values().Widths; !reflect.DeepEqual(got, want) {
		t.Fatalf("writer operands = %v, want %v", got, want)
	}
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	cold := deadWorld(t)
	cold.entities[1].Load, cold.entities[1].Capacity = 7, 9
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Entities(), cold.Entities()) || w.Hash() != cold.Hash() {
		t.Fatal("binary round trip changed a wide load or capacity")
	}

	// Loss control: without the operands the values read back narrow.
	narrow := deadWorld(t)
	narrow.entities[1].Load, narrow.entities[1].Capacity = 7, 9
	if err := narrow.RestoreCurrentContinuation(nil, wideLoadValues(narrow, 2), narrow.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	ne, _ := narrow.Entity(2)
	if ne.Load == e.Load || ne.Capacity == e.Capacity || reflect.DeepEqual(narrow.Entities(), w.Entities()) {
		t.Fatal("loss control did not distinguish a truncated load or capacity")
	}
}

// A wide Load and own weight on an actor-load record are restored whole.
func TestCurrentWideLoadWithActorLoadIsRestored(t *testing.T) {
	w := deadWorld(t)
	w.entities[1].Load, w.entities[1].Capacity = 7, 7
	w.entities[1].ActorLoad = ActorLoad{Present: true, OwnWeight: 9, Source: SourceActor{Class: 1}}
	values := wideLoadValues(w, 2, ActorNumericResidue{Field: loadField, Wire: 7, Lift: 65536},
		ActorNumericResidue{Field: sourceResidueField + uint8(NumberOwnWeight), Wire: 9, Lift: 65536})
	if err := w.RestoreCurrentContinuation(nil, values, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	if e, _ := w.Entity(2); e.Load != 65543 || e.ActorLoad.OwnWeight != 65545 {
		t.Fatalf("load %d, own weight %d", e.Load, e.ActorLoad.OwnWeight)
	}
}

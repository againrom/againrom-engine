package game

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// TestCurrentWorldNamesAnUnplacedCreaturesFaceOneRow pins DIV-4748 at the SAV
// producer: a map unit without a number is found at its id, a made one is not.
func TestCurrentWorldNamesAnUnplacedCreaturesFaceOneRow(t *testing.T) {
	f, s, w := partialCurrentGraph(t)
	rows := f.Table.Units.(dbCollection)
	other, wanted := rows[1], rows[1]
	other.params, wanted.params = append([]int32(nil), rows[1].params...), append([]int32(nil), rows[1].params...)
	other.params[29], other.params[30] = 1, 2
	wanted.params[29], wanted.params[30] = 1, 1
	f.Table.Units = dbCollection{rows[0], other, wanted}

	s.SavedDocument = nil
	s.CurrentPartyIDs, s.CurrentRoster = nil, nil
	s.Residue.VisualIdentities, s.Residue.VisualNext = nil, 0
	current, err := f.materializeCurrentWorld(s, w)
	if err != nil {
		t.Fatal(err)
	}
	units := 0
	for i := range current.Document.Objects {
		r := &current.Document.Objects[i]
		if r.Class != "Unit" {
			continue
		}
		units++
		row, err := savedStructureValue(r, "T0C")
		if err != nil || row != 2 {
			t.Fatalf("Unit record %d names row %d (%v), want the face-1 row 2", i+1, row, err)
		}
	}
	if units == 0 {
		t.Fatal("the fixture wrote no Unit record")
	}
	m := &alm.Map{Units: []alm.Unit{{ClassID: 92, ClassSubID: 1, UnitID: 7}, {ClassID: 92, ClassSubID: 2}, {ClassID: 92, ClassSubID: 3, UnitID: 7}}}
	for e, want := range map[sim.Entity]*alm.Unit{
		{ID: 1, TypeID: 92}:               &m.Units[1],
		{ID: 1, TypeID: 61}:               nil,
		{ID: 3, TypeID: 92}:               nil,
		{ID: 2, TypeID: 92, MapUnitID: 7}: &m.Units[2],
		{ID: 1, TypeID: 92, MapUnitID: 7}: &m.Units[0],
	} {
		if got := mapUnitOf(m, e); got != want {
			t.Fatalf("actor %d of type %d and number %d has map unit %+v, want %+v", e.ID, e.TypeID, e.MapUnitID, got, want)
		}
	}
}

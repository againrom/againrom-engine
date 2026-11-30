package mapedit_test

import (
	"bytes"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/scriptprofile"
)

// The party value is a group no map record holds: the next free group id the
// editor hands out is counted over the real groups and ignores it.
func TestHighestGroupIgnoresThePartyValue(t *testing.T) {
	e := newEditor(t, synth.ALM(synth.ALMOptions{Width: 16, Height: 16, Type7Payload: scriptPayload(
		testNodeRecord(0x10002, 1, [2]uint32{5, 5}, [2]uint32{6, 6}),
		testNodeRecord(6, 2, [2]uint32{2, 9}),
		testNodeRecord(6, 3, [2]uint32{2, scriptprofile.PartyHeroesGroup}),
		testNodeRecord(6, 4, [2]uint32{2, scriptprofile.PlayerGroupValue(3)}))}))
	got, err := e.HighestGroup()
	if err != nil {
		t.Fatal(err)
	}
	if got != 9 {
		t.Fatalf("the highest group is %d, want 9 with the party value ignored", got)
	}
}

func reservedGroupValues() []uint32 {
	return []uint32{scriptprofile.PlayerGroupBase + 1, scriptprofile.PlayerGroupBase + scriptprofile.PlayerGroupSlots,
		scriptprofile.PartyHeroesGroup}
}

// The unit group field of both games refuses each reserved value and leaves
// the map as it was, and takes the ids either side of them.
func TestUnitGroupFieldRefusesTheReservedValues(t *testing.T) {
	first := freshRecords(t)
	u, err := first.NewUnitRecord(4*256+128, 5*256+128, 40, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.PlaceUnit(u); err != nil {
		t.Fatal(err)
	}
	second, _ := secondOpen(t, secondPlacedMap())
	for name, e := range map[string]*mapedit.Editor{"first game": first, "second game": second} {
		before := e.Bytes()
		for _, v := range reservedGroupValues() {
			if err := e.SetField(mapedit.KindUnit, 0, "group", int64(v)); err == nil {
				t.Errorf("%s: the unit group field took the reserved value %d", name, v)
			}
		}
		if !bytes.Equal(before, e.Bytes()) {
			t.Errorf("%s: a refused group value changed the map", name)
		}
		for _, v := range []uint32{scriptprofile.PlayerGroupBase, scriptprofile.PlayerGroupBase + scriptprofile.PlayerGroupSlots + 1, 7} {
			if err := e.SetField(mapedit.KindUnit, 0, "group", int64(v)); err != nil {
				t.Errorf("%s: the unit group field refused %d: %v", name, v, err)
			}
		}
	}
}

// A map that arrives with a unit holding a reserved id keeps its bytes, and the
// next free group id is counted without it.
func TestHighestGroupIgnoresAnImportedReservedGroup(t *testing.T) {
	raw := secondPlacedMap()
	at := secondRecordOffset(t, raw, alm.TypeUnits) + alm.SecondUnitGroup
	secondLE.PutUint32(raw[at:], scriptprofile.PlayerGroupBase+5)
	e, m := secondOpen(t, raw)
	if m.Units[0].GroupID != scriptprofile.PlayerGroupBase+5 {
		t.Fatalf("the imported unit holds %d", m.Units[0].GroupID)
	}
	got, err := e.HighestGroup()
	if err != nil {
		t.Fatal(err)
	}
	if got >= uint64(scriptprofile.PlayerGroupBase) {
		t.Fatalf("the highest group is %d with an imported reserved id", got)
	}
}

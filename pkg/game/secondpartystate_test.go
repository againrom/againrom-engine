package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A second-game file holds state 12 for a party member stood down by a
// mission's placement or by the town that made him, and the constructor's
// word and a whole mana reserve for a hero no mission took yet
// (R2-ENGINE-5850, R2-ENGINE-5853, R2-ENGINE-5854).
func TestSecondFileStatesThePartysStoodDownWord(t *testing.T) {
	record := func(state uint32, mapID, health, mana uint32) sav.DocumentRecordData {
		return sav.DocumentRecordData{Class: "Human",
			Raw: []sav.DocumentRawData{{Name: "U50", Bytes: binary.LittleEndian.AppendUint32(nil, state)}},
			Values: []sav.DocumentValueData{{Name: "T08", Value: mapID}, {Name: "Health", Value: health},
				{Name: "ManaMax", Value: mana}}}
	}
	holding := func(mission int, states ...uint32) *formHolding {
		doc := &sav.DocumentData{}
		for i, state := range states {
			doc.Objects = append(doc.Objects, record(state, uint32(40+i), 9, 75))
		}
		party := []mapload.PartyMember{{ID: "hero"}, {ID: "companion", Saved: &mapload.Saved{MapUnitID: 41}}}
		return &formHolding{doc: doc, hero: 1, s: Snapshot{Mission: mission, Party: party, CurrentPartyIDs: []sim.EntityID{1, 2}}}
	}
	check := func(what string, h *formHolding, i int, want uint32, written bool) {
		t.Helper()
		if got, ok := secondPartyState(h, i); ok != written || ok && got != want {
			t.Errorf("%s: state %d written %v, want %d written %v", what, got, ok, want, written)
		}
	}
	entry := holding(10, 0, 0, 0, 11)
	check("hero at the entry", entry, 0, 12, true)
	check("companion at the entry", entry, 1, 12, true)
	check("a person of the map", entry, 2, 0, false)
	check("hero after an order", holding(10, 11), 0, 0, false)
	town := holding(0, townBuiltState, townBuiltState, 0)
	check("new hero in the town", town, 0, 0, false)
	check("new companion in the town", town, 1, 12, true)
	check("a member after a mission", town, 2, 0, false)

	if got, ok := secondNewHeroManaReserve(town, 0); !ok || got != 75 {
		t.Errorf("new hero's mana word %d written %v, want his maximum 75", got, ok)
	}
	town.s.Party[0].Regeared = true
	if _, ok := secondNewHeroManaReserve(town, 0); ok {
		t.Error("a hero who changed his gear keeps his whole maximum")
	}
	town.s.Party[0].Regeared = false
	town.s.Party[0].Kept = &mapload.KeptActor{}
	if _, ok := secondNewHeroManaReserve(town, 0); ok {
		t.Error("a loaded hero's mana word is written anew")
	}
}

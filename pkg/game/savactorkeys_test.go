package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

func keyedRecord(class string, identity uint32) sav.DocumentRecordData {
	return sav.DocumentRecordData{Class: class, Values: []sav.DocumentValueData{{Name: "Identity", Value: identity}}}
}

// A key names an actor when one live binding holds it; a retired binding holds
// none; two actors, another object or the terrain holding a key leave it
// naming no actor to resolve, while the actor's own key is still read.
func TestSavedActorKeysAmbiguityAndRetiredRules(t *testing.T) {
	objects := []sav.DocumentRecordData{
		keyedRecord("Unit", 0x10), keyedRecord("Unit", 0x20), keyedRecord("Unit", 0x20),
		keyedRecord("Unit", 0x30), keyedRecord("Unit", 0x40), keyedRecord("Unit", 0x50), keyedRecord("Unit", 0),
		{Class: "Spell", Values: []sav.DocumentValueData{{Name: "This", Value: 0x30}}},
	}
	bound := []SnapshotSAVActor{
		{EntityID: 1, ObjectIndex: 1}, {EntityID: 2, ObjectIndex: 2}, {EntityID: 3, ObjectIndex: 3},
		{EntityID: 4, ObjectIndex: 4}, {EntityID: 5, ObjectIndex: 5, Retired: true}, {EntityID: 6, ObjectIndex: 6},
		{EntityID: 7, ObjectIndex: 7},
	}
	table := newSavedActorKeys(bound, objects, 0x50)
	if id, ok := table.Resolve(0x10); !ok || id != 1 {
		t.Fatalf("a unique key resolved to %d, %v", id, ok)
	}
	for _, key := range []uint32{0x20, 0x30, 0x40, 0x50, 0} {
		if id, ok := table.Resolve(key); ok {
			t.Fatalf("key %#x resolved to %d", key, id)
		}
	}
	if table.Key(2) != 0x20 || table.Key(4) != 0x30 || !table.Holds(0x20) {
		t.Fatal("an ambiguous key is still the actor's own key")
	}
	if table.Key(5) != 0 || table.Holds(0x40) {
		t.Fatal("a retired binding held a key")
	}
	if table.Key(7) != 0 || table.Holds(0) || !table.repeated || table.err != nil {
		t.Fatalf("a zero key or a repeated key is unkeyed: %+v", table)
	}
}

func castFlightFixture(spellHolder bool) (*SnapshotSAVDocument, *currentActionData) {
	u54 := make([]byte, 4)
	binary.LittleEndian.PutUint32(u54, 0xd)
	caster := keyedRecord("Unit", 0x700001)
	caster.Values = append(caster.Values, sav.DocumentValueData{Name: "U5C", Value: 0x700002}, sav.DocumentValueData{Name: "U60", Value: 3},
		sav.DocumentValueData{Name: "U61", Value: 4}, sav.DocumentValueData{Name: "U64", Value: 0x900})
	caster.Raw = []sav.DocumentRawData{{Name: "U54", Bytes: u54}}
	caster.RefSlots = []sav.DocumentRefsData{{Name: "Spells", Objects: []archiveIndex{4}}}
	objects := []sav.DocumentRecordData{caster, keyedRecord("Unit", 0x700002), keyedRecord("Unit", 0x700003),
		{Class: "Spell", Values: []sav.DocumentValueData{{Name: "This", Value: 0x900}}}}
	if spellHolder {
		objects = append(objects, sav.DocumentRecordData{Class: "Spell", Values: []sav.DocumentValueData{{Name: "This", Value: 0x700002}}})
	}
	state := &SnapshotSAVDocument{Document: &sav.DocumentData{Objects: objects}, Actors: []SnapshotSAVActor{
		{EntityID: 1, ObjectIndex: 1}, {EntityID: 2, ObjectIndex: 2}, {EntityID: 3, ObjectIndex: 3}}}
	data := &currentActionData{}
	data.Actions.Books = []sim.BookContinuation{{Caster: 1, Target: 3, Spell: 2, Phase: sim.BookPhaseApproach - 1}}
	return state, data
}

// A cast in flight names its target by the key every other reader resolves:
// a key another archive object holds names no actor.
func TestCastFlightTargetKeyFollowsTheAmbiguityRule(t *testing.T) {
	state, data := castFlightFixture(false)
	if err := readCurrentCastFlights(state, data); err != nil {
		t.Fatal(err)
	}
	if f := data.Actions.Books[0].Flight; f == nil || f.Target != 2 || f.Spell != 1 {
		t.Fatalf("a unique target key gave %+v", f)
	}
	state, data = castFlightFixture(true)
	if err := readCurrentCastFlights(state, data); err != nil {
		t.Fatal(err)
	}
	if f := data.Actions.Books[0].Flight; f != nil {
		t.Fatalf("an ambiguous target key gave %+v", f)
	}
}

// The action importer resolves a requested victim by the same rule: a key
// another archive object holds names no victim.
func TestActorActionVictimKeyFollowsTheAmbiguityRule(t *testing.T) {
	state := pendingVictimOriginalDocument()
	state.Document.Objects = append(state.Document.Objects, sav.DocumentRecordData{Class: "Spell", Values: []sav.DocumentValueData{{Name: "This", Value: 0x700003}}})
	w := pendingVictimWorld(t)
	if err := importSavedActorActions(&Mission{World: w}, state); err != nil {
		t.Fatal(err)
	}
	if actor := pendingVictimEntity(t, w, 1); actor.HasPendingAttackTarget {
		t.Fatalf("an ambiguous victim key resolved: %+v", actor)
	}
}

// A retired binding holds no key at the pursuit writer: its identity is not
// written for a victim and names no actor.
func TestPursuitWriterKeysLeaveRetiredActorsOut(t *testing.T) {
	state := &SnapshotSAVDocument{Document: &sav.DocumentData{World: &sav.DocumentWorldData{}, Objects: []sav.DocumentRecordData{keyedRecord("Unit", 0x61), keyedRecord("Unit", 0x62)}},
		Actors: []SnapshotSAVActor{{EntityID: 1, ObjectIndex: 1}, {EntityID: 2, ObjectIndex: 2, Retired: true}}}
	table := savedActorKeysOf(state)
	if table.Key(1) != 0x61 || !table.Holds(0x61) || table.Key(2) != 0 || table.Holds(0x62) {
		t.Fatal("the writer's key table disagrees with the importers' retired rule")
	}
}

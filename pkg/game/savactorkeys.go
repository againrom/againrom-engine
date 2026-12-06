package game

import (
	"fmt"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// savedActorKeys is the one table of a SAV document's bound actors and their
// Identity keys, in both directions.
//
// Retired rule: a retired binding holds no key, either way.
// Ambiguity rule: a key resolves to an actor only when exactly one bound actor
// holds it and no other archive object (This or Identity) and not the terrain
// holds it; otherwise it resolves to nothing. Key 0 names no actor.
// Key reads the actor's own Identity and Holds asks whether an actor holds a
// key, whether or not that key is ambiguous.
type savedActorKeys struct {
	identity  map[sim.EntityID]uint32
	actor     map[uint32]sim.EntityID
	ambiguous map[uint32]bool
	// repeated is that a live actor holds no key or shares one with another.
	repeated bool
	// err is an actor record that cannot be read as a binding.
	err error
}

// newSavedActorKeys reads each bound actor's Identity from objects once.
func newSavedActorKeys(bound []SnapshotSAVActor, objects []sav.DocumentRecordData, terrain uint32) *savedActorKeys {
	t := &savedActorKeys{
		identity:  make(map[sim.EntityID]uint32, len(bound)),
		actor:     make(map[uint32]sim.EntityID, len(bound)),
		ambiguous: map[uint32]bool{},
	}
	for _, b := range bound {
		if b.Retired {
			continue
		}
		if b.ObjectIndex == 0 || int(b.ObjectIndex) > len(objects) {
			t.err = fmt.Errorf("saved actor %d has an invalid original binding", b.EntityID)
			continue
		}
		key, err := savedStructureValue(&objects[b.ObjectIndex-1], "Identity")
		if err != nil {
			t.err = err
			continue
		}
		if key == 0 {
			t.repeated = true
			continue
		}
		if prior, exists := t.actor[key]; exists && prior != b.EntityID {
			t.ambiguous[key] = true
			t.repeated = true
		}
		t.actor[key] = b.EntityID
		t.identity[b.EntityID] = key
	}
	owner := make(map[uint32]int, len(objects))
	for i := range objects {
		for _, value := range objects[i].Values {
			if value.Name != "This" && value.Name != "Identity" {
				continue
			}
			if prior, exists := owner[value.Value]; value.Value != 0 && exists && prior != i {
				t.ambiguous[value.Value] = true
			}
			owner[value.Value] = i
		}
	}
	if _, exists := t.actor[terrain]; exists {
		t.ambiguous[terrain] = true
	}
	return t
}

// savedActorKeysOf builds the table of a document's own bindings.
func savedActorKeysOf(state *SnapshotSAVDocument) *savedActorKeys {
	terrain := uint32(0)
	if state.Document.World != nil {
		terrain = state.Document.World.TerrainIdentity
	}
	return newSavedActorKeys(state.Actors, state.Document.Objects, terrain)
}

// Key is the Identity of a bound, live actor, or 0.
func (t *savedActorKeys) Key(id sim.EntityID) uint32 { return t.identity[id] }

// Holds reports whether a bound, live actor holds key.
func (t *savedActorKeys) Holds(key uint32) bool {
	_, ok := t.actor[key]
	return ok && key != 0
}

// Resolve is the actor key names, when the ambiguity rule lets it.
func (t *savedActorKeys) Resolve(key uint32) (sim.EntityID, bool) {
	id, ok := t.actor[key]
	if !ok || key == 0 || t.ambiguous[key] {
		return 0, false
	}
	return id, true
}

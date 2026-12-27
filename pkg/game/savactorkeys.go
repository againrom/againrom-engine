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
	actor     savedActorNames
	ambiguous map[uint32]bool
	objects   []sav.DocumentRecordData
	// classed indexes the archive's Identity keys by class, built on first use.
	classed map[savedClassKey][]archiveIndex
	// repeated is that a live actor holds no key or shares one with another.
	repeated bool
	// err is an actor record that cannot be read as a binding.
	err error
}

// newSavedActorKeys reads each bound actor's Identity from objects once.
func newSavedActorKeys(bound []SnapshotSAVActor, objects []sav.DocumentRecordData, terrain uint32) *savedActorKeys {
	t := &savedActorKeys{
		identity:  make(map[sim.EntityID]uint32, len(bound)),
		actor:     make(savedActorNames, len(bound)),
		ambiguous: map[uint32]bool{},
		objects:   objects,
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
		t.identity[b.EntityID] = 0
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
		t.actor.bind(key, b.EntityID)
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

// savedActorNames maps an Identity key to an actor. The one tie rule of the
// plain maps: the last actor bound to a key wins, and key 0 names no actor.
type savedActorNames map[uint32]sim.EntityID

func (n savedActorNames) bind(key uint32, id sim.EntityID) {
	if key != 0 {
		n[key] = id
	}
}

func (n savedActorNames) bindDead(dead []sim.OriginalDeadRecord) {
	for _, d := range dead {
		n.bind(d.Source.Identity, d.ID)
	}
}

// NamesWithBodies adds the dead actors' source keys; a dead actor wins.
func (t *savedActorKeys) NamesWithBodies(dead []sim.OriginalDeadRecord) savedActorNames {
	names := make(savedActorNames, len(t.actor)+len(dead))
	for key, id := range t.actor {
		names.bind(key, id)
	}
	names.bindDead(dead)
	return names
}

// BodyNames is the dead actors' source keys no bound actor holds.
func (t *savedActorKeys) BodyNames(dead []sim.OriginalDeadRecord) savedActorNames {
	names := savedActorNames{}
	for _, d := range dead {
		if !t.Holds(d.Source.Identity) {
			names.bind(d.Source.Identity, d.ID)
		}
	}
	return names
}

// Targets is each actor's key: source bindings, then bound actors, then dead.
func (t *savedActorKeys) Targets(entities []sim.Entity, dead []sim.OriginalDeadRecord) map[sim.EntityID]uint32 {
	targets := make(map[sim.EntityID]uint32, len(entities)+len(t.identity)+len(dead))
	for _, e := range entities {
		if e.SourceBinding.Class != 0 {
			targets[e.ID] = e.SourceBinding.Identity
		}
	}
	for id, key := range t.identity {
		targets[id] = key
	}
	for _, d := range dead {
		targets[d.ID] = d.Source.Identity
	}
	return targets
}

type savedClassKey struct {
	class string
	key   uint32
}

// Object is the last 1-based archive index of a class holding key, and how many do.
func (t *savedActorKeys) Object(class string, key uint32) (archiveIndex, int) {
	if t.classed == nil {
		t.classed = map[savedClassKey][]archiveIndex{}
		for i := range t.objects {
			if k, err := savedStructureValue(&t.objects[i], "Identity"); err == nil {
				ck := savedClassKey{t.objects[i].Class, k}
				t.classed[ck] = append(t.classed[ck], archiveIndex(i+1))
			}
		}
	}
	found := t.classed[savedClassKey{class, key}]
	if len(found) == 0 {
		return 0, 0
	}
	return found[len(found)-1], len(found)
}

// savedRecordKeys is each actor's Identity from its 1-based object index.
func savedRecordKeys(doc *sav.DocumentData, objects map[sim.EntityID]archiveIndex) map[sim.EntityID]uint32 {
	bound := make([]SnapshotSAVActor, 0, len(objects))
	for id, idx := range objects {
		bound = append(bound, SnapshotSAVActor{EntityID: id, ObjectIndex: idx})
	}
	return newSavedActorKeys(bound, doc.Objects, 0).identity
}

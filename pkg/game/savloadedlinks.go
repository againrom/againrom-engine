package game

import (
	"bytes"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

// The order words an actor's action links were saved with. While the written
// words are the ones the loaded record holds, the actor has run no order the
// World writes, and its links stand as LOAD read them.
var (
	loadedOrderRaw    = []string{"U50", "U54", "U58"}
	loadedOrderValues = []string{"U6C", "U136"}
)

// keepLoadedActionLinks writes each action link U5C, U60 and U61 of a
// living actor that the World does not hold as its loaded record holds it.
// LOAD maps U5C through the archive identity map and keeps U60 and U61 raw
// (SAV-1262). The World holds U5C while it runs a target, all three while it
// runs a pending order, and U60 and U61 in a native basis. U5C is renamed to
// the key its target has in this document: an actor by its entity's written
// key, a dead actor by its record, and 0 for a target the document does not
// hold. U64 is the Spell the World holds, not the loaded one: a cast in
// recovery needs it before sealCastSources.
func keepLoadedActionLinks(state, loaded *SnapshotSAVDocument, world *sim.World, entities []sim.Entity, e sim.Entity, r *sav.DocumentRecordData, targetHeld bool) {
	source, tookTarget := loadedActorRecord(loaded, e.ID, r.Class)
	if source == nil || !sameLoadedOrderWords(r, source) {
		return
	}
	value := func(name string) uint32 {
		v, _ := savedStructureValue(source, name)
		return v
	}
	if key, _ := savedStructureValue(r, "U5C"); key == 0 && !targetHeld && !tookTarget {
		key = loadedActorLinkKey(state, loaded, world, entities, value("U5C"))
		if key == 0 {
			key = loadedBodyReference(state, loaded, r, "U5C")
		}
		savedObjectSetValue(r, "U5C", key)
	}
	if e.PendingOrder.Kind != sim.PendingNone {
		return
	}
	if !e.NativeBasis.ScalarIsKnown(sim.ScalarU60) {
		savedObjectSetValue(r, "U60", value("U60"))
	}
	if !e.NativeBasis.ScalarIsKnown(sim.ScalarU61) {
		savedObjectSetValue(r, "U61", value("U61"))
	}
	savedObjectSetValue(r, "U64", bookSpellKey(state.Document, r, world.HeldSpells()[e.ID]))
}

// loadedActorRecord is the loaded record the entity was restored from, and
// whether LOAD gave the entity that record's U5C as its target.
func loadedActorRecord(loaded *SnapshotSAVDocument, id sim.EntityID, class string) (*sav.DocumentRecordData, bool) {
	if loaded == nil || loaded.Document == nil {
		return nil, false
	}
	for _, a := range loaded.Actors {
		if a.EntityID == id && a.ObjectIndex != 0 && int(a.ObjectIndex) <= len(loaded.Document.Objects) {
			if source := &loaded.Document.Objects[a.ObjectIndex-1]; source.Class == class {
				return source, a.tookTarget
			}
			return nil, false
		}
	}
	return nil, false
}

func sameLoadedOrderWords(r, source *sav.DocumentRecordData) bool {
	raw := func(record *sav.DocumentRecordData, name string) []byte {
		b, err := savedRawField(record, name, -1, savedRawRule{first: true})
		if err != nil {
			return nil
		}
		return b
	}
	for _, name := range loadedOrderRaw {
		if a, b := raw(r, name), raw(source, name); a == nil || !bytes.Equal(a, b) {
			return false
		}
	}
	for _, name := range loadedOrderValues {
		a, errA := savedStructureValue(r, name)
		b, errB := savedStructureValue(source, name)
		if errA != nil || errB != nil || a != b {
			return false
		}
	}
	a, b := raw(r, "U158"), raw(source, "U158")
	return len(a) > 9 && len(b) > 9 && a[8] == b[8] && a[9] == b[9]
}

// loadedActorLinkKey is the written key of the actor the loaded Identity key
// names: the written key of the entity restored from that record, or the
// Identity of the dead record the World restored from it; otherwise 0.
func loadedActorLinkKey(state, loaded *SnapshotSAVDocument, world *sim.World, entities []sim.Entity, key uint32) uint32 {
	if key == 0 {
		return 0
	}
	for _, d := range world.OriginalDeadActors() {
		if d.Source.Identity != key {
			continue
		}
		root, err := currentDeadSourceRoot(state, d)
		if err != nil || root == nil {
			return 0
		}
		written, _ := savedStructureValue(root, "Identity")
		return written
	}
	index := archiveIndex(0)
	for i := range loaded.Document.Objects {
		if id, err := savedStructureValue(&loaded.Document.Objects[i], "Identity"); err == nil && id == key {
			if index != 0 {
				return 0
			}
			index = archiveIndex(i + 1)
		}
	}
	if index == 0 {
		return 0
	}
	target := sim.EntityID(0)
	for _, a := range loaded.Actors {
		if a.ObjectIndex == index {
			target = a.EntityID
		}
	}
	if target == 0 && loaded.GroupBindings != nil {
		for _, m := range loaded.GroupBindings.Members {
			if m.Bound && m.ObjectIndex == index {
				target = m.EntityID
			}
		}
	}
	if target == 0 {
		return 0
	}
	written, err := savedCurrentOrderActorKey(state, world, entities, target)
	if err != nil {
		return 0
	}
	return written
}

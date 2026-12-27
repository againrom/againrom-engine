package game

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
)

// buryRecord moves record r of doc from its group to the dead list as a
// corpse of decay stage 4.
func buryRecord(t *testing.T, doc *sav.DocumentData, r *sav.DocumentRecordData) {
	t.Helper()
	object := archiveIndex(0)
	for i := range doc.Objects {
		if &doc.Objects[i] == r {
			object = archiveIndex(i + 1)
		}
	}
	for i := range doc.Objects {
		p := &doc.Objects[i]
		for j := range p.Groups {
			refs, ok := savedObjectRefs(&p.Groups[j], "Actors")
			if at := slices.Index(refs, object); ok && at >= 0 {
				mustSetRefs(&p.Groups[j], "Actors", slices.Delete(slices.Clone(refs), at, at+1))
				mustSetCount(&p.Groups[j], "Actors", uint32(len(refs)-1))
				mustSetCount(p, "Actors", mustCountValue(p, "Actors")-1)
			}
		}
	}
	doc.DeadActors = append(doc.DeadActors, object)
	mustSetValue(r, "Stage", 4)
	mustSetValue(r, "Health", uint32(uint16(0xffff-75)))
	mustSetValue(r, "U6C", 0)
	for i := range doc.World.Cells {
		if key := quietValue(t, r, "Identity"); doc.World.Cells[i].GroundActor == key {
			doc.World.Cells[i].GroundActor = 0
		}
	}
}

// A corpse the dead list of a mission file holds keeps its whole command
// through LOAD and SAVE, its reference keyed by the record it names
// (R2-ENGINE-209, R2-ENGINE-541); one no map unit places has no actor.
func TestSecondCorpseKeepsItsLoadedCommand(t *testing.T) {
	for _, tc := range []struct {
		name   string
		placed bool
	}{{"a map unit's", true}, {"a body without a map unit", false}} {
		t.Run(tc.name, func(t *testing.T) {
			c := secondCommandMission()
			var want []byte
			f, app := secondCommandLoad(t, c, func(doc *sav.DocumentData) {
				r := secondCreatureRecord(t, doc)
				want = corpseCommand(secondCommandBlock(r), quietValue(t, secondKnightRecord(t, doc, 8), "Identity"))
				if !tc.placed {
					mustSetValue(r, "T08", 0)
				}
				buryRecord(t, doc, r)
			})
			if dead := f.live.world.OriginalDeadActors(); len(dead) != 1 || dead[0].Current.Stage != 4 {
				t.Fatalf("the World's dead bodies are %+v, want the corpse of stage 4", dead)
			}
			raw := secondPageSave(t, f, app)
			checkCorpseCommand(t, "the records' SAVE", raw, want)
			again, againApp := casterLoad(t, c, raw)
			checkCorpseCommand(t, "the engine document's SAVE", secondPageSave(t, again, againApp), want)
		})
	}
}

// corpseCommand fills a command block with its own value at each byte, no
// reference but the attack target's key, and answers it.
func corpseCommand(b []byte, key uint32) []byte {
	for at := range b {
		b[at] = byte(at*7 + 1)
	}
	for _, at := range []int{0x0c, 0x10, 0x18, 0x20, 0x28, 0x30, 0x68, 0x94} {
		binary.LittleEndian.PutUint32(b[at:], 0)
	}
	binary.LittleEndian.PutUint32(b[0x0c:], key)
	return bytes.Clone(b)
}

// checkCorpseCommand: the file's one dead record holds want, its target the
// key of guard 8's record.
func checkCorpseCommand(t *testing.T, name string, raw, want []byte) {
	t.Helper()
	doc := checkSecondMissionFile(t, raw, 10)
	if len(doc.DeadActors) != 1 || doc.DeadActors[0] == 0 {
		t.Fatalf("%s: the dead list is %v, want one record", name, doc.DeadActors)
	}
	want = bytes.Clone(want)
	binary.LittleEndian.PutUint32(want[0x0c:], quietValue(t, secondKnightRecord(t, &doc, 8), "Identity"))
	if got := secondCommandBlock(&doc.Objects[doc.DeadActors[0]-1]); !bytes.Equal(got, want) {
		t.Fatalf("%s: the corpse's command is\n% x, want\n% x", name, got, want)
	}
}

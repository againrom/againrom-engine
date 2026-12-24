package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// The companion of the line's record is tried first (DIV-3150); without him
// the first passer of the original's live-actor map answers, and a body that
// has only fallen is still one (DLG-ORDER-085, DLG-PARTY-087).
func TestSpeakerIsTheOriginalsFirstPasser(t *testing.T) {
	world, err := sim.NewScriptedWorld(1, sim.Bounds{Width: 4, Height: 4}, sim.ModeCanonical, nil, []sim.Entity{
		{ID: 1, HP: 1, MaxHP: 1, TypeID: sim.HumanTypeID},
		{ID: 2, HP: 0, MaxHP: 1, TypeID: sim.HumanTypeID, Decay: sim.DecayFallen, X: 1},
		{ID: 16, HP: 1, MaxHP: 1, TypeID: sim.HumanTypeID, X: 2},
		{ID: 17, HP: 0, MaxHP: 1, TypeID: sim.HumanTypeID, Decay: sim.DecayBones, X: 3},
	}, nil)
	if err != nil {
		t.Fatalf("NewScriptedWorld: %v", err)
	}
	mw := &mapWorld{world: world}
	actors := []speakerActor{{id: 1, hero: true, npc: 30}, {id: 2, hero: true}, {id: 16, hero: true, npc: 23}, {id: 17, hero: true}}
	rec := data.NPCFace{Tokens: data.NPCTokens(data.NPCTokenHero)}
	cast := newSpeakerCast(nil, &speakerWorld{actors: actors, alive: mw.entityAlive})
	if a, ok := cast.resolveNPC(23, rec); !ok || a.id != 16 {
		t.Errorf("speaker of record 23 = %d/%v, want its companion 16", a.id, ok)
	}
	// Buckets: ids 1 and 2 in bucket 0, newest first; 16 and 17 in bucket 1.
	if a, ok := cast.resolveNPC(25, rec); !ok || a.id != 2 {
		t.Errorf("speaker without the companion = %d/%v, want the fallen unit 2", a.id, ok)
	}
	if mw.entityAlive(17) {
		t.Error("a body at the bone stage still answers")
	}
	// The bucket is the runtime id's: under 17 and 1 the units 1 and 2 stand in
	// buckets 1 and 0, and under 5 and 1 both in bucket 0, the newer first.
	// Where the order of entry is known it decides inside a bucket.
	for _, c := range []struct {
		first uint32
		place map[sim.EntityID]int
		want  sim.EntityID
	}{{17, nil, 2}, {5, nil, 1}, {5, map[sim.EntityID]int{1: 1, 2: 2}, 2}, {17, map[sim.EntityID]int{1: 2, 2: 1}, 2}} {
		keys := map[sim.EntityID]uint32{1: c.first, 2: 1, 16: 40}
		cast := newSpeakerCast(nil, &speakerWorld{actors: actors, alive: mw.entityAlive, place: c.place, key: func(id sim.EntityID) uint32 { return keys[id] }})
		if a, ok := cast.resolve(rec); !ok || a.id != c.want {
			t.Errorf("unit 1 under id %d: speaker %d/%v, want %d", c.first, a.id, ok, c.want)
		}
	}
}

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
}

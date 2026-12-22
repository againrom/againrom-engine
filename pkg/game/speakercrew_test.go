package game

import (
	"image"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A siege engine's record shows the engine's picture, and no person answers it.
func TestSiegeCrewSpeakerShowsItsOwnPictureNotALivePerson(t *testing.T) {
	engine := image.NewRGBA(image.Rect(0, 0, 160, 240))
	person := image.NewRGBA(image.Rect(0, 0, 160, 240))
	rec := data.NPCFace{Class: 26, HasClass: true, Tokens: data.NPCTokens(data.NPCTokenPlatoon),
		WindowX: 69, WindowY: 21, HasWindow: true}
	cast := speakerCast{actors: []speakerActor{{id: 1}}, alive: func(sim.EntityID) bool { return true }}
	r := speakerResolver{npcFaces: map[int32]data.NPCFace{1: rec}, cast: cast,
		units:      &terrain.UnitSet{Classes: map[int32]*terrain.UnitClass{26: {Portrait: "Engine"}}},
		portraits:  map[string]*image.RGBA{graphicsPrefix + data.PortraitTierPath("Engine", 1): engine},
		figurePics: map[figureCacheKey]*image.RGBA{{}: person},
	}
	pic, win, ok := r.SpeakerFace(1)
	if !ok || pic != engine || win != ui.NoticeFaceWindow(69, 21) {
		t.Fatalf("speaker face = engine picture %v, window %v, found %v", pic == engine, win, ok)
	}
	if _, ok := cast.resolveNPC(1, rec); ok {
		t.Fatal("a person answers the engine's record")
	}
}

package game

import (
	"image"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Of several people who pass a line's record, the companion of the record
// speaks first (DIV-3150), then the unit the message's own trigger names
// (DIV-7587), then the original's first. Without a matching hire, a mercenary
// kind's record shows the map's first person before the hero
// (DIV-7586).
func TestSpeakerIsWhomTheMessageIsAbout(t *testing.T) {
	m, err := alm.Open(synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Type7Payload: areaScript(
		[]scriptNode{{label: "talk", opcode: 2, id: 1, values: []uint32{4}, tags: []uint32{1}},
			{label: "other", opcode: 2, id: 2, values: []uint32{5}, tags: []uint32{1}}},
		[]scriptNode{{label: "alive", opcode: 5, id: 1, values: []uint32{57}, tags: []uint32{4}},
			{label: "zero", opcode: 0x10002, id: 2, values: []uint32{62}, tags: []uint32{1}},
			{label: "alive", opcode: 5, id: 3, values: []uint32{62}, tags: []uint32{4}}},
		[]areaTrigger{{name: "Talk", pairs: [][3]uint32{{1, 2, 1}}, acts: []uint32{1}},
			{name: "Other", pairs: [][3]uint32{{3, 2, 1}}, acts: []uint32{2}}})}))
	if err != nil {
		t.Fatal(err)
	}
	world, err := sim.NewScriptedWorld(1, sim.Bounds{Width: 4, Height: 4}, sim.ModeCanonical, nil, []sim.Entity{
		{ID: 1, HP: 1, MaxHP: 1, TypeID: sim.HumanTypeID, MapUnitID: 57},
		{ID: 2, HP: 1, MaxHP: 1, TypeID: sim.HumanTypeID, MapUnitID: 62, X: 1},
		{ID: 3, HP: 1, MaxHP: 1, TypeID: sim.HumanTypeID, X: 2},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ms := &Mission{Map: m}
	mw := &mapWorld{world: world, mission: &missionNotices{state: ms}}
	face := data.NPCFace{Face: 25, Tokens: npcTokenSet(data.NPCTokenFace)}
	hire := data.NPCFace{Tokens: npcTokenSet(data.NPCTokenPlatoon)}
	actors := []speakerActor{{id: 1, face: 25}, {id: 2, face: 25}, {id: 3, me: true, hero: true, npc: 67, face: 25}}
	for _, c := range []struct {
		name  string
		event int32
		npc   int32
		rec   data.NPCFace
		want  sim.EntityID
	}{
		{"the unit its trigger names", 4, 44, face, 1},
		{"the unit another trigger names", 5, 44, face, 2},
		{"no trigger, the original's first", 6, 44, face, 3},
		{"the companion of the record", 4, 67, face, 3},
		{"a mercenary kind", 6, 4, hire, 1},
		{"a mercenary kind of a message about another", 5, 4, hire, 1},
	} {
		mw.mission.named = ms.messageUnits(c.event)
		cast := newSpeakerCast(nil, &speakerWorld{actors: actors, alive: mw.entityAlive, named: mw.messageNames})
		if a, ok := cast.resolveNPC(c.npc, c.rec); !ok || a.id != c.want {
			t.Errorf("%s: unit %d (%v) speaks, want %d", c.name, a.id, ok, c.want)
		}
	}
}

func TestMissionSpeakerPrefersLivingHireOfNamedType(t *testing.T) {
	party := []mapload.PartyMember{
		{PlayerCharacter: true, StartingHero: true},
		{MercenaryType: 5}, {MercenaryType: 4}, {MercenaryType: 4}, {MercenaryType: 2},
	}
	actors := missionSpeakers(nil, nil, map[sim.EntityID]mapload.PartyMember{1: {}},
		party, []sim.EntityID{2, 3, 16, 5, 6}, []placedEntity{{index: -1, id: 1}})
	dead := map[sim.EntityID]bool{}
	cast := newSpeakerCast(party, &speakerWorld{actors: actors,
		alive: func(id sim.EntityID) bool { return !dead[id] },
		named: func(id sim.EntityID) bool { return id == 1 },
	})
	rec := data.NPCFace{Tokens: npcTokenSet(data.NPCTokenPlatoon)}
	for _, tc := range []struct {
		npc  int32
		want sim.EntityID
	}{
		{4, 5}, {4, 16}, {4, 1}, {3, 1}, {8, 1},
	} {
		a, ok := cast.resolveNPC(tc.npc, rec)
		if !ok || a.id != tc.want {
			t.Fatalf("record %d with dead %v got %d (%v), want %d", tc.npc, dead, a.id, ok, tc.want)
		}
		if tc.want != 1 {
			dead[tc.want] = true
		}
	}
	engine := image.NewRGBA(image.Rect(0, 0, 1, 1))
	cast.picture = func(id sim.EntityID) *image.RGBA {
		if id != 6 {
			t.Fatalf("ballista picture from unit %d", id)
		}
		return engine
	}
	rec.Class, rec.HasClass = 26, true
	r := speakerResolver{cast: cast, npcFaces: map[int32]data.NPCFace{2: rec}}
	if pic, _, ok := r.SpeakerFace(2); !ok || pic != engine {
		t.Fatal("missing live ballista picture")
	}
}

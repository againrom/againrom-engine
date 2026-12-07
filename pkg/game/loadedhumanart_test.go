package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

// TestLoadedHumanWithAHeroClassWordDrawsTheHeroSheetPair pins the one hero-body
// selector of missionAppearanceArt for an actor a LOAD rebuilt: a saved class
// word in 0x21..0x24 (inside the hero band 0x20..0x3f) draws a composed hero
// body on the hero sheet pair (HERO-252, HERO-253), and an actor whose word is
// any other row, a summoned unit among them, keeps the class pair of that row.
func TestLoadedHumanWithAHeroClassWordDrawsTheHeroSheetPair(t *testing.T) {
	const id sim.EntityID = 55
	for _, tc := range []struct {
		word int32
		mage bool
		hero bool
	}{
		{0x21, false, true}, {0x22, false, true}, {0x23, true, true}, {0x24, true, true},
		{0x1f, false, false}, {0x40, false, false}, {5, false, false}, {24, true, false},
	} {
		var worn [sim.EquipSlots]uint16
		worn[0] = appearanceCode(appearRowSword)
		w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
			sim.ModeCanonical, sim.Terrain{},
			[]sim.Entity{{ID: id, X: 3, Y: 3, HP: 10, MaxHP: 10, Class: int32(uint8(tc.word)), TypeID: tc.word}},
			nil, sim.Relations{}, nil, []sim.Stock{{ID: id, Equipped: worn}})
		if err != nil {
			t.Fatal(err)
		}
		set, bodies := appearanceUnits()
		rowClass := &terrain.UnitClass{Name: "row class"}
		set.Classes[tc.word] = rowClass
		ms := &Mission{Number: 40, Map: worldFixtureMap(), World: w,
			Start: mapload.Start{Roster: map[sim.EntityID]mapload.PartyMember{id: {
				ID: "join:55", Class: int32(uint8(tc.word)), Mage: tc.mage, WeaponMaterialized: true,
			}}}}
		src := missionSource{HeroPictureAddress: appearanceBodyListBytes()}
		list, _ := ReadBodyList(src)
		got := missionAppearanceArt(ms, set, list, src, nil)[id]
		isBody := false
		for _, b := range bodies {
			isBody = isBody || got == b
		}
		switch {
		case tc.hero && !isBody:
			t.Errorf("class word %#x draws %v, want a hero body of the hero sheet pair", tc.word, got)
		case !tc.hero && got != rowClass:
			t.Errorf("class word %#x draws %v, want its class pair", tc.word, got)
		}
	}
}

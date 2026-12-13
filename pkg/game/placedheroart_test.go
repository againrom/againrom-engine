package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/sim"
)

func TestHeroCorpseFollowsMemberWithSharedEquipment(t *testing.T) {
	src := missionSource{}
	for _, body := range []data.HeroBody{data.BodySwordsman, data.BodyUnarmed, data.BodyMageStaff} {
		src[graphicsPrefix+data.HeroSheetPath(data.HeroDirHeroes, body)] = regCurSheet256()
	}
	list := data.NewBodyList(data.BodyUnarmed, data.BodySwordsman)
	var worn [sim.EquipSlots]uint16
	worn[0] = appearanceCode(appearRowSword)
	worn[data.HeroArmourSlot-1] = appearanceCode(1)
	for _, mage := range []bool{false, true} {
		w := heroAppearanceWorld(t, []sim.Entity{
			{ID: 1, X: 3, Y: 3, HP: 10, MaxHP: 10, TypeID: sim.HeroTypeID(mage, false)},
			{ID: 2, X: 5, Y: 5, HP: 10, MaxHP: 10, TypeID: sim.HeroTypeID(!mage, false)},
		}, []sim.Stock{{ID: 1, Equipped: worn}, {ID: 2, Equipped: worn}})
		set := &terrain.UnitSet{Classes: map[int32]*terrain.UnitClass{
			1: {Name: "unarmed"}, 3: {Name: "swordsman"}, 24: {Name: "mage_st"},
		}}
		ms := &Mission{World: w, Party: []mapload.PartyMember{{Mage: mage}},
			Start: mapload.Start{IDs: []sim.EntityID{1}, Roster: map[sim.EntityID]mapload.PartyMember{2: {Mage: !mage}}}}
		canonicalizePartyAppearance(ms, set, src, list)
		art := missionAppearanceArt(ms, set, list, src, nil)
		for i, isMage := range []bool{mage, !mage} {
			id := sim.EntityID(i + 1)
			want := "unarmed"
			if isMage {
				want = "mage_st"
			}
			got := art[id]
			if got == nil || got.Name != "swordsman" || got.Corpse == nil {
				t.Fatalf("hero %d: missing swordsman or corpse, got %+v", id, got)
			}
			if got.Corpse.Name != want {
				t.Fatalf("party mage %v, hero %d: fell as %s, want %s", mage, id, got.Corpse.Name, want)
			}
		}
	}
}

func TestKilledPlacedHeroKeepsPCBodyBindingThroughDecay(t *testing.T) {
	const id sim.EntityID = 55
	var worn [sim.EquipSlots]uint16
	worn[0] = appearanceCode(appearRowSword)
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH},
		sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: id, X: 3, Y: 3, HP: 10, MaxHP: 10, Class: 3, TypeID: sim.HeroTypeID(false, false)}},
		nil, sim.Relations{}, nil, []sim.Stock{{ID: id, Equipped: worn}})
	if err != nil {
		t.Fatal(err)
	}
	set, bodies := appearanceUnits()
	set.Classes[1] = &terrain.UnitClass{Name: "unarmed"}
	set.Classes[3] = &terrain.UnitClass{Name: "swordsman"}
	ms := &Mission{Number: 40, Map: worldFixtureMap(), World: w,
		Start: mapload.Start{Roster: map[sim.EntityID]mapload.PartyMember{id: {
			ID: "npc:25", Body: string(data.BodySwordsman), BodyDir: data.HeroDirHeroes,
			Class: 3, WeaponMaterialized: true,
		}}}}
	src := missionSource{HeroPictureAddress: appearanceBodyListBytes()}
	mw := openMission(ms, nil, set, worldFixtureViewer(t, ms.Map), src, nil, nil)
	want := bodies[data.HeroBodyKey(data.HeroDirHeroesLight, data.BodySwordsman)]
	if mw.art[id] != want {
		t.Fatal("living placed Hero does not use its PC resource")
	}
	if err := w.HeadlessDamage(id, 21); err != nil {
		t.Fatal(err)
	}
	check := func(stage string) {
		t.Helper()
		if got := missionAppearanceArt(ms, set, data.NewBodyList(data.BodyUnarmed, data.BodySwordsman), src, nil)[id]; got != want {
			t.Fatalf("%s restored binding=%p, want original PC resource %p", stage, got, want)
		}
	}
	check("fallen")
	for i := 0; i < 40; i++ {
		mw.tick()
	}
	e, exists := w.Entity(id)
	slots, equipped := w.Equipped(id)
	if !exists || e.Decay < sim.DecayBones || !equipped || slots[0] != 0 || len(w.Sacks()) == 0 {
		t.Fatalf("looted corpse control not reached: entity=%+v slots=%v equipped=%v", e, slots, equipped)
	}
	check("looted corpse")
}

package game

import (
	"reflect"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

var townPotionShapes = []struct {
	name   string
	effect sim.ItemEffect
}{
	{"Body", sim.ItemEffect{Kind: 2, Operand: 3}},
	{"Reaction", sim.ItemEffect{Kind: 4, Operand: 3}},
	{"Mind", sim.ItemEffect{Kind: 3, Operand: 3}},
	{"Spirit", sim.ItemEffect{Kind: 5, Operand: 3}},
	{"Healing", sim.ItemEffect{Kind: 6, Operand: 50}},
	{"Mana", sim.ItemEffect{Kind: 9, Operand: 50}},
	{"Health Regeneration", sim.ItemEffect{Kind: 8, Mode: 1, Operand: 100 | 960<<16}},
	{"Mana Regeneration", sim.ItemEffect{Kind: 11, Mode: 1, Operand: 100 | 960<<16}},
	{"Absorption", sim.ItemEffect{Kind: 16, Mode: 1, Operand: 50 | 480<<16}},
}

// townPotionMember is a wounded mage, as an original SAV can hold.
func townPotionMember(m *mapload.PartyMember, table *mapload.Table) {
	costs := table.TerrainCostTable()
	table.TerrainCosts = &costs
	m.ID, m.Name, m.StartingHero, m.PlayerCharacter = "hero", "Hero", true, true
	m.Mage, m.Profile = true, data.Profile{HealthColumn: true, ManaColumn: true}
	m.Hero = data.NewHero(data.Spread{Body: 25, Reaction: 25, Mind: 25, Spirit: 25}, 1)
	m.Saved = &mapload.Saved{HP: 17, MaxHP: 257, Mana: 19, MaxMana: 113}
}

func checkTownDrink(t *testing.T, want, got mapload.PartyMember, table *mapload.Table) {
	t.Helper()
	if got.Hero != want.Hero || got.KnownSpells != want.KnownSpells || !reflect.DeepEqual(got.Profile, want.Profile) {
		t.Fatalf("hero after drink %+v, want %+v", got.Hero, want.Hero)
	}
	d, hp, mp := mapload.PartyDisplayWithTable(got, table)
	base, _, _ := mapload.PartySpawnWithTable(want, table)
	if hp != want.Saved.HP || mp != want.Saved.Mana || d.HealthMax != want.Saved.MaxHP || d.ManaMax != want.Saved.MaxMana {
		t.Fatalf("pools %d/%d %d/%d want %+v", hp, d.HealthMax, mp, d.ManaMax, want.Saved)
	}
	if e := want.PotionEffect; e != nil {
		a := got.PotionEffect
		if a == nil || a.Kind != e.Kind || a.Mode != e.Mode || a.Magnitude != e.Magnitude || a.Remaining != e.Remaining {
			t.Fatalf("effect %+v want %+v", a, e)
		}
		switch e.Kind {
		case sim.EffectHealthRegeneration:
			base.HealthRegeneration += e.Magnitude
		case sim.EffectManaRegeneration:
			base.ManaRegeneration += e.Magnitude
		case sim.EffectAbsorption:
			base.Combat.Absorption += e.Magnitude
		}
	} else if got.PotionEffect != nil {
		t.Fatalf("instant drink left %+v", got.PotionEffect)
	}
	if d.HealthRegeneration != base.HealthRegeneration || d.ManaRegeneration != base.ManaRegeneration || d.Combat.Absorption != base.Combat.Absorption {
		t.Fatalf("town modifiers %+v want %+v", d, base)
	}
}

func TestTownPotionAppliesOnce(t *testing.T) {
	for _, shape := range townPotionShapes {
		for _, topology := range []bool{false, true} {
			for _, route := range []string{"pack", "table", "merchant table", "shelf"} {
				name := shape.name + "/" + route + map[bool]string{false: "/values", true: "/city objects"}[topology]
				t.Run(name, func(t *testing.T) {
					f, s := shopRoom(t, nil)
					f.Town.open = true
					townPotionMember(&f.Carried[0], f.Table)
					potion := sim.ItemInstance{Code: 0xe08, Kind: 3, Price: 10, Effects: []sim.ItemEffect{shape.effect}}
					if route == "pack" {
						cityShopSetTestPack(t, f, 0, sim.StackItem(potion, 1))
					} else {
						cityShopSetTestPack(t, f, 0)
					}
					if topology {
						cityShopGraph(t, f)
					}
					s.shopChosen = 2
					f.Shop.shelves[ShelfMagic] = []ShopItem{shopItemFromInstance(potion, 1)}
					f.Shop.table = nil
					if route == "table" || route == "merchant table" {
						f.Shop.table = []ShopPlace{{ShopItem: shopItemFromInstance(potion, 1), Mine: route == "table"}}
					}
					before := mapload.CloneParty(f.Carried)[0]
					var gain [4]int32
					if k := shape.effect.Kind; k >= 2 && k <= 5 {
						gain[map[uint8]int{2: 0, 4: 1, 3: 2, 5: 3}[k]] = int32(shape.effect.Operand)
					}
					drunk := mapload.CloneParty([]mapload.PartyMember{before})[0]
					drunk.Hero = mapload.PotionHero(before.Hero, gain)
					_, oldHP, oldMP := mapload.PartySpawnWithTable(before, f.Table)
					_, maxHP, maxMP := mapload.PartySpawnWithTable(drunk, f.Table)
					if maxHP != oldHP {
						drunk.Saved.MaxHP = maxHP
					}
					if maxMP != oldMP {
						drunk.Saved.MaxMana = maxMP
					}
					switch shape.effect.Kind {
					case 6:
						drunk.Saved.HP += 50
					case 9:
						drunk.Saved.Mana += 50
					case 8, 11, 16:
						kind := map[uint8]sim.EffectKind{8: sim.EffectHealthRegeneration, 11: sim.EffectManaRegeneration, 16: sim.EffectAbsorption}[shape.effect.Kind]
						drunk.PotionEffect = &sim.ActiveEffect{Kind: kind, Mode: sim.EffectDuration, Magnitude: int32(shape.effect.Operand & 65535), Remaining: uint16(shape.effect.Operand >> 16)}
					}
					gold := f.Town.Gold()
					var action ui.TownAction
					switch route {
					case "pack":
						action = s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(0)}, ui.ShopControl{Kind: ui.ShopControlDoll})
					case "table":
						action = s.ShopDrag(ui.ShopControl{Kind: ui.ShopControlTableCell, Index: 0}, ui.ShopControl{Kind: ui.ShopControlDoll})
					case "merchant table":
						action = s.shopEquipFromTable(0)
					case "shelf":
						action = s.shopEquipFromShelf(0)
					}
					paid := 0
					if route == "shelf" || route == "merchant table" {
						paid = int(potion.Price)
					}
					if action.Msg == "" || len(s.shopPackStacks()) != 0 || len(f.Shop.Table()) != 0 || f.Town.Gold() != gold-paid ||
						route == "shelf" && shelfUnits(f.Shop, ShelfMagic) != 0 {
						t.Fatalf("potion not used up: %+v pack %v table %v gold %d->%d", action, s.shopPackStacks(), f.Shop.Table(), gold, f.Town.Gold())
					}
					if gain != ([4]int32{}) && f.Carried[0].Hero == before.Hero {
						t.Fatalf("attribute potion gave no gain: %+v", f.Carried[0].Hero)
					}
					checkTownDrink(t, drunk, f.Carried[0], f.Table)
					if !topology || route != "pack" {
						return
					}
					fresh := cityShopColdLoad(t, f)
					checkTownDrink(t, drunk, fresh.Carried[0], fresh.Table)
					m := &f.Carried[0]
					w, st := townPotionMissionStart(t, fresh.Carried[:1])
					control, cst := townPotionMissionStart(t, []mapload.PartyMember{*m})
					effects := w.ActiveEffects()
					if e := drunk.PotionEffect; e != nil {
						if len(effects) != 1 || effects[0].Target != st.IDs[0] || effects[0].Kind != e.Kind || effects[0].Remaining != e.Remaining || effects[0].Magnitude != e.Magnitude {
							t.Fatalf("next mission effects %+v want %+v", effects, e)
						}
					} else if len(effects) != 0 {
						t.Fatal(effects)
					}
					got, _ := w.Entity(st.IDs[0])
					want, _ := control.Entity(cst.IDs[0])
					if got.HP != drunk.Saved.HP || got.Mana != drunk.Saved.Mana || got.MaxHP != drunk.Saved.MaxHP || got.MaxMana != drunk.Saved.MaxMana || got.HealthRegeneration != want.HealthRegeneration || got.ManaRegeneration != want.ManaRegeneration || got.Absorption != want.Absorption {
						t.Fatalf("next mission actor differs after LOAD: %+v want %+v", got, want)
					}
				})
			}
		}
	}
}

func TestTownPoolsAndPotionRefresh(t *testing.T) {
	f, _ := shopRoom(t, nil)
	f.Town.open = true
	p := &f.Carried[0]
	townPotionMember(p, f.Table)
	p.Saved = nil
	for _, fighter := range []bool{false, true} {
		full := *p
		full.Mage, full.Profile.Fighter, full.Profile.ManaColumn = !fighter, fighter, !fighter
		_, hp, mana := mapload.PartyDisplayWithTable(full, f.Table)
		for _, dose := range townPotionShapes[4:6] {
			got, err := mapload.TownPotionMember(full, sim.ItemInstance{Code: 0xe08, Kind: 3, Effects: []sim.ItemEffect{dose.effect}}, f.Table)
			if err != nil {
				t.Fatal(err)
			}
			if _, h, m := mapload.PartyDisplayWithTable(got, f.Table); h != hp || m != mana || got.PotionEffect != nil {
				t.Fatalf("full pools after %s, fighter %v: %d %d", dose.name, fighter, h, m)
			}
		}
	}
	drink := func(effect sim.ItemEffect) {
		t.Helper()
		next, err := mapload.TownPotionMember(*p, sim.ItemInstance{Code: 0xe08, Kind: 3, Price: 10, Effects: []sim.ItemEffect{effect}}, f.Table)
		if err != nil {
			t.Fatal(err)
		}
		*p = next
	}
	_, hp, mp := mapload.PartyDisplayWithTable(*p, f.Table)
	drink(townPotionShapes[0].effect)
	drink(townPotionShapes[3].effect)
	d, h, m := mapload.PartyDisplayWithTable(*p, f.Table)
	if h != hp || m != mp || d.HealthMax <= h || d.ManaMax <= m {
		t.Fatalf("new maxima filled pools %d/%d %d/%d, started %d %d", h, d.HealthMax, m, d.ManaMax, hp, mp)
	}
	f = cityShopColdLoad(t, f)
	p = &f.Carried[0]
	w, st := townPotionMissionStart(t, f.Carried)
	e, _ := w.Entity(st.IDs[0])
	if e.HP != hp || e.Mana != mp || e.MaxHP != d.HealthMax || e.MaxMana != d.ManaMax {
		t.Fatal("mission lost the gap", e)
	}
	drink(townPotionShapes[4].effect)
	drink(townPotionShapes[5].effect)
	_, h, m = mapload.PartyDisplayWithTable(*p, f.Table)
	if h != min(hp+50, d.HealthMax) || m != min(mp+50, d.ManaMax) {
		t.Fatalf("healing %d mana %d", h, m)
	}
	drink(townPotionShapes[6].effect)
	drink(townPotionShapes[8].effect)
	a, _, _ := mapload.PartyDisplayWithTable(*p, f.Table)
	if effect := p.PotionEffect; effect == nil || effect.Kind != sim.EffectHealthRegeneration || effect.Magnitude != 50 || effect.Remaining != 480 || a.HealthRegeneration != d.HealthRegeneration+50 || a.Combat.Absorption != d.Combat.Absorption {
		t.Fatalf("replacement %+v, sheet %+v", effect, a)
	}
}

func TestTownAttributePotionLimitsAndRefusal(t *testing.T) {
	for _, tc := range []struct {
		classCaps bool
		caps      [4]int32
	}{
		{false, [4]int32{50, 50, 50, 50}},
		{true, [4]int32{46, 48, 50, 52}},
	} {
		for i, shape := range townPotionShapes[:4] {
			for _, room := range []int32{1, 0} {
				f, s := shopRoom(t, nil)
				m := &f.Carried[0]
				townPotionMember(m, f.Table)
				costs := f.Table.TerrainCosts
				f.Table.ClassStatCaps = tc.classCaps
				m.Profile.Female = true
				stats := [4]*int32{&m.Hero.Body, &m.Hero.Reaction, &m.Hero.Mind, &m.Hero.Spirit}
				*stats[i] = tc.caps[i] - room
				want := m.Hero
				var gain [4]int32
				gain[i] = room
				potion := sim.ItemInstance{Code: 0xe08, Kind: 3, Price: 10, Effects: []sim.ItemEffect{shape.effect}}
				cityShopSetTestPack(t, f, 0, sim.StackItem(potion, 1))
				gold := f.Town.Gold()
				a := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(0)})
				if !a.Info || len(s.shopPackStacks()) != 0 || f.Town.Gold() != gold || f.Table.TerrainCosts != costs || f.Carried[0].Hero != mapload.PotionHero(want, gain) {
					t.Fatalf("%s caps %v room %d: %+v hero %+v", shape.name, tc.caps, room, a, f.Carried[0].Hero)
				}
			}
		}
	}
	for _, language := range []string{"english", "russian"} {
		f, s := shopRoom(t, nil)
		s.in.Words.Engine = words.For(language)
		townPotionMember(&f.Carried[0], f.Table)
		f.Carried[0].Saved.HP = 0
		potion := sim.ItemInstance{Code: 0xe08, Kind: 3, Price: 10, Effects: []sim.ItemEffect{townPotionShapes[0].effect}}
		cityShopSetTestPack(t, f, 0, sim.StackItem(potion, 1))
		cityShopGraph(t, f)
		before, gold := mapload.CloneParty(f.Carried), f.Town.Gold()
		a := s.ShopClick(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(0)})
		if a.Info || a.Msg == "" || a.Msg != words.For(language).Text("town.potion.failed") || f.Town.Gold() != gold || !reflect.DeepEqual(f.Carried, before) {
			t.Fatalf("%s: failed drink %+v, gold %d, pack %+v", language, a, f.Town.Gold(), s.shopPackStacks())
		}
	}
}

func townPotionMissionStart(t *testing.T, party []mapload.PartyMember) (*sim.World, mapload.Start) {
	t.Helper()
	w, st, err := mapload.StartMission(townPotionMap(), nil, mapload.DifficultyNormal, party)
	if err != nil {
		t.Fatal(err)
	}
	return w, st
}

func townPotionMap() *alm.Map {
	return &alm.Map{Width: 32, Height: 32, Tiles: make([]uint16, 1024), Overlay: make([]uint8, 1024)}
}

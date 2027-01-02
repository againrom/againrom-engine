package game

import (
	"encoding/binary"
	"reflect"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type maskedShopRows struct{ dbCollection }

func (c maskedShopRows) EntryRaw(i int) []byte {
	if i <= 0 || i >= len(c.dbCollection) || c.dbCollection[i].name == "" {
		return nil
	}
	raw := make([]byte, 2*data.ShopShapes)
	for s := 0; s < data.ShopShapes; s++ {
		binary.LittleEndian.PutUint16(raw[2*s:], 1)
	}
	return raw
}

func shopStockState(s *Shop) [numShopShelves][]ShopItem {
	var out [numShopShelves][]ShopItem
	if s == nil {
		return out
	}
	for k := ShopShelf(0); k < numShopShelves; k++ {
		out[k] = s.Shelf(k)
	}
	return out
}

// A declared successor the registry gives no entry resolves as index 0: the
// party arrives at the town. One with an entry opens as before.
func TestRouteAfterWinUnmappedSuccessorArrivesAtTheTown(t *testing.T) {
	campaign := miniCampaign(t, declaring(10, 20))
	for _, tc := range []struct {
		name     string
		unmapped bool
		open     bool
		want     winRoute
	}{
		{"entry present", false, true, winMission},
		{"no entry, town open", true, true, winTown},
		{"no entry, town not reached", true, false, winMission},
	} {
		s := CampaignSession{Town: NewTown(campaign)}
		if tc.open {
			s.Town.Arrive()
		}
		if got := s.routeAfterWin(campaign, 10, 20, tc.unmapped); got != tc.want {
			t.Errorf("%s: route %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestRegistryMissionStateFollowsTheEntries(t *testing.T) {
	d := &globalMapData{
		Objects:  []globalMapObject{{Valid: true}, {Valid: false}},
		Missions: map[int]int{20: 0, 21: 1, 22: 7},
	}
	for _, tc := range []struct {
		n    int
		want missionState
	}{{20, missionValid}, {21, missionDeclared}, {22, missionDeclared}, {30, missionAbsent}} {
		if _, _, got := d.missionObject(tc.n, -1); got != tc.want {
			t.Errorf("mission %d: state %d, want %d", tc.n, got, tc.want)
		}
	}
	if _, row, state := d.missionObject(30, 0); row != &d.Objects[0] || state != missionAbsent {
		t.Error("an absent entry does not take the default object")
	}
	if _, row, state := (*globalMapData)(nil).missionObject(20, 0); row != nil || state != missionAbsent {
		t.Error("a nil registry holds an entry")
	}
}

// A mod's guest mission always opens directly after the win that leads to it.
func TestGuestMissionOpensDirectlyAfterItsWin(t *testing.T) {
	f := guestFixtureFront(t)
	if _, err := f.SetModMissions(mod.MissionData{Missions: []mod.Mission{guestDecl()}}); err != nil {
		t.Fatal(err)
	}
	g := &guestMission{mission: mod.Mission{Number: 25}}
	s := &winState{id: missionIdentity{guest: true, record: g}}
	if !guestFollows(f, winInput{n: 20}, s) {
		t.Error("the guest mission declared after mission 20 does not follow its win")
	}
}

// The merchant's goods after a loaded mission's win whose successor the map
// does not place: without a shop (the LOAD dropped the stock) and with old
// goods, the win draws fresh goods once and keeps the same party.
func TestSellAfterALoadedWinWithAnUnmappedSuccessor(t *testing.T) {
	for _, keepOld := range []bool{false, true} {
		t.Run(map[bool]string{false: "no shop", true: "old goods"}[keepOld], func(t *testing.T) {
			front := func() (*FrontEnd, *ui.App) {
				f, a := sellCityFront(t)
				campaign := saveCampaign()
				campaign.Auto = map[int]int{10: 20}
				for n, ch := range campaign.Chapters {
					ch.ShopMax = 1000
					campaign.Chapters[n] = ch
				}
				f.Campaign = resolved(campaign, nil)
				f.worldMapCache.begin()
				f.worldMapCache.store(&worldMapAssets{data: &globalMapData{}})
				return f, a
			}
			f, a := front()
			secondBagPotionTable(f)
			cityShopSetTestPack(t, f, 0, sim.FoldItems([]sim.ItemInstance{secondBagWeapon, secondBagArmour})...)
			cityShopGraph(t, f)
			if err := a.OpenMission(f.MissionOpener(10)); err != nil {
				t.Fatal(err)
			}
			raw := skillExport(t, f, true, "win then sell")
			f, a = front()
			open, town, err := f.RestoreOriginal(raw)
			if err != nil || town || open == nil {
				t.Fatalf("mission LOAD: town=%t error=%v", town, err)
			}
			if err := a.OpenMission(open); err != nil {
				t.Fatal(err)
			}
			weaponParams := chargenWeaponParams(data.SkillBlade)
			weaponParams[2] = 10
			armorParams := make([]int32, data.SutableForColumn+1)
			for i := range armorParams {
				armorParams[i] = -1
			}
			armorParams[2], armorParams[4], armorParams[data.SutableForColumn] = 10, 7, 3
			weapons := append(dbCollection(nil), f.Table.Weapons.(dbCollection)...)
			armors := append(dbCollection(nil), f.Table.Armors.(dbCollection)...)
			table := *f.Table
			table.Weapons = maskedShopRows{append(weapons, dbEntry{name: "ShopSword", params: weaponParams})}
			table.Armors = maskedShopRows{append(armors, dbEntry{name: "ShopMail", params: armorParams})}
			f.Table = &table
			f.Town.camp = f.Campaign.Value()
			if p := f.Town.progress; p != nil {
				p.main.shopMax = 1000
			}
			var old [numShopShelves][]ShopItem
			if keepOld {
				oldShop := f.Town.newShop(f.townInstall())
				f.Shop = oldShop
				old = shopStockState(oldShop)
				stocked := false
				for _, shelf := range old {
					stocked = stocked || len(shelf) > 0
				}
				if !stocked {
					t.Fatal("fixture: the old shop holds no goods")
				}
			} else if f.Shop != nil {
				t.Fatal("fixture: the loaded mission holds a shop")
			}
			const shared = uint32(1)
			f.RuntimeServices.Random = random.NewService(random.Session{Seed: 7, Mode: random.Original, Shared: shared})
			// The word the campaign's own link of mission 10 puts into a SAV.
			f.Town.progress.autoGet = 20
			f.live.latchOutcome(sim.OutcomeWon, lossCause{})
			beforeParty := partyIDs(f.live.mission.state.Party)
			list := func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) { return ui.NoticeToMapList, "", nil }
			if dest, line, _ := continueMission(frontTransitions{f}, 10, f.live.mission.state, list)(); dest != ui.NoticeToTown {
				t.Fatalf("the win leads to %d: %s", dest, line)
			}
			after := shopStockState(f.Shop)
			if keepOld && reflect.DeepEqual(after, old) {
				t.Fatal("the win kept the old shop goods")
			}
			stocked := false
			for _, shelf := range after {
				stocked = stocked || len(shelf) > 0
			}
			if !stocked {
				t.Fatal("the win left the shop empty")
			}
			probe := random.NewService(random.Session{Seed: 7, Mode: random.Original, Shared: shared})
			in := f.townInstall()
			in.draw = newShopDraw(arrivedFromMap, nil, func() *random.Stream { return probe.Stream(random.ShopStock) })
			want := shopStockState(f.Town.newShop(in))
			if !reflect.DeepEqual(after, want) || f.Shop.Ceiling() != int32(f.Town.ChapterData().ShopMax) {
				t.Fatal("the win's shop is not one fresh arrival draw at the chapter's ceiling")
			}
			if got, one := f.Random.SharedState(), probe.SharedState(); got != one {
				t.Fatalf("the win drew the shop more than once: stream %d, one draw %d", got, one)
			}
			if !reflect.DeepEqual(partyIDs(f.Carried), beforeParty) {
				t.Fatalf("the win changed the party: %v, was %v", partyIDs(f.Carried), beforeParty)
			}
			s := f.TownScreen().(*townScreen)
			s.room = roomShop
			before := f.Town.Gold()
			for len(mapload.MemberCarriedItems(f.Carried[0], f.Table)) > 0 {
				if staged := s.shopFromPack(0, true); len(f.Shop.Table()) == 0 {
					t.Fatalf("nothing was staged: %q", staged.Msg)
				}
				if action := s.shopSell(); len(f.Shop.Table()) != 0 {
					t.Fatalf("the sale was refused: %q", action.Msg)
				}
			}
			if f.Town.Gold() <= before {
				t.Fatalf("selling paid nothing: gold %d, was %d", f.Town.Gold(), before)
			}
		})
	}
}

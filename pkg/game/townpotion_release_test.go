package game

import (
	"encoding/binary"
	"encoding/json"
	"math/rand"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func townPotionActor(t *testing.T, raw []byte, memberID string, ticks int) (sim.Entity, []sim.ActiveEffect, int32, uint64) {
	t.Helper()
	f, app, _ := cityLoadApp(t, raw)
	if err := app.OpenMission(f.MissionOpener(f.Town.Chapter())); err != nil {
		t.Fatal(err)
	}
	entry := missionStartTick(f.live.world)
	if got := f.live.world.Tick(); got != entry {
		t.Fatalf("mission entry tick %d, want %d", got, entry)
	}
	if ticks > 0 {
		f.LiveAdvance(ticks)
	}
	tick := f.live.world.Tick()
	if want := entry + uint64(ticks); tick != want {
		t.Fatalf("world tick %d, want %d", tick, want)
	}
	for i, p := range f.live.mission.party {
		if p.ID == memberID {
			e, _ := f.live.entity(f.live.mission.ids[i])
			return e, f.live.world.ActiveEffects(), p.Hero.Body, tick
		}
	}
	t.Fatal("next mission omitted the member")
	return sim.Entity{}, nil, 0, 0
}

// townPotionOldRecord adds the timer and applied modifier an earlier build wrote.
func townPotionOldRecord(t *testing.T, raw []byte, memberID string) []byte {
	t.Helper()
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	a, err := readCurrentActions(&doc)
	if err != nil || a == nil {
		t.Fatal("current city policy", err)
	}
	var object archiveIndex
	for i, p := range a.Party {
		if string(p.ID) != memberID || p.City == nil {
			continue
		}
		a.Party[i].City.Potion = &sim.ActiveEffect{Target: 1, Kind: sim.EffectHealthRegeneration, Mode: sim.EffectDuration, Magnitude: 100, Remaining: 960}
		for _, binding := range a.Bindings {
			if !binding.Structure && !binding.Missing && binding.ID == p.Entity {
				object = binding.Object
			}
		}
	}
	if object == 0 {
		t.Fatal("member has no ordinary actor binding")
	}
	modifier, err := savedActorRaw(&doc.Objects[object-1], "UD4", 64)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint16(modifier[10:], binary.LittleEndian.Uint16(modifier[10:])+100)
	leaf, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := sav.SetNativeActions(&doc.State, leaf); err != nil {
		t.Fatal(err)
	}
	out, err := sav.EncodeDocumentData(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReleaseTownRegenerationPotionStartsAtFullDuration(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	lineage := releaseFront(t)
	lineage.Carried = lineage.NextParty()
	lineage.arriveInTown()
	control := currentTownSave(t, lineage)
	var item ShopItem
	found := false
	for _, s := range shopPotionStock(lineage.Table, rand.New(rand.NewSource(1))) {
		if lineage.Table.MagicItems.EntryName(int(s.Code&0xff)) == "Potion Health Regeneration" {
			item, found = s, true
		}
	}
	if !found {
		t.Fatal("installed shop does not sell the regeneration potion")
	}
	drink := func(item ShopItem, bodyGain int32) ([]byte, string) {
		t.Helper()
		f, app, store := cityGroupsColdApp(t, control)
		t.Cleanup(app.StopAudio)
		shop := kitOwnerShop(t, f, app)
		shop.shopMember = 0
		member := shop.shopPartyMember(shop.shopMemberIndex())
		expected := mapload.CloneParty([]mapload.PartyMember{*member})[0]
		expected.Hero.Body += bodyGain
		f.Shop.shelves[ShelfBooks] = []ShopItem{item}
		f.Town.gold = 100000
		cityShopPointer(t, app, "shelf_pick", 3, "press", "release")
		gold := f.Town.Gold()
		packAt := releaseShopBuyToPack(t, app, f, uint16(item.Code))
		if err := app.HeadlessPointer("press", packAt.X, packAt.Y); err != nil {
			t.Fatal(err)
		}
		cityShopPointer(t, app, "doll_box", 0, "move", "release")
		member = shop.shopPartyMember(shop.shopMemberIndex())
		for _, st := range shop.shopPackStacks() {
			if st.Code == uint16(item.Code) {
				t.Fatal("the potion is still in the pack")
			}
		}
		if f.Town.Gold() != gold-int(item.Price) {
			t.Fatalf("gold %d -> %d, want one price %d", gold, f.Town.Gold(), item.Price)
		}
		if bodyGain == 0 {
			if e := member.PotionEffect; e == nil || e.Kind != sim.EffectHealthRegeneration || e.Magnitude != 100 || e.Remaining != 960 {
				t.Fatalf("town effect %+v", e)
			}
		} else if member.Hero.Body != expected.Hero.Body || member.PotionEffect != nil {
			t.Fatalf("Body %d, want %d without a timer, effect %+v", member.Hero.Body, expected.Hero.Body, member.PotionEffect)
		}
		return cityRosterF2Save(t, app, store, "drunk"), expected.ID
	}
	raw, id := drink(item, 0)
	checkAttachment := func(saved []byte) {
		t.Helper()
		doc, err := sav.DecodeDocumentData(saved)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for i, r := range doc.Objects {
			if r.Class != "Human" {
				continue
			}
			e := townPotionRecord(&doc, archiveIndex(i+1), lineage.Table)
			if e == nil {
				continue
			}
			refs, _ := savedObjectRefs(&r, "Effects")
			if len(refs) != 1 || e.Kind != sim.EffectHealthRegeneration || e.Magnitude != 100 || e.Remaining != 960 {
				t.Fatalf("town attachment %+v, refs %v", e, refs)
			}
			count++
		}
		if count != 1 {
			t.Fatalf("town SAVE has %d actors with a potion", count)
		}
	}
	checkAttachment(raw)
	source := currentTownReload(t, withoutEngineState(t, raw))
	heroID := source.Carried[0].ID
	checkBaseline := func(f *FrontEnd, original bool) {
		t.Helper()
		if f.originalCity == nil || f.originalCity.unavailable != nil {
			t.Fatal("town lacks a source roster")
		}
		for _, b := range f.originalCity.bindings {
			if b.partyID != heroID {
				continue
			}
			e := b.baseline.PotionEffect
			if b.returned != nil || b.setAside || e == nil || e.Kind != sim.EffectHealthRegeneration || e.Magnitude != 100 || e.Remaining != 960 {
				t.Fatalf("source timer %+v, returned %v, set aside %v", e, b.returned != nil, b.setAside)
			}
			if original {
				if same, err := b.replayedMember(f.Carried[0], f.Town.campaign()); err != nil || !same {
					t.Fatalf("unchanged town member differs from replay: %v", err)
				}
			}
			return
		}
		t.Fatal("hero has no source binding")
	}
	checkBaseline(source, true)
	resaved := currentTownSave(t, source)
	checkBaseline(source, true)
	checkAttachment(resaved)
	checkBaseline(currentTownReload(t, resaved), false)
	atEntry, _, _, _ := townPotionActor(t, control, id, 0)
	afterStep, _, body, _ := townPotionActor(t, control, id, 1)
	potion := mapload.ItemInstanceFromCode(0xe02, lineage.Table)
	stronger, user := drink(shopItemFromInstance(potion, 1), 1)
	if _, _, got, _ := townPotionActor(t, stronger, user, 1); user != id || got != body+1 {
		t.Fatalf("Body in next mission: %s has %d, want %s with %d", user, got, id, body+1)
	}
	for _, tc := range []struct {
		name, memberID string
		saved          []byte
	}{
		{"drunk", id, raw},
		{"earlier build record", id, townPotionOldRecord(t, control, id)},
		{"untouched resave", heroID, resaved},
	} {
		for ticks, want := range []sim.Entity{atEntry, afterStep} {
			got, effects, _, tick := townPotionActor(t, tc.saved, tc.memberID, ticks)
			count := 0
			for _, e := range effects {
				if e.Target == got.ID && e.Spell == 0 {
					count++
					if e.Kind != sim.EffectHealthRegeneration || e.Magnitude != 100 || uint64(e.Remaining) != 960-tick {
						t.Fatalf("%s tick %d: effect %+v, want %d ticks left", tc.name, tick, e, 960-tick)
					}
				}
			}
			if count != 1 || got.HealthRegeneration != want.HealthRegeneration+100 || got.ManaRegeneration != want.ManaRegeneration {
				t.Fatalf("%s tick %d: %d effects, regeneration %d, base %d", tc.name, tick, count, got.HealthRegeneration, want.HealthRegeneration)
			}
		}
	}
}

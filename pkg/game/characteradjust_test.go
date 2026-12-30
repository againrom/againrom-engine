package game

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
)

func TestAdjustChangesThePlacedCompanionOnceAndHeKeepsIt(t *testing.T) {
	for _, tc := range []struct {
		name       string
		hp, mana   int64
		fullRecord bool
	}{
		{"fallen", 0, 7, false}, {"full", 88, 0, false}, {"wounded", 4, 91, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edit, err := mapedit.New(handingMap(22))
			if err != nil {
				t.Fatal(err)
			}
			if err := edit.SetFields(mapedit.KindUnit, 0,
				mapedit.FieldSet{Key: "hpmax", Value: 88}, mapedit.FieldSet{Key: "hp", Value: tc.hp},
				mapedit.FieldSet{Key: "manamax", Value: 91}, mapedit.FieldSet{Key: "mana", Value: tc.mana}); err != nil {
				t.Fatal(err)
			}
			var plain sim.Entity
			for _, adjusted := range []bool{false, true} {
				rows := campaignFlowRow(10, "guest = 22\nchapter = 30")
				if adjusted {
					rows += campaignFlowRow(20, `adjust = [{ character = "npc22", body = "+7", blade = 33, pack = ["Uncommon Dress"] }]`)
				}
				d := campaignFlowRows(t, rows)
				front := func() *FrontEnd {
					f := campaignFlowFront(t, d)
					address, _ := MissionMap(20)
					f.Archives.Containers.Overlay(address, func() ([]byte, error) { return edit.Bytes(), nil })
					return f
				}
				f := front()
				openMissionFlow(t, f, 10)
				id := f.live.mission.ids[0]
				if !f.live.world.CheatAddItem(id, sim.StackItem(sim.PlainItem(uint16(data.QuestDocumentCode)), 1)) {
					t.Fatal("quest document refused")
				}
				winMissionFlow(t, f, 20)
				record := f.Town.guest.member
				if record == nil || record.Carry == nil {
					t.Fatal("missing waiting companion")
				}
				setWaitingHealth(t, record, f.Table, tc.fullRecord)
				record.Carry.SkillXP[data.SkillAxe]++
				if mapload.HasSourceActor(*record) {
					record.Carry.LiveLoad.Inventory.Source.SkillXP[data.SkillAxe]++
				}
				xp := record.Carry.SkillXP
				body, blade := record.Hero.Body, record.Hero.Skill[data.SkillBlade]
				dress, _ := mapload.CheatItem("Uncommon Dress", f.Table)
				dresses := func(items []sim.ItemInstance) int {
					return len(slices.DeleteFunc(slices.Clone(items), func(i sim.ItemInstance) bool { return i.Code != dress.Code }))
				}
				count := dresses(mapload.MemberCarriedItems(*record, f.Table))
				if adjusted {
					body += 7
					blade = 33
					xp[data.SkillBlade] = mapload.TableRules(f.Table).SkillXP(blade)
					count++
				}
				openMissionFlow(t, f, 20)
				placed, found := placedCompanion(f, 22)
				if !found {
					t.Fatal("missing placement")
				}
				check := func(f *FrontEnd) sim.Entity {
					t.Helper()
					e, ok := f.live.world.Entity(placed)
					wantHP, wantMana := int32(tc.hp), int32(tc.mana)
					if tc.hp == 88 {
						wantHP = e.MaxHP
					}
					if tc.mana == 91 {
						wantMana = e.MaxMana
					}
					if !ok || e.HP != wantHP || e.Mana != min(wantMana, e.MaxMana) || (e.Decay == sim.DecayFallen) != (tc.hp == 0) {
						t.Fatalf("adjusted %t: %d/%d %d/%d decay %v, map %d/88 %d/91", adjusted, e.HP, e.MaxHP, e.Mana, e.MaxMana, e.Decay, tc.hp, tc.mana)
					}
					p := f.live.mission.state.Start.Roster[placed]
					items, _ := f.live.world.CarriedItems(placed)
					if p.Hero.Body != body || p.Hero.Skill[data.SkillBlade] != blade || e.SkillXP != xp || !carriesQuestDocument(f.live.world, placed) || dresses(items) != count {
						t.Fatalf("adjusted %t: body %d blade %d experience %v pack %v", adjusted, p.Hero.Body, p.Hero.Skill[data.SkillBlade], e.SkillXP, items)
					}
					return e
				}
				e := check(f)
				if !adjusted {
					plain = e
				} else if e.MaxHP <= plain.MaxHP {
					t.Fatalf("body adjustment left maximum at %d from %d", e.MaxHP, plain.MaxHP)
				}
				if tc.hp != 0 {
					continue
				}
				g := loadedFront(t, front, guestMissionSave(t, f), false)
				check(g)
				if err := g.live.world.HeadlessHeal(placed); err != nil {
					t.Fatal(err)
				}
				healed, _ := g.live.world.Entity(placed)
				g = loadedFront(t, front, guestMissionSave(t, g), false)
				if now, ok := g.live.world.Entity(placed); !ok || now.HP != healed.HP || !now.Alive() || now.MaxHP != e.MaxHP {
					t.Fatalf("LOAD after healing: %d/%d, want %d/%d", now.HP, now.MaxHP, healed.HP, e.MaxHP)
				}
				tickMission(g, 32)
				if e, ok := g.live.world.Entity(placed); !ok || e.Owner != sim.SelfSlot {
					t.Fatal("the map did not hand over companion 22")
				}
				winMissionFlow(t, g, 0)
				joined, ok := guestMember(g)
				if !ok || joined.Hero.Body != body || joined.Hero.Skill[data.SkillBlade] != blade || joined.Carry == nil || joined.Carry.SkillXP != xp || !carriesQuest(joined) || dresses(mapload.MemberCarriedItems(joined, g.Table)) != count {
					t.Fatal("the raised companion lost his statistics, experience or items")
				}
			}
		})
	}
	t.Run("map", adjustedMapCompanion)
}

func setWaitingHealth(t *testing.T, p *mapload.PartyMember, table *mapload.Table, full bool) {
	t.Helper()
	p.MaterializeHuman()
	d, _, mana := mapload.PartyDisplayWithTable(*p, table)
	hp := int32(6)
	if full {
		hp = d.HealthMax
	}
	if d.HealthMax <= 6 {
		t.Fatalf("waiting maximum %d", d.HealthMax)
	}
	if p.Saved == nil {
		defaults := data.UnitDefaults()
		p.Saved = &mapload.Saved{HealthRegenPeriod: defaults.HealthRegenPeriod, ManaRegenPeriod: defaults.ManaRegenPeriod}
	}
	p.Saved.HP, p.Saved.MaxHP, p.Saved.Mana, p.Saved.MaxMana = hp, d.HealthMax, mana, d.ManaMax
	if mapload.HasSourceActor(*p) {
		p.Carry.LiveLoad.Inventory.Source.SetNumber(sim.NumberHealth, hp)
	}
	if _, got, _ := mapload.PartyDisplayWithTable(*p, table); got != hp {
		t.Fatalf("waiting health %d, want %d", got, hp)
	}
}

func adjustedMapCompanion(t *testing.T) {
	edit, err := mapedit.New(handingMap(22))
	if err != nil {
		t.Fatal(err)
	}
	if err := edit.SetFields(mapedit.KindUnit, 0,
		mapedit.FieldSet{Key: "body", Value: 30}, mapedit.FieldSet{Key: "hp", Value: 20},
		mapedit.FieldSet{Key: "mana", Value: 7}, mapedit.FieldSet{Key: "manamax", Value: 91},
		mapedit.FieldSet{Key: "defence", Value: 43}, mapedit.FieldSet{Key: "absorption", Value: 19},
		mapedit.FieldSet{Key: "protection.fire", Value: 67}, mapedit.FieldSet{Key: "skill.axe", Value: 42},
		mapedit.FieldSet{Key: "sight", Value: 8}, mapedit.FieldSet{Key: "speed", Value: 32},
		mapedit.FieldSet{Key: "facing", Value: 3}); err != nil {
		t.Fatal(err)
	}
	stock, err := edit.AddUnitStock(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := edit.SetField(mapedit.KindLoot, stock, "additem", int64(data.QuestDocumentCode)); err != nil {
		t.Fatal(err)
	}
	set := func(key string, value int64) {
		t.Helper()
		if err := edit.SetUnitField(0, key, value); err != nil {
			t.Fatal(err)
		}
	}
	front := func(fields string) *FrontEnd {
		var rows mod.MissionData
		if fields != "" {
			rows = campaignFlowRows(t, campaignFlowRow(10, fmt.Sprintf(`adjust = [{ character = "npc22", %s }]`, fields)))
		}
		f := campaignFlowFront(t, rows)
		addr, _ := MissionMap(10)
		f.Archives.Containers.Overlay(addr, func() ([]byte, error) { return edit.Bytes(), nil })
		return f
	}
	start := func(fields string) *FrontEnd {
		f := front(fields)
		openMissionFlow(t, f, 10)
		return f
	}
	actor := func(f *FrontEnd) sim.Entity {
		e, ok := f.live.world.Entity(0)
		if !ok || f.live.mission.state.Start.Roster[0].CompanionNPC != 22 {
			t.Fatal("missing placed companion")
		}
		return e
	}
	same := func(a, b *FrontEnd) {
		t.Helper()
		if !reflect.DeepEqual(actor(a), actor(b)) {
			campaignFlowValueDiff(t, "entity", actor(a), actor(b))
			t.Fatal("adjustment differs from the same statistic on the map")
		}
		if !reflect.DeepEqual(a.live.world.Stock(), b.live.world.Stock()) {
			campaignFlowValueDiff(t, "stock", a.live.world.Stock(), b.live.world.Stock())
			t.Fatal("adjustment changed the stock")
		}
	}
	plain := start("")
	same(plain, start("body = 30"))
	ms := plain.live.mission.state
	table := *ms.Start.ConstructionTable
	xp := actor(plain).SkillXP
	xp[data.SkillBlade]++
	table.Adjust = func(npc int, p *mapload.PartyMember) ([]sim.ItemInstance, bool) {
		*p = mapload.MaterializePartyCarry(*p, &table)
		p.Carry.SkillXP = xp
		return nil, true
	}
	world, _, err := mapload.StartCampaignMission(ms.Map, &table, mapload.DifficultyNormal, ms.Party, 10)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := world.Entity(0); !ok || e.SkillXP != xp || e.HP != 20 {
		t.Fatalf("adjusted experience %v, want %v at 20 health, got %d", e.SkillXP, xp, e.HP)
	}
	up := start(`body = "+7"`)
	if e := actor(up); e.HP != 20 || e.Mana != 7 || e.MaxMana != 91 || e.MaxHP <= actor(plain).MaxHP {
		t.Fatalf("wounded companion has %d/%d, mana %d/%d", e.HP, e.MaxHP, e.Mana, e.MaxMana)
	}
	set("body", 37)
	same(up, start(""))
	set("hp", -1)
	set("manamax", 0)
	set("mana", -1)
	full, low := actor(start("")), actor(start("body = 1, spirit = 1"))
	if low.MaxHP >= full.HP || low.HP != low.MaxHP || low.MaxMana >= full.Mana || low.Mana != low.MaxMana {
		t.Fatalf("lower maxima: %d/%d %d/%d became %d/%d %d/%d", full.HP, full.MaxHP, full.Mana, full.MaxMana, low.HP, low.MaxHP, low.Mana, low.MaxMana)
	}
	set("hp", int64(full.MaxHP))
	set("mana", int64(full.MaxMana))
	raised := actor(start(`body = "+7", spirit = "+7"`))
	if raised.MaxHP <= full.MaxHP || raised.MaxMana <= full.MaxMana || raised.HP != raised.MaxHP || raised.Mana != raised.MaxMana {
		t.Fatalf("raised maxima: %d/%d %d/%d", raised.HP, raised.MaxHP, raised.Mana, raised.MaxMana)
	}
	set("hp", 0)
	set("hpmax", 88)
	set("mana", 7)
	set("manamax", 91)
	same(start(""), start("body = 37"))
	const gifts = `body = "+1", wear = ["Uncommon Dress"], pack = ["Uncommon Cloak"]`
	f := start(gifts)
	dress, _ := mapload.CheatItem("Uncommon Dress", f.Table)
	cloak, _ := mapload.CheatItem("Uncommon Cloak", f.Table)
	check := func(f *FrontEnd) {
		t.Helper()
		e := actor(f)
		worn, _ := f.live.world.Equipped(e.ID)
		pack, _ := f.live.world.Carried(e.ID)
		if e.HP != 0 || e.MaxHP != 88 || e.Mana != 7 || e.Decay != sim.DecayFallen ||
			f.live.mission.state.Start.Roster[e.ID].Hero.Body != 38 ||
			!slices.Contains(worn[:], dress.Code) || !slices.Contains(pack, uint16(data.QuestDocumentCode)) ||
			len(slices.DeleteFunc(slices.Clone(pack), func(code uint16) bool { return code != cloak.Code })) != 1 {
			t.Fatalf("fallen companion: %d/%d, mana %d, decay %v, worn %v, pack %v", e.HP, e.MaxHP, e.Mana, e.Decay, worn, pack)
		}
	}
	check(f)
	g := loadedFront(t, func() *FrontEnd { return front(gifts) }, guestMissionSave(t, f), false)
	check(g)
	if err := g.live.world.HeadlessHeal(0); err != nil {
		t.Fatal(err)
	}
	tickMission(g, 32)
	winMissionFlow(t, g, 20)
	joined, ok := guestMember(g)
	items := mapload.MemberItemEquipment(joined, g.Table)
	if !ok || joined.Hero.Body != 38 || !slices.ContainsFunc(items[:], func(i sim.ItemInstance) bool { return i.Code == dress.Code }) {
		t.Fatal("the raised companion lost his adjustment at the handover")
	}
}

func TestGuestLeaderAndWaitingHeroTakeTheirOwnAdjustments(t *testing.T) {
	d := registryRows(t, afterRow(25, 20, `party = "npc22"`)+afterRow(26, 25, `party = "npc22"
adjust = [{hero = true, body = "+4"}, {character = "npc22", body = 12}]`))
	front := func() *FrontEnd { return registryFront(t, d, false, false) }
	f := front()
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	openMissionFlow(t, f, 20)
	winMissionFlow(t, f, 25)
	body := mapload.StartingHero(f.Carried).Hero.Body
	openMissionFlow(t, f, 25)
	winMissionFlow(t, f, 26)
	openMissionFlow(t, f, 26)
	for _, game := range []*FrontEnd{f, loadedFront(t, front, guestMissionSave(t, f), false)} {
		if lead, ok := registryCompanion(game.liveParty); !ok || lead.Hero.Body != 12 {
			t.Fatalf("guest leader present %t, body %d, want 12", ok, lead.Hero.Body)
		}
		winRegistry(t, game)
		if got := mapload.StartingHero(game.Carried).Hero.Body; got != body+4 {
			t.Fatalf("returning hero body %d, want %d+4", got, body)
		}
	}
}

func TestWaitingRecordsShareOneFolderAcrossGuestChains(t *testing.T) {
	const folder uint16 = 0x0e40
	for _, tc := range waitingPlacementCases {
		t.Run(tc.name, func(t *testing.T) {
			d := registryRows(t, afterRow(25, 20, `party = "npc22"`)+afterRow(35, 30, `party = "scout"
adjust = [{hero = true, documents = ["1"]}, {character = "npc22", body = "+3", documents = ["1"]}]`)+
				afterRow(36, 35, `party = "npc22"`))
			f := registryFront(t, registryRows(t, ""), false, tc.party)
			mods := &f.Table.Mods
			mods.Catalog = append(mods.Catalog, mod.Character{Key: "scout", Row: "PC_Companion"})
			mods.Documents.Registers = []mod.DocumentRegister{{Mod: "flow", ID: 1, Name: "Letters"}}
			mods.Items = []mapload.ModItem{{Mod: "flow", Key: mapload.FolderKey(1), Code: folder, Treasure: true, Register: 1}}
			if _, err := f.SetModMissions(d); err != nil {
				t.Fatal(err)
			}
			openMissionFlow(t, f, 10)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			winMissionFlow(t, f, 25)
			openMissionFlow(t, f, 25)
			winRegistry(t, f)
			openMissionFlow(t, f, 30)
			winMissionFlow(t, f, 35)
			body := waitingCompanion(t, f, tc.party, "before mission 35").Hero.Body
			openMissionFlow(t, f, 35)
			winMissionFlow(t, f, 36)
			openMissionFlow(t, f, 36)
			if lead, ok := registryCompanion(f.liveParty); !ok || lead.Hero.Body != body+3 {
				t.Fatalf("companion present %t, body %d, want %d+3", ok, lead.Hero.Body, body)
			}
			winRegistry(t, f)
			count := 0
			for _, item := range membersItems(f.Table, campaignHeroes{party: f.Carried}, f.Town.heroes(nil)) {
				if item.Code == folder {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("the party and waiting records hold %d folders, want 1", count)
			}
		})
	}
}

// A headless start plays the row's adjust as the door: the placed companion's
// statistic, and at the hero's cell the item his zero capacity refuses.
func TestAdjustHeadlessStartPlaysAsTheDoor(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10,
		`adjust = [{ hero = true, pack = ["Uncommon Dress"] }, { character = "npc22", body = "+7" }]`))
	f := campaignFlowFront(t, d)
	address, _ := MissionMap(10)
	f.Archives.Containers.Overlay(address, func() ([]byte, error) { return handingMap(22), nil })
	load := f.Carried[0].Carry.LiveLoad
	load.Capacity, load.Movement = 0, sim.HumanMovement{}
	party := mapload.CloneParty(f.Carried)
	openMissionFlow(t, f, 10)
	headless, err := StartMission(f.Archives.Containers, 10, f.Table, openDifficulty, party)
	if err != nil {
		t.Fatal(err)
	}
	dress, _ := mapload.CheatItem("Uncommon Dress", f.Table)
	var bodies []int32
	for _, s := range []struct {
		name string
		ms   *Mission
	}{{"the door", f.live.mission.state}, {"the headless start", headless}} {
		at := s.ms.Start.Cells[0]
		sacks := slices.DeleteFunc(s.ms.World.Sacks(), func(k sim.Sack) bool { return k.X != at.X || k.Y != at.Y })
		if len(sacks) != 1 || len(sacks[0].ItemInstances) != 1 || sacks[0].ItemInstances[0].Code != dress.Code {
			t.Fatalf("%s: sacks %+v at the hero's cell %v, want one holding the dress", s.name, sacks, at)
		}
		for _, p := range s.ms.Start.Roster {
			if p.CompanionNPC == 22 {
				bodies = append(bodies, p.Hero.Body)
			}
		}
	}
	if len(bodies) != 2 || bodies[0] != bodies[1] {
		t.Fatalf("companion 22's body: %v from the door and the headless start, want one adjusted value twice", bodies)
	}
}

// A campaign row's adjust changes a waiting record off the map at the win:
// a LOAD inside the mission changes it no further, and the town that grants
// the record joins it changed once. The hero a guest link's stash holds in
// an original save's state takes his statistics, skill and gear at its win.
func TestAdjustChangesAWaitingRecordOffTheMapOnce(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10, "guest = 22\n"+
		`adjust = [{ hero = true, body = "+4", axe = 20, wear = ["Wood Staff"], pack = ["Uncommon Dress"] }]`)+
		campaignFlowRow(20, `adjust = [{ character = "npc22", spirit = "-3", fire = "+2" }]`))
	f := campaignFlowFront(t, d)
	heroOf := func(f *FrontEnd) mapload.PartyMember { return mapload.StartingHero(mapload.OwnParty(f.Carried)) }
	hero := heroOf(f)
	openMissionFlow(t, f, 10)
	winMissionFlow(t, f, 20)
	back := heroOf(f)
	staff, _ := mapload.CheatItem("Wood Staff", f.Table)
	dress, _ := mapload.CheatItem("Uncommon Dress", f.Table)
	if !mapload.HasSourceActor(back) || back.Hero.Body != hero.Hero.Body+4 || back.Hero.Skill[data.SkillAxe] != 20 ||
		mapload.MemberItemEquipment(back, f.Table)[0].Code != staff.Code ||
		!slices.ContainsFunc(mapload.MemberCarriedItems(back, f.Table), func(i sim.ItemInstance) bool { return i.Code == dress.Code }) {
		t.Fatalf("the hero the stash's save brought back (source state %t): body %d, axe %d, want %d+4, 20, a worn staff and a dress in the pack",
			mapload.HasSourceActor(back), back.Hero.Body, back.Hero.Skill[data.SkillAxe], hero.Hero.Body)
	}
	record, ok := f.Town.heroes(nil).lookup(companionKey(22))
	if !ok {
		t.Fatal("companion 22 has no waiting record after mission 10")
	}
	openMissionFlow(t, f, 20)
	if r, _ := f.Town.heroes(nil).lookup(companionKey(22)); r.Hero != record.Hero {
		t.Fatal("the fresh start changed the waiting record before the win")
	}
	g := campaignFlowFront(t, d)
	open, town, err := g.RestoreOriginal(guestMissionSave(t, f))
	if err != nil || town {
		t.Fatalf("LOAD inside mission 20: %t %v", town, err)
	}
	if _, _, _, _, _, _, _, _, _, _, err := open(); err != nil {
		t.Fatal(err)
	}
	winMissionFlow(t, g, 0)
	joined, ok := guestMember(g)
	_, skill := adjustCaps(g.Table)
	if !ok || joined.Hero.Spirit != max(1, record.Hero.Spirit-3) || joined.Hero.Skill[data.SkillBlade] != min(skill, record.Hero.Skill[data.SkillBlade]+2) {
		t.Fatalf("companion 22 joined %t: spirit %d skill %d, want spirit %d-3 and skill %d+2",
			ok, joined.Hero.Spirit, joined.Hero.Skill[data.SkillBlade], record.Hero.Spirit, record.Hero.Skill[data.SkillBlade])
	}
}

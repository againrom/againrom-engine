package game

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/herokind"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

func TestModItemNames(t *testing.T) {
	f := grantedPartyFront(t, `[{ character = "sword" }]`)
	table := f.Table
	eq := eqDefsTable(t)
	table.Weapons, table.Shields = eq.Weapons, eq.Shields
	table.Armors = fixtureItemTable(5, 5, 5).Armors
	one := []float64{1, 1, 1, 1, 1, 1, 1, 1, 1}
	table.Materials = fixtureScale{names: []string{"Iron"}, doubles: [][]float64{one}}
	table.Shapes = fixtureScale{names: []string{"Common", "Uncommon", "Rare"}, doubles: [][]float64{one, one, one}}
	code := func(slot, shape int) data.ItemCode {
		row := 1
		if slot == 6 {
			row = 2
		}
		return data.ComposeItemCode(0, slot, shape, row)
	}
	names := func(prefix string) data.ItemNames {
		return data.ItemNames{code(1, 2): prefix + "Sword", code(2, 2): prefix + "Ward", code(6, 2): prefix + "Cap"}
	}
	editor := &mapInspectionEdits{inspector: &MapInspector{table: table}}
	book := &townBook{}
	screen := &townScreen{}
	screen.in, screen.sess = &f.InstallResources, &f.CampaignSession
	f.Town.camp.Towns = book
	for _, tc := range []struct {
		prefix string
		shape  int
		alias  bool
	}{
		{"Iron ", 0, false}, {"Uncommon Iron ", 1, false}, {"Rare Iron ", 2, false}, {"Shown ", 2, true},
	} {
		table.Names = names("Iron ")
		if tc.alias {
			table.Names = names(tc.prefix)
		}
		weapon, shield, capName := tc.prefix+"Sword", tc.prefix+"Ward", tc.prefix+"Cap"
		want := code(1, tc.shape)
		pack := []string{weapon}
		for place, g := range map[string]mod.RowGear{
			"cells": {Weapon: &weapon, Shield: &shield, Armour: []string{capName}},
			"wear":  {Wear: []string{weapon, shield, capName}},
		} {
			p := identityHero()
			g.Pack = pack
			if spill, err := adjustMember(&p, mod.Adjustment{RowGear: g}, table); err != nil || len(spill) != 0 {
				t.Fatalf("%s %s: spill %v, error %v", place, weapon, spill, err)
			}
			worn := mapload.MemberItemEquipment(p, table)
			for _, slot := range []int{1, 2, 6} {
				if got := mapload.CodeOf(worn[slot-1]); got != code(slot, tc.shape) {
					t.Errorf("%s %s slot %d: got %d, want %d", place, weapon, slot, got, code(slot, tc.shape))
				}
			}
			if bag := mapload.MemberCarriedItems(p, table); len(bag) != 1 || mapload.CodeOf(bag[0]) != want {
				t.Errorf("adjust pack %s: %v", weapon, bag)
			}
		}
		g := mod.RowGear{Pack: pack}
		table.Mods.Gear = map[mapload.GearTarget]mod.RowGear{{Creature: true, Row: 1}: g}
		if bag := mapload.UnitRowCarried(table, 1); len(bag) != 1 || mapload.CodeOf(bag[0]) != want {
			t.Errorf("creature bag %s: %v", weapon, bag)
		}
		g.Weapon = &weapon
		guest, err := f.guestMember(mod.GuestMember{Character: "sword", RowGear: g}, 30, nil)
		if err != nil {
			t.Fatalf("party %s: %v", weapon, err)
		}
		if got := mapload.CodeOf(mapload.MemberItemEquipment(guest, table)[0]); got != want {
			t.Errorf("party weapon %s: got %d, want %d", weapon, got, want)
		}
		if bag := mapload.MemberCarriedItems(guest, table); len(bag) != 1 || mapload.CodeOf(bag[0]) != want {
			t.Errorf("party pack %s: %v", weapon, bag)
		}
		book.goods = []town.OfferRow{{Things: pack}}
		if goods := screen.modGoods(); len(goods) != 1 || goods[0].Code != want {
			t.Errorf("shop %s: %v", weapon, goods)
		}
	}

	if _, ok := mapload.ItemByWord("Shown Sword", table); ok {
		t.Fatal("script read a shown alias")
	}
	table.Names = names("Iron ")
	const name = "Iron Sword"
	if item, ok := mapload.CheatItem(name, table); !ok || mapload.CodeOf(item) != code(1, 2) {
		t.Fatal("cheat lost shown sword", item)
	}
	var d mod.Data
	g := mod.RowGear{Pack: []string{name, "Rare Iron Sword", "Common Iron Sword", name}}
	d.Missions.Missions = []mod.Mission{{Mod: "sample", File: mod.MissionsFile, PartyLine: 5, AdjustLine: 6,
		Party: []mod.GuestMember{{RowGear: g}}, Adjust: []mod.Adjustment{{RowGear: g}}}}
	var err error
	d.Characters, err = mod.ParseCharacters("sample", mod.CharactersFile, []byte("[[character]]\ntarget = \"PC_Sword\"\nweapon = \"Iron Sword\"\npack = [\"Iron Sword\"]\n"), nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	_, d.Towns.Offers, err = mod.ParseTowns("sample", mod.TownsFile, []byte("[[shop]]\nthings = [\"Iron Sword\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	warnings := itemNameWarnings(table, d)
	if len(warnings) != 3 {
		t.Fatalf("want one warning per file, got %v", warnings)
	}
	for i, at := range []string{mod.MissionsFile + ":5", mod.CharactersFile + ":4", mod.TownsFile + ":2"} {
		line := warnings[i].Error()
		for _, part := range []string{"sample", at, `"Iron Sword"`, "Rare Iron Sword", "Common Iron Sword", "full name"} {
			if !strings.Contains(line, part) {
				t.Errorf("warning %q lacks %q", line, part)
			}
		}
		for _, lang := range []string{"english", "russian"} {
			editor.inspector.menu = lang
			text := editor.modWarningLine(warnings[i]).Text
			if !strings.Contains(text, "Rare Iron Sword") || !strings.Contains(text, "Common Iron Sword") || strings.Contains(text, "%!") {
				t.Errorf("%s: %s", lang, text)
			}
		}
	}
	for shape := range 3 {
		table.Names[code(1, shape)] = name
	}
	for shape, word := range []string{"Common", "Uncommon", "Rare"} {
		c := code(1, shape)
		written, ok := editor.itemGearName(int64(c))
		back, read := mapload.ItemByModName(written, table)
		if !ok || written != word+" "+name || !read || mapload.CodeOf(back) != c {
			t.Errorf("editor %d: %q gives %v", c, written, back)
		}
	}
	if got := itemNameWarnings(table, d); len(got) != 0 {
		t.Errorf("matching names: %v", got)
	}
}

func TestAdjustMemberSkillAndExperience(t *testing.T) {
	t.Run("companion catalog and fresh start", func(t *testing.T) {
		first := base.GameROM1.Edition()
		registry := &data.NPCCatalog{Entries: []data.NPCEntry{{ID: 51}, {ID: 27, Mod: "extra"}, {ID: 23}}}
		table := &mapload.Table{Edition: &first, NPCCatalog: registry}
		if got, want := installCharacters(table), mod.InstallCharacters([]int32{51, 23}); !reflect.DeepEqual(got, want) {
			t.Fatalf("first game catalog %+v, want %+v", got, want)
		}
		f, _, _ := secondCampaignFixtureFiles(t, false, identityNames())
		f.Table = identityTable()
		table.Edition = f.Table.Edition
		if got, want := installCharacters(table), mod.InstallCharacters([]int32{51, 23, 22}); !reflect.DeepEqual(got, want) {
			t.Fatalf("registry and companions %+v, want %+v", got, want)
		}
		if got, want := characterCatalog(f.Table), mod.InstallCharacters([]int32{22, 23}); !reflect.DeepEqual(got, want) {
			t.Fatalf("second game catalog %+v, want %+v", got, want)
		}
		f.Carried = []mapload.PartyMember{identityHero()}
		if !f.addPartyIdentity(f.townInstall(), 22) {
			t.Fatal("npc22 did not join")
		}
		p := &f.Carried[1]
		p.Hero.Skill[1] = 1
		p.Carry = &mapload.Carry{}
		p.Carry.SkillXP[1] = 107
		m := mod.Mission{Adjust: []mod.Adjustment{{Character: "npc22", Experience: [5]mod.AdjustValue{{On: true, Add: true, N: 5000}}}}}
		if err := checkAdjust(f.Table, m); err != nil {
			t.Fatal(err)
		}
		placed, _, _, err := placeParty(nil, f.Table, f.Carried, nil, rowAdjust{list: m.Adjust, hero: heroKey(f.Carried)})
		if err != nil {
			t.Fatal(err)
		}
		if placed[1].Carry == nil || placed[1].Carry.SkillXP[1] != 5107 || p.Carry.SkillXP[1] != 107 || !reflect.DeepEqual(placed[0], f.Carried[0]) {
			t.Fatalf("want one grant to npc22 on the mission copy alone, placed %+v, carried %+v", placed[1].Carry, p.Carry)
		}
	})
	for _, tc := range []struct {
		name                    string
		cap, level, mind        int32
		skill, experience, stat string
		wantLevel, wantMind     int32
	}{
		{"low mind", 100, 1, 1, "", "+5000", "", 0, 1},
		{"high mind", 100, 1, 60, "", "+5000", "", 0, 60},
		{"skill first", 100, 1, 25, "10", "+5000", "", 0, 25},
		{"ordinary limit", 100, 1, 25, "", "+2147483647", "", 100, 25},
		{"raised limit", 150, 1, 25, "", "+2147483647", "", 150, 25},
		{"minimum", 100, 20, 20, ">=45", "", ">=45", 45, 45},
		{"minimum met", 100, 55, 55, ">=45", "", ">=45", 55, 55},
		{"lower limit", 30, 20, 25, ">=45", "", "", 30, 25},
		{"above limit", 30, 55, 25, ">=45", "+5000", "", 55, 25},
		{"cross 100", 150, 95, 25, "+10", "", "", 105, 25},
		{"past 100", 150, 120, 25, "+10", "", "", 130, 25},
		{"stop at limit", 150, 145, 25, "+10", "", "", 150, 25},
		{"already higher", 100, 120, 25, "+10", "", "", 120, 25},
		{"subtract", 150, 120, 25, "-10", "", "", 100, 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := shopTable()
			if tc.cap != 100 {
				r, err := sim.NewRules(sim.RulesParams{SkillCap: tc.cap})
				if err != nil {
					t.Fatal(err)
				}
				table.Rules = r
			}
			var p mapload.PartyMember
			townPotionMember(&p, table)
			p.Saved = nil
			p.Hero.Skill[1], p.Hero.Mind = tc.level, tc.mind
			if tc.skill == "10" {
				p.Carry = &mapload.Carry{}
				p.Carry.SkillXP[1] = 37
			}
			var a mod.Adjustment
			for key, text := range map[string]string{"blade": tc.skill, "blade_experience": tc.experience, "mind": tc.stat} {
				v, _ := a.Number(key)
				n, err := mod.ParseAdjustValue(text, key)
				if err != nil {
					t.Fatal(err)
				}
				*v = n
			}
			if _, err := adjustMember(&p, a, table); err != nil {
				t.Fatal(err)
			}
			r := mapload.TableRules(table)
			want := tc.wantLevel
			if tc.experience != "" && tc.level < tc.cap {
				xp := r.SkillXP(tc.cap)
				if tc.experience == "+5000" {
					start := tc.level
					if tc.skill == "10" {
						start = 10
					}
					xp = r.SkillXP(start) + 5000
					want = sim.HeldSkillLevel(tableDialect(table), r, xp)
				}
				if p.Carry == nil || p.Carry.SkillXP[1] != xp {
					t.Fatalf("carry %+v, want experience %d", p.Carry, xp)
				}
			}
			if p.Hero.Skill[1] != want || p.Hero.Mind != tc.wantMind {
				t.Fatalf("skill %d mind %d, want %d and %d", p.Hero.Skill[1], p.Hero.Mind, want, tc.wantMind)
			}
		})
	}
	table := shopTable()
	withBonus := func(level int32) mapload.PartyMember {
		var m mapload.PartyMember
		townPotionMember(&m, table)
		m.Hero.Skill[1] = level
		m.WornItems[1] = sim.PlainItem(eqShieldCode)
		m.WornItems[1].Effects = []sim.ItemEffect{{Kind: 33, Operand: 10}}
		if shown, _, _ := mapload.PartySpawnWithTable(m, table); shown.Skill[1] != level+10 {
			t.Fatalf("shown skill %d, want %d + 10", shown.Skill[1], level)
		}
		return m
	}
	worn := withBonus(95)
	raise := mod.Adjustment{Skills: [5]mod.AdjustValue{{On: true, Add: true, N: 10}}}
	if _, err := adjustMember(&worn, raise, table); err != nil || worn.Hero.Skill[1] != 100 {
		t.Fatalf("increase with worn bonus: trained %d, want 100, %v", worn.Hero.Skill[1], err)
	}
	worn = withBonus(40)
	minimum := mod.Adjustment{Skills: [5]mod.AdjustValue{{On: true, AtLeast: true, N: 45}}}
	if _, err := adjustMember(&worn, minimum, table); err != nil || worn.Hero.Skill[1] != 45 {
		t.Fatalf("minimum with worn bonus: trained %d, want 45, %v", worn.Hero.Skill[1], err)
	}
	worn = withBonus(95)
	a := mod.Adjustment{Experience: [5]mod.AdjustValue{{On: true, Add: true, N: 5000}}}
	r := mapload.TableRules(table)
	wantXP := r.SkillXP(95) + 5000
	wantLevel := sim.HeldSkillLevel(tableDialect(table), r, wantXP)
	if _, err := adjustMember(&worn, a, table); err != nil || worn.Carry == nil || worn.Carry.SkillXP[1] != wantXP || worn.Hero.Skill[1] != wantLevel {
		t.Fatalf("experience with worn bonus: trained %d, want %d, carry %+v, %v", worn.Hero.Skill[1], wantLevel, worn.Carry, err)
	}
	full := a
	full.Experience[0].N = 2147483647
	lower, upper := r.SkillXP(99), r.SkillXP(100)
	if _, err := adjustMember(&worn, full, table); err != nil || worn.Carry == nil ||
		worn.Carry.SkillXP[1] <= lower || worn.Carry.SkillXP[1] > upper || worn.Hero.Skill[1] != 100 {
		t.Fatalf("limit with worn bonus: trained %d, want 100, carry %+v, want %d < XP <= %d, %v", worn.Hero.Skill[1], worn.Carry, lower, upper, err)
	}
	second := base.GameROM2.Edition()
	table.Edition = &second
	var p mapload.PartyMember
	townPotionMember(&p, table)
	p.Hero.Skill[1] = 1
	p.Carry = &mapload.Carry{}
	p.Carry.SkillXP[1] = 107
	xp := p.Carry.SkillXP[1] + 5000
	if _, err := adjustMember(&p, a, table); err != nil || p.Carry == nil || p.Carry.SkillXP[1] != xp ||
		p.Hero.Skill[1] != sim.HeldSkillLevel(tableDialect(table), mapload.TableRules(table), xp) {
		t.Fatalf("second profile: %+v, %v", p, err)
	}
	for _, unit := range []bool{false, true} {
		hire := mapload.PartyMember{Temporary: true, CampaignHire: 1, CampaignUnit: unit, Class: 3, Hero: data.NewCampaignHero(1)}
		before := hire
		if _, err := adjustMember(&hire, a, table); err != nil || !reflect.DeepEqual(hire, before) {
			t.Fatalf("hire (unit %t): %+v, %v", unit, hire, err)
		}
	}
}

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
					rows += campaignFlowRow(20, `adjust = [{ character = "npc22", body = "+7", blade = 33, water_experience = "+5000", pack = ["Uncommon Dress"] }]`)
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
				dress, _ := mapload.ItemByModName("Uncommon Dress", f.Table)
				dresses := func(items []sim.ItemInstance) int {
					return len(slices.DeleteFunc(slices.Clone(items), func(i sim.ItemInstance) bool { return i.Code != dress.Code }))
				}
				count := dresses(mapload.MemberCarriedItems(*record, f.Table))
				if adjusted {
					body += 7
					blade = 33
					xp[data.SkillBlade] = mapload.TableRules(f.Table).SkillXP(blade)
					xp[data.SkillAxe] += 5000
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
	dress, _ := mapload.ItemByModName("Uncommon Dress", f.Table)
	cloak, _ := mapload.ItemByModName("Uncommon Cloak", f.Table)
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
	for _, tc := range []struct {
		k    herokind.Kind
		want int32
	}{
		{herokind.MaleFighter, 25}, {herokind.FemaleFighter, 28},
		{herokind.MaleMage, 17}, {herokind.FemaleMage, 20},
	} {
		t.Run(tc.k.Word(), func(t *testing.T) {
			d := campaignFlowRows(t, campaignFlowRow(10, `party = "npc22"
adjust = [
 {hero=true,body=15},
 {hero=true,main_class="fighter",body="+10"},
 {hero=true,main_class="mage",body="+2"},
 {hero=true,main_sex="female",body="+3"},
 {character="npc22",body=15},
 {character="npc22",main_class="fighter",body="+10"},
 {character="npc22",main_class="mage",body="+2"},
 {character="npc22",main_sex="female",body="+3"}
]`))
			front := func() *FrontEnd { return campaignFlowFront(t, d) }
			f := front()
			h := heroParty(tc.k)[0]
			f.Carried[0].Mage, f.Carried[0].FigureDir = h.Mage, h.FigureDir
			party := mapload.CloneParty(f.Carried)
			openMissionFlow(t, f, 10)
			for _, game := range []*FrontEnd{f, loadedFront(t, front, guestMissionSave(t, f), false)} {
				if lead, ok := registryCompanion(game.liveParty); !ok || lead.Hero.Body != tc.want {
					t.Fatalf("guest body %d, want %d", lead.Hero.Body, tc.want)
				}
				winMissionFlow(t, game, 20)
				if body := mapload.StartingHero(game.Carried).Hero.Body; body != tc.want {
					t.Fatalf("waiting hero body %d, want %d", body, tc.want)
				}
			}
			address, _ := MissionMap(10)
			f.Archives.Containers.Overlay(address, func() ([]byte, error) { return handingMap(22), nil })
			ms, err := StartMission(f.Archives.Containers, 10, f.Table, openDifficulty, party)
			if err != nil {
				t.Fatal(err)
			}
			var body int32
			for _, member := range ms.Start.Roster {
				if member.CompanionNPC == 22 {
					body = member.Hero.Body
				}
			}
			if body != tc.want {
				t.Fatalf("placed body %d, want %d", body, tc.want)
			}
		})
	}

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
adjust = [{hero = true, documents = ["1"]}, {character = "npc22", body = "+3", documents = ["1"]},
 {hero = true, main_sex = "female", documents = ["1"]}, {hero = true, main_sex = "male", documents = ["1"]}]`)+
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
// statistic, and at the hero's cell both items his zero capacity refuses.
func TestAdjustHeadlessStartPlaysAsTheDoor(t *testing.T) {
	d := campaignFlowRows(t, campaignFlowRow(10,
		`adjust = [{ hero = true, pack = ["Uncommon Dress"] },
{ hero = true, main_class = "fighter", pack = ["Uncommon Cloak"] },
{ hero = true, main_class = "mage", pack = ["Uncommon Cloak"] },
{ character = "npc22", body = "+7" }]`))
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
	dress, _ := mapload.ItemByModName("Uncommon Dress", f.Table)
	cloak, _ := mapload.ItemByModName("Uncommon Cloak", f.Table)
	var bodies []int32
	for _, s := range []struct {
		name string
		ms   *Mission
	}{{"the door", f.live.mission.state}, {"the headless start", headless}} {
		at := s.ms.Start.Cells[0]
		sacks := slices.DeleteFunc(s.ms.World.Sacks(), func(k sim.Sack) bool { return k.X != at.X || k.Y != at.Y })
		if len(sacks) != 1 || len(sacks[0].ItemInstances) != 2 || !slices.ContainsFunc(sacks[0].ItemInstances, func(i sim.ItemInstance) bool { return i.Code == dress.Code }) || !slices.ContainsFunc(sacks[0].ItemInstances, func(i sim.ItemInstance) bool { return i.Code == cloak.Code }) {
			t.Fatalf("%s: sacks %+v at the hero's cell %v, want one holding the dress and cloak", s.name, sacks, at)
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
	staff, _ := mapload.ItemByModName("Wood Staff", f.Table)
	dress, _ := mapload.ItemByModName("Uncommon Dress", f.Table)
	if !mapload.HasSourceActor(back) || back.Hero.Body != hero.Hero.Body+4 || back.Hero.Skill[data.SkillAxe] != 20 ||
		mapload.MemberItemEquipment(back, f.Table)[0].Code != staff.Code ||
		!slices.ContainsFunc(mapload.MemberCarriedItems(back, f.Table), func(i sim.ItemInstance) bool { return i.Code == dress.Code }) {
		t.Fatalf("the hero the stash's save brought back (source state %t): body %d, axe %d, want %d+4, 20, a worn staff and a dress in the pack",
			mapload.HasSourceActor(back), back.Hero.Body, back.Hero.Skill[data.SkillAxe], hero.Hero.Body)
	}
	gift := mod.Adjustment{Experience: [5]mod.AdjustValue{1: {On: true, Add: true, N: 5000}}}
	wantXP := back.Carry.SkillXP[data.SkillAxe] + 5000
	if _, err := adjustMember(&back, gift, f.Table); err != nil {
		t.Fatal(err)
	}
	trained, source := mapload.SourceSkills(back)
	if !source || back.Carry.SkillXP[data.SkillAxe] != wantXP || back.Carry.LiveLoad.Inventory.Source.SkillXP[data.SkillAxe] != uint32(wantXP) ||
		trained[data.SkillAxe] != sim.HeldSkillLevel(tableDialect(f.Table), mapload.TableRules(f.Table), wantXP) {
		t.Fatalf("source training %v, carry %+v, want axe experience %d", trained, back.Carry, wantXP)
	}
	if err := setMemberSkill(&back, data.SkillAxe, 95, f.Table); err != nil {
		t.Fatal(err)
	}
	kind := uint8(34)
	if back.Carry.LiveLoad.Inventory.Source.Fighter {
		kind = 28
	}
	staff.Effects = []sim.ItemEffect{{Kind: kind, Operand: 10}}
	worn, _, equipped := mapload.SourceTownEquipment(back, f.Table, -1, 1, staff, false)
	if !equipped {
		t.Fatal("could not equip the staff")
	}
	raise := mod.Adjustment{Skills: [5]mod.AdjustValue{1: {On: true, Add: true, N: 10}}}
	for range 2 {
		before := worn.Hero.Skill[data.SkillAxe]
		if _, err := adjustMember(&worn, raise, f.Table); err != nil {
			t.Fatal(err)
		}
		if trained, ok := mapload.SourceSkills(worn); !ok || trained[data.SkillAxe] != 100 || worn.Hero.Skill[data.SkillAxe] < before {
			t.Fatalf("source training %v, want axe 100, shown skill %d, want at least %d", trained, worn.Hero.Skill[data.SkillAxe], before)
		}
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

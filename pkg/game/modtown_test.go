package game

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

func townCommandEntry(t *testing.T, base, body string) modui.Entry {
	t.Helper()
	return townCommandMod(t, base, body).Views[0]
}

func townCommandMod(t *testing.T, base, body string) modrt.Result {
	t.Helper()
	return townPageMod(t, base, `ui.entry("town", "Practice", room, hero="any")
def room(view):
    return ui.window("Practice", ui.button("buy", view.gold, on_press=buy))
def buy(press):
    hero = press.hero
    `+strings.ReplaceAll(body, "\n", "\n    ")+"\n")
}

func townPageMod(t *testing.T, base, script string) modrt.Result {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "practice")
	writeFileAll(t, filepath.Join(dir, mod.ManifestName), []byte("id='practice'\ntitle='Practice'\nversion='1'\napi=2\n"))
	writeFileAll(t, filepath.Join(dir, modrt.EntryName), []byte(script))
	run, err := modrt.Load([]mod.Entry{mod.Load(dir)}, base, nil, modrt.Options{})
	if err != nil || len(run.Views) != 1 {
		t.Fatal(base, err, run.PageErrors)
	}
	return run
}

func TestTownCommandsStopAtTheFailingLine(t *testing.T) {
	{
		f, _ := shopRoom(t, nil)
		f.Table.Units = shopCollection{{}, {name: "Wolf.3"}}
		f.Table.Mods.Creatures = map[int]mapload.ModCreature{1: mapload.NewModCreature("white", "Wolf.3", "other", "hound", 3)}
		for _, base := range []string{"rom1-en", "rom2-ru"} {
			run := townCommandMod(t, base, `if hero.kind == "hound" or hero.type == "white" or hero.kind == "druid":
    count_item(hero,"axe")
if press.view.book[0].word == "Blizzard" or press.view.items[0].kind == "armor":
    count_item(hero,"typo")
if hero.kind == "wrong":
    give_item(hero,"missing")`)
			warnings, err := f.CheckModPages(run)
			if err == nil || !strings.Contains(err.Error(), "missing") || len(warnings) != 2 || !strings.Contains(warnings[0], "typo") || !strings.Contains(warnings[1], "wrong") {
				t.Fatal(base, warnings, err)
			}
		}
	}
	const prefix = `if press.view.gold == 495:
    ui.message("next")
    return
ui.message("before")
ui.close()
if pay(5) != 495:
    fail("purse")
`
	for _, tc := range []struct{ name, command, reason, fault string }{
		{"pay", "pay(496)", "need 496", ""},
		{"skill", `modify_skill(hero, "fire", 101)`, "limit load.mods.skill.fire", ""},
		{"stat", `modify_stat(hero, "body", -2147483648)`, "limit mods.room.body", ""},
		{"hp", "modify_hp(hero, -hero.hp)", "limit mapdebug.health", ""},
		{"mana", "modify_mana(hero, -hero.mana - 1)", "limit mapdebug.mana", ""},
		{"maximum", `if modify_mana(hero, hero.max_mana + 1) != hero.max_mana or modify_hp(hero, 5000) != hero.max_hp:
    fail("maximum")
refuse("full")`, "full", ""},
		{"gold", "modify_gold(hero, 2147483647)", "limit mapdebug.gold", ""},
		{"item", `if has_room(hero, "axe"): fail("room")
give_item(hero, "axe")`, "mods.act.item", ""},
		{"pack", `take_item(hero, "axe")`, "mods.act.pack", ""},
		{"count", `give_item(hero, "axe", pay(0) * 3)`, "", "give_item: count takes 1 to 1000"},
		{"room", `if not has_room(hero, "axe"): fail("no room")
refuse("room")`, "room", ""},
		{"room word", `has_room(hero, "missing")`, "", "no item is called"},
		{"spawn", `spawn_unit("orc_sword", 1, 1)`, "mods.act.map", ""},
		{"remove", "remove_unit(hero)", "mods.act.map", ""},
		{"hurt", "deal_damage(hero, 1)", "mods.act.map", ""},
		{"cast", "cast_spell(hero, 'Heal', hero)", "mods.act.map", ""},
		{"order", "order_unit(hero, 'guard')", "mods.act.map", ""},
		{"cell", "cell(1, 1)", "", "there is no map here"},
		{"units", "get_units()", "mods.act.map", ""},
		{"relation", `set_relation(1, 2, "ally")`, "mods.act.map", ""},
		{"chance", `if not chance(100) or chance(0): fail("chance")
refuse("drawn")`, "drawn", ""},
		{"percent", "chance(101)", "", "chance needs a whole percent"},
		{"players", "get_players()", "", "there is no map here"},
		{"author", `refuse(tr("stop", "стой"))`, "stop", ""},
		{"error", `fail("broken")`, "", "broken"},
		{"steps", "for outer in range(100):\n    for inner in range(100):\n        total = inner + outer", "", "step"},
		{"calls", "for step in range(62):\n    pay(0)", "", "64 acting calls"},
		{"negative", "pay(-1)", "", "pay needs"},
		{"word", `give_item(hero, "missing")`, "", "unknown item"},
		{"effect", `enchant_item(hero, find_item("axe"), "missing", 1)`, "", "enchant_item"},
		{"amount", `enchant_item(hero, find_item("axe"), "body", 0)`, "", "enchant_item"},
		{"keyword", `enchant_item(hero, find_item("axe"), "body", 1, bad=2)`, "", "enchant_item"},
		{"experience", "give_experience(hero, -1)", "", "expected experience"},
		{"party", "give_experience(press.view.party, 1)", "", "one hero at a time"},
		{"zero", `if pay(0) != 495 or modify_gold(hero, 0) != 495 or modify_hp(hero, 0) != hero.hp or modify_mana(hero, 0) != hero.mana:
    fail("pools")
if modify_skill(hero, "fire", 0) != hero.skills[0].level or modify_stat(hero, "body", 0) != hero.stats[0].value or give_experience(hero, 0):
    fail("ratings")
refuse("done")`, "done", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pack []uint16
			if tc.name == "item" {
				pack = []uint16{0x0101}
			}
			f, s := shopRoom(t, pack)
			if tc.name == "item" {
				s.row.packUnits = 1
			}
			townPotionMember(&f.Carried[0], f.Table)
			before := f.cityBookCandidate()
			entry := townCommandEntry(t, "rom1-en", prefix+tc.command+"\npay(1)")
			view := modui.View{Snapshot: s.memberValues(f.Carried[0], 0).Snapshot}
			row, err := entry.Fill(view)
			if err != nil {
				t.Fatal(err)
			}
			call := modui.Press{State: s.ModAct(), Word: func(key string) string {
				switch key {
				case "mods.act.pay":
					return "need %d"
				case "mods.act.value":
					return "limit %s"
				}
				return key
			}}
			got, err := entry.Press(view, row.Children[0], -1, call)
			if tc.fault == "" {
				if err != nil || strings.Join(got.Messages, "|") != "before|"+tc.reason {
					t.Fatal(got, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "main.star:") || !strings.Contains(err.Error(), tc.fault) || strings.Join(got.Messages, "|") != "before" {
				t.Fatal(got, err)
			}
			if len(got.Children) != 1 || got.Children[0].Kind != "close" {
				t.Fatal(got)
			}
			kept := reflect.DeepEqual(before.Carried, f.Carried)
			if left := s.memberValues(f.Carried[0], 0); tc.name == "maximum" {
				kept = left.Hero.HP == left.Hero.MaxHP && left.Hero.Mana == left.MaxMana
			}
			if f.Town.Gold() != 495 || !kept ||
				!reflect.DeepEqual(before.Town.cityObjects, f.Town.cityObjects) ||
				!reflect.DeepEqual(before.Shop, f.Shop) || !reflect.DeepEqual(before.originalCity, f.originalCity) {
				t.Fatal("only the first payment should stand", f.Town.Gold())
			}
			view.Snapshot = s.memberValues(f.Carried[0], 0).Snapshot
			page, err := entry.Fill(view)
			if err != nil || page.Children[0].Label != "495" {
				t.Fatal(page, err)
			}
			if again, err := entry.Press(view, page.Children[0], -1, call); err != nil || strings.Join(again.Messages, "") != "next" {
				t.Fatal(again, err)
			}
		})
	}
	f, s := shopRoom(t, nil)
	townPotionMember(&f.Carried[0], f.Table)
	var hero rules.Target
	hero.ID, hero.Member = 1, f.Carried[0].ID
	gains, err := s.ModAct().GiveExperience(hero, 5000, data.SkillAxe)
	width := mapload.TableRules(f.Table).SkillXP(1)
	if err != nil || len(gains) != 1 || gains[0].Amount != int64(width) || gains[0].Unit.ID != hero.ID ||
		f.Carried[0].Carry.SkillXP[data.SkillAxe] != width || f.Carried[0].Hero.Skill[data.SkillAxe] != 1 ||
		gains[0].Unit.HP != 17 || gains[0].Unit.Mana != 19 {
		t.Fatalf("single town payment: %v, %v", gains, err)
	}
	f, s = shopRoom(t, nil)
	townPotionMember(&f.Carried[0], f.Table)
	entry := townCommandEntry(t, "rom1-en", `if pay(5) != press.view.gold - 5 or modify_gold(hero, 2) != press.view.gold - 3:
    fail("gold")
if modify_skill(hero, "fire", 1) != hero.skills[0].level + 1:
    fail("skill")
if modify_stat(hero, "body", 1) != hero.stats[0].value + 1:
    fail("stat")
if modify_hp(hero, 1) != hero.hp + 1 or modify_mana(hero, 1) != hero.mana + 1:
    fail("pools")
gains = give_experience(hero, 1, "water")
if len(gains) != 1 or gains[0].amount != 1 or modify_hp(gains[0].unit, 0) != hero.hp + 1:
    fail("gain")
if give_item(hero, "axe") != None:
    fail("item")
refuse("end")
pay(1)`)
	view := modui.View{Snapshot: s.memberValues(f.Carried[0], 0).Snapshot}
	was := s.memberValues(f.Carried[0], 0)
	page, err := entry.Fill(view)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := entry.Press(view, page.Children[0], -1, modui.Press{State: s.ModAct(), Word: func(key string) string { return key }})
	now := s.memberValues(f.Carried[0], 0)
	if err != nil || strings.Join(answer.Messages, "") != "end" || now.Gold != 497 ||
		now.Hero.HP != view.Hero.HP+1 || now.Hero.Mana != view.Hero.Mana+1 ||
		now.Skills[0].Value != was.Skills[0].Value+1 || now.Stats[0].Value != was.Stats[0].Value+1 ||
		len(s.shopPackStacks()) != 1 {
		t.Fatal(answer, err, now)
	}

	f, s = shopRoom(t, nil)
	townPotionMember(&f.Carried[0], f.Table)
	friend := mapload.PartyMember{Carry: &mapload.Carry{}}
	townPotionMember(&friend, f.Table)
	friend.ID, friend.StartingHero = "friend", false
	f.Carried = append(f.Carried, friend)
	f.Table.Names = data.ItemNames{0x0101: "Shown"}
	entry = townCommandEntry(t, "rom1-en", `friend = press.view.party[1]
if len(press.view.party) != 2 or friend.id != 2:
    fail("party")
had = friend.hp
level = modify_skill(friend, "fire", 1)
body = modify_stat(friend, "body", 1)
if modify_hp(friend, 1) != had + 1 or modify_hp(press.view.party[1], 0) != had + 1:
    fail("pool")
if friend.hp != had or friend.skills[0].level != level - 1 or friend.stats[0].value != body - 1:
    fail("the start moved")
gains = give_experience(friend, 1, "water")
late = gains[0].unit
if late.id != 2 or late.kind != "human" or late.hp != had + 1 or late.skills[0].level != level or late.stats[0].value != body or late.mage != True:
    fail("a gain shows the new values")
give_item(friend, "axe", 4)
take_item(friend, "axe", count=3)
if count_item(friend, "axe") != 0 or len(friend.pack) != 0:
    fail("the pack moved")
give_item(friend, "Shown")`)
	view = modui.View{Snapshot: s.memberValues(f.Carried[0], 0).Snapshot}
	if page, err = entry.Fill(view); err != nil {
		t.Fatal(err)
	}
	answer, err = entry.Press(view, page.Children[0], -1, modui.Press{State: s.ModAct(), Word: func(key string) string { return key }})
	if err == nil || !strings.Contains(err.Error(), `unknown item "Shown"`) {
		t.Fatal(answer, err)
	}
	if n, known := s.memberUnits().CountItem(2, "axe"); n != 1 || !known {
		t.Fatal(n, known)
	}
}

func townSaveFixture(t *testing.T, base string) *FrontEnd {
	t.Helper()
	var f *FrontEnd
	if base == "rom1-en" {
		f = currentTrainingCity(t)
	} else {
		hero := secondFixtureHero()
		hero.identity = 21
		raw := secondFixtureTown("town", hero, 44)
		f, _, _ = secondCampaignFixtureFiles(t, false)
		f.Table = secondDollTable()
		humans := make(dbCollection, 30)
		humans[28] = actorRegistryTable().Humans.(dbCollection)[1]
		humans[28].name = "Start_Gildarius"
		f.Table.Humans = humans
		if _, town, err := f.RestoreOriginal(raw); err != nil || !town {
			t.Fatal(town, err)
		}
	}
	return f
}

func TestTownSaveKeepsCommandsBeforeRefusal(t *testing.T) {
	for _, base := range []string{"rom1-en", "rom2-en"} {
		t.Run(base, func(t *testing.T) {
			f := townSaveFixture(t, base)
			s := f.TownScreen().(*townScreen)
			i, _ := s.modMember()
			if i < 0 {
				t.Fatal("missing hero")
			}
			view := modui.View{Snapshot: s.memberValues(f.Carried[i], i).Snapshot}
			entry := townCommandEntry(t, base, `pay(7)
modify_hp(hero, -1)
refuse("stop")
pay(2)`)
			page, err := entry.Fill(view)
			if err != nil {
				t.Fatal(err)
			}
			result, err := entry.Press(view, page.Children[0], -1, modui.Press{State: s.ModAct(), Word: func(key string) string { return key }})
			if err != nil || strings.Join(result.Messages, "") != "stop" {
				t.Fatal(result, err)
			}
			cold := cityShopColdLoad(t, f)
			loaded := cold.TownScreen().(*townScreen)
			i, _ = loaded.modMember()
			if i < 0 {
				t.Fatal("missing loaded hero")
			}
			got := loaded.memberValues(cold.Carried[i], i)
			if got.Member != view.Member || got.Gold != view.Gold-7 || got.Hero.HP != view.Hero.HP-1 {
				t.Fatal(view.Snapshot, got)
			}
		})
	}
}

func forgeTable() *mapload.Table {
	t := fixtureItemTable(5, 3, 4)
	t.Shapes = fixtureScale{names: []string{"Common", "Very Rare"}, doubles: [][]float64{unitScale(1).EntryDoubles(0), unitScale(1).EntryDoubles(0)}}
	t.Materials = fixtureScale{names: []string{"Iron", "Leather", "Hard Leather", 15: "None"}, doubles: make([][]float64, 16)}
	for i := range 16 {
		t.Materials.(fixtureScale).doubles[i] = unitScale(1).EntryDoubles(i)
	}
	weapons := t.Weapons.(*fixtureCollection)
	p := weapons.params[1]
	p[6], p[7], p[8], p[9], p[11], p[15] = 3, 8, 4, 2, 6, 1
	weapons.raw[1] = data.ItemMaskRaw([data.ShopShapes]uint16{1, 1 << 2})
	t.Armors.(*fixtureCollection).params[2][10] = 3
	magic := &fixtureCollection{names: make([]string, 128), params: make([][]int32, 128)}
	for _, tag := range []uint8{8, 15, sim.ItemEffectCast} {
		magic.params[tag] = []int32{2, 1, 100}
	}
	t.Magic = magic
	t.MagicItems = potionShopRows{{}, {"Potion Health Regeneration", "healthRegeneration=100:duration=60"}}
	return t
}

func TestScriptItemCatalogue(t *testing.T) {
	if rows, err := mapload.NewScriptWords(&mapload.Table{}).ItemList("row", "", ""); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	f, town := shopRoom(t, nil)
	f.Table = forgeTable()
	shapes := f.Table.Shapes.(fixtureScale)
	shapes.names = append(shapes.names, "", "", "", "", "Fine")
	shapes.doubles = append(shapes.doubles, nil, nil, nil, nil, unitScale(1).EntryDoubles(0))
	f.Table.Shapes = shapes
	armor := f.Table.Armors.(*fixtureCollection)
	armor.raw[3] = append(armor.raw[3], 0, 0, 1, 0)
	f.Table.Mods.Items = []mapload.ModItem{{Code: 0x0703, Key: "Chain Mail", Position: mod.WearPosition{Key: "lining", Slot: 18}}}
	w, e := unitBlow(t, 1)
	words := mapload.NewScriptWords(f.Table)
	w.SetScriptWords(words)
	const numbers = `    x = find_item("Dagger", material="Iron")
    if x == None or x.price != 100 or x.weight != 5 or x.capacity != 1 or x.free != 1: fail("cost")
    if x.damage_min != 3 or x.damage_max != 8 or x.to_hit != 4 or x.defence != 2 or x.range != 6: fail("weapon")
    if x.armor != 0 or x.slot != "weapon" or x.wearer != "fighter" or x.count != 1 or x.worn != 0: fail("use")
    if x.word != "Iron Dagger" or x.kind != "weapon" or len(x.effects) != 0: fail("identity")
    cap = find_item("Iron Cap")
    if cap.armor != 3 or cap.defence != 10 or cap.damage_min != 0 or cap.slot != "head" or cap.wearer != "any" or cap.two_handed: fail("cap")
`
	const choices = `    rows = item_rows(slot="weapon")
    if len(rows) != 1 or rows[0].word != "Dagger" or item_rows("ring"): fail("rows")
    tiers = item_tiers("Dagger")
    if len(tiers) != 2 or tiers[1].word != "Very Rare": fail("tiers")
    mats = item_materials(row=rows[0].word, tier="Very_Rare")
    if len(mats) != 1 or mats[0].word != "Hard Leather": fail("materials")
    if find_item("Dagger","Very_Rare","Hard_Leather") == None: fail("pair")
`
	const misses = `    potion = find_item("Potion Health Regeneration")
    if potion.capacity != 0 or potion.free != 0: fail("potion")
    if find_item("Soft Mail","Common","Leather") == None: fail("implied shape")
    if find_item("Dagger","Common","Leather") != None or find_item("Dagger","Very Rare") != None: fail("missing pair")
    if find_item("unknown") != None or find_item("Cap","unknown","Iron") != None or find_item("Cap",material="Mud") != None: fail("unknown")
`
	for _, body := range []string{numbers, choices, misses, `    row = item_rows("lining")[0]
    if len(item_tiers(row.word)) != 2 or find_item(row.word,"Fine","Iron").slot != "lining": fail("last mask")
    if len(item_rows()) != 5 or len(item_tiers()) != 3 or len(item_materials()) != 4: fail("all")
    if len(item_materials("Soft Mail")) != 2 or len(item_materials(tier="Very Rare")) != 1: fail("filters")
`, "    if e.attacker.worn[0].damage_min != 3: fail('held')\n"} {
		unitScripts(t, modrt.Options{Report: func(s string) { t.Error(s) }}, "def on_attack_finished(e):\n"+body).Decision(rules.AttackFinished).Decide(e, false)
	}
	for expr, want := range map[string]string{
		`find_item("Iron Cap").lines`: "use word", `find_item("Iron Cap").name`: "use word", `item_rows()[0].name`: "use word",
		`item_rows("nose")`: "nose", `item_tiers("bad")`: "bad", `item_materials("Cap","Epic")`: "Epic",
		`find_item(4)`: "find_item", `find_item("Cap",tier=42)`: "find_item", `item_tiers(foo=1)`: "item_tiers", `item_materials(5)`: "item_materials", `item_rows(3)`: "item_rows",
	} {
		var faults []string
		unitScripts(t, modrt.Options{Report: func(s string) { faults = append(faults, s) }}, "def on_attack_finished(e):\n    a = "+expr+"\n").Decision(rules.AttackFinished).Decide(e, false)
		if len(faults) != 1 || !strings.Contains(faults[0], want) {
			t.Errorf("%s: %v", expr, faults)
		}
	}
	run := townPageMod(t, "rom1-en", `ui.entry("town","Forge",room,hero="any")
def room(v):
`+numbers+choices+misses+`    if not rows[0].name or not tiers[1].name or not mats[0].name or not x.name: fail("names")
    if len(x.lines) != 4: fail("lines")
    return ui.window("Forge",ui.item(x),ui.value(x.name,x.price))
`)
	for _, snap := range []modui.Snapshot{{Units: town.memberUnits()}, {SampleItems: town.memberUnits()}} {
		if _, err := run.Views[0].Fill(modui.View{Snapshot: snap}); err != nil {
			t.Fatal(err)
		}
	}
	item := sim.ItemInstance{Code: 0x0101, Effects: []sim.ItemEffect{{Kind: 15, Operand: 3}, {Kind: sim.ItemEffectCast, Operand: shopstock.PackCast(1, 7)}}}
	held := sim.Holdings{Words: words, Pack: []sim.ItemStack{{ItemInstance: item, Count: 1}}}
	if got := held.Item(rules.ItemRef{Cell: 1}); got.Free != -5 || got.Defence != 2 {
		t.Fatal(got)
	}
	item.Code = 0x0602
	held.Pack[0].ItemInstance = item
	if got := held.Item(rules.ItemRef{Cell: 1}); got.Free != -19 {
		t.Fatal(got)
	}
	f.Table.Mods.HeldWeaponRows = map[int]bool{1: true}
	check := townCommandMod(t, "rom1-en", `find_item("unknown")
item_rows("nose")
item_tiers("bad")
item_materials("Cap","Epic")
find_item("Cap",material="Mud")
find_item("Dagger","Common","Leather")
give_item(hero,"Dagger")
give_item(hero,"Leather Dagger")`)
	warnings, err := f.CheckModPages(check)
	if err != nil || len(warnings) != 8 {
		t.Fatal(warnings, err)
	}
	for i, word := range []string{"unknown", "nose", "bad", "Epic", "Mud", "Leather", "Common, None", "Leather Dagger"} {
		if !strings.Contains(warnings[i], word) || !strings.Contains(warnings[i], "main.star:") {
			t.Error(warnings[i])
		}
	}
}

func roomControls(page modui.Row) map[string]modui.Row {
	out := map[string]modui.Row{}
	var walk func(modui.Row)
	walk = func(r modui.Row) {
		if r.ID != "" {
			out[r.ID] = r
		}
		if r.Kind == "item" || r.Kind == "value" {
			out[r.Kind] = r
		}
		for _, child := range r.Children {
			walk(child)
		}
	}
	walk(page)
	return out
}

func TestForgeExample(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"forge"})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		run, err := modrt.Load(mods, base, nil, modrt.Options{})
		if err != nil || len(run.PageErrors) != 0 || len(run.Views) != 1 {
			t.Fatal(base, err, run.PageErrors)
		}
		entry := run.Views[0]
		if entry.Town != "" || entry.Place != "town" || entry.At == nil || entry.At.X != 226 || entry.At.Y != 443 {
			t.Fatal(entry.Name)
		}
		f, town := shopRoom(t, nil)
		f.Table = forgeTable()
		townPotionMember(&f.Carried[0], f.Table)
		local := map[string]int{}
		view := func() modui.View {
			return modui.View{Snapshot: town.memberValues(f.Carried[0], 0).Snapshot, Local: local}
		}
		fill := func() modui.Row {
			t.Helper()
			page, err := entry.Fill(view())
			if err != nil || page.Kind != "room" || len(page.Children) != 2 {
				t.Fatal(base, page, err)
			}
			return page
		}
		first := roomControls(fill())
		if len(first["row"].Labels) != 1 || len(first["tier"].Labels) != 2 || len(first["material"].Labels) != 1 {
			t.Fatal(first)
		}
		local["place"] = 3
		local["row"] = 1
		if body := roomControls(fill()); len(body["row"].Labels) != 2 || len(body["tier"].Labels) != 1 || len(body["material"].Labels) != 1 {
			t.Fatal(body)
		}
		local["place"] = 10
		if empty := roomControls(fill()); len(empty["row"].Labels) != 0 || len(empty["tier"].Labels) != 0 || len(empty["material"].Labels) != 0 || empty["item"].Kind != "" {
			t.Fatal(empty)
		}
		local["place"], local["row"], local["tier"] = 0, 0, 1
		page := fill()
		chosen := roomControls(page)
		cells := chosen["item"].Cells
		if len(cells) != 1 || cells[0].Count != 0 || len(cells[0].Info) != 5 || cells[0].Name == "" || chosen["value"].Labels[0] != "100" || chosen["material"].Labels[0] == first["material"].Labels[0] {
			t.Fatal(chosen)
		}
		rows := page.Children[0].Children
		if len(rows) != 6 || rows[0].Children[0].Kind != "heading" || rows[0].Children[1].Labels[0] != "500" ||
			chosen["place"].Max != 5 || chosen["row"].Max != 5 || chosen["tier"].Max != 5 || chosen["material"].Max != 5 {
			t.Fatal(rows)
		}
		card := rows[5].Children
		if len(card) != 3 || len(card[1].Children) != 3 || card[1].Children[2].Kind != "text" || len(card[2].Children) != 4 {
			t.Fatal(card)
		}
		for i, line := range cells[0].Info[1:] {
			if got := card[2].Children[i].Label; got != strings.TrimPrefix(line, "#") {
				t.Errorf("card %q for %q", got, line)
			}
		}
		call := modui.Press{State: town.ModAct(), Word: func(key string) string {
			if key == "mods.act.pay" {
				return "need %d"
			}
			return key
		}}
		buy := func() modui.Row {
			t.Helper()
			answer, err := entry.Press(view(), chosen["buy"], -1, call)
			if err != nil {
				t.Fatal(base, err)
			}
			return answer
		}
		if result := buy(); len(result.Messages) != 0 || f.Town.Gold() != 400 {
			t.Fatal(base, result, f.Town.Gold())
		}
		if n, ok := town.memberUnits().CountItem(1, "Very Rare Hard Leather Dagger"); !ok || n != 1 {
			t.Fatal(n, ok)
		}
		f.Town.gold = 99
		before := mapload.CloneParty(f.Carried)
		if result := buy(); strings.Join(result.Messages, "") != "need 100" || f.Town.Gold() != 99 || !reflect.DeepEqual(before, f.Carried) {
			t.Fatal(base, result, f.Town.Gold())
		}
		f.Table = forgeTable()
		f.Table.Weapons.(*fixtureCollection).params[1][2] = 0
		if result := buy(); len(result.Messages) != 1 || f.Town.Gold() != 99 || !reflect.DeepEqual(before, f.Carried) {
			t.Fatal(base, result, f.Town.Gold())
		}
	}
}

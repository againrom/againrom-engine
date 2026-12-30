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
)

func townCommandEntry(t *testing.T, base, body string) modui.Entry {
	t.Helper()
	return townCommandMod(t, base, body).Views[0]
}

func townCommandMod(t *testing.T, base, body string) modrt.Result {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "practice")
	writeFileAll(t, filepath.Join(dir, mod.ManifestName), []byte("id='practice'\ntitle='Practice'\nversion='1'\napi=2\n"))
	writeFileAll(t, filepath.Join(dir, modrt.EntryName), []byte(`ui.entry("town", "Practice", room, hero="any")
def room(view):
    return ui.window("Practice", ui.button("buy", view.gold, on_press=buy))
def buy(press):
    hero = press.hero
    `+strings.ReplaceAll(body, "\n", "\n    ")+"\n"))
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
		{"mana", "modify_mana(hero, hero.max_mana + 1)", "limit mapdebug.mana", ""},
		{"gold", "modify_gold(hero, 2147483647)", "limit mapdebug.gold", ""},
		{"item", `give_item(hero, "axe")`, "mods.act.item", ""},
		{"author", `refuse(tr("stop", "стой"))`, "stop", ""},
		{"error", `fail("broken")`, "", "broken"},
		{"steps", "for outer in range(100):\n    for inner in range(100):\n        total = inner + outer", "", "step"},
		{"calls", "for step in range(62):\n    pay(0)", "", "64 acting calls"},
		{"negative", "pay(-1)", "", "pay needs"},
		{"word", `give_item(hero, "missing")`, "", "unknown item"},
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
			if f.Town.Gold() != 495 || !reflect.DeepEqual(before.Carried, f.Carried) ||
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
	var hero modui.Target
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
give_item(friend, "axe")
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

func TestTownSaveKeepsCommandsBeforeRefusal(t *testing.T) {
	for _, base := range []string{"rom1-en", "rom2-en"} {
		t.Run(base, func(t *testing.T) {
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

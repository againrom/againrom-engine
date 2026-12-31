package game

import (
	"slices"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestMissionLoadsUnderEditedMods(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		r := loadPracticeMemory(t, practiceMemory)
		f := startPracticeMission(t, r)
		w, hero := f.live.world, f.live.mission.ids[0]
		const count, hunt, rank = 1, 2, 3
		if !w.SetStateValue(0, count, 1) || !w.SetStateValue(0, hunt, 6) || !w.SetStateValue(hero, rank, 2) {
			t.Fatal("could not set mission, campaign and hero memory")
		}
		raw, _, _ := saveCurrentEffect(t, f)
		doc, mark := savedMark(t, raw)
		if mark.Mission == nil || len(mark.Mission.Fields) != 4 {
			t.Fatalf("missing field table %+v", mark.Mission)
		}
		fields := mark.Mission.Fields
		if fields[0].State || fields[0].Key != fields[hunt].Key || !fields[hunt].State || fields[hunt].Mission ||
			!fields[count].State || !fields[count].Mission || !fields[rank].State || !fields[rank].Hero {
			t.Fatalf("saved fields %+v", fields)
		}
		load := func(saved []byte, next modrt.Result, want []ui.ModMismatchRow, values ...int32) *FrontEnd {
			t.Helper()
			g := livePracticeFront(t, next)
			open, town, err := g.RestoreOriginal(saved)
			if town || (err == nil) != (len(want) == 0) {
				t.Fatalf("mission LOAD town=%v err=%v, want %+v", town, err, want)
			}
			if err != nil {
				if got := modLoadRows(t, err); !slices.Equal(got, want) {
					t.Fatalf("got %+v, want %+v", got, want)
				}
			}
			if err := g.App("Load").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			for i, value := range values {
				if got := g.live.world.LiveValue(g.live.mission.ids[0], int32(i)); got != value {
					t.Fatalf("field %d is %d, want %d", i, got, value)
				}
			}
			return g
		}
		version := loadPracticeMemory(t, practiceMemory)
		version.Set.Mods[0].Version = "2"
		load(raw, version, nil, 0, 1, 6, 2)
		newDefault := loadPracticeMemory(t, strings.Replace(practiceMemory, "default=-1", "default=6", 1))
		load(raw, newDefault, nil, 0, 1, 6, 2)

		body := practiceMemory[strings.Index(practiceMemory, "[hunt]"):]
		edited := loadPracticeMemory(t, strings.Replace(body, "max=8", "max=5", 1))
		want := []ui.ModMismatchRow{
			{Kind: ui.ModMismatchReset, Mod: "practice", Setting: "count"},
			{Kind: ui.ModMismatchReset, Mod: "practice", Setting: "hunt"},
		}
		g := load(raw, edited, want, 0, -1, 2)
		again, _, _ := saveCurrentEffect(t, g)
		load(again, edited, nil, 0, -1, 2)

		legacy := func(doc sav.DocumentData) []byte {
			t.Helper()
			if err := markDocumentForMods(&doc, r.Set, nil, nil, nil, nil, nil, nil); err != nil {
				t.Fatal(err)
			}
			data, err := sav.EncodeDocumentData(doc)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		load(legacy(doc), edited, want, 0, -1, 2)

		if err := w.SeatLiveSettings(append(w.LiveSettings(), sim.LiveSetting{Field: 0, Value: 1})); err != nil {
			t.Fatal(err)
		}
		_, changed, _ := saveCurrentEffect(t, f)
		load(legacy(changed), version, []ui.ModMismatchRow{{Kind: ui.ModMismatchUnnamedSettings}}, 0, 1, 6, 2)
	})
	for _, name := range []string{"text", "second game", "second game's hands", "version", "value", "order", "moved", "pack", "hand", "layer", "foe", "corpse", "sack", "position", "cap", "setting", "creature", "trigger", "size"} {
		t.Run(name, func(t *testing.T) {
			front := func() *FrontEnd { return globalsMillFront(t, globalsMillFolder) }
			f := front()
			var page *ui.App
			switch name {
			case "second game", "second game's hands":
				dir := secondGlobalsDir(t, secondGlobalsFiles(t, nil, nil))
				second, app, screen := secondGlobalsFront(t, dir)
				secondGlobalsEnter(t, second, app, screen)
				second.live.advanceNotice(ui.NoticeReply1)
				missionSteps(second.live, 1)
				f, page = second, app
				front = func() *FrontEnd {
					g, app, _ := secondGlobalsFront(t, dir)
					page = app
					return g
				}
			case "hand", "trigger":
				f = currentArchiveFixture(t)
				front = func() *FrontEnd { return itemMutationFront(t, 1) }
				if err := f.SetMods(f.Table.Rules, modTestSet(150), false); err != nil {
					t.Fatal(err)
				}
			default:
				openExtendedMission(t, f, 40)
			}
			save := func(g *FrontEnd) []byte {
				t.Helper()
				if page != nil {
					return secondPageSave(t, g, page)
				}
				return globalsSave(t, g, true)
			}
			set := f.ModSet()
			id := set.Mods[0].ID
			if name == "order" {
				set.Mods = append(set.Mods, mod.SetEntry{ID: "extra", Version: "1", Digest: "e"})
			}
			if name == "setting" || name == "value" {
				set.Mods[0].Settings = modTestSet(150).Mods[0].Settings
			}
			f.Table.Mods.Set = set
			w := f.live.world
			hero := f.live.mission.ids[0]
			actor := hero
			member := f.live.mission.party[0]
			who := member.Name
			if who == "" {
				who = f.live.shownName(hero)
			}
			item := mapload.ModItem{Mod: id, Key: "ring", Code: 0x0e71, StandInCode: 0x0e02}
			var want []ui.ModMismatchRow
			var refuse string
			var now []mapload.ModItem
			var target uint16
			var face uint16
			thing := func(g *FrontEnd, n int) uint16 {
				things := new(mapload.Things)
				x, err := things.Add(mapload.Thing{Mod: id, Key: "token", Code: data.ItemCode(0x0101)}, n, func(data.ItemCode) bool { return true })
				if err != nil {
					t.Fatal(err)
				}
				g.Table.Mods.Things = things
				return uint16(x.Face)
			}
			switch name {
			case "pack", "foe", "moved", "hand", "sack", "corpse", "position", "layer":
				kind := ui.ModMismatchItemPack
				switch name {
				case "hand":
					stock := sim.Stock{ID: hero}
					stock.EquippedItems[0] = shieldWearWeapon(swGreatswordCode)
					if !w.ReplaceStock(stock) {
						t.Fatal("hand")
					}
					item.Code, item.Row = swGreatswordCode, uint8(data.ItemCode(swGreatswordCode).D())
					item.StandInCode, item.StandInRow = item.Code, item.Row
					kind = ui.ModMismatchItemWorn
				case "layer", "position":
					kind = ui.ModMismatchItemWorn
					if name == "position" {
						kind = ui.ModMismatchLayer
						now = []mapload.ModItem{item}
						target = item.Code
					}
					item.Position = mod.WearPosition{Key: "cloak", Slot: sim.EquipSlots + 1}
					if !w.SetPositions(hero, []sim.Position{{Key: "cloak", Slot: item.Position.Slot, Item: sim.PlainItem(item.Code)}}) {
						t.Fatal("position")
					}
				case "sack":
					if !w.CheatAddItem(hero, sim.PlainStack(item.Code, 1)) {
						t.Fatal("sack item")
					}
					e, _ := w.Entity(hero)
					pack, _ := w.CarriedStacks(hero)
					slot := slices.IndexFunc(pack, func(s sim.ItemStack) bool { return s.Code == item.Code })
					if slot < 0 {
						t.Fatal("drop slot")
					}
					sim.Step(w, []sim.Command{sim.DropCarried(hero, sim.ItemSlot(slot), sim.CellPoint{X: e.X, Y: e.Y})})
					if sacks := w.Sacks(); len(sacks) != 1 || !slices.Equal(sacks[0].Items, []uint16{item.Code}) {
						t.Fatal("the item did not reach the ground")
					}
					kind, who = ui.ModMismatchGround, ""
				case "corpse":
					actor = 77
					if err := w.ImportCurrentTerminalActors([]sim.CurrentTerminalActor{{ID: actor, HP: -601, Stage: 4, Cell: 0x0f0f, MaxHP: 31, MaxHPPresent: true}}); err != nil {
						t.Fatal(err)
					}
					body := sim.BodyEntity(raiseSAVBody(actor, sim.DecayBones, -601, 0))
					body.X, body.Y, body.MaxHP, body.TokenSize, body.Capacity = 15, 15, 31, 1, data.UnitCapacity()
					if err := w.RestoreDeadBodies([]sim.DeadBody{{ID: actor, Body: &body, Carried: []sim.ItemStack{sim.PlainStack(item.Code, 1)}}}); err != nil {
						t.Fatal(err)
					}
					who = "a unit"
				default:
					if name == "foe" {
						for _, e := range w.Entities() {
							if !slices.Contains(f.live.mission.ids, e.ID) {
								actor = e.ID
								break
							}
						}
						if actor == hero {
							t.Fatal("no other actor")
						}
						who = f.live.shownName(actor)
						if who == "" {
							e, _ := w.Entity(actor)
							who = sourceActorDefinitionName(f.Table, e.SourceBinding)
						}
						if who == "" {
							who = "a unit"
						}
					}
					if !w.CheatAddItem(actor, sim.StackItem(sim.PlainItem(item.Code), 1)) {
						t.Fatal("pack")
					}
				}
				f.Table.Mods.Items = []mapload.ModItem{item}
				if name == "moved" {
					next := item
					next.Code = 0x0e72
					target = next.Code
					now = []mapload.ModItem{next}
				} else {
					want = []ui.ModMismatchRow{{Kind: kind, Who: who, Mod: id, What: item.Key}}
				}
			case "second game's hands":
				for i, it := range []sim.ItemInstance{secondBagWornWeapon, secondBagWornArmour} {
					row := uint8(data.ItemCode(it.Code).D())
					m := mapload.ModItem{Mod: id, Key: []string{"blade", "mail"}[i], Code: it.Code, Row: row, StandInCode: it.Code, StandInRow: row}
					f.Table.Mods.Items = append(f.Table.Mods.Items, m)
					want = append(want, ui.ModMismatchRow{Kind: ui.ModMismatchItemWorn, Mod: id, What: m.Key})
				}
			case "cap":
				what := "blade"
				if member.Mage {
					what = "fire"
				}
				want = []ui.ModMismatchRow{{Kind: ui.ModMismatchSkill, Who: who, What: what, Saved: "120", Current: "110"}}
			case "setting":
				want = []ui.ModMismatchRow{{Kind: ui.ModMismatchReset, Mod: id, Setting: "skill_cap"}}
			case "creature":
				want = []ui.ModMismatchRow{{Kind: ui.ModMismatchCreature, Mod: id, What: "dragon"}}
			case "size":
				refuse = "size"
			case "trigger":
				face = thing(f, 1)
				if _, err := f.Table.Mods.Things.Add(mapload.Thing{Mod: id, Key: "unused", Code: 0x0102}, 1, func(data.ItemCode) bool { return true }); err != nil {
					t.Fatal(err)
				}
				give := sim.ScriptInstant{Op: sim.ScriptInstantAddItem, Item: face, HasItem: true, Unit: hero, HasUnit: true}
				program, err := sim.NewExtendedScript(w.Script().Dialect(), 100, nil, []sim.ScriptInstant{give}, nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := w.RestoreScriptProgram(program); err != nil {
					t.Fatal(err)
				}
			}
			globals := w.ScriptGlobals()
			raw := save(f)
			var height uint8
			switch name {
			case "text":
				height = w.CurrentPolicy().Terrain.Height[0] ^ 1
				raw = (weaponMemoryMission{}).rewriteActions(t, raw, func(a *currentActionData) {
					a.Policy.TerrainCells = slices.DeleteFunc(a.Policy.TerrainCells, func(c sim.CurrentTerrainCell) bool { return c.Cell == 0 })
					a.Policy.TerrainCells = append([]sim.CurrentTerrainCell{{Height: &height}}, a.Policy.TerrainCells...)
				})
			case "trigger":
				_, mark := savedMark(t, raw)
				if mark.Mission == nil || len(mark.Mission.Things) != 1 || mark.Mission.Things[face].Key != "token" || mark.Mission.Units != nil || mark.Mission.Buildings != nil {
					t.Fatalf("unexpected mission names %+v", mark.Mission)
				}
			case "hand":
				_, mark := savedMark(t, raw)
				if len(mark.Items) != 1 {
					t.Fatalf("expected one marked weapon, got %v", mark.Items)
				}
			case "corpse":
				doc, mark := savedMark(t, raw)
				if len(mark.Items) != 1 || len(doc.DeadActors) != 1 {
					t.Fatalf("body SAVE has %d dead roots and %d marked items", len(doc.DeadActors), len(mark.Items))
				}
				refs, _ := savedObjectRefs(&doc.Objects[doc.DeadActors[0]-1], "Inventory")
				if !slices.Contains(refs, archiveIndex(mark.Items[0].Object+1)) {
					t.Fatal("body did not save its item")
				}
			case "creature", "cap", "size":
				doc, m := savedMark(t, raw)
				switch name {
				case "cap":
					a, err := readCurrentActions(&doc)
					if err != nil {
						t.Fatal(err)
					}
					i := slices.IndexFunc(a.Bindings, func(b currentActionBinding) bool {
						return !b.Structure && !b.Missing && b.ID == hero
					})
					if i < 0 {
						t.Fatal("no saved hero")
					}
					raiseActor(t, &doc, int(a.Bindings[i].Object)-1, 120)
				case "creature":
					m.Mission.Units = map[int]mapload.ModClassName{}
					visitClasses(&doc, func(s classSite) {
						if doc.Objects[s.object].Class == "Unit" {
							m.Mission.Units[s.id] = mapload.ModClassName{Mod: id, Key: "dragon", Row: s.row}
						}
					})
				case "size":
					m.Mission.Width++
				}
				if err := markDocumentForMods(&doc, set, nil, nil, nil, nil, nil, nil, &Snapshot{modNames: m.Mission}); err != nil {
					t.Fatal(err)
				}
				var err error
				raw, err = sav.EncodeDocumentData(doc)
				if err != nil {
					t.Fatal(err)
				}
			}
			changed := modFilesEdited(set)
			switch name {
			case "version":
				changed.Mods[0].Version = "2.0.0"
			case "setting":
				changed.Mods[0].Settings = nil
			case "value":
				changed.Mods[0].Settings = modTestSet(140).Mods[0].Settings
			case "order":
				changed.Mods = slices.Clone(set.Mods)
				slices.Reverse(changed.Mods)
			}
			for pass := range 2 {
				g := front()
				g.Table.Mods.Items = now
				if name == "trigger" {
					face = thing(g, 2)
				}
				r := g.Table.Rules
				if name == "cap" {
					var err error
					r, err = rules.New(rules.Params{SkillCap: 110})
					if err != nil {
						t.Fatal(err)
					}
				}
				g.Table.Rules, g.Table.Mods.Set = r, changed
				open, town, err := g.RestoreOriginal(raw)
				if refuse != "" {
					if err == nil || !strings.Contains(err.Error(), refuse) {
						t.Fatalf("expected %s: %v", refuse, err)
					}
					return
				}
				var got []ui.ModMismatchRow
				if err != nil {
					got = slices.Clone(modLoadRows(t, err))
				}
				if name == "second game's hands" {
					for i := range got {
						got[i].Who = "" // the hero, by the name his record gives
					}
				}
				if town || !slices.Equal(got, want) {
					t.Fatalf("pass %d: got %+v want %+v", pass, got, want)
				}
				app := page
				if app == nil {
					app = g.App("changed mission")
				}
				if err := app.OpenMission(open); err != nil {
					t.Fatal(err)
				}
				loaded := g.live.world
				if name == "text" && loaded.CurrentPolicy().Terrain.Height[0] != height {
					t.Fatal("lost saved terrain change")
				}
				pack, _ := loaded.Carried(actor)
				worn, _ := loaded.EquippedItems(actor)
				if target != 0 && !slices.Contains(pack, target) || target != item.Code && slices.Contains(pack, item.Code) || slices.Contains(pack, item.StandInCode) {
					t.Fatalf("pack %v", pack)
				}
				switch name {
				case "creature":
					if len(loaded.Entities()) != len(g.live.mission.ids) || len(loaded.DeadBodies()) != 0 {
						t.Fatal("the creature is on the map, or fell")
					}
				case "layer", "position":
					if len(loaded.Positions(hero)) != 0 {
						t.Fatal("still worn")
					}
				case "hand", "second game's hands":
					if !worn[0].Empty() || !worn[2].Empty() {
						t.Fatal("hand")
					}
				case "corpse":
					if !slices.ContainsFunc(loaded.DeadBodies(), func(b sim.DeadBody) bool {
						return b.ID == actor && b.Body != nil && len(b.Carried) == 0
					}) {
						t.Fatal("missing body or retained item")
					}
				case "sack":
					if len(loaded.Sacks()) != 0 {
						t.Fatal("empty sack")
					}
				case "trigger":
					if ops := loaded.Script().Instants(); len(ops) != 1 || !ops[0].HasItem || ops[0].Item != face {
						t.Fatalf("trigger %v, want item %d", ops, face)
					}
				case "cap":
					if e, ok := loaded.Entity(hero); !ok || e.Skill[1] != 110 {
						t.Fatalf("skill %v", e.Skill)
					}
				default:
					if got := loaded.ScriptGlobals(); !slices.Equal(got, globals) {
						t.Fatalf("pass %d: globals %v, saved %v", pass, got, globals)
					}
				}
				if pass == 0 {
					raw = save(g)
					want = nil
				}
			}
		})
	}
}

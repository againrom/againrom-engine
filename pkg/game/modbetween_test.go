package game

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The scripts hear of a win once, before what follows it opens, with the
// mission that opens next. A loss, a restart, a mission left, the last mission
// and a win no player took tell them nothing. A chain of a mod's missions is
// told of where the campaign's own party won or plays next, and at its end.
func TestBetweenMissionsIsToldOnceAWin(t *testing.T) {
	const script = `def on_between_missions(e):
    if len(e.party) != 1 or e.party[0].hp < 1:
        fail("the party")
    if get_hires()[13].count != 2:
        fail("the hires have not recovered")
`
	list := func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) { return ui.NoticeToMapList, "", nil }
	menu := func(...ui.NoticeAction) (ui.NoticeDest, string, ui.MapOpener) { return ui.NoticeToMenu, "", nil }
	for _, c := range []struct {
		name    string
		auto    map[int]int
		last    map[int]bool
		outcome sim.Outcome
		direct  bool
		action  ui.NoticeAction
		dest    ui.NoticeDest
		told    string
	}{
		{name: "the next mission", auto: map[int]int{10: 20}, outcome: sim.OutcomeWon, action: ui.NoticeAdvance, dest: ui.NoticeToMission, told: "mission 10 next 20 "},
		{name: "the town", outcome: sim.OutcomeWon, action: ui.NoticeAdvance, dest: ui.NoticeToTown, told: "mission 10 next 0 "},
		{name: "the last mission", last: map[int]bool{10: true}, outcome: sim.OutcomeWon, action: ui.NoticeAdvance, dest: ui.NoticeToEnding},
		{name: "a loss", outcome: sim.OutcomeLost, action: ui.NoticeExitMain, dest: ui.NoticeToMenu},
		{name: "a restart", action: ui.NoticeRestart, dest: ui.NoticeToMission},
		{name: "a mission left", action: ui.NoticeAbandon, dest: ui.NoticeToTown},
		{name: "a win no player took", outcome: sim.OutcomeWon, direct: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var told []string
			r, err := modrt.Load(liveMod(t, "", script), "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) },
				Trace: func(s string) {
					if strings.Contains(s, "on_between_missions") {
						told = append(told, s)
					}
				}})
			if err != nil {
				t.Fatal(err)
			}
			f := livePracticeFront(t, r)
			campaign := Campaign{Main: []int{10, 20}, Offered: []int{10}, Auto: c.auto, Last: c.last,
				Chapters: map[int]Chapter{10: {Mission: 10}, 20: {Mission: 20}}}
			f.Campaign, f.Town, f.Font = resolved(campaign, nil), NewTown(campaign), resolved(missionFont(), nil)
			f.Town.open = true
			f.Town.mercPool[14], f.Town.mercCapacity[14] = 1, 3
			party := f.ChargenParty(ui.ChargenResult{Name: "Hunter", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
			if err := f.App("Start").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
				t.Fatal(err)
			}
			f.live.tick()
			ms := f.live.mission.state
			if c.outcome != sim.OutcomeUndecided {
				f.live.mission.outcome = c.outcome
			}
			if c.direct {
				if next, line := f.FinishMissionWithRoster(10, ms.Party, ms.World, ms.Start.IDs, ms.Start.Roster); next < 0 {
					t.Fatal(line)
				}
			} else {
				advance := ui.MapAdvance(list)
				if c.outcome == sim.OutcomeLost {
					advance = menu
				}
				if dest, line, _ := f.continuity(10, ms, advance)(c.action); dest != c.dest {
					t.Fatalf("it led to %v: %s", dest, line)
				}
			}
			if want := c.told != ""; len(told) > 1 || want != (len(told) == 1) || !slices.ContainsFunc(append(told, ""), func(s string) bool { return strings.Contains(s, c.told) }) {
				t.Fatalf("told %q, want %q", told, c.told)
			}
		})
	}

	// A squad of 9 has 7 men at mission 20's win, of whom the script takes 4. A
	// mission the main party wins gives one back, one the companion wins none.
	const guest, main = "guest = 22", "party = \"main\""
	for _, c := range []struct {
		name, first, second string
		told                []string
		men                 int32
	}{
		{"two links of a companion", guest, guest, []string{"mission 20 next 25 ", "", "mission 26 next 0 "}, 3},
		{"the main party, then a companion", main, guest, []string{"mission 20 next 25 ", "mission 25 next 26 ", "mission 26 next 0 "}, 4},
		{"a companion, then the main party", guest, main, []string{"mission 20 next 25 ", "mission 25 next 26 ", "mission 26 next 0 "}, 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			var told, printed []string
			r, err := modrt.Load(liveMod(t, "", `def on_between_missions(e):
    if e.mission == 20:
        if not has_room(e.party[0], "Potion") or chance(0) or not chance(100):
            fail("the calls of a town")
        give_item(e.party[0], "Potion", 3)
        take_item(e.party[0], "Potion", 3)
        print("men", modify_hire(14, -4))
`), "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) { told = append(told, s) },
				Print: func(_, line string) { printed = append(printed, line) }})
			if err != nil {
				t.Fatal(err)
			}
			f := campaignFlowFront(t, afterRows(t, afterRow(25, 20, c.first)+afterRow(26, 25, c.second)))
			f.Table.Rules, f.Table.MagicItems = r.Rules, dbCollection{{}, {name: "Potion", params: []int32{100}}}
			// The full number is the campaign's own: a town that waits comes back
			// with its pools and takes that number from the campaign.
			campaign := f.Campaign.Value()
			campaign.MercenaryCount = make([]int, 14)
			campaign.MercenaryCount[13] = 9
			f.Campaign, f.Town = resolved(campaign, nil), NewTown(campaign)
			f.Town.mercPool[14] = 5
			play := func(n, next int, want string) {
				t.Helper()
				openMissionFlow(t, f, n)
				told = nil
				if got, line := (frontTransitions{f}).finishWon(n, f.live.mission.state); got != next {
					t.Fatalf("win %d: next %d, want %d: %s", n, got, next, line)
				}
				if want == "" && len(told) != 0 || want != "" && (len(told) != 1 || !strings.Contains(told[0], want)) {
					t.Fatalf("win %d told %q, want %q", n, told, want)
				}
			}
			play(10, 20, "mission 10 next 20 ")
			luck := f.randomService().Session()
			play(20, 25, c.told[0])
			if f.randomService().Session() == luck || !slices.Equal(printed, []string{"main.star:7: men 3"}) {
				t.Fatalf("the chance left nothing for a save, or printed %q", printed)
			}
			play(25, 26, c.told[1])
			play(26, 0, c.told[2])
			men := f.Town.hires().told(hireState{town: f.Town})[13].Men
			if !f.Town.Open() || men != c.men {
				t.Fatalf("home: town open %t, %d men, want %d", f.Town.Open(), men, c.men)
			}
		})
	}
}

// guardMemory is one cell of mod memory and the units a script asks the type
// of: unit 1 is a mace guard.
type guardMemory struct {
	rules.UnitSource
	lost int32
}

func (m *guardMemory) Open() rules.UnitSource               { return m }
func (*guardMemory) Close()                                 {}
func (*guardMemory) Unit(uint32) (rules.Unit, bool)         { return rules.Unit{}, false }
func (m *guardMemory) Live(uint32, int32) (int32, bool)     { return m.lost, true }
func (m *guardMemory) WriteLive(_ uint32, _, to int32) bool { m.lost = to; return true }
func (*guardMemory) Family(id uint32) (kind, typ string) {
	if id == 1 {
		return "human", "npc14_1"
	}
	return "human", "npc13_1"
}

// Between missions a script counts, closes, opens and removes the hires of both
// games; the men come back as the game gives them, a removed hire never does.
// A mod loaded later finds the hires as the mod before left them.
func TestScriptChangesTheHiresBetweenMissions(t *testing.T) {
	// tell runs each script as a mod of its own; mods load by the order of ids.
	tell := func(t *testing.T, base string, scripts []string, town *Town, table *mapload.Table) (*hireProfile, hireState) {
		t.Helper()
		root := t.TempDir()
		var ids []string
		for i, script := range scripts {
			id := []string{"ant", "zebra"}[i]
			ids = append(ids, id)
			writeFileAll(t, filepath.Join(root, id, mod.ManifestName), []byte("id='"+id+"'\ntitle='Hires'\nversion='1'\napi=2\n"))
			writeFileAll(t, filepath.Join(root, id, modrt.EntryName), []byte("def on_between_missions(e):\n"+script))
		}
		mods, err := mod.Resolve(root, ids)
		if err != nil {
			t.Fatal(err)
		}
		r, err := modrt.Load(mods, base, nil, modrt.Options{Report: func(s string) { t.Error(s) }})
		if err != nil || len(r.PageErrors) != 0 {
			t.Fatal(err, r.PageErrors)
		}
		sess := &CampaignSession{Town: town}
		act := betweenAct{townAct{screen: &townScreen{shopController: shopController{sess: sess, in: &InstallResources{Table: table}}}}}
		r.Rules.Decision(rules.BetweenMissions).Decide(rules.Event{Mission: 20, NoHero: true, NoEnemy: true, Act: act, Party: []rules.Unit{}}, false)
		p, s := act.hires()
		return p, s
	}
	t.Run("rom1", func(t *testing.T) {
		town := NewTown(Campaign{Main: []int{20}, Chapters: map[int]Chapter{20: {Mission: 20, Mercenaries: []int{3, 5, 6, 14}}}})
		town.main, town.mercPermanent = 20, []int{3, 6, 14}
		town.mercPool[14], town.mercCapacity[14], town.mercPool[6], town.mercCapacity[6] = 3, 3, 1, 4
		p, s := tell(t, "rom1-en", []string{`    h = get_hires()[13]
    if h.id != 14 or h.count != 3 or h.full != 3 or h.open != 1 or h.removed != 0:
        fail("before")
    if modify_hire(14, -1) != 2 or modify_hire(14, 9) != 3 or modify_hire(14, -9) != 0:
        fail("the count")
    set_hire(3, open=False)
    set_hire(5, True)
    remove_hire(6)
`, `    if get_hires()[13].count == 0:
        modify_hire(14, 1)
`}, town, &mapload.Table{})
		stands := func(id int) rules.Hire { return p.told(s)[id-1] }
		if stands(14).Men != 1 || stands(3).Open || !stands(5).Open || stands(6).Open || !stands(6).Removed {
			t.Fatal("after the script", p.told(s))
		}
		p.endMission(s, hiresHome, nil)
		if stands(14).Men != 2 || stands(6).Men != 1 {
			t.Fatal("a mission later", stands(14), stands(6))
		}
		if !p.setOpen(s, 3, true) || !stands(3).Open || p.setOpen(s, 6, true) || stands(6).Open {
			t.Fatal("opened again", stands(3), stands(6))
		}
		if _, ok := p.modify(s, 6, 1); ok {
			t.Fatal("a removed hire got a man")
		}
	})
	t.Run("the example guards", func(t *testing.T) {
		mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"guards"})
		if err != nil {
			t.Fatal(err)
		}
		r, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) }})
		if err != nil || len(r.PageErrors) != 0 {
			t.Fatal(err, r.PageErrors)
		}
		for _, c := range []struct {
			mission     int32
			dead        []uint32
			left, later int32
		}{
			{20, nil, 3, 3}, {20, []uint32{1}, 2, 3}, {20, []uint32{1, 2, 1}, 1, 2}, {20, []uint32{1, 1, 1, 1}, 0, 1}, {30, []uint32{1, 1}, 3, 3},
		} {
			town := NewTown(Campaign{Main: []int{20}, Chapters: map[int]Chapter{20: {Mission: 20, Mercenaries: []int{14}}}})
			town.main, town.mercPermanent = 20, []int{14}
			town.mercPool[14], town.mercCapacity[14] = 3, 3
			act := betweenAct{townAct{screen: &townScreen{shopController: shopController{sess: &CampaignSession{Town: town}, in: &InstallResources{Table: &mapload.Table{}}}}}}
			memory := &guardMemory{}
			for _, id := range c.dead {
				r.Rules.Decision(rules.Kill).Decide(rules.Event{Mission: c.mission, NoHero: true, Enemy: rules.Unit{ID: id}, Units: memory, Store: memory}, false)
			}
			r.Rules.Decision(rules.BetweenMissions).Decide(rules.Event{Mission: c.mission, NoHero: true, NoEnemy: true, Units: memory, Act: act, Party: []rules.Unit{}}, false)
			p, s := act.hires()
			left := p.told(s)[13].Men
			p.endMission(s, hiresHome, nil)
			if later := p.told(s)[13].Men; left != c.left || later != c.later {
				t.Fatalf("mission %d, dead %v: %d guards, %d a win later, want %d and %d", c.mission, c.dead, left, later, c.left, c.later)
			}
		}
	})
	t.Run("rom2", func(t *testing.T) {
		c := innAt(2, 30, map[int]int32{532: 1, 552: 2, 533: 1, 553: 2})
		table := keyedHireTable(t)
		knight := mercenaryHumanRow(7, 1, 0, 10)
		knight[24] = 10023
		table.Humans = append(table.Humans.(dbCollection), dbEntry{name: "2MercenaryKnight50", params: knight})
		p, s := tell(t, "rom2-ru", []string{`    h = get_hires()[0]
    if h.count != 1 or h.full != 1 or h.open != 1 or h.level != 0 or h.price != 0:
        fail("before")
    set_hire(2, level=3)
    if get_hires()[1].level != 3:
        fail("the level")
    if modify_hire(1, -1) != 0 or modify_hire(1, -1) != 0 or modify_hire(3, 1) != 1:
        fail("the count")
    remove_hire(2)
`}, &Town{second: c}, table)
		told := p.told(s)
		if told[0].Open || told[1].Open || !told[1].Removed || !told[2].Open || c.bank[554] != 3 {
			t.Fatal("after the script", told[:3], c.bank[554])
		}
		if members, ok := hireMembers(p, s, 2, 1); !ok || table.Humans.EntryName(int(members[0].DefinitionRow)) != "2MercenaryKnight50" || p.takesLevel(s, 2, 4) || p.setLevel(s, 2, 3) {
			t.Fatal("the next man", members, ok)
		}
		if n, ok := p.modify(s, 1, 5); !ok || n != 1 || p.setOpen(s, 2, true) || p.setOpen(s, 20, true) {
			t.Fatal("opened again", n, ok, p.told(s)[:3])
		}
	})
}

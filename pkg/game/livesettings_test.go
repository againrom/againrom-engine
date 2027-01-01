package game

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// liveMod is the mod practice with these settings and script on disk.
func liveMod(t *testing.T, settings, script string) []mod.Entry {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "practice")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		mod.ManifestName: "id='practice'\ntitle='Practice'\nversion='1'\napi=2\n",
		mod.SettingsName: settings,
		modrt.EntryName:  script,
	}
	for file, body := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	mods, err := mod.Resolve(root, []string{"practice"})
	if err != nil {
		t.Fatal(err)
	}
	return mods
}

func livePracticeFront(t *testing.T, r modrt.Result) *FrontEnd {
	t.Helper()
	m := duelMapBytes()
	f := twoPracticeMaps(t, practiceFront(t), m, m)
	c := Campaign{Main: []int{10, 20}, Offered: []int{10}, Auto: map[int]int{10: 20}, Chapters: map[int]Chapter{10: {Mission: 10}}}
	f.Campaign, f.Town = resolved(c, nil), NewTown(c)
	if err := f.SetMods(r.Rules, r.Set, false); err != nil {
		t.Fatal(err)
	}
	return f
}

func livePractice(t *testing.T) modrt.Result {
	t.Helper()
	mods := liveMod(t, `[shared]
scope="mod"
type="bool"
default=false
[credit]
scope="hero"
label={en="Credit",ru="Опыт"}
type="int"
min=0
max=100
default=0
[mode]
scope="hero"
type="choice"
choices=["off","on"]
default="on"
editable=false
`, `def on_training(e):
    if e.settings.shared and e.settings.mode == "on":
        return change("credit", 25, e.settings.credit)
    return change("credit", 50, 101)
`)
	if _, err := modrt.Load(mods, "rom1-en", []mod.SettingFlag{{Mod: "practice", Key: "credit", Value: "10"}}, modrt.Options{}); err == nil {
		t.Fatal("starter changed a hero setting")
	}
	r, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLivePracticeSaveRetryAndVictory(t *testing.T) {
	r := livePractice(t)
	front := func() *FrontEnd { return livePracticeFront(t, r) }
	f := front()
	party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := f.App("Practice").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	check := func(f *FrontEnd, credit, shared int32) {
		w, id := f.live.world, f.live.mission.ids[0]
		if w.LiveValue(id, 0) != credit || w.LiveValue(0, 2) != shared || w.LiveValue(id, 1) != 1 {
			t.Fatalf("mission %d, hero %d: %+v", f.liveMission, id, w.LiveSettings())
		}
	}
	w, id := f.live.world, f.live.mission.ids[0]
	hero, all := f.liveOptions(true, uint32(id)), f.liveOptions(false, 0)
	if len(hero) != 2 || hero[0].Set == nil || hero[1].Set != nil || len(all) != 1 || all[0].Set == nil {
		t.Fatal("wrong controls")
	}
	all[0].Set(1)
	if !f.liveOptions(false, 0)[0].Pending || w.LiveValue(0, 2) != 0 {
		t.Fatal("order did not wait")
	}
	cmds := append(f.live.drainLocalPending(), sim.Attack(id, poolEntity(t, w, 91).ID))
	for i := 0; i < 600 && w.LiveValue(id, 0) == 0; i++ {
		sim.Step(w, cmds)
		cmds = nil
	}
	check(f, 25, 1)
	load := func(f *FrontEnd) *FrontEnd {
		raw, _, _ := saveCurrentEffect(t, f)
		if !exceedsSAV(raw) {
			t.Fatal("live state fits SAV")
		}
		cold := front()
		open, town, err := cold.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatal("LOAD", err)
		}
		if err = cold.App("Load").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		return cold
	}
	cold := load(f)
	check(cold, 25, 1)
	winIntoYard(t, cold)
	check(cold, 25, 1)
	cold.liveOptions(true, uint32(cold.live.mission.ids[0]))[0].Set(0)
	cold.liveOptions(false, 0)[0].Set(0)
	cold = load(cold)
	check(cold, 25, 1)
	mw := cold.live
	if len(mw.pending) != 2 {
		t.Fatalf("pending after load: %v", mw.pending)
	}
	sim.Step(mw.world, mw.drainLocalPending())
	if len(mw.world.LiveSettings()) != 0 {
		t.Fatal("defaults stored")
	}
	cold = load(cold)
	check(cold, 0, 0)
	dest, line, reopen := cold.continuity(20, cold.live.mission.state, cold.live.advanceNotice)(ui.NoticeRestart)
	if dest != ui.NoticeToMission || reopen == nil {
		t.Fatal(line)
	}
	if err := cold.App("Retry").OpenMission(reopen); err != nil {
		t.Fatal(err)
	}
	check(cold, 25, 1)
}

func TestAWindowReadsAndChangesLiveSettings(t *testing.T) {
	r, err := modrt.Load(liveMod(t, `[show]
scope="mod"
type="bool"
default=true
[credit]
scope="hero"
type="int"
min=0
max=10
default=3
`, `def page(v):
    return ui.window("Hunt", ui.value("Credit", v.settings.credit), ui.check("show"), ui.slider("credit"),
        ui.button("full", "Full"), ui.button("back", "Back"))
def on_press(p):
    if p.id == "full":
        return ui.set("credit", p.view.settings.credit + 6)
    return ui.reset()
ui.entry("panel", "Hunt", page, hero="any")
`), "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := livePracticeFront(t, r)
	a := f.App("Window")
	a.Layout(1024, 768)
	if err := a.SetModScreens(nil, r.Views...); err != nil {
		t.Fatal(err)
	}
	party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := a.OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	mw := f.live
	id := mw.mission.ids[0]
	if err := a.HeadlessSelectEntity(uint32(id)); err != nil {
		t.Fatal(err)
	}
	modPointer(t, a, 1024-276, 146)
	if a.Screen() != ui.ScreenMod {
		t.Fatalf("no window over screen %v: %s", a.Screen(), a.HeadlessMessageText())
	}
	keys := func(credit, show int32, names ...string) {
		t.Helper()
		for _, k := range names {
			if err := a.HeadlessKey(k); err != nil {
				t.Fatal(err)
			}
		}
		for range 3 {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
		_, snap := mw.modSnapshot(uint32(id), true)
		page, err := r.Views[0].Fill(modui.View{Snapshot: snap})
		if err != nil || page.Children[0].Labels[0] != strconv.Itoa(int(credit)) || mw.world.LiveValue(0, 1) != show {
			t.Fatalf("after %v: %+v, %v", names, mw.world.LiveSettings(), err)
		}
	}
	keys(3, 1)
	keys(3, 0, "enter")
	keys(4, 0, "tab", "right")
	keys(10, 0, "tab", "enter")
	keys(3, 0, "tab", "enter")

	_, snap := mw.modSnapshot(uint32(id), true)
	if snap.Mission != 10 || !slices.Equal(snap.Units.Party(), []uint32{uint32(id)}) || !snap.Units.Ratings(uint32(id)).Known {
		t.Fatal("mission party", snap.Mission, snap.Units.Party())
	}
	gear := snap.Gear
	if gear == nil || len(gear.Items) < 2 || gear.Items[0].Slot != 1 || gear.Items[0].Name != "Iron Short Sword" || !gear.Items[len(gear.Items)-1].Purse {
		t.Fatalf("the hero's gear: %+v", gear)
	}
	if _, again := mw.modSnapshot(uint32(id), true); !again.Equal(snap) {
		t.Fatal("unchanged gear refills the page")
	}
	refused := f.Words.Engine.Text("mods.refused")
	said := func() bool {
		return slices.ContainsFunc(mw.view.MessageLines(), func(l ui.MessageLine) bool { return strings.Contains(l.Text, refused) })
	}
	mw.pending = append(mw.pending, sim.SetHeroSetting(mw.localSlot, id, 0, 99))
	if said() {
		t.Fatal("said before the step")
	}
	mw.tick()
	if !said() {
		t.Fatal("a dropped order says nothing", mw.view.MessageLines())
	}
}

func TestTownModPlacesReadCampaignHero(t *testing.T) {
	script := `def card(v):
    return ui.window(v.place, ui.hero(v.hero), ui.value("Items", len(v.items)), ui.value("Spells", len(v.book)), ui.slider("credit"))
`
	for _, place := range []string{"panel", "town", "shop", "tavern", "school", "world"} {
		script += "ui.entry('" + place + "', 'Card', card, hero='any')\n"
	}
	settings := "[credit]\nscope='hero'\ntype='int'\nmin=0\nmax=10\ndefault=3\n"
	for _, base := range []string{"rom1-en", "rom2-ru"} {
		r, err := modrt.Load(liveMod(t, settings, script), base, nil, modrt.Options{})
		if err != nil {
			t.Fatal(base, err)
		}
		var f *FrontEnd
		var room *townScreen
		places := []string{"square", "shop", "tavern", "school", "gates"}
		if base == "rom1-en" {
			f = livePracticeFront(t, r)
			f.Carried = f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
			p := make([]int32, mod.SpellColumns)
			p[1], p[2], p[4], p[6], p[8], p[16], p[17] = 1, 1, 1, 12, 1, 4, 8
			f.Table.Spells = dbCollection{{}, {name: "Dart", params: p}}
			f.Carried[0].KnownSpells, f.Carried[0].Book = 1<<1, sim.Spellbook{State: sim.BookLegacy}
			f.Town.gold = 17
			room = f.TownScreen().(*townScreen)
		} else {
			f, _, room, _ = secondBagFront(t, secondBagSample())
			if err := f.SetMods(r.Rules, r.Set, false); err != nil {
				t.Fatal(err)
			}
			places = []string{"square", "shop", "inn", "gates"}
		}
		for i, name := range places {
			if name == "gates" && base == "rom2-ru" {
				room.campaignTown().setRoom("square")
				leaveSecondTown(t, room)
			} else {
				room.campaignTown().setRoom(name)
			}
			want := map[string]string{"square": "town", "shop": "shop", "tavern": "tavern", "school": "school", "inn": "tavern", "gates": "world"}[name]
			if room.ModPlace() != want {
				t.Fatal(base, name, room.ModPlace())
			}
			_, snap := room.TownModSnapshot(true)
			ids := snap.Units.Party()
			if snap.Mission != 0 || len(ids) == 0 || ids[0] != snap.Hero.ID || !snap.Units.Ratings(ids[0]).Known ||
				(snap.Units.Number(ids[0], rules.UnitMage) != 0) != snap.Mage {
				t.Fatal(base, name, "town hero", ids, snap.Hero.ID)
			}
			if !snap.HasHero || snap.Gear == nil || len(snap.Gear.Items) == 0 || len(snap.Live) != 1 || snap.Live[0] != int32(3+i) {
				t.Fatal(base, name, snap)
			}
			if base == "rom1-en" {
				last := snap.Gear.Items[len(snap.Gear.Items)-1]
				if len(snap.Gear.Book) != 1 || snap.Gear.Book[0].ID != 1 || !last.Purse || last.Balance != 17 {
					t.Fatal("hero book and purse", snap.Gear)
				}
			}
			at := slices.IndexFunc(r.Views, func(e modui.Entry) bool { return e.Place == want })
			if at < 0 {
				t.Fatal("missing entry", want)
			}
			row, err := r.Views[at].Fill(modui.View{Snapshot: snap})
			if err != nil || row.Label != want || len(row.Children) != 4 || row.Children[1].Labels[0] != strconv.Itoa(len(snap.Gear.Items)) || row.Children[2].Labels[0] != strconv.Itoa(len(snap.Gear.Book)) {
				t.Fatal(base, name, row, err)
			}
			opt := room.TownModOptions(true, snap.Hero.ID)[0]
			opt.Set(4 + i)
			opt.Set(11)
			if name == "gates" {
				opt.Set(opt.Default)
				if len(f.Town.liveEntry) != 0 {
					t.Fatal("reset retained an override")
				}
			}
		}
	}
	t.Run("members", func(t *testing.T) {
		w, _ := unitBlow(t, 6)
		w.SetMainHeroes([]sim.EntityID{2, 3}, 3)
		party := []mapload.PartyMember{{PlayerCharacter: true}, {Mage: true, MercenaryType: 3}, {PlayerCharacter: true, StartingHero: true}}
		party[1].Hero.Body = 28
		mw := &mapWorld{world: w, localSlot: sim.SelfSlot, mission: &missionNotices{party: party, ids: []sim.EntityID{2, 1, 3}}}
		onMap := mw.scriptUnits()
		if got := onMap.Party(); !slices.Equal(got, []uint32{3, 2}) {
			t.Fatal("map order", got)
		}
		party[1].WornItems[1] = countedThing.Clone()
		party[1].WornItems[1].Price = 13
		party[0].WornItems[1] = countedThing.Clone()
		party[0].Positions = []sim.Position{{Slot: 25, Key: "ring", Item: countedThing.Clone()}}
		table := &mapload.Table{}
		town := &townScreen{pageWords: table, wordsForPages: unitWordsFake{}}
		inTown := &memberUnits{in: &InstallResources{Table: table, Words: ui.AuthoredWords()}, town: town, party: party,
			cards: map[int]ui.PanelSubject{1: {MaxMana: 12}}, packs: map[int][]sim.ItemStack{
				0: {{}, {ItemInstance: countedThing.Clone(), Count: 3}}, 1: nil}}
		if got := inTown.Party(); !slices.Equal(got, []uint32{3, 1}) {
			t.Fatal("town order", got)
		}
		// A page of a town reads the stage and the missions the party can go to.
		bank := newSecondCampaign()
		bank.bank[768], bank.available = 30, []partyPlace{{placeMission, 12}, {placeTown, 1}, {placeMission, 11}}
		for _, c := range []struct {
			town  *Town
			stage int32
			next  []int32
		}{
			{&Town{main: 20, available: map[int]bool{20: true, 21: true, 22: true}, won: map[int]bool{21: true}}, 20, []int32{20, 22}},
			{&Town{second: bank}, 30, []int32{11, 12}},
			{nil, 0, nil},
		} {
			if stage, next := c.town.pageCampaign(); stage != c.stage || !slices.Equal(next, c.next) {
				t.Fatal("stage and missions of a town page", stage, next, c.stage, c.next)
			}
		}
		if inTown.Number(2, rules.UnitMaxMana) != 12 {
			t.Fatal("hire's mana")
		}
		for _, test := range []struct {
			u    modui.Units
			id   uint32
			cell rules.ItemRef
		}{
			{onMap, 1, rules.ItemRef{Unit: 1, Cell: 1}},
			{inTown, 2, rules.ItemRef{Unit: 2, Worn: true, Cell: 2}},
		} {
			u, id, cell := test.u, test.id, test.cell
			n, known := u.CountItem(id, "thing")
			kind, _ := u.ItemKind(cell)
			if u.Number(id, rules.UnitMage) != 1 || !u.Ratings(id).Known || u.Items(id, false)+u.Items(id, true) != 0 ||
				!known || n != 0 || u.ItemWord(cell) != "thing" || kind != "other" || len(u.ItemEffects(cell)) != 1 {
				t.Fatal("hired person", id, n, known, u.Item(cell), u.ItemWord(cell), kind)
			}
		}
		if price := inTown.Item(rules.ItemRef{Unit: 2, Worn: true, Cell: 2}).Price; price != 13 {
			t.Fatal(price)
		}
		if inTown.held[2].Worn == nil || inTown.holdings(rules.ItemRef{Unit: 2, Cell: 2}).Worn != inTown.held[2].Worn {
			t.Fatal("rebuilt equipment")
		}
		if n, ok := inTown.CountItem(1, "thing"); !ok || n != 5 || inTown.Items(1, true) != 2 || inTown.Items(1, false) != 1 ||
			inTown.Item(rules.ItemRef{Unit: 1, Worn: true, At: 1}).Place != 25 || inTown.Item(rules.ItemRef{Unit: 1}).Cell != 2 {
			t.Fatal("extra place and stack", n, ok)
		}
		table.Units = dbCollection{{}, {name: "Orc_Bow.3"}}
		town.wordsForPages = nil
		inTown.party = []mapload.PartyMember{{Temporary: true, CampaignUnit: true, DefinitionRow: 1, Mage: true}}
		kind, typ := inTown.Family(1)
		if kind != "orc" || typ != "orc_bow" || inTown.Number(1, rules.UnitTier) != 3 ||
			inTown.Number(1, rules.UnitMage) != 0 || inTown.Ratings(1).Known {
			t.Fatal("hired creature", kind, typ)
		}
		second := &memberUnits{in: inTown.in, town: town}
		if second.itemWords() != inTown.itemWords() {
			t.Fatal("rebuilt word table")
		}
		mw.mission.party, inTown.party = party[1:2], party[1:2]
		setPartyWords(partyJoined, w, party[1:2], []sim.EntityID{1}, false)
		if len(onMap.Party())+len(inTown.Party()) != 0 {
			t.Fatal("a hire in the party of heroes")
		}
		replacement, _ := unitBlow(t, 2)
		replacement.SetScriptMission(8)
		mw.world = replacement
		if next := mw.scriptUnits(); next == onMap || next.Mission() != 8 || next.Items(1, false) != 1 {
			t.Fatal("retained old map")
		}
	})
	if _, err := modrt.Load(liveMod(t, settings, script+"ui.entry('town','Card',card,key=True)\n"), "rom1-en", nil, modrt.Options{}); err == nil || !strings.Contains(err.Error(), "takes no key") {
		t.Fatal("town key", err)
	}
}

func TestATownSaveKeepsLiveChoicesByTheirKeys(t *testing.T) {
	setting := func(key, scope, rest string) string {
		return "[" + key + "]\nscope='" + scope + "'\n" + rest + "\n"
	}
	load := func(gone, kind, order string) modrt.Result {
		t.Helper()
		r, err := modrt.Load(liveMod(t, setting("gone", "hero", "type='choice'\n"+gone)+setting("kind", "mod", kind)+
			setting("order", "hero", "type='choice'\n"+order)+setting("same", "mod", "type='int'\nmin=0\nmax=9\ndefault=0"),
			"def on_training(e): pass\n"), "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	f := livePracticeFront(t, load("choices=['a','b','c']\ndefault='a'", "type='int'\nmin=0\nmax=5\ndefault=0", "choices=['off','half','full']\ndefault='off'"))
	party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := f.App("Practice").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	ms := f.live.mission.state
	hero := ms.Start.IDs[0]
	if err := ms.World.SeatLiveSettings([]sim.LiveSetting{{Field: 1, Value: 1}, {Field: 3, Value: 4}, {Actor: hero, Field: 0, Value: 1}, {Actor: hero, Field: 2, Value: 2}}); err != nil {
		t.Fatal(err)
	}
	edited := load("choices=['a','c','d']\ndefault='a'", "type='bool'\ndefault=false", "choices=['off','quarter','half','full']\ndefault='off'")
	check := func(err error) {
		t.Helper()
		rows := modLoadRows(t, err)
		if len(rows) != 2 || !slices.Contains(rows, resetSetting("practice", "gone")) || !slices.Contains(rows, resetSetting("practice", "kind")) {
			t.Fatal(rows)
		}
	}
	mission := livePracticeFront(t, edited)
	open, town, err := mission.RestoreOriginal(globalsSave(t, f, true))
	check(err)
	if town {
		t.Fatal("mission became town")
	}
	if err := mission.App("mission").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if v := mission.live.world.LiveValue(mission.live.mission.ids[0], 2); v != 3 {
		t.Fatalf("full is now choice 3, got %d", v)
	}
	if next, line := f.FinishMissionWithRoster(10, ms.Party, ms.World, ms.Start.IDs, ms.Start.Roster); next != 20 {
		t.Fatalf("the win answered %d: %s", next, line)
	}
	f.endLive()
	f.Town.open = true
	room := f.TownScreen().(*townScreen)
	_, view := room.TownModSnapshot(true)
	if !view.HasHero || view.Live[2] != 2 || view.Live[3] != 4 {
		t.Fatal("town did not read the mission", view)
	}
	room.TownModOptions(true, view.Hero.ID)[1].Set(1)
	room.TownModOptions(false, 0)[1].Set(7)
	raw := globalsSave(t, f, false)
	cold := livePracticeFront(t, edited)
	if _, town, err := cold.RestoreOriginal(raw); !town {
		t.Fatal("town LOAD", town, err)
	} else {
		check(err)
	}
	if err := cold.App("Town").OpenMission(cold.MissionOpener(20)); err != nil {
		t.Fatal(err)
	}
	w, hero := cold.live.world, cold.live.mission.ids[0]
	for field, want := range []int32{0, 0, 2, 7} {
		if got := w.LiveValue(hero, int32(field)); got != want {
			t.Errorf("%s is %d after the edit of the mod, want %d", w.Rules().LiveFields()[field].Key, got, want)
		}
	}
}

func TestLiveOrdersAgreeAcrossPeersAndJoin(t *testing.T) {
	r := livePractice(t)
	a, b, _ := lockstepFixturePair(t)
	for _, mw := range []*mapWorld{a, b} {
		mw.world.SetRules(r.Rules)
		mw.world.SetMainHeroes([]sim.EntityID{0, 2})
	}
	for _, mw := range []*mapWorld{a, b} {
		_, _, room := secondNewGameOnBoundScreen(t)
		room.visit = &missionShopVisit{live: mw, owner: mw.localSlot, room: "inn"}
		if room.ModPlace() != "tavern" {
			t.Fatal("missing local inn", mw.localSlot)
		}
		shared := room.TownModOptions(false, 0)
		if len(shared) != 1 || (shared[0].Set != nil) != (mw == a) {
			t.Fatal("shared control", mw.localSlot)
		}
		mw.lockstep.waitingForTurn = true
		if !room.ModTurnWaiting() || room.ModPlace() != "" {
			t.Fatal("window during wait")
		}
		mw.lockstep.waitingForTurn = false
		if room.ModTurnWaiting() || room.ModPlace() != "tavern" {
			t.Fatal("inn unavailable after wait")
		}
		if mw == a {
			shared[0].Set(1)
		}
	}
	a.pending = append(a.pending, sim.SetHeroSetting(a.localSlot, 0, 0, 30), sim.SetHeroSetting(a.localSlot, 0, 0, 45))
	b.pending = []sim.Command{sim.SetModSetting(b.localSlot, 2, 0), sim.SetHeroSetting(b.localSlot, 0, 0, 70), sim.SetHeroSetting(b.localSlot, 2, 0, 99), sim.SetHeroSetting(b.localSlot, 2, 1, 0)}
	lockstepAdvancePair(t, a, b, LockstepCommandDelay+2)
	w := a.world
	if w.Hash() != b.world.Hash() || w.LiveValue(0, 2) != 1 || w.LiveValue(0, 0) != 45 || w.LiveValue(2, 0) != 99 || w.LiveValue(2, 1) != 1 {
		t.Fatalf("peers: %+v %+v", w.LiveSettings(), b.world.LiveSettings())
	}
	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	joined := lockstepFixtureWorld(t, lockstepFixtureMap(), []uint32{sim.SelfSlot, 2}).world
	joined.SetRules(r.Rules)
	if err = joined.RestoreSession(form, w.SessionWords()); err != nil || joined.Hash() != w.Hash() {
		t.Fatal("join", err)
	}
	if w.MaySetLive(sim.SetHeroSetting(a.localSlot, 0, 0, 101)) {
		t.Fatal("out of range")
	}
}

func TestAbsentLiveSettingsKeepSaveBytes(t *testing.T) {
	for _, active := range []bool{false, true} {
		f := practiceFront(t)
		if active {
			mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"practice"})
			if err != nil {
				t.Fatal(err)
			}
			m, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if err = f.SetMods(m.Rules, m.Set, false); err != nil {
				t.Fatal(err)
			}
		}
		party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
		if err := f.App("Practice").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
		before, doc, a := saveCurrentEffect(t, f)
		actions, ok, err := sav.NativeActions(doc.State)
		if err != nil || !ok || bytes.Contains(actions, []byte(`"LiveSettings"`)) {
			t.Fatal("new action key", err)
		}
		payload, _, err := sav.NativeMods(doc.State)
		if err != nil || bytes.Contains(payload, []byte(`"live":`)) {
			t.Fatal("new mod key", err)
		}
		if len(a.LiveSettings) != 0 || len(f.liveOptions(false, 0)) != 0 || len(f.liveOptions(true, uint32(f.live.mission.ids[0]))) != 0 {
			t.Fatal("unexpected settings")
		}
		mark, ok, err := readModMark(doc)
		if err != nil || ok != active || len(mark.Live) != 0 {
			t.Fatal("unexpected mod mark", err)
		}
		if err = f.live.world.SeatLiveSettings(nil); err != nil {
			t.Fatal(err)
		}
		after, _, _ := saveCurrentEffect(t, f)
		if !bytes.Equal(before, after) {
			t.Fatalf("empty settings changed save, active=%t", active)
		}
	}
	for _, bad := range []string{"scope='map'", "scope='hero'\neditable=1", "editable=false"} {
		_, err := mod.ParseSettings([]byte("[mode]\ntype='bool'\ndefault=false\n" + bad + "\n"))
		if err == nil || !strings.Contains(err.Error(), "line") {
			t.Fatal("bad declaration", bad, err)
		}
	}
}

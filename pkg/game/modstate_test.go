package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestOrcHuntCampaign(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"orc-hunt"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) }})
	if err != nil || len(r.PageErrors) != 0 || len(r.Views) != 1 {
		t.Fatal(err, r.PageErrors, len(r.Views))
	}
	line := r.Views[0]
	const hunts, orcs = 0, 1
	var units []synth.ALMUnit
	for i := range 5 {
		units = append(units, synth.ALMUnit{X: uint32(20+i*2)<<8 | 128, Y: 16<<8 | 128, ClassID: 70, UnitID: uint16(91 + i), Owner: 3})
	}
	hunt := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Units: units})
	front := func() *FrontEnd {
		f := twoPracticeMaps(t, practiceFront(t), hunt, duelMapBytes())
		c := Campaign{Main: []int{10, 20}, Offered: []int{10, 20}, Chapters: map[int]Chapter{10: {Mission: 10}, 20: {Mission: 20}}}
		f.Campaign, f.Town = resolved(c, nil), NewTown(c)
		row := f.Table.Units.(dbCollection)[1].params
		row[4], row[15], row[37] = 1, 0, 0
		if err := f.SetMods(r.Rules, r.Set, false); err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := front()
	party := f.ChargenParty(ui.ChargenResult{Name: "Hunter", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := f.App("Hunt").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	checkLine := func(n, won int32) {
		t.Helper()
		_, snap := f.live.modSnapshot(0, false)
		hud, err := line.Fill(modui.View{Snapshot: snap})
		if err != nil || len(snap.Live) != 2 || snap.Live[orcs] != n || snap.Live[hunts] != won ||
			n < 5 && (hud.Kind != "progress" || hud.Value != int(n) || hud.Max != 5) ||
			n == 5 && (hud.Kind != "value" || strings.Join(hud.Labels, "") != fmt.Sprint(won)) {
			t.Fatal(n, snap.Live, hud, err)
		}
	}
	checkLine(0, 0)
	purse := f.live.world.Balance(sim.SelfSlot)
	for i := range 5 {
		w, hero := f.live.world, f.live.mission.ids[0]
		w.SetScriptWords(unitWordsFake{})
		target := poolEntity(t, w, uint16(91+i))
		report := sim.StepReported(w, []sim.Command{sim.Attack(hero, target.ID)})
		for steps := 0; steps < 800 && w.LiveValue(0, orcs) == int32(i); steps++ {
			report = sim.StepReported(w, nil)
		}
		if i == 4 {
			if len(report.Texts) != 1 || report.Texts[0].Text.Words != "+500" {
				t.Fatal("reward", report.Texts)
			}
			checkLine(5, 1)
			purse += 500
		} else {
			checkLine(int32(i+1), 0)
		}
		if got := f.live.world.Balance(sim.SelfSlot); got != purse {
			t.Fatal("purse", i, got, purse)
		}
		if i == 1 || i == 4 {
			hash := w.Hash()
			raw, _, _ := saveCurrentEffect(t, f)
			f = front()
			open, town, err := f.RestoreOriginal(raw)
			if err != nil || town || !exceedsSAV(raw) {
				t.Fatal("mission LOAD", town, err)
			}
			if err := f.App("Load").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			checkLine(int32(i+1), int32(i/4))
			if f.live.world.Hash() != hash || f.live.world.Balance(sim.SelfSlot) != purse {
				t.Fatal("LOAD changed the World")
			}
		}
	}
	winMissionFlow(t, f, 0)
	f.endLive()
	if !f.Town.Open() {
		t.Fatal("the win did not open the town")
	}
	gold := f.Town.Gold()
	if int64(gold) != purse {
		t.Fatal("the reward did not reach the town", gold, purse)
	}
	raw := globalsSave(t, f, false)
	f = front()
	if _, town, err := f.RestoreOriginal(raw); err != nil || !town || f.Town.Gold() != gold {
		t.Fatal("town LOAD", town, err)
	}
	if err := f.App("Next").OpenMission(f.MissionOpener(20)); err != nil {
		t.Fatal(err)
	}
	checkLine(0, 1)
}

// The new orc and the truce of its side belong to the mission: a save holds them
// without the mods.
func TestAnAvengerStandsWithItsModOff(t *testing.T) {
	mods, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"avenger", "truce"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) }})
	if err != nil || len(r.PageErrors) != 0 {
		t.Fatal(err, r.PageErrors)
	}
	front := func(on bool) *FrontEnd {
		f := twoPracticeMaps(t, practiceFront(t), duelMapBytes(), duelMapBytes())
		units := f.Table.Units.(dbCollection)
		units[1].name = "Orc_Sword.2"
		units[1].params[4], units[1].params[15], units[1].params[37] = 1, 0, 0
		if on {
			if err := f.SetMods(r.Rules, r.Set, false); err != nil {
				t.Fatal(err)
			}
		}
		return f
	}
	f := front(true)
	party := f.ChargenParty(ui.ChargenResult{Name: "Hunter", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := f.App("Avenger").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	hero, start := f.live.mission.ids[0], f.live.world.Entities()
	last := start[len(start)-1].ID
	// A setting off its default is what a save keeps of truce.
	left := slices.IndexFunc(r.Rules.LiveFields(), func(f rules.LiveField) bool { return f.Mod == "truce" && f.Key == "left" })
	f.live.pending = append(f.live.pending, sim.SetModSetting(f.live.localSlot, int32(left), 4), sim.SetRelation(3, sim.SelfSlot, 3, 1), sim.SetRelation(sim.SelfSlot, 3, 3, 1),
		sim.Attack(hero, poolEntity(t, f.live.world, 91).ID))
	allies := func(w *sim.World) bool {
		r := w.Relations()
		return r.Byte(3, sim.SelfSlot)&3 == 2 && r.Byte(sim.SelfSlot, 3)&3 == 2
	}
	made := func(w *sim.World) sim.Entity {
		units := w.Entities()
		return units[len(units)-1]
	}
	for step := 0; step < 800 && made(f.live.world).ID == last; step++ {
		f.live.tick()
	}
	killer, _ := f.live.world.Entity(hero)
	orc := made(f.live.world)
	if orc.ID == last || orc.Owner != 3 || orc.MapUnitID != 0 || orc.MaxHP != 1 || max(orc.X-killer.X, killer.X-orc.X, orc.Y-killer.Y, killer.Y-orc.Y) != 1 {
		t.Fatalf("no orc beside the killer at %d,%d: %+v", killer.X, killer.Y, orc)
	}
	if !allies(f.live.world) {
		t.Fatal("a side of one orc makes no truce")
	}
	raw, _, _ := saveCurrentEffect(t, f)
	f = front(false)
	open, town, err := f.RestoreOriginal(raw)
	var away []string
	for _, row := range modLoadRows(t, err) {
		if row.Kind == ui.ModMismatchState && row.Fate == ui.ModFateKept {
			away = append(away, row.Mod)
		}
	}
	slices.Sort(away)
	if town || open == nil || !slices.Equal(away, []string{"avenger", "truce"}) {
		t.Fatal("LOAD without the mods", town, err, away)
	}
	if err := f.App("mods off").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(f.live.world.Entities(), func(e sim.Entity) bool {
		return e.X == orc.X && e.Y == orc.Y && e.HP == orc.HP && e.Owner == 3 && e.MapUnitID == 0
	}) {
		t.Fatalf("the orc does not stand after the LOAD: %+v", f.live.world.Entities())
	}
	if !allies(f.live.world) {
		t.Fatal("the truce was lost by the load")
	}
	missionSteps(f.live, 20)
}

const practiceSettings = "[hunt]\nscope='mod'\ntype='bool'\ndefault=false\n"
const practiceMemory = `[count]
scope="mission"
type="bool"
default=false
[hunt]
scope="campaign"
type="int"
min=-1
max=8
default=-1
[rank]
scope="hero"
type="choice"
choices=["none","low","high"]
default="none"
`

func loadPracticeMemory(t *testing.T, body string) modrt.Result {
	t.Helper()
	mods := liveMod(t, practiceSettings, "def on_training(e): pass\n")
	plantFile(t, filepath.Join(mods[0].Dir, mod.StateName), body)
	r, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func startPracticeMission(t *testing.T, r modrt.Result) *FrontEnd {
	t.Helper()
	f := livePracticeFront(t, r)
	party := f.ChargenParty(ui.ChargenResult{Name: "Practice", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
	if err := f.App("Practice").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestModStateLives(t *testing.T) {
	const settings, memory = practiceSettings, practiceMemory
	const (
		setting = iota
		count
		hunt
		rank
	)
	write := func(t *testing.T, dir, file, body string) {
		t.Helper()
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := loadPracticeMemory(t, memory)
	fields := r.Rules.LiveFields()
	if len(fields) != 4 || fields[setting].State || !fields[count].Mission || !fields[hunt].State || fields[hunt].Mission || !fields[rank].Hero ||
		len(r.Views) != 1 || r.Views[0].Place != "settings" {
		t.Fatalf("fields %+v, entries %+v", fields, r.Views)
	}
	start := func(t *testing.T) *FrontEnd { return startPracticeMission(t, r) }
	check := func(t *testing.T, f *FrontEnd, want ...int32) {
		t.Helper()
		w, id := f.live.world, f.live.mission.ids[0]
		for i, v := range want {
			if got := w.LiveValue(id, int32(i)); got != v {
				t.Fatalf("field %d is %d, want %d in %+v", i, got, v, w.LiveSettings())
			}
		}
	}
	set := func(t *testing.T, w *sim.World, hero sim.EntityID, a, b, c int32) {
		t.Helper()
		if !w.SetStateValue(0, count, a) || !w.SetStateValue(0, hunt, b) || !w.SetStateValue(hero, rank, c) {
			t.Fatalf("state refused for hero %d", hero)
		}
	}
	reload := func(t *testing.T, f *FrontEnd) *FrontEnd {
		t.Helper()
		raw, _, _ := saveCurrentEffect(t, f)
		cold := livePracticeFront(t, r)
		open, town, err := cold.RestoreOriginal(raw)
		if err != nil || town {
			t.Fatal("mission LOAD", err)
		}
		if err := cold.App("Load").OpenMission(open); err != nil {
			t.Fatal(err)
		}
		return cold
	}

	scripted := func(t *testing.T, script string, opt modrt.Options) modrt.Result {
		t.Helper()
		mods := liveMod(t, settings, script)
		write(t, mods[0].Dir, mod.StateName, memory)
		res, err := modrt.Load(mods, "rom1-en", nil, opt)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	for _, tc := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"event writes and join", func(t *testing.T) {
			var trace []string
			res := scripted(t, `def on_experience(e):
    if e.cause != "blow": return
    if modify_state("hunt", 8) != 7: fail("sum")
    if modify_state("hunt", 1) != 8: fail("next")
    set_state("rank", "high", hero=e.hero)
    set_setting("hunt", True)
    if e.state.hunt != -1 or e.hero.state.rank != "none" or e.settings.hunt: fail("start")
    if e.enemy.state != None: fail("creature")

def on_attack_finished(e):
    if e.state.hunt != 8 or e.attacker.state.rank != "high" or not e.settings.hunt: fail("next handler")
    set_state("count", True)
    ui.float_text(e.attacker, "+", e.time)
    modify_state("hunt", 1)
    set_state("count", False)
`, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) { trace = append(trace, s) }})
			first, _ := unitBlow(t, 2)
			second, _ := unitBlow(t, 2)
			first.SetRules(res.Rules)
			second.SetRules(res.Rules)
			for i := 0; i < 256; i++ {
				tick := first.Tick()
				report := sim.StepReported(first, nil)
				sim.Step(second, nil)
				if first.Hash() != second.Hash() {
					t.Fatalf("peers at tick %d", tick)
				}
				if first.LiveValue(0, hunt) == -1 {
					continue
				}
				if first.LiveValue(0, hunt) != 8 || first.LiveValue(0, count) != 1 || first.LiveValue(1, rank) != 2 || first.LiveValue(0, setting) != 1 ||
					len(report.Texts) != 1 || report.Texts[0].Text.Words != fmt.Sprintf("+%d", tick/16) {
					t.Fatal("same tick", first.LiveSettings(), report.Texts, trace)
				}
				if !strings.Contains(strings.Join(trace, "\n"), "main.star:14: state") {
					t.Fatal(trace)
				}
				raw, err := first.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				joined, _ := unitBlow(t, 2)
				joined.SetRules(res.Rules)
				if err := joined.RestoreSession(raw, first.SessionWords()); err != nil || joined.Hash() != first.Hash() {
					t.Fatal("join after write", err, joined.LiveSettings())
				}
				return
			}
			t.Fatal("no event", trace)
		}},
		{"press and time", func(t *testing.T) {
			res := scripted(t, `def card(v):
    if v.state.count or v.hero.state.rank != "none": fail("defaults")
    return ui.window("Hunt", ui.value("Time",v.time),ui.button("go","Go"),ui.button("bad","Bad"))
def line(v):
    return ui.value("Time",v.time)
def on_press(p):
    if p.id == "bad":
        set_setting("hunt", 2)
        fail("setting accepted")
    if modify_state("hunt", 4) != 3: fail("amount")
    set_state("rank", "low", p.party[0])
    set_setting("hunt", True)
    if p.time != 0 or p.state.hunt != -1 or p.view.state.hunt != -1 or p.hero.state.rank != "none": fail("start")
    set_state("count", True)
    set_state("hunt", 0)
ui.entry("town","Hunt",card,hero="any")
ui.hud(line)
`, modrt.Options{})
			f := startPracticeMission(t, res)
			card, line := res.Views[0], res.Views[1]
			mw := f.live
			_, snap := mw.modSnapshot(uint32(mw.mission.ids[0]), true)
			view := modui.View{Snapshot: snap}
			row, err := card.Fill(view)
			if err != nil || !row.Read.WatchesTime() {
				t.Fatal(row, err)
			}
			button := row.Children[1]
			answer, err := card.Press(view, button, -1, modui.Press{Unavailable: "unavailable"})
			if err != nil || strings.Join(answer.Messages, "") != "unavailable" || len(mw.world.LiveSettings()) != 0 {
				t.Fatal("map press", answer, err)
			}
			hud, err := line.Fill(view)
			if err != nil || !hud.Read.WatchesTime() || hud.Read.Changed(snap.Units) {
				t.Fatal(hud, err)
			}
			for remaining := 16 - mw.world.Tick()%16; remaining > 0; remaining-- {
				sim.Step(mw.world, nil)
				if hud.Read.Changed(snap.Units) != (remaining == 1) {
					t.Fatal("time", mw.world.Tick())
				}
			}
			winMissionFlow(t, f, 20)
			f.endLive()
			f.Town.open = true
			room := f.TownScreen().(*townScreen)
			_, view.Snapshot = room.TownModSnapshot(true)
			row, err = card.Fill(view)
			if err != nil {
				t.Fatal(err)
			}
			press := modui.Press{State: room.ModAct(), Word: func(key string) string { return key }}
			answer, err = card.Press(view, row.Children[2], -1, press)
			if err != nil || strings.Join(answer.Messages, "") != "mods.act.setting" || len(f.Town.liveEntry) != 0 {
				t.Fatal(answer, err, f.Town.liveEntry)
			}
			answer, err = card.Press(view, row.Children[1], -1, press)
			if err != nil || strings.Join(answer.Messages, "") != "mods.act.state" {
				t.Fatal(answer, err)
			}
			_, now := room.TownModSnapshot(true)
			if now.Live[count] != 0 || now.Live[hunt] != 3 || now.Live[setting] != 1 || now.Live[rank] != 1 || !row.Read.Changed(now.Units) {
				t.Fatal(now.Live)
			}
			raw := globalsSave(t, f, false)
			_, mark := savedMark(t, raw)
			if len(mark.State["practice"]) != 2 || mark.State["practice"][0].Value != "3" || !exceedsSAV(raw) {
				t.Fatal(mark.State)
			}
		}},
		{"conflicting setting", func(t *testing.T) {
			var faults []string
			res := scripted(t, `def on_training(e):
    set_setting("hunt", True)
    return change("hunt", False, 50)
`, modrt.Options{Report: func(s string) { faults = append(faults, s) }})
			mw := startPracticeMission(t, res).live
			cmds := []sim.Command{sim.Attack(mw.mission.ids[0], poolEntity(t, mw.world, 91).ID)}
			for i := 0; i < 600 && len(faults) == 0; i++ {
				sim.Step(mw.world, cmds)
				cmds = nil
			}
			if len(faults) != 1 || !strings.Contains(faults[0], "change and set_setting") || mw.world.LiveValue(0, setting) != 1 {
				t.Fatal(faults, mw.world.LiveSettings())
			}
		}},
		{"declarations", func(t *testing.T) {
			mods := liveMod(t, "", "def on_training(e): pass\n")
			dir := mods[0].Dir
			var many strings.Builder
			for i := 0; i < 65; i++ {
				fmt.Fprintf(&many, "[v%d]\nscope='hero'\ntype='bool'\ndefault=false\n", i)
			}
			for _, bad := range []string{
				strings.Replace(memory, "scope=\"hero\"", "", 1),
				strings.Replace(memory, "mission", "mod", 1),
				memory + "label='rank'\n", memory + "editable=false\n",
				strings.Replace(memory, "max=8", "max=2147483648", 1),
				strings.Replace(memory, "high", "low", 1), many.String(),
			} {
				write(t, dir, mod.StateName, bad)
				if _, err := mod.LoadState(dir, 2); err == nil || !strings.Contains(err.Error(), "line") {
					t.Fatalf("invalid state without a line error %v", err)
				}
			}
			write(t, dir, mod.StateName, strings.Split(many.String(), "[v64]")[0])
			if values, err := mod.LoadState(dir, 2); err != nil || len(values) != 64 {
				t.Fatal(len(values), err)
			}
			if _, err := mod.LoadState(dir, 1); err == nil {
				t.Fatal("API 1 accepted state")
			}
			write(t, dir, mod.StateName, memory)
			only, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{})
			if err != nil || len(only.Views) != 0 || only.Set.Marked().Empty() {
				t.Fatal("memory alone", err, only.Views)
			}
			write(t, dir, mod.GlobalsFile, fmt.Sprintf("[[global]]\nid=%d\nname='hunt'\ninitial=0\n", mod.FirstGlobal))
			if _, err := modrt.Load(mods, "rom1-en", nil, modrt.Options{}); err == nil ||
				!strings.Contains(err.Error(), mod.StateName) || !strings.Contains(err.Error(), mod.GlobalsFile) {
				t.Fatal("conflicting names", err)
			}
		}},
		{"field order across mods", func(t *testing.T) {
			mods := liveMod(t, settings, "def on_training(e): pass\n")
			root := filepath.Dir(mods[0].Dir)
			write(t, mods[0].Dir, mod.StateName, memory)
			dir := filepath.Join(root, "later")
			write(t, dir, mod.ManifestName, "id='later'\ntitle='Later'\nversion='1'\napi=2\n")
			write(t, dir, mod.SettingsName, settings)
			write(t, dir, mod.StateName, memory)
			write(t, dir, modrt.EntryName, "def on_kill(e): pass\n")
			all, err := mod.Resolve(root, []string{"practice", "later"})
			if err != nil {
				t.Fatal(err)
			}
			both, err := modrt.Load(all, "rom1-en", nil, modrt.Options{})
			if err != nil {
				t.Fatal(err)
			}
			f := both.Rules.LiveFields()
			if len(f) != 8 || f[0].Mod != "later" || f[1].Mod != "practice" || f[1].State || !f[2].State {
				t.Fatal("state shifted a setting", f)
			}
		}},
		{"defaults and orders", func(t *testing.T) {
			f := start(t)
			w, id := f.live.world, f.live.mission.ids[0]
			check(t, f, 0, 0, -1, 0)
			if len(f.liveOptions(false, 0)) != 1 || len(f.liveOptions(true, uint32(id))) != 0 ||
				w.MaySetLive(sim.SetHeroSetting(f.live.localSlot, id, rank, 1)) ||
				w.MaySetLive(sim.SetModSetting(f.live.localSlot, hunt, 2)) ||
				w.SetStateValue(0, setting, 1) || w.SetStateValue(0, hunt, 9) ||
				w.SetStateValue(poolEntity(t, w, 91).ID, rank, 1) {
				t.Fatal("memory exposed to a setting order or an invalid write")
			}
			before, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			old := *w
			set(t, w, id, 1, 4, 2)
			if old.Hash() == w.Hash() || len(old.LiveSettings()) != 0 {
				t.Fatal("hash or snapshot")
			}
			set(t, w, id, 0, -1, 0)
			if after, err := w.MarshalBinary(); err != nil || !bytes.Equal(before, after) {
				t.Fatal("default form", err)
			}
			raw, _, a := saveCurrentEffect(t, f)
			_, mark := savedMark(t, raw)
			if len(a.State) != 0 || len(mark.State) != 0 || len(a.LiveSettings) != 0 {
				t.Fatal("stored defaults")
			}
		}},
		{"save win retry", func(t *testing.T) {
			f := start(t)
			w, id := f.live.world, f.live.mission.ids[0]
			set(t, w, id, 1, 4, 2)
			raw, _, a := saveCurrentEffect(t, f)
			_, mark := savedMark(t, raw)
			if !exceedsSAV(raw) || len(a.LiveSettings) != 0 || len(mark.State) != 0 || len(a.State) != 3 ||
				a.State[2].Mod != "practice" || a.State[2].Key != "rank" || a.State[2].Value != "high" ||
				a.State[2].Actor == nil || *a.State[2].Actor != id {
				t.Fatalf("mission record %+v", a.State)
			}
			f = reload(t, f)
			check(t, f, 0, 1, 4, 2)
			winIntoYard(t, f)
			check(t, f, 0, 0, 4, 2)
			set(t, f.live.world, f.live.mission.ids[0], 1, 7, 1)
			f = reload(t, f)
			check(t, f, 0, 1, 7, 1)
			m := f.live
			dest, line, open := f.continuity(20, m.mission.state, m.advanceNotice)(ui.NoticeRestart)
			if dest != ui.NoticeToMission || open == nil {
				t.Fatal(line)
			}
			if err := f.App("Retry").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			check(t, f, 0, 0, 4, 2)
		}},
		{"town and changed mod", func(t *testing.T) {
			f := start(t)
			set(t, f.live.world, f.live.mission.ids[0], 1, 4, 2)
			winMissionFlow(t, f, 20)
			f.endLive()
			f.Town.open = true
			room := f.TownScreen().(*townScreen)
			_, view := room.TownModSnapshot(true)
			if !view.HasHero || view.Live[rank] != 2 || view.Live[count] != 0 || len(room.TownModOptions(true, view.Hero.ID)) != 0 {
				t.Fatal("town snapshot", view)
			}
			f.Town.setCampaignValue(mapload.PartyMember{}, fields[count], 1)
			f.Town.setCampaignValue(mapload.PartyMember{}, fields[hunt], 6)
			raw := globalsSave(t, f, false)
			_, mark := savedMark(t, raw)
			if len(mark.Live) != 0 || len(mark.State["practice"]) != 2 || !exceedsSAV(raw) {
				t.Fatalf("town record %+v", mark.State)
			}
			room.TownModOptions(false, 0)[0].Set(1)
			raw = globalsSave(t, f, false)
			_, mark = savedMark(t, raw)
			if len(mark.Live["practice"]) != 1 || len(mark.State["practice"]) != 2 {
				t.Fatal("same name lost")
			}
			for _, edit := range []struct {
				from, to       string
				campaign, hero int32
				reset          string
			}{
				{"", "", 6, 2, ""},
				{"\"low\",\"high\"", "\"high\",\"low\"", 6, 1, ""},
				{"default=-1", "default=6", 6, 2, ""},
				{"high", "top", 6, 0, "rank"},
				{"max=8", "max=5", -1, 2, "hunt"},
				{"campaign", "mission", -1, 2, "hunt"},
				{"hero", "campaign", 6, 0, "rank"},
				{"[hunt]", "[other]", -1, 2, "hunt"},
				{"type=\"int\"\nmin=-1\nmax=8\ndefault=-1", "type=\"bool\"\ndefault=false", 0, 2, "hunt"},
			} {
				next := loadPracticeMemory(t, strings.Replace(memory, edit.from, edit.to, 1))
				if edit.from != "" && next.Set.Digest() == r.Set.Digest() {
					t.Fatalf("digest ignored change %q", edit.from)
				}
				cold := livePracticeFront(t, next)
				_, town, err := cold.RestoreOriginal(raw)
				if !town {
					t.Fatalf("town LOAD %q %v", edit.from, err)
				}
				if edit.reset != "" {
					if rows := modLoadRows(t, err); len(rows) != 1 || rows[0] != resetSetting("practice", edit.reset) {
						t.Fatalf("town LOAD %q resets %+v", edit.from, rows)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if err := cold.App("Town").OpenMission(cold.MissionOpener(20)); err != nil {
					t.Fatal(err)
				}
				check(t, cold, 1, 0, edit.campaign, edit.hero)
			}
		}},
		{"guest and waiting members", func(t *testing.T) {
			d := campaignFlowRows(t, campaignFlowRow(20, "guest = 22\nchapter = 30\nmap = \"maps/detour.alm\""))
			f := campaignFlowFront(t, d)
			f.Table.Rules = r.Rules
			f.Table.Mods.Set.Mods = append(f.Table.Mods.Set.Mods, r.Set.Mods...)
			openMissionFlow(t, f, 10)
			main := f.live.mission.party[0]
			set(t, f.live.world, f.live.mission.ids[0], 1, 4, 1)
			winMissionFlow(t, f, 20)
			openMissionFlow(t, f, 20)
			check(t, f, 0, 0, 4, 0)
			guest := f.live.mission.party[0]
			set(t, f.live.world, f.live.mission.ids[0], 1, 7, 2)
			winMissionFlow(t, f, 0)
			guest.ID = "join:0"
			room := f.TownScreen().(*townScreen)
			if m, g := room.campaignValues(main), room.campaignValues(guest); m[rank] != 1 || g[rank] != 2 || m[hunt] != 7 || g[count] != 0 {
				t.Fatal("waiting party or guest", m, g)
			}
			w := lockstepFixtureWorld(t, lockstepFixtureMap(), []uint32{sim.SelfSlot}).world
			w.SetRules(r.Rules)
			w.SetMainHeroes([]sim.EntityID{0})
			m := missionNotices{party: []mapload.PartyMember{guest}, ids: []sim.EntityID{0}, liveTown: f.Town}
			m.seatJoinedState(w, 0)
			if w.LiveValue(0, rank) != 2 || w.LiveValue(0, hunt) != -1 {
				t.Fatal("handover must restore only the new member", w.LiveSettings())
			}
		}},
		{"departed and waiting companions", func(t *testing.T) {
			w := lockstepFixtureWorld(t, lockstepFixtureMap(), []uint32{sim.SelfSlot}).world
			w.SetRules(r.Rules)
			w.SetMainHeroes([]sim.EntityID{0, 1})
			left := mapload.PartyMember{ID: "joined", PlayerCharacter: true, CompanionNPC: 22}
			waiting := mapload.PartyMember{ID: "waiting", PlayerCharacter: true, CompanionNPC: 23}
			town := &Town{}
			town.setCampaignValue(left, fields[rank], 1)
			town.setCampaignValue(waiting, fields[rank], 2)
			if !w.SetStateValue(1, rank, 1) || !w.SetStateValue(1, rank, fields[rank].Default) {
				t.Fatal("companion could not reset his memory")
			}
			roster := map[sim.EntityID]mapload.PartyMember{1: left, 2: waiting}
			if err := carryLiveEntry(carrierTown{t: town, w: w, roster: roster}); err != nil {
				t.Fatal(err)
			}
			got := town.liveValues(r.Rules, []mapload.PartyMember{left, waiting}, []sim.EntityID{3, 4}, false)
			if len(got) != 1 || got[0] != (sim.LiveSetting{Actor: 4, Field: rank, Value: 2}) {
				t.Fatal("returning companions", got)
			}
		}},
		{"invalid records", func(t *testing.T) {
			f := start(t)
			ms := f.live.mission.state
			id := ms.Start.IDs[0]
			ids := map[sim.EntityID]sim.EntityID{id: id}
			hero := currentState{Mod: "practice", Actor: &id, SettingRecord: liveRecord(fields[rank], 1)}
			wrong := currentState{Mod: "practice", SettingRecord: liveRecord(fields[setting], 1)}
			for _, a := range []currentActionData{
				{LiveSettings: []sim.LiveSetting{{Field: hunt, Value: 1}}},
				{State: []currentState{hero, hero}},
				{State: []currentState{wrong}},
				{State: []currentState{{Mod: "practice", SettingRecord: hero.SettingRecord}}},
				{State: []currentState{{Mod: "practice", SettingRecord: liveRecord(fields[hunt], 9)}}},
			} {
				if err := a.restoreLive(ms, ids); err == nil || len(ms.World.LiveSettings()) != 0 {
					t.Fatal("accepted invalid mission record")
				}
			}
			bad := modStore[partySetting]{"practice": {{state: true, SettingRecord: liveRecord(fields[count], 1)}}}
			if err := checkEntry(bad, r.Rules, false, &modTownLoss{}); err == nil {
				t.Fatal("mission row admitted to town")
			}
		}},
		{"join and peers", func(t *testing.T) {
			a, b, _ := lockstepFixturePair(t)
			for _, m := range []*mapWorld{a, b} {
				m.world.SetRules(r.Rules)
				m.world.SetMainHeroes([]sim.EntityID{0, 2})
				set(t, m.world, 0, 1, 5, 2)
			}
			lockstepAdvancePair(t, a, b, LockstepCommandDelay+2)
			raw, err := a.world.MarshalBinary()
			if err != nil || a.world.Hash() != b.world.Hash() {
				t.Fatal("different peers", err)
			}
			w := lockstepFixtureWorld(t, lockstepFixtureMap(), []uint32{sim.SelfSlot, 2}).world
			w.SetRules(r.Rules)
			if err := w.RestoreSession(raw, a.world.SessionWords()); err != nil || w.Hash() != a.world.Hash() {
				t.Fatal("join", err)
			}
			w.SetMainHeroes([]sim.EntityID{0, 2})
			if w.LiveValue(0, count) != 1 || w.LiveValue(0, hunt) != 5 || w.LiveValue(0, rank) != 2 || w.LiveValue(2, rank) != 0 || w.SetStateValue(1, rank, 1) {
				t.Fatal("join values", w.LiveSettings())
			}
			if !w.SetStateValue(2, rank, 1) {
				t.Fatal("joined hero")
			}
			w.SetNetworkSession(true)
			leaveAtTheClaimedTick(t, w, 2)
			if w.LiveValue(2, rank) != 0 || w.LiveValue(0, rank) != 2 || len(w.LiveSettings()) != 3 {
				t.Fatal("removed hero", w.LiveSettings())
			}
		}},
		{"player enters a running map", func(t *testing.T) {
			c := sessionEndCases()[0]
			makeFront := c.front
			c.front = func(t *testing.T) *FrontEnd {
				f := makeFront(t)
				if err := f.SetMods(r.Rules, r.Set, false); err != nil {
					t.Fatal(err)
				}
				return f
			}
			s := openRulesSession(t, c, [2]string{})
			if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
				t.Fatal(err)
			}
			s.step(t, "host", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
			host := s.f[0].live
			id := netPlayHero(t, host, host.localSlot).ID
			set(t, host.world, id, 1, 5, 2)
			s.joinRunning(t, "join with memory")
			s.turns(t, 3)
			joined := s.f[1].live
			own := netPlayHero(t, joined, joined.localSlot).ID
			for _, f := range s.f {
				w := f.live.world
				if w.LiveValue(0, count) != 1 || w.LiveValue(0, hunt) != 5 || w.LiveValue(id, rank) != 2 || w.LiveValue(own, rank) != 0 {
					t.Fatal("entrant", w.LiveSettings())
				}
			}
		}},
		{"fallen network hero", func(t *testing.T) {
			for _, c := range sessionEndCases() {
				f, app, _, id, _ := returnSession(t, c)
				m := f.live
				m.world.SetRules(r.Rules)
				set(t, m.world, id, 1, 4, 1)
				returnFall(t, f, id)
				if m.world.LiveValue(id, rank) != 1 || !m.world.SetStateValue(id, rank, 2) {
					t.Fatal("fallen body lost state")
				}
				returnSpace(t, f, app)
				m.tick()
				hero := returnHeroEntity(t, f, id)
				if !hero.Alive() || m.world.LiveValue(id, rank) != 2 {
					t.Fatal("return lost state")
				}
			}
		}},
	} {
		t.Run(tc.name, tc.run)
	}
}

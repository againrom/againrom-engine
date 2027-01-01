package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The purse example pays at the start and at the script's win of a mission,
// once each, through SAVE, LOAD and Continue, and the next town has the gold.
// Between that win and what follows it a script of both games pays the party
// again: before the town in the first game, before mission 20, which mission
// 10 opens at once, in the second. There it also writes a global of the map on
// the map and between.
// In a network game a player who enters is paid once and not on his return.
func TestMissionStartAndWinPayOnce(t *testing.T) {
	const start, win, between = 100, 1000, 10
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "mods", "examples", "purse", "main.star"))
	if err != nil {
		t.Fatal(err)
	}
	purse := string(raw) + "\n\ndef on_between_missions(e):\n    if e.next == None:\n        modify_gold(e.party[0], 10)\n"
	alone := strings.Replace(purse, "len(e.party) - 1", "len(e.party)", 1)
	if alone == purse {
		t.Fatal("the example counts the party another way")
	}
	load := func(t *testing.T, trace func(string)) modrt.Result {
		t.Helper()
		r, err := modrt.Load(liveMod(t, "", alone), "rom1-en", nil, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: trace})
		if err != nil || len(r.PageErrors) != 0 {
			t.Fatal(err, r.PageErrors)
		}
		return r
	}
	// play takes the mission f runs, whose party held before, from its first
	// frame to the town. reload is the front that LOADs f's SAVE.
	play := func(t *testing.T, f *FrontEnd, before int64, reload func(*testing.T, *FrontEnd) *FrontEnd) (*FrontEnd, int64) {
		t.Helper()
		want := before + start
		check := func(when string, outcome sim.Outcome) {
			t.Helper()
			if w := f.live.world; w.Balance(f.live.localSlot) != want || w.Outcome() != outcome {
				t.Fatalf("%s: gold %d, outcome %v, want %d and %v", when, w.Balance(f.live.localSlot), w.Outcome(), want, outcome)
			}
		}
		check("the start", sim.OutcomeUndecided)
		f = reload(t, f)
		f.live.tick()
		check("after LOAD", sim.OutcomeUndecided)
		missionSteps(f.live, 3)
		want += win
		check("the win", sim.OutcomeWon)
		if dest, _, _ := f.live.advanceNotice(ui.NoticeContinue); dest != ui.NoticeStay || !f.live.mission.delayedVictory {
			t.Fatal("Continue did not keep the map")
		}
		missionSteps(f.live, 3)
		check("after Continue", sim.OutcomeWon)
		f = reload(t, f)
		missionSteps(f.live, 3)
		check("after LOAD of the won mission", sim.OutcomeWon)
		if next, line := (frontTransitions{f}).finishWon(f.liveMission, f.live.mission.state); next < 0 {
			t.Fatal(line)
		}
		want += between
		if int64(f.Town.Gold()) != want {
			t.Fatalf("the town has %d gold, want %d", f.Town.Gold(), want)
		}
		return f, want
	}

	t.Run("first game", func(t *testing.T) {
		r := load(t, nil)
		hunt := synth.ALM(synth.ALMOptions{Width: 40, Height: 40, Type7Payload: scriptPayloadWithDrop(nil, nil),
			Units: []synth.ALMUnit{{X: 31<<8 | 128, Y: 31<<8 | 128, ClassID: 70, UnitID: 91, Owner: 3}}})
		front := func(t *testing.T, told bool) *FrontEnd {
			f := twoPracticeMaps(t, practiceFront(t), hunt, duelMapBytes())
			c := Campaign{Main: []int{10, 20}, Offered: []int{10, 20}, Chapters: map[int]Chapter{10: {Mission: 10}, 20: {Mission: 20}}}
			f.Campaign, f.Town, f.Font = resolved(c, nil), NewTown(c), resolved(missionFont(), nil)
			if told {
				if err := f.SetMods(r.Rules, r.Set, false); err != nil {
					t.Fatal(err)
				}
			}
			return f
		}
		open := func(told bool) *FrontEnd {
			f := front(t, told)
			party := f.ChargenParty(ui.ChargenResult{Name: "Hunter", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
			if err := f.App("Start").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
				t.Fatal(err)
			}
			return f
		}
		f, gold := play(t, open(true), open(false).live.world.Balance(sim.SelfSlot), func(t *testing.T, f *FrontEnd) *FrontEnd {
			raw, _, _ := saveCurrentEffect(t, f)
			cold := front(t, true)
			mission, town, err := cold.RestoreOriginal(raw)
			if err != nil || town {
				t.Fatal("mission LOAD", town, err)
			}
			if err := cold.App("Load").OpenMission(mission); err != nil {
				t.Fatal(err)
			}
			return cold
		})
		f.endLive()
		if err := f.App("Next").OpenMission(f.MissionOpener(20)); err != nil {
			t.Fatal(err)
		}
		if got := f.live.world.Balance(sim.SelfSlot); got != gold+start {
			t.Fatalf("the next mission starts with %d gold, want %d", got, gold+start)
		}
	})

	t.Run("second game", func(t *testing.T) {
		mill := secondGlobalsMap(t, secondMissionContent{side: 128, actions: []alm.ScriptNode{{Label: "Win", Opcode: 4, ID: 51}}},
			alm.ScriptTrigger{Name: "Finish", Once: 1, Acts: []uint32{51}})
		files := secondGlobalsFiles(t, mill, nil)
		files["mod.toml"] = []byte(strings.Replace(string(files["mod.toml"]), "api = 1", "api = 2", 1))
		globals := strings.NewReplacer("if e.next == None:", "if e.next == 20:", "reward(e.party[0], WIN)", "reward(e.party[0], WIN)\n    set_state(\"goblins_driven\", 1)",
			"modify_gold(e.party[0], 10)", "modify_gold(e.party[0], 10)\n        modify_state(\"mill_coins\", e.state.goblins_driven + 2)")
		files["main.star"] = append(files["main.star"], globals.Replace(purse)...)
		dir := secondGlobalsDir(t, files)
		front := func(t *testing.T) (*FrontEnd, *ui.App, *townScreen) {
			f, app, screen := secondGlobalsFront(t, dir)
			f.Font = resolved(missionFont(), nil)
			return f, app, screen
		}
		f, app, screen := front(t)
		secondBagEnter(t, f, app, screen)
		before := f.live.world.Balance(f.live.localSlot)
		reload := func(t *testing.T, f *FrontEnd) *FrontEnd {
			raw := secondPageSave(t, f, app)
			saves := t.TempDir()
			if err := os.WriteFile(filepath.Join(saves, "game0001.sav"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			cold, coldApp, coldScreen := front(t)
			save, list, load := cold.SaveSeams(SaveStore{Dir: saves}, OriginalStore{}, nil)
			coldApp.SetSaveSeams(save, list, load)
			groundAppLoad(t, coldApp, list, "game0001.sav")
			if cold.live == nil {
				t.Fatal("the file does not LOAD")
			}
			app, screen = coldApp, coldScreen
			return cold
		}
		// A SAVE before the first step tells the start after its LOAD.
		if f = reload(t, f); f.live.world.Tick() != 0 || f.live.world.Balance(f.live.localSlot) != before {
			t.Fatal("the mission did not wait for its first step")
		}
		f.live.tick()
		f, gold := play(t, f, before, reload)
		if next := f.Town.second.enteredWithoutMap(); next != 20 {
			t.Fatalf("the win opens mission %d at once, want 20", next)
		}
		at := screen.enterLocation(partyPlace{kind: placeMission, id: 20})
		if at.Open == nil {
			t.Fatal("the map opened no mission", at.Msg)
		}
		if err := app.OpenMission(at.Open); err != nil || f.live == nil {
			t.Fatal(err, app.HeadlessMessage())
		}
		if got := f.live.world.ScriptGlobals(); len(got) != 3 || got[0].Value != 1 || got[1].Value != 8 {
			t.Fatalf("the next mission starts with the globals %v, want 1 and 8", got)
		}
		f.live.tick()
		if got := f.live.world.Balance(f.live.localSlot); got != gold+start {
			t.Fatalf("the next mission starts with %d gold, want %d", got, gold+start)
		}
	})

	for _, c := range sessionEndCases() {
		t.Run("a running "+c.name, func(t *testing.T) {
			var told []string
			r := load(t, func(s string) {
				if strings.Contains(s, "on_mission_") {
					told = append(told, s)
				}
			})
			made := c.front
			c.front = func(t *testing.T) *FrontEnd {
				f := made(t)
				if err := f.SetMods(r.Rules, r.Set, false); err != nil {
					t.Fatal(err)
				}
				return f
			}
			s := openRulesSession(t, c, [2]string{})
			if err := s.app[0].HeadlessConnectionAnswer(2); err != nil {
				t.Fatal(err)
			}
			s.step(t, "the host alone", func() bool { return s.f[0].live != nil && s.f[0].live.world.Tick() > 20 })
			if len(told) != 1 || !strings.HasPrefix(told[0], "tick 0 ") {
				t.Fatalf("the host's start told %q", told)
			}
			s.joinRunning(t, "the entry")
			s.turns(t, 2)
			if len(told) != 3 || told[1] != told[2] || strings.HasPrefix(told[1], "tick 0 ") {
				t.Fatalf("the entry told %q", told)
			}
			s.loseGuest(t)
			s.joinRunning(t, "the return")
			s.turns(t, 2)
			if len(told) != 3 {
				t.Fatalf("the return told %q", told[3:])
			}
		})
	}
}

package game

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The example ward takes harm until it is spent and fills with time, alike on
// two machines and through a save, in both games.
func TestWardTakesHarmAlikeThroughSaveAndLoad(t *testing.T) {
	var faults []string
	load := func(root, name, base string) modrt.Result {
		t.Helper()
		entries, err := mod.Resolve(root, []string{name})
		if err != nil {
			t.Fatal(err)
		}
		res, err := modrt.Load(entries, base, nil, modrt.Options{Report: func(s string) { faults = append(faults, s) }})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	ward := func(base string) modrt.Result {
		t.Helper()
		res := load(filepath.Join("..", "..", "docs", "mods", "examples"), "ward", base)
		if len(res.PageErrors)+len(res.Warnings) != 0 {
			t.Fatal(res.PageErrors, res.Warnings)
		}
		return res
	}
	written := func(line string) modrt.Result {
		t.Helper()
		root := t.TempDir()
		dir := filepath.Join(root, "harm")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"mod.toml": "id = \"harm\"\ntitle = \"Harm\"\nversion = \"1.0\"\napi = 2\n",
			"main.star": "def on_before_damage(e):\n    " + line + "\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return load(root, "harm", "rom1-en")
	}
	field := func(r modrt.Result, key string) int32 {
		return int32(slices.IndexFunc(r.Rules.LiveFields(), func(f rules.LiveField) bool { return f.Key == key }))
	}
	const health = 100000
	build := func(dialect sim.ScriptDialect, r sim.Rules) *sim.World {
		t.Helper()
		hero := sim.Entity{ID: 1, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true, HP: health, MaxHP: health,
			X: 4, Y: 4, MainSkill: 1, XPSlot: 1, Mind: 24}
		enemy := sim.Entity{ID: 2, Owner: 3, TypeID: 70, HP: 5000, MaxHP: 5000, X: 5, Y: 4,
			AttackCharge: 3, AttackRelax: 1, DamageBase: 20, Reach: 1, AlwaysHits: true}
		script, err := sim.NewExtendedScript(dialect, 100, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		w, err := sim.NewScriptedWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{hero, enemy}, script)
		if err != nil {
			t.Fatal(err)
		}
		w.SetRules(r)
		w.SetMainHeroes([]sim.EntityID{1})
		return w
	}
	hp := func(w *sim.World) int32 {
		e, _ := w.Entity(1)
		return e.HP
	}
	for _, game := range []struct {
		base    string
		dialect sim.ScriptDialect
	}{{"rom1-en", sim.ScriptROM1}, {"rom2-ru", sim.ScriptROM2}} {
		t.Run(game.base, func(t *testing.T) {
			res := ward(game.base)
			used, at := field(res, "used"), field(res, "at")
			worlds := []*sim.World{build(game.dialect, res.Rules), build(game.dialect, res.Rules)}
			step := func(cmds ...sim.Command) {
				t.Helper()
				for _, w := range worlds {
					sim.Step(w, cmds)
					if w.Hash() != worlds[0].Hash() {
						t.Fatal("the Worlds differ at tick", w.Tick())
					}
				}
			}
			// What an earlier mission spent is forgotten at the first step.
			for _, w := range worlds {
				if err := w.SeatLiveSettings([]sim.LiveSetting{{Actor: 1, Field: min(used, at), Value: 25}, {Actor: 1, Field: max(used, at), Value: 25}}); err != nil {
					t.Fatal(err)
				}
			}
			step(sim.Attack(2, 1))
			if worlds[0].LiveValue(1, used)+worlds[0].LiveValue(1, at) != 0 {
				t.Fatal("a new mission began with a spent ward")
			}
			for i := 0; worlds[0].LiveValue(1, used) == 0; i++ {
				if i == 400 {
					t.Fatal("the ward took nothing")
				}
				step()
			}
			if worlds[0].LiveValue(1, used) != 20 || hp(worlds[0]) != health {
				t.Fatal("of a blow of 20 the ward took", worlds[0].LiveValue(1, used), "health", hp(worlds[0]))
			}
			raw, err := worlds[0].MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			cold := new(sim.World)
			if err := cold.UnmarshalBinary(raw); err != nil {
				t.Fatal(err)
			}
			cold.SetRules(res.Rules)
			cold.SetMainHeroes([]sim.EntityID{1})
			worlds = append(worlds, cold)
			for range 400 {
				step()
			}
			if lost := health - hp(cold); lost <= 0 || lost%20 == 0 || cold.LiveValue(1, used) > 30 {
				t.Fatal("after the load the hero lost", lost, "and the ward took", cold.LiveValue(1, used))
			}
		})
	}
	if len(faults) != 0 {
		t.Fatal(faults)
	}

	// Two calls that act and one that answers a miss.
	for line, want := range map[string]string{"pay(1)": "pay", "modify_hp(e.target, 5)": "modify_hp", "return 'miss'": ""} {
		faults = nil
		res := written(line)
		w := build(sim.ScriptROM1, res.Rules)
		sim.Step(w, []sim.Command{sim.Attack(2, 1)})
		for range 60 {
			sim.Step(w, nil)
		}
		lost := health - hp(w)
		if want == "" {
			if lost != 0 || len(faults)+len(res.PageErrors) != 0 {
				t.Fatal("a miss cost", lost, faults, res.PageErrors)
			}
			continue
		}
		if lost == 0 || lost%20 != 0 {
			t.Fatal(line, "changed the harm to", lost)
		}
		for _, said := range [][]string{faults, res.PageErrors} {
			if len(said) != 1 || !strings.Contains(said[0], want+": the harm is not dealt yet. Do this in on_damage or on_attack_finished") || !strings.Contains(said[0], "main.star:2") {
				t.Fatal(line, "says", said)
			}
		}
	}

	t.Run("save file", func(t *testing.T) {
		faults = nil
		res := ward("rom1-en")
		front := func() *FrontEnd {
			f := practiceFront(t)
			row := f.Table.Units.(dbCollection)[1].params
			row[11], row[12] = 12, 12
			if err := f.SetMods(res.Rules, res.Set, false); err != nil {
				t.Fatal(err)
			}
			return f
		}
		f := front()
		party := f.ChargenParty(ui.ChargenResult{Name: "Ward", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
		if err := f.App("Ward").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
		id, w, used := f.live.mission.ids[0], f.live.world, field(res, "used")
		enemy := poolEntity(t, w, 91).ID
		sim.Step(w, []sim.Command{sim.Attack(id, enemy), sim.Attack(enemy, id)})
		for i := 0; w.LiveValue(id, used) == 0; i++ {
			if i == 4000 {
				t.Fatal("the ward took nothing")
			}
			sim.Step(w, nil)
		}
		raw, _, _ := saveCurrentEffect(t, f)
		reload := func() *sim.World {
			cold := front()
			open, town, err := cold.RestoreOriginal(raw)
			if err != nil || town {
				t.Fatal("LOAD", town, err)
			}
			if err := cold.App("Ward loaded").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			assertCurrentWorldEqual(t, w, cold.live.world, "ward")
			if got := cold.live.world.LiveValue(id, used); got != w.LiveValue(id, used) {
				t.Fatal("the loaded ward holds", got)
			}
			return cold.live.world
		}
		a, b := reload(), reload()
		for range 400 {
			sim.Step(a, nil)
			sim.Step(b, nil)
			if a.Hash() != b.Hash() {
				t.Fatal("two loads differ at tick", a.Tick())
			}
		}
		if len(faults) != 0 {
			t.Fatal(faults)
		}
	})
}

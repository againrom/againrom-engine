package game

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The example vampire heals a hero by a share of his blow, alike on two
// machines and through a save, in both games.
func TestVampireDrinksAlikeThroughSaveAndLoad(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"vampire"})
	if err != nil {
		t.Fatal(err)
	}
	load := func(base string) modrt.Result {
		res, err := modrt.Load(entries, base, nil, modrt.Options{Report: func(s string) { t.Error(s) }})
		if err != nil || len(res.PageErrors) != 0 {
			t.Fatal(err, res.PageErrors)
		}
		return res
	}
	field := func(r modrt.Result, key string) int32 {
		return int32(slices.IndexFunc(r.Rules.LiveFields(), func(f rules.LiveField) bool { return f.Key == key }))
	}
	for _, game := range []struct {
		base    string
		dialect sim.ScriptDialect
	}{{"rom1-en", sim.ScriptROM1}, {"rom2-ru", sim.ScriptROM2}} {
		t.Run(game.base, func(t *testing.T) {
			res := load(game.base)
			drunk, share := field(res, "drunk"), field(res, "share")
			ready := func(w *sim.World) *sim.World {
				w.SetRules(res.Rules)
				w.SetMainHeroes([]sim.EntityID{1})
				return w
			}
			build := func() *sim.World {
				hero := sim.Entity{ID: 1, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true, HP: 40, MaxHP: 100,
					X: 4, Y: 4, MainSkill: 1, XPSlot: 1, Mind: 24, AttackCharge: 3, AttackRelax: 1, DamageBase: 20, Reach: 1, AlwaysHits: true}
				enemy := sim.Entity{ID: 2, Owner: 3, TypeID: 70, HP: 5000, MaxHP: 5000, XPValue: 40, X: 5, Y: 4, DyingTime: 1}
				script, err := sim.NewExtendedScript(game.dialect, 100, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				w, err := sim.NewScriptedWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{hero, enemy}, script)
				if err != nil {
					t.Fatal(err)
				}
				return ready(w)
			}
			// Only the first machine shows what happens.
			worlds := []*sim.World{build(), build()}
			step := func(cmds ...sim.Command) {
				t.Helper()
				sim.StepReported(worlds[0], cmds)
				for _, w := range worlds[1:] {
					sim.Step(w, cmds)
					if w.Hash() != worlds[0].Hash() {
						t.Fatal("the Worlds differ at tick", w.Tick())
					}
				}
			}
			step(sim.SetHeroSetting(sim.SelfSlot, 1, share, 50))
			before, _ := worlds[0].Entity(1)
			step(sim.Attack(1, 2))
			for i := 0; worlds[0].LiveValue(1, drunk) == 0; i++ {
				if i == 400 {
					t.Fatal("the hero drank nothing")
				}
				before, _ = worlds[0].Entity(1)
				step()
			}
			if after, _ := worlds[0].Entity(1); worlds[0].LiveValue(1, drunk) != 10 || after.HP < before.HP+10 {
				t.Fatalf("a blow of 20 gave %d, health %d to %d", worlds[0].LiveValue(1, drunk), before.HP, after.HP)
			}
			raw, err := worlds[0].MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			cold := new(sim.World)
			if err := cold.UnmarshalBinary(raw); err != nil {
				t.Fatal(err)
			}
			worlds = append(worlds, ready(cold))
			for range 400 {
				step()
			}
			if e, _ := worlds[2].Entity(1); worlds[2].LiveValue(1, drunk) <= 10 || e.HP > e.MaxHP {
				t.Fatalf("after the load: drunk %d, health %d of %d", worlds[2].LiveValue(1, drunk), e.HP, e.MaxHP)
			}
		})
	}
	t.Run("save file", func(t *testing.T) {
		res := load("rom1-en")
		front := func() *FrontEnd {
			f := practiceFront(t)
			row := f.Table.Units.(dbCollection)[1].params
			row[15], row[37] = 0, 0
			if err := f.SetMods(res.Rules, res.Set, false); err != nil {
				t.Fatal(err)
			}
			return f
		}
		f := front()
		party := f.ChargenParty(ui.ChargenResult{Name: "Vampire", Choices: []int{0, 0, 0}, Stats: []int{31, 27, 24, 29}})
		if err := f.App("Vampire").OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
		id, w := f.live.mission.ids[0], f.live.world
		drunk, share := field(res, "drunk"), field(res, "share")
		hero := generatedCampaignEntity(t, f, id)
		sim.Step(w, []sim.Command{sim.Damage(id, hero.MaxHP/2), sim.SetHeroSetting(f.live.localSlot, id, share, 50),
			sim.Attack(id, poolEntity(t, w, 91).ID)})
		for i := 0; w.LiveValue(id, drunk) == 0; i++ {
			if i == 2000 {
				t.Fatal("the hero drank nothing")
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
			if err := cold.App("Vampire loaded").OpenMission(open); err != nil {
				t.Fatal(err)
			}
			assertCurrentWorldEqual(t, w, cold.live.world, "vampire")
			if got := cold.live.world.LiveValue(id, drunk); got != w.LiveValue(id, drunk) {
				t.Fatal("the loaded hero drank", got)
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
	})
}

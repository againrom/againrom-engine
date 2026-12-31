package game

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// The example mender pays a mage for the health he gives back to his own, alike
// on two machines and through a save with the heal in flight, in both games.
func TestMenderPaysAlikeThroughSaveAndLoad(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"mender"})
	if err != nil {
		t.Fatal(err)
	}
	for _, game := range []struct {
		base    string
		dialect sim.ScriptDialect
		heal    uint16
	}{{"rom1-en", sim.ScriptROM1, 6}, {"rom2-ru", sim.ScriptROM2, 24}} {
		t.Run(game.base, func(t *testing.T) {
			res, err := modrt.Load(entries, game.base, nil, modrt.Options{Report: func(s string) { t.Error(s) }})
			if err != nil || len(res.PageErrors) != 0 {
				t.Fatal(err, res.PageErrors)
			}
			percent := int32(slices.IndexFunc(res.Rules.LiveFields(), func(f rules.LiveField) bool { return f.Key == "percent" }))
			ready := func(w *sim.World) *sim.World {
				w.SetRules(res.Rules)
				w.SetMainHeroes([]sim.EntityID{1, 2})
				return w
			}
			// treat heals the patient under a share and gives the experience of the
			// mage in the school of the spell, and the health the patient got.
			treat := func(patient sim.EntityID, share int32) (xp, health int32) {
				t.Helper()
				mage := sim.Entity{ID: 1, Owner: sim.SelfSlot, TypeID: sim.HeroTypeID(true, false), Humanoid: true, GainsXP: true, HP: 40, MaxHP: 100,
					X: 4, Y: 4, Mind: 24, MaxMana: 100, Mana: 100, KnownSpells: 1 << game.heal, ScanRange: 8, HealthRegenPeriod: 100}
				mage.Skill[2], mage.SkillXP[2] = 20, sim.Rules{}.SkillXP(20)
				// A hurt mage heals himself first, unasked.
				if patient != mage.ID {
					mage.HP = mage.MaxHP
				}
				var relations sim.Relations
				relations.Set(sim.SelfSlot, sim.SelfSlot, 2)
				friend := sim.Entity{ID: 2, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true, HP: 40, MaxHP: 100,
					X: 6, Y: 4, MainSkill: 1, XPSlot: 1, HealthRegenPeriod: 100}
				rows := []sim.SpellRule{{ID: game.heal, School: 2, ManaCost: 5, MaxRange: 8, DamageMin: 10, DamageMax: 10,
					TargetsUnit: true, Restorative: true, Delivery: 2, EffectSpeed: 20}}
				if game.dialect == sim.ScriptROM2 {
					sim.AssignSecondGameArms(rows)
				}
				build := func() *sim.World {
					script, err := sim.NewExtendedScript(game.dialect, 100, nil, nil, nil)
					if err != nil {
						t.Fatal(err)
					}
					w, err := sim.NewStockedSpelledWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, sim.Terrain{}, []sim.Entity{mage, friend},
						script, relations, nil, nil, rows)
					if err != nil {
						t.Fatal(err)
					}
					return ready(w)
				}
				worlds := []*sim.World{build(), build()}
				// Only the first machine shows what happens.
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
				step(sim.SetHeroSetting(sim.SelfSlot, 1, percent, share))
				before, _ := worlds[0].Entity(patient)
				step(sim.Cast(1, patient, sim.SpellID(game.heal)))
				for i := 0; worlds[0].PendingSpellDeliveries() == 0; i++ {
					if i == 400 {
						t.Fatal("no heal took off")
					}
					step()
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
				for range 60 {
					step()
				}
				healer, _ := cold.Entity(1)
				after, _ := cold.Entity(patient)
				return healer.SkillXP[2] - mage.SkillXP[2], after.HP - before.HP
			}
			for _, patient := range []sim.EntityID{1, 2} {
				plain, health := treat(patient, 0)
				paid, same := treat(patient, 100)
				double, _ := treat(patient, 200)
				if gain := paid - plain; gain <= 0 || gain > health || same != health || double-plain != 2*gain {
					t.Fatalf("patient %d got %d health, the mage %d, %d and %d experience at 0, 100 and 200 percent", patient, health, plain, paid, double)
				}
			}
		})
	}
}

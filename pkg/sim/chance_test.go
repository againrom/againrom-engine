package sim

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// A chance a script asks for never moves the generator of the World, in both
// games and in both random modes, and a loaded World answers alike.
func TestChanceReadsTheGeneratorAndNeverMovesIt(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, original := range []bool{false, true} {
			listen := func(w *World, ask func(RuleEvent)) *World {
				w.SetRules(w.Rules().WithDecision(RuleDamage, RuleDecision{Calls: 240, Decide: func(e RuleEvent, over bool) int64 {
					if !over {
						ask(e)
					}
					return 0
				}}))
				return w
			}
			fight := func(ask func(RuleEvent)) *World {
				bolt := wpnRule(6, 6, 5)
				bolt.School = 1
				rows := []SpellRule{bolt}
				if second {
					AssignSecondGameArms(rows)
				}
				caster := wpnCaster(1, 0, 0, rows[0].ID, 30, 1, 0)
				caster.Owner, caster.MaxMana, caster.Mana, caster.DamageBase, caster.AlwaysHits = 1, 0, 0, 5, true
				victim := spEnt(2, 1, 0)
				victim.Owner, victim.HP, victim.MaxHP = 3, 100000, 100000
				dialect := ScriptROM1
				if second {
					dialect = ScriptROM2
				}
				script, err := NewExtendedScript(dialect, 100, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				w, err := NewSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, nil, []Entity{caster, victim}, script, rows)
				if err != nil {
					t.Fatal(err)
				}
				if original {
					w.SetRandom(originalMode, 77)
				}
				return listen(w, ask)
			}
			mark := func(hit bool) string {
				if hit {
					return "1"
				}
				return "0"
			}
			// Each event asks 32 times; bad arguments between them take no number.
			asking := func(said *[]string, bad ...int32) func(RuleEvent) {
				return func(e RuleEvent) {
					line := ""
					for range 32 {
						for _, percent := range bad {
							if hit, ok := e.Chance(percent); hit || ok {
								t.Fatal("took the percent", percent)
							}
						}
						hit, ok := e.Chance(50)
						if !ok {
							t.Fatal("refused 50 percent")
						}
						line += mark(hit)
					}
					*said = append(*said, line)
				}
			}

			var said, wrong, later []string
			silent := fight(func(RuleEvent) {})
			worlds := []*World{fight(asking(&said)), fight(asking(&wrong, -1, 101, math.MinInt32, math.MaxInt32))}
			cmds, before := []Command{cbOrder(1, 2)}, 0
			for i := range 400 {
				if i == 100 {
					cold := mustUnmarshal(t, mustMarshal(t, worlds[0]))
					worlds, before = append(worlds, listen(cold, asking(&later))), len(said)
				}
				Step(silent, cmds)
				for n, w := range worlds {
					Step(w, cmds)
					if w.Hash() != silent.Hash() || w.RandomState() != silent.RandomState() {
						t.Fatal("asking changed the World", n, "original", original, "tick", w.Tick())
					}
					if w.scripted.chances != 0 || w.scripted.began != 0 {
						t.Fatal("a step left", w.scripted.chances, w.scripted.began)
					}
				}
				cmds = nil
			}
			if len(later) < 2 || !slices.Equal(later, said[before:]) {
				t.Fatal("a loaded World answers", later, "want", said[before:])
			}
			if !slices.Equal(wrong, said) {
				t.Fatal("a bad argument took a number")
			}
			for i, line := range said {
				if !strings.Contains(line, "0") || !strings.Contains(line, "1") || slices.Contains(said[:i], line) {
					t.Fatal("the calls repeat each other", said[:i+1])
				}
			}

			w := fight(func(RuleEvent) {})
			row := func(w *World) (line string) {
				for range 32 {
					hit, _ := w.chance(50)
					line += mark(hit)
				}
				return line
			}
			dropped := w.sourceMutationCopy(0)
			if first := row(&dropped); row(w) != first {
				t.Fatal("a dropped copy kept its numbers")
			}
			kept := w.sourceMutationCopy(0)
			first := row(&kept)
			w.publishHeld(kept)
			if row(w) == first {
				t.Fatal("a published copy gave its numbers back")
			}
			hits := 0
			for range 5000 {
				if hit, _ := w.chance(30); hit {
					hits++
				}
				if hit, _ := w.chance(0); hit {
					t.Fatal("0 percent came true")
				}
				if hit, _ := w.chance(100); !hit {
					t.Fatal("100 percent failed")
				}
			}
			if hits < 1300 || hits > 1700 {
				t.Fatal("30 percent of 5000 calls came true", hits, "times")
			}
		}
	})
}

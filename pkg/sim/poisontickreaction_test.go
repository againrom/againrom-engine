package sim

import "testing"

// A continuing Poison tick of a living caster runs no blow reaction: the
// victim neither notes the caster's cell nor turns hostile (AI-650,
// R2-ENGINE-2870).
func TestPoisonTickRunsNoBlowReaction(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, rule := distantSpellWorld(t)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		rule.ID = 8
		w.spells = []SpellRule{rule}
		w.attached = []ActiveEffect{{Target: 2, Caster: 1, HasCaster: true, Spell: 8}}
		w.awardPoisonTick(0, 1, 4)
		if w.attackNoticeAt(1).Cell != 0 || w.relations.Hostile(2, 1) {
			t.Fatalf("attack notice %+v, victim hostile %t", w.attackNoticeAt(1), w.relations.Hostile(2, 1))
		}
	})
}

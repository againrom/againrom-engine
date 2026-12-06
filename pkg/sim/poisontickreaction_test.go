package sim

import "testing"

// A continuing Poison tick of a living caster runs the blow reaction in the
// first game and none in the second (R2-ENGINE-2870): the victim neither
// notes the caster's cell nor turns hostile.
func TestPoisonTickBlowReactionByGame(t *testing.T) {
	for _, second := range []bool{false, true} {
		w, rule := distantSpellWorld(t)
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		rule.ID = 8
		w.spells = []SpellRule{rule}
		w.attached = []ActiveEffect{{Target: 2, Caster: 1, HasCaster: true, Spell: 8}}
		w.awardPoisonTick(0, 1, 4)
		noted := w.attackNoticeAt(1).Cell != 0
		if noted == second {
			t.Fatalf("second=%t: attack notice %t", second, noted)
		}
		if hostile := w.relations.Hostile(2, 1); hostile == second {
			t.Fatalf("second=%t: victim hostile %t", second, hostile)
		}
	}
}

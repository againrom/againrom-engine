package sim

import "testing"

func TestAHealLeavesHealthThatStandsAboveTheMaximum(t *testing.T) {
	t.Parallel()

	caster := spMage(1, 2, 2, 30, 50, 50, 1<<6)
	ally := spEnt(2, 3, 3)
	ally.HP, ally.MaxHP, ally.HealthRegenPeriod = 90, 50, 100
	w := hlAtWar(t, 3, []SpellRule{hlHeal()}, caster, ally)

	spRunCast(w, spCast(1, 2, 6))

	if got := spAt(t, w, 2).HP; got != 90 {
		t.Errorf("the ally holds %d health after a heal, want the 90 it held", got)
	}
	if got, want := spAt(t, w, 1).Mana, int32(40); got != want {
		t.Errorf("the caster holds %d mana, want %d: the cast is paid", got, want)
	}
}

package sim

import "testing"

// A dying body poison raises above 0 keeps its dying mark and halved defence
// through a saved world and a heal (UNIT-699), and loses the mark at the
// mission's end with nothing doubled (UNIT-709).
func TestARaisedDyingBodyKeepsItsMark(t *testing.T) {
	raised := cbEnt(1, 1, 1)
	raised.HP, raised.Decay, raised.Dwell, raised.Defence = -3, DecayFallen, 10, 2
	raised.Protection[1] = 200
	raised.Owner, raised.TypeID = SelfSlot, HumanTypeID
	w := cbWorld(t, 1, raised)

	w.attached = []ActiveEffect{{Target: 1, Spell: 8, Kind: EffectHealth, Mode: EffectContinuous, Magnitude: -20, Remaining: 8}}
	w.applyPoisonAttachment(0, 0)
	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var loaded World
	if err := loaded.UnmarshalBinary(form); err != nil {
		t.Fatal(err)
	}
	if e := cbAt(t, &loaded, 1); !e.Alive() || e.Decay != DecayFallen || e.Dwell != 10 || e.Defence != 2 {
		t.Fatalf("raised body: HP %d, stage %d, dwell %d, defence %d", e.HP, e.Decay, e.Dwell, e.Defence)
	}
	i := indexOfEntity(loaded.entities, 1)
	loaded.restoreAfterHealthGain(i, loaded.entities[i].HP)
	if e := cbAt(t, &loaded, 1); e.Decay != DecayFallen || e.Defence != 2 {
		t.Fatalf("healed raised body: stage %d, defence %d", e.Decay, e.Defence)
	}
	if err := loaded.NormalizeMissionSurvivors(SelfSlot); err != nil {
		t.Fatal(err)
	}
	if e := cbAt(t, &loaded, 1); e.Decay != DecayNone || e.Defence != 2 {
		t.Fatalf("after the mission: stage %d, defence %d", e.Decay, e.Defence)
	}
}

package sim

import "testing"

// A Human slowed below zero walks and turns at the floor, keeps the whole sum
// through a level's derive and a save, and ends at exactly its former speed.
func TestASlowBelowZeroKeepsTheWholeSum(t *testing.T) {
	victim := spEnt(2, 3, 2)
	victim.Humanoid, victim.Speed, victim.TokenSize = true, 10, 1
	victim.RotationSpeed = 10
	w := hlWorld(t, 0x1106, Relations{}, nil, effectMage(1, 2, 2, 0), victim)

	w.attachEffect(2, 1, SpellRule{ID: 28}, EffectSpeed, -14, 20, EffectDuration)
	slowed := spAt(t, w, 2)
	if slowed.Speed != -4 || slowed.SpeedModifier != -14 || slowed.SpeedWord() != 1 ||
		moverSpeed(slowed) != 1 || slowed.RotationSpeed != 1 || !rated(slowed) {
		t.Fatalf("slowed: speed %d modifier %d word %d turn %d", slowed.Speed, slowed.SpeedModifier, slowed.SpeedWord(), slowed.RotationSpeed)
	}
	data, err := w.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var loaded World
	if err := loaded.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if got := spAt(t, &loaded, 2); got.SpeedWord() != 1 || loaded.Hash() != w.Hash() {
		t.Fatalf("after LOAD: word %d", got.SpeedWord())
	}
	// A SAVE record carries the floored word; the values beside it restore the
	// whole sum, for a Unit as for a Human.
	for _, humanoid := range []bool{true, false} {
		live := slowed
		live.Humanoid = humanoid
		wire := int16(live.SpeedWord())
		record := live
		record.Speed, record.HumanMovement = int32(wire), HumanMovement{true, wire, int32(wire), live.Load, live.Capacity}
		if humanoid {
			record.ActorLoad = ActorLoad{Present: true, ContainerPresent: true, Source: SourceActor{Class: 2}}
			record.ActorLoad.Source.Modifier[4] = byte(live.SpeedModifierWord())
			record.ActorLoad.Source.Modifier[5] = byte(live.SpeedModifierWord() >> 8)
		}
		if err := record.restoreValues(live.Values()); err != nil || record.Speed != -4 {
			t.Fatalf("humanoid %v: restored speed %d, %v", humanoid, record.Speed, err)
		}
	}
	for i := 0; i < 40; i++ {
		Step(&loaded, nil)
	}
	if got := spAt(t, &loaded, 2); got.Speed != 10 || got.SpeedModifier != 0 || got.SpeedWord() != 10 || got.RotationSpeed != 10 {
		t.Fatalf("after the slow: speed %d modifier %d word %d turn %d", got.Speed, got.SpeedModifier, got.SpeedWord(), got.RotationSpeed)
	}
}

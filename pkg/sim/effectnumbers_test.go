package sim

import (
	"testing"
)

func TestEffectNumberTableKeepsItsPartialDomains(t *testing.T) {
	for _, r := range effectNumbers {
		if got := OriginalEffectKind(r.Kind); got != r.Number {
			t.Errorf("kind %d: number %d, want %d", r.Kind, got, r.Number)
		}
		if got := effectKindOfNumber(r.Number); got != r.Kind {
			t.Errorf("number %d: kind %d, want %d", r.Number, got, r.Kind)
		}
		item, isItem := itemStatEffectKind(r.Number)
		slot, isSlot := effectStatSlot(r.Kind)
		if isItem != r.Stat || isSlot != r.Stat || r.Stat && (item != r.Kind || slot != r.Slot) {
			t.Errorf("row %+v: item %d %v, slot %d %v", r, item, isItem, slot, isSlot)
		}
	}
	for _, number := range []uint8{0, 1, 7, 9, 10, 41, 255} {
		if effectKindOfNumber(number) != EffectNone {
			t.Errorf("number %d is not in the table", number)
		}
		if k, ok := itemStatEffectKind(number); ok || k != EffectNone {
			t.Errorf("item number %d is not a stat", number)
		}
	}
	if OriginalEffectKind(EffectNone) != 0 {
		t.Error("EffectNone has no number")
	}
	if s, _ := effectStatSlot(EffectBody); s != 0 {
		t.Error("Body is slot 0")
	}
	if s, _ := effectStatSlot(EffectMind); s != 2 || OriginalEffectKind(EffectMind) != 3 {
		t.Error("Mind is slot 2, number 3")
	}
}

func TestSpellArmOfIDKeepsTheWideId(t *testing.T) {
	table := []SpellRule{{ID: 7, Arm: 9}}
	if got := SpellArmOfID(table, 7); got != uint32(table[0].arm()) {
		t.Errorf("row arm %d", got)
	}
	if got := SpellArmOfID(table, 7+1<<16); got != 7+1<<16 {
		t.Errorf("an id past 16 bits answers %d", got)
	}
}

func TestEffectRearmMatchesLanding(t *testing.T) {
	e := rcEnt(1, 1, 1, 1, 2, 3, 4, 5, 6, 7, false, 3)
	e.Humanoid, e.Spirit, e.MaxMana = true, 20, 40
	e.HealthRegeneration, e.ManaRegeneration = 3, 5
	d := DerivedBlock{MaxHP: e.MaxHP, MaxMana: e.MaxMana, Speed: e.Speed, Spirit: e.Spirit,
		HealthRegeneration: e.HealthRegeneration, ManaRegeneration: e.ManaRegeneration,
		Combat: CombatBlock{Absorption: e.Absorption}}
	for i, r := range effectNumbers {
		want, _, moves := effectLanding(e, r.Kind, 2)
		rearm := moves && !r.Stat && r.Kind != EffectHealth
		if r.Kind != EffectKind(i+1) || rearm != (r.Rearm != noRearm) || rearm != (r.Native != noModifier) ||
			r.Fold != (r.Native == addWord) || r.Fold != r.Kind.FoldsIntoModifier() {
			t.Fatalf("inconsistent effect row %d: %+v", i, r)
		}
		if !rearm {
			continue
		}
		w := rcWorld(t, e)
		w.attached = []ActiveEffect{{Target: e.ID, Kind: r.Kind, Mode: EffectDuration, Magnitude: 2}}
		if !w.SetDerived(e.ID, d) {
			t.Fatalf("rearm refused for %+v", r)
		}
		got := rcAt(t, w, e.ID)
		if got.Speed != want.Speed || got.ScanRange != want.ScanRange || got.Absorption != want.Absorption ||
			got.HealthRegeneration != want.HealthRegeneration || got.ManaRegeneration != want.ManaRegeneration || got.Protection != want.Protection {
			t.Errorf("rearm disagrees with landing for %+v", r)
		}
		got.NativeBasis = NativeActorBasis{ModifierPresent: true, ModifierKnown: ^uint64(0)}
		value := 2 * r.Scale
		if r.Native == storeWord {
			value = want.ManaRegeneration
			if want.HealthRegeneration != e.HealthRegeneration {
				value = want.HealthRegeneration
			}
		}
		nativeModifierEffectDelta(&got, r.Kind, 2)
		if r.Scale <= 0 || got.NativeBasis.Modifier != (NativeActorBasis{}).WithModifierWord(r.Offset, value).Modifier {
			t.Errorf("native word mismatch for %+v", r)
		}
	}
}

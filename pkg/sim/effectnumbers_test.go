package sim

import "testing"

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

func TestSavedClassTagsRoundTrip(t *testing.T) {
	for _, table := range [][]savedClassTag{savedEffectClassTags, savedSpellClassTags} {
		for _, c := range table {
			tag, ok := savedClassTagOf(table, c.Name)
			name, back := savedClassOfTag(table, c.Tag)
			if !ok || tag != c.Tag || !back || name != c.Name {
				t.Errorf("class %q tag %d does not round trip", c.Name, c.Tag)
			}
		}
		if _, ok := savedClassOfTag(table, byte(len(table))); ok {
			t.Error("a tag past the table names a class")
		}
	}
	if _, ok := savedClassTagOf(savedEffectClassTags, savedClassArea); ok {
		t.Error("a spell node class is not a payload class")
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

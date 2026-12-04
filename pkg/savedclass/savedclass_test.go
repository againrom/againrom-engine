package savedclass

import "testing"

func TestTagsRoundTripAndKeepWrittenBytes(t *testing.T) {
	want := []struct {
		f    Family
		name string
		tag  byte
	}{
		{FamilyEffect, "Effect", 0},
		{FamilyEffect, "Effect_DirectDamage", 1},
		{FamilySpell, "SpellEffect", 0},
		{FamilySpell, "PointEffect", 1},
		{FamilySpell, "AreaEffect", 2},
		{FamilySpell, "SpellTransport", 3},
	}
	for _, w := range want {
		tag, ok := TagOf(w.f, w.name)
		name, back := OfTag(w.f, w.tag)
		if !ok || tag != w.tag || !back || name != w.name {
			t.Errorf("class %q tag %d does not round trip", w.name, w.tag)
		}
	}
	for _, f := range []Family{FamilyEffect, FamilySpell} {
		if _, ok := OfTag(f, 4); ok {
			t.Error("a tag past the table names a class")
		}
	}
	if IsEffect(AreaEffectName) || IsSpellNode(DirectDamageName) || !IsEffect(EffectName) || !IsSpellNode(SpellTransportName) {
		t.Error("family predicates disagree with the table")
	}
}

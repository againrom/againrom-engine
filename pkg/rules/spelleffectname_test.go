package rules

import "testing"

func TestSpellEffectWords(t *testing.T) {
	if v, ok := SpellEffectKinds.InstallValue("absorbtion"); !ok || v != 4 {
		t.Fatalf("install absorbtion = %d, %v", v, ok)
	}
	if _, ok := SpellEffectKinds.InstallValue("absorption"); ok {
		t.Fatal("install text spells absorbtion")
	}
	if v, ok := SpellEffectKinds.Value("absorption"); !ok || v != 4 {
		t.Fatalf("mod absorption = %d, %v", v, ok)
	}
	if v, ok := SpellEffectModes.InstallValue("single"); !ok || v != 8 {
		t.Fatalf("install single = %d, %v", v, ok)
	}
	if n, ok := SpellEffectModes.NameOf(8); !ok || n != "singleuse" {
		t.Fatalf("mode 8 = %q, %v", n, ok)
	}
	if _, ok := SpellEffectModes.NameOf(3); ok {
		t.Fatal("mixed mode names no row")
	}
}

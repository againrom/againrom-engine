package rules

import "slices"

// SpellEffectWord is one spelling row of a spell effect kind or mode: the name
// mods use, the spellings the installed Spells text uses, and the value both
// map to at the data and simulation seam.
type SpellEffectWord struct {
	Name    string
	Install []string
	Value   uint8
}

// SpellEffectWords is an ordered table of spell effect words. Its order is the
// order a mod editor offers them.
type SpellEffectWords []SpellEffectWord

// SpellEffectKinds names the effect kinds. Value 0 is "none", which the
// installed text spells the same way and which means no effect.
var SpellEffectKinds = SpellEffectWords{
	{"none", []string{"none"}, 0},
	{"health", []string{"health"}, 1},
	{"speed", []string{"speed"}, 2},
	{"scanrange", []string{"scanrange"}, 3},
	{"absorption", []string{"absorbtion"}, 4},
	{"protectionfire", []string{"protectionfire"}, 5},
	{"protectionwater", []string{"protectionwater"}, 6},
	{"protectionair", []string{"protectionair"}, 7},
	{"protectionearth", []string{"protectionearth"}, 8},
}

// SpellEffectModes names the effect duration modes; each value is the decoded
// mode bit.
var SpellEffectModes = SpellEffectWords{
	{"duration", []string{"duration"}, 1},
	{"continuous", []string{"continuous"}, 2},
	{"charges", []string{"charges"}, 4},
	{"singleuse", []string{"singleuse", "single"}, 8},
}

// Names are the mod spellings in table order.
func (w SpellEffectWords) Names() []string {
	out := make([]string, len(w))
	for i, r := range w {
		out[i] = r.Name
	}
	return out
}

// Value is the value a mod spelling names, 0 and false for an unknown name.
func (w SpellEffectWords) Value(name string) (uint8, bool) {
	for _, r := range w {
		if r.Name == name {
			return r.Value, true
		}
	}
	return 0, false
}

// InstallValue is the value an installed spelling names, 0 and false for an
// unknown one.
func (w SpellEffectWords) InstallValue(name string) (uint8, bool) {
	for _, r := range w {
		if slices.Contains(r.Install, name) {
			return r.Value, true
		}
	}
	return 0, false
}

// NameOf is the mod spelling of value, and false when no row has it.
func (w SpellEffectWords) NameOf(value uint8) (string, bool) {
	for _, r := range w {
		if r.Value == value {
			return r.Name, true
		}
	}
	return "", false
}

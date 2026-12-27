// Package savedclass is the one table of the saved effect class names. The
// names are written bytes: a class name spelt anywhere else compiles and, when
// misspelt, silently drops a node from LOAD or SAVE. Every reader and writer of
// these classes takes its name, family and wire tag from here. The package is a
// leaf and imports nothing, so pkg/sim, pkg/game and pkg/formats/sav share it.
package savedclass

type Index = uint32

// Class names, as the archive writes them.
const (
	EffectName         = "Effect"
	DirectDamageName   = "Effect_DirectDamage"
	SpellEffectName    = "SpellEffect"
	PointEffectName    = "PointEffect"
	AreaEffectName     = "AreaEffect"
	SpellTransportName = "SpellTransport"
)

// Family groups the classes that share one tag byte space.
type Family uint8

const (
	// FamilyEffect is the payload effect: Effect and its direct-damage subclass.
	FamilyEffect Family = iota + 1
	// FamilySpell is the SpellEffect node and its three subclasses.
	FamilySpell
)

type entry struct {
	name   string
	family Family
	tag    byte
}

// entries is the table: one row per class.
var entries = [...]entry{
	{EffectName, FamilyEffect, 0},
	{DirectDamageName, FamilyEffect, 1},
	{SpellEffectName, FamilySpell, 0},
	{PointEffectName, FamilySpell, 1},
	{AreaEffectName, FamilySpell, 2},
	{SpellTransportName, FamilySpell, 3},
}

// TagOf returns the wire tag of a class name within a family.
func TagOf(f Family, name string) (byte, bool) {
	for _, e := range entries {
		if e.family == f && e.name == name {
			return e.tag, true
		}
	}
	return 0, false
}

// OfTag returns the class name a wire tag names within a family.
func OfTag(f Family, tag byte) (string, bool) {
	for _, e := range entries {
		if e.family == f && e.tag == tag {
			return e.name, true
		}
	}
	return "", false
}

// IsFamily reports whether name is a class of the family.
func IsFamily(f Family, name string) bool {
	_, ok := TagOf(f, name)
	return ok
}

// IsEffect reports Effect or its direct-damage subclass.
func IsEffect(name string) bool { return IsFamily(FamilyEffect, name) }

// IsSpellNode reports SpellEffect or one of its three subclasses.
func IsSpellNode(name string) bool { return IsFamily(FamilySpell, name) }

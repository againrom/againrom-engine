package sim

import (
	"reflect"
	"testing"
)

// In both games the selector keeps a side target only while 256 x edge
// distance + turn is within 256 x the range byte read from the caster
// (R2-ENGINE-1766, DIV-7045).
func TestPrismaticSideTargetsStayWithinTheRangeBound(t *testing.T) {
	for _, second := range []bool{false, true} {
		rule := prismaticTestRule
		rule.MaxRange = 3
		w := prismaticWorld(t, 100, // cap 7
			prismaticFoeAt(2, 12, 1),
			prismaticFoeAt(3, 3, 1), // edge 2, ahead of the primary
			prismaticFoeAt(4, 1, 8), // edge 7
			prismaticFoeAt(5, 1, 4), // edge 3, turned away from the primary
		)
		if second {
			w.game = newGameProfile(ScriptROM2)
		}
		victims := func() []EntityID {
			var out []EntityID
			for _, i := range w.prismaticVictims(0, 1, rule, 100) {
				out = append(out, w.entities[i].ID)
			}
			return out
		}
		check := func(name string, want ...EntityID) {
			if got := victims(); !reflect.DeepEqual(got, want) {
				t.Errorf("second %v, %s: victims %v, want %v", second, name, got, want)
			}
		}
		check("the primary and the foe inside the bound", 2, 3, 5)
		w.entities[0].Skill[1] = 256
		check("book count at 256", 2, 3, 5, 4)
		rule.itemCast = true
		check("scroll count with caster range", 2, 3, 5, 4)
		w.entities[0].Skill[1] = 0
		check("scroll that does not extend its reach", 2, 3)
	}
}

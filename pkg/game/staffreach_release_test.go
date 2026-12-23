package game

import (
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/sim"
)

// TestReleaseAStaffedMageCastsFromItsWeaponReach: the ogres2 mage's Staff has
// reach 5, Fire Arrow range 7. Ordered onto the Ogre from farther, the mage
// casts in reach and short of touching (MAGIC-409), by the gate's edge
// distance with fine positions (AI-813), not the blow's.
func TestReleaseAStaffedMageCastsFromItsWeaponReach(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f, w := healerOrderSetup(t, false)
	mage, _ := w.Entity(healerMage)
	ogre, _ := w.Entity(healerOgre)
	if mage.Reach != 5 {
		t.Fatalf("the mage's reach is %d, want the Staff's 5", mage.Reach)
	}
	edge := func(a, b sim.Entity) int {
		centre := func(e sim.Entity) (int, int, int) {
			x, y, _ := w.ProjectilePoint(e.ID)
			side := max(int(e.TokenSize), 1)
			return int(x) + (side-1)*128, int(y) + (side-1)*128, side
		}
		ax, ay, as := centre(a)
		bx, by, bs := centre(b)
		return 1 + max(max(ax-bx, bx-ax, ay-by, by-ay)-(as+bs)*128, 0)/256
	}
	if edge(mage, ogre) <= int(mage.Reach) {
		t.Fatal("fixture: the mage starts within its reach of the Ogre")
	}
	f.live.strike(uint32(healerMage), uint32(healerOgre))
	for range 4000 {
		f.live.tick()
		mage, _ = w.Entity(healerMage)
		ogre, _ = w.Entity(healerOgre)
		if mage.AttackPhase != sim.AttackCasting {
			continue
		}
		if edge(mage, ogre) > int(mage.Reach) {
			t.Fatalf("the mage began its cast at (%d,%d) outside its weapon reach of the Ogre at (%d,%d)", mage.X, mage.Y, ogre.X, ogre.Y)
		}
		if edge(mage, ogre) == 1 {
			t.Fatalf("the mage walked up to touch the Ogre at (%d,%d) before casting", ogre.X, ogre.Y)
		}
		t.Logf("cast begins with the mage at (%d,%d), the Ogre at (%d,%d)", mage.X, mage.Y, ogre.X, ogre.Y)
		return
	}
	t.Fatal("the mage never began a cast")
}

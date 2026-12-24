package game

import (
	"testing"

	"againrom/pkg/sim"
)

// One player's program has counted shots on a map of his own before the two
// meet: both worlds of the network map start alike and stay so.
func TestANetworkMapStartsAlikeAfterOnePlayersShots(t *testing.T) {
	c, made := visitCases()[0], 0
	front := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := front(t)
		if made++; made == 2 {
			f.projectiles.retained = 47
		}
		return f
	}
	s := newRulesSession(t, c, [2]string{})
	if !s.f[1].live.files().projectileCounter {
		t.Fatal("the fixture's game keeps no counter")
	}
	s.turns(t, 2*LockstepHashInterval)
	for i, f := range s.f {
		if n := f.live.world.SavedProjectiles().FreeIndex; n != 0 {
			t.Fatalf("engine %d counts its shots from %d", i, n)
		}
		if l := f.live.lockstep; l.end != SessionPlaying {
			t.Fatalf("engine %d's session ended %d", i, l.end)
		}
	}
}

// A weapon a hero wears on the page of a map's Shop gives him its figure on
// both machines in the same turn.
func TestAWeaponWornInAMapShopGivesOneFigureOnBothMachines(t *testing.T) {
	for _, c := range visitCases() {
		t.Run(c.name, func(t *testing.T) {
			front := c.front
			c.front = func(t *testing.T) *FrontEnd {
				f := front(t)
				f.Archives.Containers.Overlay(HeroPictureAddress, func() ([]byte, error) { return equipClassBodyList(), nil })
				return f
			}
			s := newRulesSession(t, c, [2]string{})
			s.turns(t, 1)
			buyer := s.f[1].live
			hero := netPlayHero(t, buyer, buyer.localSlot)
			for _, row := range []int{equipRowSword2H, equipRowSword} {
				was := netPlayHero(t, buyer, buyer.localSlot).Class
				weapon := sim.ItemInstance{Code: appearanceCode(row), Kind: 2, Price: 40, WeightPresent: true}
				if !buyer.wearCarried(hero.ID, []sim.ItemStack{sim.StackItem(weapon, 1)}, []sim.WearStep{{Item: weapon, Slot: 1}}, nil, nil) {
					t.Fatal("the page's weapon was refused")
				}
				s.turns(t, 2*LockstepCommandDelay)
				if worn, _ := s.f[0].live.world.Equipped(hero.ID); worn[0] != weapon.Code {
					t.Fatalf("the hero wears %x, want %x", worn[0], weapon.Code)
				}
				for i, f := range s.f {
					if e := returnHeroEntity(t, f, hero.ID); e.Class == was {
						t.Fatalf("engine %d keeps the figure %d", i, was)
					}
				}
			}
		})
	}
}

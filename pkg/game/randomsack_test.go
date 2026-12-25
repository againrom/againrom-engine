package game

import (
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/random"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// TestFirstGameRandomSackItem: an item of a random sack is a weapon, armour, a
// shield or a potion of the first rows at 40, 25, 15 and 20 of a hundred, costs
// 10 to 500 and is never a staff; no other roll of the first game gives an item
// (ITEM-423, MAGIC-285).
func TestFirstGameRandomSackItem(t *testing.T) {
	table := fixtureItemTable(4, 3, 4)
	weapons := table.Weapons.(*fixtureCollection)
	staff := append([]int32(nil), weapons.params[1]...)
	staff[15] = 2
	weapons.params[2], weapons.raw[2] = staff, mask(0)
	potions := map[int][]int32{}
	for row := 1; row <= 18; row++ {
		potions[row] = []int32{100}
	}
	table.MagicItems = deathDrawRows{n: 19, p: potions}
	draw := firstRandomItems(table)
	g := random.MSVC{State: 1}
	rnd := func() int { return int(g.Rand()) }
	if got := draw(sim.DeathItemRoll{Min: 10, Max: 500, Mask: ^uint32(0)}, rnd); len(got) != 0 {
		t.Fatalf("a roll that is no sack gave %+v", got)
	}
	const draws = 4000
	var count [4]int
	for range draws {
		got := draw(sim.DeathItemRoll{Max: 500, Sack: true}, rnd)
		if len(got) != 1 || got[0].Price < 0 || got[0].Price > 500 {
			t.Fatalf("a random sack item is %+v", got)
		}
		code := data.ItemCode(got[0].Code)
		switch row := int(uint8(code)); {
		case code>>8 == 0x0e:
			if row < 1 || row > shopstock.SackMagicRows {
				t.Fatalf("a random sack holds MagicItems row %d", row)
			}
			count[shopstock.SackMagic]++
		case code.Class() == 1:
			if row != 1 {
				t.Fatalf("a random sack holds weapon row %d", row)
			}
			count[shopstock.SackWeapon]++
		case code.Class() == 2:
			count[shopstock.SackShield]++
		default:
			if row < firstSackArmour {
				t.Fatalf("a random sack holds armour row %d", row)
			}
			count[shopstock.SackArmour]++
		}
	}
	for class, want := range [4]int{40, 25, 15, 20} {
		if got := count[class] * 100 / draws; got < want-4 || got > want+4 {
			t.Errorf("class %d is %d of a hundred items, want about %d", class, got, want)
		}
	}
}

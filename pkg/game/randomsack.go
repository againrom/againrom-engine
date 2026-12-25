package game

import (
	"math"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// firstRandomItems is the first game's draw of random items over t's tables: a
// random sack alone takes one (ITEM-423, MAGIC-285).
func firstRandomItems(t *mapload.Table) sim.DeathItemDraw {
	return func(roll sim.DeathItemRoll, rnd func() int) []sim.ItemInstance {
		if !roll.Sack || t == nil {
			return nil
		}
		item, ok := shopstock.SackItem(roll.Min, roll.Max, rnd, func(class shopstock.SackClass) func() (sim.ItemInstance, int32) {
			return firstSackPick(t, class, func(n int) int { return rnd() * n >> 15 })
		})
		if !ok || item.Empty() {
			return nil
		}
		return []sim.ItemInstance{item}
	}
}

// firstSackArmour is the first armour row a random sack draws; the ring and
// the amulet stand before it (ITEM-468).
const firstSackArmour = 3

// firstSackPick draws one item of a class: a potion of the first MagicItems
// rows, or a piece of equipment without the staffs, the ring and the amulet.
func firstSackPick(t *mapload.Table, class shopstock.SackClass, intn func(int) int) func() (sim.ItemInstance, int32) {
	made := func(code data.ItemCode) (sim.ItemInstance, int32) {
		item := mapload.MakeItem(code, t)
		return item, item.Price
	}
	if class == shopstock.SackMagic {
		if t.MagicItems == nil {
			return nil
		}
		rows := min(shopstock.SackMagicRows, t.MagicItems.Len()-1)
		if rows <= 0 {
			return nil
		}
		return func() (sim.ItemInstance, int32) { return made(data.ItemCode(0x0e01 + intn(rows))) }
	}
	from := map[shopstock.SackClass]struct {
		rows  data.Collection
		class data.ShopClass
	}{
		shopstock.SackWeapon: {t.Weapons, data.WeaponShopClass},
		shopstock.SackArmour: {t.Armors, data.ArmorShopClass},
		shopstock.SackShield: {t.Shields, data.ShieldShopClass},
	}[class]
	pool := slices.DeleteFunc(data.ShopPool(maskTable(from.rows), from.class, t.Shapes, t.Materials, math.MaxInt32),
		func(c data.ShopCandidate) bool {
			return c.ForcedCast || class == shopstock.SackArmour && c.Row < firstSackArmour
		})
	if len(pool) == 0 {
		return nil
	}
	return func() (sim.ItemInstance, int32) { return made(sackPiece(pool, intn)) }
}

// sackPiece draws a row of pool, then a shape of the row, then a material of
// both, each evenly (ITEM-224).
func sackPiece(pool []data.ShopCandidate, intn func(int) int) data.ItemCode {
	for _, key := range []func(data.ShopCandidate) int{
		func(c data.ShopCandidate) int { return c.Row },
		func(c data.ShopCandidate) int { return c.Shape },
		func(c data.ShopCandidate) int { return c.Material },
	} {
		var keys []int
		for _, c := range pool {
			if k := key(c); !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
		at := keys[intn(len(keys))]
		pool = slices.DeleteFunc(slices.Clone(pool), func(c data.ShopCandidate) bool { return key(c) != at })
	}
	return pool[0].Code
}

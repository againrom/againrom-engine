package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// SHOP-GEN-005 supplies names, not a numeric row range. Resolve each against
// the installed collection so a reordered custom table keeps its identity.
var shopPotionNames = [...]string{
	"Potion Health Regeneration", "Potion Medium Healing", "Potion Big Healing",
	"Potion Mana Regeneration", "Potion Medium Mana", "Potion Big Mana",
}

// shopItemStack is the stack-table row a picked item of the books shelf is
// drawn at: a scroll's, or none, when its quantity is the one unit it was
// built with. The first game stocks no other stacking row.
func shopItemStack(i ShopItem) (shopstock.StackKind, bool) {
	if _, _, ok := sim.ScrollSpell(i.Instance()); ok {
		return shopstock.ScrollStack, true
	}
	return 0, false
}

// SHOP-CONSUME-073: the random value is spell power, not stack quantity.
// Base price admission precedes scaling; the scaled price is not re-filtered.
func shopScrollPool(t *mapload.Table, ceiling int32, r shopDrawSource) []ShopItem {
	if t == nil || t.Spells == nil || t.MagicItems == nil || r == nil || ceiling <= 0 {
		return nil
	}
	var out []ShopItem
	profile := mapload.SpellGameProfileOf(t)
	for spell := 1; spell < t.Spells.Len(); spell++ {
		if !profile.ShopScroll(spell) {
			continue
		}
		params := t.Spells.EntryParams(spell)
		if len(params) <= 20 || params[20] <= 0 || params[20] > ceiling || params[2] <= 0 || params[2] >= 6 {
			continue
		}
		code := uint16(shopSchoolTemplateCode(t, "Scroll", params[2]))
		if code == 0 {
			continue
		}
		limit := min(int64(100), 10*(int64(ceiling)/int64(params[20])))
		power, ok := shopDrawInclusive(r, 1, int(limit))
		if !ok {
			continue
		}
		price := int64(params[20]) * (int64(power)/10 + 1)
		if price > 1<<31-1 {
			continue
		}
		item := sim.ItemInstance{Code: code, Kind: 4, Price: int32(price), Effects: []sim.ItemEffect{{Kind: 41, Operand: shopstock.PackOperand(uint16(spell), uint16(power))}}}
		out = append(out, shopItemFromInstance(item, 1))
	}
	return out
}

// shopBookSpellAdmitted reads the game's catalog profile under its mods
// (SHOP-CONSUME-073).
func shopBookSpellAdmitted(p rules.SpellGameProfile, id int) bool {
	return p.ShopBook(id)
}

func shopPotionStock(t *mapload.Table, r shopDrawSource) []ShopItem {
	if t == nil || t.MagicItems == nil || r == nil {
		return nil
	}
	var out []ShopItem
	for _, name := range shopPotionNames {
		// Packed class-14 codes have one byte for the definition index.
		for row := 1; row < t.MagicItems.Len() && row <= 255; row++ {
			if t.MagicItems.EntryName(row) != name {
				continue
			}
			item := mapload.ItemInstanceFromCode(uint16(0x0e00|row), t)
			if len(item.Effects) != 0 && item.Price >= 0 {
				out = append(out, shopItemFromInstance(item, shopstock.PotionStack.Draw(r, 0)))
			}
			break
		}
	}
	return out
}

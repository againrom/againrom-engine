package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

func (*scriptWords) EffectKind(word string) uint8 {
	return effectKind(word)
}

func (s *scriptWords) Enchant(item sim.ItemInstance, wish rules.Enchantment) (made sim.ItemInstance, choices []rules.EnchantChoice) {
	t, code := s.table, CodeOf(item)
	if t == nil || t.Magic == nil || !code.Family().Equipment() {
		return
	}
	fresh := NewItemCapacity(code, t)
	effects, face := code.SplitThingMark(item.Effects)
	if face == 0 {
		face = ItemFace(t, item)
	}
	shop := shopstock.Enchant{Effects: t.Magic}
	item.Effects = effects
	made, choices = item.Enchant(wish, fresh, shop, s.offered(shop, code))
	if !made.Empty() {
		if face != code {
			made = markThing(made, face)
		}
		made.Price = RepriceItemInstance(made, t)
	}
	return
}

func (s *scriptWords) offered(shop shopstock.Enchant, code data.ItemCode) [256]bool {
	if held, ok := s.offers.Load(code); ok {
		return held.([256]bool)
	}
	t := s.table
	suit, _ := data.SuitabilityFromCode(code, t.Weapons, t.Shields, t.Armors)
	offers := shop.Offers(suit.Fighter, code.Class())
	s.offers.Store(code, offers)
	return offers
}

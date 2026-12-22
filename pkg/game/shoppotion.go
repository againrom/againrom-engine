package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// shopDrinkPotion applies the attribute effect of a potion the caller has just
// consumed: the member gains as the mission would give him (DIV-1691). Other
// potions change nothing.
func (t *shopController) shopDrinkPotion(item sim.ItemInstance) {
	attribute, dose := false, t.row.described(item)
	for _, e := range dose.Effects {
		attribute = attribute || e.Kind >= 2 && e.Kind <= 5
	}
	p := t.shopPartyMember(t.shopMemberIndex())
	if !attribute || p == nil {
		return
	}
	if next, err := mapload.TownPotionMember(*p, dose, t.in.Table); err == nil {
		*p = next
		if t.row.drunk != nil {
			*t.row.drunk = append(*t.row.drunk, item)
		}
	}
}

// shopPotionUser refuses a scroll. A usable potion is consumed by the caller;
// only an attribute potion changes the member (DIV-1691). A bag unit is read
// in its mission form, which knows a potion from a scroll.
func (t *shopController) shopPotionUser(item sim.ItemInstance) (*mapload.PartyMember, ui.TownAction, bool) {
	item = t.row.described(item)
	if item.Kind == 4 {
		return nil, ui.TownAction{}, true
	}
	if item.Kind != 3 {
		return nil, ui.TownAction{}, false
	}
	p := t.shopPartyMember(t.shopMemberIndex())
	if p == nil || !sim.UsablePotion(item) {
		return nil, ui.TownAction{}, true
	}
	return p, ui.TownAction{}, true
}

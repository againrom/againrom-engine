package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func (t *shopController) shopDrinkPotion(item sim.ItemInstance) error {
	dose := t.row.described(item)
	if t.row.drunk != nil {
		for _, e := range dose.Effects {
			if sim.WornEffectOf(e.Kind).Field == sim.WornStat {
				*t.row.drunk = append(*t.row.drunk, item)
				break
			}
		}
		return nil
	}
	p := t.shopPartyMember(t.shopMemberIndex())
	if p == nil {
		return shopRefusal("he cannot drink that")
	}
	next, err := mapload.TownPotionMember(*p, dose, t.in.Table)
	if err != nil {
		return err
	}
	*p = next
	return nil
}

func (t *shopController) shopPotionUser(item sim.ItemInstance) (*mapload.PartyMember, ui.TownAction, bool) {
	item = t.row.described(item)
	if item.Kind != 3 && item.Kind != 4 {
		return nil, ui.TownAction{}, false
	}
	p := t.shopPartyMember(t.shopMemberIndex())
	scroll := t.row.useScroll && t.row.drunk == nil && sim.UsableScroll(item)
	if p == nil || !sim.UsablePotion(item) && !scroll {
		return nil, ui.TownAction{}, true
	}
	return p, ui.TownAction{}, true
}

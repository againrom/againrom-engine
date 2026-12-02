package game

import (
	"slices"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func (t *shopController) shopMoveWithinPack(source, target int, whole bool) ui.TownAction {
	stacks := t.shopPackStacks()
	if source == target || source < 0 || target < 0 || source >= len(stacks) || target >= len(stacks) {
		return ui.TownAction{}
	}
	if !t.row.cityGraph {
		t.shopMoveShown(source, target, whole)
		return ui.TownAction{}
	}
	return t.withCityShopMutation(func(n *shopController) (ui.TownAction, error) {
		return ui.TownAction{}, n.cityShopMovePack(source, target, whole)
	})
}

// shopMoveShown moves within the units the shop shows, for goods the town's
// item graph does not hold: the campaign's bag, or a companion's shown units.
func (t *shopController) shopMoveShown(source, target int, whole bool) {
	plan, ok := sim.PlanPackDrag(t.shopPackStacks(), source, target, whole, func(v sim.ItemInstance) sim.ItemInstance { return v })
	if !ok {
		return
	}
	units := t.shopPackUnits()
	if plan.Merge {
		units[source] = units[source][plan.Count:]
		for range plan.Count {
			units[plan.Target] = append(units[plan.Target], plan.Form.Clone())
		}
	} else {
		units = sim.MovePackElement(units, source, plan.Target)
	}
	t.setShopPackItemInstances(slices.Concat(units...))
}

func (t *shopController) cityShopMovePack(source, target int, whole bool) error {
	if _, _, err := t.cityShopPackSelection(source); err != nil {
		return err
	}
	memberIndex := t.shopMemberIndex()
	member := t.sess.Carried[memberIndex]
	stacks := slices.Clone(cityMemberStacks(member, t.in.Table))
	root, err := cityMutationParty(t.sess.Town.cityObjects, member.ID)
	if err != nil {
		return err
	}
	pack := slices.Clone(stacks)
	for k := range pack {
		pack[k].ObjectID = root.Pack[k]
	}
	plan, ok := sim.PlanPackDrag(pack, source, target, whole, func(v sim.ItemInstance) sim.ItemInstance {
		return cityConstructItem(v, t.in.Table)
	})
	if !ok {
		return shopRefusal("pack move refused")
	}
	target = plan.Target
	if !plan.Merge {
		root.Pack = sim.MovePackElement(root.Pack, source, target)
		return t.sess.partyItems(t.in.Table).writeShopStacks(memberIndex, sim.MovePackElement(stacks, source, target), true)
	}
	all := plan.Count == pack[source].Count
	item, err := t.cityShopTakePack(source, all, false)
	if err != nil {
		return err
	}
	if all && source < target {
		target--
	}
	to, held, err := t.cityShopPackSelection(target)
	if err != nil {
		return err
	}
	destination := shopItemFromInstance(held.Instance(), int32(held.Count))
	destination.CityID = to.ID
	if _, err := t.cityShopMerge(destination, item); err != nil {
		return err
	}
	return t.sess.partyItems(t.in.Table).writeShopStacks(memberIndex, cityMemberStacks(t.sess.Carried[memberIndex], t.in.Table), true)
}

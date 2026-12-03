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
	_, _ = sim.ExecutePackDrag(t.shopPackStacks(), source, target, whole, func(v sim.ItemInstance) sim.ItemInstance { return v }, shownPackStore{t})
}

// shownPackStore is the store of the shown units.
type shownPackStore struct{ t *shopController }

func (s shownPackStore) Reorder(source, target int) error {
	units := sim.MovePackElement(s.t.shopPackUnits(), source, target)
	s.t.setShopPackItemInstances(slices.Concat(units...))
	return nil
}

func (s shownPackStore) Merge(source int, plan sim.PackDragPlan) error {
	units := s.t.shopPackUnits()
	units[source] = units[source][plan.Count:]
	for range plan.Count {
		units[plan.Target] = append(units[plan.Target], plan.Form.Clone())
	}
	s.t.setShopPackItemInstances(slices.Concat(units...))
	return nil
}

// cityPackStore is the store of the town's item graph: the party root's
// object ids stay in the graph, the stacks are written back to the party.
type cityPackStore struct {
	t           *shopController
	memberIndex int
	stacks      []sim.ItemStack
	root        *cityPartyObjectRoots
}

func (s *cityPackStore) Reorder(source, target int) error {
	s.root.Pack = sim.MovePackElement(s.root.Pack, source, target)
	return s.t.sess.partyItems(s.t.in.Table).writeShopStacks(s.memberIndex, sim.MovePackElement(s.stacks, source, target), true)
}

func (s *cityPackStore) Merge(source int, plan sim.PackDragPlan) error {
	t, target := s.t, plan.Target
	all := plan.Count == s.stacks[source].Count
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
	return t.sess.partyItems(t.in.Table).writeShopStacks(s.memberIndex, cityMemberStacks(t.sess.Carried[s.memberIndex], t.in.Table), true)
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
	store := &cityPackStore{t: t, memberIndex: memberIndex, stacks: stacks, root: root}
	planned, err := sim.ExecutePackDrag(pack, source, target, whole, func(v sim.ItemInstance) sim.ItemInstance {
		return cityConstructItem(v, t.in.Table)
	}, store)
	if !planned {
		return shopRefusal("pack move refused")
	}
	return err
}

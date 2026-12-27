package game

import (
	"errors"
	"fmt"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type cityShopSelection struct {
	Location cityItemLocation
	ID       sim.SavedObjectID
	NativeID sim.SavedObjectID
	Count    uint32
}

// cityGoods is the holder of a town's own objects. The town of a new campaign
// holds none until its first deal, which mints them as its SAVE would.
type cityGoods struct{ *shopController }

func cityDealGoods(t *shopController) dealGoods { return cityGoods{t} }

func (g cityGoods) act(action shopAct) ui.TownAction { return g.withCityShopMutation(action) }

func (g cityGoods) stacks() []sim.ItemStack {
	if member := g.shopPartyMember(g.shopMemberIndex()); member != nil {
		return cityMemberStacks(*member, g.in.Table)
	}
	return nil
}

func (g cityGoods) bind(item ShopItem) (ShopItem, error) { return g.cityShopBind(item) }

func (g cityGoods) split(item ShopItem, n int32) (taken, rest ShopItem, err error) {
	taken, err = g.cityShopSplitQuantity(item, cityItemLocation{}, n)
	rest = item
	rest.Count -= n
	_, rest.Owners = takeShopOwners(item.Owners, n)
	return taken, rest, err
}

func (g cityGoods) merge(held, item ShopItem) (ShopItem, error) { return g.cityShopMerge(held, item) }

func (g cityGoods) reprice(item ShopItem, price int32) (ShopItem, error) {
	item.Price = price
	return item, g.cityShopSetNode(item.CityID, item.Instance(), uint32(item.Count), false)
}

func (g cityGoods) putShelf(shelf ShopShelf, item ShopItem) error {
	return g.cityShopReturnToShelf(shelf, item)
}

func (g cityGoods) takePack(i int, whole, refresh bool) (ShopItem, error) {
	return g.cityShopTakePack(i, whole, refresh)
}

func (g cityGoods) putPack(item ShopItem, refresh bool) error {
	return g.cityShopPutPack(item, refresh)
}

func (g cityGoods) movePack(source, target int, whole bool) error {
	return g.cityShopMovePack(source, target, whole)
}

// sourceUnit leaves a unit of the pack where it lies: the World takes it from
// its stack.
func (g cityGoods) sourceUnit(stack int, take func() (ShopItem, error)) (int, ShopItem, error) {
	if stack >= 0 {
		return stack, ShopItem{}, nil
	}
	item, err := take()
	return -1, item, err
}

// withCityShopMutation runs action on a candidate session and the town's
// objects projected from it, and commits both together.
func (t *shopController) withCityShopMutation(action shopAct) ui.TownAction {
	if t.sess == nil || t.sess.Town == nil {
		return ui.TownAction{}
	}
	if slices.ContainsFunc(t.shopParty(), func(m mapload.PartyMember) bool { return m.ID == "" }) {
		mapload.NameParty(t.sess.Carried)
	}
	n := *t
	n.sess = t.sess.cityBookCandidate()
	var roots []cityPartyObjectRoots
	if n.sess.Town.cityObjects != nil {
		roots = n.sess.Town.cityObjects.Roots
	}
	for _, member := range n.sess.Carried {
		if err := mapload.ValidatePartyLoad(member); err != nil {
			return ui.TownAction{Msg: "cannot change city items: " + err.Error()}
		}
		for _, root := range roots {
			if string(root.PartyID) != member.ID {
				continue
			}
			if _, ok := cityPackRoots(member, cityMemberStacks(member, n.in.Table), root.Pack, n.in.Table); !ok {
				return ui.TownAction{Msg: "cannot change city items: stale pack roots"}
			}
		}
	}
	projection, err := newCityObjectProjection(n.sess.Town.cityObjects, n.sess.Carried, n.in.Table)
	if err == nil {
		err = n.validateCityShopValues(projection)
	}
	if err != nil {
		return ui.TownAction{Msg: "cannot change city items: " + err.Error()}
	}
	n.sess.Town.cityObjects = projection.graph
	result, err := action(&n)
	if err == nil {
		n.sess.Town.cityObjects, err = prepareCityPartyBookChanges(n.sess.Town.cityObjects, t.sess.Carried, n.sess.Carried, n.in.Table)
	}
	if err == nil {
		err = n.validateCityShopRoots()
	}
	if err != nil {
		var refused shopRefusal
		if errors.As(err, &refused) {
			return ui.TownAction{}
		}
		return ui.TownAction{Msg: "cannot change city items: " + err.Error()}
	}
	t.sess.commitCityBookCandidate(n.sess)
	n.sess = t.sess
	*t = n
	return result
}

// cityPackRoots aligns the records of a flat pack with its displayed cells.
// A record per unit folds to the first record of each cell (ITEM-MERGE-129).
// If a potion with no price shared a record with a priced one, the split
// cell gets a fresh identity. Ordered cells keep their records.
func cityPackRoots(member mapload.PartyMember, stacks []sim.ItemStack, roots []sim.SavedObjectID, table *mapload.Table) ([]sim.SavedObjectID, bool) {
	if len(roots) == len(stacks) {
		return roots, true
	}
	if member.Carry != nil && member.Carry.OrderedStacks != nil {
		return nil, false
	}
	if len(roots) < len(stacks) {
		heads := make([]sim.ItemInstance, len(stacks))
		for i, stack := range stacks {
			heads[i] = stack.ItemInstance
		}
		cells := sim.PackElements(heads, mapload.SpellGameOf(table))
		if len(cells) != len(roots) {
			return nil, false
		}
		pack := make([]sim.SavedObjectID, len(stacks))
		at := 0
		for i, cell := range cells {
			if len(cell) > 1 && (len(cell) != 2 || cell[0].Kind != 3 || cell[0].ObjectID != 0 ||
				cell[0].LoadedWord.Coded() != cell[1].LoadedWord.Coded() || !sim.SameUnit(cell[0], cell[1], sim.UnitStack)) {
				return nil, false
			}
			for ; at < len(heads); at++ {
				unit := heads[at]
				unit.TakeStatedPrice(cell[0].Price)
				if unit.LoadedWord.Coded() == cell[0].LoadedWord.Coded() && sim.SameUnit(unit, cell[0], sim.UnitStack) {
					break
				}
			}
			if at == len(heads) {
				return nil, false
			}
			pack[at] = roots[i]
			at++
		}
		return pack, true
	}
	units := mapload.MemberCarriedItems(member, table)
	if len(roots) != len(units) {
		return nil, false
	}
	pack := make([]sim.SavedObjectID, 0, len(stacks))
	for i, unit := range units {
		if len(pack) == len(stacks) {
			break
		}
		head := stacks[len(pack)].ItemInstance
		if unit.LoadedWord.Coded() == head.LoadedWord.Coded() && sim.SameUnit(unit, head, sim.UnitStack) {
			pack = append(pack, roots[i])
		}
	}
	return pack, len(pack) == len(stacks)
}

// cityJoinForm is incoming written in held's stored form (sim.JoinForm). The
// definition tables build a plain equipment value; any other item is built at
// the per-unit weight 1 (ITEM-STACK-003) the city SAV writer gives it. A cell
// incoming joins keeps its held value.
func cityJoinForm(held, incoming sim.ItemInstance, table *mapload.Table) (sim.ItemInstance, bool) {
	return sim.JoinForm(held, incoming, func(v sim.ItemInstance) sim.ItemInstance {
		return cityConstructItem(v, table)
	})
}

func cityConstructItem(v sim.ItemInstance, table *mapload.Table) sim.ItemInstance {
	built := mapload.SourceConstructedItem(v, table)
	if !built.WeightPresent && !mapload.CodeOf(v).Family().Equipment() {
		built.WeightPresent, built.Weight = true, 1
	}
	return built
}

// cityPackJoins reports whether incoming joins the held pack cell.
func cityPackJoins(held, incoming sim.ItemInstance, table *mapload.Table) bool {
	v, ok := cityJoinForm(held, incoming, table)
	return ok && sim.SameUnit(held, v, sim.MergeUnit(mapload.SpellGameOf(table)))
}

// cityShelfJoins reports whether an item returned to a shelf joins the shelf
// cell, which compares without price (DIV-322).
func cityShelfJoins(held, incoming sim.ItemInstance, table *mapload.Table) bool {
	v, ok := cityJoinForm(held, incoming, table)
	if _, _, cast := incoming.CastSpell(); cast && incoming.SourceEquipment.Class == sim.SourceWeapon &&
		!incoming.SourceEquipment.Spell.Present && v.SourceEquipment != incoming.SourceEquipment {
		return false
	}
	return ok && sim.SameUnit(held, v, sim.UnitItem)
}

func (t *shopController) validateCityShopRoots() error {
	g := t.sess.Town.cityObjects
	for _, member := range t.sess.Carried {
		root, err := cityMutationParty(g, member.ID)
		if err != nil {
			return err
		}
		if len(root.Pack) != len(cityMemberStacks(member, t.in.Table)) {
			return fmt.Errorf("city pack root count differs from current occurrences")
		}
	}
	p, err := newCityObjectProjection(g, t.sess.Carried, t.in.Table)
	if err != nil {
		return err
	}
	// An Item the operation created must carry the identity the operation
	// minted. A child is different: a weapon's owned Spell exists only while
	// it is worn, so equipping a staff from the pack mints its Spell here.
	for _, row := range p.graph.Items {
		if row.ID >= g.NextID {
			return fmt.Errorf("city operation omitted a new object identity")
		}
	}
	if err := t.validateCityShopValues(p); err != nil {
		return err
	}
	// Only a completed transaction can retire a detached merge input. Party,
	// table and shelf aliases have all contributed their reachable children.
	p.retireUnreached()
	if err := p.graph.Validate(); err != nil {
		return err
	}
	t.sess.Town.cityObjects = p.graph
	return nil
}

func (t *shopController) validateCityShopValues(p *cityObjectProjection) error {
	if t.sess.Shop == nil {
		return nil
	}
	check := func(item ShopItem) error {
		if item.CityID == 0 {
			return nil
		}
		if item.Code == 0 || item.Count <= 0 || uint64(item.Count) > sim.MaxOriginalHoldingValues {
			return fmt.Errorf("bound city stock has invalid quantity")
		}
		row, err := cityMutationSource(p.graph, item.CityID, cityItemLocation{})
		if err != nil {
			return err
		}
		stack := sim.StackItem(item.Instance(), uint32(item.Count))
		if before, exists := p.items[item.CityID]; exists && !sim.SameUnit(before, stack, sim.UnitStack) {
			return fmt.Errorf("bound city stock disagrees with shared Item %d", item.CityID)
		}
		p.items[item.CityID] = stack
		value := currentCityItem(item.Instance(), t.in.Table)
		node := p.graph.Items[row]
		if len(node.Effects) != len(value.Effects) || (node.Spell != 0) != value.SourceEquipment.Spell.Present {
			return fmt.Errorf("bound city stock has stale child edges")
		}
		for i, id := range node.Effects {
			if old, exists := p.effects[id]; id == 0 || exists && old != value.Effects[i] {
				return fmt.Errorf("bound city stock disagrees with shared Effect")
			}
			p.effects[id] = value.Effects[i]
		}
		if node.Spell != 0 {
			if old, exists := p.spells[node.Spell]; exists && old != value.SourceEquipment.Spell {
				return fmt.Errorf("bound city stock disagrees with shared Spell")
			}
			p.spells[node.Spell] = value.SourceEquipment.Spell
		}
		return nil
	}
	for _, place := range t.sess.Shop.table {
		if err := check(place.ShopItem); err != nil {
			return err
		}
	}
	for _, shelf := range t.sess.Shop.shelves {
		for _, item := range shelf {
			if err := check(item); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *shopController) cityShopPackSelection(index int) (cityShopSelection, sim.ItemStack, error) {
	member := t.shopPartyMember(t.shopMemberIndex())
	if member == nil {
		return cityShopSelection{}, sim.ItemStack{}, fmt.Errorf("city item selection has no party member")
	}
	stacks := cityMemberStacks(*member, t.in.Table)
	root, err := cityMutationParty(t.sess.Town.cityObjects, member.ID)
	if err != nil || len(root.Pack) != len(stacks) || index < 0 || index >= len(stacks) {
		return cityShopSelection{}, sim.ItemStack{}, fmt.Errorf("city item selection has stale pack location")
	}
	stack := stacks[index]
	selection := cityShopSelection{Location: cityItemLocation{PartyID: member.ID, Kind: cityItemPack, Index: index}, ID: root.Pack[index], NativeID: stack.ObjectID, Count: stack.Count}
	if stack.Count == 0 || stack.Code == 0 {
		return cityShopSelection{}, sim.ItemStack{}, fmt.Errorf("city item selection has no current quantity")
	}
	if _, err := cityMutationSource(t.sess.Town.cityObjects, selection.ID, selection.Location); err != nil {
		return cityShopSelection{}, sim.ItemStack{}, err
	}
	return selection, stack.Clone(), nil
}

func mintCityShopItem(g *cityObjectTopology, value sim.ItemInstance) (sim.SavedObjectID, error) {
	id, err := mintCityObjectID(&g.NextID)
	if err != nil {
		return 0, err
	}
	row := cityItemTopology{ID: id}
	for range value.Effects {
		child, err := mintCityObjectID(&g.NextID)
		if err != nil {
			return 0, err
		}
		g.Effects, row.Effects = append(g.Effects, child), append(row.Effects, child)
	}
	if value.SourceEquipment.Spell.Present {
		row.Spell, err = mintCityObjectID(&g.NextID)
		if err != nil {
			return 0, err
		}
		g.Spells = append(g.Spells, row.Spell)
	}
	g.Items = append(g.Items, row)
	return id, g.Validate()
}

func (t *shopController) cityShopBind(item ShopItem) (ShopItem, error) {
	if item.Code == 0 || item.Count <= 0 || uint64(item.Count) > sim.MaxOriginalHoldingValues {
		return ShopItem{}, fmt.Errorf("city item has invalid quantity")
	}
	g := t.sess.Town.cityObjects
	if item.CityID != 0 {
		if _, err := cityMutationSource(g, item.CityID, cityItemLocation{}); err != nil {
			return ShopItem{}, err
		}
		return item.Clone(), nil
	}
	if item.ObjectID == ^sim.SavedObjectID(0) {
		return ShopItem{}, fmt.Errorf("city item native identity is exhausted")
	}
	g.NextID = max(g.NextID, item.ObjectID+1)
	id, err := mintCityShopItem(g, currentCityItem(item.Instance(), t.in.Table))
	if err != nil {
		return ShopItem{}, err
	}
	item.CityID = id
	return item, nil
}

func (t *shopController) cityShopSetNode(id sim.SavedObjectID, value sim.ItemInstance, count uint32, refresh bool) error {
	if id == 0 || value.Empty() || count == 0 || count > sim.MaxOriginalHoldingValues {
		return fmt.Errorf("city node update has invalid current operands")
	}
	for i, member := range t.sess.Carried {
		root, err := cityMutationParty(t.sess.Town.cityObjects, member.ID)
		if err != nil {
			return err
		}
		stacks := slices.Clone(cityMemberStacks(member, t.in.Table))
		if len(root.Pack) != len(stacks) {
			return fmt.Errorf("city node update has stale pack locations")
		}
		next := mapload.CloneParty([]mapload.PartyMember{member})[0]
		worn := mapload.MemberItemEquipment(next, t.in.Table)
		changed := false
		for at, held := range root.Pack {
			if held == id {
				v := value.Clone()
				v.ObjectID = stacks[at].ObjectID
				stacks[at], changed = sim.StackItem(v, count), true
			}
		}
		for at, held := range sim.Worn(&root.Worn) {
			if held == id {
				v := value.Clone()
				v.ObjectID = worn[at].ObjectID
				worn[at], changed = v, true
			}
		}
		for j, p := range next.Positions {
			if p.Reference == id {
				v := value.Clone()
				v.ObjectID = 0
				next.Positions[j].Item = v
				changed = true
			}
		}
		if changed {
			next = mapload.MaterializePartyCarry(next, t.in.Table)
			next.RetireOriginalHuman()
			next.Carry.EquippedItems = worn
			for slot, item := range sim.Worn(&worn) {
				next.Carry.Equipped[slot] = item.Code
			}
			if err := mapload.UpdatePartyLoadOrdered(member, &next, t.in.Table, refresh, false, stacks); err != nil {
				return err
			}
			t.sess.Carried[i] = next
		}
	}
	for i := range t.sess.Town.cityObjects.Items {
		if t.sess.Town.cityObjects.Items[i].ID == id {
			t.sess.Town.cityObjects.Items[i].WornCount = count
		}
	}
	t.sess.Town.cityObjects.trimWornCounts()
	if t.sess.Shop != nil {
		update := func(item *ShopItem) {
			if item.CityID == id {
				native, owners := item.ObjectID, resizedShopOwners(item.Owners, int32(count))
				*item = shopItemFromInstance(value, int32(count))
				item.CityID, item.ObjectID = id, native
				item.Owners = owners
			}
		}
		for i := range t.sess.Shop.table {
			update(&t.sess.Shop.table[i].ShopItem)
		}
		for shelf := range t.sess.Shop.shelves {
			for i := range t.sess.Shop.shelves[shelf] {
				update(&t.sess.Shop.shelves[shelf][i])
			}
		}
	}
	return nil
}

func (t *shopController) cityShopSplit(item ShopItem, from cityItemLocation) (ShopItem, error) {
	return t.cityShopSplitQuantity(item, from, 1)
}

func (t *shopController) cityShopSplitQuantity(item ShopItem, from cityItemLocation, count int32) (ShopItem, error) {
	if count <= 0 || count >= item.Count {
		return ShopItem{}, fmt.Errorf("city partial take has no surviving quantity")
	}
	graph, id, err := splitCityItemRoot(t.sess.Town.cityObjects, item.CityID, from, cityItemLocation{})
	if err != nil {
		return ShopItem{}, err
	}
	value := sim.CloneSplitItemValue(item.Instance(), mapload.SpellRules(t.in.Table))
	if item.ObjectID != 0 {
		value.ObjectID = id
	}
	next := shopItemFromInstance(value, count)
	next.CityID = id
	next.Owners, _ = takeShopOwners(item.Owners, count)
	t.sess.Town.cityObjects = graph
	if err := t.cityShopSetNode(item.CityID, item.Instance(), uint32(item.Count-count), false); err != nil {
		return ShopItem{}, err
	}
	return next, nil
}

// cityShopTakePack takes a stack, or one unit of it, out of the pack; the
// pack keeps its insert index (SAV-CITYMOVE-512).
func (t *shopController) cityShopTakePack(index int, whole, refresh bool) (ShopItem, error) {
	selected, stack, err := t.cityShopPackSelection(index)
	if err != nil {
		return ShopItem{}, err
	}
	item := shopItemFromInstance(stack.Instance(), int32(stack.Count))
	item.CityID = selected.ID
	if !whole && stack.Count > 1 {
		item, err = t.cityShopSplit(item, selected.Location)
		if err == nil && refresh {
			err = t.sess.partyItems(t.in.Table).writeShopStacks(t.shopMemberIndex(), cityMemberStacks(t.sess.Carried[t.shopMemberIndex()], t.in.Table), true)
		}
		return item, err
	}
	graph, err := moveCityItemRoot(t.sess.Town.cityObjects, selected.ID, selected.Location, cityItemLocation{})
	if err != nil {
		return ShopItem{}, err
	}
	stacks := slices.Clone(cityMemberStacks(t.sess.Carried[t.shopMemberIndex()], t.in.Table))
	stacks = slices.Delete(stacks, index, index+1)
	if err := t.sess.partyItems(t.in.Table).writeShopStacks(t.shopMemberIndex(), stacks, refresh); err != nil {
		return ShopItem{}, err
	}
	t.sess.Town.cityObjects = graph
	return item, nil
}

// A gameplay merge keeps the explicitly selected destination and its children.
// Removing the detached input occurrence does not remove its other aliases.
func (t *shopController) cityShopMerge(target, incoming ShopItem) (ShopItem, error) {
	if target.CityID == 0 || incoming.CityID == 0 || target.CityID == incoming.CityID || target.Count <= 0 || incoming.Count <= 0 ||
		uint64(target.Count)+uint64(incoming.Count) > sim.MaxOriginalHoldingValues {
		return ShopItem{}, fmt.Errorf("city merge has invalid identities or quantity")
	}
	for _, item := range []ShopItem{target, incoming} {
		if _, err := cityMutationSource(t.sess.Town.cityObjects, item.CityID, cityItemLocation{}); err != nil {
			return ShopItem{}, err
		}
	}
	target.Count += incoming.Count
	if target.Kind == 3 && target.Price == 0 {
		target.Price = incoming.Price
	}
	target.Owners = append(slices.Clone(target.Owners), incoming.Owners...)
	if err := t.cityShopSetNode(target.CityID, target.Instance(), uint32(target.Count), false); err != nil {
		return ShopItem{}, err
	}
	return target, nil
}

func (t *shopController) cityShopReturnToShelf(shelf ShopShelf, incoming ShopItem) error {
	incoming.Owners = nil
	if shelf < 0 || shelf >= numShopShelves {
		shelf = ShelfMagic
	}
	stack := shopReturnStack(t.sess.Shop.tbl, t.in.Table)
	i := shopstock.Find(t.sess.Shop.shelves[shelf], stack, incoming)
	if i < 0 {
		t.sess.Shop.shelves[shelf] = shopstock.Insert(t.sess.Shop.shelves[shelf], stack, incoming)
		return nil
	}
	if t.sess.Shop.shelves[shelf][i].Count == 0 {
		t.sess.Shop.shelves[shelf][i] = incoming
		return nil
	}
	target, err := t.cityShopBind(t.sess.Shop.shelves[shelf][i])
	if err != nil {
		return err
	}
	t.sess.Shop.shelves[shelf][i] = target
	target, err = t.cityShopMerge(target, incoming)
	if err != nil {
		return err
	}
	t.sess.Shop.shelves[shelf][i] = target
	return nil
}

type cityShopOccurrence struct {
	ID, NativeID sim.SavedObjectID
	Count        uint32
	Ticket       uint32
}

// sourceChange names the town's nodes to the World and follows its receipt.
func (g cityGoods) sourceChange(index int, incoming ShopItem) (sourceChange, error) {
	t := g.shopController
	root, err := cityMutationParty(t.sess.Town.cityObjects, t.sess.Carried[t.shopMemberIndex()].ID)
	if err != nil {
		return sourceChange{}, err
	}
	topology := sim.SourceEquipmentTopology{Pack: make([]uint64, len(root.Pack)), External: uint64(incoming.CityID)}
	if incoming.CityID != 0 {
		topology.ExternalCount = uint32(incoming.Count)
	}
	for i, id := range root.Pack {
		topology.Pack[i] = uint64(id)
	}
	for i, id := range sim.Worn(&root.Worn) {
		topology.Worn[i] = uint64(id)
		if id != 0 {
			topology.WornCounts[i], err = t.cityShopNodeCount(id)
			if err != nil {
				return sourceChange{}, err
			}
		}
	}
	if index >= 0 {
		if index >= len(root.Pack) || root.Pack[index] == 0 {
			return sourceChange{}, fmt.Errorf("source equipment lacks selected pack root")
		}
	}
	receipt := &sim.SourceEquipmentReceipt{}
	return sourceChange{
		operations: []sim.SourceEquipmentOperation{{Topology: &topology, Receipt: receipt}},
		commit: func(next mapload.PartyMember, removed sim.ItemInstance) (ShopItem, error) {
			return t.cityShopFollowReceipt(incoming, next, removed, topology, *receipt)
		},
	}, nil
}

// cityShopFollowReceipt repeats in the town's objects each take and put the
// World reports for the change that made next of the shown member.
func (t *shopController) cityShopFollowReceipt(incoming ShopItem, next mapload.PartyMember, removed sim.ItemInstance, topology sim.SourceEquipmentTopology, receipt sim.SourceEquipmentReceipt) (ShopItem, error) {
	memberIndex := t.shopMemberIndex()
	before := t.sess.Carried[memberIndex]
	g := t.sess.Town.cityObjects
	root, err := cityMutationParty(g, before.ID)
	if err != nil {
		return ShopItem{}, err
	}
	stacks := cityMemberStacks(before, t.in.Table)
	pack := make([]cityShopOccurrence, len(stacks))
	values := map[sim.SavedObjectID]sim.ItemStack{}
	if len(pack) != len(root.Pack) {
		return ShopItem{}, fmt.Errorf("equipment receipt has stale pack input")
	}
	for i, stack := range stacks {
		pack[i] = cityShopOccurrence{ID: root.Pack[i], NativeID: stack.ObjectID, Count: stack.Count}
		if root.Pack[i] != 0 {
			values[root.Pack[i]] = stack.Clone()
		}
	}
	var worn [sim.EquipSlots]cityShopOccurrence
	wornItems := mapload.MemberItemEquipment(before, t.in.Table)
	for i, value := range sim.Worn(&wornItems) {
		if !value.Empty() {
			worn[i] = cityShopOccurrence{ID: root.Worn[i], NativeID: value.ObjectID, Count: topology.WornCounts[i]}
			if _, exists := values[root.Worn[i]]; !exists {
				values[root.Worn[i]] = sim.StackItem(value, topology.WornCounts[i])
			}
		}
	}
	if incoming.CityID != 0 {
		values[incoming.CityID] = sim.StackItem(incoming.Instance(), uint32(incoming.Count))
	}
	tickets := map[uint32]cityShopOccurrence{}
	used := map[uint32]bool{}
	changes := map[sim.SavedObjectID]sim.ItemStack{}
	spells := map[sim.SavedObjectID]sim.SourceItemSpell{}
	var external cityShopOccurrence
	for _, event := range receipt.Events {
		at := cityItemLocation{PartyID: before.ID, Index: event.Place.Index}
		switch event.Place.Kind {
		case sim.SourceEquipmentPack:
			at.Kind = cityItemPack
		case sim.SourceEquipmentWorn:
			at.Kind = cityItemWorn
		case sim.SourceEquipmentExternal:
			at = cityItemLocation{}
		}
		switch event.Kind {
		case sim.SourceEquipmentTake:
			if event.Ticket == 0 || tickets[event.Ticket].ID != 0 {
				return ShopItem{}, fmt.Errorf("equipment receipt repeats a take ticket")
			}
			var taken cityShopOccurrence
			switch event.Place.Kind {
			case sim.SourceEquipmentPack:
				if at.Index < 0 || at.Index >= len(pack) {
					return ShopItem{}, fmt.Errorf("equipment receipt take is outside pack")
				}
				taken = pack[at.Index]
				if event.Split != (taken.Count > 1) {
					return ShopItem{}, fmt.Errorf("equipment receipt split disagrees with source count")
				}
				if event.Split {
					var id sim.SavedObjectID
					g, id, err = splitCityItemRoot(g, taken.ID, at, cityItemLocation{})
					for i := range pack {
						if pack[i].ID == taken.ID {
							pack[i].Count--
						}
					}
					source := values[taken.ID]
					source.Count--
					values[taken.ID], changes[taken.ID] = source, source
					for i := range sim.Worn(&worn) {
						if worn[i].ID == taken.ID {
							worn[i].Count = source.Count
						}
					}
					copy := sim.CloneSplitItemValue(source.Instance(), mapload.SpellRules(t.in.Table))
					taken.ID, taken.Count = id, 1
					if taken.NativeID != 0 {
						taken.NativeID = id
						copy.ObjectID = id
					}
					values[id] = sim.StackItem(copy, 1)
				} else {
					g, err = moveCityItemRoot(g, taken.ID, at, cityItemLocation{})
					pack = slices.Delete(pack, at.Index, at.Index+1)
				}
			case sim.SourceEquipmentWorn:
				if at.Index < 0 || at.Index >= len(worn) || event.Split {
					return ShopItem{}, fmt.Errorf("equipment receipt has invalid worn take")
				}
				taken = worn[at.Index]
				g, err = moveCityItemRoot(g, taken.ID, at, cityItemLocation{})
				worn[at.Index] = cityShopOccurrence{}
			case sim.SourceEquipmentExternal:
				if incoming.CityID == 0 || incoming.Count <= 0 || event.Split || event.Place.Index != 0 {
					return ShopItem{}, fmt.Errorf("equipment receipt lacks explicit incoming item")
				}
				taken = cityShopOccurrence{ID: incoming.CityID, NativeID: incoming.ObjectID, Count: uint32(incoming.Count)}
				_, err = cityMutationSource(g, taken.ID, cityItemLocation{})
			default:
				return ShopItem{}, fmt.Errorf("equipment receipt has unknown source place")
			}
			if err != nil {
				return ShopItem{}, err
			}
			if taken.ID == 0 || taken.Count == 0 || event.Count != taken.Count {
				return ShopItem{}, fmt.Errorf("equipment receipt took a null occurrence")
			}
			taken.Ticket = event.Ticket
			tickets[event.Ticket] = taken
		case sim.SourceEquipmentSpellWrite:
			taken := tickets[event.Ticket]
			row, err := cityMutationSource(g, taken.ID, cityItemLocation{})
			if err != nil {
				return ShopItem{}, err
			}
			var child sim.SavedObjectID
			if event.Spell.Present {
				child, err = mintCityObjectID(&g.NextID)
				if err != nil {
					return ShopItem{}, err
				}
				g.Spells = append(g.Spells, child)
			}
			g.Items[row].Spell = child
			spells[taken.ID] = event.Spell
			value := values[taken.ID]
			value.SourceEquipment.Spell = event.Spell
			values[taken.ID], changes[taken.ID] = value, value
		case sim.SourceEquipmentPut:
			taken := tickets[event.Ticket]
			taken.Count = values[taken.ID].Count
			if taken.ID == 0 || used[event.Ticket] || event.Split || event.Count != taken.Count {
				return ShopItem{}, fmt.Errorf("equipment receipt put has no unique detached ticket")
			}
			used[event.Ticket] = true
			if event.Merged {
				if at.Kind != cityItemPack || at.Index < 0 || at.Index >= len(pack) || pack[at.Index].ID == 0 || pack[at.Index].ID == taken.ID ||
					uint64(pack[at.Index].Count)+uint64(taken.Count) > sim.MaxOriginalHoldingValues {
					return ShopItem{}, fmt.Errorf("equipment receipt has invalid merge destination or quantity")
				}
				target := pack[at.Index]
				if _, err := cityMutationSource(g, target.ID, at); err != nil {
					return ShopItem{}, err
				}
				target.Count += taken.Count
				for i := range pack {
					if pack[i].ID == target.ID {
						pack[i].Count, pack[i].Ticket = target.Count, event.Ticket
					}
				}
				value := values[target.ID]
				value.Count = target.Count
				values[target.ID], changes[target.ID] = value, value
				for i := range sim.Worn(&worn) {
					if worn[i].ID == target.ID {
						worn[i].Count = target.Count
					}
				}
				continue
			}
			g, err = moveCityItemRoot(g, taken.ID, cityItemLocation{}, at)
			if err != nil {
				return ShopItem{}, err
			}
			switch event.Place.Kind {
			case sim.SourceEquipmentPack:
				pack = slices.Insert(pack, at.Index, taken)
			case sim.SourceEquipmentWorn:
				worn[at.Index] = taken
			case sim.SourceEquipmentExternal:
				external = taken
			default:
				return ShopItem{}, fmt.Errorf("equipment receipt has unknown destination")
			}
		default:
			return ShopItem{}, fmt.Errorf("equipment receipt has unknown event")
		}
	}
	if len(used) != len(tickets) || len(next.Carry.OrderedStacks) != len(pack) {
		return ShopItem{}, fmt.Errorf("equipment receipt does not cover final occurrences")
	}
	for i, occurrence := range pack {
		value := next.Carry.OrderedStacks[i].Clone()
		if value.Count != occurrence.Count {
			return ShopItem{}, fmt.Errorf("equipment receipt changed an unexplained quantity")
		}
		value.ObjectID = occurrence.NativeID
		next.Carry.OrderedStacks[i] = value
		if occurrence.Ticket != 0 {
			changes[occurrence.ID] = value
		}
	}
	for i, occurrence := range sim.Worn(&worn) {
		value := next.Carry.EquippedItems[i].Clone()
		if value.Empty() != (occurrence.ID == 0) {
			return ShopItem{}, fmt.Errorf("equipment receipt does not cover a worn root")
		}
		value.ObjectID = occurrence.NativeID
		next.Carry.EquippedItems[i] = value
		if occurrence.Ticket != 0 {
			changes[occurrence.ID] = sim.StackItem(value, values[occurrence.ID].Count)
		}
	}
	if external.ID != 0 {
		removed.ObjectID = external.NativeID
		changes[external.ID] = sim.StackItem(removed, external.Count)
	}
	// Restore the flat compatibility view without applying a second load delta.
	if err := mapload.UpdatePartyLoadOrdered(next, &next, t.in.Table, false, false, next.Carry.OrderedStacks); err != nil {
		return ShopItem{}, err
	}
	t.sess.Carried[memberIndex], t.sess.Town.cityObjects = next, g
	ids := make([]sim.SavedObjectID, 0, len(changes))
	for id := range changes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		value := changes[id]
		if spell, ok := spells[id]; ok {
			value.SourceEquipment.Spell = spell
		}
		if err := t.cityShopSetNode(id, value.Instance(), value.Count, true); err != nil {
			return ShopItem{}, err
		}
		if external.ID == id {
			removed = value.Instance()
		}
	}
	out := shopItemFromInstance(removed, int32(external.Count))
	out.CityID = external.ID
	return out, nil
}

// cityBody is one change of the shown member's doll in the town's objects.
type cityBody struct {
	*shopController
	member int
	// counts are the units each worn node held before the change, added the
	// nodes of the added places by slot.
	counts map[sim.SavedObjectID]uint32
	added  map[int]sim.SavedObjectID
}

func (g cityGoods) body() (wornGoods, error) {
	b := cityBody{shopController: g.shopController, member: g.shopMemberIndex(), counts: map[sim.SavedObjectID]uint32{}, added: map[int]sim.SavedObjectID{}}
	root, err := cityMutationParty(g.sess.Town.cityObjects, g.sess.Carried[b.member].ID)
	if err != nil {
		return nil, err
	}
	for _, p := range g.sess.Carried[b.member].Positions {
		if p.Reference != 0 && slices.Contains(root.added, p.Reference) {
			b.added[p.Slot] = p.Reference
		}
	}
	for id := range root.wornIDs {
		if id != 0 {
			if b.counts[id], err = g.cityShopNodeCount(id); err != nil {
				return nil, err
			}
		}
	}
	return b, nil
}

func (b cityBody) offBody(slot int, value sim.ItemInstance) (ShopItem, error) {
	g := b.sess.Town.cityObjects
	root, err := cityMutationParty(g, b.sess.Carried[b.member].ID)
	if err != nil {
		return ShopItem{}, err
	}
	id := b.added[slot]
	if slot <= sim.EquipSlots {
		id = root.Worn[slot-1]
	}
	count := uint32(1)
	from := cityItemLocation{PartyID: b.sess.Carried[b.member].ID, Kind: cityItemWorn, Index: slot - 1}
	if slot > sim.EquipSlots {
		from = cityItemLocation{}
	}
	minted := id == 0
	if minted {
		// A node minted from the taken-off value holds no Spell edge.
		value = takeOffTown(townWornHolder{table: b.in.Table}, slot, value)
		if id, err = mintCityShopItem(g, currentCityItem(value, b.in.Table)); err != nil {
			return ShopItem{}, err
		}
		from = cityItemLocation{}
	} else {
		count = b.counts[id]
	}
	if g, err = moveCityItemRoot(g, id, from, cityItemLocation{}); err != nil {
		return ShopItem{}, err
	}
	if !minted {
		value = takeOffTown(townWornHolder{table: b.in.Table, g: g, id: id}, slot, value)
	}
	b.sess.Town.cityObjects = g
	item := shopItemFromInstance(value, int32(count))
	item.CityID = id
	return item, nil
}

func (b cityBody) onBody(slot int, item ShopItem) error {
	if slot > sim.EquipSlots {
		member := &b.sess.Carried[b.member]
		for _, p := range member.Positions {
			if p.Slot == slot {
				p.Reference, p.Handle = item.CityID, 0
				member.Positions = sim.WithPosition(member.Positions, p)
				break
			}
		}
		return nil
	}
	member := b.sess.Carried[b.member]
	g, err := moveCityItemRoot(b.sess.Town.cityObjects, item.CityID, cityItemLocation{}, cityItemLocation{PartyID: member.ID, Kind: cityItemWorn, Index: slot - 1})
	if err != nil {
		return err
	}
	root, err := cityMutationParty(g, member.ID)
	if err != nil {
		return err
	}
	wornItems := mapload.MemberItemEquipment(member, b.in.Table)
	for i, value := range sim.Worn(&wornItems) {
		if !value.Empty() && root.Worn[i] == 0 {
			id, err := mintCityShopItem(g, currentCityItem(value, b.in.Table))
			if err != nil {
				return err
			}
			root.Worn[i] = id
		}
	}
	b.sess.Town.cityObjects = g
	return nil
}

func (b cityBody) settle(before mapload.PartyMember) error {
	next := mapload.MaterializePartyCarry(b.sess.Carried[b.member], b.in.Table)
	if err := mapload.UpdatePartyLoadOrdered(before, &next, b.in.Table, true, true, cityMemberStacks(next, b.in.Table)); err != nil {
		return err
	}
	b.sess.Carried[b.member] = next
	return nil
}

func (t *shopController) cityShopPutPack(item ShopItem, refresh bool) error {
	memberIndex := t.shopMemberIndex()
	member := t.shopPartyMember(memberIndex)
	if member == nil || !t.shopHasActorContainer() {
		return shopRefusal("no pack")
	}
	var err error
	item, err = t.cityShopBind(item)
	if err != nil {
		return err
	}
	stacks := slices.Clone(cityMemberStacks(*member, t.in.Table))
	root, err := cityMutationParty(t.sess.Town.cityObjects, member.ID)
	if err != nil || len(root.Pack) != len(stacks) {
		return fmt.Errorf("city pack insertion has stale roots")
	}
	at, joined := member.PackAt().Enter(len(stacks), func(i int) bool {
		stack := stacks[i]
		return stack.Code != 0 && stack.Count != 0 && root.Pack[i] != item.CityID && cityPackJoins(stack.Instance(), item.Instance(), t.in.Table)
	})
	if joined {
		target := shopItemFromInstance(stacks[at].Instance(), int32(stacks[at].Count))
		target.CityID = root.Pack[at]
		if _, err := t.cityShopMerge(target, item); err != nil || !refresh {
			return err
		}
		return t.refreshShopLoad(memberIndex)
	}
	graph, err := moveCityItemRoot(t.sess.Town.cityObjects, item.CityID, cityItemLocation{}, cityItemLocation{PartyID: member.ID, Kind: cityItemPack, Index: at})
	if err != nil {
		return err
	}
	stacks = slices.Insert(stacks, at, sim.StackItem(item.Instance(), uint32(item.Count)))
	if err := t.sess.partyItems(t.in.Table).writeShopStacks(memberIndex, stacks, refresh); err != nil {
		return err
	}
	t.sess.Town.cityObjects = graph
	return nil
}

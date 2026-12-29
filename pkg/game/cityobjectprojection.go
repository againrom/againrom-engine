package game

import (
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Values exist only for this detached SAVE construction. The current party is
// their authority; all views of one identity must agree before records exist.
type cityObjectProjection struct {
	graph   *cityObjectTopology
	items   map[sim.SavedObjectID]sim.ItemStack
	effects map[sim.SavedObjectID]sim.ItemEffect
	spells  map[sim.SavedObjectID]sim.SourceItemSpell
	indices map[sim.SavedObjectID]archiveIndex
	// added are the nodes only added places hold: no record of the save's own
	// form has such a holder, so emit writes none for them.
	added map[sim.SavedObjectID]bool
}

// renumberPositions gives the objects of the party's added places identities
// apart from g's, whose own are not those of the save. Places that share one
// object go on sharing it.
func (g *cityObjectTopology) renumberPositions(party []mapload.PartyMember) {
	next, ids := sim.SavedObjectID(1), map[sim.SavedObjectID]sim.SavedObjectID{0: 0}
	if g != nil {
		next = g.NextID
	}
	for _, m := range party {
		for i := range m.Positions {
			p := &m.Positions[i]
			if _, ok := ids[p.Reference]; !ok {
				ids[p.Reference] = next
				next++
			}
			p.Reference = ids[p.Reference]
		}
	}
}

// addPositions gives the graph the objects of the party's added places. A
// place whose object now has another value, or is no item, has none.
func (p *cityObjectProjection) addPositions(party []mapload.PartyMember, item func(sim.SavedObjectID, sim.ItemStack) (sim.SavedObjectID, error), kinds map[sim.SavedObjectID]uint8) error {
	items, effects, spells := maps.Clone(p.items), maps.Clone(p.effects), maps.Clone(p.spells)
	for m, member := range party {
		for i, place := range member.Positions {
			id := place.Reference
			held, live := p.items[id]
			if id == 0 || kinds[id] > 1 || live && !sim.SameUnit(held.Instance(), place.Item, sim.UnitDeal) {
				continue
			}
			if !live {
				if _, err := item(id, sim.StackItem(place.Item, p.graph.wornQuantity(id))); err != nil {
					return err
				}
			}
			root := &p.graph.Roots[m]
			if root.added == nil {
				root.added = make([]sim.SavedObjectID, len(member.Positions))
			}
			root.added[i] = id
		}
	}
	p.added = map[sim.SavedObjectID]bool{}
	for id := range p.items {
		if _, ok := items[id]; !ok {
			p.added[id] = true
		}
	}
	for id := range p.effects {
		if _, ok := effects[id]; !ok {
			p.added[id] = true
		}
	}
	for id := range p.spells {
		if _, ok := spells[id]; !ok {
			p.added[id] = true
		}
	}
	return nil
}

func (p *cityObjectProjection) currentItemValue(node cityItemTopology, native sim.ItemStack, table *mapload.Table) (sim.ItemInstance, error) {
	value := currentCityItem(native.Instance(), table)
	if node.Spell == 0 {
		value.SourceEquipment.Spell = sim.SourceItemSpell{}
		return value, nil
	}
	spell, present := p.spells[node.Spell]
	if !present {
		return sim.ItemInstance{}, fmt.Errorf("city current Item %d has no owned Spell value", node.ID)
	}
	value.SourceEquipment.Spell = spell
	return value, nil
}

func cityMemberStacks(p mapload.PartyMember, table *mapload.Table) []sim.ItemStack {
	if p.Carry != nil && p.Carry.OrderedStacks != nil {
		return p.Carry.OrderedStacks
	}
	return sim.FoldItems(mapload.MemberCarriedItems(p, table))
}

func cityMemberBook(p mapload.PartyMember, table *mapload.Table) [sim.BookWireSlots]sim.SourceItemSpell {
	var out [sim.BookWireSlots]sim.SourceItemSpell
	for slot := range out {
		id := uint16(slot + 1)
		if p.KnownSpells&(1<<id) == 0 {
			continue
		}
		v := p.Book.Slots[slot]
		if p.Book.State == sim.BookLegacy {
			rules, _ := nativeCityMemberSpells(p, table)
			for _, r := range rules {
				if r.ID == id {
					v = sim.BookSpell{Range: r.MaxRange, ManaCost: uint16(r.ManaCost)}
					if r.Defensive {
						v.Defensive = 1
					}
				}
			}
		}
		out[slot] = sim.SourceItemSpell{Present: true, ID: uint8(id), Range: v.Range, Defensive: v.Defensive, ManaCost: v.ManaCost}
	}
	return out
}

// retireUnreached drops each Item, Effect and Spell node no projected holder
// reached, and the record of each Item and Effect it drops: a record left
// behind would reserve its native key in the next town SAV and its identity
// at the next mission's entry, which its LOAD no longer holds.
func (p *cityObjectProjection) retireUnreached() {
	p.graph.Items = slices.DeleteFunc(p.graph.Items, func(row cityItemTopology) bool {
		_, live := p.items[row.ID]
		return !live
	})
	for id := range p.graph.ItemRecords {
		if _, live := p.items[id]; !live {
			delete(p.graph.ItemRecords, id)
		}
	}
	p.graph.Effects = slices.DeleteFunc(p.graph.Effects, func(id sim.SavedObjectID) bool {
		_, live := p.effects[id]
		return !live
	})
	for id := range p.graph.EffectRecords {
		if _, live := p.effects[id]; !live {
			delete(p.graph.EffectRecords, id)
		}
	}
	p.graph.Spells = slices.DeleteFunc(p.graph.Spells, func(id sim.SavedObjectID) bool {
		_, live := p.spells[id]
		return !live
	})
	// An emptied list or record set is none, as the graph a LOAD builds.
	if len(p.graph.Effects) == 0 {
		p.graph.Effects = nil
	}
	if len(p.graph.EffectRecords) == 0 {
		p.graph.EffectRecords = nil
	}
}

func newCityObjectProjection(source *cityObjectTopology, party []mapload.PartyMember, table *mapload.Table) (*cityObjectProjection, error) {
	if err := source.Validate(); err != nil {
		return nil, err
	}
	g := source.Clone()
	if g == nil {
		g = &cityObjectTopology{Version: cityObjectTopologyVersion, NextID: 1}
	}
	p := &cityObjectProjection{graph: g, items: map[sim.SavedObjectID]sim.ItemStack{},
		effects: map[sim.SavedObjectID]sim.ItemEffect{}, spells: map[sim.SavedObjectID]sim.SourceItemSpell{}}
	roots, books := map[string]cityPartyObjectRoots{}, map[string]cityBookTopology{}
	nodes, kinds := map[sim.SavedObjectID]int{}, map[sim.SavedObjectID]uint8{}
	for i, row := range g.Items {
		nodes[row.ID], kinds[row.ID] = i, 1
	}
	for _, id := range g.Effects {
		kinds[id] = 2
	}
	for _, id := range g.Spells {
		kinds[id] = 3
	}
	for _, row := range g.Roots {
		roots[string(row.PartyID)] = row
	}
	for _, row := range g.Books {
		books[string(row.PartyID)] = row
	}
	packs := make([][]sim.ItemStack, len(party))
	// Native handles and topology IDs are separate when the handle is absent.
	// Reserve every existing native handle before constructing missing nodes.
	for memberIndex, member := range party {
		if err := mapload.ValidatePartyLoad(member); err != nil {
			return nil, fmt.Errorf("city current party load: %w", err)
		}
		packs[memberIndex] = cityMemberStacks(member, table)
		if root, found := roots[member.ID]; found && len(root.Pack) != 0 {
			if pack, ok := cityPackRoots(member, packs[memberIndex], root.Pack, table); ok {
				root.Pack = pack
				roots[member.ID] = root
			}
		}
		reserve := func(id sim.SavedObjectID) error {
			if id == ^sim.SavedObjectID(0) {
				return fmt.Errorf("city item identity is exhausted")
			}
			g.NextID = max(g.NextID, id+1)
			return nil
		}
		for _, v := range packs[memberIndex] {
			if err := reserve(v.ObjectID); err != nil {
				return nil, err
			}
		}
		for _, v := range cityMemberEquipment(member, table) {
			if err := reserve(v.ObjectID); err != nil {
				return nil, err
			}
		}
		for _, v := range member.Positions {
			if err := reserve(v.Reference); err != nil {
				return nil, err
			}
		}
	}
	counts := make(map[sim.SavedObjectID]uint32)
	for memberIndex, member := range party {
		root := roots[member.ID]
		for at, stack := range packs[memberIndex] {
			id := stack.ObjectID
			if at < len(root.Pack) && root.Pack[at] != 0 {
				id = root.Pack[at]
			}
			if id == 0 {
				continue
			}
			if _, ok := counts[id]; !ok {
				counts[id] = stack.Count
			}
		}
	}
	allocate := func(kind uint8) (sim.SavedObjectID, error) {
		id, err := mintCityObjectID(&g.NextID)
		if err != nil {
			return 0, err
		}
		kinds[id] = kind
		switch kind {
		case 2:
			g.Effects = append(g.Effects, id)
		case 3:
			g.Spells = append(g.Spells, id)
		}
		return id, nil
	}
	// An identity two places share with different current values stays with
	// the first place; each later place takes a minted identity (DIV-6693).
	spell := func(id sim.SavedObjectID, v sim.SourceItemSpell) (sim.SavedObjectID, error) {
		if id == 0 || kinds[id] != 3 {
			return 0, fmt.Errorf("city current Spell has no identity")
		}
		if old, ok := p.spells[id]; ok && old != v {
			var err error
			if id, err = allocate(3); err != nil {
				return 0, err
			}
		}
		p.spells[id] = v
		return id, nil
	}
	item := func(id sim.SavedObjectID, native sim.ItemStack, equipped bool) (sim.SavedObjectID, error) {
		if native.Code == 0 && native.Count == 0 {
			return 0, nil
		}
		if native.Code == 0 || native.Count == 0 {
			return 0, fmt.Errorf("city current Item has incomplete operands")
		}
		if id == 0 {
			id = native.ObjectID
		}
		if id != 0 && kinds[id] != 0 && kinds[id] != 1 {
			id = 0
		}
		if id == 0 {
			var err error
			id, err = allocate(1)
			if err != nil {
				return 0, err
			}
		}
		if old, ok := p.items[id]; ok {
			if sim.SameUnit(old, native, sim.UnitStack) {
				return id, nil
			}
			var err error
			if id, err = allocate(1); err != nil {
				return 0, err
			}
		}
		value := currentCityItem(native.Instance(), table)
		value.SourceEquipment.Spell = nativeCityWeaponSpell(value, equipped && native.SourceEquipment.Class == 0, table)
		index, exists := nodes[id]
		if !exists {
			row := cityItemTopology{ID: id}
			for range value.Effects {
				child, err := allocate(2)
				if err != nil {
					return 0, err
				}
				row.Effects = append(row.Effects, child)
			}
			if value.SourceEquipment.Spell.Present {
				var err error
				row.Spell, err = allocate(3)
				if err != nil {
					return 0, err
				}
			}
			index = len(g.Items)
			nodes[id], kinds[id] = index, 1
			g.Items = append(g.Items, row)
		}
		row := g.Items[index]
		// The party is the current-state producer. A source topology can carry
		// an older child shape after a native item changed; retain identities for
		// surviving positions, mint missing children, and leave dropped nodes
		// unreachable for the transaction cleanup.
		if len(row.Effects) > len(value.Effects) {
			row.Effects = row.Effects[:len(value.Effects)]
		}
		for len(row.Effects) < len(value.Effects) {
			child, err := allocate(2)
			if err != nil {
				return 0, err
			}
			row.Effects = append(row.Effects, child)
		}
		if value.SourceEquipment.Spell.Present && row.Spell == 0 {
			child, err := allocate(3)
			if err != nil {
				return 0, err
			}
			row.Spell = child
		} else if !value.SourceEquipment.Spell.Present {
			row.Spell = 0
		}
		var err error
		for i, child := range row.Effects {
			if child == 0 {
				return 0, fmt.Errorf("city current Effect has no identity")
			}
			v := value.Effects[i]
			if old, ok := p.effects[child]; ok && old != v {
				if child, err = allocate(2); err != nil {
					return 0, err
				}
				row.Effects = slices.Clone(row.Effects)
				row.Effects[i] = child
			}
			p.effects[child] = v
		}
		if row.Spell != 0 {
			if row.Spell, err = spell(row.Spell, value.SourceEquipment.Spell); err != nil {
				return 0, err
			}
		}
		g.Items[index] = row
		p.items[id] = native.Clone()
		return id, nil
	}
	g.Roots, g.Books = nil, nil
	seen := map[string]bool{}
	for memberIndex, member := range party {
		if member.ID == "" || seen[member.ID] {
			return nil, fmt.Errorf("city current party lacks unique identity")
		}
		seen[member.ID] = true
		old := roots[member.ID]
		root, book := cityPartyObjectRoots{PartyID: []byte(member.ID)}, cityBookTopology{PartyID: []byte(member.ID)}
		for slot, value := range cityMemberEquipment(member, table) {
			if value.Empty() {
				continue
			}
			var err error
			id := old.Worn[slot]
			if id == 0 {
				id = value.ObjectID
			}
			quantity, present := counts[id]
			if !present {
				quantity = g.wornQuantity(id)
			}
			root.Worn[slot], err = item(old.Worn[slot], sim.StackItem(value, quantity), true)
			if err != nil {
				return nil, err
			}
		}
		for i, value := range packs[memberIndex] {
			var id sim.SavedObjectID
			if i < len(old.Pack) {
				id = old.Pack[i]
			}
			id, err := item(id, value, false)
			if err != nil {
				return nil, err
			}
			root.Pack = append(root.Pack, id)
		}
		for slot, value := range cityMemberBook(member, table) {
			if !value.Present {
				continue
			}
			id := books[member.ID].Slots[slot]
			if id == 0 {
				var err error
				id, err = allocate(3)
				if err != nil {
					return nil, err
				}
			}
			id, err := spell(id, value)
			if err != nil {
				return nil, err
			}
			book.Slots[slot] = id
		}
		g.Roots, g.Books = append(g.Roots, root), append(g.Books, book)
	}
	if slices.ContainsFunc(party, func(m mapload.PartyMember) bool {
		return slices.ContainsFunc(m.Positions, func(v sim.Position) bool { return v.Reference != 0 })
	}) {
		err := p.addPositions(party, func(id sim.SavedObjectID, v sim.ItemStack) (sim.SavedObjectID, error) { return item(id, v, true) }, kinds)
		if err != nil {
			return nil, err
		}
	}
	for i := range g.Items {
		if value, live := p.items[g.Items[i].ID]; live {
			g.Items[i].WornCount = value.Count
		}
	}
	g.trimWornCounts()
	g.sort()
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *cityObjectProjection) emit(b *generatedDocumentBuilder, a *currentActionData) error {
	p.indices = map[sim.SavedObjectID]archiveIndex{}
	token := func() sim.SavedObjectToken {
		v := sim.SavedObjectToken{Identity: b.identity(), T0E: 0x21}
		v.Position[4], v.Position[5] = 128, 128
		return v
	}
	appendNode := func(id sim.SavedObjectID, record sav.DocumentRecordData, supplement currentActionObject) error {
		index, err := b.append(record)
		if err != nil {
			return err
		}
		p.indices[id] = index
		supplement.ID, supplement.Object = id, index
		a.Objects = append(a.Objects, supplement)
		return nil
	}
	for _, id := range p.graph.Effects {
		if value, ok := p.effects[id]; ok && !p.added[id] {
			row := sim.SavedEffectObject{ID: id, Token: token(), Value: value}
			if source, present := p.graph.EffectRecords[id]; present {
				row.Token = source.Token
				if row.Token.Identity == 0 {
					row.Token.Identity = b.identity()
				}
				row.E0C = source.E0C
			}
			supplement := currentActionObject{}
			if source, present := p.graph.EffectRecords[id]; present {
				source := source
				supplement.Effect = &source
			}
			if err := appendNode(id, savedCurrentEffectRecord(row), supplement); err != nil {
				return err
			}
		}
	}
	for _, id := range p.graph.Spells {
		if value, ok := p.spells[id]; ok && !p.added[id] {
			row := sim.SavedSpellObject{ID: id, This: b.identity(), Value: value}
			if source, present := p.graph.SpellRecords[id]; present && source.This != 0 {
				row.This = source.This
			}
			supplement := currentActionObject{}
			if source, present := p.graph.SpellRecords[id]; present {
				source := source
				supplement.Spell = &source
			} else {
				// A Spell created by the current city has no retained source
				// record yet. The SAV record minted above becomes its constructor
				// supplement for the next cold cycle; carry it explicitly instead
				// of asking LOAD to infer private fields from ordinary bytes.
				source := row
				supplement.Spell = &source
			}
			if err := appendNode(id, savedCurrentSpellRecord(row), supplement); err != nil {
				return err
			}
		}
	}
	for _, node := range p.graph.Items {
		native, ok := p.items[node.ID]
		if !ok || p.added[node.ID] {
			continue
		}
		value, err := p.currentItemValue(node, native, b.table)
		if err != nil {
			return err
		}
		count := min(native.Count, uint32(65535))
		id := node.ID
		var sequence sim.SavedObjectID
		row, _, _, err := cityItemRecord(sim.StackItem(value, count), b.table, func() (sim.SavedObjectID, sim.SavedObjectToken, error) {
			sequence++
			if sequence == 1 {
				if source, present := p.graph.ItemRecords[node.ID]; present {
					current := source.Token
					if current.Identity == 0 {
						current.Identity = b.identity()
					}
					return sequence, current, nil
				}
			}
			return sequence, token(), nil
		})
		if err != nil {
			return err
		}
		if source, present := p.graph.ItemRecords[node.ID]; present {
			// RuntimeID and other token bytes are loaded document state when
			// the current Item has no owner for them. ConstructSavedItem
			// necessarily writes the current definition row, so retain the
			// source row for an untyped Item whose current definition row is
			// absent. This keeps a zero/opaque source token from becoming a
			// generated identity on a city SAVE/LOAD cycle.
			row.Token.RuntimeID = source.Token.RuntimeID
			if value.SourceEquipment.Class == 0 && value.SourceEquipment.DefinitionRow == 0 {
				row.Token.T0C = source.Token.T0C
			}
		}
		row.ID, row.Effects, row.Spell = id, slices.Clone(node.Effects), node.Spell
		if source, present := p.graph.ItemRecords[node.ID]; present {
			row.F45, row.F46, row.F47, row.F48 = source.F45, source.F46, source.F47, source.F48
		}
		record, err := savedCurrentItemRecord(row, p.indices)
		if err != nil {
			return err
		}
		supplement := currentActionObject{}
		if source, present := p.graph.ItemRecords[node.ID]; present {
			source := source
			source.Value = source.Value.Clone()
			source.Effects = slices.Clone(source.Effects)
			supplement.Item = &source
		}
		if err := appendNode(id, record, supplement); err != nil {
			return err
		}
		policy := currentItemPolicy(native, p.indices[id])
		if err := captureCurrentItemAbsence(&b.doc, &policy); err != nil {
			return err
		}
		a.Ownership = append(a.Ownership, policy)
	}
	slices.SortFunc(a.Objects, func(x, y currentActionObject) int {
		if x.ID < y.ID {
			return -1
		}
		if x.ID > y.ID {
			return 1
		}
		return 0
	})
	a.Inventory = &currentObjectGraph{Present: true, NextID: p.graph.NextID}
	return nil
}

func (p *cityObjectProjection) holdings(b *generatedDocumentBuilder, index archiveIndex, member mapload.PartyMember, locations ...*[]currentPartyHoldingLocation) error {
	var root cityPartyObjectRoots
	var book cityBookTopology
	for _, row := range p.graph.Roots {
		if string(row.PartyID) == member.ID {
			root = row
		}
	}
	for _, row := range p.graph.Books {
		if string(row.PartyID) == member.ID {
			book = row
		}
	}
	var worn [sim.EquipSlots]archiveIndex
	var refs []archiveIndex
	held := make([]archiveIndex, 0, len(worn)+len(root.Pack))
	hasWorn := cityProjectionWorn.carries(&b.doc.Objects[index-1])
	for slot, id := range sim.Worn(&root.Worn) {
		ref := p.indices[id]
		worn[slot] = ref
		held = append(held, ref)
		if !hasWorn && slot >= 2 && ref != 0 {
			if len(locations) == 0 || locations[0] == nil {
				return fmt.Errorf("current Unit equipment lacks location policy")
			}
			*locations[0] = append(*locations[0], currentPartyHoldingLocation{Slot: uint8(slot), Inventory: uint32(len(refs))})
			refs = append(refs, ref)
		}
	}
	packedEquipment := len(refs)
	pack, weight := p.packRefs(b, root)
	refs = append(refs, pack...)
	var spells []archiveIndex
	for slot, id := range book.Slots {
		if id != 0 {
			for len(spells) <= slot {
				spells = append(spells, 0)
			}
			spells[slot] = p.indices[id]
		}
	}
	rebindCityItemOwners(&b.doc, index, append(held, refs...))
	r := &b.doc.Objects[index-1]
	writeSavEquipment(worn, hasWorn, func(field string, refs []archiveIndex) { mustSetRefs(r, field, refs) })
	mustSetRefs(r, "Inventory", refs)
	mustSetCount(r, "Inventory", uint32(len(refs)))
	mustSetValue(r, "Inventory20", uint32(weight))
	if member.Carry != nil && member.Carry.LiveLoad != nil {
		load := member.Carry.LiveLoad
		if !load.Inventory.ContainerPresent && len(refs) != packedEquipment {
			return fmt.Errorf("city actor has items in an absent pack")
		}
		present := uint32(0)
		if load.Inventory.ContainerPresent || packedEquipment != 0 {
			present = 1
		}
		mustSetValue(r, "HasInventory", present)
		mustSetValue(r, "Inventory1C", load.Inventory.InsertIndex)
		mustSetValue(r, "Inventory20", uint32(load.Inventory.Accumulator))
		if present == 0 {
			var err error
			*r, err = savedCurrentContainerRecord(*r, sim.SavedObjectContainer{}, nil)
			if err != nil {
				return err
			}
		}
	} else {
		mustSetValue(r, "Inventory1C", member.PackAt().Field(sim.NewPackIndex))
	}
	if len(spells) != 0 {
		mustSetRefs(r, "Spells", spells)
		mustSetCount(r, "Spells", uint32(len(spells)+1))
	}
	return nil
}

// packRefs is the Inventory references of a root's pack, a zero for each
// empty place, and the pack's weight.
func (p *cityObjectProjection) packRefs(b *generatedDocumentBuilder, root cityPartyObjectRoots) ([]archiveIndex, int32) {
	var refs []archiveIndex
	var weight int32
	for _, id := range root.Pack {
		if id == 0 {
			refs = append(refs, 0)
			continue
		}
		refs = append(refs, p.indices[id])
		v := p.items[id]
		weight = intmath.Clamp32(int64(weight) + int64(currentCityItem(v.Instance(), b.table).Weight)*int64(v.Count))
	}
	return refs, weight
}

// appendPack writes the pack of party member id after the references record
// index's Inventory holds and answers the references it wrote; the
// Inventory's weight is the caller's.
func (p *cityObjectProjection) appendPack(b *generatedDocumentBuilder, index archiveIndex, id string) ([]archiveIndex, error) {
	for _, root := range p.graph.Roots {
		if string(root.PartyID) != id {
			continue
		}
		pack, _ := p.packRefs(b, root)
		rebindCityItemOwners(&b.doc, index, pack)
		r := &b.doc.Objects[index-1]
		at := slices.IndexFunc(r.RefSlots, func(v sav.DocumentRefsData) bool { return v.Name == "Inventory" })
		if at < 0 {
			return nil, fmt.Errorf("%s record %d holds no Inventory", r.Class, index)
		}
		refs := append(slices.Clone(r.RefSlots[at].Objects), pack...)
		mustSetRefs(r, "Inventory", refs)
		mustSetCount(r, "Inventory", uint32(len(refs)))
		return pack, nil
	}
	return nil, fmt.Errorf("party member %q has no pack", id)
}

// rebindCityItemOwners writes the holder's own owner Reference, its current
// Player key, into each held Item whose loaded Reference names no object of
// the written document. The city Player is constructed with a fresh key, so a
// source Item's Player key would otherwise be left dangling. A zero Reference
// and one that still resolves keep their loaded value.
func rebindCityItemOwners(doc *sav.DocumentData, holder archiveIndex, items []archiveIndex) {
	owner, err := savedStructureValue(&doc.Objects[holder-1], "Reference")
	if err != nil || owner == 0 {
		return
	}
	present := map[uint32]bool{}
	for i := range doc.Objects {
		for _, name := range []string{"Identity", "This"} {
			if v, err := savedStructureValue(&doc.Objects[i], name); err == nil && v != 0 {
				present[v] = true
			}
		}
	}
	for _, index := range items {
		if index == 0 || int(index) > len(doc.Objects) {
			continue
		}
		item := &doc.Objects[index-1]
		if v, err := savedStructureValue(item, "Reference"); err == nil && v != 0 && !present[v] {
			mustSetValue(item, "Reference", owner)
		}
	}
}

func captureCurrentCityTopology(doc *sav.DocumentData, a *currentActionData, actors []cityActorObjectBinding) (*cityObjectTopology, error) {
	owned := a.Ownership
	var next sim.SavedObjectID
	if a.Inventory != nil {
		if !a.Inventory.Present || a.Inventory.NextID == 0 || len(a.Inventory.Containers) != 0 || len(a.Inventory.PackTails) != 0 {
			return nil, fmt.Errorf("city topology has invalid allocator policy")
		}
		next = a.Inventory.NextID
	}
	if len(a.Objects) != 0 {
		owned = nil
		for _, row := range a.Objects {
			if row.ID == 0 || row.Object == 0 || int(row.Object) > len(doc.Objects) {
				return nil, fmt.Errorf("city topology has invalid ordinary binding")
			}
			kind := cityRecordKind(doc.Objects[row.Object-1].Class)
			if kind < 1 || kind > 3 || next != 0 && row.ID >= next {
				return nil, fmt.Errorf("city topology binding has wrong kind/allocator")
			}
			owned = append(owned, currentOwnedObject{ID: row.ID, Object: row.Object, Kind: kind})
		}
	}
	g, _, err := captureCityObjectTopology(doc, actors, owned, next)
	if err != nil {
		return nil, err
	}
	// Current wire values and retained constructor records have different
	// owners. Restore only the detached supplement explicitly carried by the
	// action table; never reconstruct it from a current document record.
	for _, row := range a.Objects {
		private := 0
		if row.Item != nil {
			private++
		}
		if row.Effect != nil {
			private++
		}
		if row.Spell != nil {
			private++
		}
		if private > 1 {
			return nil, fmt.Errorf("city topology object has ambiguous constructor supplement")
		}
		if row.Item != nil {
			if row.Item.ID != row.ID || row.Item.Value.ObjectID != row.ID || cityItemTopologyByID(g.Items, row.ID) == nil {
				return nil, fmt.Errorf("city topology Item supplement has wrong identity")
			}
			source := *row.Item
			source.Value = source.Value.Clone()
			node := cityItemTopologyByID(g.Items, row.ID)
			g.holdItem(source, node.Effects, node.Spell)
		}
		if row.Effect != nil {
			if row.Effect.ID != row.ID || !slices.Contains(g.Effects, row.ID) {
				return nil, fmt.Errorf("city topology Effect supplement has wrong identity")
			}
			holdCityRecord(&g.EffectRecords, row.ID, *row.Effect)
		}
		if row.Spell != nil {
			if row.Spell.ID != row.ID || !slices.Contains(g.Spells, row.ID) {
				return nil, fmt.Errorf("city topology Spell supplement has wrong identity")
			}
			holdCityRecord(&g.SpellRecords, row.ID, *row.Spell)
		}
	}
	return g, g.Validate()
}

func bindOriginalCityActors(doc *sav.DocumentData, party []mapload.PartyMember, chars []sav.Character, table *mapload.Table) ([]cityActorObjectBinding, error) {
	if len(party) != len(chars) {
		return nil, fmt.Errorf("city topology lacks original actor/party bindings")
	}
	byKey := map[uint32]archiveIndex{}
	for i, record := range doc.Objects {
		if record.Class != "Human" && record.Class != "Humanoid" && record.Class != "Unit" {
			continue
		}
		key, err := savedStructureValue(&record, "Identity")
		if err != nil || key == 0 || byKey[key] != 0 {
			return nil, fmt.Errorf("city topology has ambiguous original actor identity")
		}
		byKey[key] = archiveIndex(i + 1)
	}
	var bindings []cityActorObjectBinding
	for i, member := range party {
		actor := byKey[chars[i].Key]
		party[i].PotionEffect = townPotionRecord(doc, actor, table)
		bindings = append(bindings, cityActorObjectBinding{Object: actor, PartyID: member.ID})
	}
	return bindings, nil
}

func captureOriginalCityTopology(doc *sav.DocumentData, bindings []cityActorObjectBinding) (*cityObjectTopology, error) {
	g, indices, err := captureCityObjectTopology(doc, bindings, nil, 0)
	if err != nil {
		return nil, err
	}
	// A mission start reuses the native Token and raw operands of the file's
	// records. A record that does not parse has no supplement.
	objects := sav.DocumentData{Objects: doc.Objects}
	for ref, id := range indices {
		r := &doc.Objects[ref-1]
		switch cityRecordKind(r.Class) {
		case 1:
			if row, err := savedItemRecord(&objects, ref); err == nil {
				row.ID, row.Value.ObjectID = id, id
				node := cityItemTopologyByID(g.Items, id)
				g.holdItem(row, node.Effects, node.Spell)
			}
		case 2:
			if row, err := savedEffectRecord(r); err == nil {
				row.ID = id
				holdCityRecord(&g.EffectRecords, id, row)
			}
		case 3:
			if row, err := savedSpellRecord(r); err == nil {
				row.ID = id
				holdCityRecord(&g.SpellRecords, id, row)
			}
		}
	}
	return g, nil
}

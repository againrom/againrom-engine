package mapload

import (
	"fmt"
	"reflect"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/sim"
)

func partyItemWeight(item sim.ItemInstance, t *Table) int32 {
	if item.WeightPresent {
		return item.Weight
	}
	if item.Code == 0 || t == nil {
		return 0
	}
	v, ok, err := data.ItemCodeWeight(CodeOf(item), t.Shapes, t.Materials, t.Armors, t.Shields, t.Weapons)
	if !ok || err != nil {
		return 0
	}
	return v
}

func partyWeightSums(p PartyMember, t *Table) (worn, carried int32) {
	wornItems := MemberItemEquipment(p, t)
	for _, item := range sim.Worn(&wornItems, p.Positions...) {
		worn += partyItemWeight(item, t)
	}
	for _, item := range MemberCarriedItems(p, t) {
		carried = intmath.Add32(carried, partyItemWeight(item, t))
	}
	return
}

// UpdatePartyLoad applies a completed city's item operation to its canonical
// load state. Source-to-tray staging uses refresh=false (SAV-CITYMOVE-512).
// A source-backed sale/training supplies its coupled state with ApplyOriginalHuman.
func UpdatePartyLoad(before PartyMember, p *PartyMember, t *Table, refresh, derive bool) error {
	return updatePartyLoad(before, p, t, refresh, derive, true)
}

func UpdatePartyLoadOrdered(before PartyMember, p *PartyMember, t *Table, refresh, derive bool, stacks []sim.ItemStack) error {
	next := clonePartyMember(*p)
	var items []sim.ItemInstance
	var codes []uint16
	ordered := make([]sim.ItemStack, 0, len(stacks))
	var count uint64
	for _, stack := range stacks {
		if sim.StackStateEqual(stack, sim.ItemStack{}) {
			ordered = append(ordered, sim.ItemStack{})
			continue
		}
		count += uint64(stack.Count)
		if stack.Count == 0 || stack.Code == 0 || count > sim.MaxOriginalHoldingValues {
			return fmt.Errorf("party: invalid explicit ordered container")
		}
		ordered = append(ordered, stack.Clone())
		for n := uint32(0); n < stack.Count; n++ {
			items = append(items, stack.Instance().Clone())
			codes = append(codes, stack.Code)
		}
	}
	if next.Carry == nil {
		next.CarriedItems, next.Carried = items, codes
	} else {
		next.Carry.ItemInstances, next.Carry.Items = items, codes
		next.Carry.OrderedStacks = ordered
	}
	if err := updatePartyLoad(before, &next, t, refresh, derive, false); err != nil {
		return err
	}
	*p = next
	return nil
}

// endsKeptPools is whether the change from before to p derives him: the whole
// quotient of the load by the capacity moves (UNIT-351), or derive is set and
// more than plain armour changed (HERO-251). The pieces of plain armour are
// asked on both sides of the load, as sim.World.LoadStepsWith asks them.
func endsKeptPools(before, p PartyMember, t *Table, derive bool) bool {
	if p.Kept == nil || p.Kept.HealthMax == 0 && p.Kept.DefenceLost == 0 {
		return false
	}
	pieces, plain, _ := plainArmourChange(MemberItemEquipment(before, t), MemberItemEquipment(p, t))
	if derive && (!plain || before.Hero != p.Hero || !sim.SamePositions(before.Positions, p.Positions)) {
		return true
	}
	var moved int32
	for _, piece := range pieces {
		moved += partyItemWeight(piece, t)
	}
	d, _, _ := PartyDisplayWithTable(p, t)
	was, is := sim.CarriedLoad(partyWeightSums(before, t)), sim.CarriedLoad(partyWeightSums(p, t))
	return d.Capacity <= 0 || (min(was, is)-moved)/d.Capacity != (max(was, is)+moved)/d.Capacity
}

func updatePartyLoad(before PartyMember, p *PartyMember, t *Table, refresh, derive, reconcile bool) error {
	drop := (derive || refresh) && endsKeptPools(before, *p, t, derive)
	if drop {
		p.dropKeptPools()
	}
	if (derive || drop) && !HasSourceActor(before) && !p.UnitMember() {
		_, hp, mana := PartyDisplayWithTable(before, t)
		p.deriveTownPools(before, t, hp, mana)
	}
	updateNativePartyHistory(before, p, t, derive)
	if before.Carry == nil || before.Carry.LiveLoad == nil || p.Carry == nil {
		if reconcile && before.Carry != nil && before.Carry.OrderedStacks != nil && p.Carry != nil {
			reconcilePartyStacks(before, p, t)
		}
		return nil
	}
	s := *before.Carry.LiveLoad
	if s.Inventory.Source.Class != 0 && derive {
		if sim.SamePositions(before.Positions, p.Positions) || !reflect.DeepEqual(MemberItemEquipment(before, t), MemberItemEquipment(*p, t)) {
			return fmt.Errorf("source equipment or skill mutation requires its ordered producer")
		}
		// The shop has already moved the pack units. Apply the one body change
		// before refreshing the accumulator for those units.
		slot := 0
		for _, pos := range sim.PositionSlots(before.Positions, p.Positions) {
			if old := sim.Positioned(before.Positions, pos.Slot); !sim.SameUnit(old, pos.Item, sim.UnitStack) {
				if slot != 0 {
					return fmt.Errorf("source operation changes multiple positions")
				}
				slot = pos.Slot
			}
		}
		if slot == 0 {
			return fmt.Errorf("source wear position missing")
		}
		next := before
		for _, item := range []sim.ItemInstance{{}, sim.Positioned(p.Positions, slot)} {
			if item.Empty() && sim.Positioned(next.Positions, slot).Empty() {
				continue
			}
			var ok bool
			if next, _, ok = SourceTownEquipment(next, t, -1, slot, item, false); !ok {
				return fmt.Errorf("source wear position refused")
			}
		}
		s = *next.Carry.LiveLoad
		p.Book, p.KnownSpells = next.Book, next.KnownSpells
		p.Carry.SkillXP = next.Carry.SkillXP
		before.Positions = p.Positions
		derive = false
	}
	oldWorn, oldCarry := partyWeightSums(before, t)
	newWorn, newCarry := partyWeightSums(*p, t)
	s.Inventory.OwnWeight = intmath.Add32(s.Inventory.OwnWeight, newWorn-oldWorn)
	s.Inventory.Accumulator = intmath.Add32(s.Inventory.Accumulator, newCarry-oldCarry)
	if s.Inventory.Source.Class == 2 && !derive {
		h := SourceHumanState(s.Inventory.Source, s.Inventory.Accumulator).WithRules(t.rules())
		h.Weight, h.Load, h.Capacity = s.Inventory.OwnWeight, s.Load, s.Capacity
		if refresh {
			if _, err := h.Derive(); err != nil {
				return err
			}
			n, _, err := h.RefreshInventoryLoad()
			if err != nil {
				return err
			}
			h = n
		}
		s.Inventory.Source = humanSourceWithRuntime(h, s.Inventory.Source)
		s.Load, s.Capacity, s.Speed = h.Load, h.Capacity, int32(int16(h.Speed))
		s.Movement = sim.HumanMovement{Present: true, RawSpeed: int16(h.Speed), NativeSpeed: s.Speed, Load: s.Load, Capacity: s.Capacity}
		p.Carry.LiveLoad = &s
		p.Hero = h.Hero()
		p.mirrorPools(h.Health, h.HealthMax, h.Mana, h.ManaMax)
		if reconcile {
			reconcilePartyStacks(before, p, t)
		}
		return nil
	}
	if refresh {
		if s.Inventory.Present && s.Capacity == 0 {
			return fmt.Errorf("source load refresh has zero capacity")
		}
		s.Load = s.Inventory.CurrentLoad()
	}
	if derive {
		d, _, _ := PartyDisplayWithTable(*p, t)
		s.Capacity, s.Speed, s.Movement = d.Capacity, d.Speed, sim.HumanMovement{}
		s.Load = s.Inventory.CurrentLoad()
	} else if s.Movement.Present {
		if s.Capacity != 0 && before.Carry.LiveLoad.Load/s.Capacity == s.Load/s.Capacity {
			s.Movement.Load = s.Load
		} else {
			s.Movement = sim.HumanMovement{}
		}
	}
	p.Carry.LiveLoad = &s
	if reconcile {
		reconcilePartyStacks(before, p, t)
	}
	return nil
}

// CarriedPartyPack makes the carried items the member's pack when its ordered
// stacks disagree with them: the stacks are rebuilt from the carried items,
// surviving stacks keep their places and an empty place is not kept.
func CarriedPartyPack(p *PartyMember, t *Table) {
	if p.Carry == nil {
		return
	}
	reconcilePartyStacks(*p, p, t)
}

// Keep surviving original element boundaries. City commands still expose a
// flat compatibility list; only newly acquired objects take the stored index.
func reconcilePartyStacks(before PartyMember, p *PartyMember, t *Table) {
	remaining := cloneItemInstances(MemberCarriedItems(*p, t))
	stacks := make([]sim.ItemStack, 0, len(before.Carry.OrderedStacks))
	for _, stack := range before.Carry.OrderedStacks {
		var count uint32
		for i := 0; i < len(remaining) && count < stack.Count; {
			if reflect.DeepEqual(stack.Instance(), remaining[i]) {
				count++
				remaining = append(remaining[:i], remaining[i+1:]...)
			} else {
				i++
			}
		}
		if count != 0 {
			stacks = append(stacks, sim.StackItem(stack.Instance(), count))
		}
	}
	// The flat pack holds the new units in the order the adds left them.
	index := p.PackAt().Place(len(stacks))
	for _, item := range remaining {
		merged := false
		for i := range stacks {
			if reflect.DeepEqual(stacks[i].Instance(), item) {
				stacks[i].Count++
				merged = true
				break
			}
		}
		if merged {
			continue
		}
		stacks = slices.Insert(stacks, index, sim.StackItem(item, 1))
		index++
	}
	p.Carry.OrderedStacks = stacks
	p.Carry.Items, p.Carry.ItemInstances = nil, nil
	for _, stack := range stacks {
		for n := uint32(0); n < stack.Count; n++ {
			p.Carry.Items = append(p.Carry.Items, stack.Code)
			p.Carry.ItemInstances = append(p.Carry.ItemInstances, stack.Instance())
		}
	}
}

func ValidatePartyLoad(p PartyMember) error {
	if p.Carry == nil {
		return nil
	}
	c := p.Carry
	if c.NativeHistory != nil {
		if err := c.NativeHistory.Basis.Validate(); err != nil {
			return err
		}
		if !c.NativeHistory.Class.Present && c.NativeHistory.Class.Fighter || c.LiveLoad != nil && c.LiveLoad.Inventory.Source.Class != 0 {
			return fmt.Errorf("party: conflicting native history")
		}
	}
	if c.LiveLoad == nil {
		if c.OrderedStacks == nil {
			return nil
		}
	} else {
		if err := c.LiveLoad.Validate(); err != nil {
			return err
		}
		if !c.LiveLoad.Inventory.ContainerPresent && len(c.OrderedStacks) != 0 {
			return fmt.Errorf("party: absent container has items")
		}
	}
	var count uint64
	for _, s := range c.OrderedStacks {
		if sim.StackStateEqual(s, sim.ItemStack{}) {
			continue
		}
		if s.Count == 0 || s.Code == 0 {
			return fmt.Errorf("party: invalid ordered stack")
		}
		count += uint64(s.Count)
		if count > sim.MaxOriginalHoldingValues {
			return fmt.Errorf("party: ordered container exceeds bound")
		}
	}
	items := MemberCarriedItems(p, nil)
	if uint64(len(items)) != count {
		return fmt.Errorf("party: ordered container count differs from projection")
	}
	k := 0
	for _, s := range c.OrderedStacks {
		for n := uint32(0); n < s.Count; n++ {
			if !reflect.DeepEqual(s.Instance(), items[k]) {
				return fmt.Errorf("party: ordered container differs from projection")
			}
			k++
		}
	}
	return nil
}

func (p *PartyMember) mirrorPools(hp, maxHP, mana, maxMana int32) {
	if p.Saved != nil {
		p.Saved.HP, p.Saved.MaxHP, p.Saved.Mana, p.Saved.MaxMana = hp, maxHP, mana, maxMana
	}
}

func applyHumanLoad(p *PartyMember, state data.HumanState) {
	if p.Carry == nil || p.Carry.LiveLoad == nil {
		return
	}
	s := *p.Carry.LiveLoad
	s.Inventory.OwnWeight, s.Inventory.Accumulator = state.Weight, state.InventoryWeight
	s.Inventory.Source = humanSourceWithRuntime(state, s.Inventory.Source)
	s.Load, s.Capacity, s.Speed = state.Load, state.Capacity, int32(int16(state.Speed))
	s.Movement = sim.HumanMovement{Present: true, RawSpeed: int16(state.Speed), NativeSpeed: s.Speed, Load: s.Load, Capacity: s.Capacity}
	p.Carry.LiveLoad = &s
}

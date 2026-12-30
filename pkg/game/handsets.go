package game

import (
	"image"

	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func wearRule(t *mapload.Table) sim.WearRule {
	return func(mage bool, item sim.ItemInstance) sim.WearItem {
		code := mapload.CodeOf(item)
		slot, ok := EquipTarget(code, t)
		if !ok || !wearAdmits(t, mage, code) {
			return sim.WearItem{}
		}
		return sim.WearItem{Slot: slot, TwoHanded: slot == 1 && !mapload.WeaponAllowsShield(code, t)}
	}
}

// ScriptEquipmentBinder supplies the driver rules for one headless step.
// The caller releases them before reading or copying the stepped World.
func (ms *Mission) ScriptEquipmentBinder(table *mapload.Table, list data.BodyList) func(*sim.World) func() {
	if !ms.World.Script().Extended() {
		return func(*sim.World) func() { return func() {} }
	}
	ms.seedStartingWeapons()
	mw := &mapWorld{mission: &missionNotices{state: ms, table: table, ids: ms.Start.IDs, party: ms.Party, list: list}}
	return func(w *sim.World) func() {
		mw.world = w
		return mw.bindEquipment(w, nil)
	}
}

func (mw *mapWorld) bindEquipment(world *sim.World, before []wornBefore) func() {
	world.SetEquipmentClassRule(mw.equipmentClassRule(before))
	if mw.mission != nil && mw.mission.table != nil {
		table := mw.mission.table
		world.SetWearRule(wearRule(table))
		if world.Script().WearsItems() {
			world.SetStartingWeaponRule(mw.startingWeapon)
		}
		world.SetPositionRule(mw.positionRule)
		world.SetEquipmentDisplacementRule(func(slot int, item sim.ItemInstance, worn [sim.EquipSlots]sim.ItemInstance) int {
			return mapload.EquipmentDisplacement(slot, mapload.CodeOf(item), worn, table)
		})
		if world.Rules().Decision(rules.Weapon).Decide != nil {
			world.SetHandCombat(mw.handCombat)
		}
	}
	return func() { unbindEquipment(world) }
}

func unbindEquipment(world *sim.World) {
	world.SetEquipmentClassRule(nil)
	world.SetEquipmentDisplacementRule(nil)
	world.SetPositionRule(nil)
	world.SetWearRule(nil)
	world.SetStartingWeaponRule(nil)
	world.SetHandCombat(nil)
}

func (mw *mapWorld) bindHandRule() func() {
	if mw == nil || mw.world == nil || mw.mission == nil || mw.mission.table == nil {
		return func() {}
	}
	return mw.bindEquipment(mw.world, nil)
}

func (mw *mapWorld) handCombat(e sim.Entity, items [sim.EquipSlots]sim.ItemInstance) (sim.CombatBlock, bool) {
	if e.ActorLoad.Source.Class != 0 {
		// The saved actor derives his own combat block during equip.
		if items[0].Empty() {
			return sim.CombatBlock{Reach: 1}, true
		}
		if weapon := mapload.CurrentItemWeapon(items[0], mw.mission.table); weapon != nil {
			return sim.CombatBlock{Reach: intmath.Byte(weapon.Range)}, true
		}
		return sim.CombatBlock{}, false
	}
	for i := range mw.derives {
		c := &mw.derives[i]
		if c.id != e.ID {
			continue
		}
		member := c.member
		if current := mw.missionPartyMember(c.id); current != nil {
			member.Hero = current.Hero
		}
		previous, _ := mw.world.EquippedItems(e.ID)
		sheet, ok := mw.deriveSheet(c, e, member, items, previous, mw.activeLayers(c.id), true)
		if !ok {
			break
		}
		return simDerivedBlock(sheet.d, sheet.spellID, e.WeaponSpellSource).Combat, true
	}
	return sim.CombatBlock{}, false
}

// handSetWorn records, before the step, the worn items of every hero with a
// hand set: the weapon decision changes them with no order.
func (mw *mapWorld) handSetWorn() []wornBefore {
	var out []wornBefore
	for _, id := range mw.world.HandSetActors() {
		if mw.equippedMember(id) == nil {
			continue
		}
		if worn, ok := mw.world.EquippedItems(id); ok {
			out = append(out, wornBefore{id: id, worn: worn, on: mw.activeLayers(id)})
		}
	}
	return out
}

// restoreHandSets puts a save's hand sets back once every item stands. The
// sets of a hero whose body is gone go with him.
func restoreHandSets(w *sim.World, saved []sim.SavedHandSet, actors map[sim.EntityID]sim.EntityID) error {
	var rows []sim.SavedHandSet
	for _, r := range saved {
		actor, ok := actors[r.Actor]
		if _, stands := w.Entity(actor); !ok || !stands {
			continue
		}
		r.Actor = actor
		rows = append(rows, r)
	}
	return w.SeatHandSets(rows)
}

// eachQueued visits the local player's orders the World has not run yet, in
// the order they will run.
func (mw *mapWorld) eachQueued(visit func([]sim.Command)) {
	if t := mw.lockstep; t != nil {
		for turn := t.nextTurn; turn <= t.sent; turn++ {
			visit(t.packets[turn][mw.localSlot].Commands)
		}
		visit(t.unsent.Commands)
	}
	visit(mw.pending)
}

// kitRow is set of actor as a page of mod shows and orders it. Only the mod
// whose weapon decision plays manages sets.
func (f *FrontEnd) kitRow(mod string, actor uint32, set int) (ui.KitRow, bool) {
	var row ui.KitRow
	mw := f.live
	if mw == nil || mw.world == nil || mw.mission == nil || set < 1 || set > 2 {
		return row, false
	}
	w, id := mw.world, sim.EntityID(actor)
	if d := w.Rules().Decision(rules.Weapon); d.Decide == nil || d.Mod != mod || !w.LiveHero(id) {
		return row, false
	}
	unbind := mw.bindHandRule()
	defer unbind()
	sets := w.HandSets(id)
	view := sets[set-1]
	active := 0
	for i, s := range sets {
		if s.Worn {
			active = i + 1
			break
		}
		if !s.Recorded && active == 0 {
			active = i + 1
		}
	}
	row.Active = active == set
	pair := [2]sim.ItemInstance{view.Weapon, view.Shield}
	if row.Active && !view.Recorded {
		worn, _ := w.EquippedItems(id)
		pair = [2]sim.ItemInstance{worn[0], worn[1]}
		if pair[0].InnateWeapon() {
			pair[0] = sim.ItemInstance{}
		}
	}
	table := mw.mission.table
	if mw.invIconCache == nil {
		mw.invIconCache = make(map[data.ItemCode]*image.RGBA)
	}
	for hand, item := range pair {
		if item.Empty() {
			continue
		}
		face := mapload.ItemFace(table, item)
		icon, _ := itemIcon(mw.mission.src, table, face, mw.invIconCache)
		if hand == 0 {
			row.Pair.Weapon = icon
			row.Pair.Name = itemName(face, table)
			row.Pair.TwoHanded = !mapload.WeaponAllowsShield(mapload.CodeOf(item), table)
		} else {
			row.Pair.Shield = icon
			row.Pair.ShieldName = itemName(face, table)
		}
		if view.Recorded {
			row.Cells[hand].Cell.Info = itemInstanceInfoLines(item, table, mw.view.Words())
			row.Cells[hand].Cell.Icon = icon
		}
	}
	row.Recorded, row.Worn = view.Recorded, view.Worn
	// A set order waits for the World before the next is offered.
	mw.eachQueued(func(cmds []sim.Command) {
		for _, c := range cmds {
			row.Pending = row.Pending || c.Kind == sim.KindHandSet && c.Entity == id
		}
	})
	order := func(action sim.HandSetAction, hand int) func() {
		c := sim.HandSetOrder(mw.localSlot, id, action, set, hand)
		if row.Pending || !w.MayHandSet(c) {
			return nil
		}
		return func() {
			if f.live == mw && w.MayHandSet(c) {
				mw.pending = append(mw.pending, c)
			}
		}
	}
	row.Record = order(sim.HandSetRecord, 0)
	row.Swap = order(sim.HandSetSwap, 0)
	if view.Recorded {
		row.Clear = order(sim.HandSetClear, 0)
	}
	if view.Ready && !view.Worn {
		row.Take = order(sim.HandSetTake, 0)
		row.ReserveTake = order(sim.HandSetReserveTake, 0)
	}
	if sets[0].Recorded || sets[1].Recorded {
		row.Reverse = order(sim.HandSetReverse, 0)
	}
	for hand := range row.Cells {
		row.Cells[hand].Previous, row.Cells[hand].Next = order(sim.HandSetPrevious, hand), order(sim.HandSetNext, hand)
		if !row.Active && (hand == 0 || !view.Weapon.Empty() && !row.Pair.TwoHanded) {
			row.ReservePrevious[hand] = order(sim.HandSetReservePrevious, hand)
			row.ReserveNext[hand] = order(sim.HandSetReserveNext, hand)
		}
	}
	return row, true
}

// swapHandSets is W for a hero with a recorded set: it orders the other set
// into his hands and reports that the previous weapon is not asked.
func (mw *mapWorld) swapHandSets(id sim.EntityID) bool {
	sets := mw.world.HandSets(id)
	order := sim.HandSetOrder(mw.localSlot, id, sim.HandSetSwap, 1, 0)
	if !sets[0].Recorded && !sets[1].Recorded || !mw.world.MayHandSet(order) {
		return false
	}
	mw.pending = append(mw.pending, order)
	return true
}

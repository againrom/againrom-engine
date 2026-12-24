package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// heldPair is what a unit holds in its two hands: equipment slot 1, the
// weapon, and slot 2, the shield. A bow is a slot-1 weapon that leaves slot 2
// empty.
type heldPair struct {
	weapon, shield sim.ItemInstance
}

// weaponSwapState is the weapon swap's memory and its unfinished swaps. It is
// App state on the running mapWorld and is not hashed. The previous pair rides
// in the SAV supplement as weaponMemoryRow rows; a file with none, as an
// original's, starts every unit with no previous weapon (DIV-2948).
type weaponSwapState struct {
	// seen is the pair each party member held at the last observation;
	// previous is the pair it held before its weapon last changed.
	seen, previous map[sim.EntityID]heldPair
	plans          []weaponSwapPlan
}

// weaponSwapPlan is one unit's swap in progress. Each step is one command
// whose container index is read from the state the previous command left, so
// a step waits until the tick after the one it was queued for.
type weaponSwapPlan struct {
	id     sim.EntityID
	want   heldPair
	stage  int
	issued uint64
}

const (
	swapStageWeapon = iota
	swapStageShield
	swapStageDone
)

// swapMember is the party member a swap may act on: the population with a
// pack of its own, which alone becomes the inventory subject. A hire has none
// (PARTY-072, MERC-TYPE-001).
func (mw *mapWorld) swapMember(id sim.EntityID) (mapload.PartyMember, bool) {
	if mw == nil || mw.mission == nil || mw.world == nil {
		return mapload.PartyMember{}, false
	}
	if i := mw.managedMember(id); i >= 0 {
		m := mw.mission.party[i]
		return m, !m.Hired() && data.ComposesFigure(m.Class)
	}
	return mapload.PartyMember{}, false
}

// observeWeapons records, for every party member the swap may act on, the pair
// it held before its weapon changed. An empty weapon is never remembered as a
// previous weapon. It reads the world and writes nothing to it.
func (mw *mapWorld) observeWeapons() {
	if mw == nil || mw.mission == nil || mw.world == nil {
		return
	}
	s := &mw.weaponSwap
	for i, id := range mw.mission.ids {
		if i >= len(mw.mission.party) {
			break
		}
		if _, ok := mw.swapMember(id); !ok {
			continue
		}
		worn, ok := mw.world.EquippedItems(id)
		if !ok {
			continue
		}
		cur := heldPair{weapon: worn[0], shield: worn[1]}
		if s.seen == nil {
			s.seen = make(map[sim.EntityID]heldPair)
		}
		if s.previous == nil {
			s.previous = make(map[sim.EntityID]heldPair)
		}
		if old, had := s.seen[id]; had && !old.weapon.Empty() && !sim.SameUnit(old.weapon, cur.weapon, sim.UnitWorn) {
			s.previous[id] = old
		}
		s.seen[id] = cur
	}
}

// weaponMemoryKey is the memory's entry in the keyed residue of a SAV.
const weaponMemoryKey = "weaponMemory"

// shieldWornAt is ShieldAt for a previous shield worn in slot 2 at the SAVE.
const shieldWornAt = -1

// maxWeaponMemoryRows bounds the rows of a file by the SAV's actor population.
const maxWeaponMemoryRows = 32767

// weaponMemoryRow is one unit's previous pair in a SAV. Each item is its code
// and where it lies at the SAVE, so a LOAD takes the item the file's own pack
// holds there, which is the value SameUnit finds again. A previous weapon no
// longer in the pack writes no row; a previous shield gone writes none, which
// W treats as a pair with no shield.
type weaponMemoryRow struct {
	Unit     sim.EntityID
	Weapon   uint16
	WeaponAt int32
	Shield   uint16 `json:",omitempty"`
	ShieldAt int32  `json:",omitempty"`
}

// weaponMemoryRows is the memory as SAV rows, in unit order.
func (mw *mapWorld) weaponMemoryRows() []weaponMemoryRow {
	s := &mw.weaponSwap
	var rows []weaponMemoryRow
	for _, id := range slices.Sorted(maps.Keys(s.previous)) {
		want := s.previous[id]
		at := mw.packIndex(id, want.weapon)
		if at < 0 || want.weapon.Code == 0 {
			continue
		}
		row := weaponMemoryRow{Unit: id, Weapon: want.weapon.Code, WeaponAt: int32(at)}
		if want.shield.Code != 0 {
			worn, ok := mw.world.EquippedItems(id)
			if ok && sim.SameUnit(worn[1], want.shield, sim.UnitWorn) {
				row.Shield, row.ShieldAt = want.shield.Code, shieldWornAt
			} else if at := mw.packIndex(id, want.shield); at >= 0 {
				row.Shield, row.ShieldAt = want.shield.Code, int32(at)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// restoreWeaponMemory fills the memory from rows over the reopened World. unit
// names a row's actor there; a row whose actor or weapon the World lacks is
// dropped, and so is a shield the World does not hold where the row says.
func (mw *mapWorld) restoreWeaponMemory(rows []weaponMemoryRow, unit func(sim.EntityID) (sim.EntityID, bool)) {
	if mw.world == nil {
		return
	}
	s := &mw.weaponSwap
	for _, r := range rows {
		id, ok := unit(r.Unit)
		if !ok {
			continue
		}
		weapon, ok := mw.packItem(id, r.WeaponAt, r.Weapon)
		if !ok {
			continue
		}
		pair := heldPair{weapon: weapon}
		if r.Shield != 0 && r.ShieldAt == shieldWornAt {
			if worn, ok := mw.world.EquippedItems(id); ok && worn[1].Code == r.Shield {
				pair.shield = worn[1]
			}
		} else if r.Shield != 0 {
			pair.shield, _ = mw.packItem(id, r.ShieldAt, r.Shield)
		}
		if s.previous == nil {
			s.previous = make(map[sim.EntityID]heldPair)
		}
		s.previous[id] = pair
	}
}

// packItem is the item at element at of id's pack when it has code.
func (mw *mapWorld) packItem(id sim.EntityID, at int32, code uint16) (sim.ItemInstance, bool) {
	stacks, ok := mw.world.CarriedStacks(id)
	if !ok || at < 0 || int(at) >= len(stacks) || stacks[at].Count == 0 || stacks[at].Code != code {
		return sim.ItemInstance{}, false
	}
	return stacks[at].Instance(), true
}

func captureWeaponMemory(mw *mapWorld, r *SnapshotResidue) {
	rows := mw.weaponMemoryRows()
	if len(rows) == 0 {
		return
	}
	if r.keyed == nil {
		r.keyed = map[string]any{}
	}
	r.keyed[weaponMemoryKey] = rows
}

func restoreWeaponMemorySnapshot(mw *mapWorld, r SnapshotResidue) {
	rows, _ := r.keyed[weaponMemoryKey].([]weaponMemoryRow)
	mw.restoreWeaponMemory(rows, func(id sim.EntityID) (sim.EntityID, bool) { return id, true })
}

func restoreWeaponMemorySaved(l residueLoad) error {
	rows, err := decodeWeaponMemory(l.a)
	if err != nil {
		return err
	}
	l.mw.restoreWeaponMemory(rows, func(id sim.EntityID) (sim.EntityID, bool) {
		to, ok := l.ids[id]
		return to, ok
	})
	return nil
}

func writeWeaponMemory(p residueProjection) error {
	rows, _ := p.r.keyed[weaponMemoryKey].([]weaponMemoryRow)
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if p.a.Residue == nil {
		p.a.Residue = map[string]json.RawMessage{}
	}
	p.a.Residue[weaponMemoryKey] = raw
	return nil
}

func decodeWeaponMemory(a *currentActionData) ([]weaponMemoryRow, error) {
	raw, ok := a.Residue[weaponMemoryKey]
	if !ok {
		return nil, nil
	}
	var rows []weaponMemoryRow
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&rows); err != nil {
		return nil, fmt.Errorf("current weapon memory: %w", err)
	}
	return rows, nil
}

func validateWeaponMemory(a *currentActionData) error {
	rows, err := decodeWeaponMemory(a)
	if err != nil {
		return err
	}
	if len(rows) > maxWeaponMemoryRows {
		return fmt.Errorf("current weapon memory exceeds its bound")
	}
	for _, r := range rows {
		if r.Weapon == 0 || r.WeaponAt < 0 || r.ShieldAt < shieldWornAt || r.Shield == 0 && r.ShieldAt != 0 {
			return fmt.Errorf("invalid current weapon memory row for actor %d", r.Unit)
		}
	}
	return nil
}

func weaponMemoryActors(a *currentActionData) []sim.EntityID {
	rows, _ := decodeWeaponMemory(a)
	return residueRowActors(rows, func(r weaponMemoryRow) sim.EntityID { return r.Unit })
}

// swapWeapons is the ui.MapWeaponSwap the loader hands the viewer: each named
// unit with a previous weapon still in its own pack starts a swap. A unit whose
// earlier swap is still waiting on its tick is left to finish it.
func (mw *mapWorld) swapWeapons(ids []uint32) {
	mw.observeWeapons()
	s := &mw.weaponSwap
	for _, raw := range ids {
		id := sim.EntityID(raw)
		if _, ok := mw.swapMember(id); !ok {
			continue
		}
		if slices.ContainsFunc(s.plans, func(p weaponSwapPlan) bool { return p.id == id }) {
			continue
		}
		want, ok := s.previous[id]
		if !ok || want.weapon.Empty() || mw.packIndex(id, want.weapon) < 0 {
			continue
		}
		s.plans = append(s.plans, weaponSwapPlan{id: id, want: want, stage: swapStageWeapon, issued: ^uint64(0)})
	}
	mw.advanceWeaponSwaps()
}

// advanceWeaponSwaps queues the next step of every swap whose last command
// has been applied and whose unit has no earlier inventory order still
// pending, and drops each swap that is finished. Waiting for those orders
// means a step's container index is read from the pack its command meets: an
// earlier queued drop cannot shift another item under it, and a remembered
// item that order removed ends the swap with no command.
func (mw *mapWorld) advanceWeaponSwaps() {
	s := &mw.weaponSwap
	if len(s.plans) == 0 || mw.world == nil {
		return
	}
	tick := mw.world.Tick()
	kept := s.plans[:0]
	for _, p := range s.plans {
		if p.issued != ^uint64(0) && tick <= p.issued || mw.inventoryOrderPending(p.id) {
			kept = append(kept, p)
			continue
		}
		cmd, ok := mw.nextSwapCommand(&p)
		if !ok {
			continue
		}
		mw.pending = append(mw.pending, cmd)
		p.issued = tick
		kept = append(kept, p)
	}
	s.plans = kept
}

// nextSwapCommand is the plan's next order, read from the unit's current
// equipment and pack, or false when the swap is finished or can go no further.
//
// The weapon step wears the previous weapon and sends the current shield to
// the pack unless it is the previous shield and the weapon leaves a hand free.
// The shield step wears the previous shield, or empties slot 2 when the
// previous pair had none, so the hands end holding the previous pair.
func (mw *mapWorld) nextSwapCommand(p *weaponSwapPlan) (sim.Command, bool) {
	var none sim.Command
	member, ok := mw.swapMember(p.id)
	if !ok {
		return none, false
	}
	worn, ok := mw.world.EquippedItems(p.id)
	if !ok {
		return none, false
	}
	t := mw.invParty.table
	w, shield := p.want.weapon, p.want.shield
	freeHand := mapload.WeaponAllowsShield(data.ItemCode(w.Code), t)
	if p.stage == swapStageWeapon {
		p.stage = swapStageShield
		if !sim.SameUnit(worn[0], w, sim.UnitWorn) {
			idx := mw.packIndex(p.id, w)
			if idx < 0 || !mw.swapWears(member, w, 1) {
				return none, false
			}
			var displace sim.EquipSlot
			if !worn[1].Empty() && (shield.Empty() || !sim.SameUnit(worn[1], shield, sim.UnitWorn) || !freeHand) {
				displace = 2
			}
			return sim.EquipDisplacing(p.id, sim.ItemSlot(idx), 1, displace), true
		}
	}
	if p.stage != swapStageShield || !sim.SameUnit(worn[0], w, sim.UnitWorn) {
		return none, false
	}
	p.stage = swapStageDone
	if !shield.Empty() && sim.SameUnit(worn[1], shield, sim.UnitWorn) {
		return none, false
	}
	if !shield.Empty() && freeHand && mw.swapWears(member, shield, 2) {
		if idx := mw.packIndex(p.id, shield); idx >= 0 {
			return sim.Equip(p.id, sim.ItemSlot(idx), 2), true
		}
	}
	if !worn[1].Empty() {
		return sim.Unequip(p.id, 2), true
	}
	return none, false
}

// swapWears reports whether item goes to equipment slot slot and member's
// class may wear it: enqueueEquip's own two questions, asked of any member.
func (mw *mapWorld) swapWears(member mapload.PartyMember, item sim.ItemInstance, slot int) bool {
	code := data.ItemCode(item.Code)
	t := mw.invParty.table
	if got, ok := EquipTarget(code, t); !ok || got != slot {
		return false
	}
	if t == nil {
		return true
	}
	allowed, _ := data.AllowsItem(code, member.Mage, t.Weapons, t.Shields, t.Armors)
	return allowed
}

// packIndex is the first element of id's pack holding item, or -1.
func (mw *mapWorld) packIndex(id sim.EntityID, item sim.ItemInstance) int {
	stacks, ok := mw.world.CarriedStacks(id)
	if !ok {
		return -1
	}
	for i, st := range stacks {
		if st.Count > 0 && sim.SameUnit(st.Instance(), item, sim.UnitWorn) {
			return i
		}
	}
	return -1
}

// inventoryOrderPending reports whether a pending order of id's can change
// its pack or its worn items.
func (mw *mapWorld) inventoryOrderPending(id sim.EntityID) bool {
	return slices.ContainsFunc(mw.pending, func(c sim.Command) bool {
		return c.Entity == id && changesInventory(c.Kind)
	})
}

func changesInventory(k uint8) bool {
	switch k {
	case sim.KindEquip, sim.KindUnequip, sim.KindDropCarried, sim.KindDropWorn, sim.KindPickUp,
		sim.KindReadBook, sim.KindUsePotion, sim.KindUseScroll, sim.KindUseScrollAt, sim.KindRearrangeCarried:
		return true
	}
	return false
}

// changesWorn reports an order that puts things on its actor's body or takes
// them off: the inventory's, and the one a Shop's page sends.
func changesWorn(k uint8) bool {
	switch k {
	case sim.KindEquip, sim.KindUnequip, sim.KindDropWorn, sim.KindWearCarried:
		return true
	}
	return false
}

// wornBefore is a party member's worn items before the step that applies its
// pending equip order. layers is that a clothing layer came off in it too.
type wornBefore struct {
	id     sim.EntityID
	worn   [sim.EquipSlots]sim.ItemInstance
	layers bool
	// on are the clothing layers it wore.
	on []uint16
}

// queuedEquipActors records, before the step, the worn items of every party
// member a pending order equips or unequips. It reads only the World and the
// pending orders, which a SAV holds, so a LOAD between queueing and applying
// re-derives the same units.
func (mw *mapWorld) queuedEquipActors() []wornBefore {
	var out []wornBefore
	for i, c := range mw.pending {
		if !changesWorn(c.Kind) ||
			i < len(mw.pendingIgnored) && mw.pendingIgnored[i] ||
			slices.ContainsFunc(out, func(b wornBefore) bool { return b.id == c.Entity }) {
			continue
		}
		// Whose machine this is does not matter: both players' orders reach
		// each machine, and each must derive the same numbers from them.
		if member := mw.equippedMember(c.Entity); member == nil || !data.ComposesFigure(member.Class) {
			continue
		}
		if worn, ok := mw.world.EquippedItems(c.Entity); ok {
			out = append(out, wornBefore{id: c.Entity, worn: worn, on: mw.activeLayers(c.Entity)})
		}
	}
	return out
}

// sessionWorn records, before the step, the worn items of every player's hero
// on a session map: a fall takes them off with no order, and each machine must
// derive the same numbers from that.
func (mw *mapWorld) sessionWorn() []wornBefore {
	if !mw.mission.session() {
		return nil
	}
	var out []wornBefore
	for _, id := range mw.mission.ids {
		if mw.equippedMember(id) == nil {
			continue
		}
		if worn, ok := mw.world.EquippedItems(id); ok {
			out = append(out, wornBefore{id: id, worn: worn, on: mw.activeLayers(id)})
		}
	}
	return out
}

// joinWorn is equipped with the units of more it does not name yet.
func joinWorn(equipped, more []wornBefore) []wornBefore {
	out := slices.Clone(equipped)
	for _, m := range more {
		if !slices.ContainsFunc(equipped, func(b wornBefore) bool { return b.id == m.id }) {
			out = append(out, m)
		}
	}
	return out
}

// settleWorn gives, after the step, each recorded unit whose worn things
// changed the numbers and the figure of what it wears now, and returns the
// units it derived. It reads the World and the unit's own record and never who
// sits at this machine, so every machine of a network game writes the same
// numbers. The tracked member's figure follows in refreshAppearance.
func (mw *mapWorld) settleWorn(before []wornBefore) []sim.EntityID {
	var settled []sim.EntityID
	for _, b := range before {
		worn, ok := mw.world.EquippedItems(b.id)
		// A layer also comes off when its unit leaves the pack.
		layers := b.layers || !slices.Equal(b.on, mw.activeLayers(b.id))
		if !ok || !layers && itemEquipmentStateEqual(worn, b.worn) {
			continue
		}
		if !b.worn[0].Empty() || !worn[0].Empty() {
			mw.raiseWeaponLatch(b.id)
		}
		member, ok := mw.wornRecord(b.id)
		if !ok {
			continue
		}
		if gear := memberGear(member, mw.invParty.table); layers || !mw.wearArmour(b.id, gear, member.WeaponMaterialized, b.worn) {
			mw.rearmWorn(b.id, gear, member.WeaponMaterialized, b.worn)
		}
		settled = append(settled, b.id)
		if tracked, ok := mw.trackedMember(); !ok || tracked != b.id {
			mw.redressPerson(b.id)
		}
	}
	return settled
}

// wornRecord is the record id's numbers derive from: the live party member's,
// else the one its derivation was installed with.
func (mw *mapWorld) wornRecord(id sim.EntityID) (mapload.PartyMember, bool) {
	if member := mw.missionPartyMember(id); member != nil {
		return *member, true
	}
	k := slices.IndexFunc(mw.derives, func(c characterDerive) bool { return c.id == id })
	if k < 0 {
		return mapload.PartyMember{}, false
	}
	return mw.derives[k].member, true
}

// raiseWeaponLatch writes to each of id's records that a real weapon stood in
// slot 1, so the starting weapon no longer fills an empty hand.
func (mw *mapWorld) raiseWeaponLatch(id sim.EntityID) {
	materializeStartingWeapon(mw.missionPartyMember(id))
	for n := range mw.derives {
		if mw.derives[n].id == id {
			materializeStartingWeapon(&mw.derives[n].member)
		}
	}
	if roster, placed := mw.rosterMember(id); placed {
		materializeStartingWeapon(&roster)
		mw.mission.state.Start.Roster[id] = roster
	}
}

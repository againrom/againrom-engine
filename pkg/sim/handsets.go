package sim

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"

	"againrom/pkg/rules"
)

// A hero's two hand sets name exact objects: a mark on the item (kit) goes
// with it through every move, and a marked item never joins a twin's cell. A
// World with no set holds no mark, writes no form and asks no rule.
const (
	KindHandSet        uint8 = 0x58
	handSetFormVersion byte  = 180
)

const ruleWeapon = rules.Weapon

// HandSetAction is the X of a KindHandSet order.
type HandSetAction int32

const handSetAutomatic HandSetAction = 0

const (
	HandSetRecord HandSetAction = iota + 1
	HandSetClear
	HandSetTake
	// HandSetSwap takes the set that is not in hand.
	HandSetSwap
	HandSetNext
	HandSetPrevious
	HandSetReverse
	HandSetReserveTake
	HandSetReserveNext
	HandSetReservePrevious
)

// WearItem gives the slot for this class, or zero when it cannot wear the item.
type WearItem struct {
	Slot      int
	TwoHanded bool
}

// WearRule reads the item tables of the loaded game.
type WearRule func(mage bool, item ItemInstance) WearItem

func (w *World) SetWearRule(rule WearRule) { w.wearRule = rule }

const handCount = 2

// handSet is one hero's two sets: the mark of each hand's object, 0 for an
// empty hand. A set of two empty hands is no set.
type handSet struct {
	actor EntityID
	marks [2][handCount]uint32
}

// HandSetView is a set as it stands now.
type HandSetView struct {
	Weapon, Shield ItemInstance
	Recorded       bool
	// Ready: its objects are in the hero's hands or pack and he may hold them
	// together. Worn: his hands hold exactly them.
	Ready, Worn bool
}

func bareHand(v ItemInstance) bool { return v.Empty() || v.innateWeapon() }

func (w *World) handRow(id EntityID) (int, bool) {
	return slices.BinarySearchFunc(w.handSets, id, func(r handSet, id EntityID) int { return cmp.Compare(r.actor, id) })
}

func (w *World) handMarks(id EntityID) handSet {
	if k, ok := w.handRow(id); ok {
		return w.handSets[k]
	}
	return handSet{actor: id}
}

func (w *World) setHandMarks(row handSet) {
	k, found := w.handRow(row.actor)
	rows := slices.Clone(w.handSets)
	switch {
	case row.marks == [2][handCount]uint32{}:
		if found {
			rows = slices.Delete(rows, k, k+1)
		}
	case found:
		rows[k] = row
	default:
		rows = slices.Insert(rows, k, row)
	}
	w.handSets = rows
}

// HandSetActors are the units that hold a set, ascending.
func (w *World) HandSetActors() []EntityID {
	var ids []EntityID
	for _, r := range w.handSets {
		ids = append(ids, r.actor)
	}
	return ids
}

// markedItem is the object with mark m in actor i's hands or pack.
func (w *World) markedItem(i int, m uint32) (ItemInstance, bool) {
	for hand := range handCount {
		if v := w.equipment[i][hand]; v.kit == m {
			return v, true
		}
	}
	for _, s := range w.carried[i] {
		if s.kit == m && s.Count != 0 {
			return s.Instance(), true
		}
	}
	return ItemInstance{}, false
}

func (w *World) handsHold(i int, marks [handCount]uint32) bool {
	for hand, m := range marks {
		v := w.equipment[i][hand]
		if m == 0 && !bareHand(v) || m != 0 && v.kit != m {
			return false
		}
	}
	return true
}

func (w *World) wearTarget(i int, v ItemInstance) WearItem {
	if w.wearRule == nil || bareHand(v) {
		return WearItem{}
	}
	return w.wearRule(skillMage(w.entities[i]), v)
}

// HandSetFacts are unit id's sets as a script reads them: codes and flags.
func (w *World) HandSetFacts(id EntityID) [2]rules.HandSet {
	var out [2]rules.HandSet
	for set, v := range w.HandSets(id) {
		out[set] = v.facts()
	}
	return out
}

func (v HandSetView) facts() rules.HandSet {
	return rules.HandSet{Weapon: v.Weapon.Code, Shield: v.Shield.Code, Ready: v.Ready, Worn: v.Worn}
}

// HandSets are unit id's sets I and II.
func (w *World) HandSets(id EntityID) [2]HandSetView {
	var out [2]HandSetView
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return out
	}
	row := w.handMarks(id)
	for set := range out {
		out[set] = w.handSetView(i, row.marks[set])
	}
	return out
}

func (w *World) handSetView(i int, marks [handCount]uint32) HandSetView {
	v := HandSetView{Recorded: marks != [handCount]uint32{}}
	if !v.Recorded {
		return v
	}
	var found [handCount]ItemInstance
	v.Ready = true
	for hand, m := range marks {
		if m == 0 {
			continue
		}
		item, ok := w.markedItem(i, m)
		found[hand] = item
		if !ok || w.wearTarget(i, item).Slot != hand+1 {
			v.Ready = false
		}
	}
	if marks[0] != 0 && marks[1] != 0 && w.wearTarget(i, found[0]).TwoHanded {
		v.Ready = false
	}
	v.Weapon, v.Shield = found[0], found[1]
	v.Worn = v.Ready && w.handsHold(i, marks)
	return v
}

// MayHandSet is the right of a set order, checked again when it runs: the
// controlling player's own living hero, under a mod with the weapon decision.
func (w *World) MayHandSet(c Command) bool {
	if c.Kind != KindHandSet || w.rules.Decision(ruleWeapon).Decide == nil ||
		!w.HumanOwner(c.Player) || w.PlayerLeft(c.Player) {
		return false
	}
	action, set, hand := HandSetAction(c.X), int(c.Y), int(c.Spell)
	if action < HandSetRecord || action > HandSetReservePrevious || set < 1 || set > 2 || hand >= handCount {
		return false
	}
	i := indexOfEntity(w.entities, c.Entity)
	return i >= 0 && w.entities[i].Owner == c.Player && w.liveMainHero(&w.entities[i])
}

func (w *World) applyHandSet(c Command) {
	if w.wearRule == nil || !w.MayHandSet(c) {
		return
	}
	w.settleHandSets()
	i := indexOfEntity(w.entities, c.Entity)
	set, hand := int(c.Y)-1, int(c.Spell)
	row := w.handMarks(c.Entity)
	action := HandSetAction(c.X)
	switch action {
	case HandSetRecord:
		w.recordHands(i, set)
	case HandSetClear:
		w.clearHandSet(i, set)
	case HandSetTake, HandSetReserveTake:
		w.takeHandSet(i, set, action, nil)
	case HandSetSwap:
		next := 0
		if w.handSetView(i, row.marks[0]).Worn || row.marks[0] == [handCount]uint32{} {
			next = 1
		}
		w.takeHandSet(i, next, action, nil)
	case HandSetReverse:
		row.marks[0], row.marks[1] = row.marks[1], row.marks[0]
		w.setHandMarks(row)
	case HandSetNext, HandSetPrevious, HandSetReserveNext, HandSetReservePrevious:
		w.cycleHandSet(i, set, hand, action)
	}
}

func (w *World) newHandMark() uint32 {
	var last uint32
	for _, r := range w.handSets {
		for _, set := range r.marks {
			last = max(last, set[0], set[1])
		}
	}
	return last + 1
}

// markObject puts mark m on the item at, and on every view of its saved object.
func (w *World) markObject(at *ItemInstance, m uint32) {
	at.kit = m
	if at.ObjectID == 0 || w.savedObjects == nil {
		return
	}
	id := at.ObjectID
	w.savedObjects = w.savedObjects.Clone()
	w.eachItemValue(func(_ itemPlace, item *ItemInstance) {
		if item.ObjectID == id {
			item.kit = m
		}
	})
	if row := w.savedObjects.item(id); row != nil {
		row.Value.kit = m
	}
}

func (w *World) recordHands(i, set int) {
	row := w.handMarks(w.entities[i].ID)
	var marks [handCount]uint32
	for hand := range marks {
		v := &w.equipment[i][hand]
		if bareHand(*v) {
			continue
		}
		if v.kit == 0 {
			// The other set may hold the only reference to the highest mark.
			m := w.newHandMark()
			for _, taken := range marks {
				m = max(m, taken+1)
			}
			w.markObject(v, m)
		}
		marks[hand] = v.kit
	}
	row.marks[set] = marks
	w.setHandMarks(row)
	w.dropStrayMarks()
}

// The reserve skips the active set's weapon but can share its shield.
func (w *World) cycleHandSet(i, set, hand int, action HandSetAction) {
	step := 1
	if action == HandSetPrevious || action == HandSetReservePrevious {
		step = -1
	}
	reserve := action == HandSetReserveNext || action == HandSetReservePrevious
	row := w.handMarks(w.entities[i].ID)
	old := row.marks[set]
	includeHeld := !reserve || hand == 1
	if reserve {
		current, other := w.handSetView(i, old), w.handSetView(i, row.marks[1-set])
		if hand == 1 && old[0] == 0 || current.Worn && !other.Worn {
			return
		}
		if current.Recorded && other.Recorded && !other.Worn {
			includeHeld = true
		}
	}
	if hand == 1 && old[0] != 0 {
		if weapon, ok := w.markedItem(i, old[0]); ok && w.wearTarget(i, weapon).TwoHanded {
			return
		}
	}
	n := w.sourceMutationCopy(i)
	row.marks[set][hand] = 0
	n.setHandMarks(row)
	released := -1
	if m := old[hand]; m != 0 {
		var ok bool
		if released, ok = n.releaseMark(i, m); !ok {
			return
		}
	}
	// A place is -1 for none, 0 for the hand itself and k+1 for pack cell k.
	places := []int{-1}
	current := 0
	if worn := n.equipment[i][hand]; includeHeld && n.wearTarget(i, worn).Slot == hand+1 {
		places = append(places, 0)
		if old[hand] != 0 && released < 0 {
			current = 1
		}
	}
	for k, s := range n.carried[i] {
		if s.Count != 0 && n.wearTarget(i, s.ItemInstance).Slot == hand+1 {
			if k == released {
				current = len(places)
			}
			places = append(places, k+1)
		}
	}
	at := places[(current+step+len(places))%len(places)]
	var mark uint32
	switch {
	case at == 0:
		v := &n.equipment[i][hand]
		if v.kit == 0 {
			n.markObject(v, max(n.newHandMark(), old[0]+1, old[1]+1))
		}
		mark = v.kit
	case at > 0:
		k := at - 1
		if n.carried[i][k].Count > 1 {
			one, ok := n.takeCarriedObject(i, k, false)
			if !ok {
				return
			}
			if k, ok = n.addCarriedUnmerged(i, one); !ok {
				return
			}
		}
		v := &n.carried[i][k].ItemInstance
		if v.kit == 0 {
			n.markObject(v, max(n.newHandMark(), old[0]+1, old[1]+1))
		}
		mark = v.kit
	}
	row = n.handMarks(row.actor)
	row.marks[set][hand] = mark
	if hand == 0 && row.marks[set][1] != 0 {
		clear := reserve && mark == 0
		if mark != 0 {
			weapon, ok := n.markedItem(i, mark)
			clear = ok && n.wearTarget(i, weapon).TwoHanded
		}
		if clear {
			other := row.marks[set][1]
			row.marks[set][1] = 0
			n.setHandMarks(row)
			if _, ok := n.releaseMark(i, other); !ok {
				return
			}
		}
	}
	n.setHandMarks(row)
	if reserve && row.marks[set][0] != 0 && row.marks[1-set] == [handCount]uint32{} {
		n.recordHands(i, 1-set)
	} else {
		n.dropStrayMarks()
	}
	if n.savedMutationValid() {
		*w = n
	}
}

// clearHandSet empties a set and lets its objects rejoin their twins.
func (w *World) clearHandSet(i, set int) {
	n := w.sourceMutationCopy(i)
	row := n.handMarks(n.entities[i].ID)
	old := row.marks[set]
	row.marks[set] = [handCount]uint32{}
	n.setHandMarks(row)
	for _, m := range old {
		if _, ok := n.releaseMark(i, m); m != 0 && !ok {
			return
		}
	}
	if n.savedMutationValid() {
		*w = n
	}
}

// releaseMark takes mark m off actor i's object unless a set still names it,
// and returns the pack cell that holds it then, or -1. False means the pack
// could not be rearranged and the caller drops its copy of the World.
func (w *World) releaseMark(i int, m uint32) (int, bool) {
	k := slices.IndexFunc(w.carried[i], func(s ItemStack) bool { return s.kit == m && s.Count != 0 })
	if w.namedMarks()[m] {
		return k, true
	}
	if k < 0 {
		for hand := range handCount {
			if v := &w.equipment[i][hand]; v.kit == m {
				w.markObject(v, 0)
			}
		}
		return -1, true
	}
	w.markObject(&w.carried[i][k].ItemInstance, 0)
	return w.rejoinCell(i, k)
}

// rejoinCell puts pack cell k back into the stack of its twins, if it has one,
// and returns the cell that holds it then.
func (w *World) rejoinCell(i, k int) (int, bool) {
	freed := w.carried[i][k]
	joins := func(s ItemStack) bool {
		return s.Count != 0 && CanMergeItemValues(s.ItemInstance, freed.ItemInstance, w.SpellGame())
	}
	twin := false
	for j, s := range w.carried[i] {
		twin = twin || j != k && joins(s)
	}
	if !twin {
		return k, true
	}
	before := w.beginLoadMutation(i)
	taken, ok := w.takeCarriedObject(i, k, true)
	if !ok || !w.addCarried(i, taken) || !w.finishLoadMutation(i, before) {
		return 0, false
	}
	return slices.IndexFunc(w.carried[i], joins), true
}

func (w *World) namedMarks() map[uint32]bool {
	named := map[uint32]bool{}
	for _, r := range w.handSets {
		for _, set := range r.marks {
			named[set[0]], named[set[1]] = true, true
		}
	}
	delete(named, 0)
	return named
}

// dropStrayMarks takes off the marks no set names. A pack cell so freed joins
// its twins again, as after Clear.
func (w *World) dropStrayMarks() {
	named := w.namedMarks()
	var stray []uint32
	w.eachItemValue(func(_ itemPlace, item *ItemInstance) {
		if item.kit != 0 && !named[item.kit] {
			stray = append(stray, item.kit)
		}
	})
	if len(stray) == 0 {
		return
	}
	for _, m := range stray {
		for i := range w.entities {
			if _, held := w.markedItem(i, m); !held {
				continue
			}
			n := w.sourceMutationCopy(i)
			if _, ok := n.releaseMark(i, m); ok && n.savedMutationValid() {
				*w = n
			}
			break
		}
	}
	// The rest lies where no unit holds it. The registry is shared between
	// copies of a World.
	w.savedObjects = w.savedObjects.Clone()
	w.eachItemValue(func(_ itemPlace, item *ItemInstance) {
		if !named[item.kit] {
			item.kit = 0
		}
	})
}

// ForgetHandSets ends every set, as the way out of a mission does: the marks
// go and twins lie in one cell again.
func (w *World) ForgetHandSets() {
	if len(w.handSets) != 0 {
		w.handSets = nil
		w.dropStrayMarks()
	}
}

// ForgetHandMarks takes the marks off a carried pack and puts each freed cell
// back with its twins. Only things worn in a hand carry one, so the first
// game's merge rule answers for both games.
func ForgetHandMarks(stacks []ItemStack) []ItemStack {
	out := slices.Clone(stacks)
	for k := 0; k < len(out); k++ {
		if out[k].kit == 0 {
			continue
		}
		out[k].kit = 0
		for j := range out {
			if j != k && out[j].Count != 0 && SameUnit(out[j], out[k], UnitMerge) {
				out[j].Count += out[k].Count
				out = slices.Delete(out, k, k+1)
				k--
				break
			}
		}
	}
	return out
}

// HandMark is the number that sets a recorded object apart from its twins,
// zero for every other. A packet carries it beside the item.
func (i ItemInstance) HandMark() uint32 { return i.kit }

// WithHandMark is i marked as m.
func (i ItemInstance) WithHandMark(m uint32) ItemInstance {
	i.kit = m
	return i
}

// carriedUnit is the pack cell of item: the object with its mark before a twin,
// or -1.
func carriedUnit(stacks []ItemStack, item ItemInstance) int {
	found := -1
	for k := range stacks {
		if !SameUnit(item, stacks[k].Instance(), UnitDeal) {
			continue
		}
		if stacks[k].kit == item.kit {
			return k
		}
		if found < 0 {
			found = k
		}
	}
	return found
}

// settleHandSets empties each set that lost one of its objects: sold, dropped,
// given away or used up. A twin never takes its place.
func (w *World) settleHandSets() {
	if len(w.handSets) == 0 {
		return
	}
	lost := false
	for _, row := range slices.Clone(w.handSets) {
		i := indexOfEntity(w.entities, row.actor)
		changed := false
		for set, marks := range row.marks {
			for _, m := range marks {
				held := false
				if i >= 0 && m != 0 {
					_, held = w.markedItem(i, m)
				}
				if m != 0 && !held {
					row.marks[set], changed = [handCount]uint32{}, true
				}
			}
		}
		if changed {
			w.setHandMarks(row)
			lost = true
		}
	}
	if lost {
		w.dropStrayMarks()
	}
}

// HandWant is the pair a swap puts into a unit's hands and how the caller
// reads the hands and the pack.
type HandWant struct {
	Weapon, Shield ItemInstance
	// Same reports that the hand holds the wanted object, Pack its first pack
	// cell or -1, Wears that the unit may hold it in slot.
	Same  func(held, wanted ItemInstance) bool
	Pack  func(wanted ItemInstance) int
	Wears func(wanted ItemInstance, slot int) bool
	// FreeHand: the wanted weapon leaves the other hand free.
	FreeHand bool
}

const handStageShield, handStageDone = 1, 2

// HandStep is the next order of the one weapon swap, from the hands as they
// stand: the weapon first, then the other hand. stage starts at 0 and takes
// the returned value; false means the swap is finished or can go no further.
func HandStep(id EntityID, worn [EquipSlots]ItemInstance, want HandWant, stage int) (Command, int, bool) {
	var none Command
	w, shield := want.Weapon, want.Shield
	if stage == 0 {
		stage = handStageShield
		if !want.Same(worn[0], w) {
			if w.Empty() {
				return Unequip(id, 1), stage, true
			}
			at := want.Pack(w)
			if at < 0 || !want.Wears(w, 1) {
				return none, handStageDone, false
			}
			var displace EquipSlot
			if !worn[1].Empty() && (shield.Empty() || !want.Same(worn[1], shield) || !want.FreeHand) {
				displace = 2
			}
			return EquipDisplacing(id, ItemSlot(at), 1, displace), stage, true
		}
	}
	if stage != handStageShield || !want.Same(worn[0], w) {
		return none, handStageDone, false
	}
	if !shield.Empty() && want.Same(worn[1], shield) {
		return none, handStageDone, false
	}
	if !shield.Empty() && want.FreeHand && want.Wears(shield, 2) {
		if at := want.Pack(shield); at >= 0 {
			return Equip(id, ItemSlot(at), 2), handStageDone, true
		}
	}
	if !worn[1].Empty() {
		return Unequip(id, 2), handStageDone, true
	}
	return none, handStageDone, false
}

// A hand set changes both hands together. An automatic change must leave the hero standing.
func (w *World) takeHandSet(i, set int, action HandSetAction, check func(*World) bool) (taken, falls bool) {
	id := w.entities[i].ID
	row := w.handMarks(id)
	marks := row.marks[set]
	view := w.handSetView(i, marks)
	if !view.Ready || view.Worn {
		return view.Worn, false
	}
	n := w.sourceMutationCopy(i)
	if action == HandSetReserveTake && row.marks[1-set] == [handCount]uint32{} {
		n.recordHands(i, 1-set)
	}
	// His health is judged after the whole change, not between the hands.
	n.fallHeld = true
	want := HandWant{Weapon: view.Weapon, Shield: view.Shield,
		FreeHand: view.Weapon.Empty() || !w.wearTarget(i, view.Weapon).TwoHanded,
		Same: func(held, wanted ItemInstance) bool {
			return bareHand(held) && wanted.Empty() || !wanted.Empty() && held.kit == wanted.kit
		},
		Pack: func(wanted ItemInstance) int {
			return slices.IndexFunc(n.carried[i], func(s ItemStack) bool { return s.kit == wanted.kit && s.Count != 0 })
		},
		Wears: func(wanted ItemInstance, slot int) bool { return n.wearTarget(i, wanted).Slot == slot },
	}
	for stage := 0; stage != handStageDone; {
		cmd, next, ok := HandStep(id, n.equipment[i], want, stage)
		if !ok {
			break
		}
		stage = next
		if cmd.Kind == KindEquip {
			n.equip(i, int(cmd.X), int(cmd.Y), int(cmd.Spell))
		} else {
			n.unequip(i, int(cmd.X))
		}
	}
	if !n.handsHold(i, marks) {
		return false, false
	}
	if action == handSetAutomatic && !n.entities[i].InLife(LifeStanding) {
		return false, true
	}
	if check != nil && !check(&n) {
		return false, false
	}
	n.reclassAfterEquipment(i, false)
	if check != nil {
		// The unit and group passes still hold references into these slices.
		copy(w.entities, n.entities)
		n.entities = w.entities
		g := w.savedGroups
		copy(g.Orders, n.savedGroups.Orders)
		copy(g.Groups, n.savedGroups.Groups)
		n.savedGroups.Orders, n.savedGroups.Groups = g.Orders, g.Groups
	}
	n.fallHeld = w.fallHeld
	*w = n
	if !w.equipment[i][0].Empty() {
		w.spendStartingWeapon(id)
	}
	w.clearFelled(i)
	return true, false
}

const (
	handRuleBatch  = 4
	handRuleVisits = 16384
)

// Four idle fighters per step.
func (w *World) stepHandRule(r *stepRun) {
	if len(w.handSets) == 0 {
		return
	}
	w.settleHandSets()
	d := w.rules.Decision(ruleWeapon)
	if d.Decide == nil || w.wearRule == nil {
		return
	}
	var ids []EntityID
	for _, row := range w.handSets {
		i := indexOfEntity(w.entities, row.actor)
		if e := &w.entities[i]; w.liveMainHero(e) && !skillMage(*e) && !e.OffMap {
			ids = append(ids, row.actor)
		}
	}
	if len(ids) == 0 {
		return
	}
	first := int(w.tick%uint64((len(ids)+handRuleBatch-1)/handRuleBatch)) * handRuleBatch
	for _, id := range ids[first:min(first+handRuleBatch, len(ids))] {
		if w.ruleCalls[ruleWeapon] >= d.Calls {
			return
		}
		if t := w.weaponTurn; t != nil && t.skipped(id) {
			continue
		}
		ordered := r.claimed[id] || slices.ContainsFunc(r.cmds, func(c Command) bool { return c.Entity == id })
		if i := indexOfEntity(w.entities, id); i >= 0 && !ordered && !w.entities[i].HasAttackTarget && w.freeToChangeHands(i) {
			w.askWeapon(i, -1, w.weaponOptions(i), "idle")
		}
	}
}

// freeToChangeHands: the moment an automatic cast would act, and nothing that
// keeps a script from acting for the unit.
func (w *World) freeToChangeHands(i int) bool {
	e := &w.entities[i]
	return e.InLife(LifeStanding) && w.rom2ActivityMask().actorActive(e) && w.autoCastMoment(i) &&
		!w.scriptBarred(i) && !w.stoneCursed(i)
}

func (w *World) windsUpSpell(i int) bool {
	o := w.orderStateAt(i)
	return w.entities[i].AttackPhase == AttackCasting || o.charging() || o.scrollBegun()
}

func (w *World) weaponSight(i, enemy int) (int, bool) {
	hero := &w.entities[i]
	if enemy >= 0 && w.windsUpSpell(enemy) {
		return enemy, true
	}
	if 2*len(w.entities) > handRuleVisits {
		if d := w.rules.Decision(ruleWeapon); enemy < 0 && d.Reject != nil {
			d.Reject(rules.Event{Tick: w.tick, Hero: ruleUnit(hero)}, "weapon visit limit")
		}
		return enemy, false
	}
	named := enemy >= 0
	var sight autoChoiceSight
	foes, _ := w.foeCandidates(foeSweep{owner: hero.Owner, keep: func(ti int, t *Entity) bool {
		return ti != i && t.Alive() && t.OrdinaryTargetable() && (!named || w.windsUpSpell(ti)) && w.autoChoiceSees(i, ti, &sight)
	}})
	if named {
		return enemy, len(foes) != 0
	}
	var casting bool
	var distance uint8
	for _, ti := range foes {
		casting = casting || w.windsUpSpell(ti)
		if gap := w.targetEdgeDistance(*hero, w.entities[ti]); enemy < 0 || gap < distance {
			enemy, distance = ti, gap
		}
	}
	return enemy, casting
}

// SavedHandSet is one hand of one set as a save names it: the pack cell, or -1
// for the hand itself, and the mark, which a LOAD keeps so both Worlds agree.
type SavedHandSet struct {
	Actor     EntityID
	Set, Hand uint8
	Pack      int32
	Code      uint16
	Mark      uint32
}

// SavedHandSets names each set's objects by where they are.
func (w *World) SavedHandSets() []SavedHandSet {
	var out []SavedHandSet
	for _, row := range w.handSets {
		i := indexOfEntity(w.entities, row.actor)
		for set, marks := range row.marks {
			for hand, m := range marks {
				if i < 0 || m == 0 {
					continue
				}
				at := SavedHandSet{Actor: row.actor, Set: uint8(set), Hand: uint8(hand), Pack: -1, Mark: m}
				if v := w.equipment[i][hand]; v.kit == m {
					at.Code = v.Code
				} else if k := slices.IndexFunc(w.carried[i], func(s ItemStack) bool { return s.kit == m }); k >= 0 {
					at.Pack, at.Code = int32(k), w.carried[i][k].Code
				} else {
					continue
				}
				out = append(out, at)
			}
		}
	}
	return out
}

// SeatHandSets puts the sets of a save back on a loaded World. A row whose
// place no longer holds its item is dropped.
func (w *World) SeatHandSets(rows []SavedHandSet) error {
	for _, r := range rows {
		i := indexOfEntity(w.entities, r.Actor)
		if i < 0 || r.Set > 1 || r.Hand >= handCount || r.Pack < -1 || r.Mark == 0 {
			return fmt.Errorf("invalid weapon set row")
		}
		var v *ItemInstance
		if r.Pack < 0 {
			v = &w.equipment[i][r.Hand]
		} else if int(r.Pack) < len(w.carried[i]) {
			v = &w.carried[i][r.Pack].ItemInstance
		}
		if v == nil || v.Empty() || v.Code != r.Code {
			continue
		}
		if r.Pack >= 0 && w.carried[i][r.Pack].Count > 1 || v.kit != 0 && v.kit != r.Mark {
			return fmt.Errorf("weapon set names a stack or two objects")
		}
		w.markObject(v, r.Mark)
		row := w.handMarks(r.Actor)
		row.marks[r.Set][r.Hand] = v.kit
		w.setHandMarks(row)
	}
	return nil
}

const handRowLen, handMarkLen = 4 + 2*handCount*4, 1 + 3*4

// The section is the count of rows, the rows and then each marked item by its
// place; a mark-free, set-free World writes none.
func (w *World) appendHandSets(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	// Nothing is appended before the World is known to have something to
	// write: a caller's exact capacity must not be outgrown.
	rows := func() {
		b = le.AppendUint32(b, uint32(len(w.handSets)))
		for _, r := range w.handSets {
			b = le.AppendUint32(b, uint32(r.actor))
			for _, set := range r.marks {
				b = le.AppendUint32(le.AppendUint32(b, set[0]), set[1])
			}
		}
	}
	if len(w.handSets) != 0 {
		rows()
	}
	w.eachItemValue(func(at itemPlace, item *ItemInstance) {
		if item.kit != 0 {
			if len(b) == ws.at {
				rows()
			}
			b = le.AppendUint32(le.AppendUint32(le.AppendUint32(append(b, at.kind), at.a), at.b), item.kit)
		}
	})
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, handSetFormVersion)
}

func (w *World) unmarshalHandSets(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed weapon set section") }
	env, ok := readWrapper(data, handSetFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) < 4 {
		return fail()
	}
	le := binary.LittleEndian
	n := int(le.Uint32(s))
	s = s[4:]
	if n > len(s)/handRowLen || (len(s)-n*handRowLen)%handMarkLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	var rows []handSet
	for range n {
		r := handSet{actor: EntityID(le.Uint32(s))}
		for set := range r.marks {
			r.marks[set] = [handCount]uint32{le.Uint32(s[4+8*set:]), le.Uint32(s[8+8*set:])}
		}
		s = s[handRowLen:]
		if indexOfEntity(next.entities, r.actor) < 0 || len(rows) != 0 && rows[len(rows)-1].actor >= r.actor ||
			r.marks == [2][handCount]uint32{} {
			return fail()
		}
		rows = append(rows, r)
	}
	next.handSets = rows
	// The marks stand in the walk's order, so one out of order, named twice or
	// without an item is left over.
	next.eachItemValue(func(at itemPlace, item *ItemInstance) {
		if len(s) != 0 && at == (itemPlace{s[0], le.Uint32(s[1:]), le.Uint32(s[5:])}) {
			item.kit, s = le.Uint32(s[9:]), s[handMarkLen:]
		}
	})
	if len(s) != 0 || !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}

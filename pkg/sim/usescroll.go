package sim

import (
	"cmp"
	"slices"
	"sort"

	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
)

// ScrollCast owns a detached single item from admission until release or refund.
// Armed UI state owns no item. The original slot and complete instance survive
// native saves; no learned-spell bit or mana balance substitutes for the item.
type ScrollCast struct {
	Caster, Target  EntityID
	X, Y            int32
	Index           uint32
	AtCell, Started bool
	// Queued marks a scroll that waits as the caster's next order behind the
	// cast in progress. It sorts after the caster's other record and owns
	// no order until the cast and its recovery end.
	Queued bool
	// Held marks a waiting scroll read while the cast ahead of it had
	// started: it sits in the reader's scroll pointer, which that cast's
	// release clears (AI-1273, AI-1274, R2-ENGINE-3587).
	Held          bool `json:",omitempty"`
	BeforeRestore bool `json:",omitempty"`
	// Spent marks a cast whose scroll that release destroyed: it owns no
	// item, returns none, and pays its spell's mana when it starts.
	Spent bool `json:",omitempty"`
	// FanPrepared marks a Prismatic Spray scroll whose ray fan was already
	// selected and queued at admission, before wind-up (MAGIC-487, R2-ENGINE-2236).
	FanPrepared bool `json:",omitempty"`
	Remaining   uint8
	Item        ItemInstance
	Reservation uint64
}

// unbound is c with its item by value, outside the object registry.
func (c ScrollCast) unbound() ScrollCast {
	c.Item, c.Reservation = c.Item.Clone(), 0
	c.Item.ObjectID = 0
	return c
}

func (w *World) ScrollCasts() []ScrollCast {
	out := append([]ScrollCast(nil), w.scrollCasts...)
	for i := range out {
		out[i].Item = out[i].Item.Clone()
	}
	return out
}

// BookScroll is one carried scroll as the book lists it: its spell, its pack
// cell and the item.
type BookScroll struct {
	Spell uint16
	Index int
	Item  ItemInstance
}

// BookScrolls is the first carried scroll of each spell, in pack order, for a
// World whose book lists scrolls; otherwise nothing. The cell a scroll fills
// is its spell's.
func (w *World) BookScrolls(id EntityID) []BookScroll {
	i := indexOfEntity(w.entities, id)
	if !w.game.bookListsScrolls || i < 0 {
		return nil
	}
	var out []BookScroll
	for index, st := range w.carried[i] {
		if st.Kind != 4 {
			continue
		}
		item := st.Instance()
		spell, _, ok := ScrollSpell(item)
		if ok && !slices.ContainsFunc(out, func(b BookScroll) bool { return b.Spell == spell }) {
			out = append(out, BookScroll{Spell: spell, Index: index, Item: item})
		}
	}
	return out
}

// scrollIndex is the caster's scroll cast in progress; a queued scroll is not
// one.
func (w *World) scrollIndex(id EntityID) (int, bool) {
	i := sort.Search(len(w.scrollCasts), func(i int) bool { return w.scrollCasts[i].Caster >= id })
	return i, i < len(w.scrollCasts) && w.scrollCasts[i].Caster == id && !w.scrollCasts[i].Queued
}

// queuedScrollIndex is the caster's waiting scroll, which follows its scroll
// in progress.
func (w *World) queuedScrollIndex(id EntityID) (int, bool) {
	i := sort.Search(len(w.scrollCasts), func(i int) bool { return w.scrollCasts[i].Caster >= id })
	for ; i < len(w.scrollCasts) && w.scrollCasts[i].Caster == id; i++ {
		if w.scrollCasts[i].Queued {
			return i, true
		}
	}
	return i, false
}

// scrollOrder sorts scroll casts by caster, a caster's queued scroll last.
func scrollOrder(a, b ScrollCast) int {
	if c := cmp.Compare(a.Caster, b.Caster); c != 0 {
		return c
	}
	if a.Queued != b.Queued {
		if a.Queued {
			return 1
		}
		return -1
	}
	return 0
}

// ScrollPower is an item power word as the signed word (Spray count, Poison,
// durations) and as its low byte (reach, other figures).
type ScrollPower struct{ Signed, Byte int32 }

func scrollPowerOf(word uint16) ScrollPower {
	return ScrollPower{Signed: int32(int16(word)), Byte: int32(uint8(word))}
}

func scrollKind(item ItemInstance) bool {
	return item.Kind == 4 && item.Code>>8&15 == 14 && item.Price >= 0 && len(item.Effects) <= 64
}

func itemCastSpell(item ItemInstance) (uint16, ScrollPower, bool) {
	if item.Price < 0 || len(item.Effects) == 0 || len(item.Effects) > 64 || item.Effects[0].Kind != ItemEffectCast {
		return 0, ScrollPower{}, false
	}
	e := item.Effects[0]
	id := uint16(uint8(shopstock.OperandLow(e.Operand)))
	return id, scrollPowerOf(shopstock.OperandHigh(e.Operand)), id != 0
}

func ScrollSpell(item ItemInstance) (uint16, ScrollPower, bool) {
	if !scrollKind(item) {
		return 0, ScrollPower{}, false
	}
	return itemCastSpell(item)
}

// ScrollAim is the spell the pack window arms for a scroll: its last one, where
// the cast reads the first effect alone (ITEM-394, R2-ENGINE-4707).
func ScrollAim(item ItemInstance) (uint16, bool) {
	for i := len(item.Effects) - 1; i >= 0 && scrollKind(item); i-- {
		if e := item.Effects[i]; e.Kind == ItemEffectCast {
			id := uint16(uint8(shopstock.OperandLow(e.Operand)))
			return id, id != 0
		}
	}
	return 0, false
}

// itemCastAdmits is the item-cast arm's test before the first effect is read:
// a well-formed item of any class (AI-617, ITEM-259, R2-ENGINE-4318). The
// pack window offers scrolls alone (ScrollAim).
func itemCastAdmits(item ItemInstance) bool { return item.Price >= 0 && len(item.Effects) <= 64 }

func (r SpellRule) scrollAtCell() bool {
	return !r.TargetsUnit || r.runsArm(spiritArm)
}

func (w *World) beginScroll(ci, index int, target EntityID, x, y int32, atCell bool) bool {
	if ci < 0 || ci >= len(w.entities) || index < 0 || index >= len(w.carried[ci]) {
		return false
	}
	e := w.entities[ci]
	r := castRequest{issuer: castScroll, caster: ci, aim: castAim{target: target, x: x, y: y, atCell: atCell}}
	if !e.Living() || e.OffMap {
		return false
	}
	if !w.sourceMutationReady(ci) {
		return false
	}
	item := w.carried[ci][index].Instance()
	// ITEM-259, AI-617, R2-ENGINE-2259, R2-ENGINE-4318: the scroll arm takes
	// one unit from the pack before testing the first effect; an empty list or
	// another first kind ends the arm with no cast started and no return. The
	// arm tests no item class (a bag weapon with castSpell first casts).
	if !itemCastAdmits(item) {
		return false
	}
	if len(item.Effects) == 0 || item.Effects[0].Kind != ItemEffectCast {
		if w.consumeCarriedUnit(ci, index) {
			w.noteItemUsed(ci, &item, 0)
		}
		return false
	}
	id, _, ok := itemCastSpell(item)
	r.spell = uint32(id)
	rule, found := w.findSpell(uint32(id))
	if !ok || !found || !spellApplicable(rule) {
		return false
	}
	if !atCell {
		if at, held := w.heldCorpseCell(target, int64(id)); held {
			target, x, y, atCell = 0, at.X, at.Y, true
			r.aim = castAim{x: x, y: y, atCell: true}
		}
	}
	if atCell {
		if !rule.scrollAtCell() {
			return false
		}
		if _, ok := cellIndexIn(w.bounds, x, y); !ok {
			return false
		}
	} else {
		ti := indexOfEntity(w.entities, target)
		if ti < 0 || !w.spellOrderable(w.entities[ti], rule) || w.entities[ti].OffMap {
			return false
		}
		x, y = w.entities[ti].X, w.entities[ti].Y
	}
	live, spent := w, item
	if w.savedObjects != nil {
		n := w.sourceMutationCopy(ci)
		w = &n
	}
	var reservation uint64
	if item.ObjectID != 0 {
		before := w.beginLoadMutation(ci)
		taken, ok := w.takeCarriedObject(ci, index, false)
		if !ok || !w.finishLoadMutation(ci, before) {
			return false
		}
		var err error
		reservation, err = w.savedObjects.ReserveExternal(taken.ObjectID)
		if err != nil {
			return false
		}
		item = taken.Instance()
	} else if !w.consumeCarriedUnit(ci, index) {
		return false
	}
	// A read before the caster's scroll cast starts takes its place where the
	// profile says so; the first scroll has left the pack and is lost
	// (R2-ENGINE-3587).
	if k, ok := w.scrollIndex(e.ID); ok && w.game.scrollReplacesUnstarted && !w.orderStateAt(ci).scrollBegun() {
		if !w.destroyScroll(k) {
			return false
		}
	}
	w.dropWaitingCast(ci)
	_, waiting := w.queuedScrollIndex(e.ID)
	queued := w.castOwned(r) || waiting
	c := newScrollCast(e.ID, target, x, y, atCell, item)
	c.Index, c.Reservation, c.Queued = uint32(index), reservation, queued
	c.Held = queued && w.orderStateAt(ci).scrollBegun()
	if c.Held {
		c.BeforeRestore = true
		w.spendScroll(w.orderStateAt(ci).scrollAt)
	}
	if queued {
		// A third scroll replaces the waiting one. A scroll the pointer held
		// is lost, a spent one owns no item; any other returns its item.
		if old, ok := w.queuedScrollIndex(e.ID); ok && !w.dropWaitingScroll(ci, old) {
			return false
		}
	} else {
		w.armScroll(ci, r, c, rule)
	}
	w.insertScroll(c)
	if !w.savedMutationValid() {
		return false
	}
	if w != live {
		*live = *w
	}
	live.noteItemUsed(ci, &spent, 0)
	return true
}

func newScrollCast(caster, target EntityID, x, y int32, atCell bool, item ItemInstance) ScrollCast {
	if atCell {
		target = 0
	}
	return ScrollCast{Caster: caster, Target: target, X: x, Y: y, AtCell: atCell, Item: item.Clone()}
}

func (w *World) insertScroll(c ScrollCast) {
	k, _ := slices.BinarySearchFunc(w.scrollCasts, c, scrollOrder)
	w.scrollCasts = slices.Insert(w.scrollCasts, k, c)
}

// armScroll gives the caster the order a scroll cast runs under: the pending
// scroll, beside a loaded strike or alone, and the walk into reach or the
// stand. It serves a scroll used now and a queued scroll whose turn came.
func (w *World) armScroll(ci int, r castRequest, c ScrollCast, rule SpellRule) {
	if w.castStrikeWaits(r, "") {
		w.entities[ci].releaseBetweenCycles(PendingScroll)
	} else {
		w.entities[ci].clearAttack()
	}
	w.clearOrder(ci)
	// A caster out of reach walks into it through the builder a book cast's
	// approach uses; a caster in reach gets no move order (it stands and casts).
	reached := w.scrollReaches(ci, c, rule)
	if !reached {
		w.armCastApproach(ci, &bookCast{Retained: true, X: c.X, Y: c.Y}, 0, false)
	} else {
		w.commandGroup([]int{ci}, orderNone, cell{})
		w.acquireInPlace(ci)
		w.syncSavedActorCommand(ci)
		w.syncSavedPost(ci)
	}
	w.entities[ci].PendingOrder = PendingOrder{Kind: PendingScroll}
	// A queued scroll was read behind the cast that has just ended, so this
	// step installs it.
	w.entities[ci].PendingOrder.RowAdmitted = c.Queued && reached && w.pendingOrderReady(ci)
}

// scrollReaches reports the caster in reach of scroll cast c's aim.
func (w *World) scrollReaches(ci int, c ScrollCast, rule SpellRule) bool {
	_, power, _ := itemCastSpell(c.Item)
	return w.scrollInReach(w.entities[ci], c, spellRangeOf(w.rules, rule, power.Byte, rangeCast))
}

// dropWaitingScroll removes the caster's waiting scroll at k for a scroll
// read after it: a held scroll is destroyed, a spent one leaves nothing, and
// any other returns its item (AI-1273, AI-1274).
func (w *World) dropWaitingScroll(ci, k int) bool {
	if !w.scrollCasts[k].Held {
		return w.refundScroll(ci, k)
	}
	return w.destroyScroll(k)
}

// dropQueuedScroll ends the scroll that waits behind the cast unit ci runs, for
// a book cast ordered after it: the last order stands (AI-356, R2-ENGINE-541).
func (w *World) dropQueuedScroll(ci int) bool {
	k, ok := w.queuedScrollIndex(w.entities[ci].ID)
	switch {
	case !ok:
		return true
	case w.scrollCasts[k].Held:
		return w.destroyScroll(k)
	}
	return w.cancelScrollAt(ci, k)
}

// destroyScroll ends scroll cast k and the item it owns; the record stays
// when the item cannot be retired.
func (w *World) destroyScroll(k int) bool {
	if !w.retireSessionObject(w.scrollCasts[k].Item, w.scrollCasts[k].Reservation) {
		return false
	}
	w.scrollCasts = append(w.scrollCasts[:k], w.scrollCasts[k+1:]...)
	return true
}

// spendHeldScroll is a scroll cast's release clearing the reader's scroll
// pointer: the waiting scroll it holds is destroyed and its cast is spent.
func (w *World) spendHeldScroll(id EntityID) {
	k, ok := w.queuedScrollIndex(id)
	if !ok || !w.scrollCasts[k].Held {
		return
	}
	w.spendScroll(k)
}

// loseScroll is a weapon spell's release taking the caster's scroll pointer:
// the scroll read in the wind-up is lost, and its cast starts later, spent
// (MAGIC-896).
func (w *World) loseScroll(ci int) {
	if s := w.orderStateAt(ci); s.scroll != scrollNone {
		w.spendScroll(s.scrollAt)
	}
}

func (w *World) spendScroll(k int) {
	c := &w.scrollCasts[k]
	if !w.retireSessionObject(c.Item, c.Reservation) {
		return
	}
	c.BeforeRestore, c.Held, c.Spent, c.Item.ObjectID, c.Reservation = false, false, true, 0, 0
}

func (w *World) cancelScroll(ci int) bool {
	k, ok := w.scrollIndex(w.entities[ci].ID)
	if !ok {
		return true
	}
	return w.cancelScrollAt(ci, k)
}

// returnScroll ends a kept member's scroll casts at the mission's end. A wind-up
// spends its scroll and any held one; a waiting one returns to the pack, as the
// original does only on a matching last Spell (PARTY-M100-034), and so does one
// queued behind another cast.
func (w *World) returnScroll(ci int) bool {
	if s := w.orderStateAt(ci); s.scrollBegun() {
		w.spendScroll(s.scrollAt)
		w.spendHeldScroll(w.entities[ci].ID)
	}
	return w.cancelScroll(ci) && w.dropQueuedScroll(ci)
}

// forfeitScroll ends the scroll cast of a reader whose scroll has no pack to go
// back to: the scroll is lost, so that a SAVE names no missing target
// (DIV-3310). A World still without its derivation keeps the cast, since the
// scroll may go back once it has one.
func (w *World) forfeitScroll(ci int) bool {
	s := w.orderStateAt(ci)
	if s.scroll == scrollNone || w.entities[ci].ActorLoad.Source.Class == 2 && w.sourceDerive == nil {
		return false
	}
	k := s.scrollAt
	if !w.destroyScroll(k) {
		// The scroll's saved row is gone; the cast alone is left.
		w.scrollCasts = append(w.scrollCasts[:k], w.scrollCasts[k+1:]...)
	}
	w.clearOrder(ci)
	if w.entities[ci].PendingOrder.Kind == PendingScroll {
		w.entities[ci].PendingOrder = PendingOrder{}
	}
	return true
}

func (w *World) cancelScrollAt(ci, k int) bool {
	if !w.sourceMutationReady(ci) || !w.hasActorContainer(ci) {
		return false
	}
	if w.savedObjects != nil || w.entities[ci].ActorLoad.Source.Class != 0 {
		n := w.sourceMutationCopy(ci)
		if !n.refundScroll(ci, k) || !n.savedMutationValid() {
			return false
		}
		*w = n
		return true
	}
	return w.refundScroll(ci, k)
}

func (w *World) refundScroll(ci, k int) bool {
	c := w.scrollCasts[k]
	if c.Started {
		if q, ok := w.queuedScrollIndex(c.Caster); ok && w.scrollCasts[q].Held {
			next := w.scrollCasts[q]
			first, _, _ := itemCastSpell(c.Item)
			second, _, _ := itemCastSpell(next.Item)
			if next.BeforeRestore && first == second {
				if !w.refundScroll(ci, q) {
					return false
				}
			} else {
				w.spendHeldScroll(c.Caster)
			}
		}
	}
	if c.Spent && c.Queued {
		w.scrollCasts = append(w.scrollCasts[:k], w.scrollCasts[k+1:]...)
		return true
	}
	// A caster killed in the wind-up gets the scroll back, also after its rays
	// left (MAGIC-853, R2-ENGINE-5482); a living one would cast them free.
	if c.Spent || c.FanPrepared && w.entities[ci].Living() {
		if !w.destroyScroll(k) {
			return false
		}
	} else {
		before := w.beginLoadMutation(ci)
		w.scrollCasts = append(w.scrollCasts[:k], w.scrollCasts[k+1:]...)
		if c.Item.ObjectID != 0 {
			row := w.savedObjects.item(c.Item.ObjectID)
			if row == nil || !w.savedObjects.HasRoot(row.ID, SavedObjectOwner{Kind: SavedOwnerSession, SessionHandle: c.Reservation}) {
				return false
			}
			if _, err := w.savedObjects.ImportExternal(c.Reservation, StackItem(c.Item, 1)); err != nil {
				return false
			}
		}
		if !w.addCarried(ci, StackItem(c.Item, 1)) || !w.finishLoadMutation(ci, before) {
			return false
		}
		if c.Queued {
			// A waiting scroll owns no order: the cast in progress keeps its own.
			return true
		}
	}
	w.clearOrder(ci)
	if w.entities[ci].PendingOrder.Kind == PendingScroll {
		w.entities[ci].PendingOrder = PendingOrder{}
	}
	return true
}

// stepScrollCasts advances each scroll cast of unit id and reports a release.
func (w *World) stepScrollCasts(id EntityID, obs *castObs) (released bool) {
	for k := 0; k < len(w.scrollCasts); {
		c := &w.scrollCasts[k]
		if c.Caster != id {
			k++
			continue
		}
		ci := indexOfEntity(w.entities, c.Caster)
		if ci < 0 {
			if !w.destroyScroll(k) {
				k++
			}
			continue
		}
		id, power, _ := itemCastSpell(c.Item)
		rule, exists := w.findSpell(uint32(id))
		if !exists || !w.entities[ci].Living() || w.entities[ci].OffMap {
			if !w.cancelScrollAt(ci, k) {
				k++
			}
			continue
		}
		if !c.AtCell && !c.FanPrepared {
			ti := indexOfEntity(w.entities, c.Target)
			// A scroll read by hand goes on as a book cast does (MAGIC-949).
			if ti < 0 || !w.walksToCast(w.entities[ci]) && (!w.spellActsOn(w.entities[ti], rule) || w.entities[ti].OffMap) {
				if !w.cancelScrollAt(ci, k) {
					k++
				}
				continue
			}
			c.X, c.Y = w.entities[ti].X, w.entities[ti].Y
		}
		if c.Queued {
			c.BeforeRestore = false
			// The waiting scroll starts once the cast in progress and its
			// recovery have ended.
			if !w.castHolds(ci, waitCastAction) && !w.admission(ci).waits(executeCast) {
				w.armScroll(ci, castRequest{issuer: castScroll, caster: ci}, *c, rule)
				c.Queued, c.Held = false, false
			}
			k++
			continue
		}
		e := &w.entities[ci]
		// installed: the step before this one tested the reach, installed the
		// cast and did nothing else (AI-489, R2-ENGINE-543).
		installed := false
		if e.PendingOrder.Kind == PendingScroll {
			if e.PendingOrder.Stored || !w.pendingOrderReady(ci) || w.admission(ci).waits(executeCast) {
				k++
				continue
			}
			installed = e.PendingOrder.RowAdmitted
			if !installed && w.scrollReaches(ci, *c, rule) {
				e.PendingOrder.RowAdmitted = true
				k++
				continue
			}
			e.clearActiveAttack()
			e.PendingOrder = PendingOrder{}
			e.Retreat = RetreatContinuation{}
		}
		if w.admission(ci).waits(executeCast) {
			if c.Started {
				w.holdWaitingStart(obs, c.Caster)
			}
			k++
			continue
		}
		if !c.Started {
			if !installed && !w.scrollReaches(ci, *c, rule) {
				if !e.HasTarget {
					// A prior search gave up. Preserve the item on this authored
					// failure boundary rather than inventing original destruction.
					if c.Remaining != 0 {
						if !w.cancelScrollAt(ci, k) {
							k++
						}
						continue
					}
					c.Remaining = 1
				}
				if !e.HasTarget || e.TargetX != c.X || e.TargetY != c.Y {
					w.routes[ci] = nil
					e.TargetX, e.TargetY, e.HasTarget = c.X, c.Y, true
				}
				k++
				continue
			}
			if e.Transit != 0 || w.orderState(e).recoveryWaiting() {
				k++
				continue
			}
			if !installed {
				w.clearOrder(ci)
				c.Remaining = 0
				e.PendingOrder = PendingOrder{Kind: PendingScroll}
				e.PendingOrder.RowAdmitted = w.pendingOrderReady(ci)
				k++
				continue
			}
			// A spent cast is admitted with an empty scroll pointer: a mage
			// pays the spell's mana, and one short of it is refused (MAGIC-317,
			// MAGIC-TELEPORT-366, AI-1274).
			if c.Spent {
				if !bookAffords(*e, rule) {
					if !w.cancelScrollAt(ci, k) {
						k++
					}
					continue
				}
				debitBook(e, rule)
			}
			// The walk ends as the book cast's does: the member stands.
			w.standCaster(ci, bookCast{})
			e = &w.entities[ci]
			c.Started, c.Remaining = true, castWindupTicks(*e)
			w.holdSpell(e.ID, 0)
			w.noteCastAt(e.ID, c.Target, c.AtCell)
			if c.AtCell && w.presentedAtAdmission(rule) {
				obs.recordAdmission(w, ci, 0, true, rule, c.X, c.Y)
			}
			atCell := c.AtCell || indexOfEntity(w.entities, c.Target) < 0
			w.turnToCastAim(ci, c.Target, atCell, c.X, c.Y)
			w.admitScrollUse(ci, k, rule, power.Signed)
			obs.holdStart(e.ID)
			k++
			continue
		}
		if e.Turning() {
			w.admitScrollUse(ci, k, rule, power.Signed)
			obs.holdStart(e.ID)
			k++
			continue
		}
		if c.Remaining == castWindupTicks(*e) {
			w.startSpellAction(ci)
			if laidAtInstall(rule) && !c.FanPrepared {
				w.admitScrollUse(ci, k, rule, power.Signed)
			}
		}
		if c.Remaining > 0 {
			c.Remaining--
		}
		if c.Remaining > 0 {
			k++
			continue
		}
		// Commit before effect callbacks: damage/Control Spirit can change
		// actor storage. An ineffective completed cast still consumes its item.
		state := *c
		if !w.destroyScroll(k) {
			// A failed reservation transaction has not completed the cast.
			// Keep a valid retry phase without running effect callbacks.
			c.Remaining = 1
			k++
			continue
		}
		w.releaseScroll(ci, state, rule, power.Signed, obs)
		w.spendHeldScroll(state.Caster)
		ci = indexOfEntity(w.entities, state.Caster)
		if ci >= 0 && w.entities[ci].Alive() {
			w.entities[ci].CastWait = uint16(w.castRecoveryTicks(ci, originScroll, rule))
		}
		released = true
	}
	return released
}

// admitScrollUse picks the victims of a scroll's Prismatic Spray at the cast's
// admission, before its wind-up is counted, on the tick a book cast pays
// (paymentWaits; MAGIC-487, R2-ENGINE-2236).
func (w *World) admitScrollUse(ci, k int, rule SpellRule, power int32) {
	c, id := &w.scrollCasts[k], w.entities[ci].ID
	if c.FanPrepared || w.motionActive(id) || w.turnHeldNextTick(ci) {
		return
	}
	w.castStartHiding(id, c.Target, c.AtCell)
	if !laidAtInstall(rule) || c.AtCell {
		return
	}
	if ti := indexOfEntity(w.entities, c.Target); ti >= 0 {
		w.admitPrismaticFan(ci, ti, rule, power, true)
		w.scrollCasts[k].FanPrepared = true
	}
}

func (w *World) releaseScroll(ci int, c ScrollCast, rule SpellRule, power int32, obs *castObs) {
	rule.itemCast = true
	a := w.entities[ci]
	arm := spellArmOf(rule.arm())
	if c.AtCell && !arm.controlSpirit {
		applied := false
		if arm.teleport {
			applied = true
			if !w.presentedAtAdmission(rule) {
				obs.recordAt(w, ci, rule, c.X, c.Y)
			}
			if !w.runeStopsCast(ci, rule) {
				w.teleportUnit(ci, c.X, c.Y, obs)
			}
		} else if rule.Area {
			applied = w.layArea(areaAim{}, rule, uint16(power), a.ID, true, a.X, a.Y, c.X, c.Y, obs)
		} else {
			applied = rule.Delivery == 2 && !arm.prismatic // a missile at a unit that left
		}
		if applied {
			w.markSpellEffect(ci, rule.ID)
			if !arm.teleport {
				obs.recordAt(w, ci, rule, c.X, c.Y)
			}
		}
		return
	}
	if arm.prismatic && c.FanPrepared {
		w.markSpellEffect(ci, rule.ID)
		return
	}
	ti := indexOfEntity(w.entities, c.Target)
	x, y := c.X, c.Y
	if !c.AtCell {
		if ti < 0 {
			return
		}
		x, y = w.unitAimCell(&w.entities[ti])
	}
	if arm.controlSpirit {
		corpse := w.controlSpiritCorpseAt(x, y)
		if corpse < 0 {
			return
		}
		if consumed, _ := w.raiseCorpse(ci, corpse, false); consumed {
			w.finishControlSpiritCast(a.ID, rule, a.X, a.Y, obs)
		}
		return
	}
	if !w.spellReleasesAt(w.entities[ti], rule) || w.pointEffectRefusal(ci, ti, rule, power) != "" {
		return
	}
	victims, applied := w.landCast(castSource{ci: ci, caster: a.ID, hasCaster: true, fromX: a.X, fromY: a.Y,
		aim: areaAim{Target: c.Target, Has: true}}, rule, power, ti, x, y, obs)
	applied = applied && (rule.Area || !arm.prismatic || len(victims) != 0)
	ci, ti = indexOfEntity(w.entities, a.ID), indexOfEntity(w.entities, c.Target)
	if applied && ci >= 0 {
		w.markSpellEffect(ci, rule.ID)
		if ti >= 0 {
			if rule.Delivery != 2 {
				w.markSpellEffect(ti, rule.ID)
			}
			obs.recordFrom(w, ci, ti, rule, false, a.X, a.Y)
		}
		obs.recordVictims(victims)
	}
}

// scrollInReach is the reach gate of a scroll cast: the unit gate of
// withinCastReach for a unit target, the whole-cell maximum axis to a cell.
func (w *World) scrollInReach(caster Entity, c ScrollCast, reach int64) bool {
	if !c.AtCell {
		if ti := indexOfEntity(w.entities, c.Target); ti >= 0 {
			return w.withinCastReach(&caster, &w.entities[ti], reach, reachOrder)
		}
	}
	return cellOf(&caster).chebyshevTo(cell{x: c.X, y: c.Y}) <= reach
}

// ScrollCharacteristics reads the power byte for every figure (TEXT-117).
func ScrollCharacteristics(game rules.SpellGame, r Rules, rule SpellRule, power ScrollPower) SpellCharacteristics {
	return SpellCharacteristicsAtPower(game, r, rule, power.Byte)
}

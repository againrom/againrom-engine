package sim

import (
	"math"
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
)

// usePotion shares the base Item application boundary, not the spellbook:
// ITEM-EQUIP-006 refuses health <= 0 before applying any ordered effect.
// Unsupported payloads are refused as a whole before either item or actor
// changes. ITEM-USE-113 consumes capped, class-inapplicable and empty uses, and
// a negative stat value lowers the stat with no floor (R2-ENGINE-4560,
// R2-ENGINE-4562).
func (w *World) usePotion(i, index int) bool {
	if i < 0 || i >= len(w.entities) || !w.entities[i].Living() || w.entities[i].OffMap || index < 0 || index >= len(w.carried[i]) {
		return false
	}
	item := w.carried[i][index].Instance()
	if !UsablePotion(item) && !UsableScroll(item) {
		return false
	}
	if !w.sourceMutationReady(i) {
		return false
	}
	hp := w.entities[i].HP
	if w.savedObjects != nil || w.entities[i].ActorLoad.Source.Class == 2 {
		n := w.sourceMutationCopy(i)
		if !n.applyPotion(i, index, item) || !n.savedMutationValid() {
			return false
		}
		*w = n
	} else if !w.applyPotion(i, index, item) {
		return false
	}
	// The use is an equip of the pack element (UNIT-362).
	w.storeInsertIndex(i, uint32(index))
	w.noteItemUsed(i, &item, max(int64(w.entities[i].HP)-int64(hp), 0))
	w.clearFelled(i)
	return true
}

func (w *World) applyPotion(i, index int, item ItemInstance) bool {
	w.deriveAuthored(i)
	for _, effect := range item.Effects {
		e := &w.entities[i]
		mode := EffectMode(effect.Mode)
		if effectIsTimed(mode) {
			if !w.attachPotion(i, effect, potionRouteOf(*e)) {
				return false
			}
			continue
		}
		if mode == 0 {
			mode = EffectSingleUse
		}
		amount := ItemEffectScalar(effect)
		if mode == EffectCharges {
			if statKind, ok := itemStatEffectKind(effect.Kind); ok {
				if _, ok := w.applyEffectDeltaMode(i, statKind, amount, EffectCharges, 0, true); !ok && e.ActorLoad.Source.Class != 0 {
					return false
				}
				continue
			}
		}
		if !w.applyPermanentPotion(i, effect.Kind, amount) {
			return false
		}
	}
	w.entities[i].refreshExperienceValue()
	return w.consumeCarriedUnit(i, index)
}

func (w *World) ChangeStat(id EntityID, slot int, amount int32) bool {
	kind := slices.IndexFunc(wornEffects[:], func(r WornEffect) bool { return r.Field == WornStat && r.Slot == slot })
	i := indexOfEntity(w.entities, id)
	if kind < 0 || i < 0 || !w.entities[i].Alive() {
		return false
	}
	w.deriveAuthored(i)
	if !w.applyPermanentPotion(i, uint8(kind), amount) {
		return false
	}
	w.entities[i].refreshExperienceValue()
	return true
}

func (w *World) applyPermanentPotion(i int, kind uint8, amount int32) bool {
	e := &w.entities[i]
	row := WornEffectOf(kind)
	if row.DirectPool() {
		return w.applyUntimedPotionPool(i, kind, amount)
	}
	if e.ActorLoad.Source.Class == 2 {
		return w.sourcePotion(i, kind, amount)
	}
	if row.Field == WornStat {
		slot := row.Slot
		amount = max(min(amount, w.statRoom(i, slot)), potionGainFloor-e.PotionStats[slot])
		e.PotionStats[slot] += amount
		e.PotionHeadroom[slot] = min(100, e.PotionHeadroom[slot]-amount)
		if slot == 0 && e.NativeBasis.BodyPresent && e.NativeBasis.BodyKnown {
			e.NativeBasis.Body += amount
		}
	}
	return true
}

// statRoom is the most a permanent change can add to a statistic of entity i.
func (w *World) statRoom(i, slot int) int32 {
	e := &w.entities[i]
	s := &e.ActorLoad.Source
	if s.Class != 2 {
		return min(e.PotionHeadroom[slot], 100-e.PotionStats[slot])
	}
	// The cap bounds his own value as it does a native hero's
	// (mapload.PotionHeadroom), not the items above it.
	own := intmath.Add32(s.Number(NumberBody+SourceNumber(slot)), -s.Number(NumberModBody+SourceNumber(slot)))
	capBase := w.rules.StatCapBase(!s.Fighter, rules.FemaleHeroTypeID(int32(s.TypeID)))[slot]
	return rules.PotionRoom(capBase, own)
}

func (w *World) applyUntimedPotionPool(i int, kind uint8, amount int32) bool {
	e := &w.entities[i]
	if e.ActorLoad.Source.Class == 2 {
		return w.sourcePotion(i, kind, amount)
	}
	return e.ChangePool(kind, amount)
}

func (e *Entity) ChangePool(kind uint8, amount int32) bool {
	switch WornEffectOf(kind).pool {
	case capHealth:
		e.setCurrentHealth(potionPool(e.HP, e.MaxHP, amount))
	case capMana:
		e.setCurrentMana(potionPool(e.Mana, e.MaxMana, amount))
	default:
		return false
	}
	return true
}

// UseCarriedPotion is the same atomic command operation without advancing a
// clock.
func (w *World) UseCarriedPotion(id EntityID, index int) bool {
	return w.usePotion(indexOfEntity(w.entities, id), index)
}

// potionGainFloor is the lowest summed stat gain, the signed word's own.
const potionGainFloor = math.MinInt16

// UsablePotion bounds the implemented general-item vocabulary before mutation.
// All thirteen shipped Potion rows are covered. Unknown custom effects refuse
// the whole item instead of consuming a partially applied payload.
func UsablePotion(item ItemInstance) bool { return item.Kind == 3 && usableEffects(item) }

// UsableScroll reports a scroll without a spell: any unit uses it up as it does
// a potion, and its other effects work on the user (ITEM-394, MAGIC-917).
func UsableScroll(item ItemInstance) bool { return scrollKind(item) && usableEffects(item) }

// usableEffects refuses a spell too: it is outside the vocabulary.
func usableEffects(item ItemInstance) bool {
	if item.Price < 0 || len(item.Effects) > 64 {
		return false
	}
	for _, e := range item.Effects {
		row := WornEffectOf(e.Kind)
		if effectIsTimed(EffectMode(e.Mode)) {
			if (e.Mode != 1 && e.Mode != 2) || !row.TimedPotion || shopstock.OperandHigh(e.Operand) == 0 {
				return false
			}
		} else if (e.Mode != 0 && e.Mode != uint8(EffectCharges) && e.Mode != uint8(EffectSingleUse)) || (!row.DirectPool() && row.Field != WornStat) {
			return false
		} else if row.Field == WornStat && e.Mode != uint8(EffectCharges) && (int32(e.Operand) < math.MinInt16 || int32(e.Operand) > math.MaxInt16) {
			return false
		}
	}
	return true
}

func (w *World) SetPotionHeadroom(id EntityID, headroom [4]int32) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return false
	}
	for _, n := range headroom {
		if n < 0 || n > 100 {
			return false
		}
	}
	w.entities[i].PotionHeadroom = headroom
	return true
}

// CopyPotionEffects carries already-applied metadata through a loader rebuild
// that copied the source's entities. It never applies a potion a second time.
func (w *World) CopyPotionEffects(source *World) {
	if source == nil {
		return
	}
	for _, e := range source.attached {
		if e.Spell == 0 && indexOfEntity(w.entities, e.Target) >= 0 {
			if k, exists := effectIndex(w.attached, e.Target, 0); exists {
				w.attached[k] = e
			} else {
				w.insertAttached(e)
			}
		}
	}
}

// potionRoute is how a timed potion's delta reaches its actor.
type potionRoute struct {
	// derive: a source actor's derive unwinds a replaced record and lands the
	// delta before the record is inserted, and a failed derive fails the whole
	// item transaction instead of leaving a deleted old record or a partly
	// applied effect list. Otherwise a replaced record leaves through the
	// expiry inverse.
	derive bool
	// dispatch: the live effect dispatch lands the delta after insertion.
	dispatch bool
}

var (
	potionLive   = potionRoute{dispatch: true}
	potionSource = potionRoute{derive: true}
	// potionWritten inserts a record an earlier build already applied, as
	// written, with no delta.
	potionWritten = potionRoute{}
)

func potionRouteOf(e Entity) potionRoute {
	if e.ActorLoad.Source.Class == 2 {
		return potionSource
	}
	return potionLive
}

// attachPotion is the one attachment of a timed potion effect to actor i.
// All non-spell potions share Token id zero. Replacement preserves the old
// characteristic and mode, even when the new potion names a different one
// (MAGIC-CONSUME-143). No spell cast or spell-book mark is produced here.
func (w *World) attachPotion(i int, incoming ItemEffect, route potionRoute) bool {
	id := w.entities[i].ID
	kind := WornEffectOf(incoming.Kind).Spell
	mode, magnitude, duration := EffectMode(incoming.Mode), ItemEffectScalar(incoming), shopstock.OperandHigh(incoming.Operand)
	k, exists := effectIndex(w.attached, id, 0)
	if exists {
		if w.spellRow().potionKeepsLarger {
			magnitude, duration = max(magnitude, w.attached[k].Magnitude), max(duration, w.attached[k].Remaining)
		}
		if mode == EffectContinuous {
			if w.spellRow().potionKeepsLarger {
				w.attached[k].Magnitude = magnitude
			}
			w.attached[k].Remaining = duration
			return true
		}
		old := w.attached[k]
		kind, mode = old.Kind, old.Mode
		if !route.derive {
			w.removeAttachedAt(k)
		} else {
			if old.Mode != EffectContinuous {
				if _, ok := w.sourceEffect(i, old.Kind, -old.Magnitude); !ok {
					return false
				}
			}
			w.attached = append(w.attached[:k], w.attached[k+1:]...)
		}
	}
	absorbs := kind == EffectAbsorption && mode != EffectContinuous
	if route.derive {
		landed, ok := w.sourceEffect(i, kind, magnitude)
		if !ok {
			return false
		}
		if absorbs {
			magnitude = landed
		}
	}
	k = w.insertAttached(ActiveEffect{Target: id, Kind: kind, Mode: mode, Magnitude: magnitude, Remaining: duration})
	if ti := indexOfEntity(w.entities, id); route.dispatch && ti >= 0 {
		// Keep the nominal magnitude even for a class-inapplicable mana
		// effect: a later id-zero replacement still retains its kind.
		if landed, _ := w.applyEffectDelta(ti, kind, magnitude); absorbs {
			w.attached[k].Magnitude = landed
		}
	}
	return true
}

// RestorePotionEffect applies a carried timer to a fresh actor exactly once.
// Native world decoding never calls this constructor.
func (w *World) RestorePotionEffect(id EntityID, effect ActiveEffect) bool {
	itemEffect, ok := potionAttachment(effect)
	i := indexOfEntity(w.entities, id)
	if !ok || i < 0 || !w.sourceDeriveReady(i) {
		return false
	}
	route := potionRouteOf(w.entities[i])
	if !route.derive {
		return w.attachPotion(i, itemEffect, route)
	}
	n := w.sourceMutationCopy(i)
	if !n.attachPotion(i, itemEffect, route) {
		return false
	}
	*w = n
	return true
}

// RestoreAppliedPotionEffect attaches a record an earlier build already
// applied, as written, when id holds no potion record.
func (w *World) RestoreAppliedPotionEffect(id EntityID, effect ActiveEffect) bool {
	itemEffect, ok := potionAttachment(effect)
	i := indexOfEntity(w.entities, id)
	if !ok || i < 0 {
		return false
	}
	if _, exists := effectIndex(w.attached, id, 0); exists {
		return false
	}
	return w.attachPotion(i, itemEffect, potionWritten)
}

// RestoreCarriedPotionEffect restores the new actor's effective delta while
// retaining the raw history in which this same timed attachment already landed.
func (w *World) RestoreCarriedPotionEffect(id EntityID, effect ActiveEffect) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class != 0 {
		return false
	}
	if _, exists := effectIndex(w.attached, id, 0); exists {
		return false
	}
	basis := w.entities[i].NativeBasis
	if !w.RestorePotionEffect(id, effect) {
		return false
	}
	w.entities[i].NativeBasis = basis
	return true
}

// DropPotionEffect removes id's potion attachment through the expiry inverse.
func (w *World) DropPotionEffect(id EntityID) bool {
	k, exists := effectIndex(w.attached, id, 0)
	if !exists {
		return false
	}
	return w.removeAttachedAt(k)
}

// ProjectPotionEffect applies the same attachment arithmetic to a value only.
// A town sheet has no simulation clock or actor to mutate; its carried timer
// remains untouched. Never use this on an already-applied live world actor.
func ProjectPotionEffect(base Entity, effect ActiveEffect) (Entity, bool) {
	if _, ok := potionAttachment(effect); !ok {
		return base, false
	}
	projected, _, ok := effectLanding(base, effect.Kind, effect.Magnitude)
	return projected, ok
}

func potionAttachment(effect ActiveEffect) (ItemEffect, bool) {
	if effect.Spell != 0 || effect.Remaining == 0 || effect.Magnitude < -32768 || effect.Magnitude > 32767 {
		return ItemEffect{}, false
	}
	kind := OriginalEffectKind(effect.Kind)
	if !WornEffectOf(kind).TimedPotion {
		return ItemEffect{}, false
	}
	item := ItemInstance{Kind: 3, Effects: []ItemEffect{{Kind: kind, Mode: uint8(effect.Mode), Operand: shopstock.PackOperand(uint16(effect.Magnitude), effect.Remaining)}}}
	return item.Effects[0], UsablePotion(item)
}

// Do the addition wide before the existing pool ceiling. Corrupt/custom
// payloads cannot wrap a positive restoration into negative health.
func potionPool(current, maximum, amount int32) int32 {
	v := int64(current) + int64(amount)
	if v > int64(maximum) {
		v = int64(maximum)
	}
	if v < -1<<31 {
		v = -1 << 31
	}
	return int32(v)
}

// consumeCarriedUnit destroys one unit of stack index of entity i's pack.
func (w *World) consumeCarriedUnit(i, index int) bool {
	return w.consumeCarried(i, 1, func(at int, _ *ItemInstance) bool { return at == index })
}

// consumeCarried is the one end of things in a pack: it destroys count units
// of the stacks of entity i that fits names, the lowest stack first, all of
// them or none. While a script runs, a pass may hold the pack as it was, so
// the change is made on a copy.
func (w *World) consumeCarried(i int, count uint32, fits func(at int, item *ItemInstance) bool) bool {
	var held uint64
	for k := range w.carried[i] {
		if s := &w.carried[i][k]; s.Code != 0 && fits(k, &s.ItemInstance) {
			held += uint64(s.Count)
		}
	}
	if count == 0 || held < uint64(count) {
		return false
	}
	live := w
	if w.savedObjects != nil || w.entities[i].ActorLoad.Source.Class != 0 || w.scripted.pictures != nil {
		n := w.sourceMutationCopy(i)
		w = &n
	}
	before := w.beginLoadMutation(i)
	for at, k := 0, 0; count != 0; at++ {
		s := &w.carried[i][k]
		if s.Code == 0 || s.Count == 0 || !fits(at, &s.ItemInstance) {
			k++
			continue
		}
		n, rest := min(s.Count, count), s.Count > count
		if !w.destroyCarried(i, k, n) {
			return false
		}
		if count -= n; rest {
			k++
		}
	}
	if !w.finishLoadMutation(i, before) || !w.savedMutationValid() {
		return false
	}
	if w != live {
		live.keepUnitView(i)
		live.publishHeld(*w)
	}
	return true
}

// destroyCarried destroys count units of stack index, or the whole stack. The
// caller owns the candidate and applies the actor's load once.
func (w *World) destroyCarried(i, index int, count uint32) bool {
	old := w.carried[i][index]
	if count == 1 || count == old.Count {
		item, ok := w.takeCarriedObject(i, index, count > 1)
		return ok && (item.ObjectID == 0 || w.savedObjects.Dispose(item.ObjectID) == nil)
	}
	if old.ObjectID == 0 {
		w.carried[i][index].Count -= count
		return true
	}
	from := SavedItemLocation{w.savedPackOwner(i), uint32(index)}
	return w.savedObjects != nil && w.savedObjects.SpendAt(old.ObjectID, from, old, count) == nil && w.syncSavedItemViews(old.ObjectID, old, i)
}

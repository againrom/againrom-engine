package sim

import (
	"cmp"
	"encoding/binary"
	"slices"
	"sort"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// ActiveEffect is one lasting effect on an actor. The list stands in
// attachedOrder. Play refreshes the held effect of a spell and lays no second
// one (MAGIC-ATTACH-016); an original save can hold several, which stand in
// the file's order and each run by their own counter (DIV-1107).
type ActiveEffect struct {
	Target    EntityID
	Caster    EntityID
	HasCaster bool
	Spell     uint16
	Kind      EffectKind
	Mode      EffectMode
	Magnitude int32
	Remaining uint16
	// Script: a mod's script cast it, or renewed it last.
	Script bool `json:",omitempty"`
}

func (w *World) ActiveEffects() []ActiveEffect {
	out := make([]ActiveEffect, len(w.attached))
	copy(out, w.attached)
	return out
}

func (w *World) setNativeAttachedEffectMask(target EntityID, spell uint16, present bool) {
	if spell >= 32 {
		return
	}
	i := indexOfEntity(w.entities, target)
	if i < 0 || w.entities[i].ActorLoad.Source.Class != 0 || !w.entities[i].NativeBasis.ScalarIsKnown(ScalarU144) {
		return
	}
	mask := &w.entities[i].NativeBasis.Scalars[ScalarU144]
	if present {
		*mask |= uint32(1) << spell
	} else {
		*mask &^= uint32(1) << spell
	}
}

// StaleBlowMarks are the Bless and Curse bits a blow of id has cleared, having
// found no such effect behind them (MAGIC-ATTACH-016).
func (w *World) StaleBlowMarks(id EntityID) uint32 {
	mask := uint32(0)
	if _, read := w.blowMarksRead[id]; read {
		for _, spell := range []uint16{w.blessingSpell(), w.cursingSpell()} {
			if spell != 0 && spell < 32 && !w.hasAttachedSpell(id, spell) {
				mask |= 1 << spell
			}
		}
	}
	return mask
}

// setAttachedEffectDuration compares the zero-extended effect byte with the
// full parameter (TRIG-EFFECTTIME-034, TRIG-EFFECTDOMAIN-142). Every match is
// written; a missing match creates nothing.
func (w *World) setAttachedEffectDuration(target EntityID, spell int32, duration uint16) {
	for i := range w.attached {
		e := &w.attached[i]
		if e.Target == target && int32(uint8(e.Spell)) == spell {
			e.Remaining = duration
		}
	}
}

// castStartHiding is the one cast-start rule for the caster's own invisibility
// (MAGIC-CAST-003): a cast at a cell or at another unit leaves it a remainder
// of one tick; a cast at oneself leaves it unchanged. Every caster kind uses it.
func (w *World) castStartHiding(caster, target EntityID, atCell bool) {
	if atCell || target != caster {
		w.endHidingNextUpdate(caster)
	}
}

// endHidingNextUpdate leaves the actor's own invisibility a remainder of one,
// so the next effect update ends it. It is the one removal both a swing start
// and a cast start make (AI-998, R2-ENGINE-2211).
func (w *World) endHidingNextUpdate(id EntityID) {
	w.setAttachedEffectDuration(id, int32(w.hidingSpell()), 1)
}

// HasEffectSpell reports whether target currently carries the lasting effect of
// spell. It is the exported form of the same canonical lookup the simulation's
// own arms use, for a presentation tier that must ask about one spell rather
// than walk the whole set (1002).
func (w *World) HasEffectSpell(target EntityID, spell uint16) bool {
	return w.hasAttachedSpell(target, spell)
}

// stoneCursed is the central action gate for spell 20. The attached record is
// already canonical, hashed and persisted; movement, attack and cast paths all
// read this one lookup rather than carrying a second immobilisation flag that
// could outlive the effect.
func (w *World) stoneCursed(i int) bool {
	return i >= 0 && i < len(w.entities) && w.hasAttachedSpell(w.entities[i].ID, w.stoneCurseSpell())
}

// stoneHeld reports that Stone Curse holds actor i's body now. Where the game
// installs the hold only on an actor with no action in progress, a strike,
// cast or step already begun runs to its end first (R2-ENGINE-542,
// R2-ENGINE-399, R2-ENGINE-553). A new order is still asked of stoneCursed.
func (w *World) stoneHeld(i int) bool {
	return w.stoneCursed(i) && !(w.game.endsBegunUnderStone && w.actionBegun(i))
}

// actionBegun reports a step, strike cycle or cast that owns actor i.
func (w *World) actionBegun(i int) bool {
	e := w.entities[i]
	return e.Transit != 0 || w.motionActive(e.ID) || !e.atLoadTurn() || w.castBegun(&e)
}

// StoneHolds reports, for presentation, that the unit's body is held now.
func (w *World) StoneHolds(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	return i >= 0 && w.stoneHeld(i)
}

// InvisibleTo reports whether target is hidden from the participant in roster
// slot owner (1002; MAGIC-ACTOR-066).
//
// The unit draw skips an invisible actor's sprite on bit 3 of the owner's word
// in the local player's row (UNIT-VISBIT-044). The participant's
// actors decide it as a group under the perception query, so what a
// participant sees and what its units may attack cannot come apart. DIV-074.
// The second game shows an invisible unit to its owner and to whoever its owner
// shares his sight with (R2-ENGINE-5555); the first game the owner, and on a network map his allies (UNIT-673).
// Observation only: nothing here is read by the simulation or stored.
func (w *World) InvisibleTo(target EntityID, owner uint32) bool {
	if i := indexOfEntity(w.entities, target); i >= 0 && w.fogRevealed(owner, w.entities[i].Owner) {
		return false
	}
	return !w.perceives(perception{purpose: perceiveGroup, owner: owner, byOwner: true, target: indexOfEntity(w.entities, target)})
}

// attachedOrder is the list's order: target, then spell.
func attachedOrder(a, b ActiveEffect) int {
	return cmp.Or(cmp.Compare(a.Target, b.Target), cmp.Compare(a.Spell, b.Spell))
}

// attachedRepeat reports that record i is not its actor's first of its spell.
func (w *World) attachedRepeat(i int) bool {
	return i > 0 && attachedOrder(w.attached[i-1], w.attached[i]) == 0
}

// effectIndex finds the first record of spell on target, or its place.
func effectIndex(a []ActiveEffect, target EntityID, spell uint16) (int, bool) {
	i := sort.Search(len(a), func(i int) bool {
		return a[i].Target > target || a[i].Target == target && a[i].Spell >= spell
	})
	return i, i < len(a) && a[i].Target == target && a[i].Spell == spell
}

// attachedIndex finds record nth, from 0, of spell on target, or -1.
func attachedIndex(a []ActiveEffect, target EntityID, spell uint16, nth int) int {
	i, held := effectIndex(a, target, spell)
	if i += nth; !held || i >= len(a) || a[i].Target != target || a[i].Spell != spell {
		return -1
	}
	return i
}

// insertAttached puts e at its place in the list's order and returns its index.
func (w *World) insertAttached(e ActiveEffect) int {
	i, _ := effectIndex(w.attached, e.Target, e.Spell)
	w.attached = slices.Insert(w.attached, i, e)
	return i
}

// minEffectSpeed is the least speed read from an actor under a slowing effect
// (DIV-036). Zero would read as "no rate at all" (rated, world.go), the fastest
// cadence the engine has.
const minEffectSpeed int32 = 1

type rearmField uint8

const (
	noRearm rearmField = iota
	speedField
	sightField
	absorptionField
	healthRegenField
	manaRegenField
	protectionField // first elemental slot
)

type modifierMode uint8

const (
	noModifier modifierMode = iota
	addWord
	storeWord
)

// EffectKind order also gives the save order of the folded words.
// Sight uses 1/256 cell. Regeneration stores the live value even at zero delta.
type effectNumber struct {
	Kind   EffectKind
	Number uint8
	Slot   int
	Stat   bool
	Rearm  rearmField
	Native modifierMode
	Offset int
	Scale  int32
	Fold   bool
}

var effectNumbers = func() (rows [effectKindCount - 1]effectNumber) {
	for key, r := range wornEffects {
		if r.Spell == EffectNone {
			continue
		}
		n := effectNumber{Kind: r.Spell, Number: uint8(key), Stat: r.Field == WornStat, Rearm: r.rearm}
		if n.Stat {
			n.Slot = r.Slot
		}
		if n.Rearm != noRearm {
			n.Native, n.Offset, n.Scale, n.Fold = addWord, r.offset, r.scale, true
			if r.Field == WornHealthRegen || r.Field == WornManaRegen {
				n.Native, n.Fold = storeWord, false
			}
		}
		rows[r.Spell-1] = n
	}
	return
}()

func effectNumberOfKind(kind EffectKind) (effectNumber, bool) {
	if kind == EffectNone || kind >= effectKindCount {
		return effectNumber{}, false
	}
	return effectNumbers[kind-1], true
}

// SavedModifierEffect describes a timed contribution to a Human modifier word
// (MAGIC-ATTACH-016, MAGIC-CONSUME-144, HERO-FOLD-035, SAV-1116).
type SavedModifierEffect struct {
	Kind   EffectKind
	Key    uint32
	Offset int
	Scale  int32
}

func SavedModifierEffects(yield func(SavedModifierEffect) bool) {
	for _, r := range effectNumbers {
		if r.Fold && !yield(SavedModifierEffect{r.Kind, uint32(r.Number), r.Offset, r.Scale}) {
			return
		}
	}
}

func (kind EffectKind) FoldsIntoModifier() bool {
	r, _ := effectNumberOfKind(kind)
	return r.Fold
}

func effectStatSlot(kind EffectKind) (int, bool) {
	r, ok := effectNumberOfKind(kind)
	if !ok || !r.Stat {
		return 0, false
	}
	return r.Slot, true
}

func itemStatEffectKind(kind uint8) (EffectKind, bool) {
	r := WornEffectOf(kind)
	if r.Field != WornStat {
		return EffectNone, false
	}
	return r.Spell, true
}

func (e Entity) statValue(slot int) int32 {
	switch slot {
	case 0:
		return e.NativeBasis.Body
	case 1:
		return e.Reaction
	case 2:
		return e.Mind
	case 3:
		return e.Spirit
	}
	return 0
}

func (e *Entity) setStatValue(slot int, v int32) {
	switch slot {
	case 0:
		e.NativeBasis = e.NativeBasis.WithBody(v)
	case 1:
		e.Reaction = v
	case 2:
		e.Mind = v
	case 3:
		e.Spirit = v
	}
}

// applyEffectDelta applies amount of kind to entity i and returns what landed
// and whether kind moves a field at all.
func (w *World) applyEffectDelta(i int, kind EffectKind, amount int32) (int32, bool) {
	return w.applyEffectDeltaMode(i, kind, amount, 0, 0, true)
}

// speedModifierPrelude is the signed modifier speed above which an effect
// dispatch zeroes it (ITEM-EFFSYM-148).
const speedModifierPrelude = 24

// ClearsSpeedModifier reports whether an effect dispatch zeroes this signed
// modifier speed (BuildRules.SpeedModifierKept).
func (b BuildRules) ClearsSpeedModifier(v int16) bool {
	return !b.SpeedModifierKept && v > speedModifierPrelude
}

func (w *World) sightOnly(kind EffectKind, spell uint16) bool {
	return kind == EffectScanRange && !w.spellRow().lightDerives && SpellArmLighting(w.spellArm(spell)) != SpellLightNone
}

func (w *World) applyEffectDeltaMode(i int, kind EffectKind, amount int32, mode EffectMode, spell uint16, isolate bool) (int32, bool) {
	if i < 0 || i >= len(w.entities) {
		return 0, false
	}
	sightOnly := w.sightOnly(kind, spell)
	if w.entities[i].ActorLoad.Source.Class != 0 && !sightOnly {
		return w.sourceEffectIn(i, kind, amount, mode, isolate)
	}
	// The derive comes at the delivery: every cast has computed its length and
	// power by now, from a placed Human's map values (MAGIC-482, UNIT-389).
	if !sightOnly {
		w.deriveAuthored(i)
	}
	// ITEM-EFFSYM-148 (High): a signed modifier speed above 24 is zeroed
	// before every dispatch of any kind, and the dispatch ends in a recompute.
	if e := &w.entities[i]; !sightOnly && e.nativeHumanoid() && w.build.ClearsSpeedModifier(int16(e.SpeedModifier)) {
		e.Speed -= e.SpeedModifier
		e.SpeedModifier = 0
		e.clearSpeedModifierBasis()
		e.deriveNativeHumanSpeed()
	}
	before := w.entities[i]
	next, landed, moves := effectLandingMode(w.rules, before, kind, amount, mode)
	if !moves {
		return 0, false
	}
	if _, whole := before.protectionWord(kind); whole {
		// The modifier word took the whole amount, so the record keeps it and
		// its end takes only its own share (MAGIC-908).
		landed = amount
	} else if s := &next.ActorLoad.Source; sightOnly && s.Class != 0 {
		r, _ := effectNumberOfKind(kind)
		if s.Class == 2 {
			sourceWordAdd(s.Modifier[:], r.Offset, landed*r.Scale)
		}
		s.Sight += uint16(landed * r.Scale)
	} else {
		nativeModifierEffectDelta(&next, kind, landed)
	}
	if kind == EffectSpeed && next.nativeHumanoid() && next.SpeedModifier != before.SpeedModifier+landed {
		next.clearSpeedModifierBasis()
	}
	w.entities[i] = next
	if kind != EffectHealth || amount <= 0 {
		w.reportHealthLoss(before, i)
	}
	return landed, true
}

// effectLanding is applyEffectDelta's own arithmetic without the write: the
// actor amount of kind would produce, what landed on it, and whether kind is
// one that moves a field at all. The apply above is this function plus one
// assignment, so the two cannot come to disagree about a clamp.
//
// IT EXISTS BECAUSE THE AUTOCAST USEFULNESS GATE MUST ASK THE QUESTION WITHOUT
// ANSWERING IT (autoCastImproves, spell.go). A buff whose whole magnitude is
// already clamped away lands nothing, and a gate comparing nominal magnitudes
// would call that cast an improvement and recast it whenever the wait expired,
// which is the abuse the gate was written against in a second form.
//
// IT TAKES AND RETURNS e BY VALUE. Nothing here writes through a pointer, and
// that is what makes the gate's speculative call safe on a live actor.
func effectLanding(e Entity, kind EffectKind, amount int32) (Entity, int32, bool) {
	return effectLandingMode(Rules{}, e, kind, amount, 0)
}

func effectLandingMode(r Rules, e Entity, kind EffectKind, amount int32, mode EffectMode) (Entity, int32, bool) {
	switch kind {
	case EffectBody, EffectMind, EffectReaction, EffectSpirit:
		slot, _ := effectStatSlot(kind)
		before := e.statValue(slot)
		next, modifier := intmath.Add32(before, amount), int32(int8(e.NativeBasis.Modifier[slot]))
		if mode&EffectSingleUse == 0 {
			e.NativeBasis.ModifierPresent = true
			modifier = intmath.Add32(modifier, amount)
			e.NativeBasis.Modifier[slot] = byte(modifier)
			e.NativeBasis.ModifierKnown |= uint64(1) << slot
			if modifier != int32(int8(modifier)) {
				e.NativeBasis.ModifierKnown &^= uint64(1) << slot
			}
		} else if e.Humanoid {
			next = r.PermanentStat(before, amount, modifier)
		}
		e.setStatValue(slot, next)
		return e, next - before, true
	case EffectHealthRegeneration:
		before := e.HealthRegeneration
		e.HealthRegeneration = potionPool(before, 1<<31-1, amount)
		return e, e.HealthRegeneration - before, true
	case EffectManaRegeneration:
		if !isMage(e) {
			return e, 0, true
		}
		before := e.ManaRegeneration
		e.ManaRegeneration = potionPool(before, 1<<31-1, amount)
		return e, e.ManaRegeneration - before, true
	case EffectHealth:
		// A positive ordinary effect is not a resurrection mechanic. It may
		// have been attached while the actor was alive and tick, or reverse a
		// temporary penalty, after a later blow felled it. Refuse that positive
		// move here as the last health-effect gate so neither path can create a
		// positive-HP entity that still carries corpse decay state.
		if amount > 0 && !e.Alive() {
			return e, 0, true
		}
		before := e.HP
		e.setCurrentHealth(intmath.Add32(e.HP, amount))
		if e.HP > e.MaxHP {
			e.setCurrentHealth(e.MaxHP)
		}
		return e, e.HP - before, true
	case EffectSpeed:
		e.HumanMovement = HumanMovement{}
		// The whole sum is stored and the floor is applied on reading.
		e.speedSlowed = e.speedSlowed || amount < 0
		e.Speed += amount
		if e.nativeHumanoid() {
			e.SpeedModifier += amount
			e.deriveNativeHumanSpeed()
		}
		return e, amount, true
	case EffectScanRange:
		before := int32(e.ScanRange)
		v := intmath.Add32(before, amount)
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		e.ScanRange = uint8(v)
		return e, v - before, true
	case EffectAbsorption:
		e.Absorption = intmath.Add32(e.Absorption, amount)
		return e, amount, true
	case EffectProtectionFire, EffectProtectionWater, EffectProtectionAir, EffectProtectionEarth:
		k := int(kind - EffectProtectionFire)
		before := e.Protection[k]
		if word, ok := e.protectionWord(kind); ok {
			next := max(0, intmath.Add32(word, amount))
			e.NativeBasis = e.NativeBasis.WithModifierWord(effectNumbers[kind-1].Offset, next)
			if !e.Humanoid {
				return e, 0, true
			}
			amount = humanProtection(e.Spirit, next) - humanProtection(e.Spirit, word)
		} else if !e.Humanoid {
			return e, 0, false
		}
		v := max(0, intmath.Add32(before, amount))
		v = min(v, rules.HumanProtectionCeiling(e.Spirit))
		e.Protection[k] = v
		return e, v - before, true
	}
	return e, 0, false
}

// protectionWord is the modifier word of a native actor's protection kind,
// where its basis knows it. Every timed effect and worn item stands in it with
// its whole amount (MAGIC-908).
func (e *Entity) protectionWord(kind EffectKind) (int32, bool) {
	if kind < EffectProtectionFire || kind > EffectProtectionEarth || e.ActorLoad.Source.Class != 0 {
		return 0, false
	}
	at := effectNumbers[kind-1].Offset
	if !e.NativeBasis.ModifierByteKnown(at) || !e.NativeBasis.ModifierByteKnown(at+1) {
		return 0, false
	}
	return int32(int16(binary.LittleEndian.Uint16(e.NativeBasis.Modifier[at:]))), true
}

// humanProtection is a Human's protection as the derive stores it: Spirit/2
// plus the modifier word, held to its two bounds and then to 0 (MAGIC-908).
func humanProtection(spirit, word int32) int32 {
	return max(0, min(intmath.Add32(spirit/2, word), rules.HumanProtectionCeiling(spirit)))
}

// clearMoved is clearFelled after an effect moved body i. A body whose fall
// had run out before (waits) is left to its own step, whose teardown also
// frees its cells and ends its effects (MOVE-133, R2-ENGINE-1790).
func (w *World) clearMoved(i int, waits bool) {
	if !waits {
		w.clearFelled(i)
	}
}

func (w *World) removeAttachedAt(i int) bool {
	e := w.attached[i]
	if ti := indexOfEntity(w.entities, e.Target); ti >= 0 && w.entities[ti].ActorLoad.Source.Class != 0 {
		waits := w.entities[ti].readyForTeardown()
		n := w.sourceMutationCopy(ti)
		if e.Mode&EffectContinuous == 0 && (e.Kind != EffectNone || w.blankEffectRow(e.Spell)) {
			if _, ok := n.applyEffectDeltaMode(ti, e.Kind, -e.Magnitude, 0, e.Spell, false); !ok {
				return false
			}
		}
		n.attached = append(n.attached[:i], n.attached[i+1:]...)
		*w = n
		w.clearMoved(ti, waits)
		return true
	}
	if ti := indexOfEntity(w.entities, e.Target); ti >= 0 {
		w.unapplyAttachedAt(i, ti)
	}
	w.attached = append(w.attached[:i], w.attached[i+1:]...)
	if ti := indexOfEntity(w.entities, e.Target); ti >= 0 {
		w.settleSpeed(ti, e)
	}
	w.setNativeAttachedEffectMask(e.Target, e.Spell, w.hasAttachedSpell(e.Target, e.Spell))
	return true
}

// unapplyAttachedAt takes record i's delta off entity ti, the reversal of an
// expiry, a replacement and a renewal. A continuous record has none.
func (w *World) unapplyAttachedAt(i, ti int) {
	e, waits := w.attached[i], w.entities[ti].readyForTeardown()
	if e.Mode&EffectContinuous == 0 {
		landed, moved := w.applyEffectDeltaMode(ti, e.Kind, -e.Magnitude, 0, e.Spell, true)
		// A SECOND clamp, engaged by whatever ELSE is still active on the
		// target, can deliver less reversal than this record's own landing
		// promised — R3-A1: three speed effects standing together, removed
		// in duration order, left a base-10 actor at 15 because the discarded
		// remainder of the first removal was never accounted for. What this
		// call could not deliver is redistributed onto a still-active sibling
		// (see redistributeShortfall), EXCEPT for Health: its clamp is the MaxHP
		// ceiling, reachable by ordinary healing, so there is no effect-free
		// base to redistribute against.
		if moved && e.Kind != EffectHealth {
			if shortfall := landed - (-e.Magnitude); shortfall != 0 {
				w.redistributeShortfall(e.Target, e.Kind, i, shortfall)
			}
		}
		// A reversal can fell its target: a duration-mode health effect that
		// raised health gives it back on expiry. The residue an actor leaves
		// when it stops being alive is clearFelled's one rule (step.go), and
		// it is called on every other path that can drive health down —
		// attachEffect below, the continuous tick, and every blow. Without it
		// the byte form refuses the world it produces, on binary.go's own
		// "the five refusals are the states a tick cannot produce".
		w.clearMoved(ti, waits)
	}
}

// redistributeShortfall folds what a clamp could not deliver (delivered minus
// intended) onto the first still-active record of the same kind and target,
// skipping index skip (-1 for none), so the value stays the effect-free base
// plus the records' sum and their removal returns to the base (DIV-052).
// Speed never reaches it: it stores its whole sum.
func (w *World) redistributeShortfall(target EntityID, kind EffectKind, skip int, shortfall int32) {
	if shortfall == 0 {
		return
	}
	for i := range w.attached {
		if i == skip {
			continue
		}
		e := &w.attached[i]
		if e.Target == target && e.Kind == kind && e.Mode&EffectContinuous == 0 {
			e.Magnitude += shortfall
			return
		}
	}
}

func (w *World) removeAttachedSpell(target EntityID, spell uint16) bool {
	i, ok := effectIndex(w.attached, target, spell)
	if !ok {
		return false
	}
	return w.removeAttachedAt(i)
}

func (w *World) attachedMagnitude(target EntityID, spell uint16) (int32, bool) {
	i, ok := effectIndex(w.attached, target, spell)
	if !ok {
		return 0, false
	}
	return w.attached[i].Magnitude, true
}

func (w *World) hasAttachedSpell(target EntityID, spell uint16) bool {
	_, ok := effectIndex(w.attached, target, spell)
	return ok
}

func (w *World) rearmDelta(target EntityID, field rearmField) int32 {
	var out int32
	for _, e := range w.attached {
		if e.Target != target || e.Mode&EffectContinuous != 0 {
			continue
		}
		if r, ok := effectNumberOfKind(e.Kind); ok && r.Rearm == field {
			out += e.Magnitude
		}
	}
	return out
}

// attachEffect applies or renews one effect; Bless and Curse take each other
// off, and neither remains (MAGIC-940, R2-ENGINE-6252).
func (w *World) attachEffect(target, caster EntityID, rule SpellRule, kind EffectKind, magnitude int32, duration uint16, mode EffectMode) bool {
	ti := indexOfEntity(w.entities, target)
	if ti < 0 || kind == EffectNone && !secondBlankCurse(w.spellRow(), rule) {
		return false
	}
	magnitude = w.landingMagnitude(ti, rule, kind, magnitude)
	poison, stood := areaRow(rule.arm()).poison && mode&EffectContinuous != 0, w.entities[ti].HP
	if w.entities[ti].ActorLoad.Source.Class != 0 && !poison {
		return w.attachSourceEffect(ti, caster, rule, kind, magnitude, duration, mode)
	}
	return w.attachEffectTransaction(ti, caster, rule, kind, magnitude, duration, mode, effectAttachmentAdapter{
		unapply: func(i int) bool {
			w.unapplyAttachedAt(i, ti)
			return true
		},
		remove: func(i int) bool {
			w.removeAttachedAt(i)
			return true
		},
		apply: func(i int) bool {
			// Applied at attachment; a continuous effect applies again each eighth
			// tick. The stored magnitude becomes what landed, so expiry reverses it
			// exactly; a continuous one keeps its row magnitude.
			if poison && w.spellRow().second(rule).skipsFirstHealth {
				return true
			}
			w.applyAttachedAt(i, ti, caster, stood, poison)
			return true
		},
		setPresent:       func() { w.setNativeAttachedEffectMask(target, rule.ID, true) },
		commit:           func(bool) *World { return w },
		zeroAbsentCaster: true,
	})
}

type effectAttachmentAdapter struct {
	unapply func(int) bool
	remove  func(int) bool
	apply   func(int) bool
	// applyBeforeInsert returns the magnitude the record keeps.
	applyBeforeInsert func(EffectKind, int32) (int32, bool)
	setPresent        func()
	commit            func(clearFelled bool) *World
	zeroAbsentCaster  bool
}

func (w *World) attachEffectTransaction(ti int, caster EntityID, rule SpellRule, kind EffectKind, magnitude int32, duration uint16, mode EffectMode, backing effectAttachmentAdapter) bool {
	target := w.entities[ti].ID
	if opposite := spellArmOf(rule.arm()).opposite; opposite != 0 {
		if oi, ok := effectIndex(w.attached, target, w.armSpellID(opposite)); ok {
			if !backing.remove(oi) {
				return false
			}
			backing.commit(true)
			return true
		}
	}
	i, exists := effectIndex(w.attached, target, rule.ID)
	if exists {
		// The standing record stays: its delta comes off, it takes what its
		// game's renewal keeps, and goes on again unless that restarts nothing.
		kept := w.spellRow().renewal(rule, w.attached[i], magnitude, duration, mode)
		if kept.restarts && !backing.unapply(i) {
			return false
		}
		w.attached[i].Magnitude, w.attached[i].Remaining, w.attached[i].Script = kept.magnitude, kept.duration, w.scripted.quiet
		if kept.restarts && !backing.apply(i) {
			return false
		}
		if backing.setPresent != nil {
			backing.setPresent()
		}
		backing.commit(kept.restarts)
		return true
	}
	if backing.applyBeforeInsert != nil {
		var ok bool
		if magnitude, ok = backing.applyBeforeInsert(kind, magnitude); !ok {
			return false
		}
	}
	e := ActiveEffect{Target: target, Caster: caster, HasCaster: indexOfEntity(w.entities, caster) >= 0, Spell: rule.ID, Kind: kind, Mode: mode, Magnitude: magnitude, Remaining: duration, Script: w.scripted.quiet}
	if !e.HasCaster && backing.zeroAbsentCaster {
		// An absent source is not an entity reference. Keep the same canonical
		// zero payload used by imported attachments and detached casters.
		e.Caster = 0
	}
	i = w.insertAttached(e)
	if ti := indexOfEntity(w.entities, e.Target); ti >= 0 {
		w.markSpeedSlowed(ti)
	}
	if backing.setPresent != nil {
		backing.setPresent()
	}
	if backing.applyBeforeInsert == nil && !backing.apply(i) {
		return false
	}
	committed := backing.commit(true)
	committed.markSpellEffect(ti, rule.ID)
	committed.entities[ti].SpellFX = duration
	return true
}

// applyAttachedAt puts record i's stored magnitude on entity ti, the apply
// of a new attach and of a renewal by caster, before which ti had the health
// stood. A duration record then stores what landed; poison applies its own
// health change.
func (w *World) applyAttachedAt(i, ti int, caster EntityID, stood int32, poison bool) {
	e := w.attached[i]
	if poison {
		w.applyPoisonAttachment(i, ti)
	} else if applied, moved := w.applyEffectDeltaMode(ti, e.Kind, w.effectHarm(caster, ti, e.Kind, e.Magnitude, e.Spell, stood), 0, e.Spell, true); moved && e.Mode&EffectContinuous == 0 {
		w.attached[i].Magnitude = applied
	}
	w.settleSpeed(ti, w.attached[i])
	w.clearFelled(ti)
}

// effectCaster is the unit a tick of e is credited to, or -1: a dead caster
// has none.
func (w *World) effectCaster(e *ActiveEffect) int {
	if !e.HasCaster {
		return -1
	}
	ci := indexOfEntity(w.entities, e.Caster)
	if ci >= 0 && w.entities[ci].Dead() {
		return -1
	}
	return ci
}

// pulseAttached applies the continuous record i to entity ti once more.
func (w *World) pulseAttached(i, ti int) bool {
	e := w.attached[i]
	defer w.quietly(e.Script)()
	amount := e.Magnitude
	if e.Kind == EffectHealth && e.Spell != 0 && (w.rules.Listens(rules.Damage) || w.rules.Listens(rules.BeforeDamage)) {
		before, caster, by := w.entities[ti], w.effectCaster(&e), ^EntityID(0)
		if caster >= 0 {
			by = e.Caster
		}
		amount = w.effectHarm(by, ti, e.Kind, amount, e.Spell, before.HP)
		defer func() { w.noteLoss(caster, ti, &before, lossEffect, e.Spell) }()
	}
	_, ok := w.applyEffectDeltaMode(ti, e.Kind, amount, 0, e.Spell, true)
	return ok
}

func (w *World) awardPoisonTick(effectIndex, targetIndex int, damage int64) {
	e := &w.attached[effectIndex]
	if !e.HasCaster || damage == 0 {
		return
	}
	ci := w.effectCaster(e)
	if ci < 0 {
		e.HasCaster = false
		e.Caster = 0
		return
	}
	rule, ok := w.findSpell(uint32(e.Spell))
	if !ok {
		return
	}
	// The tick runs no blow reaction (AI-650, R2-ENGINE-2870).
	w.spellExperience(ci, targetIndex, rule, damage, "poison")
}

// expireBodyAttachments is the death pass over a body's effects: each effect
// its game ends (decayLadder.ends) takes one last timer call and leaves the
// list, and any other stays until the body leaves the field.
func (w *World) expireBodyAttachments(id EntityID) {
	present := indexOfEntity(w.entities, id) >= 0
	for i := 0; i < len(w.attached); {
		e := w.attached[i]
		if e.Target != id || present && !w.game.decay.ends(e) {
			i++
			continue
		}
		if present {
			w.attached[i].Remaining = 0
		}
		if !w.removeAttachedAt(i) {
			i++
		}
	}
}

// pulsesNow reports a continuous effect that applies again this step.
func (e ActiveEffect) pulsesNow() bool { return e.Mode&EffectContinuous != 0 && e.Remaining%8 == 0 }

// stepAttachedEffects is unit id's timer pass, fallen or living.
// A continuous effect pulses while its counter divides by 8, above 9600 too,
// where the counter then stands still; a counter of 0 wraps to 65535
// (MAGIC-304, MAGIC-464, R2-ENGINE-1165, R2-ENGINE-1534, R2-ENGINE-4700).
func (w *World) stepAttachedEffects(id EntityID) {
	first, _ := effectIndex(w.attached, id, 0)
	for i := first; i < len(w.attached) && w.attached[i].Target == id; {
		e := &w.attached[i]
		if m := w.motionFor(e.Target); m != nil && m.Current && m.ActorAction == 0x10 {
			i++
			continue
		}
		if !effectIsTimed(e.Mode) {
			i++
			continue
		}
		beforeRemaining := e.Remaining
		if e.pulsesNow() {
			if ti := indexOfEntity(w.entities, e.Target); ti >= 0 {
				waits := w.entities[ti].readyForTeardown()
				if areaRow(w.spellArm(e.Spell)).poison {
					w.applyPoisonAttachment(i, ti)
				} else if !w.pulseAttached(i, ti) && w.entities[ti].ActorLoad.Source.Class != 0 {
					i++
					continue
				}
				e = &w.attached[i]
				w.settleSpeed(ti, *e)
				w.clearMoved(ti, waits)
			}
		}
		if e.Remaining > 9600 {
			i++
			continue
		}
		e.Remaining--
		if e.Remaining == 0 {
			if !w.removeAttachedAt(i) {
				w.attached[i].Remaining = beforeRemaining
				i++
			}
			continue
		}
		i++
	}
	// A removed newer mark must reveal any older lasting effect still attached
	// to the actor. Instant feedback keeps its short mark until it expires; an
	// actor with no such mark takes the first canonical attached record and its
	// real remaining duration.
	for _, e := range w.attached {
		if ti := indexOfEntity(w.entities, e.Target); ti >= 0 && w.entities[ti].SpellFX == 0 {
			w.entities[ti].SpellFX = e.Remaining
			w.entities[ti].SpellFXSpell = uint8(e.Spell)
		}
	}
}

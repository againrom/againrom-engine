package sim

import (
	"sort"

	"againrom/pkg/rules"
)

// ActiveEffect is one lasting effect on an actor. The list is canonical by
// target then spell; therefore a spell id has at most one record per actor.
type ActiveEffect struct {
	Target    EntityID
	Caster    EntityID
	HasCaster bool
	Spell     uint16
	Kind      EffectKind
	Mode      EffectMode
	Magnitude int32
	Remaining uint16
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

// InvisibleTo reports whether target is hidden from the participant in roster
// slot owner (1002; MAGIC-ACTOR-066).
//
// MAGIC-ACTOR-066: the unit draw skips an invisible actor's sprite on a
// per-player bit whose owning table was not identified. The participant's
// actors decide it as a group under the perception query, so what a
// participant sees and what its units may attack cannot come apart. DIV-074.
// The second game shows an invisible unit to its owner and to whoever its owner
// shares his sight with (R2-ENGINE-5555); the first game admits the owner alone.
// Observation only: nothing here is read by the simulation or stored.
func (w *World) InvisibleTo(target EntityID, owner uint32) bool {
	if i := indexOfEntity(w.entities, target); i >= 0 && w.fogRevealed(owner, w.entities[i].Owner) {
		return false
	}
	return !w.perceives(perception{purpose: perceiveGroup, owner: owner, byOwner: true, target: indexOfEntity(w.entities, target)})
}

func effectIndex(a []ActiveEffect, target EntityID, spell uint16) (int, bool) {
	i := sort.Search(len(a), func(i int) bool {
		return a[i].Target > target || a[i].Target == target && a[i].Spell >= spell
	})
	return i, i < len(a) && a[i].Target == target && a[i].Spell == spell
}

// minEffectSpeed is the least speed an effect may leave on an actor.
//
// IT IS AUTHORED, NOT DECODED. HERO-SPEED-008 establishes only that the
// effective speed reaches the mover as a byte at [actor+0x154]+0xa; what the
// original does when an arm drives that number below zero is not decoded, so
// this build states a floor rather than holding the arm. One is chosen and not
// zero because zero is the value rated (world.go) reads as "this actor has no
// rate at all", which puts an unrated mover on the cell-per-tick cadence — the
// FASTEST the engine has. Without the floor, Slow at power 60 on a speed-10
// actor produced a unit about 21x faster than the same actor unslowed.
const minEffectSpeed int32 = 1

// effectNumber is one row: kind, original number, stat slot (stat kinds only).
type effectNumber struct {
	Kind   EffectKind
	Number uint8
	Slot   int
	Stat   bool
}

var effectNumbers = [...]effectNumber{
	{EffectBody, 2, 0, true},
	{EffectMind, 3, 2, true},
	{EffectReaction, 4, 1, true},
	{EffectSpirit, 5, 3, true},
	{EffectHealth, 6, 0, false},
	{EffectHealthRegeneration, 8, 0, false},
	{EffectManaRegeneration, 11, 0, false},
	{EffectAbsorption, 16, 0, false},
	{EffectSpeed, 17, 0, false},
	{EffectScanRange, 19, 0, false},
	{EffectProtectionFire, 21, 0, false},
	{EffectProtectionWater, 22, 0, false},
	{EffectProtectionAir, 23, 0, false},
	{EffectProtectionEarth, 24, 0, false},
	{EffectInvisible, 38, 0, false},
	{EffectBless, 39, 0, false},
	{EffectCurse, 40, 0, false},
}

func effectNumberOfKind(kind EffectKind) (effectNumber, bool) {
	for _, r := range effectNumbers {
		if r.Kind == kind {
			return r, true
		}
	}
	return effectNumber{}, false
}

func effectNumberOfNumber(number uint8) (effectNumber, bool) {
	for _, r := range effectNumbers {
		if r.Number == number {
			return r, true
		}
	}
	return effectNumber{}, false
}

func effectStatSlot(kind EffectKind) (int, bool) {
	r, ok := effectNumberOfKind(kind)
	if !ok || !r.Stat {
		return 0, false
	}
	return r.Slot, true
}

func itemStatEffectKind(kind uint8) (EffectKind, bool) {
	r, ok := effectNumberOfNumber(kind)
	if !ok || !r.Stat {
		return EffectNone, false
	}
	return r.Kind, true
}

func effectKindOfNumber(number uint8) EffectKind {
	r, _ := effectNumberOfNumber(number)
	return r.Kind
}

func (e Entity) statValue(slot int) int32 {
	switch slot {
	case 0:
		return int32(int16(e.NativeBasis.Body))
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
		e.NativeBasis = e.NativeBasis.WithBody(uint16(v))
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
	return w.applyEffectDeltaMode(i, kind, amount, 0)
}

// speedModifierPrelude is the signed modifier speed above which an effect
// dispatch zeroes it (ITEM-EFFSYM-148).
const speedModifierPrelude = 24

func (w *World) applyEffectDeltaMode(i int, kind EffectKind, amount int32, mode EffectMode) (int32, bool) {
	if i < 0 || i >= len(w.entities) {
		return 0, false
	}
	if w.entities[i].ActorLoad.Source.Class != 0 {
		return w.sourceEffectMode(i, kind, amount, mode)
	}
	// ITEM-EFFSYM-148 (High): a signed modifier speed above 24 is zeroed
	// before every dispatch of any kind, and the dispatch ends in a recompute.
	if e := &w.entities[i]; e.nativeHumanoid() && int16(e.SpeedModifier) > speedModifierPrelude {
		e.Speed -= e.SpeedModifier
		e.SpeedModifier = 0
		e.clearSpeedModifierBasis()
		e.deriveNativeHumanSpeed()
	}
	before := w.entities[i]
	next, landed, moves := effectLandingMode(w.rules.StatClamp(), before, kind, amount, mode)
	if !moves {
		return 0, false
	}
	nativeModifierEffectDelta(&next, kind, landed)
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
	return effectLandingMode((Rules{}).StatClamp(), e, kind, amount, 0)
}

func effectLandingMode(statClamp int32, e Entity, kind EffectKind, amount int32, mode EffectMode) (Entity, int32, bool) {
	switch kind {
	case EffectBody, EffectMind, EffectReaction, EffectSpirit:
		slot, _ := effectStatSlot(kind)
		before := e.statValue(slot)
		next := min(int32(int16(before+amount)), rules.StatCeiling)
		if mode&EffectSingleUse == 0 {
			e.NativeBasis.ModifierPresent = true
			e.NativeBasis.Modifier[slot] += byte(amount)
			e.NativeBasis.ModifierKnown |= uint64(1) << slot
		}
		if e.Humanoid {
			if cap := statClamp + int32(int8(e.NativeBasis.Modifier[slot])); next > cap {
				next = cap
			}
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
		e.setCurrentHealth(e.HP + amount)
		if e.HP > e.MaxHP {
			e.setCurrentHealth(e.MaxHP)
		}
		return e, e.HP - before, true
	case EffectSpeed:
		e.HumanMovement = HumanMovement{}
		before := e.Speed
		v := e.Speed + amount
		if v < minEffectSpeed {
			v = minEffectSpeed
		}
		e.Speed = v
		landed := v - before
		if e.nativeHumanoid() {
			e.SpeedModifier += landed
			e.deriveNativeHumanSpeed()
		}
		return e, landed, true
	case EffectScanRange:
		before := int32(e.ScanRange)
		v := before + amount
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		e.ScanRange = uint8(v)
		return e, v - before, true
	case EffectAbsorption:
		e.Absorption += amount
		return e, amount, true
	case EffectProtectionFire, EffectProtectionWater, EffectProtectionAir, EffectProtectionEarth:
		if !e.Humanoid {
			return e, 0, false
		}
		k := int(kind - EffectProtectionFire)
		before := e.Protection[k]
		v := before + amount
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		e.Protection[k] = v
		return e, v - before, true
	}
	return e, 0, false
}

func (w *World) removeAttachedAt(i int) bool {
	e := w.attached[i]
	if ti := indexOfEntity(w.entities, e.Target); ti >= 0 && w.entities[ti].ActorLoad.Source.Class != 0 {
		n := w.sourceMutationCopy(ti)
		if e.Mode&EffectContinuous == 0 && (e.Kind != EffectNone || w.blankEffectRow(e.Spell)) {
			if _, ok := n.sourceEffectOnCandidate(ti, e.Kind, -e.Magnitude); !ok {
				return false
			}
		}
		n.attached = append(n.attached[:i], n.attached[i+1:]...)
		*w = n
		w.clearFelled(ti)
		return true
	}
	if ti := indexOfEntity(w.entities, e.Target); ti >= 0 {
		w.unapplyAttachedAt(i, ti)
	}
	w.attached = append(w.attached[:i], w.attached[i+1:]...)
	w.setNativeAttachedEffectMask(e.Target, e.Spell, false)
	return true
}

// unapplyAttachedAt takes record i's delta off entity ti, the reversal of an
// expiry, a replacement and a renewal. A continuous record has none.
func (w *World) unapplyAttachedAt(i, ti int) {
	e := w.attached[i]
	if e.Mode&EffectContinuous == 0 {
		landed, moved := w.applyEffectDelta(ti, e.Kind, -e.Magnitude)
		// A SECOND clamp, engaged by whatever ELSE is still active on the
		// target, can deliver less reversal than this record's own landing
		// promised — R3-A1: three speed effects standing together, removed
		// in duration order, left a base-10 actor at 15 because the discarded
		// remainder of the first removal was never accounted for. What this
		// call could not deliver is redistributed onto a still-active sibling
		// of the same kind (see redistributeShortfall), EXCEPT for Health:
		// its clamp is the MaxHP ceiling, reachable by ordinary healing that
		// has nothing to do with any effect, so there is no effect-free base
		// to redistribute against the way Speed, ScanRange and Protection
		// each have one.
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
		w.clearFelled(ti)
	}
}

// redistributeShortfall keeps a derived value's invariant intact when a clamp
// truncates what one write delivers: the entity's current value must stay
// exactly reconstructible as an effect-free base plus the sum of every active
// effect's own stored magnitude, so the NEXT writer of the same kind — an
// expiry, an attach, SetDerived's fresh base, SetCombat's protection loop —
// still sees the correct total rather than one degraded by a clamp two
// writers back.
//
// shortfall is delivered minus intended: positive when the clamp gave back
// MORE than the record on its own called for (a floor bit under a
// still-negative remainder), negative when it gave back LESS (a ceiling). It
// is folded onto ONE still-active record of the same kind and target — the
// first in canonical (target, spell) order, skipping index skip (the record
// whose own operation produced the shortfall; pass -1 when none applies, as
// SetDerived and SetCombat's protection loop do, since neither is removing a
// record). No sibling to fold onto (kind not active at all, or this is the
// last one and the base itself is why the clamp fired) leaves nothing to
// correct, and the call is a no-op.
//
// THIS IS A CHOICE, NOT THE ONLY CORRECT ONE, and it has a KNOWN COST:
// SetDerived's own doc says active spell deltas are "re-applied to the fresh
// base," which reads naturally as the RULE's own nominal magnitude, and a
// record that has absorbed another record's shortfall no longer holds that
// nominal number — a level-up recompute that lands while a redistributed
// sibling is still active combines the fresh base with an adjusted, not
// nominal, total. The alternative — leave every record's stored magnitude
// alone and let a clamped removal simply discard what it could not deliver —
// is what R3-A1 measured: a base-10 actor left at 15 with no record of the
// affected actor's own further recompute at all. Reversal exactness for the
// SAME base is the invariant spec.md states and round3-review.md measured;
// exactness of a LATER, DIFFERENT base's recompute against a SIBLING this
// clamp had to touch is the narrower, second-order case this trades away.
// DIV-053 records it.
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

func (w *World) effectDelta(target EntityID, kind EffectKind) int32 {
	var out int32
	for _, e := range w.attached {
		if e.Target == target && e.Kind == kind && e.Mode&EffectContinuous == 0 {
			out += e.Magnitude
		}
	}
	return out
}

// attachEffect applies, refreshes, or replaces one effect using the decoded
// same-id and Bless/Curse annihilation rules.
func (w *World) attachEffect(target, caster EntityID, rule SpellRule, kind EffectKind, magnitude int32, duration uint16, mode EffectMode) bool {
	ti := indexOfEntity(w.entities, target)
	if ti < 0 || duration == 0 && !w.spellRow().pulseBeforeFreeze || kind == EffectNone && !secondBlankCurse(w.spellRow(), rule) {
		return false
	}
	magnitude = w.landingMagnitude(ti, rule, kind, magnitude)
	poison := areaRow(rule.arm()).poison && mode&EffectContinuous != 0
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
			// Every effect is applied at attachment time. Continuous means the same
			// ordinary apply is repeated each eighth tick; it does not postpone the
			// first application until the countdown happens to reach a multiple of 8.
			//
			// THE STORED MAGNITUDE BECOMES WHAT LANDED, for every kind whose magnitude
			// IS a state delta and every mode whose expiry reverses it. That is what
			// makes apply and expire exact inverses under the clamps. A CONTINUOUS
			// effect is excluded because its stored magnitude is re-applied on every
			// eighth tick rather than reversed: a continuous heal that clamped at full
			// health once would otherwise be re-applied as zero for the rest of its
			// life.
			if poison && w.spellRow().second(rule).skipsFirstHealth {
				return true
			}
			w.applyAttachedAt(i, ti, poison)
			return true
		},
		setPresent:       func() { w.setNativeAttachedEffectMask(target, rule.ID, true) },
		commit:           func(bool) *World { return w },
		zeroAbsentCaster: true,
	})
}

type effectAttachmentAdapter struct {
	unapply           func(int) bool
	remove            func(int) bool
	apply             func(int) bool
	applyBeforeInsert func(EffectKind, int32) bool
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
	if exists && keepsLargerOnRepeat(w.spellRow(), rule) && mode&(EffectDuration|EffectContinuous) != 0 {
		// The standing record is kept: its delta comes off, it takes the
		// larger signed magnitude and the larger duration, and the kept
		// magnitude goes on again, except for Poison Cloud (R2-ENGINE-986).
		if !backing.unapply(i) {
			return false
		}
		e := &w.attached[i]
		e.Magnitude = renewedMagnitude(w.spellRow(), rule, e.Magnitude, magnitude)
		e.Remaining = max(e.Remaining, duration)
		if !areaRow(rule.arm()).poison {
			if !backing.apply(i) {
				return false
			}
		}
		backing.commit(true)
		return true
	}
	if exists {
		if mode&EffectContinuous != 0 {
			w.attached[i].Remaining = duration
			if backing.setPresent != nil {
				backing.setPresent()
			}
			backing.commit(false)
			return true
		}
		if !backing.remove(i) {
			return false
		}
	}
	if backing.applyBeforeInsert != nil && !backing.applyBeforeInsert(kind, magnitude) {
		return false
	}
	i, _ = effectIndex(w.attached, target, rule.ID)
	e := ActiveEffect{Target: target, Caster: caster, HasCaster: indexOfEntity(w.entities, caster) >= 0, Spell: rule.ID, Kind: kind, Mode: mode, Magnitude: magnitude, Remaining: duration}
	if !e.HasCaster && backing.zeroAbsentCaster {
		// An absent source is not an entity reference. Keep the same canonical
		// zero payload used by imported attachments and detached casters.
		e.Caster = 0
	}
	w.attached = append(w.attached, ActiveEffect{})
	copy(w.attached[i+1:], w.attached[i:])
	w.attached[i] = e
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
// of a new attach and of a renewal. A duration record then stores what
// landed; poison applies its own health change.
func (w *World) applyAttachedAt(i, ti int, poison bool) {
	e := w.attached[i]
	if poison {
		w.applyPoisonAttachment(i, ti)
	} else if applied, moved := w.applyEffectDelta(ti, e.Kind, e.Magnitude); moved && e.Mode&EffectContinuous == 0 {
		w.attached[i].Magnitude = applied
	}
	w.clearFelled(ti)
}

func (w *World) awardPoisonTick(effectIndex, targetIndex int, damage int64) {
	e := &w.attached[effectIndex]
	if !e.HasCaster || damage == 0 {
		return
	}
	ci := indexOfEntity(w.entities, e.Caster)
	if ci < 0 || w.entities[ci].Dead() {
		e.HasCaster = false
		e.Caster = 0
		return
	}
	rule, ok := w.findSpell(uint32(e.Spell))
	if !ok {
		return
	}
	if !w.game.blow.poisonTickNoReaction {
		w.flipOnBlow(ci, targetIndex, blowDirect)
	}
	w.awardSpellDamage(ci, targetIndex, rule, damage)
}

type deathEffectRule uint8

const (
	deathEffectTeardown deathEffectRule = iota
	deathEffectTimerPass
)

// deathEffectRules is the per-game rule for a body's effects at death: the
// first game expires every attachment at teardown (MAGIC-399); the second
// game's death routine gives each effect passing the entry test duration 1
// and one timer call, leaves an effect failing the entry test until the body
// leaves the world, and keeps every timer running during the fall steps
// (R2-ENGINE-1790, R2-ENGINE-786). timerPass reports whether attachment i
// stays after the death pass; fallTimers reports whether fall steps tick every
// effect.
type deathEffectPolicy struct {
	timerPass  func(w *World, i int, present bool) bool
	fallTimers func() bool
}

var deathEffectRules = [...]deathEffectPolicy{
	deathEffectTeardown: {
		timerPass:  func(*World, int, bool) bool { return false },
		fallTimers: func() bool { return false },
	},
	deathEffectTimerPass: {
		timerPass: func(w *World, i int, present bool) bool {
			if !present {
				return false
			}
			if !effectIsTimed(w.attached[i].Mode) {
				return true
			}
			w.attached[i].Remaining = 1
			w.attached[i].Remaining--
			return w.attached[i].Remaining != 0
		},
		fallTimers: func() bool { return true },
	},
}

// expireBodyAttachments ends a body's attachments at teardown (MAGIC-399) or
// runs the game's death effect pass (deathEffectRules).
func (w *World) expireBodyAttachments(id EntityID) {
	present := indexOfEntity(w.entities, id) >= 0
	rule := &deathEffectRules[w.game.deathEffect]
	for i := 0; i < len(w.attached); {
		if w.attached[i].Target != id {
			i++
			continue
		}
		if rule.timerPass(w, i, present) {
			i++
			continue
		}
		if !w.removeAttachedAt(i) {
			i++
		}
	}
}

func (w *World) stepAttachedEffects() {
	for i := 0; i < len(w.attached); {
		e := &w.attached[i]
		if m := w.motionFor(e.Target); m != nil && m.Current && m.ActorAction == 0x10 {
			i++
			continue
		}
		if e.Spell == 0 && !deathEffectRules[w.game.deathEffect].fallTimers() {
			if ti := indexOfEntity(w.entities, e.Target); ti < 0 || !w.entities[ti].OrdinaryTargetable() {
				i++
				continue
			}
		}
		pulseFirst := w.spellRow().pulseBeforeFreeze || w.spellRow().pulseAboveCeiling
		if !effectIsTimed(e.Mode) || !pulseFirst && e.Remaining > 9600 {
			i++
			continue
		}
		beforeRemaining := e.Remaining
		if e.Mode&EffectContinuous != 0 && (pulseFirst || beforeRemaining > 0) && beforeRemaining%8 == 0 {
			if ti := indexOfEntity(w.entities, e.Target); ti >= 0 {
				if areaRow(w.spellArm(e.Spell)).poison {
					w.applyPoisonAttachment(i, ti)
				} else if _, ok := w.applyEffectDelta(ti, e.Kind, e.Magnitude); !ok && w.entities[ti].ActorLoad.Source.Class != 0 {
					i++
					continue
				}
				e = &w.attached[i]
				w.clearFelled(ti)
			}
		}
		if e.Remaining > 9600 {
			i++
			continue
		}
		if pulseFirst || e.Remaining > 0 {
			e.Remaining--
		}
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

package sim

import (
	"encoding/binary"
	"math"

	"againrom/pkg/rules"
)

// Rules is the immutable set of game parameters a mod may change. The zero
// Rules is the original game's.
type Rules = rules.Rules

// RulesParams are the parameters a Rules value is built from.
type RulesParams = rules.Params

// These types describe the events a mod receives and the effects it can request.
type (
	RuleEvent     = rules.Event
	RuleDecision  = rules.Decision
	RuleAttack    = rules.CastAttack
	RuleCalls     = rules.Calls
	RuleGain      = rules.Gain
	RuleRecipient = rules.Recipient
	RuleUnitText  = rules.UnitText
	ruleEventKind = rules.EventKind
)

// These event kinds select which rules the world calls.
const (
	RuleTraining       = rules.Training
	RuleExperience     = rules.Experience
	RuleAttackStarted  = rules.AttackStarted
	RuleAttackFinished = rules.AttackFinished
	RuleKill           = rules.Kill
	RuleDamage         = rules.Damage
	RuleSpellHit       = rules.SpellHit
	RuleBeforeDamage   = rules.BeforeDamage
)

// RuleMissed and RuleHarm are the answers to RuleBeforeDamage.
const RuleMissed = rules.Missed

func RuleHarm(n int64) int64 { return rules.HarmAnswer(n) }

// NewRules builds the Rules a RulesParams describes.
func NewRules(p RulesParams) (Rules, error) { return rules.New(p) }

// SetRules replaces the world's rules. A world is built with the original
// game's; a launch under a mod calls this once, before the first tick.
func (w *World) SetRules(r Rules) { w.rules = r }

// Rules returns the rules the world runs under.
func (w *World) Rules() Rules { return w.rules }

// SetSkillLevels replaces the six levels of a native actor and refreshes the
// range cache of its book. A source-backed actor takes its levels from its own
// source block, never from here.
func (w *World) SetSkillLevels(id EntityID, levels [skillSlots]int32) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class != 0 {
		return false
	}
	w.entities[i].Skill = levels
	RefreshBook(w.rules, &w.entities[i], w.spells)
	w.refreshSavedBookRoots(i)
	return true
}

// RepairNativeSkillLevels raises saved skills and their active combat terms.
// Every other current field retains its saved value.
func (w *World) RepairNativeSkillLevels(id EntityID, levels [skillSlots]int32) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class != 0 {
		return false
	}
	e := &w.entities[i]
	for j := 1; j < skillSlots; j++ {
		levels[j] = max(e.Skill[j], min(levels[j], w.rules.EffectiveSkillLimit()))
	}
	levels[0] = e.Skill[0]
	j := int(e.XPSlot)
	if j > 0 && j < skillSlots {
		e.adjustSkillAttack(e.Skill[j], levels[j])
	}
	return w.SetSkillLevels(id, levels)
}

func (e *Entity) adjustSkillAttack(old, level int32) {
	adjustSkillAttack(&e.ToHit, &e.DamageBase, old, level)
}

func adjustSkillAttack(toHit, damageBase *int32, old, level int32) {
	*toHit += rules.SkillToHit(level) - rules.SkillToHit(old)
	*damageBase += rules.SkillDamage(level) - rules.SkillDamage(old)
}

// wornSkillBonus folds the class-selected skill family of the worn items;
// the General slot takes none.
func (w *World) wornSkillBonus(i int, slot int32) int32 {
	if i >= len(w.equipment) || slot == 0 {
		return 0
	}
	return skillBonusOf(&w.equipment[i], w.positions[w.entities[i].ID], !skillMage(w.entities[i]), slot)
}

func skillBonusOf(worn *[EquipSlots]ItemInstance, places []Position, fighter bool, slot int32) int32 {
	var total int32
	for _, item := range Worn(worn, places...) {
		for _, effect := range item.Effects {
			row := WornEffectOf(effect.Kind)
			if row.Field == WornSkill && row.Slot == int(slot) && row.Allows(fighter) {
				total += ItemEffectScalar(effect)
			}
		}
	}
	return total
}

// trainedSkill is the level a slot has been trained to: a source-backed Human
// keeps it in the base block; a native actor's levels include the worn bonus.
func (w *World) trainedSkill(ai int, slot int32) int32 {
	a := &w.entities[ai]
	if a.ActorLoad.Source.Class == 2 {
		return int32(int16(uint16(a.ActorLoad.Source.Base[2+2*slot]) | uint16(a.ActorLoad.Source.Base[3+2*slot])<<8))
	}
	return a.TrainedSkills(w.nativeSkillBonuses(ai))[slot]
}

// skillAwardProfile is the steps of the skill award that differ by game. The
// first game's award is firstGameSkillAward.
type skillAwardProfile struct {
	// offMainDivisor, when positive, pays ceil(X / offMainDivisor) into a
	// skill that is neither the actor's main skill nor freeSkill.
	offMainDivisor int64
	freeSkill      int32
	// raise: the test that raises a skill (skillRaises).
	raise skillRaiseRule
	// spellNeedsMage: spell damage pays a mage alone, and a kill credited
	// to a spell calls no award for a non-mage.
	spellNeedsMage bool
	// victimKinds, when positive, is how many victim kinds the kill route
	// counts per attacker; an award for a counted kind pays 10X / (n + 10).
	victimKinds int
	// attachAward: Slow, Curse and Stone Curse pay the 3% pseudo-damage award
	// on attachment (MAGIC-ITEMTRAIN-116). The second game's point apply calls
	// no award slot for those arms (R2-ENGINE-2257).
	attachAward bool
	// loadLag is how many raises a loaded level may stand behind its
	// experience and stay: the next award catches it up (DIV-2473).
	loadLag int32
}

// sessionAwardDivisor divides the cap of one award on a session map
// (HERO-SKILLGATE-074, HERO-209, R2-ENGINE-486).
const sessionAwardDivisor = 5

// binaryMindGain is the Mind scaling in binary64 on the signed Mind,
// trunc(X × (Mind/30 + 0.25)), so a product just below a whole number
// truncates to the one under it (HERO-209).
func binaryMindGain(amount int64, mind int32) int64 {
	return doubleFromInt(min(amount, math.MaxInt32)).mul(doubleQuo(int64(mind), 30).add(doubleQuo(1, 4))).trunc()
}

// firstGameSkillAward is the first game's award.
var firstGameSkillAward = skillAwardProfile{attachAward: true, loadLag: 1}

// secondGameSkillAward is the second game's award (R2-ENGINE-480,
// R2-ENGINE-486, R2-ENGINE-488, R2-ENGINE-1156, R2-ENGINE-1157,
// R2-ENGINE-1158).
var secondGameSkillAward = skillAwardProfile{offMainDivisor: 8, freeSkill: 5, raise: raiseAtNextLevel,
	spellNeedsMage: true, victimKinds: maxVictimKinds}

// raisesSkill reports whether experience xp raises a skill whose trained
// level is level.
func (w *World) raisesSkill(xp, level int32) bool {
	return w.game.skillAward.raises(w.rules, xp, level)
}

func (p skillAwardProfile) raises(r Rules, xp, level int32) bool {
	return skillRaises[p.raise](r, xp, level)
}

// skillRaiseRule is the experience test that raises a trained level.
type skillRaiseRule uint8

const (
	raisePastOwnLevel skillRaiseRule = iota
	raiseAtNextLevel
)

// skillRaises: the first game raises a skill when its experience passes its
// own level's threshold; the second when it reaches the next level's.
var skillRaises = [...]func(r Rules, xp, level int32) bool{
	raisePastOwnLevel: func(r Rules, xp, level int32) bool { return xp > r.SkillXP(level) },
	raiseAtNextLevel:  func(r Rules, xp, level int32) bool { return xp >= r.SkillXP(level+1) },
}

// HeldSkillLevel is the trained level experience xp holds in the game of
// dialect d: the lowest level the award's raise test does not raise, at most
// the cap. A load repairs a stored level below it.
func HeldSkillLevel(d ScriptDialect, r Rules, xp int32) int32 {
	return newGameProfile(d).skillAward.heldLevel(r, xp)
}

func (p skillAwardProfile) heldLevel(r Rules, xp int32) int32 {
	level := int32(0)
	for level < r.SkillCap() && p.raises(r, xp, level) {
		level++
	}
	return level
}

// RepairedSkillLevel is the level a load gives a slot stored at level with
// experience xp in the game of dialect d. A level the experience has left
// behind by more than the game's lag takes the level the experience holds; a
// level of zero or at the cap stays (DIV-2473).
func RepairedSkillLevel(d ScriptDialect, r Rules, level, xp int32) int32 {
	p := newGameProfile(d).skillAward
	if level <= 0 || level >= r.SkillCap() || !p.raises(r, xp, level+p.loadLag) {
		return level
	}
	return p.heldLevel(r, xp)
}

func (w *World) writeTrainedSkill(i int, e *Entity, slot, level int32) {
	if s := &e.ActorLoad.Source; s.Class == 2 {
		at := 2 + 2*slot
		binary.LittleEndian.PutUint16(s.Base[at:], uint16(level))
		bonus := int32(int16(binary.LittleEndian.Uint16(s.Modifier[20+2*slot:])))
		e.Skill[slot] = w.rules.EffectiveSkill(level, bonus)
		binary.LittleEndian.PutUint16(s.Attack[at:], uint16(e.Skill[slot]))
		return
	}
	if !e.NativeTraining.Present {
		e.NativeTraining = NativeTraining{Present: true, Levels: e.TrainedSkills(w.nativeSkillBonuses(i))}
	}
	e.NativeTraining.Levels[slot] = level
	if slot > 0 && e.NativeBasis.BasePresent {
		at, word := 2+2*slot, uint16(level)
		e.NativeBasis.Base[at], e.NativeBasis.Base[at+1] = byte(word), byte(word>>8)
		e.NativeBasis.BaseKnown |= uint32(3) << at
	}
	e.Skill[slot] = w.rules.EffectiveSkill(level, w.wornSkillBonus(i, slot))
}

// setTrainedLevel gives entity i a trained level and the experience it starts at.
func (w *World) setTrainedLevel(i int, slot, level int32) {
	e := &w.entities[i]
	e.SkillXP[slot] = w.rules.SkillXP(level)
	if s := &e.ActorLoad.Source; s.Class == 2 {
		s.SkillXP[slot] = uint32(e.SkillXP[slot])
	}
	w.writeTrainedSkill(i, e, slot, level)
}

// changeSkill sets one trained level of entity i and derives what follows from
// it. A refused derive leaves him as he was.
func (w *World) changeSkill(i int, slot, level int32) bool {
	w.deriveAuthored(i)
	e := &w.entities[i]
	old := *e
	w.setTrainedLevel(i, slot, level)
	gain := uint32(e.SkillXP[slot] - old.SkillXP[slot])
	if e.ActorLoad.Source.Class == 2 {
		e.ActorLoad.Source.Experience += gain
		if !w.deriveSource(i) {
			*e = old
			return false
		}
		return true
	}
	if e.NativeBasis.ScalarIsKnown(ScalarU130) {
		e.NativeBasis.Scalars[ScalarU130] += gain
	}
	if slot == int32(e.XPSlot) && !skillMage(*e) {
		e.adjustSkillAttack(old.Skill[slot], e.Skill[slot])
	}
	RefreshBook(w.rules, e, w.spells)
	w.refreshSavedBookRoots(i)
	return true
}

type skillCredit struct {
	actor         int
	slot, level   int32
	cap           int64
	mage, payable bool
}

func (w *World) skillCredit(ai int, named int32, srcIdx int, admitted, explicit bool) (skillCredit, bool) {
	a := &w.entities[ai]
	if !a.GainsXP || !InPersistBand(a.TypeID) || w.build.SessionNoSkillAward && w.build.GameType != GameCooperative {
		return skillCredit{}, false
	}
	if srcIdx >= 0 {
		s := &w.entities[srcIdx]
		if w.paysNoReward(*s) && a.Humanoid || w.ownerPaysNothing(*s) {
			return skillCredit{}, false
		}
		// The shared sink bypasses ownership and protected-relation checks only
		// after the source has fallen below zero. A downed source at exactly zero
		// still takes both refusals.
		if !s.Dead() {
			if a.Owner == s.Owner || a.Owner == 0 {
				return skillCredit{}, false
			}
			// The refusal reads the victim's owner's relation toward the
			// attacker's.
			if w.relations.Locked(s.Owner, a.Owner) {
				return skillCredit{}, false
			}
		}
	}
	c := skillCredit{actor: ai, mage: skillMage(*a)}
	if !admitted {
		return c, true
	}
	if c.mage || explicit {
		if named <= 0 || named >= skillSlots {
			return c, true
		}
		c.slot = named
	} else {
		if named != 0 || a.XPSlot == 0 || int(a.XPSlot) >= skillSlots {
			return c, true
		}
		c.slot = int32(a.XPSlot)
	}
	if a.ActorLoad.Source.Class == 2 && !w.sourceDeriveReady(ai) {
		return c, true
	}
	if w.NativeTrainingNeedsProducer(a.ID) {
		return c, true
	}
	// The training cap applies to the trained base, never to the effective level.
	c.level = w.trainedSkill(ai, c.slot)
	if c.level >= w.rules.SkillCap() {
		return c, true
	}

	c.cap = int64(w.rules.SkillXP(c.level+1) - w.rules.SkillXP(c.level))
	if w.build.SessionMap {
		c.cap /= sessionAwardDivisor
	}
	c.payable = true
	return c, true
}

func (w *World) skillWorth(c skillCredit, amount int64, srcIdx int) int64 {
	a, slot := &w.entities[c.actor], c.slot
	award := w.game.skillAward
	gain := binaryMindGain(amount, a.Mind)
	if srcIdx >= 0 && award.victimKinds > 0 {
		if n, held := a.victimKinds.find(victimKind(w.entities[srcIdx])); held {
			gain = victimKindCut(gain, n)
		}
	}
	if d := award.offMainDivisor; d > 0 && slot != 0 && slot != award.freeSkill && slot != a.MainSkill {
		gain = (gain + d - 1) / d
	}
	return gain
}

func (w *World) awardSkill(ai int, named int32, amount int64, srcIdx int) bool {
	return w.awardExperience(ai, named, amount, srcIdx, "blow", true)
}

func (w *World) awardExperience(ai int, named int32, amount int64, srcIdx int, cause string, admitted bool) bool {
	if w.removedNow(w.entities[ai].ID) || srcIdx >= 0 && w.removedNow(w.entities[srcIdx].ID) {
		return false
	}
	listen := w.rules.Listens(rules.Experience)
	if !admitted && !listen {
		return false
	}
	c, offer := w.skillCredit(ai, named, srcIdx, admitted, false)
	if !offer || !c.payable && !listen {
		return false
	}
	worth := w.skillWorth(c, amount, srcIdx)
	var gain int64
	if c.payable {
		gain = min(worth, c.cap)
	}
	if listen {
		return w.decideExperience(c, srcIdx, cause, gain, worth)
	}
	return w.paySkill(c, gain)
}

func (w *World) paySkill(c skillCredit, gain int64) bool {
	ai, slot, level := c.actor, c.slot, c.level
	w.keepUnitView(ai)
	a := &w.entities[ai]
	if a.ActorLoad.Source.Class == 2 {
		return w.sourceSkillAward(ai, slot, int32(gain))
	}

	before := level
	a.SkillXP[slot] += int32(gain)
	if a.NativeBasis.ScalarIsKnown(ScalarU130) {
		a.NativeBasis.Scalars[ScalarU130] += uint32(gain)
	}
	if !w.raisesSkill(a.SkillXP[slot], before) {
		// The award itself restores the skills alone (UNIT-352).
		if a.Derived.Present && a.Skill != a.Derived.Skill {
			a.Skill = a.Derived.Skill
			RefreshBook(w.rules, a, w.spells)
			w.refreshSavedBookRoots(ai)
		}
		return false
	}
	w.deriveAuthored(ai)
	effective := a.Skill[slot]
	w.writeTrainedSkill(ai, a, slot, before+1)
	if !c.mage && slot == int32(a.XPSlot) && a.ActorLoad.Source.Class == 0 {
		a.adjustSkillAttack(effective, a.Skill[slot])
	}
	RefreshBook(w.rules, a, w.spells)
	w.refreshSavedBookRoots(ai)
	return true
}

// awardSpellDamage is the damage/pseudo-damage feed shared by book and item
// spells. A caster credits the row's school; a fighter leaves the name at zero
// so awardSkill substitutes the currently equipped weapon skill. The victim
// must be an owned non-human-participant actor and must have a health maximum
// for the proportional formula.
func (w *World) awardSpellDamage(ai, ti int, rule SpellRule, amount int64) {
	w.spellExperience(ai, ti, rule, amount, "spell")
}

// spellExperience pays nothing for a spell of a script: only the death it
// brings counts.
func (w *World) spellExperience(ai, ti int, rule SpellRule, amount int64, cause string) {
	if w.scripted.quiet || ai < 0 || ai >= len(w.entities) || ti < 0 || ti >= len(w.entities) {
		return
	}
	t := &w.entities[ti]
	if !w.computerControlledUnit(*t) || t.MaxHP <= 0 {
		return
	}
	named, admitted := w.spellSkill(ai, rule)
	w.awardExperience(ai, named, xpRaw(t.ExperienceValue(), amount, t.MaxHP), ti, cause, admitted)
}

// spellSkill is the skill the harm of a spell trains in unit ai: a mage's
// school, else the weapon in hand, named 0, where the game admits it.
func (w *World) spellSkill(ai int, rule SpellRule) (named int32, admitted bool) {
	if skillMage(w.entities[ai]) {
		return int32(rule.School), true
	}
	return 0, !w.game.skillAward.spellNeedsMage
}

// awardBookCast is the hero book-cast school experience award (MAGIC-501,
// R2-ENGINE-2256): it reads Mana Cost and Sphere from the world's Spells
// table row at spellID, never from the book's cached Spell+0x0c word.
func (w *World) awardBookCast(ci int, spellID uint16) {
	if ci < 0 || ci >= len(w.entities) || spellID == 0 {
		return
	}
	row, ok := w.findSpell(uint32(spellID))
	if !ok || row.School == 0 {
		return
	}
	w.awardExperience(ci, int32(row.School), (int64(max(row.ManaCost, 0))+1)/2, -1, "book", true)
}

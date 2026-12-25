package sim

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// SourceActor is the source-derived actor's integer runtime basis. Stats and
// the four blocks keep their serialized widths, including unmaintained words;
// Wide keeps the whole value of a number its field is too narrow for, and is
// read and written through Number and SetNumber.
// Class 1 is Unit; 2 is Human or Humanoid (the same vt+50). Class zero is the
// old-native compatibility arm, never a test of whether a saved word is zero.
type SourceActor struct {
	Class                            uint8
	Stats                            [14]uint16
	Attack, Base                     [24]byte
	Defence                          [22]byte
	Modifier                         [64]byte
	SkillXP                          [6]uint32
	Experience                       uint32
	ManaFloor, Sight, TypeID         uint16
	MoverSpeed                       uint8
	Fighter, HasSpellbook, HasOwner  bool
	ManaReservePercent               uint32
	Reach, AttackCharge, AttackRelax uint8
	EquipmentRuntimePresent          bool
	Wide                             [SourceNumbers]int32
}

// SourceDerive is pure arithmetic over this value and the signed container
// accumulator. The loader supplies the versioned rule, not a closure over game,
// UI, table, time, or another world. It is rebound before a native world can
// execute source producers. It is never run just to read or load an actor.
type SourceDerive func(SourceActor, int32, Rules) (SourceActor, error)

func (w *World) BindSourceDerive(rule SourceDerive) { w.sourceDerive = rule }

func (s SourceActor) Validate() error {
	if s.Class > 2 || s.Class == 0 && s != (SourceActor{}) {
		return fmt.Errorf("sim: invalid source actor class/residue")
	}
	if s.Class != 0 && s.Attack[16] > 5 {
		return fmt.Errorf("sim: invalid source actor active skill")
	}
	if !s.EquipmentRuntimePresent && (s.Reach != 0 || s.AttackCharge != 0 || s.AttackRelax != 0) {
		return fmt.Errorf("sim: source equipment runtime has no presence")
	}
	return nil
}

// sourceNow overlays pools and progression that the combat core owns. No
// inventory sum, current load or capacity is reconstructed here.
func (e Entity) SourceNow() SourceActor {
	s := e.ActorLoad.Source
	if s.Class == 0 {
		return s
	}
	s.Stats[4], s.Stats[5], s.Stats[6] = uint16(e.HumanMovement.RawSpeed), uint16(e.ActorLoad.OwnWeight), intmath.Word(e.Load)
	if !e.HumanMovement.Present {
		s.Stats[4] = intmath.Word(e.Speed)
	}
	// Death/revival owns a direct live defence shift, independently of the
	// modifier block. A later equipment virtual must see that current value.
	for _, v := range [...]struct {
		n SourceNumber
		v int32
	}{{NumberCapacity, e.Capacity}, {NumberHealth, e.HP}, {NumberHealthMax, e.MaxHP}, {NumberMana, e.Mana}, {NumberManaMax, e.MaxMana},
		{NumberDefence, e.Defence}, {NumberAbsorption, e.Absorption}} {
		s.SetNumber(v.n, v.v)
	}
	if s.EquipmentRuntimePresent {
		s.Reach, s.AttackCharge, s.AttackRelax = e.Reach, intmath.Byte(e.AttackCharge), intmath.Byte(e.AttackRelax)
	}
	for i := range s.SkillXP {
		s.SkillXP[i] = uint32(e.SkillXP[i])
	}
	return s
}

func (e *Entity) setCurrentHealth(value int32) {
	if e.Undying && value < undyingHealthFloor {
		value = undyingHealthFloor
	}
	e.HP = value
	if e.CheatKilled && e.Alive() {
		// Raised before its fall began.
		e.CheatKilled = false
	}
	if e.ActorLoad.Source.Class != 0 {
		e.ActorLoad.Source.SetNumber(NumberHealth, value)
	}
}

func (e *Entity) setCurrentMana(value int32) {
	e.Mana = value
	if e.ActorLoad.Source.Class != 0 {
		e.ActorLoad.Source.SetNumber(NumberMana, value)
	}
}

func (e *Entity) setCurrentDefence(value int32) {
	e.Defence = value
	if e.ActorLoad.Source.Class != 0 {
		e.ActorLoad.Source.SetNumber(NumberDefence, value)
	}
}

// halvedDefence is the defence a fall leaves: half, truncated toward zero
// (AI-1000, R2-ENGINE-2213).
func halvedDefence(d int32) int32 { return d / 2 }

// doubledDefence is the defence a revival leaves.
func doubledDefence(d int32) int32 { return intmath.Add32(d, d) }

func (w *World) sourceMutationReady(i int) bool {
	e := w.entities[i]
	if !e.ActorLoad.Present {
		return true
	}
	if e.Capacity == 0 {
		return false
	}
	return w.sourceDeriveReady(i)
}

func (w *World) sourceDeriveReady(i int) bool {
	e := w.entities[i]
	if e.ActorLoad.Source.Class != 2 {
		return true
	}
	if w.sourceDerive == nil {
		return false
	}
	// Refuse an unsupported numeric domain before any item, sack, spell or
	// purse writer runs. Valid source attributes only decrease at this pass.
	_, err := w.sourceDerive(e.SourceNow(), e.ActorLoad.Accumulator, w.rules)
	return err == nil
}

// sourcePotion takes the live attribute and current-pool arms followed by the
// generic effect tail's vt+50. Permanent attributes do not increment the cap
// modifier bytes; the cap can consume a potion without a gain.
func (w *World) sourcePotion(i int, kind uint8, amount int32) bool {
	e := &w.entities[i]
	s := e.SourceNow()
	if s.Class != 2 || w.sourceDerive == nil {
		return false
	}
	if w.clearsSpeedModifier(int16(binary.LittleEndian.Uint16(s.Modifier[4:]))) {
		binary.LittleEndian.PutUint16(s.Modifier[4:], 0)
	}
	switch kind {
	case 2, 3, 4, 5:
		slot := [...]int{0, 0, 0, 2, 1, 3}[kind]
		// The cap bounds his own value as it does a native hero's
		// (mapload.PotionHeadroom), not the items above it.
		own := intmath.Add32(s.Number(NumberBody+SourceNumber(slot)), -s.Number(NumberModBody+SourceNumber(slot)))
		capBase := w.rules.StatCapBase(!s.Fighter, rules.FemaleHeroTypeID(int32(s.TypeID)))[slot]
		s.AddNumber(NumberBody+SourceNumber(slot), min(amount, rules.PotionRoom(capBase, own)))
	case 6:
		s.SetNumber(NumberHealth, potionPool(e.HP, e.MaxHP, amount))
	case 9:
		s.SetNumber(NumberMana, potionPool(e.Mana, e.MaxMana, amount))
	default:
		return false
	}
	n, err := w.sourceDerive(s, e.ActorLoad.Accumulator, w.rules)
	if err != nil {
		return false
	}
	w.finishSourceDerive(i, n)
	return true
}

func (w *World) sourceEffect(i int, kind EffectKind, amount int32) (int32, bool) {
	return w.sourceEffectIn(i, kind, amount, 0, true)
}

func (w *World) sourceEffectMode(i int, kind EffectKind, amount int32, mode EffectMode) (int32, bool) {
	return w.sourceEffectIn(i, kind, amount, mode, true)
}

// sourceEffectOnCandidate is sourceEffect on a private candidate that its
// owner discards whole on failure, so it copies nothing.
func (w *World) sourceEffectOnCandidate(i int, kind EffectKind, amount int32) (int32, bool) {
	return w.sourceEffectIn(i, kind, amount, 0, false)
}

func (w *World) sourceEffectIn(i int, kind EffectKind, amount int32, mode EffectMode, isolate bool) (int32, bool) {
	if kind == EffectNone {
		if w.deriveSource(i) {
			return 0, true
		}
		return 0, false
	}
	key := OriginalEffectKind(kind)
	if key == 0 {
		return 0, false
	}
	// Keep the existing non-resurrection rule for spell effects. Equipment
	// virtuals use their direct source dispatcher instead of this admission.
	if kind == EffectHealth && amount > 0 && !w.entities[i].Alive() {
		return 0, true
	}
	effect := ItemEffect{Kind: key, Mode: uint8(mode), Operand: uint32(amount)}
	if !isolate {
		if !w.sourceItemEffect(i, effect, 1) {
			return 0, false
		}
		return amount, true
	}
	n := w.sourceMutationCopy(i)
	if !n.sourceItemEffect(i, effect, 1) {
		return 0, false
	}
	*w = n
	return amount, true
}

func (w *World) sourceSkillAward(i int, slot int32, gain int32) bool {
	e := &w.entities[i]
	s := e.SourceNow()
	base := int32(int16(binary.LittleEndian.Uint16(s.Base[2+2*slot:])))
	s.SkillXP[slot] += uint32(gain)
	s.Experience += uint32(gain)
	raised := w.raisesSkill(int32(s.SkillXP[slot]), base)
	if raised {
		binary.LittleEndian.PutUint16(s.Base[2+2*slot:], uint16(base+1))
		n, err := w.sourceDerive(s, e.ActorLoad.Accumulator, w.rules)
		if err != nil {
			return false
		}
		w.finishSourceDerive(i, n)
		return true
	}
	// The no-raise tail restores only class skills from base plus modifier.
	for j := 1; j <= 5; j++ {
		level := w.rules.EffectiveSkill(int32(int16(binary.LittleEndian.Uint16(s.Base[2+2*j:]))), int32(int16(binary.LittleEndian.Uint16(s.Modifier[20+2*j:]))))
		if !w.rules.UnflooredSkill() {
			level = min(level, w.rules.SkillCap())
		}
		binary.LittleEndian.PutUint16(s.Attack[2+2*j:], uint16(level))
		e.Skill[j] = level
	}
	e.ActorLoad.Source = s
	// The lift adds to the source terms, so start from them as publishSource
	// does; an award that raises nothing then leaves the combat block fixed.
	e.ToHit, e.DamageBase = s.Number(NumberToHit), s.Number(NumberDamageBase)
	e.liftEffectiveSkills(w.rules)
	e.SkillXP[slot] = int32(s.SkillXP[slot])
	return false
}

func (w *World) deriveSource(i int) bool {
	e := &w.entities[i]
	s := e.SourceNow()
	if s.Class == 0 {
		return false
	}
	if s.Class == 1 {
		floor := s.Number(NumberManaMax)
		if s.HasOwner {
			floor = manaFloorOf(floor, s.ManaReservePercent)
		}
		s.SetNumber(NumberManaFloor, floor)
		e.ActorLoad.Source = s
		return true
	}
	if w.sourceDerive == nil {
		return false
	}
	n, err := w.sourceDerive(s, e.ActorLoad.Accumulator, w.rules)
	if err != nil {
		return false
	}
	w.finishSourceDerive(i, n)
	return true
}

// Active-skill terms of the attack block: three times the level joins the
// to-hit and a fifth of it the damage base (pkg/data restores the same pair).
const (
	skillToHitPerLevel = 3
	skillDamageDivisor = 5
)

// liftEffectiveSkills raises the live skill levels of a source-backed Human
// from the original domain to base plus bonus. The source block holds the
// level the original writes: base plus bonus clamped to the training cap. A
// slot whose stored level sits at that clamp and whose base plus bonus is
// higher takes the higher level, and the active slot's to-hit and damage base
// take the extra terms that level adds. The source block itself is not
// touched, so a SAVE writes the original's bytes and the next LOAD lifts again.
func (e *Entity) liftEffectiveSkills(r Rules) {
	s := &e.ActorLoad.Source
	if s.Class != 2 {
		return
	}
	for j := 1; j <= 5; j++ {
		stored := int32(int16(binary.LittleEndian.Uint16(s.Attack[2+2*j:])))
		if stored != rules.ROM1SkillCap && stored != r.SkillCap() {
			continue
		}
		base := int32(int16(binary.LittleEndian.Uint16(s.Base[2+2*j:])))
		bonus := int32(int16(binary.LittleEndian.Uint16(s.Modifier[20+2*j:])))
		effective := r.EffectiveSkill(base, bonus)
		if effective <= stored {
			continue
		}
		e.Skill[j] = effective
		if int(s.Attack[16]) == j {
			e.ToHit += skillToHitPerLevel * (effective - stored)
			e.DamageBase += effective/skillDamageDivisor - stored/skillDamageDivisor
		}
	}
}

// liftActiveSkillTerms adds to the to-hit and damage base of a source-backed
// Human the terms its lifted active skill carries above the source level. The
// saved profile holds those two numbers in the original domain, so a profile
// import that follows the skill lift restores them here.
func (e *Entity) liftActiveSkillTerms() {
	s := &e.ActorLoad.Source
	j := int(e.XPSlot)
	if s.Class != 2 || j < 1 || j > 5 {
		return
	}
	stored := int32(int16(binary.LittleEndian.Uint16(s.Attack[2+2*j:])))
	if e.Skill[j] <= stored {
		return
	}
	e.ToHit += skillToHitPerLevel * (e.Skill[j] - stored)
	e.DamageBase += e.Skill[j]/skillDamageDivisor - stored/skillDamageDivisor
}

func (w *World) finishSourceDerive(i int, s SourceActor) {
	w.publishSourceDerived(i, s)
	RefreshBook(w.rules, &w.entities[i], w.spells)
	w.refreshSavedBookRoots(i)
}

func (w *World) publishSourceDerived(i int, s SourceActor) {
	// Retire the construction-time current-profile cache, not this full
	// source basis. The legacy tag name predates source-backed producers.
	w.entities[i].retireCurrentProfile()
	w.publishSource(i, s)
}

func (w *World) publishSource(i int, s SourceActor) {
	e := &w.entities[i]
	e.NativeTraining = NativeTraining{}
	e.NativeClass = NativeClass{}
	e.ActorLoad.Source = s
	e.RotationSpeed = int32(s.MoverSpeed)
	// Keep the turn rate current in a frozen imported mover.
	if m := w.motionFor(e.ID); m != nil {
		EditMoverHead(m.Mover[:], func(h *MoverHead) { h.Rate = s.MoverSpeed })
	}
	// Settle an active turn when a derive removes its rate (MOVE-TURN-044).
	// ROM1's zero-rate lifecycle remains Unknown.
	if e.RotationSpeed <= 0 && e.Turning() {
		e.Facing = e.DesiredFacing
		e.TurnState.Active = false
		e.clearTurn()
	}
	if s.EquipmentRuntimePresent {
		e.Reach, e.AttackCharge, e.AttackRelax = s.Reach, int32(s.AttackCharge), int32(s.AttackRelax)
	}
	e.Load, e.Capacity, e.Speed, e.SpeedModifier = int32(int16(s.Stats[6])), s.Number(NumberCapacity), int32(int16(s.Stats[4])), 0
	e.HumanMovement = HumanMovement{Present: true, RawSpeed: int16(s.Stats[4]), NativeSpeed: e.Speed, Load: e.Load, Capacity: e.Capacity}
	e.HP, e.MaxHP, e.Mana, e.MaxMana = s.Number(NumberHealth), s.Number(NumberHealthMax), s.Number(NumberMana), s.Number(NumberManaMax)
	e.HealthRegenPeriod, e.ManaRegenPeriod = int32(int16(s.Stats[10])), int32(int16(s.Stats[13]))
	e.Reaction, e.Mind, e.Spirit = s.Number(NumberReaction), s.Number(NumberMind), s.Number(NumberSpirit)
	e.ScanRange = uint8(min(s.Sight>>8, 255))
	e.HealthRegeneration, e.ManaRegeneration = s.Number(NumberModHealthRegeneration), s.Number(NumberModManaRegeneration)
	e.ToHit = s.Number(NumberToHit)
	e.DamageBase, e.DamageSpread, e.SecondBase, e.SecondSpread = s.Number(NumberDamageBase), s.Number(NumberDamageSpread), s.Attack[17], s.Attack[18]
	e.Defence, e.Absorption = s.Number(NumberDefence), s.Number(NumberAbsorption)
	e.XPSlot = s.Attack[16]
	for j := range e.Skill {
		e.Skill[j] = int32(int16(binary.LittleEndian.Uint16(s.Attack[2+2*j:])))
		e.SkillXP[j] = int32(s.SkillXP[j])
	}
	for j := range e.Protection {
		e.Protection[j] = int32(int16(binary.LittleEndian.Uint16(s.Defence[6+2*j:])))
		e.Resistance[j] = s.Defence[17+j]
	}
	e.liftEffectiveSkills(w.rules)
	if s.Attack[19] == 0 && s.Attack[20] == 0 {
		e.SecondaryDamage = SecondaryDamage{}
	} else {
		// Current source selectors are one-based indexes into the retained
		// protection block, as on the original current-profile import door.
		if s.Attack[21] >= 1 && s.Attack[21] <= 5 {
			e.SecondaryDamage = SecondaryDamage{s.Attack[19], s.Attack[20], s.Attack[21] - 1}
		}
	}
}

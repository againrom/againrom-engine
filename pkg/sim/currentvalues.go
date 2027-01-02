package sim

import (
	"fmt"
	"reflect"
	"slices"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// ActorNumericResidue keeps a number its record field does not give back.
// Wire is the field: the nearest value it holds, or an older SAVE's low bits.
// The value is the field as LOAD reads it plus Lift.
type ActorNumericResidue struct {
	Field uint8
	Wire  uint32
	Lift  int64
}

type ActorMovementFallback struct {
	WireSpeed   int16
	NativeSpeed int32
}

// ActorSpeedSplit keeps a native Human's Speed and SpeedModifier where the
// speed word and modifier word a SAVE writes do not return them. Each pair
// applies only while its wire still matches the document.
type ActorSpeedSplit struct {
	SpeedWire, ModifierWire uint16
	Speed, Modifier         int32
}

// ActorRuntimeType retains a distinct gameplay type while its ordinary
// arithmetic type remains unchanged.
type ActorRuntimeType struct {
	Wire  uint16
	Value int32
}

// ActorRuntimeCoordinate is the runtime-id pair an older SAVE wrote beside a
// renumbered record. SAVE writes none; LOAD reads it and keeps the saved id.
type ActorRuntimeCoordinate struct {
	Wire, Value uint32
}

// ActorDeadSourceHealth retains an older SAV's virtual body source HP until
// the body's next decay. An edited ordinary HP wins.
type ActorDeadSourceHealth struct {
	Wire, Value int16
}

type ActorManaReserve struct {
	Wire, Value, OwnerKey uint32
}

type ActorClassAbsence struct {
	Wire     uint8
	Humanoid bool
}

// ActorValues contains policy and operands absent from ordinary SAV fields.
// Width lifts apply only while their wire anchor still matches the document.
type ActorValues struct {
	SourceBound, LoadPresent, MovementPresent                bool
	SourceClass                                              uint8
	EquipmentRuntimePresent                                  bool
	NativeClassPresent                                       bool                    `json:",omitempty"`
	MovementFallback                                         *ActorMovementFallback  `json:",omitempty"`
	SpeedSplit                                               *ActorSpeedSplit        `json:",omitempty"`
	ItemSpeed                                                *int32                  `json:",omitempty"`
	PackIndex                                                PackIndex               `json:",omitempty"`
	RuntimeType                                              *ActorRuntimeType       `json:",omitempty"`
	RuntimeID                                                *ActorRuntimeCoordinate `json:",omitempty"`
	DeadSourceHealth                                         *ActorDeadSourceHealth  `json:",omitempty"`
	ClassAbsent                                              *ActorClassAbsence      `json:",omitempty"`
	RetainedDead                                             bool                    `json:",omitempty"`
	RetainedOwnerAbsent                                      *uint32                 `json:",omitempty"`
	RetainedCreditAbsent                                     *uint32                 `json:",omitempty"`
	CurrentTerminal                                          *CurrentTerminalActor   `json:",omitempty"`
	ManaReserve                                              *ActorManaReserve       `json:",omitempty"`
	PotionStats, PotionHeadroom                              [4]int32
	NativeGroup                                              *uint32 `json:",omitempty"`
	SuppressCorpseLoot                                       bool
	SuppressRewards                                          bool   `json:",omitempty"`
	Purse                                                    uint32 `json:",omitempty"`
	SeeInvisible                                             uint8
	AlwaysHits                                               bool
	Undying                                                  bool `json:",omitempty"`
	CheatKilled                                              bool `json:",omitempty"`
	DyingTime, XPValue, GoldChance, TreasureMin, TreasureMax int32
	XPValueKept                                              bool `json:",omitempty"`
	GainsXP                                                  bool
	LegacyBook                                               bool
	LegacyBookWire                                           *[32]byte `json:",omitempty"`
	ExtraSpells                                              uint32
	UnitXP                                                   *[skillSlots]int32 `json:",omitempty"`
	AttackNoticeCell                                         uint16
	AttackNoticeScans                                        uint8
	Widths                                                   []ActorNumericResidue  `json:",omitempty"`
	EffectWidths                                             []EffectNumericResidue `json:"-"`
	Decay                                                    DecayStage             `json:"-"`
	CorpseDecayed                                            bool                   `json:",omitempty"`
	// RaisedDying marks a dying body poison raised above 0 health, which
	// keeps its stage and countdown (UNIT-699).
	RaisedDying bool   `json:",omitempty"`
	Dwell       uint16 `json:"-"`

	// VictimKinds is the second game's repeated-victim list (DIV-4840); an
	// actor with an empty list writes none.
	VictimKinds []VictimKindCount `json:",omitempty"`
	// KindWord and MainSkill are the second game's kind word and main skill,
	// which its records hold in U148 and H1CC. An older SAVE writes neither:
	// the actor keeps the values its LOAD read from those records.
	KindWord     uint16 `json:",omitempty"`
	MainSkill    int32  `json:",omitempty"`
	AreaHitCount int32  `json:",omitempty"`
	CellMoveWord uint16 `json:",omitempty"`
	HandedOver   bool   `json:",omitempty"`
	// Derived is set while a placed Human's map record's values stand.
	Derived *DerivedWords `json:",omitempty"`
}

type actorNumericField struct {
	value  *int32
	width  uint8
	signed bool
}

// wire is the field a record gets for the value.
func (f actorNumericField) wire(e *Entity) uint32 {
	switch {
	case f.value == &e.TypeID:
		return uint32(uint16(e.TypeID))
	case f.width == 8:
		return uint32(intmath.Byte(*f.value))
	}
	return uint32(intmath.Word(*f.value))
}

// sourceResidueField is the Field of SourceNumber 0; the actor's own fields
// lie below it.
const sourceResidueField = 128

// Exceeds reports a residue whose value lies outside the signed word or the
// byte of its field, and not one that only corrects how the field reads.
func (x ActorNumericResidue) Exceeds() bool {
	if x.Field >= sourceResidueField {
		return true
	}
	fields := actorNumericFields(&Entity{})
	if int(x.Field) >= len(fields) {
		return false
	}
	f := fields[x.Field]
	v := f.decode(x.Wire) + x.Lift
	if f.width == 8 {
		return v < 0 || v > 255
	}
	return v < -1<<15 || v > 1<<15-1
}

// DamagePart is 0 for a residue of the damage base, 1 for one of the spread;
// ok is false for any other number.
func (x ActorNumericResidue) DamagePart() (part int, ok bool) {
	switch x.Field {
	case damageBaseField, sourceResidueField + uint8(NumberDamageBase):
		return 0, true
	case damageBaseField + 1, sourceResidueField + uint8(NumberDamageSpread):
		return 1, true
	}
	return 0, false
}

func (f actorNumericField) decode(wire uint32) int64 {
	v := int64(wire)
	if f.signed && wire&(uint32(1)<<(f.width-1)) != 0 {
		v -= int64(1) << f.width
	}
	return v
}

// SourceResidues are the residues of a record's source numbers.
func SourceResidues(s SourceActor) (out []ActorNumericResidue) {
	s.eachWide(func(n SourceNumber, held, v int32) {
		out = append(out, ActorNumericResidue{sourceResidueField + uint8(n), uint32(held), int64(v) - int64(held)})
	})
	return out
}

// RestoreNumber puts one residue of SourceResidues back over a field that
// still holds what the residue was taken from.
func (s *SourceActor) RestoreNumber(x ActorNumericResidue) error {
	n, next := SourceNumber(x.Field-sourceResidueField), int64(int32(x.Wire))+x.Lift
	if x.Field < sourceResidueField || n >= SourceNumbers || next < -1<<31 || next > 1<<31-1 {
		return fmt.Errorf("sim: invalid source number residue")
	}
	if f := s.field(n); f.held() == int32(x.Wire) {
		s.Wide[n] = 0
		widenField(f, &s.Wide[n], int32(next))
	}
	return nil
}

// damageBaseField is the Field of DamageBase below; DamageSpread's follows.
const damageBaseField = 11

func actorNumericFields(e *Entity) []actorNumericField {
	r := []actorNumericField{{&e.HP, 16, true}, {&e.MaxHP, 16, false}, {&e.Mana, 16, false}, {&e.MaxMana, 16, false},
		{&e.Speed, 16, true}, {&e.Reaction, 16, true}, {&e.Mind, 16, true}, {&e.Spirit, 16, true},
		{&e.ToHit, 16, true}, {&e.Defence, 16, true}, {&e.Absorption, 16, true}, {&e.DamageBase, 8, false}, {&e.DamageSpread, 8, false},
		{&e.HealthRegenPeriod, 16, true}, {&e.ManaRegenPeriod, 16, true}, {&e.HealthRegeneration, 16, true}, {&e.ManaRegeneration, 16, true},
		{&e.AttackCharge, 8, false}, {&e.AttackRelax, 8, false}, {&e.Load, 16, true}, {&e.Capacity, 16, true}, {&e.TypeID, 16, false}}
	for i := range e.Skill {
		r = append(r, actorNumericField{&e.Skill[i], 16, true})
	}
	for i := range e.Protection {
		r = append(r, actorNumericField{&e.Protection[i], 16, true})
	}
	return r
}

func (e Entity) Values() ActorValues {
	v := ActorValues{SourceBound: e.SourceBinding.Class != 0, LoadPresent: e.ActorLoad.Present, SourceClass: e.ActorLoad.Source.Class,
		NativeClassPresent:      e.NativeClass.Present,
		EquipmentRuntimePresent: e.ActorLoad.Source.EquipmentRuntimePresent, MovementPresent: e.HumanMovement.Present,
		PotionStats: e.PotionStats, PotionHeadroom: e.PotionHeadroom, SuppressCorpseLoot: e.SuppressCorpseLoot, SuppressRewards: e.SuppressRewards, Purse: e.Purse, SeeInvisible: e.SeeInvisible,
		AlwaysHits: e.AlwaysHits, Undying: e.Undying, CheatKilled: e.CheatKilled, DyingTime: e.DyingTime, XPValue: e.XPValue, XPValueKept: e.holdsHumanExperienceValue(), GoldChance: e.GoldChance, TreasureMin: e.TreasureMin, TreasureMax: e.TreasureMax,
		GainsXP: e.GainsXP, LegacyBook: e.Book.State == BookLegacy, ExtraSpells: e.KnownSpells & ^bookIDMask,
		AttackNoticeCell: e.attackNotice.Cell, AttackNoticeScans: e.attackNotice.Scans, Decay: e.Decay, CorpseDecayed: terminalRegistryActor(&e), Dwell: e.Dwell,
		RaisedDying: e.Decay == DecayFallen && LifeStanding.Holds(int64(e.HP), 0, false),
		VictimKinds: e.victimKinds.counts(), KindWord: e.KindWord, MainSkill: e.MainSkill, AreaHitCount: e.AreaHitCount, CellMoveWord: e.CellMoveWord, HandedOver: e.HandedOver, PackIndex: e.ownPackIndex()}
	if e.Derived.Present {
		d := e.Derived
		v.Derived = &d
	}
	if !e.Humanoid && e.SkillXP != ([skillSlots]int32{}) {
		xp := e.SkillXP
		v.UnitXP = &xp
	}
	if s := e.ActorLoad.Source; s.Class != 0 && int32(s.TypeID) != e.TypeID {
		v.RuntimeType = &ActorRuntimeType{Wire: s.TypeID, Value: e.TypeID}
	}
	if e.HumanMovement.Present && e.Speed != int32(e.HumanMovement.RawSpeed) {
		v.MovementFallback = &ActorMovementFallback{e.HumanMovement.RawSpeed, e.Speed}
	} else if !e.Humanoid && e.SpeedWord() != e.Speed && !e.HumanMovement.Present {
		// The record holds the floored word; the whole sum travels beside it.
		v.MovementFallback = &ActorMovementFallback{int16(e.SpeedWord()), e.Speed}
	}
	if e.Humanoid && e.ActorLoad.Source.Class == 0 {
		word, modifier := uint16(e.SpeedWord()), e.SpeedModifierWord()
		if word != uint16(e.Speed) || int32(int16(modifier)) != e.SpeedModifier {
			v.SpeedSplit = &ActorSpeedSplit{word, modifier, e.Speed, e.SpeedModifier}
		}
		if e.itemSpeedSet {
			item := e.itemSpeed
			v.ItemSpeed = &item
		}
	}
	for i, field := range actorNumericFields(&e) {
		if field.value == &e.TypeID && v.RuntimeType != nil {
			continue
		}
		wire := field.wire(&e)
		if lift := int64(*field.value) - field.decode(wire); lift != 0 {
			v.Widths = append(v.Widths, ActorNumericResidue{uint8(i), wire, lift})
		}
	}
	v.Widths = append(v.Widths, SourceResidues(e.SourceNow())...)
	if own := e.ActorLoad.OwnWeight; e.ActorLoad.Source.Class == 0 && int32(int16(own)) != own {
		held := int32(int16(intmath.Word(own)))
		v.Widths = append(v.Widths, ActorNumericResidue{sourceResidueField + uint8(NumberOwnWeight), uint32(held), int64(own) - int64(held)})
	}
	return v
}

// CurrentActorHealthFromWords resolves the two current pool fields used by
// provisional actor admission, where a width operand can turn a word that
// reads as dead into a living full value. Callers must have an exact current
// binding; original files without current metadata keep their ordinary
// admission. It owns no state and decodes exactly as restoreValues does.
func CurrentActorHealthFromWords(hp, maximum uint16, widths []ActorNumericResidue) (int32, int32, error) {
	values := [2]int32{int32(int16(hp)), int32(maximum)}
	signed := [2]bool{true, false}
	seen := [2]bool{}
	for _, x := range widths {
		if x.Field > 1 {
			continue
		}
		if seen[x.Field] {
			return 0, 0, fmt.Errorf("sim: invalid current numeric residue")
		}
		seen[x.Field] = true
		next, err := restoreNumericResidue(values[x.Field], 16, signed[x.Field], x)
		if err != nil {
			return 0, 0, err
		}
		values[x.Field] = next
	}
	return values[0], values[1], nil
}

// restoreNumericResidue applies one width operand while the value's low bits
// still equal the operand's wire anchor. The result is the canonical decode of
// those low bits plus the lift, so it does not depend on the high bits already
// held and applying the operand to an already lifted value changes nothing.
func restoreNumericResidue(value int32, width uint8, signed bool, x ActorNumericResidue) (int32, error) {
	mask := uint32(1)<<width - 1
	if x.Wire > mask || x.Lift == 0 {
		return 0, fmt.Errorf("sim: invalid current numeric lift")
	}
	if uint32(value)&mask != x.Wire {
		return value, nil
	}
	next := actorNumericField{width: width, signed: signed}.decode(x.Wire) + x.Lift
	if next < -1<<31 || next > 1<<31-1 {
		return 0, fmt.Errorf("sim: current numeric residue overflows")
	}
	return int32(next), nil
}

// liftSavedLevels takes back what a SAVE without a mod mark does to the attack
// block of a Human whose skill lies above the original cap: the level is
// written at the cap, and the active skill's to-hit and damage base without
// the terms above it. The residue of the level names the word it had.
func (e *Entity) liftSavedLevels(widths []ActorNumericResidue) {
	fields := actorNumericFields(e)
	for _, x := range widths {
		if int(x.Field) >= len(fields) {
			continue
		}
		for j := 1; j < skillSlots; j++ {
			level := int32(fields[x.Field].decode(x.Wire))
			if fields[x.Field].value != &e.Skill[j] || e.Skill[j] != rules.ROM1SkillCap || level <= rules.ROM1SkillCap {
				continue
			}
			e.Skill[j] = level
			if int(e.XPSlot) == j {
				e.ToHit = int32(int16(e.ToHit + rules.SkillToHit(level) - rules.SkillToHit(rules.ROM1SkillCap)))
				e.DamageBase = int32(uint8(e.DamageBase + rules.SkillDamage(level) - rules.SkillDamage(rules.ROM1SkillCap)))
			}
		}
	}
}

func (e *Entity) restoreValues(v ActorValues) error {
	if v.ClassAbsent != nil {
		p := v.ClassAbsent
		if !v.RetainedDead || v.SourceBound || v.SourceClass != 0 || p.Wire < 1 || p.Wire > 3 || p.Humanoid == (p.Wire != 1) {
			return fmt.Errorf("sim: invalid absent current actor class")
		}
		if e.SourceBinding.Class == p.Wire {
			e.Humanoid = p.Humanoid
		}
	}
	// A coordinate an older SAVE wrote is read and not applied: LOAD keeps the
	// saved id (SAV-1371).
	if v.RuntimeID != nil && (!v.SourceBound || e.SourceBinding.Class == 0 || v.RuntimeID.Wire > 65535 || v.RuntimeID.Wire == v.RuntimeID.Value) {
		return fmt.Errorf("sim: invalid current runtime coordinate")
	}
	e.liftSavedLevels(v.Widths)
	fields := actorNumericFields(e)
	seen := map[uint8]bool{}
	for _, x := range v.Widths {
		number := SourceNumber(x.Field - sourceResidueField)
		if source := x.Field >= sourceResidueField; seen[x.Field] || source && number >= SourceNumbers || !source && int(x.Field) >= len(fields) {
			return fmt.Errorf("sim: invalid current numeric residue")
		} else if seen[x.Field] = true; source {
			if a := &e.ActorLoad; number == NumberOwnWeight && a.Present && a.OwnWeight == int32(x.Wire) {
				a.OwnWeight = intmath.Clamp32(int64(a.OwnWeight) + x.Lift)
			}
			if e.ActorLoad.Source.Class != 0 {
				if err := e.ActorLoad.Source.RestoreNumber(x); err != nil {
					return err
				}
			} else if b := &e.NativeBasis; number == NumberBody && b.BodyKnown && b.Body == int32(x.Wire) {
				b.Body = intmath.Clamp32(int64(b.Body) + x.Lift)
			}
			continue
		}
		field := fields[x.Field]
		if v.RuntimeType != nil && field.value == &e.TypeID {
			return fmt.Errorf("sim: runtime type has conflicting operands")
		}
		next, err := restoreNumericResidue(*field.value, field.width, field.signed, x)
		if err != nil {
			return err
		}
		*field.value = next
	}
	if v.RuntimeType != nil {
		if v.SourceClass == 0 || v.RuntimeType.Value == int32(v.RuntimeType.Wire) {
			return fmt.Errorf("sim: invalid distinct runtime type operand")
		}
		if e.ActorLoad.Source.TypeID == v.RuntimeType.Wire {
			e.TypeID = v.RuntimeType.Value
		}
	}
	if v.NativeGroup != nil {
		e.Group = *v.NativeGroup
	} else {
		e.Group = e.SourceBinding.GroupSelector
	}
	if err := e.restoreKind(v); err != nil {
		return err
	}
	if v.ManaReserve != nil {
		if v.ManaReserve.Wire == v.ManaReserve.Value || v.ManaReserve.OwnerKey == 0 || v.SourceClass == 0 {
			return fmt.Errorf("sim: invalid distinct current mana reserve")
		}
		if e.ActorLoad.Source.HasOwner && e.ActorLoad.Source.ManaReservePercent == v.ManaReserve.Wire {
			e.ActorLoad.Source.ManaReservePercent = v.ManaReserve.Value
		}
	}
	e.PotionStats, e.PotionHeadroom = v.PotionStats, v.PotionHeadroom
	e.SuppressCorpseLoot, e.SeeInvisible, e.AlwaysHits, e.DyingTime = v.SuppressCorpseLoot, v.SeeInvisible, v.AlwaysHits, v.DyingTime
	e.SuppressRewards, e.Purse = v.SuppressRewards, v.Purse
	e.Undying = v.Undying
	e.CheatKilled = v.CheatKilled
	e.endPendingFall()
	if e.CheatKilled && (e.Alive() || e.Decay != DecayNone) {
		return fmt.Errorf("sim: cheat kill mark disagrees with health or decay")
	}
	e.XPValue, e.GoldChance, e.TreasureMin, e.TreasureMax, e.GainsXP = v.XPValue, v.GoldChance, v.TreasureMin, v.TreasureMax, v.GainsXP
	mode := BookPresent
	if v.LegacyBook {
		mode = BookLegacy
	}
	book, known, err := RestoreBookMode(e.Book, e.KnownSpells, mode, v.LegacyBookWire, v.ExtraSpells)
	if err != nil {
		return err
	}
	e.Book, e.KnownSpells = book, known
	if v.UnitXP != nil {
		if e.Humanoid {
			return fmt.Errorf("sim: Human XP duplicates ordinary fields")
		}
		e.SkillXP = *v.UnitXP
	}
	if !v.XPValueKept {
		e.refreshExperienceValue()
	}
	e.Decay, e.Dwell = v.Decay, v.Dwell
	if v.CorpseDecayed && (e.Alive() || e.Decay == DecayNone || e.Decay > decayLast || e.Dwell != 0) {
		return fmt.Errorf("sim: decayed corpse state disagrees with living or dwelling actor")
	}
	if e.spentCorpse() {
		e.DeathItem = DeathItemRoll{}
	}
	e.CorpseDecayed = v.CorpseDecayed || e.legacySpentCorpse()
	e.settleCorpse()
	e.attackNotice = attackNotice{Cell: v.AttackNoticeCell, Scans: v.AttackNoticeScans}
	// A SAV without the split operand whose derived word differs from the
	// speed word predates the split: its mover byte follows the former
	// order. One derive makes the turn rate agree from the first tick.
	if v.SpeedSplit == nil && e.nativeHumanoid() {
		if word, _ := humanSpeedWord(e.Speed, e.SpeedModifier, e.Load, e.Capacity); word != e.Speed {
			e.deriveNativeHumanSpeed()
		}
	}
	kinds, err := victimKindListOf(v.VictimKinds)
	if err != nil {
		return err
	}
	e.victimKinds = kinds
	if v.KindWord != 0 || v.MainSkill != 0 {
		e.KindWord, e.MainSkill = v.KindWord, v.MainSkill
	}
	if v.AreaHitCount != 0 {
		e.AreaHitCount = v.AreaHitCount
	}
	if v.CellMoveWord != 0 {
		e.CellMoveWord = v.CellMoveWord
	}
	e.HandedOver = e.HandedOver || v.HandedOver
	e.Derived = DerivedWords{}
	if v.Derived != nil {
		if !v.Derived.Present || !e.nativeHumanoid() {
			return fmt.Errorf("sim: derived words lack a native Human")
		}
		e.Derived = *v.Derived
	}
	return nil
}

// restoreKind makes an actor the records bound to its record again what he was
// in the World a SAVE wrote: bound, joined from a save of the original, or the
// World's own, who has no binding, no load record and no movement record.
func (e *Entity) restoreKind(v ActorValues) error {
	class := NativeClass{}
	if v.NativeClassPresent {
		if v.SourceClass != 0 {
			return fmt.Errorf("sim: native class lacks an ordinary Human")
		}
		switch {
		case e.ActorLoad.Source.Class == 2:
			class = NativeClass{Present: true, Fighter: e.ActorLoad.Source.Fighter}
		case e.ActorLoad.Source.Class == 0 && e.NativeClass.Present:
			class = e.NativeClass
		case v.ClassAbsent != nil && e.SourceBinding.Class != 0:
			class = NativeClass{Present: true, Fighter: e.SourceBinding.ClassFlags&4 == 0}
		default:
			return fmt.Errorf("sim: native class lacks an ordinary Human")
		}
	}
	e.NativeClass = class
	if !v.SourceBound {
		e.SourceBinding = SourceBinding{RuntimeID: e.SourceBinding.RuntimeID}
	}
	if err := e.restoreSpeedSplit(v); err != nil {
		return err
	}
	if !v.LoadPresent {
		e.ActorLoad, e.PackIndex = ActorLoad{}, v.PackIndex
	} else {
		if v.SourceClass == 0 {
			e.ActorLoad.Source = SourceActor{}
		} else {
			if e.ActorLoad.Source.Class != v.SourceClass {
				return fmt.Errorf("sim: current actor arithmetic class differs")
			}
			e.ActorLoad.Source.EquipmentRuntimePresent = v.EquipmentRuntimePresent
		}
	}
	if !v.MovementPresent {
		if f := v.MovementFallback; f != nil && f.WireSpeed == e.HumanMovement.RawSpeed {
			e.Speed = f.NativeSpeed
		}
		e.HumanMovement = HumanMovement{}
	} else {
		if v.MovementFallback != nil && v.MovementFallback.WireSpeed == e.HumanMovement.RawSpeed {
			e.Speed = v.MovementFallback.NativeSpeed
		}
		e.HumanMovement.NativeSpeed, e.HumanMovement.Load, e.HumanMovement.Capacity = e.Speed, e.Load, e.Capacity
	}
	return nil
}

func (w *World) restoreActorValues(values map[EntityID]ActorValues) error {
	if len(values) < len(w.entities) {
		return fmt.Errorf("sim: current value population differs: %d bindings for %d actors", len(values), len(w.entities))
	}
	next := slices.Clone(w.entities)
	dead := slices.Clone(w.originalDead)
	held := make(map[EntityID]int, len(dead))
	for i, d := range dead {
		held[d.ID] = i
	}
	live := make(map[EntityID]bool, len(next))
	for i := range next {
		v, ok := values[next[i].ID]
		if !ok {
			return fmt.Errorf("sim: current actor value binding is absent for entity %d", next[i].ID)
		}
		live[next[i].ID] = true
		if v.DeadSourceHealth != nil {
			return fmt.Errorf("sim: current dead source health belongs to a live actor")
		}
		if v.RetainedDead {
			if _, retained := held[next[i].ID]; !retained {
				return fmt.Errorf("sim: current dead manager is absent")
			}
		}
		index, retained := held[next[i].ID]
		if retained && !v.SourceBound {
			// This coordinate belongs to the existing dead manager. The
			// Entity's absent source binding remains absent.
			v.RuntimeID = nil
		}
		if err := next[i].restoreValues(v); err != nil {
			return err
		}
		if retained && !v.SourceBound {
			// The dead manager carries the runtime id, not the Entity.
			next[i].SourceBinding.RuntimeID = 0
		}
		if retained && next[i].HP != w.entities[i].HP && dead[index].Source.MapUnitID != 0 {
			// A health lifted past the word stands in the body's record as SAVE
			// writes it, at the word's end.
			dead[index].Source.State.HP = int16(intmath.Word(next[i].HP))
		}
	}
	for id, v := range values {
		index, retained := held[id]
		if v.CurrentTerminal != nil {
			terminal := *v.CurrentTerminal
			v.CurrentTerminal = nil
			if terminal.ID != id || live[id] || !w.hasCurrentTerminalActor(terminal) || !reflect.DeepEqual(v, ActorValues{}) {
				return fmt.Errorf("sim: current terminal value has no exact retired actor binding")
			}
			continue
		}
		if v.RetainedCreditAbsent != nil {
			if !retained || !live[id] || !v.RetainedDead || *v.RetainedCreditAbsent == 0 {
				return fmt.Errorf("sim: invalid retained credit absence")
			}
			if dead[index].Source.References[4] == *v.RetainedCreditAbsent {
				next[indexOfEntity(next, id)].clearKillCredit()
			}
		}
		if v.RetainedOwnerAbsent != nil {
			if !retained || !live[id] || !v.RetainedDead || *v.RetainedOwnerAbsent == 0 {
				return fmt.Errorf("sim: invalid retained owner absence")
			}
			if dead[index].Source.OwnerKey == *v.RetainedOwnerAbsent {
				dead[index].Source.OwnerKey = 0
			}
		}
		if !live[id] {
			coordinate := v.RuntimeID
			health := v.DeadSourceHealth
			v.RuntimeID = nil
			v.DeadSourceHealth = nil
			if !retained || (coordinate == nil && health == nil) || !reflect.DeepEqual(v, ActorValues{}) {
				return fmt.Errorf("sim: current value has no exact retained actor binding")
			}
			v.RuntimeID = coordinate
			v.DeadSourceHealth = health
		}
		if !retained {
			continue
		}
		r := &dead[index]
		if p := v.DeadSourceHealth; p != nil {
			if live[id] || r.Source.State.Stage != r.terminal.Stage ||
				r.terminal.Stage < 2 || r.terminal.Stage >= 5 || p.Wire >= 0 || p.Value >= 0 || p.Value <= p.Wire {
				return fmt.Errorf("sim: invalid virtual dead source health")
			}
			if r.Source.State.HP == p.Wire {
				r.Source.State.HP = p.Value
				if err := deadSourceFault(r.Source, w.bounds, false); err != nil {
					return err
				}
				if !validHeldDeadContinuation(r.Source.State, r.terminal, w.game.decay) {
					return fmt.Errorf("sim: virtual dead source health disagrees with its current body")
				}
			}
		}
		if v.RuntimeID == nil {
			continue
		}
		p := v.RuntimeID
		if p.Wire == 0 || p.Wire > 65535 || p.Value == 0 || p.Wire == p.Value || r.Source.State.Stage == 5 || r.terminal.Stage == 5 {
			return fmt.Errorf("sim: invalid retained runtime coordinate")
		}
	}
	w.entities, w.originalDead = next, dead
	for i := range w.entities {
		if w.entities[i].Book.State == BookLegacy {
			w.liftSavedBookRanges(i)
		}
	}
	return nil
}

// restoreSpeedSplit reads a native Human's modifier from its ordinary record's
// modifier speed word, then applies the split operand while both wires match.
// A SAV written before the split carries no operand: its speed word is Speed
// and its modifier word SpeedModifier. Any other actor holds no native
// modifier.
func (e *Entity) restoreSpeedSplit(v ActorValues) error {
	native := v.SourceClass == 0 && e.Humanoid && e.ActorLoad.Source.Class == 2
	if v.SpeedSplit != nil && !native {
		return fmt.Errorf("sim: speed split lacks a native Human")
	}
	if !native {
		e.SpeedModifier = 0
		return nil
	}
	wire := uint16(e.ActorLoad.Source.Modifier[4]) | uint16(e.ActorLoad.Source.Modifier[5])<<8
	e.SpeedModifier = int32(int16(wire))
	// A SAV written before the item part was saved carries none: the map
	// LOAD derives it from the worn items (SeedItemSpeed).
	if v.ItemSpeed != nil {
		e.itemSpeed, e.itemSpeedSet = *v.ItemSpeed, true
	}
	if s := v.SpeedSplit; s != nil {
		if uint16(e.Speed) == s.SpeedWire {
			e.Speed = s.Speed
		}
		if wire == s.ModifierWire {
			e.SpeedModifier = s.Modifier
		}
	}
	return nil
}

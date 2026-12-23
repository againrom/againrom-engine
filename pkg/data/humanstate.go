package data

import (
	"encoding/binary"
	"fmt"
	"math"

	"againrom/pkg/intmath"
	"againrom/pkg/rules"
)

// HumanAttack retains the three independent live, maintained-base and modifier
// blocks. The active-index mirror and unnamed tail are not folded into live
// state (SAV-HUMFOLD-446, SAV-HUMGAPS-449). The int32 numbers are whole;
// Put writes them into the fields a record has.
type HumanAttack struct {
	ToHit                                         int32
	Skill                                         [6]uint16
	DamageBase, DamageSpread                      int32
	Active                                        uint8
	SecondBase, SecondSpread                      uint8
	ElementalBase, ElementalSpread, ElementalKind uint8
	Tail                                          [2]byte
}

type HumanDefence struct {
	Defence, Absorption int32
	Protection          [6]uint16
	Resistance          [6]uint8
}

const (
	HumanAttackSize  = 24
	HumanDefenceSize = 22
)

func ReadHumanAttack(b []byte) HumanAttack {
	a := HumanAttack{ToHit: humanSigned(binary.LittleEndian.Uint16(b)), DamageBase: int32(b[14]), DamageSpread: int32(b[15]), Active: b[16],
		SecondBase: b[17], SecondSpread: b[18], ElementalBase: b[19], ElementalSpread: b[20], ElementalKind: b[21], Tail: [2]byte{b[22], b[23]}}
	for i := range a.Skill {
		a.Skill[i] = binary.LittleEndian.Uint16(b[2+2*i:])
	}
	return a
}

// Put writes only the first HumanAttackSize bytes of b.
func (a HumanAttack) Put(b []byte) {
	binary.LittleEndian.PutUint16(b, intmath.Word(a.ToHit))
	for i, v := range a.Skill {
		binary.LittleEndian.PutUint16(b[2+2*i:], v)
	}
	copy(b[14:], []byte{intmath.Byte(a.DamageBase), intmath.Byte(a.DamageSpread), a.Active, a.SecondBase, a.SecondSpread, a.ElementalBase, a.ElementalSpread, a.ElementalKind, a.Tail[0], a.Tail[1]})
}

func (a HumanAttack) Bytes() (b [HumanAttackSize]byte) {
	a.Put(b[:])
	return
}

func ReadHumanDefence(b []byte) HumanDefence {
	d := HumanDefence{Defence: humanSigned(binary.LittleEndian.Uint16(b)), Absorption: humanSigned(binary.LittleEndian.Uint16(b[2:]))}
	for i := range d.Protection {
		d.Protection[i] = binary.LittleEndian.Uint16(b[4+2*i:])
		d.Resistance[i] = b[16+i]
	}
	return d
}

// Put writes only the first HumanDefenceSize bytes of b.
func (d HumanDefence) Put(b []byte) {
	binary.LittleEndian.PutUint16(b, intmath.Word(d.Defence))
	binary.LittleEndian.PutUint16(b[2:], intmath.Word(d.Absorption))
	for i, v := range d.Protection {
		binary.LittleEndian.PutUint16(b[4+2*i:], v)
		b[16+i] = d.Resistance[i]
	}
}

func (d HumanDefence) Bytes() (b [HumanDefenceSize]byte) {
	d.Put(b[:])
	return
}

type HumanModifier struct {
	StatCap                                 [4]int32
	Speed, Sight                            uint16
	Capacity, HealthMax, HealthRegeneration int32
	ManaMax, ManaRegeneration               int32
	Attack                                  HumanAttack
	Defence                                 HumanDefence
}

// HumanState is source-backed runtime state, not a reconstructed item sum.
// Its int32 numbers are whole; a record keeps each in a word or a byte.
// Unknown attack tails and unmaintained base fields survive every training
// operation.
type HumanState struct {
	Body, Reaction, Mind, Spirit    int32
	Speed, Weight, Load             uint16
	Capacity, Health, HealthMax     int32
	Mana, ManaMax, ManaFloor        int32
	HealthPeriod, ManaPeriod, Sight uint16
	Attack, Base                    HumanAttack
	Defence                         HumanDefence
	Modifier                        HumanModifier
	SkillXP                         [6]uint32
	Experience                      uint32
	MoverSpeed                      uint8
	Fighter, HasSpellbook           bool
	TypeID                          uint16
	InventoryWeight                 int32
	HasOwner                        bool
	ManaReservePercent              uint32

	// rules are the game's rules the next derive runs under: the highest
	// level a derived skill may hold and the experience the pools grow by.
	// Nil is the original game's. They are an input of Train,
	// RefreshInventoryLoad and Derive, whose results carry none, so a state
	// compares and serializes the same under every game.
	rules *rules.Rules
}

// WithRules returns h deriving under the game's rules r.
func (h HumanState) WithRules(r rules.Rules) HumanState {
	h.rules = &r
	return h
}

func (h HumanState) gameRules() rules.Rules {
	if h.rules == nil {
		return rules.Rules{}
	}
	return *h.rules
}

func humanSigned(v uint16) int32 { return int32(int16(v)) }

// humanFTOL truncates toward zero and stops at the ends of the 32-bit range.
// A result that is no number refuses before the caller changes the purse.
func humanFTOL(v float64) (int32, error) {
	if math.IsNaN(v) {
		return 0, fmt.Errorf("Human arithmetic has no value")
	}
	return intmath.Trunc32(v), nil
}

func (h HumanState) TrainingPrice(slot int) (int32, error) {
	if slot < 1 || slot > 5 {
		return 0, fmt.Errorf("school training requires slot 1 through 5")
	}
	return rules.SchoolPrice(humanSigned(h.Base.Skill[slot]))
}

// ProjectionError validates the source-backed current combat projection.
func (h HumanState) ProjectionError() error {
	if h.Attack.Active > 5 {
		return fmt.Errorf("unsupported Human active skill index")
	}
	if (h.Attack.ElementalBase != 0 || h.Attack.ElementalSpread != 0) && (h.Attack.ElementalKind < 1 || h.Attack.ElementalKind > 5) {
		return fmt.Errorf("unsupported Human elemental protection selector")
	}
	return nil
}

// FighterProjectionError guards the native fallback, whose item-derived
// arithmetic cannot reconstruct an observed current or modifier second pair.
// Source-backed projection uses ProjectionError instead (DIV-674, DIV-675).
func (h HumanState) FighterProjectionError() error {
	if err := h.ProjectionError(); err != nil {
		return err
	}
	if h.Attack.SecondBase != 0 || h.Attack.SecondSpread != 0 || h.Modifier.Attack.SecondBase != 0 || h.Modifier.Attack.SecondSpread != 0 {
		return fmt.Errorf("SAV Human native fallback cannot derive the second physical damage component")
	}
	return nil
}

// Train applies R0838 -> R0280 -> R0840 to a value copy. It is
// transactional: no receiver changes survive any unsupported arithmetic.
func (h HumanState) Train(slot int) (HumanState, error) {
	if slot < 1 || slot > 5 {
		return h, fmt.Errorf("unsupported Human skill index")
	}
	var skills [SkillSlots]int32
	skills[slot] = int32(h.Base.Skill[slot]) + 1
	return h.Earn([4]int32{}, skills)
}

// Earn sets, on a value copy, each statistic of stats and each skill level
// of skills 1..5 that is not zero, a skill taking the experience the school
// gives its level as Train does, and derives once. It is transactional.
func (h HumanState) Earn(stats [4]int32, skills [SkillSlots]int32) (HumanState, error) {
	if h.Attack.Active > 5 {
		return h, fmt.Errorf("unsupported Human skill index")
	}
	n := h
	for i, p := range []*int32{&n.Body, &n.Reaction, &n.Mind, &n.Spirit} {
		if stats[i] != 0 {
			*p = stats[i]
		}
	}
	for i := 1; i <= 5; i++ {
		n.Attack.Skill[i] = n.Base.Skill[i]
	}
	for slot := 1; slot <= 5; slot++ {
		if skills[slot] == 0 {
			continue
		}
		n.Attack.Skill[slot] = uint16(skills[slot])
		xp, err := rules.SchoolTrainedXP(humanSigned(n.Attack.Skill[slot]))
		if err != nil {
			return h, err
		}
		nextXP := uint32(xp)
		n.Experience += nextXP - n.SkillXP[slot]
		n.SkillXP[slot] = nextXP
	}
	for i := 1; i <= 5; i++ {
		n.Base.Skill[i] = n.Attack.Skill[i]
	}
	if err := n.derive(); err != nil {
		return h, err
	}
	n.rules = nil
	return n, nil
}

// RefreshInventoryLoad applies the sale's R0451(0) after the container
// mutation (SAV-CITYSALE-513). It uses the old stored capacity for BOTH signed
// quotients. Equal quotients preserve every field except load; only a changed
// quotient reaches Human derive. A faulting source divisor is refused before
// any state is published, not replaced with a guessed capacity.
func (h HumanState) RefreshInventoryLoad() (HumanState, bool, error) {
	if h.Capacity == 0 {
		return h, false, fmt.Errorf("Human load refresh would divide by zero capacity")
	}
	n := h
	n.Load = humanLoad(n.Weight, n.InventoryWeight)
	derived := humanSigned(h.Load)/h.Capacity != humanSigned(n.Load)/h.Capacity
	if derived {
		if err := n.derive(); err != nil {
			return h, false, err
		}
	}
	n.rules = nil
	return n, derived, nil
}

// Derive is the reached Human/Humanoid vt+50, on a value copy. LOAD does not
// call it. The simulation adapter invokes it synchronously at a producer.
func (h HumanState) Derive() (HumanState, error) {
	n := h
	if err := n.derive(); err != nil {
		return h, err
	}
	n.rules = nil
	return n, nil
}

func (h *HumanState) derive() error {
	m := &h.Modifier
	var xp [SkillSlots]int32
	for i, v := range h.SkillXP {
		xp[i] = int32(v)
	}
	in := HumanInput{Stat: [4]int32{h.Body, h.Reaction, h.Mind, h.Spirit}, Active: int32(h.Attack.Active), Experience: h.gameRules().StoredPoolExperience(int32(h.Experience), xp), Fighter: h.Fighter,
		ManaPool: h.ManaMax != 0, Rider: RiderTypeID(int32(h.TypeID)), TrainingCap: h.gameRules().SkillCap(),
		SkillsUnfloored: h.gameRules().UnflooredSkill()}
	in.Skill[SkillGeneral] = humanSigned(h.Attack.Skill[SkillGeneral])
	for i := range in.Skill {
		if i != int(SkillGeneral) {
			in.Skill[i] = humanSigned(h.Base.Skill[i])
		}
		in.Terms.SkillBonus[i] = humanSigned(m.Attack.Skill[i])
	}
	h.Load = humanLoad(h.Weight, h.InventoryWeight)
	in.Load = humanSigned(h.Load)
	in.Terms = HumanTerms{Speed: humanSigned(m.Speed), Capacity: m.Capacity, HealthMax: m.HealthMax,
		ManaMax: m.ManaMax, Sight: humanSigned(m.Sight), SkillBonus: in.Terms.SkillBonus,
		ToHit: m.Attack.ToHit, DamageBase: m.Attack.DamageBase, DamageSpread: m.Attack.DamageSpread,
		Defence: m.Defence.Defence, Absorption: m.Defence.Absorption}
	for i := range in.Terms.Protection {
		in.Terms.Protection[i], in.Terms.Resistance[i] = humanSigned(m.Defence.Protection[i+1]), int32(m.Defence.Resistance[i+1])
	}
	out, err := DeriveHuman(in)
	if err != nil {
		return err
	}
	h.HealthMax, h.ManaMax, h.Sight, h.Capacity = out.HealthMax, out.ManaMax, uint16(min(out.Sight, math.MaxUint16)), out.Capacity
	if !in.ManaPool {
		h.Mana = 0
	}
	h.Speed, m.Speed = uint16(out.Speed), uint16(out.SpeedModifier)
	for i := range h.Attack.Skill {
		h.Attack.Skill[i] = uint16(out.Skill[i])
	}
	h.Attack.ToHit, h.Attack.DamageBase, h.Attack.DamageSpread = out.ToHit, out.DamageBase, out.DamageSpread
	// The modifier's second pair and elemental triple are the derived
	// block's own: the derive clears both and the fold adds them.
	h.Attack.SecondBase, h.Attack.SecondSpread = m.Attack.SecondBase, m.Attack.SecondSpread
	h.Attack.ElementalBase, h.Attack.ElementalSpread, h.Attack.ElementalKind = m.Attack.ElementalBase, m.Attack.ElementalSpread, m.Attack.ElementalKind
	h.Defence = HumanDefence{Defence: out.Defence, Absorption: out.Absorption}
	h.Defence.Protection[0], h.Defence.Resistance[0] = m.Defence.Protection[0], m.Defence.Resistance[0]
	for i := range out.Protection {
		h.Defence.Protection[i+1], h.Defence.Resistance[i+1] = uint16(out.Protection[i]), uint8(out.Resistance[i])
	}
	h.Health = min(h.Health, h.HealthMax)
	h.Mana = max(0, min(h.Mana, h.ManaMax))
	h.ManaFloor = h.ManaMax
	if h.HasOwner {
		h.ManaFloor = intmath.MulDiv(int32(h.ManaReservePercent), h.ManaMax, 100)
	}
	h.MoverSpeed = uint8(h.Speed)
	h.Load = uint16(max(0, humanSigned(h.Load)))
	return nil
}

// humanLoad is the carried load: own weight plus half the container's
// running weight, or 32000 from a running weight of 64000 (HERO-SIGHT-007).
func humanLoad(weight uint16, inventory int32) uint16 {
	if inventory >= 64000 {
		return 32000
	}
	return weight + uint16(inventory/2)
}

func (h HumanState) Hero() Hero {
	out := Hero{Body: h.Body, Reaction: h.Reaction, Mind: h.Mind, Spirit: h.Spirit}
	for i := range out.Skill {
		out.Skill[i] = humanSigned(h.Attack.Skill[i])
	}
	return out
}

func (h HumanState) NativeMovementBase() int32 {
	return humanSigned(intmath.Word(intmath.Add32(HumanBaseSpeed(h.Reaction, RiderTypeID(int32(h.TypeID))), humanSigned(h.Modifier.Speed))))
}

// Derived projects stored current values. It does not run derive on LOAD.
// Cadence/reach still come from the unchanged weapon definition; its additive
// arithmetic is replaced by the retained live attack and defence blocks.
func (h HumanState) Derived(weapon *Weapon, rotation int32) Derived {
	c := FoldWeapon(Combat{AttackChargeTime: BareChargeTime, AttackRelaxTime: BareRelaxTime, Reach: 1}, weapon, humanSigned(h.Attack.Skill[0]))
	c.ToHit, c.DamageBase, c.DamageSpread = h.Attack.ToHit, h.Attack.DamageBase, h.Attack.DamageSpread
	c.SecondBase, c.SecondSpread = h.Attack.SecondBase, h.Attack.SecondSpread
	c.Defence, c.Absorption, c.SkillSlot = h.Defence.Defence, h.Defence.Absorption, int32(h.Attack.Active)
	secondary := SecondaryDamage{Base: h.Attack.ElementalBase, Spread: h.Attack.ElementalSpread, Selector: h.Attack.ElementalKind}
	if secondary.Base != 0 || secondary.Spread != 0 {
		// Raw kinds 1..5 name the Protection index through
		// ElementalSelectorOrder (MAGIC-453). ProjectionError is this state's own gate for a raw kind outside
		// 1..5 whenever base/spread is nonzero; an already-invalid pair that
		// reaches here regardless keeps its prior plain decrement rather than
		// gain a new out-of-range table read.
		if secondary.Selector >= 1 && secondary.Selector <= 5 {
			secondary.Selector = ElementalSelectorOrder[secondary.Selector-1]
		} else {
			secondary.Selector--
		}
	} else {
		secondary.Selector = 0
	}
	c.SecondaryDamage = secondary
	hero := h.Hero()
	d := Derived{Body: hero.Body, Reaction: hero.Reaction, Mind: hero.Mind, Spirit: hero.Spirit, Skill: hero.Skill,
		Experience: int32(h.Experience), HealthMax: h.HealthMax, ManaMax: h.ManaMax,
		Combat: c, Speed: h.NativeMovementBase(), SpeedModifier: humanSigned(h.Modifier.Speed), Sight: int32(h.Sight >> 8), Capacity: h.Capacity,
		HealthRegeneration: h.Modifier.HealthRegeneration, ManaRegeneration: h.Modifier.ManaRegeneration,
		RotationSpeed: rotation, SecondaryDamage: secondary}
	for i := range d.SkillXP {
		d.SkillXP[i] = int32(h.SkillXP[i])
	}
	for i := range d.Protection {
		d.Protection[i], d.Resistance[i] = humanSigned(h.Defence.Protection[i+1]), int32(h.Defence.Resistance[i+1])
	}
	return d
}

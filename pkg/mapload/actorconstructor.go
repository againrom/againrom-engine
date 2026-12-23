package mapload

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
)

// maxTokenRow is the largest definition row a Token holds: a word, as the
// second game's Humans rows run past 255 (R2-ENGINE-739).
const maxTokenRow = 0xffff

// ConstructActorBasis captures the actual fresh spawn, with the exact table
// selected by startMission. Current combat values, maintained base skills and
// numeric modifiers have separate owners. This runs once before gameplay;
// SAVE never calls a definition lookup or reconstructs a basis from an ALM.
// humanRow, when positive, is the caller's own resolved Humans row for a
// party Human with no placement; the class search below cannot tell a
// companion's PC_ row from the first creature row sharing its TypeID.
// derive, when given, is the humanBasis data the derive block uses in place
// of the row and roster inputs; a cheat spawn supplies it.
// humanBasis is what humanFromEntity takes beyond the entity.
type humanBasis struct {
	Body       uint16
	Fighter    bool
	Base       data.HumanAttack
	Modifier   data.HumanModifier
	Resistance uint8
}

func humanFromEntity(e sim.Entity, in humanBasis) data.HumanState {
	h := data.HumanState{Body: in.Body, Reaction: uint16(e.Reaction), Mind: uint16(e.Mind), Spirit: uint16(e.Spirit),
		Speed: uint16(e.Speed), Capacity: uint16(e.Capacity), Health: uint16(e.HP), HealthMax: uint16(e.MaxHP), Mana: uint16(e.Mana), ManaMax: uint16(e.MaxMana),
		HealthPeriod: uint16(e.HealthRegenPeriod), ManaPeriod: uint16(e.ManaRegenPeriod), Sight: uint16(e.ScanRange) << 8,
		Fighter: in.Fighter, HasSpellbook: e.Book.WirePresent(e.KnownSpells), HasOwner: e.Owner != 0, ManaReservePercent: 95, TypeID: uint16(e.TypeID), MoverSpeed: uint8(e.RotationSpeed),
		Base: in.Base, Modifier: in.Modifier}
	for i, v := range e.Skill {
		h.Attack.Skill[i] = uint16(v)
		h.SkillXP[i] = uint32(e.SkillXP[i])
		h.Experience += uint32(e.SkillXP[i])
	}
	h.Attack.ToHit, h.Attack.DamageBase, h.Attack.DamageSpread, h.Attack.Active = uint16(e.ToHit), uint8(e.DamageBase), uint8(e.DamageSpread), e.XPSlot
	h.Attack.SecondBase, h.Attack.SecondSpread = e.SecondBase, e.SecondSpread
	h.Attack.ElementalBase, h.Attack.ElementalSpread = e.SecondaryDamage.Base, e.SecondaryDamage.Spread
	if h.Attack.ElementalBase != 0 || h.Attack.ElementalSpread != 0 {
		h.Attack.ElementalKind = e.SecondaryDamage.Selector + 1
	}
	h.Defence.Defence, h.Defence.Absorption = uint16(e.Defence), uint16(e.Absorption)
	h.Defence.Resistance[0] = in.Resistance
	for i, v := range e.Protection {
		h.Defence.Protection[i+1] = uint16(v)
		h.Defence.Resistance[i+1] = e.Resistance[i]
	}
	return h
}

func ConstructActorBasis(e sim.Entity, member PartyMember, placement *alm.Unit, t *Table, key, runtime uint32, human *data.HumanState, humanRow int, derive ...humanBasis) (sim.Entity, string, error) {
	if t == nil {
		return e, "", fmt.Errorf("actor constructor lacks definitions")
	}
	row, body, name := 0, member.Hero.Body, member.Name
	face := uint8(member.FigureFace)
	if placement != nil {
		r := Resolve(*placement, t)
		if r.Index < 0 || r.Index > maxTokenRow {
			return e, "", fmt.Errorf("actor %d definition is unavailable", e.ID)
		}
		row = r.Index
		if !e.Humanoid {
			d, err := data.NewUnitDef(t.Units.EntryName(row), t.Units.EntryParams(row))
			if err != nil {
				return e, "", err
			}
			face = t.unitKeys().placedCreatureFace(*placement, d)
			body, name = d.Body, t.Units.EntryName(row)
		} else if name == "" {
			name = t.Humans.EntryName(row)
		}
	} else if e.Humanoid {
		// TypeID is many-to-one over Human rows. The starting hero keeps his
		// own chargen row and face, independently of the drawable class.
		if member.StartingHero {
			fig := data.FigureDir(member.FigureDir)
			if _, n, ok := data.ChargenBase(t.Humans, fig.Mage(), fig.Female()); ok && n > 0 && n <= maxTokenRow {
				row = n
			}
		}
		if row == 0 && humanRow > 0 {
			row = humanRow
		}
		if row == 0 {
			row = data.FindHumanByType(t.Humans, e.TypeID)
			if member.Class > 0 {
				if n := data.FindHumanByType(t.Humans, member.Class); n >= 0 {
					row = n
				}
			}
		}
		if row < 0 || row > maxTokenRow {
			return e, "", fmt.Errorf("party actor %d definition is unavailable", e.ID)
		}
	} else if member.UnitMember() && member.Membership().Is(CampaignMember) {
		row = int(member.DefinitionRow)
	} else if member.UnitMember() && member.Membership().Is(TavernMember) {
		// A hired siege engine is a fresh Unit on its Units row (SAV-1135).
		if r := Resolve(alm.Unit{ClassID: int16(member.Class), ClassSubID: uint16(member.FigureFace)}, t); r.Index > 0 && r.Index <= maxTokenRow {
			row = r.Index
		}
	} else if member.ID == "" {
		// A creature neither placed nor in the party was raised by Control
		// Spirit (MAGIC-SING-019) or has lost its placement. SAV names its
		// row, face and name.
		units := t.units()
		if n, d, ok := unplacedUnitRow(units, e.TypeID); ok && n <= 255 {
			row, face, body, name = n, uint8(d.Face), d.Body, units.EntryName(n)
		}
	}
	class, binding := sim.GeneratedUnitBinding, uint8(1)
	if e.Humanoid {
		class, binding = sim.GeneratedHumanBinding, 2
	}
	// The initial Document supplies the zero deadline. The common clock
	// importer binds it once, atomically with motion, before the first tick.
	e.ActionClock = sim.ActionClock{}
	var base data.HumanAttack
	if e.Humanoid {
		for i, v := range e.Skill {
			base.Skill[i] = uint16(v)
		}
	}
	in := humanBasis{Body: uint16(body), Fighter: !e.Humanoid || member.Profile.Fighter, Base: base}
	if len(derive) > 0 {
		in = derive[0]
	}
	var h data.HumanState
	if e.Humanoid && human != nil {
		h = *human
	} else {
		if e.Humanoid && len(derive) == 0 {
			return e, "", fmt.Errorf("actor %d lacks its maintained Human constructor basis", e.ID)
		}
		h = humanFromEntity(e, in)
	}
	if e.Humanoid {
		e.Speed, e.Capacity, e.ScanRange = int32(int16(h.Speed)), int32(int16(h.Capacity)), uint8(h.Sight>>8)
		// The legacy potion-headroom cache has no consumer after source arithmetic
		// is installed; permanent caps live in Human.Modifier.StatCap instead.
		e.PotionHeadroom = [4]int32{}
	} else {
		h.Modifier.HealthRegeneration, h.Modifier.ManaRegeneration = uint16(e.HealthRegeneration), uint16(e.ManaRegeneration)
	}
	s := HumanSourceActor(h, binding)
	s.Reach, s.AttackCharge, s.AttackRelax, s.EquipmentRuntimePresent = e.Reach, uint8(e.AttackCharge), uint8(e.AttackRelax), true
	e.SourceBinding = sim.SourceBinding{Class: class, Identity: key, RuntimeID: runtime, TokenRow: uint16(row), TypeID: uint16(e.TypeID), Face: face}
	if member.Membership().Is(CampaignMember) {
		e.SourceBinding.DisplayBacking = uint32(member.CampaignHireID())
	}
	// A siege Unit stores its hire type too (SAV-1137).
	if !e.Humanoid && member.UnitMember() && member.Membership().Is(TavernMember) {
		e.SourceBinding.DisplayBacking = uint32(member.TavernType())
	}
	if e.Humanoid {
		if !member.Membership().Is(CampaignMember) {
			e.SourceBinding.DisplayBacking = uint32(member.TavernType())
		}
		// Below TypeID 0x1a the face byte's high bit is the female flag, so a
		// portrait there is 1..127; a higher TypeID keeps the whole byte.
		if face == 0 || member.FigureFace > 255 || e.TypeID < 0x1a && member.FigureFace > 127 {
			return e, "", fmt.Errorf("actor %d lacks valid Human portrait", e.ID)
		}
		if e.TypeID < 0x1a && data.FigureDir(member.FigureDir).Female() {
			e.SourceBinding.Face |= 0x80
		}
		seed, err := SourceActorSeed(e.SourceBinding, t)
		if err != nil {
			return e, "", err
		}
		e.DyingTime = seed.DyingTime
	}
	if !h.Fighter {
		e.SourceBinding.ClassFlags |= 6 // HERO-HP-071: mage and allocated book.
	}
	if h.HasSpellbook {
		e.SourceBinding.ClassFlags |= 2
	}
	if !e.Humanoid && class == sim.GeneratedUnitBinding && t.UnitMaskMage(row) { // R2-ENGINE-652
		e.SourceBinding.ClassFlags |= 6
	}
	if !e.Humanoid && (e.TypeID == 0x47 || e.TypeID == 0x48) { // UNIT-SPELL-007, DIV-1730
		e.SourceBinding.ClassFlags |= 6
	}
	if e.AlwaysHits {
		e.SourceBinding.ClassFlags |= 0x10
	}
	e.ActorLoad = sim.ActorLoad{Present: true, ContainerPresent: true, InsertIndex: sim.NewPackIndex, Source: s}
	e.NativeBasis, e.SpeedModifier = sim.NativeActorBasis{}, 0
	e.HumanMovement = sim.HumanMovement{Present: true, RawSpeed: int16(e.Speed), NativeSpeed: e.Speed, Load: e.Load, Capacity: e.Capacity}
	if err := e.SourceBinding.Validate(e); err != nil {
		return e, "", err
	}
	return e, name, nil
}

// ConstructActorLoad completes the same basis after the actual native stock
// has been enriched. Own weight and container load are independent accumulators.
func ConstructActorLoad(e sim.Entity, worn [sim.EquipSlots]sim.ItemInstance, pack []sim.ItemStack) sim.Entity {
	var own, carried int32
	for _, item := range worn {
		if item.Code != 0 {
			own += int32(item.Weight)
		}
	}
	for _, item := range pack {
		carried += int32(item.Weight) * int32(item.Count)
	}
	e.ActorLoad.OwnWeight, e.ActorLoad.Accumulator = int16(own), carried
	e.Load = e.ActorLoad.CurrentLoad()
	e.HumanMovement.Load = e.Load
	e.ActorLoad.Source.Stats[5], e.ActorLoad.Source.Stats[6] = uint16(e.ActorLoad.OwnWeight), uint16(e.Load)
	// Preserve the already-computed current mover rate independently of +8c.
	binary.LittleEndian.PutUint16(e.ActorLoad.Source.Modifier[10:], uint16(e.HealthRegeneration))
	return e
}

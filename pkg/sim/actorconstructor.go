package sim

// ActorDefinition is what one source states about a new actor: a resolved
// Units or Humans row, a generated party member, the raise template with its
// corpse stores, an authored scenario unit or a saved actor's row policy. The
// caller resolves the source, difficulty included; NewActor copies every field.
type ActorDefinition struct {
	Class, TypeID int32
	Humanoid      bool
	Domain        Domain

	HP, MaxHP                            int32
	Mana, MaxMana                        int32
	HealthRegenPeriod, ManaRegenPeriod   int32
	HealthRegeneration, ManaRegeneration int32

	Speed, RotationSpeed, Capacity int32
	// SpeedModifier is a native Human's modifier inside Speed. A persisted
	// definition written before it existed reads zero.
	SpeedModifier              int32 `json:",omitempty"`
	ScanRange, SeeInvisible    uint8
	Reach, TokenSize           uint8
	DyingTime, Withdraw, Wimpy int32

	ToHit, Defence, Absorption int32
	DamageBase, DamageSpread   int32
	SecondBase, SecondSpread   uint8
	SecondaryDamage            SecondaryDamage
	AlwaysHits                 bool
	AttackCharge, AttackRelax  int32
	Protection                 [5]int32
	Resistance                 [5]uint8

	WeaponSpell       uint16
	WeaponSpellLevel  int32
	WeaponSpellSource WeaponSpellSource
	KnownSpells       uint32
	Book              Spellbook
	CreatureSpells    [CreatureSpellSlots]CreatureSpell
	AutoSpells        AutoSpells `json:"AutoSpell"`

	XPValue, Reaction, Mind, Spirit      int32
	XPSlot                               uint8
	GainsXP                              bool
	GoldChance, TreasureMin, TreasureMax int32
	DeathItem                            DeathItemRoll `json:",omitzero"`
	Skill, SkillXP                       [skillSlots]int32
	SuppressCorpseLoot                   bool

	NativeBasis    NativeActorBasis
	NativeClass    NativeClass
	NativeTraining NativeTraining

	// KindWord and MainSkill are the second game's kind word and main skill
	// (Entity.KindWord); the first game's definitions leave both zero.
	KindWord  uint16 `json:",omitempty"`
	MainSkill int32  `json:",omitempty"`
	// Derived is set where a placement's own values stand over a Human's.
	Derived DerivedWords `json:",omitzero"`
}

// ActorPlacement is where and for whom a new actor stands: its id, cell and
// facing, its roster slot and group, and the map unit id it answers to.
type ActorPlacement struct {
	ID               EntityID
	X, Y             int32
	Facing           uint8
	Owner            uint32
	Group            uint32
	MapUnitID        uint16
	ClientClassFixed bool
	// SuppressRewards is the placed unit's reward mark; the second game's
	// rule reads it.
	SuppressRewards bool
	// Purse is the gold of the placement's own map sack.
	Purse uint32
}

// NewActor is the one constructor of an actor Entity. Every origin (map
// placement, party, siege hire, Control Spirit raise, scenario fixture and
// SAV seed) calls it; internal/archtest holds every other production Entity
// literal to a falling baseline. A facing starts with no turn in progress.
func NewActor(d ActorDefinition, at ActorPlacement) Entity {
	e := Entity{
		ID: at.ID, X: at.X, Y: at.Y, Facing: at.Facing, DesiredFacing: at.Facing,
		Owner: at.Owner, Group: at.Group, MapUnitID: at.MapUnitID, ClientClassFixed: at.ClientClassFixed,
		SuppressRewards: at.SuppressRewards, Purse: at.Purse,

		HP: d.HP, MaxHP: d.MaxHP, Mana: d.Mana, MaxMana: d.MaxMana,
	}
	e.setStartingIdentity(d)
	e.setStartingStats(d)
	return e
}

func (e *Entity) setStartingIdentity(d ActorDefinition) {
	e.Class, e.TypeID, e.Humanoid, e.Domain = d.Class, d.TypeID, d.Humanoid, d.Domain
	e.HealthRegenPeriod, e.ManaRegenPeriod = d.HealthRegenPeriod, d.ManaRegenPeriod
	e.SeeInvisible, e.TokenSize = d.SeeInvisible, d.TokenSize
	e.DyingTime = d.DyingTime
	e.SetRetreatThresholds(RetreatThresholds{Withdraw: d.Withdraw, Wimpy: d.Wimpy})
	e.KnownSpells, e.Book, e.CreatureSpells, e.AutoSpells = d.KnownSpells, d.Book, d.CreatureSpells, d.AutoSpells
	e.GainsXP, e.SuppressCorpseLoot = d.GainsXP, d.SuppressCorpseLoot
	e.GoldChance, e.TreasureMin, e.TreasureMax, e.DeathItem = d.GoldChance, d.TreasureMin, d.TreasureMax, d.DeathItem
	e.NativeClass, e.KindWord, e.MainSkill = d.NativeClass, d.KindWord, d.MainSkill
}

func (e *Entity) setStartingStats(d ActorDefinition) {
	e.HealthRegeneration, e.ManaRegeneration = d.HealthRegeneration, d.ManaRegeneration
	e.Speed, e.SpeedModifier, e.RotationSpeed, e.Capacity = d.Speed, d.SpeedModifier, d.RotationSpeed, d.Capacity
	e.ScanRange, e.Reach = d.ScanRange, d.Reach
	e.ToHit, e.Defence, e.Absorption = d.ToHit, d.Defence, d.Absorption
	e.DamageBase, e.DamageSpread = d.DamageBase, d.DamageSpread
	e.SecondBase, e.SecondSpread, e.SecondaryDamage = d.SecondBase, d.SecondSpread, d.SecondaryDamage
	e.AlwaysHits, e.AttackCharge, e.AttackRelax = d.AlwaysHits, d.AttackCharge, d.AttackRelax
	e.Protection, e.Resistance = d.Protection, d.Resistance
	e.WeaponSpell, e.WeaponSpellLevel, e.WeaponSpellSource = d.WeaponSpell, d.WeaponSpellLevel, d.WeaponSpellSource
	e.XPValue, e.XPSlot = d.XPValue, d.XPSlot
	e.Reaction, e.Mind, e.Spirit = d.Reaction, d.Mind, d.Spirit
	e.Skill, e.SkillXP = d.Skill, d.SkillXP
	e.NativeBasis, e.NativeTraining, e.Derived = d.NativeBasis, d.NativeTraining, d.Derived
}

// AdjustPlacement keeps the map's wounds and fallen state. A full pool stays full.
func (e *Entity) AdjustPlacement(d ActorDefinition, waiting bool) {
	if waiting {
		e.setStartingIdentity(d)
	} else {
		e.KnownSpells |= d.KnownSpells
	}
	if e.Decay != DecayNone {
		d.Defence = halvedDefence(d.Defence)
	}
	e.setStartingStats(d)
	pool := func(current, maximum, own int32) int32 {
		if current > 0 && current >= maximum {
			return own
		}
		return min(current, own)
	}
	e.HP, e.Mana = pool(e.HP, e.MaxHP, d.MaxHP), pool(e.Mana, e.MaxMana, d.MaxMana)
	e.MaxHP, e.MaxMana = d.MaxHP, d.MaxMana
}

// standAtPost is the state every actor enters a world in: guard at its own
// cell, with no retreat pending. The world constructor applies it to every
// initial actor and the Control Spirit raise to the actor it appends.
func (e *Entity) standAtPost() {
	e.ActorState = actorStateGuard
	e.Retreat = RetreatContinuation{}
	e.PostX, e.PostY = e.X, e.Y
}

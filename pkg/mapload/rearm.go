package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

func DerivedBlock(d data.Derived, spellID uint16, source sim.WeaponSpellSource) sim.DerivedBlock {
	if spellID == 0 && d.Combat.SpellPower == 0 {
		source = sim.WeaponSpellNone
	}
	return sim.DerivedBlock{
		MaxHP: d.HealthMax, MaxMana: d.ManaMax, Speed: d.Speed, SpeedModifier: d.SpeedModifier, ScanRange: sightOf(d.Sight),
		Reaction: d.Reaction, Mind: d.Mind, Spirit: d.Spirit, Capacity: d.Capacity,
		Skill: d.Skill, SkillSet: true,
		Body: d.Body, BodyPresent: true,
		HealthRegeneration: d.HealthRegeneration, ManaRegeneration: d.ManaRegeneration,
		RotationSpeed: d.RotationSpeed,
		Combat: sim.CombatBlock{
			DamageBase: d.Combat.DamageBase, DamageSpread: d.Combat.DamageSpread,
			SecondBase: d.Combat.SecondBase, SecondSpread: d.Combat.SecondSpread,
			ToHit: d.Combat.ToHit, Defence: d.Combat.Defence, Absorption: d.Combat.Absorption,
			AttackCharge: d.Combat.AttackChargeTime, AttackRelax: d.Combat.AttackRelaxTime,
			AlwaysHits: d.Combat.AlwaysHits, Reach: reachOf(d.Combat.Reach),
			XPSlot: uint8(CreditedSlot(d.Combat.SkillSlot)), WeaponSpell: spellID,
			WeaponSpellLevel: d.Combat.SpellPower, WeaponSpellSource: source, Protection: d.Protection,
			Resistance: data.DamageKindResistance(d.Resistance),
			SecondaryDamage: sim.SecondaryDamage{Base: d.SecondaryDamage.Base,
				Spread: d.SecondaryDamage.Spread, Selector: d.SecondaryDamage.Selector},
		},
	}
}

func EquipTarget(c data.ItemCode, t *Table) (int, bool) {
	if m, ok := PositionFor(t, c.Word()); ok {
		return m.Position.Slot, true
	}
	if t == nil || t.Shapes == nil || t.Materials == nil || t.Weapons == nil || t.Armors == nil {
		return 0, false
	}
	if _, err := data.WeaponFromCode(c, t.Shapes, t.Materials, t.Weapons); err == nil {
		return data.EquipSlotFor(c)
	}
	if t.Shields != nil {
		if _, err := data.ShieldFromCode(c, t.Shapes, t.Materials, t.Shields); err == nil {
			return data.EquipSlotFor(c)
		}
	}
	if piece, err := data.ArmorFromCode(c, t.Shapes, t.Materials, t.Armors); err == nil {
		return int(piece.Slot), true
	}
	return 0, false
}

// InitialEquipment is the optional data a rearm takes beyond the worn items.
// Placed selects the stock-placement rebuild (Placement and the deltas).
// Previous is the worn set before the change; when set, the live elemental
// triple is kept where the change allows it.
type InitialEquipment struct {
	Placed                 bool
	Placement              alm.Unit
	HealthDelta, ManaDelta int32
	// The armour blocks put on since the placement (UNIT-764).
	DefenceDelta, AbsorptionDelta int32
	Previous                      *[sim.EquipSlots]sim.ItemInstance
	PreviousPositions             []sim.Position
}

func (p InitialEquipment) definition(actor *sim.Entity, b spawnBlock, h data.Hero, t *Table) sim.ActorDefinition {
	d := withTailWords(b.actorDefinition(t), p.Placement, t.creatureDifficulty())
	if !actor.Derived.Present {
		d = d.Rederived()
	} else if !t.creatureDifficulty().RowStats {
		if p.Placement.Tail.Defence != 0 {
			d.Defence += p.DefenceDelta
		}
		if p.Placement.Tail.Absorption != 0 {
			d.Absorption += p.AbsorptionDelta
		}
	}
	d.NativeTraining = sim.NativeTraining{Present: true, Levels: h.Skill}
	return d
}

func RearmWithLayers(w *sim.World, id sim.EntityID, h data.Hero, profile data.Profile, fallback *data.Weapon, everEquipped bool, t *Table, rotationBase int32, layers []sim.Position, options ...InitialEquipment) (*data.Weapon, bool) {
	return rearmWithLayers(w, id, h, profile, fallback, everEquipped, t, rotationBase, layers, options)
}

func rearmWithLayers(w *sim.World, id sim.EntityID, h data.Hero, profile data.Profile, fallback *data.Weapon, everEquipped bool, t *Table, rotationBase int32, layers []sim.Position, placement []InitialEquipment) (*data.Weapon, bool) {
	items, _ := w.EquippedItems(id)
	var before sim.Entity
	for _, entity := range w.Entities() {
		if entity.ID == id {
			before = entity
			if entity.ActorLoad.Source.Class != 0 {
				if !items[0].Empty() || everEquipped || fallback == nil {
					return CurrentItemWeapon(items[0], t), true
				}
				weapon := *fallback
				return &weapon, true
			}
		}
	}
	loadout, ok := ResolveItemLoadout(items, fallback, everEquipped, t)
	if !ok {
		return nil, false
	}
	loadout.RotationSpeed = rotationBase
	AddPositions(&loadout, layers, t)
	if len(placement) > 0 && placement[0].Placed {
		actor, _ := w.Entity(id)
		if actor.PotionStats == ([4]int32{}) {
			p := placement[0]
			b, err := blockFor(p.Placement, t, DifficultyNormal, wornSet{places: items, added: layers})
			if err != nil {
				return nil, false
			}
			definition := p.definition(&actor, b, h, t)
			if p.HealthDelta != 0 {
				definition.HP = min(definition.MaxHP, definition.HP+p.HealthDelta)
			}
			if p.ManaDelta != 0 {
				definition.Mana = min(definition.MaxMana, definition.Mana+p.ManaDelta)
			}
			return ApplyRearmLoadout(w, id, h, profile, loadout, items, t, definition)
		}
	}
	if len(placement) > 0 && placement[0].Previous != nil {
		ApplyKeptSecondaryDamage(&loadout, before, *placement[0].Previous, items, placement[0].PreviousPositions, layers)
	}
	return ApplyRearmLoadout(w, id, h, profile, loadout, items, t)
}

// ApplyKeptSecondaryDamage is the one keep-or-rebuild step: when the change
// from previous to items allows it, the entity's live elemental triple joins
// the loadout. Call-order assumption: e is read before the rebuild writes it,
// previous is the worn set before the change and on the added positions of
// that set; game recomputeCharacter runs
// after mapWorld.rearm has updated invEquipmentItems, so for the subject
// previous equals items there and the triple is kept.
func ApplyKeptSecondaryDamage(loadout *data.Loadout, e sim.Entity, previous, items [sim.EquipSlots]sim.ItemInstance, on, now []sim.Position) {
	if kept, ok := KeepSecondaryDamage(e, previous, items, on, now); ok {
		loadout.KeptSecondaryDamage = kept
		loadout.KeepSecondaryDamage = true
	}
}

func KeepSecondaryDamage(e sim.Entity, previous, items [sim.EquipSlots]sim.ItemInstance, on, now []sim.Position) (data.SecondaryDamage, bool) {
	if !ItemRecipeEqual(previous[0], items[0]) {
		return data.SecondaryDamage{}, false
	}
	// A single armour change gives the order: removal writes first,
	// attachment last. Several changed places give no such order.
	var last sim.SecondaryDamage
	changes, added := 0, false
	change := func(was, item sim.ItemInstance) {
		if ItemRecipeEqual(was, item) {
			return
		}
		if d, ok := item.LastElement(); ok {
			last, added = d, true
			changes++
		} else if d, ok := was.LastElement(); ok {
			last = d
			changes++
		}
	}
	for i := range items {
		change(previous[i], items[i])
	}
	for _, p := range on {
		if !p.Item.Empty() {
			change(p.Item, sim.Positioned(now, p.Slot))
		}
	}
	for _, p := range now {
		if sim.Positioned(on, p.Slot).Empty() {
			change(sim.ItemInstance{}, p.Item)
		}
	}
	if changes == 1 {
		return data.SecondaryDamage(last), true
	}
	if added {
		return data.SecondaryDamage{}, false
	}
	return LiveSecondaryDamage(e)
}

// LiveSecondaryDamage is the live elemental triple a rearm keeps, and whether
// the entity has live state to keep it from.
func LiveSecondaryDamage(e sim.Entity) (data.SecondaryDamage, bool) {
	if !e.NativeBasis.BodyPresent && !e.ActorLoad.Present && e.SecondaryDamage == (sim.SecondaryDamage{}) {
		return data.SecondaryDamage{}, false
	}
	return data.SecondaryDamage{Base: e.SecondaryDamage.Base, Spread: e.SecondaryDamage.Spread, Selector: e.SecondaryDamage.Selector}, true
}

func ApplyRearmLoadout(w *sim.World, id sim.EntityID, h data.Hero, profile data.Profile,
	loadout data.Loadout, items [sim.EquipSlots]sim.ItemInstance, t *Table, initial ...sim.ActorDefinition) (*data.Weapon, bool) {
	var before sim.Entity
	for _, e := range w.Entities() {
		if e.ID == id {
			before = e
			h = PotionHero(h, e.PotionStats)
			break
		}
	}
	weapon := loadout.Weapon
	if before.ActorLoad.Source.Class != 0 {
		return weapon, true
	}
	if len(initial) > 0 {
		block := DerivedBlock(data.Derived{}, 0, sim.WeaponSpellNone)
		block.InitialPlacement = &initial[0]
		return weapon, w.SetDerived(id, block)
	}
	ApplyItemEffects(t, &loadout, items, profile.Fighter, w.Positions(id)...)
	ApplyModifierBlock(&loadout, before.NativeBasis)
	// The maximum pools grow by the experience the actor holds, partly learned
	// levels included (HERO-GENERAL-091).
	derived := h.RecomputeWithSkillXP(profile, loadout, before.SkillXP)
	if before.Humanoid {
		derived.RotationSpeed = rules.HumanTurnRate(derived.Speed)
	}
	// Resolve the derived weapon spell through the installed table.
	spellID, _ := SpellIDByToken(t, derived.Combat.SpellName)
	source := sim.WeaponSpellNone
	var authoritativeSpell uint16
	var authoritativePower int32
	for _, entity := range w.Entities() {
		if entity.ID == id {
			derived.Combat.SecondBase, derived.Combat.SecondSpread = SecondPair(entity)
			source = entity.WeaponSpellSource
			authoritativeSpell = entity.WeaponSpell
			authoritativePower = entity.WeaponSpellLevel
			break
		}
	}
	if source == sim.WeaponSpellInnate || source == sim.WeaponSpellLegacy {
		spellID = authoritativeSpell
		derived.Combat.SpellPower = authoritativePower
	}
	if spellID != 0 || derived.Combat.SpellPower != 0 {
		if source == sim.WeaponSpellNone || source == sim.WeaponSpellItem {
			source = sim.WeaponSpellLegacy
		}
	}
	wrote := w.SetDerived(id, DerivedBlock(derived, spellID, source))
	if wrote {
		w.SetPotionHeadroom(id, PotionHeadroom(h, profile, loadout.Rules))
	}
	return weapon, wrote
}

func CreditedSlot(slot int32) int32 {
	if slot <= data.SkillGeneral || slot >= data.SkillSlots {
		return data.SkillGeneral
	}
	return slot
}

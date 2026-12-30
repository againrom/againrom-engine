package sim

import (
	"slices"

	"againrom/pkg/intmath"
)

// PlayerParameterAutoHealing is a local selector. Historical native saves use
// selector3 for retreat; SAV-726 corrects the original meanings to retreat1 and
// autohealing3. Keep old native command meaning (DIV1302).
const PlayerParameterAutoHealing PlayerParameter = 4

type autoHealingPolicy struct {
	Present bool
	Percent uint32
}

type manaReserveRule uint8

const (
	playerReserve manaReserveRule = iota
	fixedReserve
)

var manaReserveRows = [...]struct {
	percent       func(uint32, bool) (uint32, bool)
	floor         func(*World, Entity) int32
	prepareDerive func(*Entity, uint32) bool
}{
	playerReserve: {
		percent: func(p uint32, present bool) (uint32, bool) { return p, present },
		floor:   (*World).playerManaFloor,
		prepareDerive: func(e *Entity, p uint32) bool {
			e.ActorLoad.Source.ManaReservePercent = p
			return true
		},
	},
	fixedReserve: {
		percent: func(uint32, bool) (uint32, bool) { return builtFloorPercent, true },
		floor: func(_ *World, e Entity) int32 {
			if s := e.ActorLoad.Source; s.Class != 0 && (!s.HasOwner || s.ManaReservePercent == builtFloorPercent) {
				return s.Number(NumberManaFloor)
			}
			return manaFloorOf(e.MaxMana, builtFloorPercent)
		},
		prepareDerive: func(e *Entity, p uint32) bool {
			if e.ActorLoad.Source.ManaReservePercent != p {
				e.setManaReserve(p)
			}
			return false
		},
	},
}

// AutoHealing returns the explicitly carried player policy. Absence is the
// historical native quarter-pool rule, not No or an inferred default.
func (w *World) AutoHealing(player uint32) (uint32, bool) {
	if player >= w.players() {
		return 0, false
	}
	p := w.autoHealing[player]
	return p.Percent, p.Present
}

// ImportAutoHealing transports Player+58 without deriving or normalizing an
// actor's saved floor. The game admits only an unambiguous source Player slot.
func (w *World) ImportAutoHealing(player, percent uint32) bool {
	if player >= w.players() {
		return false
	}
	w.autoHealing[player] = autoHealingPolicy{Present: true, Percent: percent}
	return true
}

// SetAutoHealing applies the reserve atomically. ROM1 modes 0..2 mean
// 100/50/0, 3..100 are percentages, and invalid modes rederive at the
// old percentage (TOWN-AUTOHEAL-458, SAV-726). ROM2 keeps 95 (R2-ENGINE-5227).
// Preserve a matching unit's initial full floor until its next ordinary
// derive (R2-ENGINE-6146). Only a stale percentage needs a new floor here.
func (w *World) SetAutoHealing(player uint32, value int32) bool {
	if player >= w.players() {
		return false
	}
	if w.savedGroups.PlayersPresent && w.uniqueSavedPlayerSlot(player) == 0 {
		return false
	}
	percent, present := w.AutoHealing(player)
	if value >= 0 && value <= 2 {
		percent, present = uint32(2-value)*50, true
	} else if value >= 3 && value <= 100 {
		percent, present = uint32(value), true
	}
	row := manaReserveRows[w.game.manaReserve]
	percent, present = row.percent(percent, present)
	if !present {
		return false
	}
	next := *w
	next.entities = slices.Clone(w.entities)
	next.autoHealing[player] = autoHealingPolicy{Present: true, Percent: percent}
	for i := range next.entities {
		e := &next.entities[i]
		if e.Owner != player || e.ActorLoad.Source.Class == 0 || !e.ActorLoad.Source.HasOwner {
			continue
		}
		if row.prepareDerive(e, percent) && !next.deriveSource(i) {
			return false
		}
	}
	*w = next
	return true
}

func (w *World) globalHealAllowed(ci int) bool {
	_, present := w.AutoHealing(w.entities[ci].Owner)
	return present && w.healArmMana(ci)
}

// healArmMana is the heal arm's own gate: a book, a nonzero mana word and
// mana above the floor word.
func (w *World) healArmMana(ci int) bool {
	e := w.entities[ci]
	if e.KnownSpells == 0 || e.Mana == 0 {
		return false
	}
	if s := e.ActorLoad.Source; s.Class != 0 && !s.HasSpellbook {
		return false
	}
	return !manaWordCovers(w.manaFloor(e), e.Mana) // AI-964
}

// manaWordCovers compares two signed mana amounts (AI-963 to AI-965,
// R2-ENGINE-2041).
func manaWordCovers(held, need int32) bool { return need <= held }

// manaFloorOf is the share of the maximum mana (AI-968).
func manaFloorOf(maxMana int32, percent uint32) int32 {
	return intmath.MulDiv(maxMana, int32(percent), 100)
}

// builtFloorPercent is the percentage a Player is built with in both games
// (AI-968, R2-ENGINE-5227).
const builtFloorPercent = 95

// manaFloor is the unit's floor word, derived where it stores none.
func (w *World) manaFloor(e Entity) int32 {
	return manaReserveRows[w.game.manaReserve].floor(w, e)
}

func (w *World) playerManaFloor(e Entity) int32 {
	if s := e.ActorLoad.Source; s.Class != 0 {
		return s.Number(NumberManaFloor)
	}
	percent, present := w.AutoHealing(e.Owner)
	if !present {
		percent = builtFloorPercent
		if w.game.bareFloorIsMaximum && w.wearsNothing(e.ID) {
			percent = 100
		}
	}
	return manaFloorOf(e.MaxMana, percent)
}

// ForgetAutoHealing takes the policy off players: their mages heal by the rule
// without one (unarmedHeal).
func (w *World) ForgetAutoHealing(players ...uint32) {
	for _, p := range players {
		if p < w.players() {
			w.autoHealing[p] = autoHealingPolicy{}
		}
	}
}

func (w *World) wearsNothing(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || i >= len(w.equipment) {
		return true
	}
	for _, it := range Worn(&w.equipment[i], w.positions[w.entities[i].ID]...) {
		if !it.Empty() {
			return false
		}
	}
	return true
}

func (w *World) unarmedHeal(ci int) (SpellRule, bool) {
	if _, present := w.AutoHealing(w.entities[ci].Owner); present {
		if !w.globalHealAllowed(ci) {
			return SpellRule{}, false
		}
		heal, ok := w.bookSpell(w.entities[ci], uint32(w.healSpell()))
		return heal, ok && heal.Restorative
	}
	heal, ok := w.knownRestorative(ci)
	return heal, ok && w.affordsAutoHeal(ci, heal)
}

// Handover joins the current player's policy. Do this at the ownership writer,
// never as a LOAD repair or a reader-side mutation of the saved actor floor.
func (w *World) inheritAutoHealing(i int) {
	e := &w.entities[i]
	percent, present := w.AutoHealing(e.Owner)
	if !present || e.ActorLoad.Source.Class == 0 || !e.ActorLoad.Source.HasOwner {
		return
	}
	percent, _ = manaReserveRows[w.game.manaReserve].percent(percent, present)
	e.setManaReserve(percent)
}

func (e *Entity) setManaReserve(percent uint32) {
	e.ActorLoad.Source.ManaReservePercent = percent
	e.ActorLoad.Source.SetNumber(NumberManaFloor, manaFloorOf(e.MaxMana, percent))
	e.retireCurrentProfile()
}

// stafflessHealer reports whether entity i is a participant's mage that can do
// nothing in a fight but heal: no weapon spell, no armed damaging cast, and a
// restorative spell in its book. The second game's rule is the claim's: a
// player's mage with the mage bit whose attack range is below 2 (R2-ENGINE-2873).
func (w *World) stafflessHealer(i int) bool {
	return attackLeftOutRows[w.game.orders.attackRegroup.leftOut](w, i)
}

// attackLeftOutRule selects which unit a group's attack order leaves out.
type attackLeftOutRule uint8

const (
	attackLeftOutHealer attackLeftOutRule = iota
	attackLeftOutShortMage
)

// attackLeftOutRows holds the test of each attackLeftOutRule.
var attackLeftOutRows = [...]func(w *World, i int) bool{
	attackLeftOutHealer:    (*World).staffHealer,
	attackLeftOutShortMage: (*World).shortRangeMage,
}

// staffHealer is the first game's test: a participant's mage with no weapon
// spell, no armed damaging cast and a restorative spell.
func (w *World) staffHealer(i int) bool {
	e := w.entities[i]
	if !w.HumanOwner(e.Owner) || !isMage(e) || e.WeaponSpell != 0 || w.armsDamage(e) {
		return false
	}
	_, heals := w.knownRestorative(i)
	return heals
}

// armsDamage reports a damaging book spell armed for automatic casting.
func (w *World) armsDamage(e Entity) bool {
	return slices.ContainsFunc(e.AutoSpells[:], func(id uint8) bool {
		if id == 0 {
			return false
		}
		armed, ok := w.bookSpell(e, uint32(id))
		return ok && armed.Damaging
	})
}

// attackedTogether reports whether the command at index k is one of several
// unit attack orders in the same press that name the same victim, which is what
// one click over a selected group produces.
func attackedTogether(cmds []Command, k int) bool {
	for _, c := range cmds {
		if c.Entity != cmds[k].Entity && SameOrder(c, cmds[k]) {
			return true
		}
	}
	return false
}

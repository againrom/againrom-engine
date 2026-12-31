package ui

import "slices"

// spellAim is the kind of target a spell asks for.
type spellAim uint8

const (
	// aimTarget is the zero value, so a custom entry that sets no flag stays a
	// unit-target spell.
	aimTarget spellAim = iota
	aimArea
	aimSelf
)

// spellAim reads the kind off the book entry; a spell the book lacks is a
// target spell.
func (v *Viewer) spellAim(id uint32) spellAim {
	for _, entry := range v.spellbook {
		if entry.ID != id {
			continue
		}
		if entry.SelfOnly {
			return aimSelf
		}
		if entry.PointTarget {
			return aimArea
		}
		return aimTarget
	}
	return aimTarget
}

// castCursorAt is the cursor an armed spell answers over the game area, and
// false where the ordinary cursor stands. Where castSightAt fails, off the map
// too, every cast arm answers move (MENU-CAST-153, R2-ENGINE-1190).
// Otherwise an item cast answers everywhere, but one picked in the book that
// wants a unit over a unit alone (AI-CURSOR-229, R2-ENGINE-5823); an area spell
// everywhere; a target spell over a unit the party sees; a self spell over a
// selected unit that holds it.
// The click is made under the answer, so elsewhere it is the ordinary click.
// A hostile-only book spell answers PointerKeys.BookCastSelects elsewhere.
// Where a book cast of the second game answers move, a sack in the caster's
// reach answers pickup (R2-ENGINE-5908).
func (v *Viewer) castCursorAt(x, y int) (string, bool) {
	name, ok := v.castArmCursor(x, y)
	if ok && name == "move" && v.missionScreen.Pointer.BookCastTakesSack && (v.itemCast == nil || v.itemCast.fromBook) {
		mask, hit, hasHit := v.hoverMask(x, y)
		if pickupGate(presentSelected(v.sel, v.entities), mask, hit, hasHit) {
			return "pickup", true
		}
	}
	return name, ok
}

// castArmCursor is castCursorAt before the sack test.
func (v *Viewer) castArmCursor(x, y int) (string, bool) {
	if v.itemCast == nil && v.selectedSpell == 0 {
		return "", false
	}
	if name, ok := v.castKeyCursor(x, y); ok {
		return name, true
	}
	if !v.castSightAt(x, y) {
		return "move", true
	}
	if c := v.itemCast; c != nil {
		if c.fromBook && v.scrollWantsUnit != nil && v.scrollWantsUnit(c.spell) {
			if mask, _, _ := v.hoverMask(x, y); mask&(hoverMaskUnit|hoverMaskAirUnit) == 0 {
				return "move", true
			}
		}
		return "cast", true
	}
	bookUnit := v.bookTargetsUnit(v.selectedSpell)
	switch v.spellAim(v.selectedSpell) {
	case aimArea:
		return "cast", true
	case aimSelf:
		if id, hit := v.castVictimAt(x, y); hit && v.spellCasterHolds(id) {
			return "cast", true
		}
		if bookUnit {
			if mask, _, _ := v.hoverMask(x, y); mask&(hoverMaskUnit|hoverMaskAirUnit) == 0 {
				return "move", true
			}
		}
	default:
		if bookUnit {
			mask, _, _ := v.hoverMask(x, y)
			if mask&(hoverMaskUnit|hoverMaskAirUnit) == 0 {
				return "move", true
			}
			// castOnce: the cast was armed with the book shut (DIV-2274, DIV-2265).
			if !v.castOnce && v.bookTargetsHostileOnly(v.selectedSpell) && mask&hoverMaskHostile == 0 {
				return "move", !v.missionScreen.Pointer.BookCastSelects
			}
			return "cast", true
		}
		if _, hit := v.castVictimAt(x, y); hit {
			return "cast", true
		}
	}
	return "", false
}

// castFromBook reports a cast chosen in the open book, with no order mode
// raised for it.
func (v *Viewer) castFromBook() bool {
	if v.itemCast != nil {
		return v.itemCast.fromBook
	}
	return v.spellNeedsBook && v.spellModeLive()
}

// castKeyCursor is the pointer a held key gives in place of a cast chosen in
// the book: Alt moves, Ctrl attacks a unit and swarms anywhere else, Shift
// selects on the ground (AI-CURSOR-052, R2-ENGINE-5823, AI-CURSOR-229). In the
// first game Alt over a building the one hero can enter is town (AI-CURSOR-209).
// A key-armed order and a cast from the pack read no key.
func (v *Viewer) castKeyCursor(x, y int) (string, bool) {
	if !v.castFromBook() {
		return "", false
	}
	town := v.missionScreen.Pointer.BookCastUsesTown
	if !town && !v.altLatch && !v.ctrlLatch && !v.shiftLatch {
		return "", false
	}
	mask, _, _ := v.hoverMask(x, y)
	switch {
	case v.altLatch:
		if !v.missionScreen.Pointer.AltFirst && townGate(presentSelected(v.sel, v.entities), mask) {
			return "town", true
		}
		return "move", true
	case town && townGate(presentSelected(v.sel, v.entities), mask):
		if v.ctrlLatch {
			return "attack", true
		}
		return "town", true
	case v.ctrlLatch && mask&(hoverMaskUnit|hoverMaskAirUnit) != 0:
		return "attack", true
	case v.ctrlLatch:
		return "swarm", true
	case v.shiftLatch && mask&hoverMaskUnitAny == 0:
		return "select", true
	}
	return "", false
}

// castSightAt reports whether the cell under a frame point takes a cast.
func (v *Viewer) castSightAt(x, y int) bool {
	col, row, inside := v.groundCellAt(float64(x), float64(y))
	return inside && v.cellInSight(col, row)
}

// castVictimAt is the unit decide would name for a cast click, less a unit the
// party may not see.
func (v *Viewer) castVictimAt(x, y int) (uint32, bool) {
	ref, hit := v.hoverAt(x, y)
	id := ref.ID
	hit = hit && ref.Kind == InspectionUnit
	if !hit {
		return 0, false
	}
	for _, e := range v.entities {
		if e.ID == id {
			return id, v.fogGateEntity(e.Owner, e.Cell.X, e.Cell.Y)
		}
	}
	return 0, false
}

func (v *Viewer) spellCasterHolds(id uint32) bool {
	casters := bookCasters(presentSelected(v.sel, v.entities), v.selectedSpell)
	return slices.ContainsFunc(casters, func(e MapEntity) bool { return e.ID == id })
}

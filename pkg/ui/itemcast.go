package ui

// Item casts deliberately bypass the learned spellbook. Arming is display-only;
// the simulation reserves one item only after a real map release.
type itemCastSelection struct {
	owner    uint32
	index    int
	spell    uint32
	key      string
	fromBook bool
	shortcut bool
	units    []BookItemCastUnit
}
type MapItemCast func(owner uint32, index int, key string, victim uint32, x, y int, atCell bool)

func (v *Viewer) SetItemCastSink(sink MapItemCast) { v.itemCastSink = sink }

// SetScrollTargets sets which spells' scrolls want a unit (AI-1625,
// R2-ENGINE-7424); the other scrolls go to a cell.
func (v *Viewer) SetScrollTargets(unit func(spell uint32) bool) { v.scrollWantsUnit = unit }

func (v *Viewer) itemCastOwnerPresent(present []MapEntity, owner uint32) bool {
	return (v.missionScreen.MultiUnitItemCast || len(present) == 1) && v.itemCasterSelected(present, owner)
}

// itemCasterSelected: the scroll's owner is the player's and among the selected.
func (v *Viewer) itemCasterSelected(present []MapEntity, owner uint32) bool {
	for _, e := range present {
		if e.ID == owner {
			return v.localOwner == 0 || e.Owner == v.localOwner
		}
	}
	return false
}

func (v *Viewer) ArmItemCast(owner uint32, index int, spell uint32, key string) bool {
	present := presentSelected(v.sel, v.entities)
	if v.itemCastSink == nil || !v.itemCastOwnerPresent(present, owner) || index < 0 || spell == 0 {
		return false
	}
	v.dropArmedOrder()
	v.armScrollCast(&itemCastSelection{owner: owner, index: index, spell: spell, key: key})
	return true
}

// pressBookScroll is a press on a cell a carried scroll fills: the pack's own
// arm, and a second press on the armed cell clears it as on a spell cell.
func (v *Viewer) pressBookScroll(spell uint32, s BookItemCast, shortcut bool) {
	if c := v.itemCast; !shortcut && c != nil && c.spell == spell && c.index == s.Index && c.key == s.Key {
		v.clearScrollCast()
		return
	}
	if len(s.Units) > 0 {
		present := presentSelected(v.sel, v.entities)
		if v.itemCastSink == nil || len(present) == 0 || s.Index < 0 || spell == 0 {
			return
		}
		for _, e := range present {
			if v.localOwner != 0 && e.Owner != v.localOwner {
				return
			}
		}
		v.dropArmedOrder()
		v.armScrollCast(&itemCastSelection{owner: v.spellbookOwner, index: s.Index, spell: spell, key: s.Key})
	} else if !v.ArmItemCast(v.spellbookOwner, s.Index, spell, s.Key) {
		return
	}
	v.itemCast.fromBook, v.itemCast.shortcut = true, shortcut
	v.itemCast.units = append([]BookItemCastUnit(nil), s.Units...)
}

// readBookScrolls has each present unit read its own scroll on itself and
// answers which units did.
func (v *Viewer) readBookScrolls(present []MapEntity, scrolls []BookItemCastUnit) map[uint32]bool {
	read := make(map[uint32]bool, len(scrolls))
	for _, s := range scrolls {
		if v.itemCastSink == nil || !v.itemCastOwnerPresent(present, s.Owner) {
			continue
		}
		v.itemCastSink(s.Owner, s.Index, s.Key, s.Owner, 0, 0, false)
		read[s.Owner] = true
	}
	return read
}

// bookLitSpell is the spell whose cell reads as pressed: the armed scroll's
// when a book cell holds that scroll, else the selected spell.
func (v *Viewer) bookLitSpell() uint32 {
	if c := v.itemCast; c != nil {
		for _, e := range v.spellbook {
			if e.ID == c.spell && e.ItemCast != nil && e.ItemCast.Index == c.index {
				return e.ID
			}
		}
	}
	return v.selectedSpell
}

// itemCastListed: the book still lists the armed scroll.
func (v *Viewer) itemCastListed() bool {
	c := v.itemCast
	for _, e := range v.spellbook {
		if e.ID == c.spell && e.ItemCast != nil && e.ItemCast.Index == c.index && e.ItemCast.Key == c.key {
			c.units = append(c.units[:0], e.ItemCast.Units...)
			return true
		}
	}
	return false
}

// releaseItemCast casts the armed scroll; one picked in the shown book stays
// armed, as a spell does.
func (v *Viewer) releaseItemCast(x, y int) {
	c := v.itemCast
	if c == nil || v.itemCastSink == nil {
		v.clearScrollCast()
		return
	}
	if v.scrollDropped(true) {
		v.clearScrollCast()
	}
	present := presentSelected(v.sel, v.entities)
	var targets []BookItemCastUnit
	if len(c.units) > 0 {
		inSel := make(map[uint32]bool, len(present))
		for _, e := range present {
			if v.localOwner != 0 && e.Owner != v.localOwner {
				v.clearScrollCast()
				return
			}
			inSel[e.ID] = true
		}
		for _, u := range c.units {
			if inSel[u.Owner] {
				targets = append(targets, u)
			}
		}
		if len(targets) == 0 {
			v.clearScrollCast()
			return
		}
	} else {
		if !v.itemCasterSelected(present, c.owner) {
			v.clearScrollCast()
			return
		}
		targets = []BookItemCastUnit{{Owner: c.owner, Index: c.index, Key: c.key}}
	}
	if !v.castSightAt(x, y) {
		return
	}
	col, row, _ := v.groundCellAt(float64(x), float64(y))
	mask, hit, hasHit := v.hoverMask(x, y)
	if v.scrollWantsUnit != nil {
		// A spell for a cell goes to the cell under a unit too. One for a unit
		// goes to the cell of a structure or a sack, and nowhere on bare ground
		// (AI-1283).
		switch wants := v.scrollWantsUnit(c.spell); {
		case !wants:
			hit, hasHit = 0, false
		case !hasHit && mask&(hoverMaskStructure|hoverMaskDrawable) == 0:
			return
		}
	}
	for _, u := range targets {
		v.itemCastSink(u.Owner, u.Index, u.Key, hit, col, row, !hasHit)
	}
}

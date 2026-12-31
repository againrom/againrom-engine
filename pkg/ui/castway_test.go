package ui

import (
	"image"
	"testing"

	"againrom/pkg/rules"
)

func TestArmingWayDecidesAnAttackSpellOverAFriend(t *testing.T) {
	const caster, friend, mage, foe = uint32(5), uint32(6), uint32(7), uint32(9)
	cells := map[uint32]image.Point{caster: {X: 3, Y: 3}, friend: {X: 5, Y: 3}, mage: {X: 3, Y: 5}, foe: {X: 7, Y: 3}}
	ways := []struct {
		name  string
		atAll bool
		arm   func(v *Viewer, id uint32)
	}{
		{"lit in the book", false, func(*Viewer, uint32) {}},
		{"C over the open book", false, func(v *Viewer, _ uint32) { v.castKey() }},
		{"Cast cell over the open book", false, func(v *Viewer, _ uint32) {
			v.pressCommandPanelCell(commandCellCast, true)
		}},
		{"C with the book shut, then picked in that book", true, func(v *Viewer, id uint32) {
			v.toggleHudPanel(hudPanelBook)
			v.selectedSpell = 0
			v.clearArmedCast()
			v.castKey()
			x, y := sbEntryPoint(t, v, v.spellbook, 0)
			sbClick(v, x, y)
		}},
		{"C with the book shut", true, func(v *Viewer, _ uint32) {
			v.toggleHudPanel(hudPanelBook)
			v.castKey()
		}},
		{"hot key with the book shut", true, func(v *Viewer, id uint32) {
			v.quickSpells = &ShortcutSlots{}
			v.bindShortcut(0, Shortcut{Spell: id})
			v.toggleHudPanel(hudPanelBook)
			v.quickSpell(0, false, 0, 0)
		}},
	}
	for _, name := range []string{"Fire_Arrow", "Ice_Missile", "Lightning", "Prismatic_Spray", "Diamond_Dust", "Drain_Life", "Stone_Curse"} {
		number, ok := rules.SpellNumber(rules.SpellGameSecond, name)
		if !ok {
			t.Fatalf("setup: no spell %s", name)
		}
		id := uint32(number)
		book := []SpellEntry{{ID: id, Name: name, BookUnitTarget: true,
			BookHostileOnly: rules.SpellBookTarget(rules.SpellGameSecond, number) == rules.BookTargetHostileUnit}}
		for _, way := range ways {
			for _, over := range []uint32{friend, caster, foe} {
				for _, ctrl := range []bool{false, true} {
					a := spellbookTestApp(t)
					mapAtScaleOne(a)
					v := a.flow.viewer
					v.missionScreen.Pointer.BookCastSelects = true
					v.missionScreen.CastKeyNeedsClosedBook, v.missionScreen.CastArmsUnpicked = true, true
					v.SetLocalOwner(1)
					var units []MapEntity
					for _, unit := range []uint32{caster, friend, mage, foe} {
						owner := uint32(1)
						if unit == foe {
							owner = 2
						}
						units = append(units, MapEntity{ID: unit, Owner: owner, Hostile: unit == foe, Cell: cells[unit],
							Life: LifeAlive, CastCapable: unit == caster || unit == mage, PlayerCharacter: unit == caster})
					}
					v.SetEntities(units)
					v.sel = selection{caster, mage}
					if !v.hudShown(hudPanelBook) {
						v.toggleHudPanel(hudPanelBook)
					}
					v.SetSpellbook(caster, book)
					bx, by := sbEntryPoint(t, v, book, 0)
					sbClick(v, bx, by)
					way.arm(v, id)
					v.ctrlLatch = ctrl
					cursor, kind := "cast", orderKindCast
					switch {
					case way.atAll:
					case ctrl:
						cursor, kind = "attack", orderKindAttack
					case over != foe:
						cursor, kind = "select", orderKindNone
					}
					x, y := cellPoint(v, cells[over].X, cells[over].Y)
					got := v.gestureCursorAt(x, y)
					orders, _ := tapAt(v, x, y)
					want := 2
					if kind == orderKindNone {
						want = 0
					}
					fine := got == cursor && len(orders) == want
					for _, o := range orders {
						fine = fine && o.kind == kind && o.victim == over
					}
					if !fine {
						t.Errorf("%s, %s, over unit %d, ctrl %v: cursor %q orders %+v, want cursor %q and %d orders",
							name, way.name, over, ctrl, got, orders, cursor, want)
					}
				}
			}
		}
	}
}

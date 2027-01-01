package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"
)

// A scroll armed from the pack stays through every act on the book
// (AI-1918, R2-ENGINE-7947). It releases on a click at the caster's own figure
// for a fighter (no mana, every book cell unavailable) as for a mage, with the
// book bar shut or open.
func TestAFighterAimsAnArmedScrollAtHimselfByClick(t *testing.T) {
	cellAt := func(v *Viewer, id uint32) (int, int) {
		i := slices.IndexFunc(v.spellbook, func(e SpellEntry) bool { return e.ID == id })
		return sbEntryPoint(t, v, v.spellbook, i)
	}
	setBook := func(v *Viewer, open bool) {
		if v.hudShown(hudPanelBook) != open {
			v.toggleHudPanel(hudPanelBook)
		}
	}
	drag := func(v *Viewer, remove bool) {
		setBook(v, true)
		x, y := cellAt(v, castTarget)
		v.command(appInput{PrimaryPressed: true, CursorX: x, CursorY: y})
		x, y = cellAt(v, castArea)
		in := appInput{CursorX: x, CursorY: y}
		in.Viewer.PrimaryDown = true
		v.command(in)
		if v.selectedSpell != castArea {
			t.Fatalf("setup: the drag lit spell %d", v.selectedSpell)
		}
		if remove {
			in.Viewer.SecondaryDown = true
			in.CursorX++
			v.command(in)
			if v.selectedSpell != 0 {
				t.Fatalf("setup: the drag left spell %d lit", v.selectedSpell)
			}
		}
		v.command(appInput{PrimaryReleased: true, CursorX: in.CursorX, CursorY: y})
	}
	hotKey := func(v *Viewer, open bool) {
		setBook(v, open)
		v.quickSpells = &ShortcutSlots{}
		v.bindShortcut(0, Shortcut{Spell: castArea})
		v.quickSpell(0, false, 0, 0)
	}
	for _, act := range []struct {
		name string
		do   func(v *Viewer)
	}{
		{"pick by click", func(v *Viewer) { setBook(v, true); chooseSpell(t, v, castArea) }},
		{"pick removed by click", func(v *Viewer) {
			setBook(v, true)
			chooseSpell(t, v, castArea)
			x, y := cellAt(v, castArea)
			sbClick(v, x, y)
		}},
		{"pick by drag", func(v *Viewer) { drag(v, false) }},
		{"pick removed by drag", func(v *Viewer) { drag(v, true) }},
		{"hot key, book open", func(v *Viewer) { hotKey(v, true) }},
		{"hot key, book shut", func(v *Viewer) { hotKey(v, false) }},
		{"Cast after a pick, book shut", func(v *Viewer) {
			setBook(v, true)
			chooseSpell(t, v, castArea)
			setBook(v, false)
			v.castKey()
		}},
		{"Cast with no spell, book shut", func(v *Viewer) { setBook(v, false); v.castKey() }},
		{"book opened and shut", func(v *Viewer) { setBook(v, true); setBook(v, false) }},
	} {
		for _, second := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/second=%v", act.name, second), func(t *testing.T) {
				_, v := castCursorApp(t)
				v.missionScreen.CastArmsUnpicked = second
				v.missionScreen.Pointer.BookCastSelects = second
				casts := 0
				v.SetItemCastSink(func(uint32, int, string, uint32, int, int, bool) { casts++ })
				x, y := cellPoint(v, castCells.ground[0], castCells.ground[1])
				if !v.ArmItemCast(panelCasterID, 0, castTarget, "k") {
					t.Fatal("not armed")
				}
				act.do(v)
				if got := v.gestureCursorAt(x, y); v.itemCast == nil || got != "cast" {
					t.Fatalf("scroll %+v, cursor %q; want the armed scroll and cast", v.itemCast, got)
				}
				byHand := act.name != "hot key, book shut" && act.name != "Cast after a pick, book shut" &&
					act.name != "Cast with no spell, book shut" && v.hudShown(hudPanelBook)
				if ords, _ := tapAt(v, x, y); len(ords) != 0 || casts != 1 || v.itemCast != nil {
					t.Fatalf("the click: orders %+v, scroll casts %d, scroll %+v", ords, casts, v.itemCast)
				}
				if v.hudShown(hudPanelBook) != byHand {
					t.Fatalf("book shown %v after the click, want %v", v.hudShown(hudPanelBook), byHand)
				}

				if !v.ArmItemCast(panelCasterID, 0, castTarget, "k") {
					t.Fatal("not armed again")
				}
				act.do(v)
				rightUpAt(v, x, y)
				tapAt(v, x, y)
				if v.itemCast != nil || casts != 1 {
					t.Fatalf("after the right click: scroll %+v, casts %d", v.itemCast, casts)
				}
			})
		}
	}

	for _, tc := range []struct {
		name string
		ent  MapEntity
	}{
		{"mage", MapEntity{ID: panelCasterID, Owner: 1, Cell: image.Pt(3, 3), Life: LifeAlive, CastCapable: true, MaxMana: 50, SpellStateKnown: true, KnownSpells: 1 << 3}},
		{"fighter", MapEntity{ID: panelCasterID, Owner: 1, Cell: image.Pt(3, 3), Life: LifeAlive, SpellStateKnown: true}},
	} {
		for _, open := range []bool{false, true} {
			t.Run(tc.name, func(t *testing.T) {
				_, v := panelCasterApp(t)
				v.SetEntities([]MapEntity{tc.ent, {ID: panelVictimID, Owner: 2, Cell: image.Pt(7, 3), Life: LifeAlive}})
				var got []uint32
				v.SetItemCastSink(func(owner uint32, index int, key string, victim uint32, x, y int, cell bool) {
					got = append(got, victim)
				})
				if open && !v.hudShown(hudPanelBook) {
					v.toggleHudPanel(hudPanelBook)
				}
				entries := make([]SpellEntry, 24)
				for i := range entries {
					entries[i] = SpellEntry{ID: uint32(i + 1), Unavailable: tc.name == "fighter"}
				}
				v.SetSpellbookCatalog(panelCasterID, entries)
				if !v.ArmItemCast(panelCasterID, 0, 3, "k") {
					t.Fatal("not armed")
				}
				x, y := cellPoint(v, 3, 3)
				ords, ok := tapAt(v, x, y)
				t.Logf("book open %v: orders %+v ok %v sink %v", open, ords, ok, got)
				if len(got) != 1 || got[0] != panelCasterID {
					t.Fatalf("self aim: sink %v", got)
				}
			})
		}
	}
}

func TestASpellKeyDropsTheScrollArmOfTheKeyBefore(t *testing.T) {
	const scrollSpell, known uint32 = 24, 3
	_, v := panelCasterApp(t)
	v.SetEntities([]MapEntity{
		{ID: panelCasterID, Cell: image.Pt(3, 3), Life: LifeAlive, CastCapable: true, SpellStateKnown: true, KnownSpells: 1 << known, MaxMana: 100, Mana: 100},
		{ID: panelVictimID, Cell: image.Pt(7, 3), Life: LifeAlive},
	})
	scrolls := 0
	v.SetItemCastSink(func(uint32, int, string, uint32, int, int, bool) { scrolls++ })
	v.SetSpellbook(panelCasterID, []SpellEntry{{ID: known, Name: "Known"},
		{ID: scrollSpell, Name: "Scroll", Unavailable: true, ItemCast: &BookItemCast{Index: 2, Key: "scroll"}}})
	v.SetQuickSpells(&ShortcutSlots{{Spell: scrollSpell}, {Spell: known}})
	if v.hudShown(hudPanelBook) {
		v.toggleHudPanel(hudPanelBook)
	}
	v.quickSpell(0, false, -1, -1)
	if v.itemCast == nil {
		t.Fatal("setup: the key of the scroll did not arm it")
	}
	v.quickSpell(1, false, -1, -1)
	x, y := cellPoint(v, 7, 3)
	orders, _ := tapAt(v, x, y)
	if v.itemCast != nil || scrolls != 0 || len(orders) != 1 || v.selectedSpell != known {
		t.Fatalf("the click: orders %+v, %d scrolls spent, scroll %+v, spell %d", orders, scrolls, v.itemCast, v.selectedSpell)
	}
}

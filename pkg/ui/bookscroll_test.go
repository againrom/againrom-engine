package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"
)

type bookScrollShot struct {
	owner, victim uint32
	index         int
	key           string
}

// bookScrollFighter is a selected fighter (no mana, no known spell) whose book
// shows a scroll of spell 24 at the fifth cell of an otherwise covered catalog.
func bookScrollFighter(t *testing.T) (*Viewer, *[]bookScrollShot) {
	t.Helper()
	_, v := panelCasterApp(t)
	v.SetEntities([]MapEntity{
		{ID: panelCasterID, Owner: 1, Cell: image.Pt(3, 3), Life: LifeAlive, SpellStateKnown: true},
		{ID: panelVictimID, Owner: 2, Cell: image.Pt(7, 3), Life: LifeAlive},
	})
	shots := new([]bookScrollShot)
	v.SetItemCastSink(func(owner uint32, index int, key string, victim uint32, x, y int, cell bool) {
		*shots = append(*shots, bookScrollShot{owner, victim, index, key})
	})
	entries := make([]SpellEntry, 24)
	for i := range entries {
		entries[i] = SpellEntry{ID: uint32(i + 1), Unavailable: true}
	}
	entries[4] = SpellEntry{ID: 24, Unavailable: true, ItemCast: &BookItemCast{Index: 2, Key: "scroll"}}
	v.SetSpellbookCatalog(panelCasterID, entries)
	if !v.hudShown(hudPanelBook) {
		v.toggleHudPanel(hudPanelBook)
	}
	return v, shots
}

func bookCellCentre(t *testing.T, v *Viewer, slot int) (int, int) {
	t.Helper()
	bar, cols, ok := v.spellbookBar()
	if !ok {
		t.Fatal("no book bar")
	}
	r := bookCellRects(bar, cols)[slot]
	return r.Min.X + r.Dx()/2, r.Min.Y + r.Dy()/2
}

// A press on the cell a scroll fills arms the pack's item cast; the release on
// the fighter's own figure reaches the item-cast sink with the scroll's pack
// cell and identity, aimed at himself.
func TestABookScrollCellArmsTheItemCastAndReachesHisOwnFigure(t *testing.T) {
	v, shots := bookScrollFighter(t)
	x, y := bookCellCentre(t, v, 4)
	sbClick(v, x, y)
	if c := v.itemCast; c == nil || c.owner != panelCasterID || c.index != 2 || c.spell != 24 || c.key != "scroll" {
		t.Fatalf("item cast after the book press: %+v", c)
	}
	if v.selectedSpell != 0 || v.bookLitSpell() != 24 {
		t.Fatalf("selected spell %d lit %d, want no book spell and the scroll's cell lit", v.selectedSpell, v.bookLitSpell())
	}
	fx, fy := cellPoint(v, 3, 3)
	tapAt(v, fx, fy)
	want := bookScrollShot{panelCasterID, panelCasterID, 2, "scroll"}
	if len(*shots) != 1 || (*shots)[0] != want || v.itemCast == nil {
		t.Fatalf("sink %+v item cast %+v, want one %+v", *shots, v.itemCast, want)
	}
	// R2-ENGINE-4315: a multi-unit selection sends one scroll order per
	// selected unit carrying the scroll (from its own bag), skipping a unit
	// without it; an inventory-selected scroll sends only for its own unit.
	*shots = nil
	v.SetMissionScreen(MissionScreen{MultiUnitItemCast: true})
	const allyID, thirdID uint32 = 901, 902
	v.SetEntities([]MapEntity{
		{ID: panelCasterID, Owner: 1, Cell: image.Pt(3, 3), Life: LifeAlive, SpellStateKnown: true},
		{ID: allyID, Owner: 1, Cell: image.Pt(4, 3), Life: LifeAlive, SpellStateKnown: true},
		{ID: thirdID, Owner: 1, Cell: image.Pt(5, 3), Life: LifeAlive, SpellStateKnown: true},
		{ID: panelVictimID, Owner: 2, Cell: image.Pt(7, 3), Life: LifeAlive},
	})
	v.sel = selection{panelCasterID, allyID, thirdID}
	entries := make([]SpellEntry, 24)
	for i := range entries {
		entries[i] = SpellEntry{ID: uint32(i + 1), Unavailable: true}
	}
	entries[4] = SpellEntry{ID: 24, Unavailable: true, ItemCast: &BookItemCast{
		Index: 2, Key: "scrollA",
		Units: []BookItemCastUnit{
			{Owner: panelCasterID, Index: 2, Key: "scrollA"},
			{Owner: allyID, Index: 5, Key: "scrollB"},
		},
	}}
	v.SetSpellbookCatalog(panelCasterID, entries)
	sbClick(v, x, y)
	vx, vy := cellPoint(v, 7, 3)
	tapAt(v, vx, vy)
	if len(*shots) != 2 || (*shots)[0] != (bookScrollShot{panelCasterID, panelVictimID, 2, "scrollA"}) ||
		(*shots)[1] != (bookScrollShot{allyID, panelVictimID, 5, "scrollB"}) {
		t.Fatalf("multi-unit book scroll shots = %+v", *shots)
	}
	*shots = nil
	v.sel = selection{panelCasterID}
	single := slices.Clone(entries)
	single[4].ItemCast = &BookItemCast{Index: 2, Key: "scrollA"}
	v.SetSpellbookCatalog(panelCasterID, single)
	tapAt(v, vx, vy)
	if len(*shots) != 1 || (*shots)[0].owner != panelCasterID {
		t.Fatalf("single carrier: %v", *shots)
	}
	*shots = nil
	v.sel = selection{panelCasterID, allyID}
	v.SetSpellbookCatalog(panelCasterID, entries)
	tapAt(v, vx, vy)
	if len(*shots) != 2 || (*shots)[1].owner != allyID {
		t.Fatalf("added carrier: %v", *shots)
	}
	*shots = nil
	entries[4].ItemCast = &BookItemCast{Index: 5, Key: "scrollB", Units: []BookItemCastUnit{{Owner: allyID, Index: 5, Key: "scrollB"}}}
	v.SetSpellbookCatalog(panelCasterID, entries)
	v.quickSpells = &ShortcutSlots{{Spell: 24}}
	v.quickSpell(0, false, -1, -1)
	tapAt(v, vx, vy)
	if len(*shots) != 1 || (*shots)[0] != (bookScrollShot{allyID, panelVictimID, 5, "scrollB"}) || v.itemCast != nil {
		t.Fatalf("shortcut carrier: %v, arm %v", *shots, v.itemCast)
	}
	*shots = nil
	if !v.ArmItemCast(allyID, 5, 24, "scrollB") {
		t.Fatal("inventory item cast refused in multi-unit selection")
	}
	tapAt(v, vx, vy)
	if len(*shots) != 1 || (*shots)[0] != (bookScrollShot{allyID, panelVictimID, 5, "scrollB"}) {
		t.Fatalf("inventory item cast shots = %+v", *shots)
	}
}

// In both games a scroll for a cell goes to the cell under a unit too, and one
// for a unit is dropped on bare ground with no cast and no move; picked in the
// open book it stays armed there and the click moves (AI-1283, R2-ENGINE-7424).
func TestAScrollGoesByItsKind(t *testing.T) {
	for _, screen := range []MissionScreen{{}, {MultiUnitItemCast: true}} {
		scrollGoesByItsKind(t, screen)
	}
}

func scrollGoesByItsKind(t *testing.T, screen MissionScreen) {
	t.Helper()
	type shot struct {
		victim uint32
		x, y   int
		cell   bool
	}
	const area, target uint32 = 3, 24
	v, _ := bookScrollFighter(t)
	v.SetMissionScreen(screen)
	v.SetScrollTargets(func(spell uint32) bool { return spell == target })
	var shots []shot
	v.SetItemCastSink(func(_ uint32, _ int, _ string, victim uint32, x, y int, cell bool) {
		shots = append(shots, shot{victim, x, y, cell})
	})
	unit, ground := castCells.other, castCells.ground
	for _, tc := range []struct {
		name  string
		spell uint32
		at    [2]int
		want  []shot
	}{
		{"a cell spell over a unit", area, unit, []shot{{0, unit[0], unit[1], true}}},
		{"a cell spell on the ground", area, ground, []shot{{0, ground[0], ground[1], true}}},
		{"a unit spell over a unit", target, unit, []shot{{panelVictimID, unit[0], unit[1], false}}},
		{"a unit spell on the ground", target, ground, nil},
	} {
		shots = nil
		if !v.ArmItemCast(panelCasterID, 2, tc.spell, "scroll") {
			t.Fatalf("%s: the scroll does not arm", tc.name)
		}
		x, y := cellPoint(v, tc.at[0], tc.at[1])
		if ords, ok := tapAt(v, x, y); ok || len(ords) != 0 {
			t.Errorf("%s: the click ordered %+v", tc.name, ords)
		}
		if !slices.Equal(shots, tc.want) || v.itemCast != nil {
			t.Errorf("%s: casts %+v, in hand %v; want %+v and an empty hand", tc.name, shots, v.itemCast != nil, tc.want)
		}
	}

	shots = nil
	bx, by := bookCellCentre(t, v, 4)
	sbClick(v, bx, by)
	x, y := cellPoint(v, ground[0], ground[1])
	if ords, _ := tapAt(v, x, y); len(ords) != 1 || ords[0].kind != orderKindMove || len(shots) != 0 || v.itemCast == nil {
		t.Errorf("a unit spell of the open book on the ground: orders %+v, casts %+v, armed %v; want one move and the arm kept", ords, shots, v.itemCast != nil)
	}
}

// A box that takes a unit drops the scroll of the pack: the next click on the
// ground is a move and casts nothing.
func TestABoxDropsThePackScroll(t *testing.T) {
	v, shots := bookScrollFighter(t)
	v.toggleHudPanel(hudPanelBook)
	if !v.ArmItemCast(panelCasterID, 2, 3, "scroll") {
		t.Fatal("the scroll does not arm")
	}
	at := castCells.caster
	x0, y0, x1, y1 := cellSpan(v, at[0], at[1], at[0], at[1])
	v.command(appInput{PrimaryPressed: true, CursorX: x0, CursorY: y0})
	v.finishMarquee(x1, y1)
	if !slices.Equal(v.sel, selection{panelCasterID}) {
		t.Fatalf("the box left %v, want the reader", v.sel)
	}
	x, y := cellPoint(v, castCells.ground[0], castCells.ground[1])
	if ords, _ := tapAt(v, x, y); len(ords) != 1 || ords[0].kind != orderKindMove || len(*shots) != 0 {
		t.Errorf("the click after the box: orders %+v, casts %+v; want one move", ords, *shots)
	}
}

// A second press on the armed cell clears the arm, as on a spell cell, and a
// press on a cell no scroll fills arms nothing.
func TestABookScrollCellSecondPressClearsAndAnEmptyCellArmsNothing(t *testing.T) {
	v, shots := bookScrollFighter(t)
	x, y := bookCellCentre(t, v, 4)
	sbClick(v, x, y)
	sbClick(v, x, y)
	if v.itemCast != nil || v.bookLitSpell() != 0 {
		t.Fatalf("second press left %+v lit %d", v.itemCast, v.bookLitSpell())
	}
	x, y = bookCellCentre(t, v, 3)
	sbClick(v, x, y)
	if v.itemCast != nil || v.selectedSpell != 0 || v.spellArmed || len(*shots) != 0 {
		t.Fatalf("a covered cell armed: cast %+v spell %d armed %v shots %v", v.itemCast, v.selectedSpell, v.spellArmed, *shots)
	}
}

// The scroll cell stays unavailable to the book's own spell tests: it is not an
// available spell, autocast refuses it and a group selection arms nothing.
func TestABookScrollCellIsNoSpellOfHisOwn(t *testing.T) {
	v, _ := bookScrollFighter(t)
	var autocast []uint32
	v.SetAutocastSink(func(entity, spell uint32, _ AutocastAct) { autocast = append(autocast, spell) })
	if v.bookOffers(24) {
		t.Fatal("the scroll cell reads as an available spell")
	}
	x, y := bookCellCentre(t, v, 4)
	v.command(appInput{SecondaryPressed: true, CursorX: x, CursorY: y})
	v.command(appInput{SecondaryReleased: true, CursorX: x, CursorY: y})
	if len(autocast) != 0 {
		t.Fatalf("autocast sink got %v", autocast)
	}
	v.sel = selection{panelCasterID, panelVictimID}
	sbClick(v, x, y)
	if v.itemCast != nil {
		t.Fatalf("a group selection armed %+v", v.itemCast)
	}
}

// The original-art bar shows a scroll cell's installed picture instead of the
// cover, lit while armed; a cell with no scroll stays covered.
func TestABookScrollCellIsDrawnAndLit(t *testing.T) {
	green := color.RGBA{0, 200, 0, 255}
	hidden := color.RGBA{9, 9, 9, 255}
	art := &BottomHUDArt{Book: solidPic(480, 85, green), UnknownSpell: solidPic(36, 36, hidden)}
	bar, cols, ok := bookBarRect(image.Pt(640, 480), 24)
	if !ok {
		t.Fatal("no bar")
	}
	entries := []SpellEntry{{ID: 1, Unavailable: true}, {ID: 24, Unavailable: true, ItemCast: &BookItemCast{Key: "s"}}}
	cells := bookCellRects(bar, cols)
	at := func(img *image.RGBA, slot int) color.RGBA {
		c := cells[slot].Sub(bar.Min).Min
		return img.RGBAAt(c.X+1, c.Y+1)
	}
	plain := composeSpellBar(art, nil, entries, 0, bar, cols, 0)
	if got := at(plain, 0); got != hidden {
		t.Fatalf("no-scroll cell drew %v, want the cover", got)
	}
	shown := at(plain, 1)
	if shown == hidden {
		t.Fatal("the scroll cell is covered")
	}
	if lit := at(composeSpellBar(art, nil, entries, 24, bar, cols, 0), 1); lit == shown || lit.R <= shown.R {
		t.Fatalf("armed cell %v, unlit %v", lit, shown)
	}
}

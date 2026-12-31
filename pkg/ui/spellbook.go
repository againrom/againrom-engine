package ui

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/render/text"
)

// The mission book shares MAGIC-ICON-024's fixed row-major catalog with its
// click and hover surfaces. Installed art supplies the atlas, unknown masks
// and gold wings. Compact/custom books retain an icon-or-label fallback.
// Spell knowledge and command identities arrive from pkg/game.

// SpellEntry is one entry of a unit's book, as pkg/game hands it to the
// front end: the spell's own id and its name, verbatim, off the installed
// Spells collection. Nothing about it is a claim of decoded layout — the
// id and the name are the whole of what an entry needs to be clicked and
// read.
type SpellEntry struct {
	ID   uint32
	Name string
	// Unavailable keeps a catalog cell hoverable/bindable without authorizing
	// a cast. Zero preserves the existing custom/compact SetSpellbook seam.
	Unavailable bool
	// Dim draws the cell's spell at half brightness: a switch that is off in
	// the map editor's spell book window. It changes no cast rule.
	Dim bool
	// ItemCast on an Unavailable cell is a carried scroll of this spell: the
	// cell shows, and a press arms the scroll's item cast. Every book cast,
	// bind and autocast test still reads the cell as Unavailable.
	ItemCast *BookItemCast
	// PointTarget keeps ground spells aimed at the clicked cell even when a
	// creature covers that pixel. False preserves custom unit-target entries.
	PointTarget bool
	// BookUnitTarget marks a first-game book cell whose entry is 1 (AI-1306):
	// cast turns to move off units and a cast click emits no order without a hit.
	BookUnitTarget bool
	// BookHostileOnly marks a book cell whose L00200 and L01567 entries are
	// both 1, AI-1411: cast turns to move over a unit that is not hostile.
	BookHostileOnly bool
	// SelfOnly marks a spell cast on its own caster: the cast cursor shows
	// only over the caster. False keeps the unit-target reading.
	SelfOnly bool
	// SelfCastable marks a spell whose unit-target cast may name its own
	// caster: a double-click on its row casts it on each selected holder.
	SelfCastable bool
	// ManualOnly marks a spell no unit ever casts by itself: the autocast
	// gestures refuse it and say so.
	ManualOnly bool
	// Scrolls are the selected units' carried scrolls of the cell's spell: a
	// double-click on a self-castable row reads them in place of the book's
	// cast (R2-ENGINE-4860, R2-ENGINE-5803).
	Scrolls []BookItemCastUnit

	// Icon is this spell's own picture, or nil for one that has none (0141;
	// `MAGIC-ICON-024`). It arrives already CUT — the tier above takes it out
	// of the one strip the archive carries, because there is no per-spell file
	// to load and this package may not open an archive to find out.
	//
	// NIL IS ORDINARY AND IS NOT A FAILURE. Four of the twenty-eight shipped
	// spells sit in no slot of that strip and have no picture at all; an
	// install whose strip will not read leaves every spell without one. Both
	// draw the abbreviation this bar drew before icons existed, which is the
	// placeholder that was always the fallback and is now only the fallback.
	//
	// It is BORROWED, not copied: the composition reads it while painting and
	// keeps no reference, so a producer reusing one buffer must hand it over
	// again after changing it (ui.Dialogue.Face's own rule for the same shape).
	Icon *image.RGBA
	// Moved marks a cell whose installed book picture is another spell's: a
	// mod moved this spell there, so the bar draws Icon over that picture.
	Moved bool

	// Info is the popup's lines for this spell, already composed on the far
	// side of the seam — the same shape InventorySubject.SlotInfo already
	// crosses for an item. An entry carrying none draws no popup, which is what
	// a spell the world's table does not hold arrives as.
	Info []string

	// Autocast is true when any selected unit has this spell on autocast. It
	// alone puts the dashed border and the letter on the cell (DIV-7080,
	// R2-ENGINE-4706).
	Autocast bool
	// AutocastAlone marks an attacking spell: no other stands on autocast
	// beside it (DIV-7968).
	AutocastAlone bool
	// AutocastPlace is the spell's turn in the series of the selected units,
	// from 1; zero draws the plain letter.
	AutocastPlace int
}

// BookItemCastUnit names one selected unit's own carried scroll in a multi-unit
// scroll order (R2-ENGINE-4315).
type BookItemCastUnit struct {
	Owner uint32
	Index int
	Key   string
}

// BookItemCast is the pack cell and item identity ArmItemCast takes for a
// scroll a book cell shows. Units, when non-empty, lists every selected unit
// carrying that scroll so each reads from its own bag.
type BookItemCast struct {
	Index int
	Key   string
	Units []BookItemCastUnit
}

// covered reports a cell drawn as unavailable: no spell and no scroll.
func (e SpellEntry) covered() bool { return e.Unavailable && e.ItemCast == nil }

// The bar's own authored palette. None of it is decoded — nothing published
// draws this bar at all — so every colour here is a choice, and every one of
// them is a colour the inventory's own furniture already uses (inventory.go),
// so the three boxes along the bottom read as one set rather than as three
// separate inventions.
var (
	spellbookFill     = invFill
	spellbookBorder   = invBorder
	spellbookText     = color.RGBA{R: 0xf2, G: 0xe6, B: 0xc4, A: 0xff}
	spellbookSelected = color.RGBA{R: 0xff, G: 0xd7, B: 0x3c, A: 0xff}
)

// spellAbbrev is the label one cell carries for a spell: the first letter of
// each word of its name, up to three, and for a single-word name its first
// three letters.
//
// IT WALKS BYTES AND NOT RUNES, which is correct here and would be a defect
// almost anywhere else: a name arrives in the GAME's own byte arrangement and
// the font indexes by that byte (pkg/render/text's walk — "it reads s as a
// byte string in the game's own arrangement, never as UTF-8, never
// transcoded"), so one byte is exactly one drawn glyph and slicing by byte
// can no more split a glyph than slicing by rune could in UTF-8.
//
// FOR THE SAME REASON IT UPPERCASES ASCII ONLY. A byte above 0x7f is a letter
// in the game's own arrangement, whose case mapping is not this package's to
// know, and shifting one by an ASCII rule would draw a different glyph
// entirely. Those bytes are passed through exactly as they arrived.
func spellAbbrev(name string) string {
	up := func(b byte) byte {
		if b >= 'a' && b <= 'z' {
			return b - 'a' + 'A'
		}
		return b
	}

	var initials []byte
	word := true
	for i := 0; i < len(name) && len(initials) < 3; i++ {
		c := name[i]
		if c == ' ' || c == '\t' {
			word = true
			continue
		}
		if word {
			initials = append(initials, up(c))
			word = false
		}
	}
	if len(initials) > 1 {
		return string(initials)
	}

	// One word (or none): its own first three bytes, which says more than one
	// initial does when there is no second word to pair it with.
	var out []byte
	for i := 0; i < len(name) && len(out) < 3; i++ {
		if name[i] == ' ' || name[i] == '\t' {
			continue
		}
		out = append(out, up(name[i]))
	}
	return string(out)
}

// drawSpellLabel draws one cell's abbreviation, centred, dropping letters
// until what is left fits the cell — so a font wider than this bar expected
// loses the tail of a label rather than spilling it over the neighbouring
// cell.
//
// A nil font, a font that measures the label to nothing, and a cell too small
// for even one letter all draw NOTHING and are not failures: the bar composes
// whether or not a font has ever reached the viewer, exactly as the pack's own
// count does (drawInventoryPackCount, inventory.go).
func drawSpellLabel(dst *image.RGBA, f *text.Font, box image.Rectangle, label string, c color.RGBA) {
	if f == nil || label == "" {
		return
	}
	in := box.Inset(2)
	for s := label; s != ""; s = s[:len(s)-1] {
		w, h := f.Measure(s)
		if w <= 0 || h <= 0 {
			continue
		}
		if w > in.Dx() || h > in.Dy() {
			continue
		}
		f.Draw(dst, s, in.Min.X+(in.Dx()-w)/2, in.Min.Y+(in.Dy()-h)/2, c)
		return
	}
}

// spellbookBar is where the bar stands in WINDOW PIXELS, how many columns it
// draws, and whether one stands anywhere at all — inventoryWindowRect's own
// shape and reason, applied to a box with no fixed size: the origin is
// computed once here and read by the hit test, the swallow and the draw alike,
// so none of the three can drift from where the bar actually paints.
//
// IT ASKS ITS OWN SWITCH FIRST (0140: hudPanelBook, the S button on the control
// panel — hudtoggles.go). This was the ONE box of the four whose gate was left
// out when the switches landed, and the owner found it: the button flipped a
// flag nothing read, so the book could not be hidden. Every other box asks
// hudShown inside its own rect function (inventory.go's packBar, wornBox,
// dollBox) and this is that same statement, in the same place, for the fourth.
//
// A VIEWER HOLDING NO FONT SHOWS NOTHING (panelPresent's own font gate;
// inventoryCaptures' own "a closed window captures nothing"). A switched-on
// book with no unit selected stands empty and says so (DIV-2264):
// pkg/game clears the book on every frame with no unit selected (spell.go's
// pushSpellbook), which leaves v.spellbookHeld false.
//
// DIV-326
func (v *Viewer) spellbookBar() (image.Rectangle, int, bool) {
	if !v.hudShown(hudPanelBook) || v.font == nil {
		return image.Rectangle{}, 0, false
	}
	bar, cols, ok := bookBarRect(image.Pt(v.frameW, v.frameH), v.bookPositions)
	if !ok {
		return image.Rectangle{}, 0, false
	}
	// With no inventory bar on screen, the book owns the bottom slot itself.
	// Keeping the old stacked Y would leave a dead strip below it that was
	// neither game surface nor interface.
	if _, _, packShown := v.packBarShown(); !packShown {
		bar = bar.Add(image.Pt(0, v.frameH-bar.Max.Y))
	}
	return bar, cols, true
}

// spellbookEntryAt reports which entry, if any, stands under the window pixel
// (x, y) — inventoryPackCellAt's own shape and reason: read spellbookBar's own
// rectangle and bookCellRects' own cells and nothing else, never a fresh
// computation from the camera or the view size.
//
// A CELL PAST THE END OF THE BOOK ANSWERS NO ENTRY. The bar is drawn full
// width whatever is known, so most of it is usually empty cells, and an empty
// cell names no spell to select.
func (v *Viewer) spellbookEntryAt(x, y int) (int, bool) {
	bar, cols, ok := v.spellbookBar()
	if !ok {
		return 0, false
	}
	i, ok := spellCellAt(bar, cols, image.Pt(x, y))
	if !ok || i >= len(v.spellbook) || v.spellbook[i].ID == 0 {
		return 0, false
	}
	return i, true
}

func spellCellAt(bar image.Rectangle, cols int, p image.Point) (int, bool) {
	var cells controlLayout
	for i, r := range bookCellRects(bar, cols) {
		cells = append(cells, controlRow{id: i, rect: r})
	}
	c, ok := cells.hit(p)
	return c.id, ok
}

// spellbookCaptures reports that the bar of a held book stands under (x, y).
func (v *Viewer) spellbookCaptures(x, y int) bool {
	bar, _, ok := v.spellbookBar()
	return ok && v.spellbookHeld && image.Pt(x, y).In(bar)
}

// bookDrag is a move of the pointer over the book with a button held. The left
// one picks the known spell of a cell it enters and leaves the pick on any
// other cell; the right one then drops the pick, inside one cell too while the
// left one is held (MENU-544, R2-ENGINE-6029). The right one alone does not:
// its click is the automatic cast.
func (v *Viewer) bookDrag(in appInput) {
	left, right := in.Viewer.PrimaryDown && !v.held, in.Viewer.SecondaryDown
	idx, ok := v.spellbookEntryAt(in.CursorX, in.CursorY)
	cell := 0
	if ok {
		cell = idx + 1
	}
	at := image.Pt(in.CursorX, in.CursorY)
	entered, moved := cell != v.bookDragCell, at != v.bookDragAt
	v.bookDragCell, v.bookDragAt = cell, at
	if in.PrimaryPressed || in.SecondaryPressed {
		return
	}
	if left && ok && entered {
		if e := v.spellbook[idx]; !e.Unavailable && e.ItemCast == nil && e.ID != v.selectedSpell {
			v.clearArmedCast()
			v.selectedSpell = e.ID
			v.armBookSpell()
		}
	}
	if right && (entered || left && ok && moved) {
		v.clearArmedCast()
		v.selectedSpell = 0
	}
}

// bookLook is how a book bar looks on its ground, the installed atlas or the
// font ground. The walk over the cells is composeSpellBar's.
type bookLook struct {
	ground func(img *image.RGBA, bar image.Rectangle, cols int)
	// blank draws the cell of no spell, which hidden also gives a spell.
	blank  func(img *image.RGBA, box image.Rectangle)
	hidden func(e SpellEntry) bool
	// spell draws a spell's cell and pick the sign of the selected one.
	spell func(img *image.RGBA, box image.Rectangle, e SpellEntry, selected bool)
	pick  func(img *image.RGBA, box image.Rectangle)
	// mark writes a quick-spell slot's key on a cell.
	mark func(img *image.RGBA, box image.Rectangle, label string, selected bool)
	// auto writes the autocast mark on a cell, clear of the key; ink is nil
	// for the key's own.
	auto func(img *image.RGBA, box image.Rectangle, label string, ink *color.RGBA, selected bool)
}

// autocastLetter stands on a cell on autocast (R2-ENGINE-4706).
const autocastLetter = "A"

// autocastMark is the letter, and in a series the letter with the spell's
// turn: a bare number would read as the key of a quick spell (DIV-7968).
func autocastMark(e SpellEntry) (label string, ink *color.RGBA) {
	if e.AutocastPlace == 0 {
		return autocastLetter, nil
	}
	return autocastLetter + strconv.Itoa(e.AutocastPlace), &autocastDashColor
}

// bookLookOn is the look on art, or on the drawn ground for nil; font writes
// what stands on the cells. The installed atlas holds the spells' own
// pictures, so a covered cell and a moved one with no icon show the unknown
// spell. The drawn ground has bordered cells with the spell's icon at its own
// size, dark while covered, or a label for a spell with no icon.
func bookLookOn(art *BottomHUDArt, font *text.Font) bookLook {
	if art == nil {
		return fontBookLook(font)
	}
	return bookLook{
		ground: func(img *image.RGBA, _ image.Rectangle, cols int) { drawBookGround(img, art, cols) },
		blank: func(img *image.RGBA, box image.Rectangle) {
			drawPicture(img, art.UnknownSpell, box.Min, img.Bounds(), pictureOver)
		},
		hidden: func(e SpellEntry) bool { return e.covered() || e.Moved && e.Icon == nil },
		spell: func(img *image.RGBA, box image.Rectangle, e SpellEntry, _ bool) {
			if e.Moved {
				drawPicture(img, e.Icon, box.Min, img.Bounds(), pictureOver)
			}
		},
		pick: func(img *image.RGBA, box image.Rectangle) { tintSlot(img, box, liftTint) },
		mark: func(img *image.RGBA, box image.Rectangle, label string, selected bool) {
			drawOriginalQuickSpellMark(img, font, box, label, quickSpellMarkInk, selected)
		},
		auto: func(img *image.RGBA, box image.Rectangle, label string, ink *color.RGBA, selected bool) {
			box = image.Rect(box.Min.X+2, box.Min.Y+28, box.Max.X, box.Max.Y)
			drawOriginalQuickSpellMark(img, font, box, label, *cmp.Or(ink, &quickSpellMarkInk), selected)
		},
	}
}

func fontBookLook(font *text.Font) bookLook {
	return bookLook{
		ground: func(img *image.RGBA, bar image.Rectangle, _ int) {
			drawFrame(img, panelFrame(image.Rectangle{Max: bar.Size()}, spellbookFill, spellbookBorder))
		},
		blank:  func(img *image.RGBA, box image.Rectangle) { drawInventoryCell(img, box, nil, invCellBorder) },
		hidden: func(SpellEntry) bool { return false },
		spell: func(img *image.RGBA, box image.Rectangle, e SpellEntry, selected bool) {
			border, ink := invCellBorder, spellbookText
			if selected {
				border, ink = spellbookSelected, spellbookSelected
			} else if e.covered() {
				ink = invCellBorder
			}
			drawInventoryCell(img, box, nil, border)
			drawInventoryPicture(img, box, e.Icon)
			if e.Icon == nil {
				drawSpellLabel(img, font, box, spellAbbrev(e.Name), ink)
			} else if e.covered() {
				// Only the interior: the cell's marks stay legible.
				tintSlot(img, box.Inset(1), shadeTint(3))
			}
		},
		pick: func(img *image.RGBA, box image.Rectangle) {
			drawFrame(img, frameSpec{Kind: frameOutline, Rect: box, Border: spellbookSelected})
		},
		mark: func(img *image.RGBA, box image.Rectangle, label string, _ bool) {
			drawQuickSpellMark(img, font, box, label)
		},
		auto: func(img *image.RGBA, box image.Rectangle, label string, ink *color.RGBA, _ bool) {
			// The key takes the bottom line, so the mark takes the top one.
			w, h := font.Measure(label)
			if w <= 0 || h <= 0 {
				return
			}
			at := image.Rect(0, 0, w+2, h).Add(box.Min.Add(image.Pt(2, 1))).Intersect(box)
			drawFrame(img, panelFrame(at, spellbookFill, spellbookFill))
			font.Draw(img, label, at.Min.X+1, at.Min.Y, *cmp.Or(ink, &spellbookText))
		},
	}
}

// composeSpellBar is the one painter of the spellbook bar (mission, town,
// editor). The cells are data; art is the installed ground, nil the font one.
func composeSpellBar(art *BottomHUDArt, f *text.Font, entries []SpellEntry, selected uint32, bar image.Rectangle, cols, phase int) *image.RGBA {
	l := bookLookOn(art, f)
	img := image.NewRGBA(image.Rectangle{Max: bar.Size()})
	l.ground(img, bar, cols)
	for i, box := range bookCellRects(bar, cols) {
		box = box.Sub(bar.Min)
		if i >= len(entries) || entries[i].ID == 0 {
			l.blank(img, box)
			continue
		}
		e := entries[i]
		if l.hidden(e) {
			l.blank(img, box)
		} else {
			l.spell(img, box, e, e.ID == selected)
			if e.ID == selected {
				l.pick(img, box)
			}
			if e.Autocast {
				drawAutocastBorder(img, box, phase, autocastDashColor)
				label, ink := autocastMark(e)
				l.auto(img, box, label, ink, e.ID == selected)
			}
		}
		if e.Dim {
			tintSlot(img, box, shadeTint(2))
		}
	}
	return img
}

// spellbookPresent is the picture to draw this frame and where its top-left
// corner goes, or false for a frame that draws no bar at all — the panel's own
// shape: it decides everything and Draw decides nothing.
func (v *Viewer) spellbookPresent() (*image.RGBA, image.Point, bool) {
	bar, cols, ok := v.spellbookBar()
	if !ok {
		return nil, image.Point{}, false
	}
	var art *BottomHUDArt
	font := v.font
	if v.bottomHUDArt != nil && (v.spellbookFixed || !v.spellbookHeld) {
		art, font = v.bottomHUDArt, v.cardFont()
	}
	entries, lit := v.spellbook, v.bookLitSpell()
	if !v.spellbookHeld {
		entries, lit = nil, 0
	}
	img := composeSpellBar(art, font, entries, lit, bar, cols, int(v.anim.Count()))
	if !v.spellbookHeld {
		span := img.Bounds()
		if v.bottomHUDArt != nil {
			span.Min.X = bookAtlasX(span, cols)
			span.Max.X = span.Min.X + bookAtlasW(cols)
		}
		v.drawNoHeroText(img, span)
		return img, bar.Min, true
	}
	look, slots := bookLookOn(art, font), cmp.Or(v.quickSpells, &ShortcutSlots{})
	for i, cell := range bookCellRects(bar, cols) {
		if i >= len(entries) || entries[i].ID == 0 || entries[i].covered() && look.hidden(entries[i]) {
			continue
		}
		for slot, id := range slots {
			if id.Spell == entries[i].ID {
				look.mark(img, cell.Sub(bar.Min), v.quickSpellMark(slot), id.Spell == v.selectedSpell)
			}
		}
	}
	return img, bar.Min, true
}

// drawNoHeroText centres the install's own "no hero selected" line in span of
// an empty bottom bar. An empty line (an install without the string) draws
// nothing.
func (v *Viewer) drawNoHeroText(img *image.RGBA, span image.Rectangle) {
	f, line := v.font, v.words.NoHeroSelected
	if v.bottomHUDArt != nil {
		f = v.cardFont()
	}
	if line == "" || f == nil || span.Empty() {
		return
	}
	w, h := f.Measure(line)
	f.Draw(img, line, span.Min.X+(span.Dx()-w)/2, span.Min.Y+(span.Dy()-h)/2, spellbookText)
}

// quickSpellMark is slot's mark: its key in the player's layout, or the
// first game's function key before the map's first tick sets the marks.
func (v *Viewer) quickSpellMark(slot int) string {
	if v.quickSpellLabels == nil {
		return ShortcutKeyName(slot)
	}
	if slot < len(v.quickSpellLabels) {
		return v.quickSpellLabels[slot]
	}
	return ""
}

// fitQuickSpellMark is label drawn shorter until it is room wide: the
// modifier words become their first letters, then only the key stands after a
// plus, then the end is cut.
func fitQuickSpellMark(font *text.Font, label string, room int) string {
	if w, _ := font.Measure(label); w <= room {
		return label
	}
	label = strings.NewReplacer("Ctrl+", "C+", "Shift+", "S+", "Alt+", "A+").Replace(label)
	if w, _ := font.Measure(label); w <= room {
		return label
	}
	if i := strings.LastIndex(label, "+"); i >= 0 {
		label = label[i:]
	}
	for runes := []rune(label); len(runes) > 1; runes = runes[:len(runes)-1] {
		if w, _ := font.Measure(string(runes)); w <= room {
			return string(runes)
		}
	}
	return ""
}

func drawQuickSpellMark(dst *image.RGBA, font *text.Font, cell image.Rectangle, label string) {
	label = fitQuickSpellMark(font, label, cell.Dx()-4)
	w, h := font.Measure(label)
	if label == "" || w <= 0 || h <= 0 || w+4 > cell.Dx() || h+4 > cell.Dy() {
		return
	}
	box := image.Rect(cell.Max.X-w-3, cell.Max.Y-h-3, cell.Max.X-1, cell.Max.Y-1)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			dst.SetRGBA(x, y, spellbookFill)
		}
	}
	font.Draw(dst, label, box.Min.X+1, box.Min.Y+1, spellbookText)
}

// tintSlot runs tint over the pixels of box of img.
func tintSlot(img *image.RGBA, box image.Rectangle, tint func(color.RGBA) color.RGBA) {
	box = box.Intersect(img.Bounds())
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			img.SetRGBA(x, y, tint(img.RGBAAt(x, y)))
		}
	}
}

// shadeTint is one part in n of a pixel's brightness.
func shadeTint(n uint8) func(color.RGBA) color.RGBA {
	return func(c color.RGBA) color.RGBA { return color.RGBA{c.R / n, c.G / n, c.B / n, c.A} }
}

func liftTint(c color.RGBA) color.RGBA {
	if c.A == 0 {
		return c
	}
	return color.RGBA{liftChannel(c.R), liftChannel(c.G), liftChannel(c.B), c.A}
}

// liftChannel is the selected cell's blend (SPR256-203).
func liftChannel(v uint8) uint8 { return uint8(int(v)*12/16 + 63) }

// quickSpellMarkInk is the digit ink of the mission spell bar's quick-spell
// marks. It is its own value: the pack readout's ink changed in SHOP-108 and
// this one did not.
var quickSpellMarkInk = color.RGBA{R: 200, G: 174, B: 84, A: 0xff}

// drawOriginalQuickSpellMark draws a mark in ink, a function key as its number
// alone.
func drawOriginalQuickSpellMark(dst *image.RGBA, font *text.Font, cell image.Rectangle, label string, ink color.RGBA, selected bool) {
	if n, ok := strings.CutPrefix(label, "F"); ok && n != "" && strings.Trim(n, "0123456789") == "" {
		label = n
	}
	if font == nil || label == "" {
		return
	}
	pad := 0
	if selected {
		pad = 2
	}
	label = fitQuickSpellMark(font, label, cell.Dx()-pad-1)
	font.Draw(dst, label, cell.Min.X+pad+1, cell.Min.Y+pad+1, DamageNumeralShadowColor)
	font.Draw(dst, label, cell.Min.X+pad, cell.Min.Y+pad, ink)
}

// SetSpellbook hands the viewer the SELECTED unit's own book, replacing
// whatever it held before — pkg/game's own per-tick push, SetEntities' own
// frequency, and SetInventorySubject's own shape one door over: a Viewer
// method reached directly, not a ninth seam through MapOpener (plan T6's own
// "one new read-only seam").
//
// OWNER IS WHICH ENTITY THIS BOOK BELONGS TO. Entity id 0 is a real unit, so
// "no owner" is ClearSpellbook and never a zero owner. It is the WHOLE of
// "changing the selected unit clears it": a call naming a DIFFERENT owner than
// the one last recorded, or the first call after ClearSpellbook, clears
// whatever spell was selected, and a call repeating the same owner — the
// ordinary case, once a frame, for as long as the same unit stays selected —
// leaves the selection exactly where the player put it.
func (v *Viewer) SetSpellbook(owner uint32, entries []SpellEntry) {
	if !v.spellbookHeld || owner != v.spellbookOwner {
		v.selectedSpell, v.castOnce = 0, false
		if v.scrollOutlasts() {
			v.clearSpellCast()
		} else {
			v.clearArmedCast()
		}
	}
	v.spellbookHeld = true
	v.spellbookOwner, v.spellbook = owner, entries
	v.spellbookFixed = false
	if v.scrollDropped(false) {
		v.clearScrollCast()
	}
}

// ClearSpellbook is the frame with no unit selected: no bar stands and the
// selected spell is dropped.
func (v *Viewer) ClearSpellbook() {
	if v.spellbookHeld {
		v.selectedSpell, v.castOnce = 0, false
		v.clearArmedCast()
	}
	v.spellbookHeld, v.spellbookOwner, v.spellbook = false, 0, nil
	v.spellbookFixed = false
}

// SpellbookOwner is the unit whose book the bar holds; false is the
// no-hero-selected state ClearSpellbook leaves.
func (v *Viewer) SpellbookOwner() (uint32, bool) { return v.spellbookOwner, v.spellbookHeld }

// SetSpellbookCatalog keeps every book position visible in the two-row bar.
// The ordinary setter remains a table-order/custom-book seam.
func (v *Viewer) SetSpellbookCatalog(owner uint32, entries []SpellEntry) {
	v.SetSpellbook(owner, entries)
	v.spellbookFixed = true
}

// SetBookPositions is the number of positions of the map's book, its
// game's or a mod's: the bar draws two rows of half as many columns, never
// fewer than the installed 12, with or without a hero selected.
func (v *Viewer) SetBookPositions(n int) {
	v.bookPositions = n
}

// SelectedUnits is the accepted display population in selection order. It is
// rebuilt, not retained by the session; callers receive a detached ID slice.
func (v *Viewer) SelectedUnits() []uint32 {
	present := presentSelected(v.sel, v.entities)
	ids := make([]uint32, len(present))
	for i, e := range present {
		ids[i] = e.ID
	}
	return ids
}

func (v *Viewer) bookTargetsPoint(id uint32) bool {
	for _, entry := range v.spellbook {
		if entry.ID == id {
			return entry.PointTarget
		}
	}
	return false
}

func (v *Viewer) bookTargetsUnit(id uint32) bool {
	for _, entry := range v.spellbook {
		if entry.ID == id {
			return entry.BookUnitTarget
		}
	}
	return false
}

func (v *Viewer) bookTargetsHostileOnly(id uint32) bool {
	for _, entry := range v.spellbook {
		if entry.ID == id {
			return entry.BookHostileOnly
		}
	}
	return false
}

// SelectedUnit names the first present unit in the client walk.
func (v *Viewer) SelectedUnit() (uint32, bool) {
	present := presentSelected(v.sel, v.entities)
	if len(present) == 0 {
		return 0, false
	}
	return v.unitWalk.primary(present).ID, true
}

// MapAutocast is the seam the autocast toggle leaves this package through:
// the entity whose setting is being changed, the spell, and what becomes of
// it: the only one, with 0 for "clear them all", the same "no spell" every id
// on this seam already reads as, or one that joins the others or leaves them.
//
// IT IS SET ON THE VIEWER DIRECTLY rather than threaded through MapLoader's
// tuple, on SetSpellbook's own precedent immediately below ("a Viewer method
// reached directly, not a ninth seam"). The reason is the same one: this is not
// a gesture on the map and it produces no order — decide (command.go) never
// sees it, and no press reaches it — so the tuple every map order travels
// through would carry a value it never means on every other seam in it.
//
// A uint32 PAIR AND THE ACT ARE THE WHOLE PAYLOAD, MapStance's own reason: this package may
// import the render tier and no other, so it must not be able to name a
// simulation type. Both ids were minted on the far side and arrived in a
// MapEntity and a SpellEntry, so this package still cannot CONSTRUCT one.
type MapAutocast func(entity, spell uint32, act AutocastAct)

// AutocastList is what a unit autocasts, in its order: spell numbers from the
// first element on, then zeros.
type AutocastList [32]uint8

func (l AutocastList) has(spell uint32) bool {
	return spell != 0 && slices.ContainsFunc(l[:], func(id uint8) bool { return uint32(id) == spell })
}

// only reports spell alone on the list, and with zero an empty one.
func (l AutocastList) only(spell uint32) bool { return uint32(l[0]) == spell && l[1] == 0 }

// AutocastAct is what a gesture does with the spell on a unit's autocast.
type AutocastAct uint8

const (
	AutocastOnly AutocastAct = iota
	AutocastJoin
	AutocastLeave
)

// SetAutocastSink hands the viewer the seam above, replacing whatever it held.
// A viewer never given one toggles nothing, which is every viewer cmd/mapview
// can build — the standalone viewer gains no autocast, by the same mechanism
// armAttack's own unexported-ness gives it no attack mode.
func (v *Viewer) SetAutocastSink(fn MapAutocast) { v.autocastSink = fn }

// toggleAutocast is the one assignment over the whole selection, by Ctrl+A
// for the spell selected in the book and by a right click for the cell's own
// (DIV-2949, DIV-7080). The casters are the selected living units the local
// player owns that know spell. When any caster autocasts anything but this
// spell alone, each is set to it; otherwise each is cleared. With no spell it
// only clears, and only when every unit that can cast is autocasting something.
// It sends the new setting for each caster in selection order. As a series it
// adds the spell to the casters without it, or takes it from all when all have
// it (DIV-7968).
func (v *Viewer) toggleAutocast(spell uint32, series bool) {
	if v.autocastSink == nil {
		return
	}
	var owned []MapEntity
	for _, e := range presentSelected(v.sel, v.entities) {
		if e.Life != LifeDead && (v.localOwner == 0 || e.Owner == v.localOwner) {
			owned = append(owned, e)
		}
	}
	if spell != 0 && !v.bookOffers(spell) {
		return
	}
	var casters []MapEntity
	if spell != 0 {
		casters = bookCasters(owned, spell)
	} else {
		for _, e := range owned {
			if e.CastCapable || !e.SpellStateKnown && e.MaxMana > 0 {
				casters = append(casters, e)
			}
		}
	}
	wants := func(e MapEntity) bool {
		switch {
		case series:
			return !e.AutoSpells.has(spell)
		case spell == 0:
			return e.AutoSpells.only(0)
		}
		return !e.AutoSpells.only(spell)
	}
	turnOn := slices.ContainsFunc(casters, wants)
	if turnOn && spell == 0 {
		v.refuseAutocast(v.words.Engine.Text("autocast.choose"))
		return
	}
	if turnOn && v.bookManualOnly(spell) {
		v.RefuseManualAutocast()
		return
	}
	next, act := spell, AutocastOnly
	switch {
	case series && turnOn:
		casters, act = slices.DeleteFunc(casters, func(e MapEntity) bool { return !wants(e) }), AutocastJoin
	case series:
		act = AutocastLeave
	case !turnOn:
		next = 0
	}
	for _, e := range casters {
		v.autocastSink(e.ID, next, act)
	}
}

// RefuseManualAutocast says that no unit casts the spell by itself.
func (v *Viewer) RefuseManualAutocast() { v.refuseAutocast(v.words.Engine.Text("autocast.manual")) }

// refuseAutocast says on the message line why nothing is set, once while the
// line stands.
func (v *Viewer) refuseAutocast(why string) {
	if v.engineText != nil {
		why = v.engineText(why)
	}
	v.PostMessageUnlessNewest(why, MessageWhite, 2*settingNoticeLife)
}

// bookManualOnly reports a book cell whose spell no unit casts by itself.
func (v *Viewer) bookManualOnly(spell uint32) bool {
	return slices.ContainsFunc(v.spellbook, func(e SpellEntry) bool { return e.ID == spell && e.ManualOnly })
}

// bookHolds reports whether the book has a cell for spell, and whether that
// cell is available. A spell the mods turn off has no cell. It is the one
// test of what the player may select, arm and autocast. A viewer with no book
// at all holds every spell, as its seam always did.
func (v *Viewer) bookHolds(spell uint32) (held, offered bool) {
	if len(v.spellbook) == 0 {
		return true, false
	}
	for _, e := range v.spellbook {
		if e.ID == spell {
			return true, !e.Unavailable
		}
	}
	return false, false
}

// bookOffers reports whether the book holds spell as an available entry.
func (v *Viewer) bookOffers(spell uint32) bool {
	_, offered := v.bookHolds(spell)
	return offered
}

// toggleAutocastAt is the spell-cell gesture's simulation boundary. The cell
// supplies the spell directly, and with Ctrl a support spell joins or leaves
// the series: the right click does not also select a
// one-shot manual cast, and it never mutates the displayed book before
// the next simulation push.
func (v *Viewer) toggleAutocastAt(index int, ctrl bool) {
	if index < 0 || index >= len(v.spellbook) || v.spellbook[index].ID == 0 {
		return
	}
	v.toggleAutocast(v.spellbook[index].ID, ctrl && !v.spellbook[index].AutocastAlone)
}

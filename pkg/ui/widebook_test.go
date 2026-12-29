package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"
)

// wideBookArt is a book atlas whose 24 installed cells each hold their own
// colour, a gold ground between them, and a grey cover for unknown cells.
func wideBookArt() *BottomHUDArt {
	gold := color.RGBA{180, 120, 30, 255}
	art := &BottomHUDArt{Book: solidPic(bookBarW, bookBarH, gold), UnknownSpell: solidPic(36, 36, color.RGBA{9, 9, 9, 255})}
	for i := range 2 {
		art.BookLeft[i], art.BookRight[i] = solidPic(64, bookBarH, gold), solidPic(64, bookBarH, gold)
	}
	for i, r := range bookCellRects(image.Rect(0, 0, bookBarW, bookBarH), bookColumns) {
		drawPicture(art.Book, solidPic(36, 36, wideBookCellColour(i)), r.Min, art.Book.Bounds(), pictureOver)
	}
	for x := range bookBarW {
		art.Book.SetRGBA(x, 2, color.RGBA{byte(x), byte(x >> 8), 7, 255})
	}
	return art
}

func wideBookCellColour(i int) color.RGBA { return color.RGBA{byte(i + 50), 70, 90, 255} }

// A 28-position book draws 14 columns in two rows: each of the 24
// installed cells stands at its own position, positions 25 to 27 show the
// unknown cover, position 28 the moved spell's icon, and the atlas closes
// with the installed tail.
func TestA28CellBookDrawsFourteenColumnsWithEachInstalledCellInItsPosition(t *testing.T) {
	art := wideBookArt()
	red := color.RGBA{200, 0, 0, 255}
	entries := make([]SpellEntry, 28)
	for i := range entries {
		entries[i] = SpellEntry{ID: uint32(i + 1), Name: "spell"}
	}
	entries[27].Moved, entries[27].Icon = true, solidPic(36, 36, red)
	entries[5].ID = 0
	bar, cols, ok := bookBarRect(image.Pt(1024, 768), len(entries))
	if !ok || cols != 14 || bar != image.Rect(0, 593, 864, 678) {
		t.Fatalf("bar %v columns %d shown %v", bar, cols, ok)
	}
	cells := bookCellRects(bar, cols)
	if len(cells) != 28 || cells[0].Min.X != (864-556)/2+6 || cells[27] != image.Rect(160+13*38, 599+38, 160+13*38+36, 599+38+36) {
		t.Fatalf("%d cells, first %v, last %v", len(cells), cells[0], cells[len(cells)-1])
	}
	pic := composeSpellBar(art, nil, entries, 0, bar, cols, 0)
	for i, r := range cells {
		got := pic.RGBAAt(r.Min.X-bar.Min.X+3, r.Min.Y-bar.Min.Y+3)
		want := wideBookCellColour(i)
		switch {
		case i == 27:
			want = red
		case i >= 24 || i == 5:
			want = art.UnknownSpell.RGBAAt(0, 0)
		}
		if got != want {
			t.Fatalf("position %d drew %v, want %v", i+1, got, want)
		}
	}
	// The top edge: the first 82 pixels and the last 94 are the installed
	// ones, the 380 between repeat the installed 82..120.
	x0 := (864 - 556) / 2
	for dx := range 556 {
		src := dx
		switch {
		case dx >= 556-94:
			src = dx - 76
		case dx >= 82:
			src = 82 + (dx-82)%38
		}
		if got, want := pic.RGBAAt(x0+dx, 2), art.Book.RGBAAt(src, 2); got != want {
			t.Fatalf("atlas top edge at %d is %v, want installed x %d's %v", dx, got, src, want)
		}
	}
}

// The editor's book of 28 cells is the game's painter's 14 columns: each
// cell a box over its painted cell, the + beside the 14th column.
func TestTheEditorBookOf28CellsIsTheGamesFourteenColumns(t *testing.T) {
	e, _ := newModesEditor(t, "workspace")
	art := wideBookArt()
	book := &InspectionBook{Art: art, Grow: "at most 28"}
	for i := range 28 {
		book.Cells = append(book.Cells, SpellEntry{ID: uint32(i + 1), Name: "spell"})
	}
	c, _ := e.modBook(book, 600)
	bar := image.Rect(0, 0, c.Picture.Rect.Dx(), c.Picture.Rect.Dy())
	if want := composeSpellBar(art, nil, book.Cells, 0, bar, 14, 0); !bytes.Equal(c.Picture.Pix, want.Pix) {
		t.Fatal("the editor's book is not the game's 14-column painting")
	}
	cells := bookCellRects(bar, 14)
	if len(c.Boxes) != 30 {
		t.Fatalf("%d boxes, want 28 cells and two +", len(c.Boxes))
	}
	for i, box := range c.Boxes[:28] {
		if box.Area != cells[i].Add(image.Pt(1, 1)) {
			t.Fatalf("cell %d box %v, painted %v", i+1, box.Area, cells[i])
		}
	}
	if plus := c.Boxes[29].Area; plus.Min.X != cells[13].Max.X+1+bookGrowGap || !c.Boxes[29].Inert {
		t.Fatalf("the right + stands at %v", plus)
	}
}

// The bar never exceeds its band: half the positions as columns, never
// fewer than 12, at most the columns the band holds. A 28-position book
// keeps its 14 columns in every frame from 800 pixels wide; the game's
// frame is never narrower than 1024.
func TestTheBookBarTakesHalfItsPositionsAsColumnsWithinItsBand(t *testing.T) {
	for _, c := range []struct {
		area            image.Point
		positions, want int
	}{
		{image.Pt(1024, 768), 0, 12},
		{image.Pt(1024, 768), 24, 12},
		{image.Pt(1024, 768), 25, 13},
		{image.Pt(1024, 768), 28, 14},
		{image.Pt(1920, 1080), 28, 14},
		{image.Pt(800, 600), 28, 14},
		{image.Pt(1024, 768), 48, 22},
		{image.Pt(1024, 768), 60, 22},
		{image.Pt(640, 480), 28, 12},
	} {
		bar, cols, ok := bookBarRect(c.area, c.positions)
		if !ok || cols != c.want || bookAtlasW(cols) > bar.Dx() {
			t.Errorf("%v with %d positions: %d columns in %v, want %d", c.area, c.positions, cols, bar, c.want)
		}
	}
}

// Position 28 of the mission bar is hovered with its tip, pressed to make
// its spell current, and bound to a quick key whose mark it draws.
func TestTheLastCellOfA28CellBookTakesTipPressAndQuickKey(t *testing.T) {
	a := spellbookTestApp(t)
	a.Layout(1024, 768)
	v := a.flow.viewer
	v.localOwner = 1
	v.SetEntities([]MapEntity{{ID: sbUnitID, Owner: 1, Life: LifeAlive, MaxMana: 100}})
	v.sel = selection{sbUnitID}
	entries := make([]SpellEntry, 28)
	entries[0] = SpellEntry{ID: 1, Name: "First", Info: []string{"First"}}
	entries[27] = SpellEntry{ID: 28, Name: "Last", Info: []string{"Last"}}
	v.SetBookPositions(len(entries))
	v.SetSpellbookCatalog(sbUnitID, entries)
	slots := new(ShortcutSlots)
	v.SetQuickSpells(slots)
	if _, cols, ok := v.spellbookBar(); !ok || cols != 14 {
		t.Fatalf("the bar has %d columns", cols)
	}
	x, y := sbEntryPoint(t, v, v.spellbook, 27)
	if i, ok := v.spellbookEntryAt(x, y); !ok || i != 27 {
		t.Fatalf("position 28 answers entry %d %v", i, ok)
	}
	v.hasCursor, v.cursorX, v.cursorY = true, x, y
	if got := v.tooltipTarget(); got.id != "spell/28" {
		t.Fatalf("the tip over position 28 is %q", got.id)
	}
	base, _, _ := v.spellbookPresent()
	a.step(appInput{BindSpell: [9]bool{true}, Viewer: Input{Ctrl: true}, CursorX: x, CursorY: y}, time.Unix(10, 0))
	if slots[0].Spell != 28 {
		t.Fatalf("ctrl and the first quick key bound %v", *slots)
	}
	marked, _, _ := v.spellbookPresent()
	bar, cols, _ := v.spellbookBar()
	last := bookCellRects(bar, cols)[27].Sub(bar.Min)
	for py := 0; py < base.Bounds().Dy(); py++ {
		for px := 0; px < base.Bounds().Dx(); px++ {
			if !image.Pt(px, py).In(last) && base.RGBAAt(px, py) != marked.RGBAAt(px, py) {
				t.Fatalf("the quick-key mark changed pixel %d,%d outside position 28", px, py)
			}
		}
	}
	if bytes.Equal(base.Pix, marked.Pix) {
		t.Fatal("position 28 draws no quick-key mark")
	}
	sbClick(v, x, y)
	if v.selectedSpell != 28 {
		t.Fatalf("the press on position 28 made spell %d current", v.selectedSpell)
	}
}

// townBookShop is an open town book of n positions on page, in the first
// game's shop or the second game's, whose book stands 2 pixels lower.
func townBookShop(n, page int, second bool) ShopScreenView {
	spells := make([]SpellEntry, n)
	for i := range spells {
		name := fmt.Sprintf("spell %d", i+1)
		spells[i] = SpellEntry{ID: uint32(i + 1), Name: name, Info: []string{name, "cost 4"}}
		if i >= 24 {
			spells[i].Moved, spells[i].Icon = true, solidPic(36, 36, color.RGBA{200, byte(i), 0, 255})
		}
	}
	v := ShopScreenView{TownBook: TownBook{Book: true, Spells: spells, SpellCatalog: true, BookPage: page}, Art: &ShopScreenArt{Book: wideBookArt()}}
	if second {
		l := FirstShopLayout()
		l.BookOffset = image.Pt(0, 2)
		v.Layout = &l
	}
	return v
}

// The town book of a 28-position mod book has two pages of the installed
// two rows of 12: page 1 is positions 1 to 24 in their installed cells,
// page 2 shows positions 25 to 28 in its first four cells, each with its
// picture, its tip and its index, and the unknown cover after them. A press
// anywhere on the book answers the book, which turns the page.
func TestTheTownBookOf28PositionsShowsPositions25To28OnItsSecondPage(t *testing.T) {
	if got := [4]int{TownBookPages(0), TownBookPages(24), TownBookPages(25), TownBookPages(28)}; got != [4]int{1, 1, 2, 2} {
		t.Fatalf("pages of 0, 24, 25 and 28 positions = %v", got)
	}
	for _, second := range []bool{false, true} {
		for page := range 2 {
			v := townBookShop(28, page, second)
			dst := image.NewRGBA(image.Rect(0, 0, shopScreenW, shopScreenH))
			v.bookView().draw(dst)
			cells := bookCellRects(shopTableRegion.Add(v.layout().BookOffset), bookColumns)
			if len(cells) != 24 || cells[23].Max.X > shopFigureRect.Min.X {
				t.Fatalf("second %v: %d cells, the last %v reaches the figure", second, len(cells), cells[len(cells)-1])
			}
			for i, r := range cells {
				at := r.Min.Add(image.Pt(4, 4))
				pos := page*24 + i
				want := wideBookCellColour(i)
				if page == 1 {
					want = v.Art.Book.UnknownSpell.RGBAAt(0, 0)
					if pos < 28 {
						want = v.Spells[pos].Icon.RGBAAt(0, 0)
					}
				}
				if got := dst.RGBAAt(at.X, at.Y); got != want {
					t.Fatalf("second %v page %d cell %d drew %v, want %v", second, page+1, i, got, want)
				}
				c, ok := shopScreenControlAt(v, at)
				lines, tip := ShopHoverLines(v, at)
				switch {
				case !ok || c.Kind != ShopControlSpell:
					t.Fatalf("second %v page %d cell %d answers %+v %v, want the book", second, page+1, i, c, ok)
				case pos < 28 && (c.Index != pos || !tip || lines[0] != v.Spells[pos].Name):
					t.Fatalf("second %v page %d cell %d = index %d tip %v %v, want position %d", second, page+1, i, c.Index, lines, tip, pos+1)
				case pos >= 28 && (c.Index != -1 || tip):
					t.Fatalf("second %v page 2 cell %d = index %d tip %v, want no position", second, i, c.Index, lines)
				}
			}
		}
	}
}

// The game's own 24-position town book draws exactly what the book drew
// before pages, on any page asked of it, in both games' shops.
func TestTheTownBookOf24PositionsIsUnchanged(t *testing.T) {
	for _, second := range []bool{false, true} {
		v := townBookShop(24, 0, second)
		want := image.NewRGBA(image.Rect(0, 0, shopScreenW, shopScreenH))
		at := shopTableRegion.Min.Add(v.layout().BookOffset)
		drawPicture(want, composeSpellBar(v.Art.Book, nil, v.Spells, 0, image.Rect(0, 0, 480, 85), bookColumns, 0), at, want.Bounds(), pictureOver)
		for _, page := range []int{0, 1} {
			v.BookPage = page
			got := image.NewRGBA(want.Rect)
			v.bookView().draw(got)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("second %v page %d: the 24-position town book changed", second, page)
			}
			cell := bookCellRects(shopTableRegion.Add(v.layout().BookOffset), bookColumns)[23]
			if c, _ := shopScreenControlAt(v, cell.Min); c.Index != 23 {
				t.Fatalf("second %v page %d: position 24 answers index %d", second, page, c.Index)
			}
		}
	}
}

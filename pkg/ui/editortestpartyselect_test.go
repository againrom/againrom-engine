package ui

import (
	"image"
	"testing"
)

// The gear select of each card is drawn inside its own cell: opening it puts
// the closed box on the cell's rectangle, whatever the card or the window
// size, and the list under it opens at the cell's left edge.
func TestPartyGearSelectLiesInsideItsCell(t *testing.T) {
	cards := partyCards()
	for i := range cards {
		cards[i].Offered[0] = true
		cards[i].Picks[0] = 1<<1 | 1<<3 | 1<<5
	}
	p := &partyEdits{mapPanelEdits: mapPanelEdits{facts: playable()}, cards: cards, rows: []TestPlayRow{gearRow()}}
	for _, lang := range []string{"en", "ru"} {
		e := partyEditor(t, p, lang)
		e.Layout(1920, 1080)
		if err := e.Key("testplay"); err != nil {
			t.Fatal(err)
		}
		for card := range cards {
			cell, ok := e.controlPromptGridCellRect(1, card)
			if !ok {
				t.Fatalf("%s: card %d gear cell takes no press", lang, card)
			}
			partyClick(t, e, 1, card)
			d, ok := e.promptDropdown()
			if !ok || !d.Open {
				t.Fatalf("%s: card %d select did not open", lang, card)
			}
			if d.Rect != cell || !d.Rect.In(cell) {
				t.Errorf("%s: card %d select %v is not its cell %v", lang, card, d.Rect, cell)
			}
			if f := d.listFrame(e.bodyFont()); f.Min.X < cell.Min.X-dropdownRim || f.Min.X > cell.Min.X+dropdownRim {
				t.Errorf("%s: card %d list %v does not start at its cell %v", lang, card, f, cell)
			}
			if !d.Button {
				t.Errorf("%s: card %d select is not drawn as its cell's button", lang, card)
			}
			shut := d
			shut.Open, shut.Text = false, "Monastery Monastery Monastery"
			pic := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
			drawDropdown(pic, e.bodyFont(), nil, shut, nil, image.Point{}, false)
			for y := range 1080 {
				for x := range 1920 {
					if pic.RGBAAt(x, y).A != 0 && !image.Pt(x, y).In(cell) {
						t.Fatalf("%s: card %d select draws at %d,%d outside its cell %v", lang, card, x, y, cell)
					}
				}
			}
			if e.prompt.party.gear == nil {
				t.Fatalf("%s: card %d select not held", lang, card)
			}
			e.prompt.party.gear = nil
		}
	}
	_ = image.Point{}
}

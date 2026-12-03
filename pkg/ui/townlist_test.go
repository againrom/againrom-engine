package ui

import (
	"bytes"
	"image/color"
	"slices"
	"testing"

	"againrom/pkg/formats/textinput"
	"againrom/pkg/render/text"
)

func TestTownListColdFrameUsesOrdinaryRowsAndDisabledGates(t *testing.T) {
	a := newTestApp(t, appRows(1), nil)
	town := &fakeTown{}
	a.SetTown(town)
	if !a.flow.showTown("") {
		t.Fatal("row-list town unavailable")
	}
	pix, note, err := a.HeadlessPicture(HeadlessRequest{Part: HeadlessPartFrame})
	if err != nil || note.Note != "" {
		t.Fatal("ordinary row-list frame", err, note.Note)
	}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{
		{300, 47, color.RGBA{67, 78, 96, 255}},
		{300, 63, color.RGBA{34, 39, 48, 255}},
		{300, 79, color.RGBA{13, 13, 20, 255}},
	} {
		if got := pix.RGBAAt(c.x, c.y); got != c.want {
			t.Fatalf("row button at %d,%d=%v want%v", c.x, c.y, got, c.want)
		}
	}
	if err := a.HeadlessActivate("a shut door"); err == nil || len(town.chosen) != 0 {
		t.Fatal("disabled row activated", err, town.chosen)
	}
	if err := a.HeadlessActivate("another door"); err != nil {
		t.Fatal(err)
	}
	after, _, err := a.HeadlessPicture(HeadlessRequest{Part: HeadlessPartFrame})
	if err != nil || bytes.Equal(pix.Pix, after.Pix) || town.Header() != "inside" {
		t.Fatal("ordinary row selection did not change room/frame", err)
	}
	cold := newTestApp(t, appRows(1), nil)
	cold.SetTown(&fakeTown{inside: true})
	if !cold.flow.showTown("") {
		t.Fatal("cold room unavailable")
	}
	again, _, err := cold.HeadlessPicture(HeadlessRequest{Part: HeadlessPartFrame})
	if err != nil || !bytes.Equal(after.Pix, again.Pix) {
		t.Fatal("cold room composed different header/rows", err)
	}
}

func TestTownListDrawsRussianRowsWithTheRoomFont(t *testing.T) {
	font := panelFont()
	font.Selector = text.SelectorConverting
	a := &App{flow: newFlow(NewPicker(nil), nil)}
	a.SetWords(Words{}, font, func(r rune) (byte, bool) { return textinput.EncodeRune(r, font.Selector) })
	a.flow.town = &fakeTown{}
	a.flow.townList = NewPicker([]PickerRow{{Text: "Груз (4,7)"}, {Text: "Награда (250)"}, {Text: "\x91\xaf\xa0\xe2\xec"}})
	calls := text.Record(func() {
		if _, err := a.composeTownRoom(); err != nil {
			t.Fatal(err)
		}
	})
	for row, word := range []string{"\x83\xe0\xe3\xa7", "\x8d\xa0\xa3\xe0\xa0\xa4\xa0", "\x91\xaf\xa0\xe2\xec"} {
		var got, want []*text.Glyph
		for i := range len(word) {
			want = append(want, font.GlyphFor(word[i]))
		}
		for _, call := range calls {
			if call.Y == pickerTop+row*pickerLine && slices.Contains(want, call.Glyph) {
				got = append(got, call.Glyph)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("row %d emitted %d matching glyphs, want %d in order", row, len(got), len(want))
		}
	}
}

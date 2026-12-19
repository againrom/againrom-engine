package ui

import (
	"image"
	"testing"

	"againrom/pkg/render/text"
)

// A popup row keeps its Russian label, slot caption and slot action as UTF-8; the
// editor face converts them once as they are drawn, so the glyphs drawn are the
// encoder's bytes for each string.
func TestPopupRowRussianTextIsDrawnAsTheEncoderBytes(t *testing.T) {
	font := wordsFont("ru")
	e := NewMapEditor(font, nil, nil)
	e.SetBodyFont(font)
	encode := mockupHostEncoder(font)
	e.SetHostTextEncoder(encode)
	label, caption, action := "Снаряжение", "Меч героя", "Взять"
	s := popupSpec{Title: "Окно", Width: 600, At: image.Pt(10, 10), Rows: []popupRow{{
		Kind: popupText, Label: label, Lines: slotCardLines,
		Slots: []InspectionSlot{{Caption: caption, Action: action, Empty: "Пусто"}},
	}}}
	face := e.bodyFont()
	l := layoutPopup(s, e.font, face)
	pic := image.NewRGBA(image.Rect(0, 0, 800, 600))
	calls := text.Record(func() { drawPopup(pic, e.font, face, nil, s, l, editorPopupInk, image.Point{}, false) })
	for _, word := range []string{label, caption, action} {
		bytes := encode(word)
		if bytes == word {
			t.Fatalf("the encoder left %q as it was", word)
		}
		found := false
		for i := 0; i+len(bytes) <= len(calls) && !found; i++ {
			found = true
			for k := range len(bytes) {
				if calls[i+k].Glyph != face.GlyphFor(bytes[k]) {
					found = false
					break
				}
			}
		}
		if !found {
			t.Errorf("%q is not drawn as the glyphs of its encoded bytes %q", word, bytes)
		}
	}
}

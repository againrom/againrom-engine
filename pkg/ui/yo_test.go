package ui

import (
	"testing"

	"againrom/pkg/render/text"
)

// A font that remaps holds no yo: a text of ours draws ye for it.
func TestYoDrawsAsYe(t *testing.T) {
	var seen []rune
	f := &flow{menuFont: &text.Font{Selector: text.SelectorConverting},
		encodeMenuKey: func(r rune) (byte, bool) { seen = append(seen, r); return 'x', true }}
	for selector, want := range map[int]string{text.SelectorConverting: "еЕ", 0: "ёЁ"} {
		f.menuFont.Selector, seen = selector, nil
		if f.menuDisplayText("ёЁ"); string(seen) != want {
			t.Errorf("selector %d: encoded %q, want %q", selector, string(seen), want)
		}
	}
}

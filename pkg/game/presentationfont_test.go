package game

import (
	"testing"

	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

type documentOnlyArt struct {
	townArt
	font *text.Font
}

func (a documentOnlyArt) documentFont() *text.Font { return a.font }

func TestPresentationFontRowsPerWidget(t *testing.T) {
	card, tip, name, install := &text.Font{}, &text.Font{}, &text.Font{}, &text.Font{}
	full := &ChargenAssets{Presentation: &ui.ChargenPresentation{Font: card, TipFont: tip, NameFont: name}}
	bare := &ChargenAssets{Presentation: &ui.ChargenPresentation{}}
	for _, c := range []struct {
		label      string
		assets     *ChargenAssets
		card, tip  *text.Font
		hover      *text.Font
		name, main *text.Font
	}{
		{"every generator font", full, card, tip, card, name, install},
		{"generator without fonts", bare, install, install, nil, nil, install},
		{"no generator", nil, install, install, nil, nil, install},
	} {
		in := &InstallResources{ChargenAssets: c.assets, Font: resolved(install, nil)}
		if got := in.missionCardFont(); got != c.card {
			t.Errorf("%s: card font %p, want %p", c.label, got, c.card)
		}
		if got := in.tipFont(); got != c.tip {
			t.Errorf("%s: tip font %p, want %p", c.label, got, c.tip)
		}
		if got := in.presentationFont(fontCard, false); got != c.hover {
			t.Errorf("%s: bare card font %p, want %p", c.label, got, c.hover)
		}
		if got := in.presentationFont(fontName, false); got != c.name {
			t.Errorf("%s: name font %p, want %p", c.label, got, c.name)
		}
		doc := &text.Font{}
		screen := &townScreen{art: documentOnlyArt{font: doc}}
		screen.in = in
		for word, want := range map[string]*text.Font{"document": doc, "install": c.main, "": c.main, "other": c.main} {
			if got := screen.worldMapFont(word); got != want {
				t.Errorf("%s: world map font %q is %p, want %p", c.label, word, got, want)
			}
		}
	}
}

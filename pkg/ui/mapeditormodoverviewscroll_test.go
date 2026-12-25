package ui

import (
	"image"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// pageTipBox finds a page part's box, with the tip a (?) mark carries as its
// title between the part's name and its box.
var pageTipBox = regexp.MustCompile(`data-part="([a-z-]+)"(?: data-row="\d+")?(?: title="[^"]*")? data-box="(-?\d+) (-?\d+) (\d+) (\d+)"`)

// modPageSizes are the window sizes the focused layout properties run at.
var modPageSizes = []image.Point{{640, 480}, {800, 600}, {1920, 1080}}

// modPageProperties checks a mod page at each paged top: every row, label,
// control, button and (?) mark lies inside the screen; at 1920x1080 every
// label is whole; hit answers each label, control, (?) mark, row button,
// tab, close and window button at its rectangle with its index; the HTML
// page places every part at the layout's rectangle.
func modPageProperties(t *testing.T, e *MapEditor, screen image.Rectangle, tag string) {
	t.Helper()
	for top := 0; top < 14; top++ {
		e.objectTop = top
		s, _, ok := e.modSpec()
		if !ok {
			t.Fatalf("%s top %d: no window spec", tag, top)
		}
		l := layoutPopup(s, e.font, e.bodyFont())
		if !l.Rect.In(screen) {
			t.Errorf("%s top %d: window %v lies outside %v", tag, top, l.Rect, screen)
		}
		for _, r := range l.Rows {
			for _, rect := range []image.Rectangle{r.Rect, r.Label, r.Control, r.Control2, r.Button, r.Help} {
				if !rect.Empty() && !rect.In(screen) {
					t.Errorf("%s top %d: row %d element %v lies outside %v", tag, top, r.Index, rect, screen)
				}
			}
			for _, b := range r.Buttons {
				if !b.In(screen) {
					t.Errorf("%s top %d: row %d button %v lies outside %v", tag, top, r.Index, b, screen)
				}
			}
			if screen.Dx() == 1920 && !r.Label.Empty() {
				label := s.Rows[r.Index].Label
				lines := editorTextLines(e.bodyFont(), label, r.Label.Dx())
				// A label cut to its one line shows its whole text in its tip.
				if h := len(lines) * e.bodyFont().Height(); h > r.Label.Dy() && s.Rows[r.Index].Tip != label {
					t.Errorf("%s top %d: row %d label %q needs %d px in %v, its tip %q", tag, top, r.Index, label, h, r.Label, s.Rows[r.Index].Tip)
				}
			}
			if !r.Label.Empty() {
				if p, at := l.hit(boxMidpoint(r.Label)); p != popupRowLine || at != r.Index {
					t.Errorf("%s top %d: row %d label hit %v %d", tag, top, r.Index, p, at)
				}
			}
			if !r.Control.Empty() {
				if p, at := l.hit(boxMidpoint(r.Control)); p != popupRowControl || at != r.Index {
					t.Errorf("%s top %d: row %d control hit %v %d", tag, top, r.Index, p, at)
				}
			}
			if !r.Control2.Empty() {
				if p, at := l.hit(boxMidpoint(r.Control2)); p != popupRowControl2 || at != r.Index {
					t.Errorf("%s top %d: row %d control2 hit %v %d", tag, top, r.Index, p, at)
				}
			}
			if !r.Help.Empty() {
				if p, at := l.hit(boxMidpoint(r.Help)); p != popupRowHelp || at != r.Index {
					t.Errorf("%s top %d: row %d help hit %v %d", tag, top, r.Index, p, at)
				}
			}
			for _, b := range r.Buttons {
				if p, at := l.hit(boxMidpoint(b)); p != popupRowButton || at != r.Index {
					t.Errorf("%s top %d: row %d button hit %v %d", tag, top, r.Index, p, at)
				}
			}
		}
		for n, b := range l.Buttons {
			if !b.In(screen) {
				t.Errorf("%s top %d: window button %d %v lies outside %v", tag, top, n, b, screen)
			}
			if p, at := l.hit(boxMidpoint(b)); p != popupButton || at != n {
				t.Errorf("%s top %d: window button %d hit %v %d", tag, top, n, p, at)
			}
		}
		for n, b := range l.Tabs {
			if !b.In(screen) {
				t.Errorf("%s top %d: tab %d %v lies outside %v", tag, top, n, b, screen)
			}
			if p, at := l.hit(boxMidpoint(b)); p != popupTab || at != n {
				t.Errorf("%s top %d: tab %d hit %v %d", tag, top, n, p, at)
			}
		}
		// A page of an open mod is a mode, not a window: it has no cross.
		if p, _ := l.hit(boxMidpoint(l.Close)); l.Close.Empty() != e.modMode() || !l.Close.Empty() && p != popupClose {
			t.Errorf("%s top %d: close %v hit %v", tag, top, l.Close, p)
		}
		page := popupPage(popupDesc{Window: "mod"}, specWindow(s), l, image.Rectangle{}, nil, "en", screen.Max)
		var got []pagePart
		for _, p := range pageTipBox.FindAllStringSubmatch(string(page), -1) {
			n := func(i int) int { v, _ := strconv.Atoi(p[i]); return v }
			got = append(got, pagePart{p[1], image.Rect(n(2), n(3), n(2)+n(4), n(3)+n(5))})
		}
		if want := layoutParts(s, l); !reflect.DeepEqual(got, want) {
			t.Errorf("%s top %d: page parts\n%v\nlayout\n%v", tag, top, got, want)
		}
	}
}

// boxMidpoint is the middle point of r, where hit is asked.
func boxMidpoint(r image.Rectangle) image.Point {
	return r.Min.Add(r.Size().Div(2))
}

// Every label of W's graph page is drawn once through the host's encoding:
// no row, button or note of it turns into question marks in Russian, and the
// edit button reads the word book's word.
func TestModWindowGraphPageLabelsKeepTheirLetters(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		t.Run(lang, func(t *testing.T) {
			e := modesWordsEditor(t, "workspace", lang, image.Pt(1280, 1080))
			ws := e.doc.Edits.(*modesWorkspace)
			ws.graph = modesHandoutGraph()
			ws.graphFields = modesCampaignFields()
			_ = e.Key("package")
			turnTo(t, e, modPageGraph)
			if e.modPage != modPageGraph {
				t.Fatalf("W shows page %d", e.modPage)
			}
			var lines []string
			shown := func() {
				s, _, _ := e.modSpec()
				for _, r := range s.Rows {
					lines = append(lines, r.Label, r.Value)
					lines = append(lines, r.Buttons...)
				}
				lines = append(lines, s.Notes...)
				lines = append(lines, e.PopupLines()...)
			}
			shown()
			want := e.word("editor.graph.nothing")
			if !strings.Contains(squashLines(lines), want) {
				t.Errorf("the page does not read %q:\n%q", want, lines)
			}
			e.graphMission = 10
			e.obj.doc = nil
			shown()
			e.graphLink = true
			e.obj.doc = nil
			shown()
			for _, key := range []string{"editor.graph.addmap", "editor.graph.link", "editor.graph.unlink"} {
				if w := e.word(key); !slices.Contains(lines, w) {
					t.Errorf("no button reads %q:\n%q", w, lines)
				}
			}
			for _, l := range lines {
				if lang == "ru" && strings.Contains(l, "??") {
					t.Errorf("a label lost its letters: %q", l)
				}
			}
			if lang == "ru" {
				if w := e.word("editor.graph.mission"); strings.Contains(w, "?") {
					t.Errorf("the word %q has no glyphs", w)
				}
			}
		})
	}
}

package game

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"againrom/pkg/ui"
)

// A click on the goblin makes its speaker the card's speaker, and that
// speaker's face is the picture the goblin's info window shows. A click on the
// woman no speaker shows makes her the card's speaker of her own at once.
func TestSpeakerPickedOnTheMapWearsTheInfoWindowLook(t *testing.T) {
	e, s := speakerPickEditor(t)
	openPageOne(t, e)
	press := func() {
		r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlRowButton, N: 1, K: 0, Flag: false})
		messageClick(t, e, r, ok)
	}
	click := func(cell image.Point) {
		p := e.CellPoint(cell)
		e.Pointer(ui.Input{CursorX: p.X, CursorY: p.Y}, time.Time{})
		p = e.CellPoint(cell)
		messageClick(t, e, image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}, true)
	}
	card := func() string {
		for _, l := range e.PopupLines() {
			if strings.HasPrefix(l, "Speaker ") {
				return strings.TrimPrefix(l, "Speaker ")
			}
		}
		return ""
	}

	press()
	click(pickLadyCell)
	if !strings.HasPrefix(card(), "10000:") {
		t.Fatalf("the woman's click left the card %q, want her own speaker 100003", card())
	}
	press()
	click(pickGoblinCell)
	if !strings.HasPrefix(card(), "41:") {
		t.Fatalf("the goblin's click left the card %q, want speaker 41", card())
	}
	mw := missionStart(t, s)
	info := mw.unitPicture(3, pickGoblinClass)
	face, _, ok := mw.SpeakerFace(41)
	if info == nil || !ok || !bytes.Equal(face.Pix, info.Pix) {
		t.Fatal("the picked speaker's face is not the goblin's info picture")
	}
}

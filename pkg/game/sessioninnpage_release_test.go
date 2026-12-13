package game

import (
	"image"
	"image/color"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// TestReleaseSessionInnPageIsItsKindsInnScreen enters a session map's Inn
// of each kind on the install and reads the drawn frame: the town Inn's
// centre art of that kind, the original's button panel over the right, and
// the Inn's offers as cards along the bottom, with no campaign tip.
func TestReleaseSessionInnPageIsItsKindsInnScreen(t *testing.T) {
	for _, tc := range secondVisitTowns {
		t.Run(tc.name, func(t *testing.T) {
			c := visitCasesOf(tc.inn)[1]
			c.front = func(t *testing.T) *FrontEnd { return secondGameFront(t) }
			c.mapB = func(t *testing.T) []byte {
				return secondMissionMapOf(128, 128, secondMissionContent{level: 1,
					objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: tc.inn, Field0C: 1, Field12: 7}}})
			}
			v := visitEnter(t, c)
			s := v.f.townUI
			w, owner := v.f.live.world, s.visit.owner
			policy := w.CurrentPolicy()
			// A hunt names a unit key (type, level byte); its card portrays the
			// class of the first unit the map holds with that key, and a key no
			// unit has names none. Offer 0 hunts a key the map holds (unit made
			// after load, level 1), the rest a key it lacks.
			hunted := uint32(9)
			for _, e := range w.Entities() {
				if e.TypeID != 0 {
					hunted = uint32(uint16(e.TypeID)) | 1<<8
					break
				}
			}
			for count := range uint8(4) {
				subject := uint32(9)
				if count == 0 {
					subject = hunted
				}
				policy.ROM2.InnQuests = append(policy.ROM2.InnQuests, sim.InnQuest{Kind: 2, State: 3, Owner: owner, Giver: 7, Subject: subject, Count: count + 1})
			}
			if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
				t.Fatal(err)
			}
			if err := v.app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			frame, _, err := v.app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
			if err != nil {
				t.Fatal(err)
			}
			art := s.roomArt(s.townDescription(), "inn")
			if !s.AtTownSquare() || art.err != nil || s.state().current.id != tc.town || s.tip.text != "" {
				t.Fatalf("page drawn %v, art %v, town %d, tip %q: want town %d's Inn page and no tip",
					s.AtTownSquare(), art.err, s.state().current.id, s.tip.text, tc.town)
			}
			centre, panel := art.scene.Pictures("center"), art.scene.Pictures("buttons-area")
			if len(centre) == 0 || len(panel) == 0 {
				t.Fatal("the centre or the button panel art did not load")
			}
			// Above the animations and the first plaque the frame shows the
			// installed pictures as they are.
			if got := sessionInnShare(frame, centre[0], image.Rect(176, 0, 464, 40), image.Pt(160, 0)); got < 0.9 {
				t.Errorf("centre art rows match %.2f of the frame, want the town Inn's own", got)
			}
			if got := sessionInnShare(frame, panel[0], image.Rect(480, 0, 640, 40), image.Pt(480, 0)); got < 0.99 {
				t.Errorf("button panel rows match %.2f of the frame, want the original's ButtonsArea", got)
			}
			for i := range 4 {
				seat := image.Rect(176+48*i, 416, 224+48*i, 480)
				if got := sessionInnShare(frame, centre[0], seat, image.Pt(160, 0)); got > 0.5 {
					t.Errorf("card %d: %.2f of its seat is the centre art, want a card", i, got)
				}
			}
			if got := sessionInnShare(frame, centre[0], image.Rect(176+48*4, 416, 224+48*4, 480), image.Pt(160, 0)); got < 0.9 {
				t.Errorf("past the fourth card %.2f of the seat is the centre art, want no fifth card", got)
			}
			oval := image.Rect(0, 238, 160, 480)
			s.composed.seat = 0
			if err := v.app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			selected, _, err := v.app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
			if err != nil {
				t.Fatal(err)
			}
			if got := sessionInnShare(selected, frame, oval, image.Point{}); got > 0.95 {
				t.Errorf("selected hunt: %.2f of the oval is unchanged, want its target's portrait", got)
			}
		})
	}
}

// sessionInnShare is the share of r's pixels in frame equal to pic's, pic
// standing at at.
func sessionInnShare(frame *image.RGBA, pic image.Image, r image.Rectangle, at image.Point) float64 {
	same, all := 0, 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			all++
			if frame.RGBAAt(x, y) == color.RGBAModel.Convert(pic.At(x-at.X+pic.Bounds().Min.X, y-at.Y+pic.Bounds().Min.Y)).(color.RGBA) {
				same++
			}
		}
	}
	return float64(same) / float64(all)
}

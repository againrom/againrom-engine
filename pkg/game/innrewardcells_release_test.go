package game

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// TestReleaseSecondGameInnRewardCellsShowPrizesAndAllyAndTheAllyIsDrawn reads the
// reward page of a finished quest: an item cell hovers the prize as the quest
// made it, the ally cell carries its unit's picture and name, and the ally
// that joins is drawn from its own class art.
func TestReleaseSecondGameInnRewardCellsShowPrizesAndAllyAndTheAllyIsDrawn(t *testing.T) {
	c := visitCasesOf(67)[1]
	c.front = func(t *testing.T) *FrontEnd { return secondGameFront(t) }
	c.mapB = func(t *testing.T) []byte {
		return secondMissionMapOf(128, 128, secondMissionContent{gate: 2, level: 1,
			objects: []alm.Object{{X: 20<<8 | 0x80, Y: 20<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7}}})
	}
	v := visitEnter(t, c)
	s := v.f.townUI
	w, owner := v.f.live.world, s.visit.owner
	policy := w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 1, State: 1, Owner: owner, Giver: 7, Subject: 3, Count: 1, Progress: 1, Reward: 800000}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	s.visit.building.OpenInn(w, 0)
	seats, _ := s.innPageSeats()
	ally := -1
	for i, st := range seats {
		if st.quest.Key == "treasureally" {
			ally = i
		}
	}
	if ally < 0 {
		t.Fatalf("no ally entry in %d reward entries", len(seats))
	}
	d := s.townDescription()
	page := s.roomView("inn").page(d.Room("inn"), s.roomArt(d, "inn").page, s.in.Words, s.in.Font.Value())
	for i, st := range seats {
		if st.quest.Key == "treasureitem" {
			prize, _ := s.visit.building.InnPrize(w, *st.quest)
			if want := itemInstanceInfoLines(prize, s.in.Table, s.in.Words); len(page.Seats[i].Hover) != len(want) {
				t.Errorf("item cell %d hover %q, want the prize's lines %q", i, page.Seats[i].Hover, want)
			}
		}
	}
	if h := page.Seats[ally].Hover; len(h) != 1 || h[0] == "" {
		t.Errorf("ally cell hover %q, want the unit's name", h)
	}
	if page.Seats[ally].Person == nil {
		t.Errorf("ally cell shows no unit figure in the figure frame on hover")
	}
	// The session frame shows each cell's hover under the pointer and lights
	// the clicked cell's back as the shop lights its selected cell.
	steps := func(n int) {
		for range n {
			if err := v.app.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		}
	}
	pointAt := func(i int) (int, int) {
		r := page.Seats[i].Rect
		x, y, _ := v.app.HeadlessNativePoint(r.Min.Add(r.Size().Div(2)))
		return x, y
	}
	xp := -1
	for i, st := range seats {
		if st.quest.Key == "treasurexp" {
			xp = i
		}
		x, y := pointAt(i)
		if err := v.app.HeadlessPointer("hover", x, y); err != nil {
			t.Fatal(err)
		}
		steps(40)
		if got := v.app.HeadlessTooltipLines(); len(got) == 0 || !slices.Equal(got, page.Seats[i].Hover) {
			t.Errorf("hover over %s cell %d shows %q, want %q", st.quest.Key, i, got, page.Seats[i].Hover)
		}
	}
	if xp < 0 {
		t.Fatalf("no experience entry in %d reward entries", len(seats))
	}
	backAt := page.Seats[xp].Rect.Min.Add(image.Pt(5, 5))
	framePixel := func() color.RGBA {
		pic, _, err := v.app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
		if err != nil {
			t.Fatal(err)
		}
		return pic.RGBAAt(backAt.X, backAt.Y)
	}
	unlit := framePixel()
	// The chosen cell takes the lift a chosen spell's cell takes, and its
	// Selected row is white.
	whites := func() int {
		pic, _, err := v.app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame})
		if err != nil {
			t.Fatal(err)
		}
		n, r := 0, page.Seats[xp].Rect
		for y := r.Min.Y + 0xf; y < r.Min.Y+0xf+16; y++ {
			for x := r.Min.X + 0x28 - 30; x < r.Min.X+0x28+30; x++ {
				if pic.RGBAAt(x, y) == (color.RGBA{255, 255, 255, 255}) {
					n++
				}
			}
		}
		return n
	}
	whiteBefore := whites()
	x, y := pointAt(xp)
	for _, edge := range []string{"press", "release"} {
		if err := v.app.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	steps(2)
	if lit := framePixel(); lit.R <= unlit.R || lit.G <= unlit.G || lit.B <= unlit.B {
		t.Errorf("clicked experience cell back %v, want it lit above %v", lit, unlit)
	} else {
		// The shop's selected cell: the green back times 31/20 per channel.
		lift := func(v uint8) uint8 { return uint8(min(int(v)*31/20, 255)) }
		if want := (color.RGBA{lift(unlit.R), lift(unlit.G), lift(unlit.B), unlit.A}); lit != want {
			t.Errorf("clicked experience cell back %v, want the shop's lit back %v", lit, want)
		}
	}
	s.questAction(&seats[xp], innGet)
	steps(2)
	if after := whites(); after <= whiteBefore {
		t.Errorf("Selected row has %d white pixels after the click, %d before; want it drawn white", after, whiteBefore)
	}
	before := len(w.Entities())
	s.questAction(&seats[ally], innGet)
	s.Back()
	for range 5 {
		if err := v.app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	joined := w.Entities()[before:]
	if len(joined) != 1 {
		t.Fatalf("%d units joined, want the ally", len(joined))
	}
	for _, d := range v.f.live.entityDraws() {
		if sim.EntityID(d.ID) == joined[0].ID && d.Art == nil {
			t.Fatalf("ally class %d type %d has no art: drawn as a square", joined[0].Class, joined[0].TypeID)
		}
	}
	if joined[0].Class != joined[0].TypeID {
		t.Fatalf("ally class %d, want its type %d", joined[0].Class, joined[0].TypeID)
	}
	// A finished group kill whose members are all dead still has its done row,
	// built from the quest record when the card never held a line for it.
	group := joined[0]
	for _, e := range w.Entities() {
		if e.Owner == group.Owner && e.Group == group.Group {
			sim.Step(w, []sim.Command{sim.TerminalKill(e.ID)})
		}
	}
	policy = w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 3, State: 1, Owner: owner, Giver: 7, Party: group.Owner, Subject: group.Group, Reward: 5}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	settled := (sim.BuildingVisit{}).InnSettled(w, owner)
	if lines, done, _ := questCardRows(v.f.live, nil, settled, s.questCardText); len(lines) != 1 || !done[0] {
		t.Fatalf("a finished group kill with every member dead shows rows %q done %v, want one done row", lines, done)
	}
	// A finished kill whose target has left the world is named from the quest.
	policy = w.CurrentPolicy()
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 1, State: 1, Owner: owner, Giver: 7, Subject: 1 << 20, Count: 1, Progress: 1, Reward: 5,
		SeenClass: joined[0].Class + 1, SeenCol: 5, SeenRow: 6}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	settled = (sim.BuildingVisit{}).InnSettled(w, owner)
	if lines, done, _ := questCardRows(v.f.live, nil, settled, s.questCardText); len(lines) != 1 || !done[0] {
		t.Fatalf("a finished kill whose target left the world shows rows %q done %v, want one done row", lines, done)
	}
}

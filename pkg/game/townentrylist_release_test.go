package game

import (
	"fmt"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/ui"
)

// Each town room, entered with no click on its page, shows what it lists.
func TestReleaseSecondTownRoomsListOnEntry(t *testing.T) {
	probe := releaseFront(t)
	if probe.Base().Profile.Edition().Campaign != base.CampaignDestinations {
		if TownDescription(probe.Base().Profile) == nil {
			t.Skip("the base has no composed town")
		}
		f, app, _, _ := townFront(t, 7, false)
		s := f.TownScreen().(*townScreen)
		for i := range s.townDescription().Rooms {
			townEntryListed(t, app, s, i)
		}
		return
	}
	for town := 1; town <= 3; town++ {
		t.Run(fmt.Sprintf("town %d", town), func(t *testing.T) {
			var app *ui.App
			var s *townScreen
			if town == 1 {
				_, app, s, _ = secondShopTownOne(t)
			} else {
				_, app, s, _ = secondShopLaterTown(t, town)
			}
			for i := range s.townDescription().Rooms {
				townEntryListed(t, app, s, i)
			}
		})
	}
}

// townEntryListed enters room i, closes its talk, checks the page and leaves.
// The town's order matters: the gates open once a mission is on offer.
func townEntryListed(t *testing.T, app *ui.App, s *townScreen, i int) {
	t.Helper()
	room := s.townDescription().Rooms[i].Name
	door, ok := map[string]string{"tavern": "TAVERN", "inn": "TAVERN", "shop": "SHOP", "school": "SCHOOL", "gates": "GATES"}[room]
	if !ok {
		t.Fatalf("room %q has no check here", room)
	}
	if err := app.HeadlessActivate(door); err != nil {
		t.Fatal(room, err)
	}
	for page := 0; page < 64 && s.campaignTown().talking(); page++ {
		if err := app.HeadlessActivate("notice"); err != nil {
			t.Fatal(room, err)
		}
	}
	if _, _, err := app.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartFrame}); err != nil {
		t.Fatal(room, err)
	}
	switch room {
	case "shop":
		view := s.ShopScreen()
		want := min(len(view.Shelf), len(s.deal().Shelf(ShelfArmour)))
		filled := 0
		for _, cell := range view.Shelf {
			if cell.Icon != nil {
				filled++
			}
		}
		if view.Chosen != 0 || want == 0 || filled != want {
			t.Errorf("the shop lists shelf %d with %d pictured cells, want shelf 0 with %d", view.Chosen, filled, want)
		}
	case "tavern":
		seats, hires := s.innPageSeats()
		view := s.TownSurface()
		if len(seats) == 0 || len(view.Cells) != len(seats) {
			t.Fatalf("the tavern shows %d cells for %d people", len(view.Cells), len(seats))
		}
		for _, cell := range view.Cells {
			if cell.Picture == nil {
				t.Errorf("tavern cell %s has no picture", cell.Semantic)
			}
		}
		// The original paints no talk cell of a roster without a mercenary
		// until one is selected (TOWN-468).
		if view.RosterUnpainted != (hires == 0) {
			t.Errorf("the tavern's roster is unpainted %v with %d mercenaries", view.RosterUnpainted, hires)
		}
	case "inn":
		seats, hires := s.innPageSeats()
		v := s.roomView(room)
		spec := s.pageRoom(v.d.Room(room))
		page := v.page(spec, s.roomArt(v.d, room).page, s.in.Words, s.in.Font.Value())
		if len(page.Seats) != len(seats) {
			t.Fatalf("the inn shows %d seats for %d people, %d of them hired", len(page.Seats), len(seats), hires)
		}
		for n, seat := range page.Seats {
			if seat.Hidden || len(seat.Frames) == 0 && seat.Person == nil {
				t.Errorf("inn seat %d shows nobody", n)
			}
		}
	case "school":
		if view := s.TownSurface(); view.Kind != ui.TownSurfaceSchool || len(view.Cells) == 0 || view.SchoolArt == nil {
			t.Errorf("the school shows %d lessons", len(view.Cells))
		}
	case "gates":
		if view := s.WorldMapView(); view.Problem != "" || len(view.Missions) == 0 {
			t.Errorf("the gates show %d places, problem %q", len(view.Missions), view.Problem)
		}
	}
	if room == "gates" {
		return
	}
	if app.HeadlessActivate("EXIT") != nil {
		if err := app.HeadlessKey("escape"); err != nil {
			t.Fatal(room, err)
		}
	}
	if !s.AtTownSquare() {
		if err := app.HeadlessKey("escape"); err != nil || !s.AtTownSquare() {
			t.Fatal(room, "not left", err, s.Header())
		}
	}
}

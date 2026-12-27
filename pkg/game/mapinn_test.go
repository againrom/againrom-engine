package game

import (
	"encoding/binary"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/render/text"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// firstInnCase is a first-game network map with two Inns of its author.
func firstInnCase() sessionCase {
	c := visitCases()[0]
	c.mapB = func(t *testing.T) []byte {
		b := synth.ALM(synth.ALMOptions{Width: 128, Height: 128, Name: "Arena", Objects: []synth.ALMObject{
			{X: 20 << 8, Y: 20 << 8, Kind: 67, Field0C: 1, Field12: 7},
			{X: 44 << 8, Y: 20 << 8, Kind: 67, Field0C: 1, Field12: 9}}})
		binary.LittleEndian.PutUint32(b[alm.FileHeaderSize+alm.RecordHeaderSize+alm.MetaWord70:], 2)
		return b
	}
	front := c.front
	c.front = func(t *testing.T) *FrontEnd {
		f := front(t)
		buildings := make(dbCollection, 68)
		buildings[67] = dbEntry{name: "Inn", params: []int32{2, 2, 0, 100, 0xF, 0xF}}
		f.Table.Buildings = buildings
		return f
	}
	return c
}

// On a first-game network map a hero takes a quest on the Inn's page, carries
// the message to the other Inn and is paid on the page of the first. The map
// runs on, the other player sees no page, and both worlds stay equal. The
// install of the fixture has none of the page's pictures.
func TestFirstGameNetworkInnGivesAQuestAndPaysItOnItsPage(t *testing.T) {
	s := newRulesSession(t, firstInnCase(), [2]string{"", ""})
	s.turns(t, 1)
	host := s.f[0]
	slot := host.live.localSlot
	hero := netPlayHero(t, host.live, slot).ID
	// settled is the host's quests that are done or given up.
	settled := func() []sim.InnOption { return sim.BuildingVisit{}.InnSettled(host.live.world, slot) }
	// enter sends the hero into an Inn and waits for what his visit brings: the
	// Inn's own command comes back some turns after the page opens.
	enter := func(inn int, brings func() bool) {
		t.Helper()
		host.live.useStructure(uint32(hero), uint32(host.live.world.Structures()[inn].ID))
		for n := 0; !returnHeroEntity(t, host, hero).OffMap; n++ {
			if n == 2000 {
				t.Fatalf("the hero never entered Inn %d", inn)
			}
			s.turns(t, 1)
		}
		s.step(t, "the Inn page", func() bool { return host.townUI.MissionShopOpen() })
		for n := 0; !brings(); n++ {
			if n == 20 {
				t.Fatalf("the visit to Inn %d brought nothing: %d cards, settled %+v", inn, len(host.townUI.questSeats()), settled())
			}
			s.turns(t, 1)
		}
		if d := host.townUI.townDescription(); d.Town != mapInnKey || !host.townUI.AtTownSquare() {
			t.Fatalf("Inn %d shows town %q, page %v", inn, d.Town, host.townUI.AtTownSquare())
		}
		view := host.townUI.TownSquareView()
		if view.Scene == nil {
			t.Fatal("the page without pictures has no view")
		}
		view.Scene.Paint(image.NewRGBA(image.Rect(0, 0, 640, 480)))
		if s.app[1].Screen() != ui.ScreenMap || s.f[1].townUI.MissionShopOpen() {
			t.Fatal("the other player's map went under the page")
		}
	}
	// press clicks a button of the page with the pointer.
	press := func(name string) {
		t.Helper()
		page := host.townUI
		buttons := page.pageRoom(page.townDescription().Room(page.roomName())).Buttons
		i := slices.IndexFunc(buttons, func(b town.ButtonSpec) bool { return b.Name == name })
		if i < 0 {
			t.Fatalf("the page has no button %s", name)
		}
		r := buttons[i].Rect.Rectangle()
		x, y, ok := s.app[0].HeadlessNativePoint(r.Min.Add(r.Size().Div(2)))
		if !ok {
			t.Fatalf("button %s is not in the window", name)
		}
		for _, action := range []string{"move", "press", "release"} {
			if err := s.app[0].HeadlessPointer(action, x, y); err != nil {
				t.Fatal(action, err)
			}
		}
	}
	leave := func() {
		t.Helper()
		press("leave")
		s.step(t, "the way out", func() bool { return !host.townUI.MissionShopOpen() && !returnHeroEntity(t, host, hero).OffMap })
		s.turns(t, LockstepCommandDelay+1)
	}
	choose := func(key string) sim.InnOption {
		t.Helper()
		seats := host.townUI.questSeats()
		i := slices.IndexFunc(seats, func(seat innSeat) bool { return seat.quest.Key == key })
		if i < 0 {
			t.Fatalf("the page lists no %s among %d cards", key, len(seats))
		}
		host.townUI.SelectTownSquare(i + 1)
		return *seats[i].quest
	}
	holds := func(want ...string) {
		t.Helper()
		for i, f := range s.f {
			var keys []string
			for _, o := range (sim.BuildingVisit{}).InnOpenQuests(f.live.world, slot) {
				keys = append(keys, o.Key)
			}
			if !slices.Equal(keys, want) {
				t.Fatalf("engine %d holds quests %v, want %v", i, keys, want)
			}
		}
	}
	cards := func() bool { return len(host.townUI.questSeats()) != 0 }

	enter(0, cards)
	choose("quest6")
	press("about")
	if rows, _, open := s.app[0].HeadlessTownBox(); !open || !strings.HasPrefix(strings.Join(rows, " "), "Reach the other inn") {
		t.Fatalf("About shows %q, open %v", rows, open)
	}
	sessionKey(t, s.app[0], "escape")
	for _, f := range s.f {
		words := f.live.view.Words()
		words.QuestAccepted = "accepted"
		f.live.view.SetWords(words)
	}
	press("get")
	leave()
	holds("quest6")
	for i, f := range s.f {
		var n int
		for _, line := range f.live.view.MessageLines() {
			if line.Text == "accepted" {
				n++
			}
		}
		if i == 0 && n != 1 || i != 0 && n != 0 {
			t.Fatalf("engine %d: %d acceptance notices", i, n)
		}
	}
	enter(0, cards)
	choose("quest6")
	press("get")
	leave()
	holds()
	enter(0, cards)
	choose("quest6")
	press("get")
	leave()
	holds("quest6")
	enter(1, func() bool { return len(settled()) != 0 })
	leave()
	for i, f := range s.f {
		if done := (sim.BuildingVisit{}).InnSettled(f.live.world, slot); len(done) != 1 || done[0].Failed {
			t.Fatalf("engine %d settled %+v, want the message delivered", i, done)
		}
	}
	enter(0, cards)
	if !host.townUI.rewardPage() {
		t.Fatal("the first Inn shows no reward")
	}
	purse := host.live.world.Purse(slot)
	paid := choose("treasuremoney")
	press("get")
	leave()
	for i, f := range s.f {
		if got := f.live.world.Purse(slot); paid.Amount <= 0 || got != purse+uint32(paid.Amount) {
			t.Fatalf("engine %d: purse %d after %d and a reward of %d", i, got, purse, paid.Amount)
		}
		if left := (sim.BuildingVisit{}).InnSettled(f.live.world, slot); len(left) != 0 {
			t.Fatalf("engine %d keeps the paid quest %+v", i, left)
		}
	}
}

// The first game's map Inn takes each picture from its own tavern, as an
// optional one, and leaves the tavern as it is; every line and caption the
// game's text lacks has a word that takes the page's arguments.
func TestFirstGameMapInnHasItsOwnPicturesAndWords(t *testing.T) {
	d, tavern := mapInnTown(), townDescriptions["rom1"].Room("tavern")
	room := d.Room("inn")
	own := slices.Concat(tavern.Art, tavern.Scene.Art)
	names := map[string]bool{}
	for _, a := range slices.Concat(room.Art, room.Scene.Art) {
		names[a.Name] = true
		if a.Required || !slices.ContainsFunc(own, func(o town.ArtSpec) bool {
			return o.Key == a.Key && o.Format == a.Format && o.Transparent == a.Transparent
		}) {
			t.Errorf("picture %s at %s: required %v, or not the tavern's", a.Name, a.Key, a.Required)
		}
	}
	if !tavern.Art[0].Required {
		t.Error("the page changed the tavern's own pictures")
	}
	needs := []string{room.QuestSeats.Back, tavernHeroSheets[0], tavernHeroSheets[1]}
	for _, l := range room.Scene.Layers {
		if l.Art != "" {
			needs = append(needs, l.Art)
		}
	}
	for _, b := range room.Buttons {
		if b.If == "map-quests" {
			needs = append(needs, b.On, b.Off)
		}
	}
	for _, name := range needs {
		if !names[name] {
			t.Errorf("the page has no picture %q", name)
		}
	}
	for _, l := range []struct {
		name     string
		selector int
	}{{"english", 0}, {"russian", text.SelectorConverting}} {
		w := LoadInstallWords(installFixture{MainTextPath: textFile(274, nil)}, TextCode{})
		w.Language, w.Selector = l.name, l.selector
		words := w.Words()
		for slot, id := range innRowWords {
			if words.Hover[slot] == "" || words.Hover[slot] == id {
				t.Errorf("%s: row %d has no word", l.name, slot)
			}
		}
		for _, reward := range []string{"money", "xp", "item", "ally", "enchant"} {
			if id := "inn.about.treasure" + reward; words.Engine.Text(id) == id {
				t.Errorf("%s: reward %s has no description", l.name, reward)
			}
		}
		for kind := uint8(1); kind <= 13; kind++ {
			card, ok := sim.InnCardOf(kind)
			if !ok {
				continue
			}
			var args []any
			for _, a := range card.Args {
				switch a {
				case sim.InnCardArgCount, sim.InnCardArgMinutes, sim.InnCardArgSeconds:
					args = append(args, 3)
				default:
					args = append(args, "x")
				}
			}
			if line := fmt.Sprintf(words.Hover[mainSlotQuestCard+card.Slot], args...); strings.Contains(line, "%!") {
				t.Errorf("%s: the card line of kind %d is %q", l.name, kind, line)
			}
			if id := fmt.Sprintf("inn.about.quest%d", kind); words.Engine.Text(id) == id {
				t.Errorf("%s: kind %d has no description", l.name, kind)
			}
		}
	}
}

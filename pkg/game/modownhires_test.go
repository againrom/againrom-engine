package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
)

// A mod's own squad of the first game stands in no array of the game: his one
// entry in the town's facts is hired, men and rest, through a hire, the mod
// switched off, a march with a loss and a mission at home. In a room too small
// for everybody the own hires nobody hired stay away, and a broken entry in a
// save is refused. A LOAD puts a squad that left behind everybody, and the
// second game's campaign knows its Town before the town is shown. His seat has
// the figure and the talk his row names.
func TestAModsOwnHireLivesInHisEntry(t *testing.T) {
	f := shellFrontEnd()
	s, tw := f.townUI, f.Town
	f.Table.Humans = append(f.Table.Humans.(dbCollection), dbEntry{name: "NPC06_1", params: humansParams(40, 0, 1)})
	f.Table.Mods.Catalog = []mod.Character{{Key: "archer", Row: "NPC06", Name: "Archer"}}
	book := *townBooks["rom1"]
	tw.camp.Towns = &book
	c := f.Campaign.Value()
	c.Towns = &book
	f.Campaign = resolved(c, nil)
	is := func(n int) town.HireValue { return town.HireValue{Form: town.HireIs, N: n} }
	rows := []town.OfferRow{{Hire: 101, Talk: town.TalkDialogue{Name: "life"}, Who: town.HireWho{Character: "archer", Figure: "HeroFighter"}, Terms: town.HireTerms{Full: is(3), Price: is(100)}}}
	book.hires = tavernHires.over(rows)
	book.ownHires = &ownHireLines{from: map[town.OfferKey]mod.Source{}, campaign: c, stages: []int{30}, shut: func(int, int) bool { return false }}
	if err := f.bindOwnHires(); err != nil {
		t.Fatal(err)
	}
	bound := book.hires
	if got := s.hireFigure(101); got != (mod.TavernFigure{Hero: true}) || s.hireFigure(3) != (mod.TavernFigure{Sheet: 3}) {
		t.Fatalf("his seat shows %v", got)
	}
	for _, o := range hireOffers(bound, s.hireState()) {
		if (o.about.Name == "life") != (o.npc == 101) {
			t.Fatalf("hire %d tells %q", o.npc, o.about.Name)
		}
	}
	offers := func(step string, want ...TavernOffer) {
		t.Helper()
		got := slices.DeleteFunc(s.tavernMercenaries(), func(o TavernOffer) bool { return o.Type != 101 })
		if len(got) != len(want) || len(got) == 1 && (got[0].Count != want[0].Count || got[0].Capacity != want[0].Capacity || got[0].Price != want[0].Price) {
			t.Fatalf("%s: the tavern offers %+v, want %+v", step, got, want)
		}
	}
	keeps := func(step string, want hireFacts) {
		t.Helper()
		if !reflect.DeepEqual(tw.hireFacts, want) {
			t.Fatalf("%s: the town keeps %+v, want %+v", step, tw.hireFacts, want)
		}
	}
	three, two := 3, 2

	offers("whole", TavernOffer{Count: 3, Capacity: 3, Price: 300})
	keeps("whole", nil)
	if line, ok := s.toggleMercenary(101); !ok || tw.gold != 700 {
		t.Fatalf("the hire: %v %q, gold %d", ok, line, tw.gold)
	}
	keeps("hired", hireFacts{{Hire: 101, Hired: true, Men: &three, Whole: true}})
	men := 0
	for _, m := range f.Carried {
		if m.Membership().Own() {
			men++
			if !(currentPartyMember{Member: &m}).ownHire() {
				t.Fatal("a file with the man is no SAVX")
			}
			if row := mapload.PartyPersonRow(m, f.Carried[0], f.Table); f.Table.Humans.EntryName(row) != "NPC06_1" {
				t.Fatalf("a script reads the man as row %d", row)
			}
		}
	}
	if men != 3 || !reflect.DeepEqual(tw.hirePaid, hireSums{{Hire: 101, Paid: 300}}) {
		t.Fatalf("%d men in the party, the sums %v", men, tw.hirePaid)
	}

	party := f.Carried
	guard := mapload.PartyMember{Name: "Guard", MercenaryType: 14, Temporary: true, ID: "mercenary:14:2"}
	f.Carried = append(mapload.DropHired(party), guard)
	at := len(f.Carried) - 1
	if err := f.restoreHiredMercenaries(f.Table); err != nil || len(f.Carried) != at+4 || f.Carried[at].ID != guard.ID || !f.Carried[at+1].Membership().Own() {
		t.Fatalf("the squad comes back into a party of %d, the guard is %q: %v", len(f.Carried), f.Carried[at].ID, err)
	}
	f.Carried = party
	loaded := CampaignSession{Town: &Town{second: newSecondCampaign()}}
	loaded.bindAudience()
	if got := loaded.Town.second.hireState().town; got != loaded.Town {
		t.Fatalf("a loaded campaign settles its hires in the Town %p", got)
	}

	book.hires = nil
	offers("the mod off")
	tw.hires().endMission(s.hireState(), hiresHome, map[int]hireCount{101: {living: 2, fallen: 1}})
	keeps("a march with a loss, the mod off", hireFacts{{Hire: 101, Men: &two}})
	tw.hires().endMission(s.hireState(), hiresHome, nil)
	keeps("a mission at home, the mod off", hireFacts{{Hire: 101, Men: &two}})
	book.hires = bound
	offers("the mod on again", TavernOffer{Count: 2, Capacity: 3, Price: 200})
	tw.hires().endMission(s.hireState(), hiresHome, nil)
	offers("a mission at home", TavernOffer{Count: 3, Capacity: 3, Price: 300})
	keeps("a mission at home", nil)

	none := 0
	for _, bad := range []hireFacts{{{Hire: 100, Level: 1}}, {{Hire: 201, Level: 1}}, {{Hire: 101, Hired: true}}, {{Hire: 101, Hired: true, Men: &none}},
		{{Hire: 101, Rest: mod.MaxHireRest + 1}}, {{Hire: 101, Rest: -1}}, {{Hire: 3, Hired: true, Men: &two}}, {{Hire: 101, Town: 2, Men: &two}}, {{Hire: 102, Rest: 1}, {Hire: 101, Rest: 1}}} {
		if _, err := markedHireFacts(bad); err == nil {
			t.Fatalf("the broken entry %+v passes", bad)
		}
	}
	for _, bad := range []modHires{
		{{Hire: 100, Mod: "x"}},
		{{Hire: 101}},
		{{Hire: 101, Mod: "x"}, {Hire: 101, Mod: "y"}},
		{{Hire: 102, Mod: "x"}, {Hire: 101, Mod: "x"}},
		{{Hire: 101, Mod: "x", Away: &hireAway{}}},
		{{Hire: 101, Mod: "x", Away: &hireAway{Cells: hireFacts{{Hire: 102, Hired: true, Men: &two}}}}},
		{{Hire: 101, Mod: "x", Away: &hireAway{Paid: hireSums{{Hire: 101, Paid: -1}}}}},
	} {
		if _, err := markedHireMods(bad); err == nil {
			t.Fatalf("the broken hire owners %+v pass", bad)
		}
	}
	right := modHires{{Hire: 101, Mod: "x"}, {Hire: 101, Mod: "y", Away: &hireAway{
		Cells: hireFacts{{Hire: 101, Hired: true, Men: &two}}, Paid: hireSums{{Hire: 101, Paid: 5}}}}}
	if got, err := markedHireMods(right); err != nil || !reflect.DeepEqual(got, right) {
		t.Fatalf("the hire owners %+v: %v, %v", right, got, err)
	}

	hires := []innOffer{{npc: 3}, {npc: 101}, {npc: 102, high: true}, {npc: 103}}
	p := innProfile{talkers: func(*Town, []innOffer, []int) []innSeat { return []innSeat{{word: innOffer{npc: 9}}} }}
	for _, tc := range []struct {
		room int
		want []int
	}{{0, []int{3, 101, 102, 103, 9}}, {5, []int{3, 101, 102, 103, 9}}, {4, []int{3, 101, 102, 9}}, {3, []int{3, 102, 9}}, {2, []int{3, 102, 9}}} {
		p.room = tc.room
		var got []int
		seats, n := innSeats(p, tw, nil, hires)
		for _, seat := range seats {
			got = append(got, seat.word.npc)
		}
		if !slices.Equal(got, tc.want) || n != len(tc.want)-1 {
			t.Fatalf("a room of %d seats %v, %d of them hires; want %v", tc.room, got, n, tc.want)
		}
	}
}

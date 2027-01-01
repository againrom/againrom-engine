package game

import (
	"encoding/json"
	"errors"
	"image"
	"reflect"
	"slices"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

const hirePriceRows = `[[hire]]
hire  = 1
price = 100

[[hire]]
hire  = 1
from  = 40
price = 300

[[hire]]
hire  = 2
price = 5000
`

// The inn page of the second game over a mod's prices: the seat shows the
// price, Hire takes it once with the accept text, a purse too short turns the
// button off and changes nothing, and Fire gives back what was paid after the
// price changed and after the mod went off. A hire selected without a price
// gives nothing back (DIV-8047).
func TestAPricedHireIsPaidOnceAndGivesBackWhatWasPaid(t *testing.T) {
	text := synth.File{Path: "text/town.txt", Data: []byte("#npc1accept30\r\n<NPC=1,PART=1>\r\nAccepted.\r\n#other\r\n")}
	f, app, screen := secondCampaignFixtureFiles(t, false, text)
	noScenario := resolved(Campaign{}, errors.New("read scenario/scenario.reg: file does not exist"))
	f.Campaign = noScenario
	dir := t.TempDir()
	writeInnMod(t, dir, "price", hirePriceRows)
	if _, err := f.SetModTowns(runTownModsFor(t, "rom2-en", dir, "price").Towns); err != nil {
		t.Fatal(err)
	}
	c := innAt(2, 30, map[int]int32{532: 1, 552: 2, 533: 1, 553: 2, 534: 1, 554: 2})
	c.room = secondTownInn
	f.Town.second, f.Town.gold = c, 150
	app.SetTown(screen)
	d, ok := screen.composedTown()
	if !ok {
		t.Fatal("no composed town 2")
	}
	view := roomPageView{t: screen, d: d, room: "inn"}
	screen.enterSeats()
	seat := func(i int) { screen.selectSeat(screen.scene(d, "inn"), d.Room("inn").Seats, i) }
	button := func() bool { _, on := view.ControlAt(image.Pt(554, 67)); return on }
	press := func() string {
		screen.ActivateTownSquare(1)
		body, _ := screen.dialogueBody()
		endSecondTalk(t, screen)
		return body
	}
	check := func(step string, selected int32, gold int, paid hireSums) {
		t.Helper()
		if c.bank[512] != selected || f.Town.Gold() != gold || !reflect.DeepEqual(f.Town.hirePaid, paid) {
			t.Fatalf("%s: selection %d, gold %d, paid %v; want %d, %d, %v", step, c.bank[512], f.Town.Gold(), f.Town.hirePaid, selected, gold, paid)
		}
	}
	price := func(i int) string {
		t.Helper()
		for _, caption := range view.page(d.Room("inn"), nil, f.Words, nil).Seats[i].Captions {
			if caption.Place == ui.RoomCaptionBottomLeft {
				return caption.Text
			}
		}
		return ""
	}
	if price(0) != "100" || price(1) != ui.GroupDigits(5000) || price(2) != "" {
		t.Fatalf("the seats show %q, %q and %q", price(0), price(1), price(2))
	}

	seat(1)
	if button() {
		t.Fatal("Hire is on for a purse too short")
	}
	if body := press(); body != "" || c.bank[513] != 0 {
		t.Fatalf("the short purse hired: %q, selection %d", body, c.bank[513])
	}
	check("a purse too short", 0, 150, nil)

	seat(0)
	if !button() {
		t.Fatal("Hire is off for a price the purse holds")
	}
	if body := press(); body == "" {
		t.Fatal("the hire plays no accept text")
	}
	check("hired", 1, 50, hireSums{{Hire: 1, Paid: 100}})

	c.bank[768] = 40
	screen.enterSeats()
	seat(0)
	if price(0) != "300" || !button() {
		t.Fatalf("a new stage shows %q, Fire on %v", price(0), button())
	}
	press()
	check("fired after the price changed", 0, 150, nil)
	if button() {
		t.Fatal("Hire is on for the new price")
	}
	press()
	check("the new price is too high", 0, 150, nil)

	f.Town.gold = 300
	press()
	check("hired again", 1, 0, hireSums{{Hire: 1, Paid: 300}})
	f.Campaign = noScenario
	screen.enterSeats()
	seat(0)
	if price(0) != "" {
		t.Fatalf("without the mod the seat shows %q", price(0))
	}
	press()
	check("fired with the mod off", 0, 300, nil)
	press()
	check("hired without a mod", 1, 300, nil)
	press()
	check("fired, never paid", 0, 300, nil)
}

// The paid sum goes through the town SAVE and LOAD in the mod mark, with the
// mod on, off and on again; a sum of a hire the bank does not hold selected is
// dropped, a won mission spends the sum, a broken list is refused, and a save
// without mods and sums has no mark (DIV-8048).
func TestPaidHireSumsSurviveSaveAndLoad(t *testing.T) {
	front := func(on bool) *FrontEnd {
		t.Helper()
		if on {
			f, _, _ := secondReportFront(t, "")
			return f
		}
		f, _, _ := secondCampaignFixtureFiles(t, false)
		f.Table = secondDollTable()
		return f
	}
	load := func(on bool, raw []byte) *FrontEnd {
		t.Helper()
		f := front(on)
		if _, town, err := f.RestoreOriginal(raw); err != nil || !town {
			t.Fatal("town LOAD", town, err)
		}
		return f
	}
	save := func(f *FrontEnd) []byte {
		t.Helper()
		raw, err := exportTownRecord(f)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	mark := func(raw []byte) (modMark, bool) {
		t.Helper()
		engine, err := sav.EngineDocument(raw)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := sav.DecodeDocumentData(engine)
		if err != nil {
			t.Fatal(err)
		}
		m, ok, err := readModMark(doc)
		if err != nil {
			t.Fatal(err)
		}
		return m, ok
	}
	f := front(true)
	f.Table.Mods.AcceptUnmarked = true
	if _, town, err := f.RestoreOriginal(secondTownSave(t)); err != nil || !town {
		t.Fatal("fixture town LOAD", town, err)
	}
	f.Table.Mods.AcceptUnmarked = false
	f.Town.second.bank[512], f.Town.hirePaid = 1, hireSums{{Hire: 1, Paid: 120}}
	w := secondGameScriptWorld(t, nil, nil)
	w.SetROM2ScenarioState(f.Town.second.bank)
	f.Town.second.current = secondMission(10)
	if refused := bankComplete(f, winInput{n: 10, w: w}, &winState{}); refused != "" {
		t.Fatal(refused)
	}
	if f.Town.second.bank[512] != 0 || f.Town.hirePaid != nil {
		t.Fatalf("after the march the selection is %d, the sums %v", f.Town.second.bank[512], f.Town.hirePaid)
	}

	c, want := f.Town.second, hireSums{{Hire: 1, Paid: 120}}
	c.current, c.available, c.room = partyPlace{placeTown, 2}, []partyPlace{{placeTown, 2}}, secondTownSquare
	c.bank[512], c.bank[532], c.bank[552], c.bank[768] = 1, 1, 2, 30
	f.Town.hirePaid = hireSums{{Hire: 1, Paid: 120}, {Hire: 3, Paid: 50}}
	marks := hireMarks{{Hire: 3}, {Hire: 4, Removed: true}}
	f.Town.hireMarks = marks
	facts := hireFacts{{Hire: 1, Level: 3}, {Hire: 2, Opened: true}}
	f.Town.hireFacts = facts
	raw := save(f)
	if m, _ := mark(raw); !reflect.DeepEqual(m.Hires, want) {
		t.Fatalf("the mark holds %v", m.Hires)
	}
	for _, on := range []bool{true, false, true} {
		f = load(on, raw)
		if !reflect.DeepEqual(f.Town.hirePaid, want) || f.Town.second.bank[512] != 1 {
			t.Fatalf("mod on %v: the loaded town holds %v, selection %d", on, f.Town.hirePaid, f.Town.second.bank[512])
		}
		if !reflect.DeepEqual(f.Town.hireMarks, marks) {
			t.Fatalf("mod on %v: the loaded town holds the closed and removed hires %v", on, f.Town.hireMarks)
		}
		if !reflect.DeepEqual(f.Town.hireFacts, facts) {
			t.Fatalf("mod on %v: the loaded town holds the facts %v", on, f.Town.hireFacts)
		}
		raw = save(f)
	}
	if _, err := markedHires(hireMarks{{Hire: 4}, {Hire: 3}}); err == nil {
		t.Fatal("closed hires out of order pass")
	}
	screen, gold := f.TownScreen().(*townScreen), f.Town.Gold()
	screen.state().enterInn()
	if screen.state().seatHire(1); f.Town.Gold() != gold+120 || f.Town.hirePaid != nil {
		t.Fatalf("Fire after the LOADs: gold %d of %d, sums %v", f.Town.Gold(), gold, f.Town.hirePaid)
	}
	if m, _ := mark(save(f)); m.Hires != nil {
		t.Fatalf("the mark after Fire holds %v", m.Hires)
	}

	f.Town.second.bank[512] = 1
	if err := restoreHireSums(carrierTown{t: f.Town, s: &Snapshot{hirePaid: hireSums{{Hire: 1, Paid: 5}, {Hire: 2, Paid: 6}}}}); err != nil || !reflect.DeepEqual(f.Town.hirePaid, hireSums{{Hire: 1, Paid: 5}}) {
		t.Fatalf("a sum without a selection came back: %v, %v", f.Town.hirePaid, err)
	}
	for _, bad := range []hireSums{{{Hire: 0, Paid: 5}}, {{Hire: 2, Paid: 5}, {Hire: 1, Paid: 5}}, {{Hire: 1, Paid: 5}, {Hire: 1, Paid: 5}},
		{{Hire: 1, Paid: -5}}, {{Hire: 1, Paid: mod.MaxHirePrice + 1}}} {
		if _, err := markedHireSums(bad); err == nil {
			t.Fatalf("the broken sums %v pass", bad)
		}
	}
	if m, ok := mark(save(load(false, secondTownSave(t)))); ok {
		t.Fatalf("a save without mods has the mark %+v", m)
	}
}

// A mod's rows of a first-game squad: the price of one man and the part of the
// game's price, a larger full squad, a level, a town and a closed row. What a
// dismissal gives back is the sum paid after the rows changed or went. The pool
// never holds more than the campaign's count, and what it does not count stands
// in the town's facts through a march, a mission at home, SAVE and LOAD. Without
// a row nothing of it is kept.
func TestTheRowsOfASquadHoldAtTheHireTheMarchAndTheLoad(t *testing.T) {
	f := shellFrontEnd()
	s, tw := f.townUI, f.Town
	humans := f.Table.Humans.(dbCollection)
	f.Table.Humans = append(humans, dbEntry{name: "NPC03_2", params: humansParams(40, 0, 1)})
	book := *townBooks["rom1"]
	tw.camp.Towns = &book
	is := func(n int) town.HireValue { return town.HireValue{Form: town.HireIs, N: n} }
	shut := town.HireValue{Form: town.HireFlag}
	rows := func(terms ...town.HireTerms) {
		book.hires = nil
		if len(terms) != 0 {
			book.hires = tavernHires.over([]town.OfferRow{{Hire: 3, Terms: terms[0]}})
		}
	}
	state := func() (*hireProfile, hireState, hireRow) {
		p := tw.hires()
		r, _ := p.row(3)
		return p, s.hireState(), r
	}
	offer := func(step string, men, full, price int) {
		t.Helper()
		got := s.tavernMercenaries()
		if len(got) != 1 || got[0].Count != men || got[0].Capacity != full || got[0].Price != price {
			t.Fatalf("%s: the tavern offers %+v, want %d of %d for %d", step, got, men, full, price)
		}
	}
	press := func(step string, gold int, paid hireSums) {
		t.Helper()
		if line, ok := s.toggleMercenary(3); !ok || tw.gold != gold || !reflect.DeepEqual(tw.hirePaid, paid) {
			t.Fatalf("%s: %v %q, gold %d of %d, sums %v of %v", step, ok, line, tw.gold, gold, tw.hirePaid, paid)
		}
	}

	offer("the game", 2, 2, 50)
	press("the game's hire", 950, nil)
	press("the game's dismissal", 1000, nil)
	if tw.hireFacts != nil {
		t.Fatal("a game without a mod keeps", tw.hireFacts)
	}
	// A hired squad is the men hired, and its seat shows one of them.
	shows := func(step string, row uint16) {
		t.Helper()
		if m, ok := s.seatMember(3); !ok || m.DefinitionRow != row {
			t.Fatalf("%s: the seat shows a man of row %d, want %d", step, m.DefinitionRow, row)
		}
	}
	better := town.HireTerms{Full: is(5), Level: town.HireValue{Form: town.HireStep, N: 1}}
	press("hired before the mod", 950, nil)
	rows(better)
	offer("two hired before the mod", 2, 5, 50)
	shows("two hired before the mod", 1)
	if tw.hireFacts != nil {
		t.Fatal("the pool says the men and the town keeps", tw.hireFacts)
	}
	press("dismissed under the mod", 1000, nil)
	offer("back in the tavern", 5, 5, 110)
	shows("back in the tavern", 2)
	rows(town.HireTerms{Price: is(40), Full: is(5)})

	offer("a price of one man", 5, 5, 200)
	press("five men", 800, hireSums{{Hire: 3, Paid: 200}})
	if n := s.mercenaryPartyCount(3); n != 5 || tw.mercPool[3] != 2 {
		t.Fatalf("%d men march, the pool is %d", n, tw.mercPool[3])
	}
	snap, _, err := f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	table := f.Table
	if got, own := cityHireCost(snap, table), uint32(50); got != own {
		t.Fatalf("the file keeps the cost %d, want the game's own %d", got, own)
	}
	five := 5
	if want := (hireFacts{{Hire: 3, Men: &five, Whole: true}}); !reflect.DeepEqual(snap.hireFacts, want) {
		t.Fatalf("the save keeps of the five %+v", snap.hireFacts)
	}
	rows()
	offer("five hired, the mod off", 5, 5, 200)
	// A mission restarted now builds the five again.
	f.Carried = slices.DeleteFunc(slices.Clone(f.Carried), func(m mapload.PartyMember) bool { return m.Membership().Matches(mapload.TavernMember, 3) })
	if err := f.CampaignSession.rebuildHired(f.Table, restartHireRebuildCap); err != nil || s.mercenaryPartyCount(3) != 5 {
		t.Fatalf("the restart gives %d men back, %v", s.mercenaryPartyCount(3), err)
	}
	press("dismissed without the mod", 1000, nil)
	offer("five dismissed without the mod", 2, 2, 50)
	if tw.hireFacts != nil {
		t.Fatal("after the dismissal the town keeps", tw.hireFacts)
	}
	rows(town.HireTerms{Price: is(0)})
	press("a squad for nothing", 1000, hireSums{{Hire: 3, Paid: 0}})
	rows()
	press("and nothing back", 1000, nil)
	rows(town.HireTerms{Price: town.HireValue{Form: town.HirePercent, N: 150}, Full: is(5)})
	offer("a part of the game's price", 5, 5, 165)

	// Three of five come back, then one more each mission at home.
	tw.mercHired[3] = true
	for _, men := range []int{3, 4} {
		p, st, r := state()
		count := map[int]hireCount{}
		if men == 3 {
			count[3] = hireCount{living: 3, fallen: 2}
		}
		p.endMission(st, hiresHome, count)
		if got := r.stand(st); got.men != men || got.full != 5 || tw.mercPool[3] != 2 || tw.mercHired[3] {
			t.Fatalf("after the mission the squad stands at %+v, the pool at %d; want %d men", got, tw.mercPool[3], men)
		}
	}
	snap, _, err = f.Snapshot(false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(snap.hireFacts)
	if err != nil || string(raw) != `[{"hire":3,"men":4}]` {
		t.Fatalf("the save keeps %s, %v", raw, err)
	}
	back, err := restoreTown(tw.camp, snap)
	if err != nil {
		t.Fatal(err)
	}
	for _, full := range []int{5, 2, 5} {
		if rows(); full == 5 {
			rows(town.HireTerms{Full: is(5)})
		}
		if got := back.hires().told(hireState{town: back, table: f.Table})[2]; got.Men != 4 || int(got.Full) != full || back.mercPool[3] != 2 {
			t.Fatalf("the loaded town has %+v, pool %d; want 4 of %d", got, back.mercPool[3], full)
		}
	}
	// Four of five stay four through a hire and a dismissal.
	rows(town.HireTerms{Full: is(5)})
	press("four of five", 910, hireSums{{Hire: 3, Paid: 90}})
	offer("four hired", 4, 5, 90)
	press("four back", 1000, nil)
	offer("four back", 4, 5, 90)
	tw.hireFacts = nil

	rows(town.HireTerms{Level: town.HireValue{Form: town.HireStep, N: 3}})
	p, st, r := state()
	if got := r.built(st); got != 2 || !p.takesLevel(st, 3, 2) || p.takesLevel(st, 3, 3) {
		t.Fatalf("the step ends at level %d", got)
	}
	if men, ok := hireMembers(p, st, 3, 1); !ok || men[0].DefinitionRow != 2 {
		t.Fatalf("the squad is built of %+v", men)
	}
	rows(town.HireTerms{Town: is(2)})
	if got := s.tavernMercenaries(); len(got) != 0 {
		t.Fatalf("town 1 offers the squad of town 2: %+v", got)
	}
	rows(town.HireTerms{Open: shut})
	if got := s.tavernMercenaries(); len(got) != 0 {
		t.Fatalf("a closed squad is offered: %+v", got)
	}
	if p, st, _ := state(); !p.setOpen(st, 3, true) {
		t.Fatal("a script cannot open the closed squad")
	}
	offer("opened by a script", 2, 2, 50)

	men := func(n int) *int { return &n }
	for _, bad := range []hireFacts{{{Hire: 0, Level: 1}}, {{Hire: 201, Level: 1}}, {{Hire: 3}}, {{Hire: 3, Level: 1, Whole: true}}, {{Hire: 3, Level: 10}}, {{Hire: 3, Town: 1, Men: men(1)}}, {{Hire: 3, Town: 2, Level: 1}},
		{{Hire: 3, Men: men(-1)}}, {{Hire: 3, Men: men(256)}}, {{Hire: 4, Level: 1}, {Hire: 3, Level: 1}}, {{Hire: 3, Level: 1}, {Hire: 3, Level: 1}}} {
		if _, err := markedHireFacts(bad); err == nil {
			t.Errorf("the broken facts %+v pass", bad)
		}
	}
}

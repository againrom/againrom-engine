package game

import (
	"errors"
	"image"
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mod"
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
		{{Hire: 1, Paid: 0}}, {{Hire: 1, Paid: -5}}, {{Hire: 1, Paid: mod.MaxHirePrice + 1}}} {
		if _, err := markedHireSums(bad); err == nil {
			t.Fatalf("the broken sums %v pass", bad)
		}
	}
	if m, ok := mark(save(load(false, secondTownSave(t)))); ok {
		t.Fatalf("a save without mods has the mark %+v", m)
	}
}

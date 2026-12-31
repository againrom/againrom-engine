package game

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func TestMapInnPreservesFirstGameSAVAndHash(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("first game inn")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	save := func() []byte {
		t.Helper()
		s, _, err := f.Snapshot(true)
		if err != nil {
			t.Fatal(err)
		}
		raw, _, err := f.playerMissionSave(s, "first game inn")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	w := f.live.world
	before, hash := save(), w.Hash()
	m := sim.InnMap{Sites: []sim.InnSite{{Structure: 0, Key: 7, Word: 3661}, {Structure: 1, Key: 9}}}
	if guests := m.Bind(w); len(guests) != 0 {
		t.Fatal("first-game fixture admitted an inn visitor", guests)
	}
	v := sim.BuildingVisit{Class: sim.VisitInn, Structure: 0}
	v.OpenInn(w, 0)
	if len(v.InnOptions(w)) != 0 || w.Hash() != hash || !bytes.Equal(before, save()) {
		t.Fatal("inn binding or visit changed first-game options, hash or SAV bytes")
	}
	t.Logf("%d identical SAV bytes, world hash %x", len(before), hash)
}

func TestMapInnTextReadsTheQuestAndRewardSections(t *testing.T) {
	c := secondMissionContent{main: []synth.File{{Path: "text/quest.txt", Data: []byte("#quest6\r\nMessage\r\n#treasurexp\r\nPractice\r\n")}}}
	f, _, screen, _ := secondBagFrontOf(t, nil, c)
	resource := installText(f.Archives.Containers, questTextSource.at(), f.textCode())
	for _, tc := range []struct {
		choice sim.InnOption
		want   string
	}{
		{sim.InnOption{Key: "quest6", Col: 4, Row: 7}, "Message (4,7)"},
		{sim.InnOption{Key: "treasurexp", Amount: 1000}, "Practice (1000)"},
	} {
		if got := screen.innChoiceText(resource, tc.choice); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.choice.Key, got, tc.want)
		}
	}
}

// The installed item rows serve the Inn's named Scroll and SuperScroll
// entries and its school books, the names read with underscores as spaces and
// a book priced from its spell row (R2-ENGINE-4466, R2-ENGINE-4467).
func TestMapInnNamedAndSpellRewardItems(t *testing.T) {
	spells := make(dbCollection, 4)
	price := make([]int32, 22)
	price[21] = 735
	spells[2] = dbEntry{name: "Fire Ball", params: price}
	items := make(dbCollection, 36)
	items[1] = dbEntry{name: "Book_Fire", params: []int32{1000}}
	items[6] = dbEntry{name: "Scroll_Fire_Ball", params: []int32{100}, strings: []string{"castSpell=Fire_Ball:50"}}
	items[35] = dbEntry{name: "SuperScroll_Fire_Ball", params: []int32{1000}, strings: []string{"castSpell=Fire_Ball:100"}}
	inns := mapload.InnPlacements(&alm.Map{}, &mapload.Table{Spells: spells, MagicItems: items})
	if item, ok := inns.Rewards.Named("Scroll Fire Ball"); !ok || item.Code != 0x0e06 || item.Kind != 4 || item.Price != 100 || len(item.Effects) != 1 || item.Effects[0].Kind != 41 {
		t.Fatalf("named scroll %+v ok=%v", item, ok)
	}
	if item, ok := inns.Rewards.Named("SuperScroll Fire Ball"); !ok || item.Code != 0x0e23 || item.Kind != 4 || item.Price != 1000 {
		t.Fatalf("named superscroll %+v ok=%v", item, ok)
	}
	if item, ok := inns.Rewards.Book("Book Fire", "Fire_Ball"); !ok || item.Code != 0x0e01 || item.Kind != 5 || item.Price != 735 ||
		!slices.Equal(item.Effects, []sim.ItemEffect{{Kind: 42, Operand: 2}}) {
		t.Fatalf("spell book %+v ok=%v", item, ok)
	}
	if _, ok := inns.Rewards.Book("Book Water", "Fire_Ball"); ok {
		t.Fatal("a missing school template built a book")
	}
}

func TestMapInnQuestsSurviveMissionSaveAndPayOnce(t *testing.T) {
	for _, kind := range []string{"parcel", "escort", "stored message", "ally"} {
		t.Run(kind, func(t *testing.T) { mapInnCycle(t, kind, func(_ *testing.T, raw []byte) []byte { return raw }) })
		t.Run(kind+", files of an older build", func(t *testing.T) { mapInnCycle(t, kind, beforeKeptRows) })
	}
}

// Inn quests and visitors name units by their numbers, and a LOAD gives other
// numbers: each row finds its unit by the record. A quest whose unit is gone
// stays, and names no unit; a visitor who is gone is left out.
func TestMissionInnRowsNameUnitsByTheirRecords(t *testing.T) {
	keys := map[sim.EntityID]uint32{41: 0x51000040, 42: 0x51000080}
	policy := &sim.CurrentROM2Policy{Outposts: []sim.OutpostCount{{Owner: 2, Group: 5, Countdown: 60, Counting: true}}}
	policy.InnQuests = []sim.InnQuest{{Kind: 1, Owner: 1, Subject: 41}, {Kind: 1, Owner: 1, Subject: 7}, {Kind: 4, Owner: 1, Subject: 8},
		{Kind: 6, Owner: 1, Subject: 42}, {Kind: 3, Owner: 1, Subject: 41}, {Kind: 5, Owner: 1, Subject: 41}}
	policy.InnGuests = []sim.BuildingVisit{{Entity: 42, Structure: 3, Class: sim.VisitInn}, {Entity: 7, Structure: 3, Class: sim.VisitInn}}
	var rows currentMissionRows
	rows.stateKept(&currentActionData{Policy: &sim.CurrentWorldPolicy{ROM2: policy}}, keys)
	if policy.InnQuests[0].Subject != 41 || policy.InnGuests[0].Entity != 42 {
		t.Fatal("the rows changed the policy they are made of")
	}
	var c sim.MissionContinuation
	rows.Kept.by(missionUnits{actors: map[uint32]sim.EntityID{0x51000040: 7, 0x51000080: 8}}, &c)
	var subjects []uint32
	for _, q := range c.InnQuests {
		subjects = append(subjects, q.Subject)
	}
	if want := []uint32{7, uint32(noUnit), uint32(noUnit) - 1, 8, 41, 41}; !slices.Equal(subjects, want) {
		t.Errorf("the quests name %v, want %v", subjects, want)
	}
	if len(c.InnGuests) != 1 || c.InnGuests[0].Entity != 8 || c.InnGuests[0].Structure != 3 {
		t.Errorf("the visitors are %+v, want unit 8 in inn 3 alone", c.InnGuests)
	}
	if !slices.Equal(c.Outposts, policy.Outposts) {
		t.Errorf("the Outposts count %+v, want %+v", c.Outposts, policy.Outposts)
	}
}

// mapInnCycle plays a quest of kind with a SAVE and a cold LOAD at each step;
// file is what the LOAD reads of a SAVE's bytes.
func mapInnCycle(t *testing.T, kind string, file func(t *testing.T, raw []byte) []byte) {
	t.Helper()
	c := secondMissionContent{side: 128, objects: []alm.Object{{X: 58 << 8, Y: 100 << 8, Kind: 67, Field0C: 1, Field12: 7}, {X: 68 << 8, Y: 100 << 8, Kind: 67, Field0C: 1, Field12: 9}}, innWords: [][3]uint32{{7, 2, 3}},
		buildings: make(dbCollection, 68), main: []synth.File{{Path: "text/quest.txt", Data: []byte("#quest4\r\nEscort the knight\r\n#quest5\r\nCarry the parcel\r\n#quest6\r\nDeliver the message\r\n#treasuremoney\r\nCoins\r\n#treasurexp\r\nTraining\r\n#treasureally\r\nAlly\r\n")}}}
	want := "Carry the parcel"
	if kind == "escort" {
		knights := secondGuardMission()
		c.humans, c.units = knights.humans, knights.units[:1]
		u := &c.units[0]
		u.X, u.Y = 59<<8|0x80, 99<<8|0x80
		u.DefID, u.Owner, u.GroupID = 4, 1, 0
		c.innWords = nil
		c.objects[0].Field0E = 1
		want = "Escort the knight"
	}
	if kind != "escort" {
		guard := secondGuardMission()
		c.humans, c.units = guard.humans, guard.units
	}
	if kind == "ally" {
		p := make([]int32, 62)
		for i := range p {
			p[i] = -1
		}
		p[4], p[24], p[25], p[29], p[30], p[37], p[55] = 30, 17, 23, 0x42, 1, 40, 9201
		c.creatures = map[int]dbEntry{2: {name: "InnAlly", params: p}}
	}
	c.buildings[67] = dbEntry{name: "Inn", params: []int32{1, 1, 0, 100, 1, 1}}
	f, app, screen, _ := secondBagFrontOf(t, nil, c)
	secondBagEnter(t, f, app, screen)
	hero := f.live.mission.ids[0]
	if kind == "stored message" {
		w := f.live.world
		policy := w.CurrentPolicy()
		policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 6, State: 3, Owner: 1, Giver: 7, Target: 9, Subject: uint32(hero), Duration: 100000, Reward: 1249}}
		if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
			t.Fatal(err)
		}
		want = "Deliver the message"
	}
	open := func(id uint32) {
		t.Helper()
		mw := f.live
		var result sim.Report
		for i := 0; i < 2400; i++ {
			var cmds []sim.Command
			if i == 0 {
				cmds = []sim.Command{sim.UseStructure(hero, sim.StructureID(id))}
			}
			result = sim.StepReported(mw.world, cmds)
			if len(result.Visits) > 0 {
				break
			}
		}
		mw.observeVisits(result.Visits)
		mw.push()
		if !screen.OpenMissionShop() {
			unit, _ := mw.world.Entity(hero)
			t.Fatalf("inn %d did not open, visitor at %d,%d, visits %+v structures %+v", id, unit.X, unit.Y, result.Visits, mw.world.Structures())
		}
	}
	leave := func() {
		t.Helper()
		if screen.MissionShopOpen() {
			screen.Back()
		}
		sim.Step(f.live.world, []sim.Command{sim.LeaveBuilding(hero)})
		f.live.push()
		f.live.shop.inside = nil
	}
	cold := func() {
		t.Helper()
		raw := file(t, secondPageSave(t, f, app))
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "game0001.sav"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		f, app = secondMissionLoadOf(t, c, dir, "game0001.sav")
		if f.live == nil {
			t.Fatalf("mission LOAD failed: %s", app.HeadlessMessage())
		}
		// LOAD numbers its units anew.
		hero = f.live.mission.ids[0]
		screen = f.TownScreen().(*townScreen)
	}
	if kind == "ally" {
		w := f.live.world
		policy := w.CurrentPolicy()
		policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 6, State: 1, Owner: 1, Giver: 7, Target: 9, Subject: uint32(hero), Reward: 800}}
		if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
			t.Fatal(err)
		}
		before := make(map[sim.EntityID]bool)
		for _, e := range w.Entities() {
			before[e.ID] = true
		}
		open(0)
		choices := screen.Rows()
		allyRow := slices.IndexFunc(choices, func(r ui.TownRow) bool { return strings.Contains(r.Text, "Ally") })
		if allyRow < 0 {
			t.Fatalf("no ally reward row at giver: %+v", choices)
		}
		screen.Choose(allyRow)
		var allyID sim.EntityID
		found := false
		for _, e := range f.live.world.Entities() {
			if !before[e.ID] {
				allyID, found = e.ID, true
			}
		}
		if !found {
			t.Fatal("choosing the ally reward added no entity")
		}
		checkAlly := func(phase string) {
			t.Helper()
			e, ok := f.live.world.Entity(allyID)
			if !ok || e.Owner != 1 || e.TypeID != 0x42 {
				t.Fatalf("%s: ally entity %+v ok=%v, want owner 1 type 0x42", phase, e, ok)
			}
			manifest := f.live.mission.state.ActorManifest
			wantActor := SnapshotActor{ID: allyID, Name: "InnAlly", Constructed: true}
			if manifest == nil || !slices.Contains(manifest.Actors, wantActor) {
				t.Fatalf("%s: actor manifest %+v omits %+v", phase, manifest, wantActor)
			}
			ch := f.live.chars[allyID]
			if !ch.Known || ch.Name != "InnAlly" || ch.Skills[1] != 17 || ch.Skills[2] != 23 {
				t.Fatalf("%s: driver character %+v, want known InnAlly with resistances 17 and 23", phase, ch)
			}
		}
		checkAlly("after join")
		leave()
		cold()
		checkAlly("after LOAD")
		return
	}
	open(0)
	findOffer := func() int {
		t.Helper()
		rows := screen.Rows()
		index := slices.IndexFunc(rows, func(r ui.TownRow) bool { return strings.Contains(r.Text, want) })
		if index < 1 || rows[0].Text != f.Words.TavernSleep {
			t.Fatalf("Sleep or quest.txt offer %q missing in the inn: %+v", want, rows)
		}
		for _, q := range f.live.world.CurrentPolicy().ROM2.InnQuests {
			if q.Kind == 1 || q.Kind == 2 {
				t.Fatalf("single-player Inn built a hunt or kill offer: %+v", q)
			}
		}
		return index
	}
	rows := screen.Rows()
	index := findOffer()
	if !slices.ContainsFunc(rows[1:index], func(r ui.TownRow) bool { return strings.HasPrefix(r.Text, "TALK ") }) {
		t.Fatalf("no campaign speaker beside the delivery: %+v", rows)
	}
	cold()
	if !screen.MissionShopOpen() && !screen.OpenMissionShop() {
		t.Fatal("LOAD lost the visitor at the giving inn")
	}
	if restored := screen.Rows(); !slices.Equal(restored, rows) {
		t.Fatalf("restored inn choices %+v", restored)
	}
	leave()
	cold()
	open(0)
	screen.Choose(findOffer())
	leave()
	if pack, _ := missionShopPack(f, hero); slices.Contains(pack, 0xe03) != (kind == "parcel") {
		t.Fatalf("accepted %s has pack %x", kind, pack)
	}
	cold()
	if kind == "escort" {
		w := f.live.world
		units := w.Entities()
		at := slices.IndexFunc(units, func(e sim.Entity) bool { return e.MapUnitID == c.units[0].UnitID })
		if at < 0 {
			t.Fatal("LOAD lost the knight to escort")
		}
		knight := units[at].ID
		sim.Step(w, []sim.Command{sim.MoveTo(knight, sim.CellPoint{X: 67, Y: 99})})
		for i := 0; i < 500; i++ {
			e, _ := w.Entity(knight)
			if e.X >= 64 {
				break
			}
			sim.Step(w, nil)
		}
	}
	if kind != "escort" {
		open(1)
		leave()
	}
	for range 17 {
		sim.Step(f.live.world, nil)
	}
	if pack, _ := missionShopPack(f, hero); slices.Contains(pack, 0xe03) {
		t.Fatalf("target left parcel in bag: %x", pack)
	}
	cold()
	unit, _ := f.live.world.Entity(hero)
	f.live.cheats.privilege[unit.Owner] = 51
	open(0)
	choices := screen.Rows()
	gold := slices.IndexFunc(choices, func(r ui.TownRow) bool { return strings.Contains(r.Text, "Coins") })
	if gold < 0 || screen.questPage() || screen.rewardPage() {
		t.Fatalf("no reward row at giver, or a reward cell page outside the session: %+v", choices)
	}
	before := f.live.world.Purse(unit.Owner)
	screen.Choose(gold)
	leave()
	after := f.live.world.Purse(unit.Owner)
	if after <= before {
		t.Fatalf("purse %d after was %d", after, before)
	}
	cold()
	open(0)
	if got := screen.Rows(); slices.ContainsFunc(got, func(r ui.TownRow) bool { return strings.Contains(r.Text, "Coins") }) || f.live.world.Purse(unit.Owner) != after {
		t.Fatalf("reward repeated or disappeared after LOAD: %+v", got)
	}
}

// A session Inn's escort offer takes an existing map unit owned by the Inn's
// owner, never a created one; its card shows the unit's own picture, not the
// dead InfoPicture of a composing class; the unit changes owner at the
// destination Inn (R2-ENGINE-537, R2-ENGINE-2368, R2-ENGINE-3856, R2-ENGINE-4120,
// R2-ENGINE-4121).
func TestSessionInnEscortOfferTakesOwnedMapUnitShowsOwnPictureAndTransfersOwner(t *testing.T) {
	guard := secondGuardMission()
	knight := guard.units[0]
	knight.X, knight.Y = 59<<8|0x80, 99<<8|0x80
	knight.DefID, knight.Owner, knight.GroupID = 4, 3, 0
	foreign := knight
	foreign.X, foreign.Owner, foreign.UnitID = 61<<8|0x80, 2, 8
	c := secondMissionContent{
		side: 128, players: 3,
		objects: []alm.Object{
			{X: 58<<8 | 0x80, Y: 100<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 7, Field0E: 3},
			{X: 68<<8 | 0x80, Y: 100<<8 | 0x80, Kind: 67, Field0C: 1, Field12: 9, Field0E: 2},
		},
		humans:    guard.humans,
		units:     []alm.Unit{knight, foreign},
		buildings: make(dbCollection, 68),
		main:      []synth.File{{Path: "text/quest.txt", Data: []byte("#quest4\r\nEscort the knight\r\n")}},
		graphics: []synth.File{{Path: "infowindow/Bee.bmp",
			Data: synthBMP(160, 240, color.RGBA{R: 0xfe, G: 0x13, B: 0x37, A: 0xff})}},
	}
	c.buildings[67] = dbEntry{name: "Inn", params: []int32{1, 1, 0, 100, 1, 1}}
	f, app, screen, _ := secondBagFrontOf(t, nil, c)
	if f.Units == nil {
		f.Units = &terrain.UnitSet{Classes: map[int32]*terrain.UnitClass{}}
	}
	if f.Units.Classes == nil {
		f.Units.Classes = map[int32]*terrain.UnitClass{}
	}
	f.Units.Classes[9] = &terrain.UnitClass{Portrait: "Bee"}
	secondBagEnter(t, f, app, screen)
	hero := f.live.mission.ids[0]
	open := func(id uint32) {
		t.Helper()
		mw := f.live
		var result sim.Report
		for i := 0; i < 2400; i++ {
			var cmds []sim.Command
			if i == 0 {
				cmds = []sim.Command{sim.UseStructure(hero, sim.StructureID(id))}
			}
			result = sim.StepReported(mw.world, cmds)
			if len(result.Visits) > 0 {
				break
			}
		}
		mw.observeVisits(result.Visits)
		mw.push()
		if !screen.OpenMissionShop() {
			t.Fatal("inn did not open")
		}
	}
	w := f.live.world
	placed := make(map[sim.EntityID]bool)
	for _, e := range w.Entities() {
		placed[e.ID] = true
	}
	open(0)
	seats := screen.questSeats()
	if len(seats) != 1 || seats[0].quest == nil || seats[0].quest.Kind != 4 {
		t.Fatalf("escort offer missing in %+v", seats)
	}
	offer := *seats[0].quest
	escort := sim.EntityID(offer.Subject)
	if !placed[escort] {
		t.Fatalf("escort candidate %d is not an existing map unit", escort)
	}
	if unit, ok := w.Entity(escort); !ok || unit.Owner != 3 {
		t.Fatalf("escort candidate %+v ok=%v, want the map unit owned by the Inn owner 3", unit, ok)
	}
	if got := len(w.Entities()); got != len(placed) {
		t.Fatalf("offer created an entity: %d before, %d now", len(placed), got)
	}
	icons := make([]image.Image, 13)
	for i := range icons {
		pic := image.NewRGBA(image.Rect(0, 0, 48, 64))
		for y := 0; y < 64; y++ {
			for x := 0; x < 48; x++ {
				pic.SetRGBA(x, y, color.RGBA{R: uint8(i + 1), A: 0xff})
			}
		}
		icons[i] = pic
	}
	page := &screenart.Set{Frames: map[string][]image.Image{"quest": icons}}
	d := screen.townDescription()
	r := screen.pageRoom(d.Room(screen.roomName()))
	if r == nil {
		t.Fatal("session inn page has no room")
	}
	custom := *r
	custom.Seats = &town.SeatSpec{Figure: &town.SeatFigure{Rect: town.Rect{0, 0, 160, 240}}}
	if classPortrait(f.Archives.Containers, f.Units.Classes[9], 1, map[string]*image.RGBA{}) == nil {
		t.Fatal("fixture lacks the class's dead Bee picture")
	}
	screen.composed.seat = 0
	view := roomPageView{t: screen, d: d, room: screen.roomName()}
	cells, person := view.questCards(&custom, page, seats, &text.Font{})
	if len(cells) != 1 || len(cells[0].frames) != 1 || cells[0].frames[0].Bounds().Size() != image.Pt(48, 64) ||
		cells[0].frames[0].At(0, 0) != color.RGBAModel.Convert(icons[3].At(0, 0)) {
		t.Fatalf("escort card picture %+v, want the kind-4 picture", cells)
	}
	if person.Picture != nil {
		b := person.Picture.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if person.Picture.RGBAAt(x, y).A != 0 {
					t.Fatalf("escort card draws a picture at (%d,%d), want the unit's own picture, not the class's dead Bee bitmap", x, y)
				}
			}
		}
	}
	screen.questAction(&seats[0], innGet)
	screen.Back()
	if screen.MissionShopOpen() {
		t.Fatal("inn page stayed open")
	}
	sim.Step(w, []sim.Command{sim.LeaveBuilding(hero)})
	f.live.push()
	f.live.shop.inside = nil
	quests := w.CurrentPolicy().ROM2.InnQuests
	if len(quests) != 1 || quests[0].Kind != 4 || quests[0].State != 0 || quests[0].Subject != uint32(escort) {
		t.Fatalf("taken escort %+v, want an active kind-4 quest on unit %d", quests, escort)
	}
	if got := len(w.Entities()); got != len(placed) {
		t.Fatalf("taking the escort created an entity: %d before, %d now", len(placed), got)
	}
	h, _ := w.Entity(hero)
	taker := h.Owner
	if taker == 3 {
		t.Fatalf("taking player %d is the old owner", taker)
	}
	if unit, _ := w.Entity(escort); unit.Owner != taker {
		t.Fatalf("escort owner after the take %d, want the taking player", unit.Owner)
	}
	sim.Step(w, []sim.Command{sim.MoveTo(escort, sim.CellPoint{X: 67, Y: 99})})
	for i := 0; i < 700; i++ {
		q := w.CurrentPolicy().ROM2.InnQuests
		if len(q) == 1 && q[0].State == 1 {
			break
		}
		sim.Step(w, nil)
	}
	quests = w.CurrentPolicy().ROM2.InnQuests
	if len(quests) != 1 || quests[0].State != 1 {
		t.Fatalf("escort at the destination %+v, want finished", quests)
	}
	if unit, _ := w.Entity(escort); unit.Owner != 2 {
		t.Fatalf("escort owner after arrival %d, want the destination Inn owner 2", unit.Owner)
	}
}

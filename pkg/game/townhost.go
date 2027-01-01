package game

import (
	"fmt"
	"image"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func (t *townScreen) mapPage() *worldMapPage {
	if t.mapRoute == nil {
		t.mapRoute = &worldMapPage{host: t}
	}
	return t.mapRoute
}

func (t *townScreen) AtWorldMap() bool                          { return t != nil && t.mapPage().atMap() }
func (t *townScreen) WorldMapView() ui.WorldMapView             { return t.mapPage().WorldMapView() }
func (t *townScreen) worldMapNow() *worldMapState               { return t.mapPage().worldMapNow() }
func (t *townScreen) WorldMapHover(p image.Point, moved bool)   { worldMapHover(t.mapPage(), p, moved) }
func (t *townScreen) WorldMapMove(delta int)                    { worldMapMove(t.mapPage(), delta) }
func (t *townScreen) WorldMapChoose() ui.TownAction             { return worldMapChoose(t.mapPage()) }
func (t *townScreen) WorldMapClick(p image.Point) ui.TownAction { return worldMapClick(t.mapPage(), p) }
func (t *townScreen) WorldMapTick() ui.TownAction               { return t.mapPage().tick() }
func (t *townScreen) chooseWorldRecord(i int)                   { t.mapPage().chooseWorldRecord(i) }
func (t *townScreen) leaveWorldMap()                            { t.mapPage().leaveWorldMap() }
func (t *townScreen) arriveWorldMap() ui.TownAction             { return t.mapPage().arriveWorldMap() }

func (t *townScreen) StartsInTown() bool { return t.hostRules().StartsInTown }

func (t *townScreen) AtTownShop() bool {
	if t == nil {
		return false
	}
	return t.townShopProfile().shown(t)
}

// AtTownSquare reports whether the screen draws its square or a room page. A
// campaign map's Inn, whose visit names no inn mode, shows its delivery list.
func (t *townScreen) AtTownSquare() bool {
	if t == nil || t.visit != nil && t.visit.building.Class == sim.VisitInn && t.visit.inn == "" {
		return false
	}
	d, room, loaded := t.composedRoom()
	if d == nil {
		return !t.hostRules().RequireArt && t.displayRoom() == "square"
	}
	if !loaded && t.hostRules().RequireArt {
		return false
	}
	if room == d.Square.Name {
		return true
	}
	r := d.Room(room)
	return r != nil && innPage(r) && t.hostRules().Pages == town.PagesEntry && !t.AtTownShop()
}

func (t *townScreen) TownSquareView() ui.TownSquareView {
	if t == nil || t.sess == nil {
		return ui.TownSquareView{}
	}
	d, room, loaded := t.composedRoom()
	if d == nil {
		return ui.TownSquareView{}
	}
	v := ui.TownSquareView{Font: t.in.Font.Value(), Tip: t.roomTipView(room)}
	if loaded {
		v.Scene = t.roomView(room)
		if r := d.Room(room); r != nil && t.composed.held > 0 {
			v.Page = buildRoomPage(t.pageRoom(r), nil, 0, 0)
		}
	}
	t.paneSquareView(&v, d, room)
	return v
}

// TownHeld says a menu lies over the town.
func (t *townScreen) TownHeld(held bool) {
	if t != nil {
		t.held = held
	}
}

// runScene runs, holds or pauses a scene of the town: a menu over the shown
// room holds it.
func (t *townScreen) runScene(s *town.Scene, active, shown bool) {
	if t.held && !active && shown {
		s.Hold()
		return
	}
	s.SetActive(active, shown)
}

func (t *townScreen) TownSquareActive(active bool) {
	if t == nil || t.sess == nil {
		return
	}
	if t.hostRules().Pages == town.PagesEntry {
		if t.composed != nil && t.campaignTown().ready() && !t.AtTownShop() {
			t.roomActive(active)
		}
		return
	}
	t.runScene(t.squareView(), active, t.AtTownSquare())
}

func (t *townScreen) TownSquarePointer(p image.Point) {
	if t == nil || t.sess == nil || !t.AtTownSquare() {
		return
	}
	d, room, loaded := t.composedRoom()
	if d == nil || !loaded && t.hostRules().RequireArt {
		return
	}
	t.TownSquareActive(true)
	t.composed.pointer = p
	t.scene(d, room).Pointer(p)
}

func (t *townScreen) AdvanceTownSquareAnimation() {
	if t == nil || t.sess == nil {
		return
	}
	if t.hostRules().Pages == town.PagesEntry {
		if !t.AtTownShop() {
			t.advanceRoom()
		}
		return
	}
	if t.AtTownSquare() {
		t.advanceUnlessTalk(t.squareView())
	}
}

func (t *townScreen) CanSave() bool {
	if t == nil || t.sess == nil || !t.saveAdmitted() {
		return false
	}
	if d := t.townDescription(); d != nil {
		return t.squareView().SaveAdmitted()
	}
	return true
}

func (t *townScreen) TownMusic() (ui.MusicScene, bool) {
	if t == nil {
		return ui.MusicTown, false
	}
	d := t.townDescription()
	state := townMusicState{room: t.displayRoom(), present: t.inTown()}
	if d != nil && t.defaults != nil {
		if r := d.Room(state.room); r == nil || r.MusicRule == nil {
			if fallback := t.defaults.Room(state.room); fallback != nil && fallback.MusicRule != nil {
				d = t.defaults
			}
		}
	}

	if d != nil {
		if r := d.Room(state.room); r != nil && r.MusicRule != nil && r.MusicRule.By == "member-class" && t.sess != nil {
			party := t.nextParty()
			i := townPickerIndex(party, t.shopMember)
			state.mage = len(party) != 0 && party[i].Mage
		}
	}
	return townRoomMusic(d, state)
}

func (t *townScreen) TownMusicTrack() (string, bool) {
	if scene, _ := t.TownMusic(); scene != ui.MusicTown {
		return "", false
	}
	if t.hostRules().TrackSource == town.TrackCampaign {
		if c := t.state(); c != nil && c.current.kind == placeTown {
			if track, ok := GameMusic(t.in.profile()).TownTrack(c.current.id); ok || !c.towns.addsTown(c.current.id) {
				return track, ok
			}
			d := t.townDescription()
			return d.Music.Track, d.Music.Track != ""
		}
		return "", false
	}
	return t.townDescription().Music.Track, true
}

func (t *townScreen) Rows() []ui.TownRow {
	if !t.campaignTown().ready() {
		return nil
	}
	if t.campaignTown().talking() && t.hostRules().Talk == town.TalkBuilding {
		return nil
	}
	d := t.townDescription()
	if d == nil {
		return t.fallbackRows()
	}
	if r := d.Room(t.roomName()); r != nil {
		if innPage(r) {
			return innRowTexts(t.innRows(true))
		}
		switch r.Page {
		case "shop", "world-map":
			return nil
		case "school":
			return t.shelfRows(TownSchool)
		}
	}
	return t.squareRows()
}

// townHints are the text a square hint row shows and its count, by the count
// the hotspot names.
var townHints = map[string]struct {
	form  string
	count func(*Town) int
}{
	"tavern-offers": {"%d with something to say", func(t *Town) int { return countOffering(t.Offers(TownTavern)) }},
	"shop-offers":   {"%d on the shelf", func(t *Town) int { return len(t.Offers(TownShop)) }},
	"school-offers": {"%d on the board", func(t *Town) int { return len(t.Offers(TownSchool)) }},
	"missions":      {"%d mission(s) available", func(t *Town) int { return len(t.Available()) }},
}

func (t *townScreen) squareRows() []ui.TownRow {
	s := t.squareView()
	if s == nil {
		return nil
	}
	var rows []ui.TownRow
	for i := 0; ; i++ {
		h := s.HotspotForRow(i)
		if h == nil {
			return rows
		}
		label := h.RowText
		if label == "" {
			label = townRowText[h.Name]
		}
		if t.hostRules().Rows == town.RowsChapterHints {
			hint := ""
			if row, ok := townHints[h.Hint]; ok {
				hint = fmt.Sprintf(row.form, row.count(t.sess.Town))
			}
			label = fmt.Sprintf("%-8s  %s", label, hint)
		}
		rows = append(rows, ui.TownRow{Text: label, Choosable: true})
	}
}

func (t *townScreen) fallbackRows() []ui.TownRow {
	c := t.state()
	if c == nil || c.current.kind != placeTown {
		return nil
	}
	gates := ui.TownRow{Text: "GATES", Choosable: c.gateOpen()}
	if t.roomName() != "inn" {
		return []ui.TownRow{{Text: "TAVERN", Choosable: true}, gates}
	}
	return append(innRowTexts(t.innRows(false)), gates)
}

func (t *townScreen) Choose(i int) ui.TownAction {
	if t.campaignTown().talking() && t.hostRules().Talk == town.TalkBuilding {
		return t.AdvanceTownDialogue()
	}
	if c := t.state(); c != nil && c.innShown != nil && c.staleInnSeats(c.pageOptions()) {
		return ui.TownAction{}
	}
	d := t.townDescription()
	if d == nil {
		return t.chooseFallback(i)
	}
	room := t.roomName()
	if r := d.Room(room); r != nil {
		if innPage(r) {
			if !t.campaignTown().ready() {
				return ui.TownAction{}
			}
			rows := t.innRows(true)
			if i >= 0 && i < len(rows) && rows[i].Choosable && rows[i].seat != nil && r.Seats != nil && t.innProfile().rows.selects {
				t.selectSeat(t.scene(d, room), r.Seats, rows[i].index)
			}
			return t.innAct(rows, i)
		}
		if r.Page == "school" {
			return t.openBuildingDialogue(TownSchool, i)
		}
		return ui.TownAction{}
	}
	return t.chooseSquare(i)
}

func (t *townScreen) chooseFallback(i int) ui.TownAction {
	rows := t.Rows()
	if i < 0 || i >= len(rows) || !rows[i].Choosable {
		return ui.TownAction{}
	}
	c := t.state()
	if c == nil || c.current.kind != placeTown {
		return ui.TownAction{}
	}
	if i == len(rows)-1 {
		t.leaveTown()
		return ui.TownAction{}
	}
	if t.roomName() != "inn" {
		t.campaignTown().setRoom("inn")
		c.enterInn()
		return ui.TownAction{}
	}
	return t.innAct(t.innRows(false), i)
}

func (t *townScreen) Back() bool {
	if t.visit != nil && !t.campaignTown().talking() {
		return t.closeMissionShop()
	}
	if t.campaignTown().talking() {
		t.AdvanceTownDialogue()
		return true
	}
	if t.AtWorldMap() && t.opening != nil {
		// The game has not begun: Esc never leaves for the town. It
		// continues where that opens no mission by itself.
		if s := t.worldMapNow(); s != nil && (!s.scroll || s.scrollMap) {
			worldMapChoose(t.mapPage())
		}
		return true
	}
	// Esc does what Enter does on the map: it ends a running route (MENU-473,
	// R2-ENGINE-432). A map with a town behind it leaves for the square on an
	// idle Esc, which the original does not answer (DIV-6966).
	if t.AtWorldMap() && (t.worldMapNow().travelling() || t.mapPage().policy().Leave != "square") {
		worldMapChoose(t.mapPage())
		return true
	}
	room := t.roomName()
	if room == "square" || room == "" {
		return false
	}
	d := t.townDescription()
	if d == nil {
		if room == "inn" {
			t.campaignTown().setRoom("square")
			return true
		}
		return false
	}
	r := d.Room(room)
	if r == nil {
		return false
	}
	if r.Page == "world-map" && t.worldMap != nil && t.worldMap.returnMission != 0 {
		t.arriveWorldMap()
		return true
	}
	t.squareView().LeaveRoom(room)
	return true
}

func (t *townScreen) Header() string {
	if t.hostRules().Header == town.HeaderLocation {
		if t.inTown() {
			switch t.roomName() {
			case "inn":
				return t.hostRules().HeaderPrefix + ": tavern"
			case "shop":
				return t.hostRules().HeaderPrefix + ": shop"
			}
			return fmt.Sprintf("%s: town %d", t.hostRules().HeaderPrefix, t.campaignTown().townID())
		}
		return t.hostRules().HeaderPrefix + ": destinations"
	}
	ch := t.sess.Town.Chapter()
	where := "the town square"
	switch t.roomName() {
	case "gates":
		where = "the gates"
	case "shop":
		where = "the shop"
	case "school":
		where = "the school"
	case "tavern", "inn":
		where = "the tavern"
	case "talk":
		where = t.dialogueBuilding.String()
		if t.dialogueBuilding == TownTavern {
			where = fmt.Sprintf("the tavern - NPC %d", t.npc)
		}
	}
	if ch == 0 {
		return fmt.Sprintf("%s - the campaign offers nothing further", where)
	}
	return fmt.Sprintf("%s - chapter %d    [Esc: back]", where, ch)
}

func (t *townScreen) Footer() []string {
	if t.hostRules().Footer == town.FooterServices {
		var ids []int
		if s := t.state(); s != nil {
			for _, p := range slices.Concat(s.destinations(), []partyPlace{s.current}) {
				if p.kind == placeTown && p.id != 1 {
					ids = append(ids, p.id)
				}
			}
		}
		slices.Sort(ids)
		var out []string
		for _, id := range slices.Compact(ids) {
			out = append(out, fmt.Sprintf("Town %d services are unavailable.", id))
		}
		return out
	}
	party := t.nextParty()
	items, worn := 0, 0
	for _, m := range party {
		items += len(mapload.MemberCarriedItems(m, t.in.Table))
		wornItems := mapload.MemberItemEquipment(m, t.in.Table)
		for _, item := range sim.Worn(&wornItems, m.Positions...) {
			if !item.Empty() {
				worn++
			}
		}
	}
	out := []string{
		fmt.Sprintf("gold %d    party %d    carried %d items, %d worn",
			t.sess.Town.Gold(), len(party), items, worn),
		fmt.Sprintf("available %v    done %d", t.sess.Town.Available(), t.doneCount()),
	}
	return out
}

func (t *townScreen) viewScene(d *town.Description, room string) *town.Scene {
	if room == d.Square.Name && t.hostRules().Pages == town.PagesRetained {
		return t.squareView()
	}
	return t.scene(d, room)
}

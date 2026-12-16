package game

import (
	"image"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/render/text"
	"againrom/pkg/screenart"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// secondTownRooms binds the description's room names to the campaign's
// rooms, the room the SAV records.
var secondTownRooms = map[string]secondTownRoom{"square": secondTownSquare, "inn": secondTownInn, "shop": secondTownShop}

// townRowText is the list fallback's text for a square hotspot's row.
var townRowText = map[string]string{"inn": "TAVERN", "gate": "GATES",
	"girl1": "GIRL 1", "girl2": "GIRL 2", "guard": "GUARD", "dervish": "DERVISH",
	"innkeeper": "INNKEEPER", "shopkeeper": "SHOPKEEPER", "shop": "SHOP"}

// secondTownConditions answers the conditions the second game's town
// descriptions name.
var secondTownConditions = map[string]func(c *secondCampaign) bool{
	"gate-open": (*secondCampaign).gateOpen,
	"shelf-0":   func(c *secondCampaign) bool { return c.shop.category == 0 },
	"shelf-1":   func(c *secondCampaign) bool { return c.shop.category == 1 },
	"shelf-2":   func(c *secondCampaign) bool { return c.shop.category == 2 },
	"shelf-3":   func(c *secondCampaign) bool { return c.shop.category == 3 },
	// bank-770-set is the druid shop's fourth-category gate, Scenario query
	// 0x302 (R2-ENGINE-259).
	"bank-770-set": func(c *secondCampaign) bool { return c.bank[770] != 0 },
}

// secondTownValues answers the values the second game's town descriptions
// name: the stage is Scenario variable 0x300, bank slot 768 (R2-ENGINE-234).
var secondTownValues = map[string]func(c *secondCampaign) int{
	"stage": func(c *secondCampaign) int { return int(c.bank[768]) },
	"shelf": func(c *secondCampaign) int { return c.shop.category },
}

// secondGateText is the town text section the closed gate shows
// (R2-ENGINE-241).
const secondGateText = "plagatguard"

// secondInnExit is the list fallback's row that leaves the composed inn.
const secondInnExit = "EXIT"

// townSceneState is the composed town's presentation: its scenes and art,
// its room audio, the inn's seat selection and the action a hook left. It
// lives with the screen; the campaign state holds the room.
type townSceneState struct {
	scenes     map[string]*town.Scene
	art        map[string]*townRoomArt
	artBundles map[*town.Description]*townArtLoads

	seat       int
	seatFrames []int
	// seatHeld is the frame a selected hire seat draws on a paint whose step
	// moved its cursor on: the cursor from before the step (R2-ENGINE-686).
	seatHeld   int
	seatHeldOn bool
	// seatTicks counts the client ticks since the last frame of a seat grid
	// whose period is in ticks; seatPhase counts those frames. The selected
	// seat alone shows seatPhase.
	seatTicks, seatPhase int
	// patrons are the seated people the pages have shown, built on first
	// show.
	patrons   map[secondInnPatronKey]*secondInnPatron
	seatStamp time.Time
	innShown  bool
	// pointer is the last pointer update the shown room had; (-1,-1) off
	// the screen.
	pointer image.Point
	// held is the page plaque a left press holds, its index plus one; zero
	// while none is held.
	held int
	// leaveAsked is set once the press of Exit has requested the leave
	// sound, so the action that follows the release requests none.
	leaveAsked bool

	// hero is the shown member's face, composed again after a room entry.
	hero *secondHeroFace
}

// townRoomArt is one room's loaded art: its scene's and its page's.
type townRoomArt struct {
	scene *town.Art
	page  *screenart.Set
	err   error
	// shop is the shop page's pictures from page, made on first use.
	shop *ui.ShopScreenArt
}

func newTownSceneState(_ *FrontEnd) *townSceneState {
	return &townSceneState{scenes: map[string]*town.Scene{}, art: map[string]*townRoomArt{}, seat: -1, pointer: image.Pt(-1, -1)}
}

// composedTown answers the description of the current town when the
// install profile's catalog composes it under the second game's hook set. A
// town the catalog does not list keeps the row list.
func (t *townScreen) composedTown() (*town.Description, bool) {
	if t.composed == nil && t.hostRules().Pages == town.PagesEntry || !t.campaignTown().present() {
		return nil, false
	}
	d := t.townDescription()
	return d, d != nil
}

// roomName is the description's name of the campaign's current room.

func (t *townScreen) scene(d *town.Description, room string) *town.Scene {
	if t.composed == nil {
		t.composed = newTownSceneState(nil)
	}
	if t.hostRules().Pages == town.PagesRetained {
		if room == d.Square.Name && t.square != nil {
			return t.square
		}
		if room != d.Square.Name && t.pages[room] != nil {
			return t.pages[room]
		}
	}
	key := d.Town + "/" + room
	if s := t.composed.scenes[key]; s != nil && t.hostRules().Pages != town.PagesRetained {
		return s
	}
	s := town.NewScene(d, room, townSceneHost{t: t, room: room}, t.townProcess)
	if s != nil {
		t.bindRawDraws(s)
	}
	t.composed.scenes[key] = s
	if room == d.Square.Name {
		t.square = s
	} else {
		if t.pages == nil {
			t.pages = map[string]*town.Scene{}
		}
		t.pages[room] = s
	}
	return s
}

// roomArt loads a room's art once for the screen through the install's art
// library: the scene's, and for a room the page's own.
func (t *townScreen) roomArt(d *town.Description, room string) *townRoomArt {
	key := d.Town + "/" + room
	if a := t.composed.art[key]; a != nil {
		return a
	}
	a := t.screenArtBundle(d).room(room)
	t.composed.art[key] = a
	return a
}

// screenArtBundle is description d's art for the screen, built once.
func (t *townScreen) screenArtBundle(d *town.Description) *townArtLoads {
	if t.composed.artBundles == nil {
		t.composed.artBundles = map[*town.Description]*townArtLoads{}
	}
	bundle := t.composed.artBundles[d]
	if bundle == nil {
		bundle = newTownArtLoads(d, t.in.Archives.artSource())
		t.composed.artBundles[d] = bundle
	}
	return bundle
}

// composedRoom answers the composed description and room shown now, and
// whether that room's art is loaded.
func (t *townScreen) composedRoom() (*town.Description, string, bool) {
	d, ok := t.composedTown()
	if !ok {
		return nil, "", false
	}
	room := t.displayRoom()
	return d, room, t.sceneArt(room) != nil
}

// roomActive runs the shown room's scene and pauses and hides every other.
func (t *townScreen) roomActive(active bool) {
	d, room, shown := t.composedRoom()
	t.arriveRoomTip(shown, room)
	for key, s := range t.composed.scenes {
		show := shown && key == d.Town+"/"+room
		if show {
			continue
		}
		s.SetActive(false, false)
	}
	if !shown {
		t.composed.innShown = false
		return
	}
	s := t.scene(d, room)
	if room != d.Square.Name && !s.Present() {
		// A room page is built afresh at each entry (R2-ENGINE-248).
		s.Reset()
	}
	s.SetActive(active, true)
	if r := d.Room(room); r != nil && r.Seats != nil {
		if s.Present() && !t.composed.innShown {
			t.enterSeats()
		}
		t.composed.innShown = s.Present()
	} else {
		t.composed.innShown = false
	}
}

// advanceRoom is one paint of the shown room's scene and its seats.
func (t *townScreen) advanceRoom() {
	d, room, ok := t.composedRoom()
	if !ok {
		return
	}
	s := t.scene(d, room)
	s.Advance()
	if r := d.Room(room); r != nil && r.Seats != nil && s.Active() {
		var frames []image.Image
		if list, _ := t.innPageSeats(); t.composed.seat >= 0 && t.composed.seat < len(list) && list[t.composed.seat].quest == nil {
			frames = t.innPatron(r, t.roomArt(d, room).page, list[t.composed.seat].word.npc).frames
		}
		t.advanceSeats(s, r.Seats, frames)
	}
}

// SelectTownSquare selects the seat of inn row i and requests the seat
// grid's selection sound.
func (t *townScreen) SelectTownSquare(i int) {
	d, room, ok := t.composedRoom()
	if !ok {
		return
	}
	r := d.Room(room)
	if seats, _ := t.innPageSeats(); r == nil || r.Seats == nil || i < 1 || i > len(seats) {
		return
	}
	t.selectSeat(t.scene(d, room), r.Seats, i-1)
}

func (t *townScreen) selectSeat(s *town.Scene, seats *town.SeatSpec, i int) {
	t.composed.seat, t.composed.seatHeldOn = i, false
	if seats.Select != "" {
		s.Sound(seats.Select)
	}
}

// enterSeats is the seat state a page entry sets: the first seat selected
// when the roster is not empty, every frame at zero (R2-ENGINE-247,
// R2-ENGINE-248).
func (t *townScreen) enterSeats() {
	c := t.state()
	c.enterInn()
	t.sess.addOfferIdentities(t.in.townInstall(), base.JoinInnEntry, c.innOptions())
	t.composed.patrons = nil
	t.composed.seat = -1
	// A quest card page opens with no card selected (owner observation).
	if seats, _ := t.innPageSeats(); len(seats) > 0 {
		t.composed.seat = t.innProfile().openSeat
	}
	t.composed.seatFrames, t.composed.seatHeldOn = nil, false
	t.composed.seatTicks, t.composed.seatPhase = 0, 0
	t.composed.seatStamp = t.sceneNow()
}

// TownSeatTick is one client tick of a seat clock whose period the room
// counts in ticks: the selected seat advances one frame every FrameTicks
// ticks while a room surface is shown, and the count restarts when none is.
func (t *townScreen) TownSeatTick(shown bool) {
	st := t.composed
	if st == nil {
		return
	}
	var seats *town.SeatSpec
	if d := t.townDescription(); d != nil && shown {
		seats = d.TickSeats()
	}
	if seats == nil {
		st.seatTicks, st.seatPhase = 0, 0
		return
	}
	if st.seatTicks++; st.seatTicks >= seats.FrameTicks {
		st.seatTicks = 0
		st.seatPhase++
	}
}

// TownSeatRestart starts the selected seat's frames and tick count again, as
// a press on a seat does.
func (t *townScreen) TownSeatRestart() {
	if st := t.composed; st != nil {
		st.seatTicks, st.seatPhase = 0, 0
	}
}

// townSeatPhase is the frame the selected seat of a tick-driven grid shows.
func (t *townScreen) townSeatPhase() int {
	if st := t.composed; st != nil {
		return st.seatPhase
	}
	return 0
}

// advanceSeats advances the selected seat's actor one frame once its period
// has passed; every other seat keeps its frame (R2-ENGINE-248). Seats on a
// scene clock count the period from that clock's stamp (R2-ENGINE-686).
func (t *townScreen) advanceSeats(s *town.Scene, seats *town.SeatSpec, frames []image.Image) {
	st := t.composed
	st.seatHeldOn = false
	if st.seat < 0 || len(frames) == 0 {
		return
	}
	now, last := t.sceneNow(), st.seatStamp
	if seats.Clock != "" {
		last = s.Clock(seats.Clock)
	}
	since, period := now.Sub(last), time.Duration(seats.FrameMS)*time.Millisecond
	if since < period || since == period && seats.Compare == "greater" {
		return
	}
	st.seatStamp = now
	if seats.Clock != "" {
		s.SetClock(seats.Clock, now)
	}
	for len(st.seatFrames) <= st.seat {
		st.seatFrames = append(st.seatFrames, 0)
	}
	if _, hires := t.innPageSeats(); seats.HireOrder == "draw-advance" && st.seat < hires {
		st.seatHeld, st.seatHeldOn = st.seatFrames[st.seat], true
	}
	st.seatFrames[st.seat] = (st.seatFrames[st.seat] + 1) % len(frames)
}

// seatFrame is the frame a seat's actor shows: its cursor, except a hire seat
// that draws before its step shows the cursor from before it.
func (t *townScreen) seatFrame(i int) int {
	if t.composed.seatHeldOn && i == t.composed.seat {
		return t.composed.seatHeld
	}
	if i < len(t.composed.seatFrames) {
		return t.composed.seatFrames[i]
	}
	return 0
}

// openTownText opens a town text section as the town dialogue; a missing
// section opens nothing.
func (t *townScreen) openTownText(key string) ui.TownAction {
	action, _ := t.startInnTalk(t.innProfile(), innTalkRequest{key: key, plain: true})
	return action
}

// roomPageView is a composed room as ui paints and hit-tests it.
type roomPageView struct {
	t    *townScreen
	d    *town.Description
	room string
}

func (v roomPageView) Size() image.Point { return v.t.viewScene(v.d, v.room).Size() }

// Paint draws the room: the square's layers, or a page's back layers, its
// seated speakers, its front layers and its buttons.
func (v roomPageView) Paint(dst *image.RGBA, groups ...string) {
	s := v.scene()
	if s == nil {
		return
	}
	if len(groups) > 0 {
		s.Paint(dst, groups[0])
		return
	}
	r := v.d.Room(v.room)
	if r == nil {
		s.Paint(dst, "")
		return
	}
	page := v.t.roomArt(v.d, v.room).page
	words, font := v.t.in.Words, v.t.in.Font.Value()
	p := v.page(r, page, words, font)
	p.Scene = v
	p.Pointer = ui.RoomPointer{At: v.t.composed.pointer, Hover: true, Cell: -1}
	if h := v.t.composed.held; h > 0 {
		p.Pointer.Press = ui.TownSurfaceControl{Kind: ui.TownSurfaceControlButton, Index: h - 1}
	}
	ui.DrawRoomPage(dst, p)
}

// TownSquarePress holds the shown page's plaque under p at a left press and
// lets it go at the release; a plaque that cannot act takes no press.
func (t *townScreen) TownSquarePress(p image.Point, down bool) {
	if t == nil || t.composed == nil {
		return
	}
	t.composed.held = 0
	if down {
		t.composed.leaveAsked = false
	}
	d, room, ok := t.composedRoom()
	if !down || !ok || !t.AtTownSquare() {
		return
	}
	r := d.Room(room)
	if r == nil || r.Page == "shop" {
		return
	}
	v := t.roomView(room)
	c, hit := v.ControlAt(p)
	if !hit {
		return
	}
	_, _, targets := v.controls(r)
	for i, target := range targets {
		if !target.Disabled && target.Square == c {
			t.composed.held = i + 1
			if verb, _ := innButtonVerb(t.pageRoom(r).Buttons[i].Name); verb == innExit && t.innProfile().leaveScene {
				t.raiseShownRoomEvent(roomEventLeave)
				t.composed.leaveAsked = true
			}
			return
		}
	}
}

// engineWord is an engine word in the install's code page, the form a button
// font draws; the install encoding Words.TavernSleep already uses.
func (in *InstallResources) engineWord(word string) string {
	selector := 0
	if f := in.Font.Value(); f != nil {
		selector = f.Selector
	}
	return encodeEngineWord(in.Words.Engine.Text(word), selector)
}

// roomButtonStyle is the description's room button style in the generator
// font it names; nil when the description names none.
func (in *InstallResources) roomButtonStyle(d *town.Description) *ui.RoomButtonStyle {
	if d == nil || d.RoomButtons == nil {
		return nil
	}
	b := d.RoomButtons
	s := &ui.RoomButtonStyle{Ink: ui.GeneratorInk(b.Ink).RGBA(), Hover: ui.GeneratorInk(b.HoverInk).RGBA(), Lit: b.Lit,
		LabelShift: b.LabelShift.Pt(), ValueShift: b.ValueShift.Pt()}
	for _, i := range b.OneLine {
		if i >= 0 && i < len(s.OneLine) {
			s.OneLine[i] = true
		}
	}
	if a := in.ChargenAssets; a != nil && a.Presentation != nil {
		s.Font = a.Presentation.Font
		if b.Font == "name" {
			s.Font = a.Presentation.NameFont
		}
	}
	return s
}

// secondInnHiredMark is the inn page's main-text key of the hired mark
// (R2-ENGINE-497).
const secondInnHiredMark = 257

// page is the inn page as the room's data and the inn profile lay it out:
// the buttons, each seat's back and input from the profile's seat source,
// the profile's mark in its font and placement, and the selected seat's
// person.
func (v roomPageView) page(r *town.RoomSpec, page *screenart.Set, words ui.Words, font *text.Font) ui.RoomPage {
	p := v.t.innProfile()
	list, hires, targets := v.controls(r)
	r = v.t.pageRoom(r)
	content := roomPageContents{font: p.pageFont(v.t.in, font), style: v.t.in.roomButtonStyle(v.d), appearance: p.markAppearance}
	content.targets = targets
	hireSeat, hired := v.hireSeat()
	for _, b := range r.Buttons {
		rb := ui.RoomButton{Rect: b.Rect.Rectangle(), Off: page.Picture(b.Off), Caption: v.t.in.roomButtonCaption(v.t.questListButton(b), hireSeat, hired)}
		if b.On != "" {
			rb.On = page.Picture(b.On)
		}
		content.buttons = append(content.buttons, rb)
	}
	if r.Seats == nil {
		return buildRoomPage(r, page.Picture, 0, 0, content)
	}
	content.hired = mainWord(&words, p.mark, false)
	content.seats, content.person = p.pageSeats(v, r, page, list, hires, content.font)
	return buildRoomPage(r, page.Picture, len(list), hires, content)
}

// campaignSeats are the campaign seats' inputs: each person's frame, and
// the hired mark over a hire actor whose copied word has the high bit. No
// hire actor is drawn while no seat is selected (R2-ENGINE-497, DIV-2964).
func (v roomPageView) campaignSeats(r *town.RoomSpec, page *screenart.Set, list []innSeat, hires int) []roomSeatInput {
	c := v.t.state()
	var seats []roomSeatInput
	for i, o := range list {
		s := roomSeatInput{}
		if i < hires && v.t.composed.seat < 0 {
			s.hidden = true
		} else {
			s.frames, s.frame = v.t.innPatron(r, page, o.word.npc).frames, v.t.seatFrame(i)
			s.hired = i < hires && c.hired(o.word.npc)
		}
		seats = append(seats, s)
	}
	return seats
}

// hireSeat reports whether the selected seat is a hire actor's and whether
// its copied word has the high bit (R2-ENGINE-246).
func (v roomPageView) hireSeat() (hire, hired bool) {
	list, hires := v.t.innPageSeats()
	seat := v.t.composed.seat
	if seat < 0 || seat >= hires {
		return false, false
	}
	return true, v.t.state().hired(list[seat].word.npc)
}

// ControlAt answers what a click at p reaches: on the square a hotspot's row
// or the menu; on a page a seat to select, or the row its talk or exit button
// acts on.
func (v roomPageView) ControlAt(p image.Point) (ui.TownSquareControl, bool) {
	r := v.d.Room(v.room)
	if r == nil {
		h := v.t.viewScene(v.d, v.room).HotspotAt(p)
		switch {
		case h == nil:
			return ui.TownSquareControl{}, false
		case h.Row != nil:
			return ui.TownSquareControl{Kind: ui.TownSquareControlDoor, Door: *h.Row}, true
		case town.Menu(h.Click) != "":
			return ui.TownSquareControl{Kind: ui.TownSquareControlMenu}, true
		}
		return ui.TownSquareControl{}, false
	}
	if r.Page == "shop" {
		return ui.TownSquareControl{}, false
	}
	list, hires, targets := v.controls(r)
	content := roomPageContents{targets: targets}
	page := buildRoomPage(v.t.pageRoom(r), nil, len(list), hires, content)
	c, hit := page.ControlAt(p)
	return c.Square, hit
}

func (v roomPageView) controls(r *town.RoomSpec) ([]innSeat, int, []ui.RoomControl) {
	list, hires := v.t.innPageSeats()
	// A profile that lists an exit row exits on the row list's last row.
	exitRow := len(list) + len(v.t.innMapChoiceRows()) + 1
	if v.t.innProfile().rows.exit != "" {
		exitRow = len(v.t.innRows(true)) - 1
	}
	var targets []ui.RoomControl
	for i, b := range v.t.pageRoom(r).Buttons {
		target, acts := innControl(v.t.innProfile(), v.t.sess.Town, list, v.t.composed.seat, exitRow, b.Name, i)
		targets = append(targets, ui.RoomControl{Square: target, Disabled: !acts})
	}
	return list, hires, targets
}

// SeatHoverAt is the page seat under p and its hover lines, from the page
// Paint draws.
func (v roomPageView) SeatHoverAt(p image.Point) (int, []string) {
	r := v.d.Room(v.room)
	if r == nil {
		return -1, nil
	}
	page := v.page(r, v.t.roomArt(v.d, v.room).page, v.t.in.Words, v.t.in.Font.Value())
	i := page.SeatAt(p)
	if i < 0 {
		return -1, nil
	}
	return i, page.Seats[i].Hover
}

// TipAt answers the square hotspot's tip slot; a page has no hover tips.
func (v roomPageView) TipAt(p image.Point) (int, bool) {
	if v.d.Room(v.room) != nil {
		return 0, false
	}
	h := v.t.viewScene(v.d, v.room).HotspotAt(p)
	if h == nil {
		return 0, false
	}
	return h.TipSlot()
}

// sceneDialogue opens a town text section in place, as a click on a person
// of the square does (R2-ENGINE-234).

// roomPlayer is the room's audio scope, built for the room on first use and
// replaced when another room plays.

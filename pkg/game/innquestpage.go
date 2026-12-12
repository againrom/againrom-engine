package game

import (
	"fmt"
	"image"
	"strings"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The map Inn page's main text rows: quest kind k's card line is row
// mainSlotQuestCard+k-1, the 25 map regions run west to east and north to
// south from mainSlotQuestRegion, the map's QUESTS panel title is
// mainSlotQuestPanel and the GIVEN mark is mainSlotQuestGiven.
const (
	mainSlotQuestCard   = 285
	mainSlotQuestRegion = 317
	mainSlotQuestPanel  = 342
	mainSlotQuestGiven  = 344
	questRegionSide     = 5
)

// questPage reports whether the shown inn page is a session map's Inn: its
// seats are the Inn's quest cards for the visitor.
func (t *townScreen) questPage() bool { return t != nil && t.visit != nil && t.visit.quests }

// pageRoom is room r as the page shows it now: only the buttons whose
// condition holds, and on a map Inn's page the quest card grid as its seats.
func (t *townScreen) pageRoom(r *town.RoomSpec) *town.RoomSpec {
	if r == nil {
		return nil
	}
	out := *r
	out.Buttons = nil
	for _, b := range r.Buttons {
		if b.If == "" || t.sceneCondition(b.If) {
			out.Buttons = append(out.Buttons, b)
		}
	}
	if t.questPage() && r.QuestSeats != nil {
		out.Seats = r.QuestSeats
	}
	return &out
}

// questAction is Get and About quest on the selected card. Get marks the
// card GIVEN, takes the mark off a card that has it and moves it from any
// other; on the held quest's card it takes the mark off and puts it back
// (R2-ENGINE-3731). About quest shows the kind's description.
func (t *townScreen) questAction(seat *innSeat, verb innVerb) ui.TownAction {
	v := t.visit
	if !t.questPage() || seat == nil || seat.quest == nil {
		return ui.TownAction{}
	}
	if verb == innAbout {
		v.about = questAbout(v.questText, seat.quest.Kind)
		return ui.TownAction{}
	}
	if _, held := v.building.InnHeld(v.live.world); held {
		v.giveUp = !v.giveUp
		return ui.TownAction{}
	}
	if v.given == seat.index {
		v.given = -1
	} else {
		v.given = seat.index
	}
	return ui.TownAction{}
}

// TownBox is the About quest box's text over a map Inn's page.
func (t *townScreen) TownBox() string {
	if !t.questPage() {
		return ""
	}
	return t.visit.about
}

// CloseTownBox closes the About quest box; the page stays as it was.
func (t *townScreen) CloseTownBox() {
	if t.questPage() {
		t.visit.about = ""
	}
}

// showTakenQuests sets the map's QUESTS panel to the visitor's open quests
// of every Inn, each by its card line (main text row mainSlotQuestPanel
// heads it).
func (t *townScreen) showTakenQuests() {
	v := t.visit
	if v.live.view == nil {
		return
	}
	owner, live := v.owner, v.live
	live.view.SetQuestFeed(func() {
		w := live.world
		var lines []string
		for _, o := range (sim.BuildingVisit{}).InnOpenQuests(w, owner) {
			if s := t.questCardText(w, o); s != "" {
				lines = append(lines, s)
			}
		}
		live.view.SetQuests(mainWord(&t.in.Words, mainSlotQuestPanel, false), lines)
		t.announceSettled(live, owner)
	})
}

// announceSettled posts the completed or failed line once for each quest of
// owner that has settled; a quest the Inn has paid or cleared is forgotten.
func (t *townScreen) announceSettled(live *mapWorld, owner uint32) {
	now := make(map[[4]uint32]bool)
	for _, o := range (sim.BuildingVisit{}).InnSettled(live.world, owner) {
		key := [4]uint32{uint32(o.Kind), o.Subject, o.Target, o.Giver}
		now[key] = true
		if live.questTold[key] {
			continue
		}
		line := t.in.Words.QuestDone
		if o.Failed {
			line = t.in.Words.QuestFailed
		}
		if line != "" {
			live.view.PostMessage(line, ui.MessageWhite, 30*time.Second)
		}
	}
	live.questTold = now
}

// handInQuest pays the finished quest the entering hero holds at this Inn
// and posts the reward line, then lets the Inn offer again. It runs before
// the page reads the hero's pack.
func (t *townScreen) handInQuest(mw *mapWorld, hero sim.EntityID, owner uint32) {
	b := sim.BuildingVisit{Entity: hero, Structure: mw.shop.structure, Class: mw.shop.class, Town: mw.shop.town}
	b.OpenInn(mw.world, mw.innPrivilege(owner))
	paid, ok := b.InnHandIn(mw.world)
	if !ok {
		return
	}
	mw.refreshPack()
	mw.push()
	if line := t.in.Words.QuestReward; line != "" && mw.view != nil && (paid.Gold != 0 || paid.Experience != 0 || paid.Items != 0) {
		mw.view.PostMessage(fmt.Sprintf(line, paid.Gold, paid.Experience, paid.Items), ui.MessageWhite, 30*time.Second)
	}
}

// innPrivilege is the owner's cheat privilege byte the Inn's reward gate
// reads.
func (mw *mapWorld) innPrivilege(owner uint32) byte {
	if owner < uint32(len(mw.cheats.privilege)) {
		return mw.cheats.privilege[owner]
	}
	return 0
}

// questAbout is part 1 of quest.txt section questN, the kind's description.
func questAbout(src lineText, kind uint8) string {
	body, ok := src.sectionText(fmt.Sprintf("quest%d", kind))
	if !ok {
		return ""
	}
	if at := strings.Index(body, "<part=1>"); at >= 0 {
		body = body[at+len("<part=1>"):]
	}
	if end := strings.Index(body, "<part="); end >= 0 {
		body = body[:end]
	}
	return strings.TrimSpace(body)
}

// takeMarkedQuest sends the page's one request as the page closes: the
// marked card's offer key, or the give-up request when the held quest's mark
// was taken off (R2-ENGINE-3731, R2-ENGINE-1912). A taken quest posts the
// accepted line.
func (t *townScreen) takeMarkedQuest() {
	if !t.questPage() {
		return
	}
	v := t.visit
	var request uint32
	switch {
	case v.giveUp:
		request = sim.InnGiveUp
	case v.given >= 0:
		seats := t.questSeats()
		if v.given >= len(seats) {
			return
		}
		request = seats[v.given].quest.Request
	default:
		return
	}
	if !v.building.ChooseInn(v.live.world, request) {
		return
	}
	v.live.refreshPack()
	v.live.push()
	v.live.mission.buildings.dealt(v.live)
	t.showTakenQuests()
	if line := t.in.Words.QuestAccepted; request != sim.InnGiveUp && line != "" && v.live.view != nil {
		v.live.view.PostMessage(line, ui.MessageWhite, 30*time.Second)
	}
}

// questTarget is the unit class an offer names and the cell its unit stands
// on; a hunt names a class and no cell.
func (t *townScreen) questTarget(w *sim.World, o sim.InnOption) (class int32, at image.Point, placed bool) {
	switch o.Kind {
	case 2:
		return int32(o.Subject), image.Point{}, false
	case 1, 4:
		e, ok := w.Entity(sim.EntityID(o.Subject))
		if !ok {
			return -1, image.Point{}, false
		}
		return e.Class, image.Pt(int(e.X), int(e.Y)), o.Kind == 1
	}
	return -1, image.Point{}, false
}

// questRegion is the main text name of the fifth of the map cell at stands
// in, west to east and north to south.
func (t *townScreen) questRegion(w *sim.World, at image.Point) string {
	b := w.Bounds()
	if b.Width <= 0 || b.Height <= 0 {
		return ""
	}
	col := min(max(at.X*questRegionSide/int(b.Width), 0), questRegionSide-1)
	row := min(max(at.Y*questRegionSide/int(b.Height), 0), questRegionSide-1)
	return mainWord(&t.in.Words, mainSlotQuestRegion+row*questRegionSide+col, false)
}

// questLandmark is the building name of the structure nearest to at.
func (t *townScreen) questLandmark(w *sim.World, at image.Point) string {
	best, name := -1, ""
	for _, s := range w.Structures() {
		_, n, ok := mapload.BuildingName(t.in.Table, uint32(s.Kind))
		if !ok || n == "" {
			continue
		}
		dx, dy := int(s.Col)-at.X, int(s.Row)-at.Y
		if d := dx*dx + dy*dy; best < 0 || d < best {
			best, name = d, n
		}
	}
	return name
}

// questCardText is an offer's card line, main text row 284+kind formatted
// as the owner's pictures show it: a unit's name carries its count.
func (t *townScreen) questCardText(w *sim.World, o sim.InnOption) string {
	format := mainWord(&t.in.Words, mainSlotQuestCard+int(o.Kind)-1, false)
	if format == "" {
		return ""
	}
	class, at, placed := t.questTarget(w, o)
	name, _ := ui.DisplayName(ui.InspectionUnit, "", int(class), &t.in.Words)
	name = fmt.Sprintf("%s(%d)", name, max(o.Count, 1))
	switch o.Kind {
	case 1:
		if !placed {
			return ""
		}
		return fmt.Sprintf(format, name, t.questRegion(w, at), t.questLandmark(w, at))
	case 2:
		return fmt.Sprintf(format, o.Count, name)
	case 4, 5:
		return fmt.Sprintf(format, t.questRegion(w, image.Pt(int(o.Col), int(o.Row))))
	case 6:
		return fmt.Sprintf(format, 0, 0, t.questRegion(w, image.Pt(int(o.Col), int(o.Row))))
	}
	return format
}

// questPage is the map Inn's page: each card's back and its kind's picture,
// the GIVEN mark on the marked card, and the selected card's line on the
// card board and its target's portrait in the figure frame.
func (v roomPageView) questPage(r *town.RoomSpec, page *screenart.Set, list []innSeat, words ui.Words, content roomPageContents) ui.RoomPage {
	t := v.t
	for _, b := range r.Buttons {
		rb := ui.RoomButton{Rect: b.Rect.Rectangle(), Off: page.Picture(b.Off), Caption: t.in.roomButtonCaption(b, false, false)}
		if b.On != "" {
			rb.On = page.Picture(b.On)
		}
		content.buttons = append(content.buttons, rb)
	}
	// The GIVEN mark and the selected card's line draw in the card font.
	content.font = t.in.missionCardFont()
	content.hired = mainWord(&words, mainSlotQuestGiven, false)
	content.appearance = &town.SeatAppearance{Captions: []town.SeatCaption{{Value: "hired", Place: int(ui.RoomCaptionMark)}}}
	icons := page.Pictures("quest")
	w := t.visit.live.world
	_, held := t.visit.building.InnHeld(t.visit.live.world)
	for i, s := range list {
		in := roomSeatInput{hired: i == t.visit.given || held && !t.visit.giveUp}
		if k := int(s.quest.Kind) - 1; k >= 0 && k < len(icons) && icons[k] != nil {
			in.frames = []image.Image{icons[k]}
		}
		content.seats = append(content.seats, in)
	}
	if seat := t.composed.seat; seat >= 0 && seat < len(list) {
		o := *list[seat].quest
		font := content.font
		if font == nil {
			font = t.in.tipFont()
		}
		if font == nil {
			font = t.in.Font.Value()
		}
		var portrait *image.RGBA
		if t.in.Units != nil {
			class, _, _ := t.questTarget(w, o)
			if class < 0 {
				content.person = placeNotePerson(r.Seats, v.Size(), font, t.questCardText(w, o), nil)
				return buildRoomPage(r, page.Picture, len(list), 0, content)
			}
			var src entrySource
			if t.in.Archives != nil {
				src = t.in.Archives.Containers
			}
			portrait = classPortrait(src, t.in.Units.Classes[class], 0, make(map[string]*image.RGBA))
		}
		content.person = placeNotePerson(r.Seats, v.Size(), font, t.questCardText(w, o), portrait)
	}
	return buildRoomPage(r, page.Picture, len(list), 0, content)
}

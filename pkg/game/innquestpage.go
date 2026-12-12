package game

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
	"time"

	"againrom/pkg/mapload"
	"againrom/pkg/render/text"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The map Inn page's main text rows: quest kind k's card line is row
// mainSlotQuestCard+k-1, the 25 map regions run west to east and north to
// south from mainSlotQuestRegion, and the GIVEN mark is mainSlotQuestGiven.
const (
	mainSlotQuestCard   = 285
	mainSlotQuestRegion = 317
	mainSlotQuestGiven  = 344
	questRegionSide     = 5
)

// questPage reports whether the shown inn page is a session map's Inn: its
// seats are the Inn's quest cards for the visitor.
func (t *townScreen) questPage() bool { return t != nil && t.visit != nil && t.visit.quests }

// questSeats are the cards of the Inn's list for the visitor: the held quest
// alone while the visitor holds one of this Inn, else the offers in list
// order (R2-ENGINE-2341: no list is built while a quest of the Inn is open).
func (t *townScreen) questSeats() []innSeat {
	v := t.visit
	w := v.live.world
	if held, ok := v.building.InnHeld(w); ok {
		return []innSeat{{quest: &held}}
	}
	var out []innSeat
	for _, o := range v.building.InnOptions(w) {
		if o.Kind != 0 {
			o := o
			out = append(out, innSeat{index: len(out), quest: &o})
		}
	}
	return out
}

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
		t.tip = roomTip{of: t.state(), room: t.roomName(), text: questAbout(v.questText, seat.quest.Kind), revision: t.tip.revision + 1}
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
	if line := t.in.Words.QuestAccepted; request != sim.InnGiveUp && line != "" && v.live.view != nil {
		v.live.view.PostMessage(line, ui.MessageWhite, 30*time.Second)
	}
}

// questTarget is the unit class an offer names and the cell its unit stands
// on; a hunt names a class and no cell.
func (t *townScreen) questTarget(o sim.InnOption) (class int32, at image.Point, placed bool) {
	if o.Kind != 1 {
		return int32(o.Subject), image.Point{}, false
	}
	e, ok := t.visit.live.world.Entity(sim.EntityID(o.Subject))
	if !ok {
		return 0, image.Point{}, false
	}
	return e.Class, image.Pt(int(e.X), int(e.Y)), true
}

// questRegion is the main text name of the fifth of the map cell at stands
// in, west to east and north to south.
func (t *townScreen) questRegion(at image.Point) string {
	b := t.visit.live.world.Bounds()
	if b.Width <= 0 || b.Height <= 0 {
		return ""
	}
	col := min(max(at.X*questRegionSide/int(b.Width), 0), questRegionSide-1)
	row := min(max(at.Y*questRegionSide/int(b.Height), 0), questRegionSide-1)
	return mainWord(&t.in.Words, mainSlotQuestRegion+row*questRegionSide+col, false)
}

// questLandmark is the building name of the structure nearest to at.
func (t *townScreen) questLandmark(at image.Point) string {
	best, name := -1, ""
	for _, s := range t.visit.live.world.Structures() {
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
func (t *townScreen) questCardText(o sim.InnOption) string {
	format := mainWord(&t.in.Words, mainSlotQuestCard+int(o.Kind)-1, false)
	if format == "" {
		return ""
	}
	class, at, placed := t.questTarget(o)
	name, _ := ui.DisplayName(ui.InspectionUnit, "", int(class), &t.in.Words)
	name = fmt.Sprintf("%s(%d)", name, max(o.Count, 1))
	switch o.Kind {
	case 1:
		if !placed {
			return ""
		}
		return fmt.Sprintf(format, name, t.questRegion(at), t.questLandmark(at))
	case 2:
		return fmt.Sprintf(format, o.Count, name)
	case 4, 5:
		return fmt.Sprintf(format, t.questRegion(image.Pt(int(o.Col), int(o.Row))))
	case 6:
		return fmt.Sprintf(format, 0, 0, t.questRegion(image.Pt(int(o.Col), int(o.Row))))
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
	content.hired = mainWord(&words, mainSlotQuestGiven, false)
	content.appearance = &town.SeatAppearance{Captions: []town.SeatCaption{{Value: "hired", Place: int(ui.RoomCaptionMark)}}}
	icons := page.Pictures("quest")
	_, held := t.visit.building.InnHeld(t.visit.live.world)
	for i, s := range list {
		in := roomSeatInput{hired: i == t.visit.given || held && !t.visit.giveUp}
		if k := int(s.quest.Kind) - 1; k >= 0 && k < len(icons) && icons[k] != nil {
			in.frames = []image.Image{icons[k]}
		}
		content.seats = append(content.seats, in)
	}
	if seat := t.composed.seat; seat >= 0 && seat < len(list) && r.Seats != nil {
		content.person = t.questPerson(r.Seats, *list[seat].quest, v.Size())
	}
	return buildRoomPage(r, page.Picture, len(list), 0, content)
}

// questPerson draws the selected card's line on the card board and its
// target's portrait in the figure frame, over a page-sized picture.
func (t *townScreen) questPerson(s *town.SeatSpec, o sim.InnOption, size image.Point) ui.RoomPerson {
	canvas := image.NewRGBA(image.Rectangle{Max: size})
	if c := s.Card; c != nil {
		font := t.in.tipFont()
		if font == nil {
			font = t.in.Font.Value()
		}
		if font != nil {
			box := c.Rect.Rectangle()
			at := box.Min.Add(c.Offset.Pt())
			width := box.Dx() - 2*c.Offset.Pt().X
			for _, line := range wrapQuestLine(font, t.questCardText(o), width) {
				font.Draw(canvas, line, at.X, at.Y, ui.TownRoomText)
				at.Y += font.Height()
			}
		}
	}
	if f := s.Figure; f != nil && t.in.Units != nil {
		class, _, _ := t.questTarget(o)
		var src entrySource
		if t.in.Archives != nil {
			src = t.in.Archives.Containers
		}
		if pic := classPortrait(src, t.in.Units.Classes[class], 0, make(map[string]*image.RGBA)); pic != nil {
			box := f.Rect.Rectangle()
			fig := ui.RoomFigure{Rect: box, Offset: f.Offset.Pt(), Centre: f.Centre}
			at := fig.Origin(pic.Bounds().Size())
			dst := image.Rectangle{Min: at, Max: at.Add(pic.Bounds().Size())}.Intersect(box)
			draw.Draw(canvas, dst, pic, pic.Bounds().Min.Add(dst.Min.Sub(at)), draw.Over)
		}
	}
	return ui.RoomPerson{Picture: canvas}
}

// wrapQuestLine breaks s at spaces into lines no wider than width.
func wrapQuestLine(f *text.Font, s string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if line != "" && f.Advance(next) > width {
			lines = append(lines, line)
			next = word
		}
		line = next
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

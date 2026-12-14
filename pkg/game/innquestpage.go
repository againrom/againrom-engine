package game

import (
	"fmt"
	"image"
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
// south from mainSlotQuestRegion, the map's QUESTS panel title is
// mainSlotQuestPanel and the GIVEN mark is mainSlotQuestGiven.
const (
	mainSlotQuestCard   = 285
	mainSlotQuestRegion = 317
	mainSlotQuestPanel  = 342
	mainSlotQuestGiven  = 344
	questRegionSide     = 5
)

// questPage reports whether the shown inn page is a map Inn's whose profile
// seats the Inn's quest cards for the visitor.
func (t *townScreen) questPage() bool {
	return t != nil && t.visit != nil && t.innProfile().questBoard
}

// pageRoom is room r as the page shows it now: only the buttons whose
// condition holds, and on a quest card page the quest card grid as its seats.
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
		if t.rewardPage() {
			grid := *r.QuestSeats
			grid.Columns, grid.Rows = rewardColumns, (grid.Columns*grid.Rows+rewardColumns-1)/rewardColumns
			out.Seats = &grid
		}
	}
	return &out
}

// rewardCaptions are the main text rows the page's Get and About quest
// plaques take while it shows a reward list: Select and About award
// (R2-ENGINE-3931).
var rewardCaptions = map[int]int{351: 356, 352: 357}

// questListButton is plaque b as the page's state shows it: the quest
// captions over offers, the award captions over a reward list, none over an
// empty page. Only the caption follows the state; the plaque keeps its look.
func (t *townScreen) questListButton(b town.ButtonSpec) town.ButtonSpec {
	if !t.questPage() || b.Caption == nil {
		return b
	}
	to, ok := rewardCaptions[*b.Caption]
	if !ok {
		return b
	}
	switch {
	case t.rewardPage():
		b.Caption = &to
	case len(t.questSeats()) == 0:
		b.Caption = nil
	}
	return b
}

// rewardColumns is the reward list's cells per row; the list takes the quest
// cards' first cell and steps (R2-ENGINE-3855; DIV-5310 for the place).
const rewardColumns = 3

// questAction is Get and About quest on the selected card. Get marks the
// card GIVEN, takes the mark off a card that has it and moves it from any
// other; on the held quest's card it takes the mark off and puts it back
// (R2-ENGINE-3731). About quest shows the kind's description.
func (t *townScreen) questAction(seat *innSeat, verb innVerb) ui.TownAction {
	v := t.visit
	if v == nil || seat == nil || seat.quest == nil {
		return ui.TownAction{}
	}
	if verb == innAbout {
		v.about = questAbout(v.questText, seat.quest.Key)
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

// TownBox is the About quest box's text over a map Inn's page; About quest
// on a quest card alone sets it.
func (t *townScreen) TownBox() string {
	if t == nil || t.visit == nil {
		return ""
	}
	return t.visit.about
}

// CloseTownBox closes the About quest box; the page stays as it was.
func (t *townScreen) CloseTownBox() {
	if t != nil && t.visit != nil {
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

// openQuestInn runs the Inn's entry for the entering hero before the page
// reads the Inn's list: a finished quest of this Inn builds its reward list,
// else the Inn builds its offers (R2-ENGINE-536, R2-ENGINE-2342).
func (t *townScreen) openQuestInn(mw *mapWorld, hero sim.EntityID, owner uint32) {
	b := sim.BuildingVisit{Entity: hero, Structure: mw.shop.structure, Class: mw.shop.class, Town: mw.shop.town}
	b.OpenInn(mw.world, mw.innPrivilege(owner))
}

// rewardLine is the reward line for the one entry o of a reward list.
func (t *townScreen) rewardLine(o sim.InnOption) string {
	var gold, experience, items int32
	switch o.Key {
	case "treasuremoney":
		gold = o.Amount
	case "treasurexp":
		experience = o.Amount
	default:
		items = 1
	}
	if t.in.Words.QuestReward == "" {
		return ""
	}
	return fmt.Sprintf(t.in.Words.QuestReward, gold, experience, items)
}

// innPrivilege is the owner's cheat privilege byte the Inn's reward gate
// reads.
func (mw *mapWorld) innPrivilege(owner uint32) byte {
	if owner < uint32(len(mw.cheats.privilege)) {
		return mw.cheats.privilege[owner]
	}
	return 0
}

// questAbout is part 1 of quest.txt section key: questN, a quest kind's
// description, or a reward entry's treasure section (R2-ENGINE-3855,
// R2-ENGINE-3856). A key the file lacks shows no box.
func questAbout(src lineText, key string) string {
	body, ok := src.sectionText(key)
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
// marked card's offer key or reward index, or the give-up request when the
// held quest's mark was taken off (R2-ENGINE-3731, R2-ENGINE-1912,
// R2-ENGINE-3855). With no card marked it sends none, so a reward list and
// its finished quest stay for the next visit. A taken quest posts the
// accepted line, a taken reward the reward line.
func (t *townScreen) takeMarkedQuest() {
	if !t.questPage() {
		return
	}
	v := t.visit
	var request uint32
	var chosen sim.InnOption
	switch {
	case v.giveUp:
		request = sim.InnGiveUp
	case v.given >= 0:
		seats := t.questSeats()
		if v.given >= len(seats) {
			return
		}
		chosen = *seats[v.given].quest
		request = chosen.Request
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
	line := t.in.Words.QuestAccepted
	if request == sim.InnGiveUp {
		line = ""
	} else if chosen.Kind == 0 {
		line = t.rewardLine(chosen)
	}
	if line != "" && v.live.view != nil {
		v.live.view.PostMessage(line, ui.MessageWhite, 30*time.Second)
	}
}

// questTarget is the unit class an offer names, the picture level of its unit
// (zero when it states none) and the cell its unit stands
// on; a hunt names a class and no cell.
func (t *townScreen) questTarget(w *sim.World, o sim.InnOption) (class int32, tier int, at image.Point, placed bool) {
	card, _ := sim.InnCardOf(o.Kind)
	switch card.Target {
	case sim.InnTargetClass:
		return o.Class, 0, image.Point{}, false
	case sim.InnTargetUnit, sim.InnTargetUnitClass:
		e, ok := w.Entity(sim.EntityID(o.Subject))
		if !ok {
			return -1, 0, image.Point{}, false
		}
		return e.Class, t.unitTier(e.ID), image.Pt(int(e.X), int(e.Y)), card.Target == sim.InnTargetUnit
	case sim.InnTargetGroup:
		var sum image.Point
		n := 0
		class = -1
		first := sim.EntityID(0)
		for _, e := range w.Entities() {
			if e.Owner == o.Party && e.Group == o.Subject && e.Alive() {
				if n == 0 {
					class, first = e.Class, e.ID
				}
				sum, n = sum.Add(image.Pt(int(e.X), int(e.Y))), n+1
			}
		}
		if n == 0 {
			return -1, 0, image.Point{}, false
		}
		return class, t.unitTier(first), sum.Div(n), true
	case sim.InnTargetStructure:
		for _, s := range w.Structures() {
			if s.Owner == o.Subject {
				return -1, 0, image.Pt(int(s.Col), int(s.Row)), true
			}
		}
	}
	return -1, 0, image.Point{}, false
}

// unitTier is the picture level the map gives a unit; zero for a unit it states
// none for and when no visit is open.
func (t *townScreen) unitTier(id sim.EntityID) int {
	if t.visit == nil || t.visit.live == nil {
		return 0
	}
	return t.visit.live.tiers[id]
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
	card, known := sim.InnCardOf(o.Kind)
	if !known {
		return ""
	}
	format := mainWord(&t.in.Words, mainSlotQuestCard+card.Slot, false)
	if format == "" {
		return ""
	}
	class, _, at, placed := t.questTarget(w, o)
	name, _ := ui.DisplayName(ui.InspectionUnit, "", int(class), &t.in.Words)
	name = fmt.Sprintf("%s(%d)", name, max(o.Count, 1))
	switch card.Text {
	case sim.InnCardUnitPlace:
		if !placed {
			return ""
		}
		return fmt.Sprintf(format, name, t.questRegion(w, at), t.questLandmark(w, at))
	case sim.InnCardHunt:
		return fmt.Sprintf(format, o.Count, name)
	case sim.InnCardGroupPlace:
		if !placed {
			return ""
		}
		return fmt.Sprintf(format, t.questRegion(w, at), t.questLandmark(w, at))
	case sim.InnCardDestRegion:
		return fmt.Sprintf(format, t.questRegion(w, image.Pt(int(o.Col), int(o.Row))))
	case sim.InnCardTimed:
		seconds := o.Seconds()
		return fmt.Sprintf(format, seconds/60, seconds%60, t.questRegion(w, image.Pt(int(o.Col), int(o.Row))))
	case sim.InnCardCount:
		return fmt.Sprintf(format, o.Count)
	case sim.InnCardName:
		return fmt.Sprintf(format, name)
	case sim.InnCardRegion:
		return fmt.Sprintf(format, t.questRegion(w, at))
	}
	return format
}

// The reward box's main text rows and their points in a cell
// (R2-ENGINE-3903, R2-ENGINE-3904): XP, Upgrade, magic and Selected.
const (
	mainSlotRewardXP       = 0x2e
	mainSlotRewardUpgrade  = 0x161
	mainSlotRewardMagic    = 0x162
	mainSlotRewardSelected = 0x163
)

var (
	rewardNumberAt   = image.Pt(3, 0x42)
	rewardRowAt      = image.Pt(0x28, 0x23)
	rewardSecondAt   = image.Pt(0x28, 0x2d)
	rewardSelectedAt = image.Pt(0x28, 0xf)
)

// rewardCell is what cell i of a reward list shows (R2-ENGINE-3903): gold
// frame 0 of the money picture at the corner and its number, experience
// the XP row and its number, an item its inventory picture, with the
// Upgrade and magic rows when it is past the second cell and the cell before
// it is gold or experience; the chosen cell adds the Selected row.
func (t *townScreen) rewardCell(list []innSeat, i int, in *roomSeatInput) {
	o := list[i].quest
	if o.Kind != 0 {
		return
	}
	row := func(slot int, at image.Point) ui.RoomCaption {
		return ui.RoomCaption{Text: mainWord(&t.in.Words, slot, false), At: at, Centred: true}
	}
	if i == t.visit.given {
		selected := row(mainSlotRewardSelected, rewardSelectedAt)
		selected.Marked = true
		in.texts = append(in.texts, selected)
	}
	if o.Item == 0 {
		in.texts = append(in.texts, ui.RoomCaption{Text: fmt.Sprint(o.Amount), At: rewardNumberAt})
		if o.Key == "treasurexp" {
			in.texts = append(in.texts, row(mainSlotRewardXP, rewardRowAt))
			return
		}
	} else if i > 1 && list[i-1].quest.Kind == 0 && list[i-1].quest.Item == 0 {
		in.texts = append(in.texts, row(mainSlotRewardUpgrade, rewardRowAt), row(mainSlotRewardMagic, rewardSecondAt))
	}
	mw := t.visit.live
	if mw.mission == nil {
		return
	}
	if mw.invIconCache == nil {
		mw.invIconCache = make(map[uint16]*image.RGBA)
	}
	// Code 0 names no item: the cache holds the gold picture under it.
	icon, cached := mw.invIconCache[o.Item]
	if o.Item == 0 && !cached {
		icon = loadInventoryGoldIcon(mw.mission.src)
		mw.invIconCache[0] = icon
	} else if o.Item != 0 {
		icon, _ = itemIcon(mw.mission.src, mw.mission.table, o.Item, mw.invIconCache)
	}
	if icon != nil {
		in.frames = []image.Image{icon}
	}
}

// questCards are the quest card seats' inputs and person on the page: each
// card's kind picture, the mark on the marked card or on the held quest's
// card while it is kept, and the selected card's line in font on the card
// board with its target's portrait in the figure frame.
func (v roomPageView) questCards(r *town.RoomSpec, page *screenart.Set, list []innSeat, font *text.Font) ([]roomSeatInput, ui.RoomPerson) {
	t := v.t
	icons := page.Pictures("quest")
	w := t.visit.live.world
	_, held := t.visit.building.InnHeld(w)
	var seats []roomSeatInput
	for i, s := range list {
		in := roomSeatInput{hired: s.quest.Kind != 0 && (i == t.visit.given || held && !t.visit.giveUp)}
		if card, ok := sim.InnCardOf(s.quest.Kind); ok && card.Slot < len(icons) && icons[card.Slot] != nil {
			in.frames = []image.Image{icons[card.Slot]}
		}
		t.rewardCell(list, i, &in)
		seats = append(seats, in)
	}
	seat := t.composed.seat
	if seat < 0 || seat >= len(list) || list[seat].quest.Kind == 0 {
		return seats, ui.RoomPerson{}
	}
	o := *list[seat].quest
	if font == nil {
		font = t.in.tipFont()
	}
	if font == nil {
		font = t.in.Font.Value()
	}
	var portrait *image.RGBA
	if t.in.Units != nil {
		if class, tier, _, _ := t.questTarget(w, o); class >= 0 {
			var src entrySource
			if t.in.Archives != nil {
				src = t.in.Archives.Containers
			}
			portrait = classPortrait(src, t.in.Units.Classes[class], tier, make(map[string]*image.RGBA))
		}
	}
	return seats, placeNotePerson(r.Seats, v.Size(), font, t.questCardText(w, o), portrait)
}

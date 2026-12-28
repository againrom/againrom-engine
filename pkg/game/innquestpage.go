package game

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"againrom/pkg/data"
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
// mainSlotQuestPanel, the GIVEN mark is mainSlotQuestGiven, a quest target's
// label is mainSlotQuestGoal over the row after it, and the Get and
// About quest plaques take mainSlotGetAward and mainSlotAboutAward over a
// reward list.
const (
	mainSlotQuestCard   = 285
	mainSlotQuestRegion = 317
	mainSlotQuestPanel  = 342
	mainSlotQuestGiven  = 344
	mainSlotQuestGoal   = 345
	mainSlotGetQuest    = 351
	mainSlotAboutQuest  = 352
	mainSlotGetAward    = 356
	mainSlotAboutAward  = 357
	questRegionSide     = 5
)

// questSeatGrid is the room's quest card grid, laid out as the reward list's
// cells while the page lists a reward; a room without one keeps its own.
func questSeatGrid(t *townScreen, r *town.RoomSpec) *town.SeatSpec {
	if r.QuestSeats == nil {
		return r.Seats
	}
	if !t.rewardPage() {
		return r.QuestSeats
	}
	grid := *r.QuestSeats
	cols, side := t.pageBoard().awardColumns, ui.ShopCellSide
	grid.Columns, grid.Rows = cols, (grid.Columns*grid.Rows+cols-1)/cols
	// A reward cell is the shop's cell: its side, from the grid's corner
	// nearest the page's foot.
	first := grid.First
	grid.First = town.Rect{first[0], first[3] - side, first[0] + side, first[3]}
	grid.Step, grid.RowStep = town.Point{side, 0}, town.Point{0, -side}
	return &grid
}

// pageRoom is room r as the page shows it now: only the buttons whose
// condition holds, and the seat grid of the page's board.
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
	out.Seats = t.pageBoard().grid(t, r)
	return &out
}

// questListButton is plaque b as the page's state shows it: the quest
// captions over offers, the award captions over a reward list, Cancel quest
// alone over an open quest (R2-ENGINE-3931) and none over an empty page. Only
// the caption follows the state; the plaque keeps its look.
func (t *townScreen) questListButton(b town.ButtonSpec) town.ButtonSpec {
	if b.Caption == nil {
		return b
	}
	to, ok := t.pageBoard().awardCaption[*b.Caption]
	if !ok {
		return b
	}
	switch {
	case t.rewardPage():
		b.Caption = &to
	case innButtonVerbs[b.Name] == innGet && t.holdsInnQuest():
		b.Text = t.in.Words.QuestCancel
	case len(t.questSeats()) == 0, t.holdsInnQuest():
		b.Caption = nil
	}
	return b
}

// holdsInnQuest reports that the visitor has an open quest of this map Inn.
func (t *townScreen) holdsInnQuest() bool {
	if t.visit == nil {
		return false
	}
	_, held := t.visit.building.InnHeld(t.visit.live.world)
	return held
}

// questAction is Get and About quest on the selected card. Get marks the
// card GIVEN, takes the mark off a card that has it and moves it from any
// other; on the held quest's card it takes the mark off and puts it back
// (R2-ENGINE-3731). About quest shows the kind's description, the default text
// for a kind without one (R2-ENGINE-3856), and nothing for the held quest.
func (t *townScreen) questAction(seat *innSeat, verb innVerb) ui.TownAction {
	v := t.visit
	if v == nil || seat == nil || seat.quest == nil {
		return ui.TownAction{}
	}
	held := t.holdsInnQuest()
	if verb == innAbout {
		if held {
			return ui.TownAction{}
		}
		v.about = questAbout(v.questText, seat.quest.Key)
		switch {
		case v.about != "":
		case v.page != nil:
			// The first game's text has no quest file (DIV-7241).
			word := "inn.about." + seat.quest.Key
			v.about = t.in.engineWord(word)
		default:
			v.about = dialogueDefaultText
		}
		return ui.TownAction{}
	}
	if held {
		v.giveUp = !v.giveUp
		return ui.TownAction{}
	}
	if v.given == seat.index {
		v.given, v.givenMark = -1, questMark{}
	} else {
		v.given, v.givenMark = seat.index, questMarkOf(*seat.quest)
	}
	return ui.TownAction{}
}

// TownBox is the text of the box over the page: over a map Inn's page the
// About quest text, which About quest on a quest card alone sets, and in the
// town what the last win could not bring, once the road home is over.
func (t *townScreen) TownBox() string {
	switch {
	case t == nil:
		return ""
	case t.visit != nil:
		return t.visit.about
	case t.note == "" || t.AtWorldMap():
		return ""
	}
	return t.in.engineWord(string(t.note))
}

// CloseTownBox closes the open box; the page stays as it was.
func (t *townScreen) CloseTownBox() {
	switch {
	case t == nil:
	case t.visit != nil:
		t.visit.about = ""
	default:
		t.note = ""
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
		open, settled := sim.BuildingVisit{}.InnOpenQuests(w, owner), sim.BuildingVisit{}.InnSettled(w, owner)
		lines, done, failed := questCardRows(live, open, settled, live.heldQuestText(t.questCardText, open, settled))
		live.view.SetQuests(mainWord(&t.in.Words, mainSlotQuestPanel, false), lines)
		live.view.SetQuestsDone(done)
		live.view.SetQuestsFailed(failed)
		var targets []uint32
		for _, o := range open {
			for _, id := range (sim.BuildingVisit{}).InnTargets(w, o) {
				targets = append(targets, uint32(id))
			}
		}
		live.view.SetQuestTargets(targets)
		t.announceSettled(live, open, settled)
	})
}

// heldQuestText is text with each quest's last line kept while the quest is
// listed: a kill or group kill card names a place its slain target no longer
// has, so a finished quest keeps the line it had while open until its reward
// is taken and it leaves both lists.
func (mw *mapWorld) heldQuestText(text func(*mapWorld, sim.InnOption) string, open, settled []sim.InnOption) func(*mapWorld, sim.InnOption) string {
	p := mw.pageFor(mw.localSlot)
	kept := make(map[[4]uint32]string)
	for _, o := range append(slices.Clone(open), settled...) {
		kept[questKey(o)] = p.questLines[questKey(o)]
	}
	p.questLines = kept
	return func(w *mapWorld, o sim.InnOption) string {
		if s := text(w, o); s != "" {
			p.questLines[questKey(o)] = s
		}
		return p.questLines[questKey(o)]
	}
}

// questKey names one quest among its player's.
func questKey(o sim.InnOption) [4]uint32 {
	return [4]uint32{uint32(o.Kind), o.Subject, o.Target, o.Giver}
}

// questCardRows are the QUESTS card's lines: the open quests, then each finished
// quest whose reward is not taken, marked done, or marked failed for a lost one.
func questCardRows(w *mapWorld, open, settled []sim.InnOption, text func(*mapWorld, sim.InnOption) string) (lines []string, done, failed []bool) {
	for _, o := range open {
		if s := text(w, o); s != "" {
			lines, done, failed = append(lines, s), append(done, false), append(failed, false)
		}
	}
	for _, o := range settled {
		if s := text(w, o); s != "" {
			lines, done, failed = append(lines, s), append(done, !o.Failed), append(failed, o.Failed)
		}
	}
	return lines, done, failed
}

// questNotice posts a quest's lines for five seconds with their one sound
// (R2-ENGINE-4523).
func questNotice(v *ui.Viewer, lines ...string) {
	for _, line := range lines {
		if line != "" {
			v.PostMessage(line, ui.MessageWhite, 5*time.Second)
		}
	}
	v.PlayUISound(ui.UISoundQuestNotice)
}

// The kinds of quest notice, in the order they are told.
const (
	noticeQuestDone uint8 = 1 << iota
	noticeQuestFailed
	noticeQuestLost
)

// questNoticePass numbers the notice pass before tick: one in 16 ticks, at
// phase 12 (R2-ENGINE-6945).
func questNoticePass(tick uint64) uint64 { return (tick + 4) / 16 }

// announceSettled marks each kind of end the local player's quests met:
// completed and return to the Inn, failed, or no longer to be completed for an
// open quest that left without settling. The next notice pass posts one notice
// for each kind marked (R2-ENGINE-6945). A quest the Inn has paid or cleared is
// forgotten.
func (t *townScreen) announceSettled(live *mapWorld, open, settled []sim.InnOption) {
	p, words := live.pageFor(live.localSlot), &t.in.Words
	was, told := p.questOpen, p.questTold
	p.questOpen, p.questTold = make(map[[4]uint32]bool), make(map[[4]uint32]bool)
	for _, o := range open {
		p.questOpen[questKey(o)] = true
		delete(was, questKey(o))
	}
	for _, o := range settled {
		key := questKey(o)
		failed, known := told[key]
		p.questTold[key] = o.Failed
		delete(was, key)
		switch {
		case known && failed == o.Failed:
		case o.Failed:
			p.questDue |= noticeQuestFailed
		default:
			p.questDue |= noticeQuestDone
		}
	}
	if len(was) != 0 {
		p.questDue |= noticeQuestLost
	}
	pass := questNoticePass(live.world.Tick())
	if pass == p.questPass {
		return
	}
	due := p.questDue
	p.questPass, p.questDue = pass, 0
	if due&noticeQuestDone != 0 {
		questNotice(live.view, words.QuestDone, words.QuestReturn)
	}
	if due&noticeQuestFailed != 0 {
		questNotice(live.view, words.QuestFailed)
	}
	if due&noticeQuestLost != 0 {
		questNotice(live.view, words.QuestLost)
	}
}

// openQuestInn runs the Inn's entry for the entering hero before the page
// reads the Inn's list: a finished quest of this Inn builds its reward list,
// else the Inn builds its offers (R2-ENGINE-536, R2-ENGINE-2342).
func (t *townScreen) openQuestInn(mw *mapWorld, hero sim.EntityID, owner uint32) {
	sh := &mw.pageFor(owner).shop
	b := sim.BuildingVisit{Entity: hero, Structure: sh.structure, Class: sh.class, Town: sh.town}
	mw.openInn(b, mw.innPrivilege(owner))
}

// rewardLine is the reward line for the one entry o of a reward list.
func rewardLine(words *ui.Words, o sim.InnOption) string {
	var gold, experience, items int32
	switch sim.InnRewardShowOf(o.Key) {
	case sim.InnRewardMoney:
		gold = o.Amount
	case sim.InnRewardXP:
		experience = o.Amount
	case sim.InnRewardAlly:
		return mainWord(words, mainSlotRewardAlly, false)
	case sim.InnRewardItem:
		items = o.Amount
	}
	if words.QuestReward == "" {
		return ""
	}
	return fmt.Sprintf(words.QuestReward, gold, experience, items)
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
// R2-ENGINE-3856), empty for a key the file lacks.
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
// its finished quest stay for the next visit; only Get on a card marks one.
// A taken quest posts the accepted line, a taken reward the reward line.
func (t *townScreen) takeMarkedQuest() {
	v := t.visit
	if v == nil {
		return
	}
	if v.live.lockstep != nil {
		v.refreshInnMarks(t)
	}
	if !v.heroAlive() {
		return
	}
	var request uint32
	var chosen sim.InnOption
	switch {
	case v.giveUp:
		request = sim.InnGiveUp
	case v.given >= 0:
		seats := t.questSeats()
		if v.given >= len(seats) || seats[v.given].quest == nil {
			return
		}
		chosen = *seats[v.given].quest
		if v.live.lockstep != nil && v.givenMark != (questMark{}) && questMarkOf(chosen) != v.givenMark {
			v.given, v.givenMark = -1, questMark{}
			return
		}
		request = chosen.Request
	default:
		return
	}
	if !v.chooseInn(request) {
		return
	}
	t.showTakenQuests()
	if v.live.lockstep == nil && v.live.view != nil && request != sim.InnGiveUp {
		postInnChoice(v.live.view, &t.in.Words, chosen)
	}
}

func postInnChoice(view *ui.Viewer, words *ui.Words, chosen sim.InnOption) {
	switch {
	case chosen.Kind == 0:
		if line := rewardLine(words, chosen); line != "" {
			view.PostMessage(line, ui.MessageWhite, 30*time.Second)
		}
	default:
		questNotice(view, words.QuestAccepted)
	}
}

// questTarget is the unit class a card's subject names, the picture level of
// its unit (zero when it states none) and its place: a unit's cell, a group's
// centre, an owner's first structure; a hunt key names a class and no cell.
func (t *townScreen) questTarget(w *sim.World, o sim.InnOption) (class int32, tier int, at image.Point, placed bool) {
	card, _ := sim.InnCardOf(o.Kind)
	switch card.Subject {
	case sim.InnSubjectKey:
		return o.Class, max(int(o.Level), 1), image.Point{}, false
	case sim.InnSubjectUnit, sim.InnSubjectHero:
		e, ok := w.Entity(sim.EntityID(o.Subject))
		if !ok {
			if o.Seen {
				return o.Class, 0, image.Pt(int(o.SeenCol), int(o.SeenRow)), true
			}
			return -1, 0, image.Point{}, false
		}
		return e.Class, t.unitTier(e), image.Pt(int(e.X), int(e.Y)), true
	case sim.InnSubjectGroup:
		var sum image.Point
		n := 0
		class = -1
		var first sim.Entity
		for _, e := range w.Entities() {
			if e.Owner == o.Party && e.Group == o.Subject && (e.Alive() || o.Settled) {
				if n == 0 {
					class, first = e.Class, e
				}
				sum, n = sum.Add(image.Pt(int(e.X), int(e.Y))), n+1
			}
		}
		if n == 0 {
			return -1, 0, image.Point{}, false
		}
		return class, t.unitTier(first), sum.Div(n), true
	case sim.InnSubjectOwner:
		for _, s := range w.Structures() {
			if s.Owner == o.Subject {
				return -1, 0, image.Pt(int(s.Col), int(s.Row)), true
			}
		}
	}
	return -1, 0, image.Point{}, false
}

// questTargetUnit is the unit whose own picture a card shows: the unit a unit
// subject names, or the first member of a group subject.
func questTargetUnit(w *sim.World, o sim.InnOption) (sim.EntityID, bool) {
	card, ok := sim.InnCardOf(o.Kind)
	if !ok {
		return 0, false
	}
	switch card.Subject {
	case sim.InnSubjectUnit:
		if e, ok := w.Entity(sim.EntityID(o.Subject)); ok {
			return e.ID, true
		}
	case sim.InnSubjectGroup:
		for _, e := range w.Entities() {
			if e.Owner == o.Party && e.Group == o.Subject && (e.Alive() || o.Settled) {
				return e.ID, true
			}
		}
	}
	return 0, false
}

// unitTier is a unit's picture level: its binding's face, else the map's
// level for its id; zero for none.
func (t *townScreen) unitTier(e sim.Entity) int {
	if t.visit == nil || t.visit.live == nil {
		return 0
	}
	mw := t.visit.live
	if mw.mission != nil {
		if tier, ok := sourceActorTier(e, mw.mission.table); ok && tier > 0 {
			return tier
		}
	} else if tier, ok := sourceActorTier(e, t.in.Table); ok && tier > 0 {
		return tier
	}
	return mw.tiers[e.ID]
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

// questLandmark is the name the structure card shows for the structure
// nearest to at.
func (t *townScreen) questLandmark(live *mapWorld, at image.Point) string {
	best, name := -1, ""
	for _, s := range live.world.Structures() {
		n := live.structureShownName(s, t.in.Table, &t.in.Words)
		if n == "" {
			continue
		}
		dx, dy := int(s.Col)-at.X, int(s.Row)-at.Y
		if d := dx*dx + dy*dy; best < 0 || d < best {
			best, name = d, n
		}
	}
	return name
}

// unitNameWithLevel is a unit's name with its level in square brackets, the one
// form every card and page uses; a level below one reads as the first.
func unitNameWithLevel(name string, level int) string {
	return fmt.Sprintf("%s[%d]", name, max(level, 1))
}

// The creature types whose name a quest card gives without a level.
const (
	questPlainNameLow  = 0x52
	questPlainNameHigh = 0x66
)

// questPersonType reports the unit types of people: the map's humans and the
// heroes' band.
func questPersonType(typeID int32) bool {
	return typeID >= 0 && typeID < 0x1a || typeID == sim.PersistLow-1 || sim.InPersistBand(typeID)
}

// questUnitName is the name of offer o's unit on its card: a person's own
// name, a plain type name, or the type name with the level (R2-ENGINE-911,
// R2-ENGINE-4120, R2-ENGINE-4121).
func (t *townScreen) questUnitName(live *mapWorld, o sim.InnOption, class int32) string {
	if id, ok := questTargetUnit(live.world, o); ok {
		if e, held := live.entity(id); held && questPersonType(e.TypeID) {
			word, _ := live.npcWord(id)
			if name, named := ui.NPCName(int(word), &t.in.Words); named {
				return name
			}
			if name := live.shownName(id); name != "" {
				return name
			}
		}
	}
	name, _ := ui.DisplayName(ui.InspectionUnit, "", int(class), &t.in.Words)
	if class >= questPlainNameLow && class <= questPlainNameHigh {
		return name
	}
	return unitNameWithLevel(name, int(o.Level))
}

// questCardText is an offer's card line, main text row 284+kind formatted
// as the owner's pictures show it.
func (t *townScreen) questCardText(live *mapWorld, o sim.InnOption) string {
	w := live.world
	card, known := sim.InnCardOf(o.Kind)
	if !known {
		return ""
	}
	format := mainWord(&t.in.Words, mainSlotQuestCard+card.Slot, false)
	if format == "" {
		return ""
	}
	class, _, at, placed := t.questTarget(w, o)
	name := t.questUnitName(live, o, class)
	if card.Placed && !placed {
		return ""
	}
	if len(card.Args) == 0 {
		return format
	}
	args := make([]any, len(card.Args))
	for i, a := range card.Args {
		switch a {
		case sim.InnCardArgCount:
			args[i] = o.Count
		case sim.InnCardArgName:
			args[i] = name
		case sim.InnCardArgRegionAt:
			args[i] = t.questRegion(w, at)
		case sim.InnCardArgLandmarkAt:
			args[i] = t.questLandmark(live, at)
		case sim.InnCardArgRegionDest:
			args[i] = t.questRegion(w, image.Pt(int(o.Col), int(o.Row)))
		case sim.InnCardArgMinutes:
			args[i] = o.Seconds() / 60
		case sim.InnCardArgSeconds:
			args[i] = o.Seconds() % 60
		}
	}
	return fmt.Sprintf(format, args...)
}

// The reward box's main text rows and their points in a cell
// (R2-ENGINE-3903, R2-ENGINE-3904): XP, Upgrade, magic, Selected and an ally.
const (
	mainSlotRewardXP       = 0x2e
	mainSlotRewardMoney    = 0x4a
	mainSlotRewardUpgrade  = 0x161
	mainSlotRewardMagic    = 0x162
	mainSlotRewardSelected = 0x163
	mainSlotRewardAlly     = 0x166
)

var (
	rewardRowAt      = image.Pt(0x28, 0x23)
	rewardSecondAt   = image.Pt(0x28, 0x2d)
	rewardSelectedAt = image.Pt(0x28, 0xf)
)

// rewardCell is what cell i of a reward list shows (R2-ENGINE-3903): the
// shop's cell (ui.ShopCellPicture) holding gold as the money cell, experience
// as the XP row, an item as its inventory picture, each with its amount in the
// shop's quantity corner; the Upgrade and magic rows when it is past the
// second cell and the cell before it is gold, experience or the ally; the
// clicked cell is the shop's selected cell and the chosen cell adds the
// Selected row.
func (t *townScreen) rewardCell(list []innSeat, i int, in *roomSeatInput) {
	o := list[i].quest
	if o.Kind != 0 {
		return
	}
	row := func(slot int, at image.Point) ui.RoomCaption {
		return ui.RoomCaption{Text: mainWord(&t.in.Words, slot, false), At: at, Centred: true}
	}
	cell := ui.ShopCell{Back: ui.ShopBackItem, Unpriced: true, Count: uint32(max(o.Amount, 0)), Selected: i == t.composed.seat}
	switch show := sim.InnRewardShowOf(o.Key); {
	case show == sim.InnRewardXP:
		cell.Text = []string{mainWord(&t.in.Words, mainSlotRewardXP, false)}
		in.hover = cell.Text
	case show == sim.InnRewardAlly:
		cell.Text = []string{mainWord(&t.in.Words, mainSlotRewardAlly, false)}
		in.hover = t.allyName(*o)
	case o.Item == 0:
		cell.Money = true
		in.hover = []string{mainWord(&t.in.Words, mainSlotRewardMoney, false)}
	default:
		item, held := t.visit.building.InnPrize(t.visit.live.world, *o)
		if !held {
			item = sim.PlainItem(o.Item)
		}
		in.hover = itemInstanceInfoLines(item, t.in.Table, t.in.Words)
		cell.Icon = t.rewardIcon(mapload.CodeOf(item))
		cell.Star, cell.StarPhase = cell.Icon != nil && tableFiles(t.in.Table).itemShowsStarTrail(item, int64(cell.Count)), t.rewardStars
	}
	if i == t.visit.given {
		selected := row(mainSlotRewardSelected, rewardSelectedAt)
		selected.Marked = true
		in.texts = append(in.texts, selected)
	}
	if o.Item != 0 && i > 1 && list[i-1].quest.Kind == 0 && list[i-1].quest.Item == 0 {
		in.texts = append(in.texts, row(mainSlotRewardUpgrade, rewardRowAt), row(mainSlotRewardMagic, rewardSecondAt))
	}
	if d, ok := t.composedTown(); ok {
		in.back = ui.ShopCellPicture(t.shopRoomArt(d, "shop"), t.in.Font.Value(), t.in.missionCardFont(), cell)
	}
}

// rewardIcon is item code's inventory picture, nil when it does not load.
func (t *townScreen) rewardIcon(code data.ItemCode) *image.RGBA {
	mw := t.visit.live
	if mw.invIconCache == nil {
		mw.invIconCache = make(map[data.ItemCode]*image.RGBA)
	}
	src := mw.archive()
	if src == nil && t.in.Archives != nil {
		src = t.in.Archives.Containers
	}
	icon, _ := itemIcon(src, t.in.Table, code, mw.invIconCache)
	return icon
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
		} else if ok && len(icons) == 0 && t.visit.page != nil {
			in.frames = t.questSeatPicture(page, r.Seats, *s.quest)
		}
		t.rewardCell(list, i, &in)
		if s.quest.Kind == 0 && sim.InnRewardShowOf(s.quest.Key) == sim.InnRewardAlly {
			if pic := t.allyPortrait(*s.quest); pic != nil {
				person := placeNotePerson(r.Seats, v.Size(), font, "", pic)
				in.person = &person
			}
		}
		seats = append(seats, in)
	}
	seat := t.composed.seat
	if seat >= 0 && seat < len(list) && list[seat].quest.Kind == 0 && sim.InnRewardShowOf(list[seat].quest.Key) == sim.InnRewardAlly {
		// The selected ally reward shows the gift's look in the figure frame.
		if pic := t.allyPortrait(*list[seat].quest); pic != nil {
			return seats, placeNotePerson(r.Seats, v.Size(), font, "", pic)
		}
	}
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
	return seats, placeNotePerson(r.Seats, v.Size(), font, t.questCardText(t.visit.live, o), t.questPortrait(w, o))
}

// questPortrait is the picture of card o's target: the unit it names, else the
// class a hunt names; nil for any other.
func (t *townScreen) questPortrait(w *sim.World, o sim.InnOption) *image.RGBA {
	if id, ok := questTargetUnit(w, o); ok {
		return t.visit.live.inspectionUnitPicture(uint32(id))
	}
	if card, ok := sim.InnCardOf(o.Kind); ok && card.Subject == sim.InnSubjectKey && t.in.Units != nil {
		if class, tier, _, _ := t.questTarget(w, o); class >= 0 {
			var src entrySource
			if t.in.Archives != nil {
				src = t.in.Archives.Containers
			}
			return classPortrait(src, t.in.Units.Classes[class], tier, make(map[string]*image.RGBA))
		}
	}
	return nil
}

// ActivateTownSquare is a double click on a seat: the row's verb on it, Get on a
// quest card; in a second-game town inn Hire or Fire on a hire seat and Talk on
// another (R2-ENGINE-5071).
func (t *townScreen) ActivateTownSquare(int) ui.TownAction {
	p := t.innProfile()
	seats, _ := t.innPageSeats()
	if k := t.composed.seat; k >= 0 && k < len(seats) {
		return t.innAction(p, &seats[k], p.seatVerb)
	}
	return ui.TownAction{}
}

// allyName is the ally entry's hover: the name of the unit class its word names.
func (t *townScreen) allyName(o sim.InnOption) []string {
	name, _ := ui.DisplayName(ui.InspectionUnit, "", int(o.Subject&0xff), &t.in.Words)
	if name == "" {
		return nil
	}
	return []string{name}
}

// allyPortrait is the portrait of the unit class and tier an ally entry names,
// nil when the class is unknown.
func (t *townScreen) allyPortrait(o sim.InnOption) *image.RGBA {
	class := int32(o.Subject & 0xff)
	if t.in.Units == nil || t.in.Units.Classes[class] == nil {
		return nil
	}
	var src entrySource
	if t.in.Archives != nil {
		src = t.in.Archives.Containers
	}
	return classPortrait(src, t.in.Units.Classes[class], int(o.Subject>>8&0xff), make(map[string]*image.RGBA))
}

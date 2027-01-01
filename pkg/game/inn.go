package game

import (
	"fmt"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/text"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// innTalkWay is how an Inn row holds a seat's talk. ask is the press of Talk:
// it fills the request and asks a sound that comes before the talk; heard asks
// the sound a talk takes once it has opened or failed. text reads the talk's
// text and turn moves the screen to the talk, answering whether a talk was
// open before.
type innTalkWay struct {
	ask   func(t *townScreen, seat *innSeat, req *innTalkRequest)
	heard func(t *townScreen)
	text  func(t *townScreen, req innTalkRequest) ([]byte, error)
	turn  func(t *townScreen, req innTalkRequest, wasOpen bool) bool
}

// fileTalk reads the first game's file the town names; sectionTalk reads a
// section of the town text file.
var (
	fileTalk = innTalkWay{ask: (*townScreen).askFileTalk, text: (*townScreen).fileTalkText, turn: (*townScreen).turnToFileTalk,
		heard: func(t *townScreen) { t.raiseRoomEvent(roomTavern, roomEventTalk) }}
	sectionTalk = innTalkWay{ask: (*townScreen).askSectionTalk, heard: noTownEffect, text: (*townScreen).sectionTalkText, turn: (*townScreen).turnToSectionTalk}
)

// innProfile is one Inn row; every row names every field. actors are the
// ways the row finds the person behind a seat's NPC number, tried in order.
// talkers are its talk seats, of the live offers less the missions heard in
// the visit or of the talk options. pressHire is the press of a hire seat and
// seatVerb the verb of a double click on any seat. opening and opened run
// before and after a talk opens; a talk that waits for a reply runs neither,
// and the reply that takes its mission runs taken. exitPress is the
// press of the Exit plaque and leave the way out of the page.
type innProfile struct {
	talkers          func(home *Town, options []innOffer, heard []int) []innSeat
	actors           []innActorSource
	pressHire        func(t *townScreen, npc int) ui.TownAction
	seatVerb         innVerb
	opening, opened  func(t *townScreen, req innTalkRequest)
	taken            func(t *townScreen, req innTalkRequest)
	exitPress, leave func(t *townScreen)
	talk             innTalkWay
	rows             innRowProfile
	// The page: the list of seats and how many are hires, the room page's
	// seat inputs and selected person, the main-text slot of the mark a
	// hired or GIVEN seat shows and the caption placement it shows in (nil:
	// the seat grid's), the font the mark and the selected seat's line
	// draw in, the seat selected at entry (-1: none), and the page's board.
	seatList       func(t *townScreen, p innProfile) ([]innSeat, int)
	pageSeats      func(v roomPageView, r *town.RoomSpec, page *screenart.Set, list []innSeat, hires int, font *text.Font) ([]roomSeatInput, ui.RoomPerson)
	mark           int
	markAppearance *town.SeatAppearance
	pageFont       func(in *InstallResources, base *text.Font) *text.Font
	openSeat       int
	board          innBoard
	// room is how many seats the shown page has, 0 for no bound.
	room int
}

// innBoard is what an Inn row's page shows and answers. plaques is the
// condition the room's description names on this page's buttons; grid is the
// room's seat grid the page seats its list in; painted runs at each paint; tip
// is a room's tip row, nil for none. awardCaption: the main text row each
// caption takes while the page lists a reward; awardColumns: the reward list's
// cells per row (the list takes the cards' first cell and steps).
type innBoard struct {
	plaques      string
	grid         func(t *townScreen, r *town.RoomSpec) *town.SeatSpec
	painted      func(t *townScreen)
	tip          func(t *townScreen, room string) *ui.TipRow
	awardCaption map[int]int
	awardColumns int
}

// campaignBoard is a page of the room's own seats, captions and tip;
// questBoard is a page of quest cards, whose seats are none to hire: the town
// Inn's tip on them is not shown over the cards.
var (
	campaignBoard = innBoard{plaques: "town-inn", grid: func(_ *townScreen, r *town.RoomSpec) *town.SeatSpec { return r.Seats },
		painted: noTownEffect, tip: (*townScreen).townTipRow, awardCaption: nil, awardColumns: 0}
	questBoard = innBoard{plaques: "map-quests", grid: questSeatGrid, painted: func(t *townScreen) { t.rewardStars++ },
		tip: func(*townScreen, string) *ui.TipRow { return nil }, awardColumns: 3,
		awardCaption: map[int]int{mainSlotGetQuest: mainSlotGetAward, mainSlotAboutQuest: mainSlotAboutAward}}
)

// pageBoard is the shown page's board.
func (t *townScreen) pageBoard() innBoard {
	if t == nil {
		return hostInnProfile(town.InnChapter).board
	}
	return t.innProfile().board
}

// noTownEffect is a row's answer to a moment it takes no part in.
func noTownEffect(*townScreen) {}

// keepFont is the page font of a page that draws in the page's own font.
func keepFont(_ *InstallResources, base *text.Font) *text.Font { return base }

// cardPageFont is the page font of a page that draws in the card font.
func cardPageFont(in *InstallResources, _ *text.Font) *text.Font { return in.missionCardFont() }

// campaignSeatList is the seat list of the campaign's hires and talkers.
func campaignSeatList(t *townScreen, p innProfile) ([]innSeat, int) {
	options, hires := t.campaignTown().innInput(p)
	p.room = innRoom(t.townDescription())
	return innSeats(p, t.sess.Town, options, hires, t.innQueue...)
}

// questSeatList is the seat list of the visited map Inn's quest cards for
// the visitor: no hire seats.
func questSeatList(t *townScreen, _ innProfile) ([]innSeat, int) { return t.questSeats(), 0 }

// campaignPageSeats are the room page's seat inputs and person of the
// campaign's seats.
func campaignPageSeats(v roomPageView, r *town.RoomSpec, page *screenart.Set, list []innSeat, hires int, _ *text.Font) ([]roomSeatInput, ui.RoomPerson) {
	return v.campaignSeats(r, page, list, hires), v.patron(r, page)
}

// questPageSeats are the room page's seat inputs and person of the quest
// cards.
func questPageSeats(v roomPageView, r *town.RoomSpec, page *screenart.Set, list []innSeat, _ int, font *text.Font) ([]roomSeatInput, ui.RoomPerson) {
	return v.questCards(r, page, list, font)
}

// innSessionMode is the inn mode a session map's Inn visit names; no town
// description names it.
const innSessionMode town.InnMode = "session"

// innRowProfile is how an inn page lists its rows: a Sleep row first, the
// hire seats listed, whether choosing a seat row selects that seat, the
// talk row's format of the NPC and of the word for a seat without and with
// a topic, the hire and fire rows' formats, the row a list with no other
// row shows, and the last row.
type innRowProfile struct {
	sleep, hires, selects bool
	talk                  string
	topic                 [2]string
	hire, fire            string
	quiet, exit           string
}

// hostInnProfiles are the profiles the town host's inn mode names. The
// bank keeps one talk seat per option in order, and TALK runs the first
// option with that NPC key (R2-ENGINE-968, R2-ENGINE-220); its rows
// are Sleep, then HIRE or FIRE per hire seat (R2-ENGINE-246) and TALK per
// talk seat, then the exit. The chapter's rows are its talk seats only, one
// with nothing to say listed and choosable, which is REG-SCN-064's zero arm.
// The session row is the bank's with the session map Inn's page: its quest
// cards as seats, Get on a double click, the GIVEN mark in the card font, no
// card selected at entry and the quest board.
var hostInnProfiles map[town.InnMode]*innProfile

// The rows are set in init: their seat functions reach the profile lookup,
// which a package-level initializer may not.
func init() {
	hostInnProfiles = map[town.InnMode]*innProfile{
		town.InnChapter: {talkers: offerTalkers, actors: []innActorSource{actorTokens}, pressHire: pressSquadHire, seatVerb: innNoVerb,
			opening: (*townScreen).joinAtOpen, opened: (*townScreen).queueOffer, taken: (*townScreen).offerTaken,
			exitPress: noTownEffect, leave: func(t *townScreen) { t.Back() }, talk: fileTalk,
			rows: innRowProfile{sleep: false, hires: false, selects: false, talk: "NPC %-3d  %s", topic: [2]string{"nothing to say", "wants to talk"},
				hire: "", fire: "", quiet: "the tavern is quiet - nobody here has work in this chapter", exit: ""},
			seatList: campaignSeatList, pageSeats: campaignPageSeats, mark: secondInnHiredMark, markAppearance: nil,
			pageFont: keepFont, openSeat: 0, board: campaignBoard},
		town.InnBank: {talkers: optionTalkers, actors: []innActorSource{actorIdentity, actorHire, actorKeyed}, pressHire: pressSeatHire, seatVerb: innActivate,
			opening: noTalkEffect, opened: noTalkEffect, taken: (*townScreen).wordTaken,
			exitPress: (*townScreen).pressInnExit, leave: (*townScreen).leaveInn, talk: sectionTalk,
			rows: innRowProfile{sleep: true, hires: true, selects: true, talk: "TALK %d%s", topic: [2]string{"", ""},
				hire: "HIRE %d", fire: "FIRE %d", quiet: "", exit: secondInnExit},
			seatList: campaignSeatList, pageSeats: campaignPageSeats, mark: secondInnHiredMark, markAppearance: nil,
			pageFont: keepFont, openSeat: 0, board: campaignBoard},
		innSessionMode: {talkers: optionTalkers, actors: []innActorSource{actorIdentity, actorHire, actorKeyed}, pressHire: pressSeatHire, seatVerb: innGet,
			opening: noTalkEffect, opened: noTalkEffect, taken: (*townScreen).wordTaken,
			exitPress: (*townScreen).pressInnExit, leave: (*townScreen).leaveInn, talk: sectionTalk,
			rows: innRowProfile{sleep: true, hires: true, selects: true, talk: "TALK %d%s", topic: [2]string{"", ""},
				hire: "HIRE %d", fire: "FIRE %d", quiet: "", exit: secondInnExit},
			seatList: questSeatList, pageSeats: questPageSeats, mark: mainSlotQuestGiven,
			markAppearance: &town.SeatAppearance{Captions: []town.SeatCaption{{Value: "hired", Place: int(ui.RoomCaptionMark)}, {Value: "price", Place: int(ui.RoomCaptionBottomLeft)}}},
			pageFont:       cardPageFont, openSeat: -1, board: questBoard},
	}
}

// innProfile is the profile the shown map visit's inn mode names, else the
// one the town host's inn mode names.
func (t *townScreen) innProfile() innProfile {
	if t.visit != nil && t.visit.inn != "" {
		return hostInnProfile(t.visit.inn)
	}
	return hostInnProfile(t.hostRules().Inn)
}

// hostInnProfile is the profile inn mode m names, and the chapter profile
// where it names none.
func hostInnProfile(m town.InnMode) innProfile {
	if p := hostInnProfiles[m]; p != nil {
		return *p
	}
	return *hostInnProfiles[town.InnChapter]
}

// innPageSeats are the page's seats from its profile's seat list.
func (t *townScreen) innPageSeats() ([]innSeat, int) {
	p := t.innProfile()
	return p.seatList(t, p)
}

// questSeats are the cards of the Inn's list for the visitor: the held quest
// alone while the visitor holds one of this Inn, else the list in order: the
// offers, or a finished quest's reward entries (R2-ENGINE-2341: no list is
// built while a quest of the Inn is open; R2-ENGINE-3855).
func (t *townScreen) questSeats() []innSeat {
	v := t.visit
	w := v.live.world
	if held, ok := v.building.InnHeld(w); ok {
		return []innSeat{{quest: &held}}
	}
	var out []innSeat
	for _, o := range v.building.InnOptions(w) {
		o := o
		out = append(out, innSeat{index: len(out), quest: &o})
	}
	return out
}

// rewardPage reports whether the page's cards are a reward list: reward
// entries carry no quest kind.
func (t *townScreen) rewardPage() bool {
	seats, _ := t.innPageSeats()
	return len(seats) > 0 && seats[0].quest != nil && seats[0].quest.Kind == 0
}

// innPage reports whether room r is an inn page. The key is the page and
// not the seats because a town description may hold a tavern or inn page
// with no seat grid, which still lists and chooses its rows.
func innPage(r *town.RoomSpec) bool { return r.Page == "tavern" || r.Page == "inn" }

// innOfferRow is one choosable offer of an inn page: caption, optional seat
// and press application.
type innOfferRow struct {
	caption string
	seat    *innSeat
	index   int
	apply   func(*townScreen) ui.TownAction
}

// innRow is one row of the inn page's list, its verb, optional seat and
// press application.
type innRow struct {
	ui.TownRow
	verb  innVerb
	seat  *innSeat
	index int
	apply func(*townScreen) ui.TownAction
}

func innSeatOfferRows(p innProfile, seats []innSeat, hires int, hired func(npc int) bool) []innOfferRow {
	var out []innOfferRow
	if p.rows.hires {
		for i := range seats[:hires] {
			seat := &seats[i]
			caption := fmt.Sprintf(p.rows.hire, seat.word.npc)
			if hired(seat.word.npc) {
				caption = fmt.Sprintf(p.rows.fire, seat.word.npc)
			}
			out = append(out, innOfferRow{
				caption: caption,
				seat:    seat,
				index:   i,
				apply:   func(t *townScreen) ui.TownAction { return t.innAction(p, seat, innActivate) },
			})
		}
	}
	for i := hires; i < len(seats); i++ {
		seat := &seats[i]
		if seat.quest != nil {
			continue
		}
		topic := p.rows.topic[0]
		if seat.word.topic > 0 {
			topic = p.rows.topic[1]
		}
		out = append(out, innOfferRow{
			caption: fmt.Sprintf(p.rows.talk, seat.word.npc, topic),
			seat:    seat,
			index:   i,
			apply:   func(t *townScreen) ui.TownAction { return t.innAction(p, seat, innActivate) },
		})
	}
	return out
}

func (t *townScreen) innMapChoiceRows() []innOfferRow {
	v := t.visit
	if v == nil || v.building.Class != sim.VisitInn {
		return nil
	}
	choices := v.building.InnOptions(v.live.world)
	out := make([]innOfferRow, len(choices))
	for i, o := range choices {
		index := uint32(i)
		out[i] = innOfferRow{
			caption: t.innChoiceText(v.questText, o),
			index:   i,
			apply: func(t *townScreen) ui.TownAction {
				if v.chooseInn(index) {
					t.Back()
				}
				return ui.TownAction{}
			},
		}
	}
	return out
}

// innRows is the inn page's one row list as the edition's profile lists
// it: Sleep, a row per offer, the quiet row when no other row is listed,
// and with exit the last row.
func (t *townScreen) innRows(exit bool) []innRow {
	p := t.innProfile()
	seats, hires := t.innPageSeats()
	hired := func(int) bool { return false }
	if c := t.state(); c != nil {
		hired = c.hired
	}
	offers := append(innSeatOfferRows(p, seats, hires, hired), t.innMapChoiceRows()...)
	return innPageRows(p, t.in.Words.TavernSleep, offers, exit)
}

func (t *townScreen) innChoiceText(resource lineText, o sim.InnOption) string {
	label, found := resource.sectionText(o.Key)
	if !found {
		label = o.Key
	}
	switch {
	case o.Item != 0:
		item, held := sim.PlainItem(o.Item), false
		if t.visit != nil {
			item, held = t.visit.building.InnPrize(t.visit.live.world, o)
		}
		if !held {
			item = sim.PlainItem(o.Item)
		}
		return fmt.Sprintf("%s (%s)", label, itemLineName(item, t.in.Table, &t.in.Words))
	case o.Amount != 0:
		return fmt.Sprintf("%s (%d)", label, o.Amount)
	default:
		return fmt.Sprintf("%s (%d,%d)", label, o.Col, o.Row)
	}
}

// innPageRows lists offers under profile p with Sleep word sleep.
func innPageRows(p innProfile, sleep string, offers []innOfferRow, exit bool) []innRow {
	var rows []innRow
	if p.rows.sleep {
		rows = append(rows, innRow{
			TownRow: ui.TownRow{Text: sleep, Choosable: true},
			verb:    innSleep,
			apply:   func(t *townScreen) ui.TownAction { return t.innAction(p, nil, innSleep) },
		})
	}
	for _, o := range offers {
		rows = append(rows, innRow{
			TownRow: ui.TownRow{Text: o.caption, Choosable: true},
			verb:    innActivate,
			seat:    o.seat,
			index:   o.index,
			apply:   o.apply,
		})
	}
	if len(rows) == 0 && p.rows.quiet != "" {
		rows = append(rows, innRow{TownRow: ui.TownRow{Text: p.rows.quiet}})
	}
	if exit && p.rows.exit != "" {
		rows = append(rows, innRow{
			TownRow: ui.TownRow{Text: p.rows.exit, Choosable: true},
			verb:    innExit,
			apply:   func(t *townScreen) ui.TownAction { return t.innAction(p, nil, innExit) },
		})
	}
	return rows
}

// innRowTexts are the rows' list texts.
func innRowTexts(rows []innRow) []ui.TownRow {
	out := make([]ui.TownRow, len(rows))
	for i, r := range rows {
		out[i] = r.TownRow
	}
	return out
}

// innAct runs row i's application (Hire, Fire, TALK: R2-ENGINE-496;
// the room events: DIV-4372); a row out of range or not choosable runs
// nothing.
func (t *townScreen) innAct(rows []innRow, i int) ui.TownAction {
	if i < 0 || i >= len(rows) || !rows[i].Choosable {
		return ui.TownAction{}
	}
	return rows[i].apply(t)
}

// innSeat is one seat of an inn page: a campaign word, or on a map Inn's
// page a quest card.
type innSeat struct {
	word  innOffer
	index int
	quest *sim.InnOption
}

func (s innSeat) offer() TownOffer {
	return TownOffer{Index: s.index, Mission: s.word.topic, NPC: s.word.npc}
}

func (s innSeat) hire() bool { return !s.word.speaker() }

// innRoster is the row's talk seats in order.
func innRoster(p innProfile, home *Town, options []innOffer, heard ...int) []innSeat {
	return p.talkers(home, options, heard)
}

// offerTalkers are the live offers, the missions heard counted as taken.
func offerTalkers(home *Town, _ []innOffer, heard []int) []innSeat {
	return innTalkRows(home, home.offersHeard(TownTavern, heard))
}

func innTalkRows(home *Town, rows []TownOffer) []innSeat {
	var out []innSeat
	if len(rows) == 0 {
		return nil
	}
	chapter := home.ChapterData().Mission
	for _, o := range rows {
		word := innOffer{npc: o.NPC, topic: o.Mission}
		if r, ok := home.chapterRow(chapter, TownTavern, o.NPC, o.Mission); ok {
			word.bindConditions(&r)
		}
		out = append(out, innSeat{word: word, index: o.Index})
	}
	return out
}

// optionTalkers are the talk options in option order (R2-ENGINE-968).
func optionTalkers(_ *Town, options []innOffer, _ []int) []innSeat {
	var out []innSeat
	for _, o := range options {
		if o.speaker() {
			out = append(out, innSeat{word: o})
		}
	}
	return out
}

// innSeats lists hires and talkers. In a room too small for all of them the
// mods' own hires whom nobody hired yet stay away, the highest number first:
// never a talker, a hire of the game or a hired man.
func innSeats(p innProfile, home *Town, options, hires []innOffer, heard ...int) ([]innSeat, int) {
	var out []innSeat
	talkers := innRoster(p, home, options, heard...)
	for p.room > 0 && len(hires)+len(talkers) > p.room {
		last := -1
		for i, o := range hires {
			if mapload.OwnHire(o.npc) && !o.high && (last < 0 || o.npc > hires[last].npc) {
				last = i
			}
		}
		if last < 0 {
			break
		}
		hires = slices.Delete(slices.Clone(hires), last, last+1)
	}
	for _, o := range hires {
		out = append(out, innSeat{word: o})
	}
	return append(out, talkers...), len(hires)
}

// innActorSource is one way an Inn row finds the person behind a seat's
// NPC number.
type innActorSource uint8

const (
	actorIdentity innActorSource = iota // a party member whose companion or campaign identity is the NPC
	actorHire                           // the row's hire member for a hire NPC
	actorTokens                         // the NPC record's tokens over the live cast; always answers
	actorKeyed                          // the NPC's party identity character, else its campaign actor; always answers
)

type innActorInput struct {
	party  []mapload.PartyMember
	stock  []tavernStockActor
	record data.NPCFace
	known  bool
	// figure is a mod speaker record's tavern figure (data.NPCEntry.Figure).
	figure   string
	campaign *secondCampaign
	install  *InstallResources
}

type innPerson struct {
	member mapload.PartyMember
	known  bool
	object tavernTalkObject
}

// innActor is the person behind npc: the first of the row's actor ways
// that answers, none when none does.
func innActor(p innProfile, npc int, in innActorInput) innPerson {
	for _, way := range p.actors {
		if person, ok := innActorBy(way, npc, in); ok {
			return person
		}
	}
	return innPerson{}
}

// innActorBy is the person way finds behind npc, ok false when the way does
// not answer for npc.
func innActorBy(way innActorSource, npc int, in innActorInput) (innPerson, bool) {
	switch way {
	case actorIdentity:
		for h := range (campaignHeroes{party: in.party}).walk() {
			m := *h.member()
			if !mapload.OwnHire(npc) && m.Membership().Matches(mapload.CompanionMember, npc) || m.Membership().Matches(mapload.CampaignMember, npc) {
				return innPerson{member: m, known: true}, true
			}
		}
	case actorHire:
		hire := in.campaign.hireProfile()
		if row, ok := hire.row(npc); ok {
			s := in.campaign.hireState()
			s.table = in.install.Table
			member, known := (campaignHeroes{hire: hire, state: s}).lookup(row.key())
			return innPerson{member: member, known: known}, true
		}
	case actorTokens:
		return tokenActor(npc, in), true
	case actorKeyed:
		if _, ok := tableEdition(in.install.Table).PartyIdentity(npc); ok {
			m, ok := in.install.townInstall().character(mapload.CharacterSpec{NPC: int32(npc)}, in.install.localizedNPCName(npc-1, ""), in.party)
			return innPerson{member: m, known: ok}, true
		}
		if npc <= 0 {
			return innPerson{}, true
		}
		spec := mapload.CampaignActorSpec{Profile: bankActor, Identity: npc}
		spec.Profile.PlayerCharacter, spec.Profile.UnitPerson = true, true
		if in.campaign != nil {
			spec.Stage = int(in.campaign.bank[secondHireStage])
		}
		m, ok := mapload.CampaignActor(in.install.Table, spec, nil)
		return innPerson{member: m, known: ok}, true
	}
	return innPerson{}, false
}

// tokenActor is the talk object npc's record tokens name over the live cast.
func tokenActor(npc int, in innActorInput) innPerson {
	rec, known, party, stock := in.record, in.known, in.party, in.stock
	if known && rec.Kind == data.NPCModPicture {
		// A mod's speaker record answers no live actor: its cell draws
		// the sheet its figure names, none without one, and its face
		// stands below the panel.
		fig, _ := mod.ParseTavernFigure(in.figure)
		return innPerson{object: figureObject(fig)}
	}
	if known && rec.Tokens.Has(data.NPCTokenPlatoon) && mapload.TableEdition(nil).TavernType(npc) {
		return innPerson{object: platoonTalkObject(npc, party)}
	}
	cast := tavernTalkCast(party, stock)
	if known && !rec.Tokens.Has(data.NPCTokenPlatoon) {
		if a, ok := cast.resolveNPC(int32(npc), rec); ok {
			o := tavernTalkObject{live: int(a.id), hero: a.hero, mage: a.fig.Dir.Mage(), human: !a.hero}
			if i := int(a.id); i < len(party) {
				o.sheet = int(party[i].TavernType())
			} else {
				o.stock = stock[i-len(party)].typ
				o.sheet = o.stock
			}
			return innPerson{object: o}
		}
	}
	o := tavernTalkObject{live: -1, sheet: npc}
	if known {
		t := rec.Tokens
		o.hero, o.human, o.mage = t.Has(data.NPCTokenHero), t.Has(data.NPCTokenHuman), t.Has(data.NPCTokenMage)
		if (t.Has(data.NPCTokenMyClass) || t.Has(data.NPCTokenNotMyClass)) && cast.hasPlayer {
			o.mage = cast.playerDir.Mage() == t.Has(data.NPCTokenMyClass)
		}
	}
	return innPerson{object: o}
}

type innVerb uint8

const (
	innSleep innVerb = iota
	innHire
	innTalk
	innExit
	innActivate
	innGet
	innAbout
	innNoVerb // a press that does nothing
)

func innButtons(p innProfile, home *Town, seat *innSeat, sleep bool) [4]bool {
	buttons := [4]bool{sleep, false, false, true}
	if seat != nil {
		// Hire is off for a hire the purse cannot pay; a double-click on its
		// cell still draws the refusal (DIV-4649). A mod's own hire talks where
		// his row names a dialogue.
		buttons[innHire] = seat.hire() && (seat.word.affordable || seat.word.price == 0)
		buttons[innTalk] = !seat.hire() || !mapload.OwnHire(seat.word.npc) || seat.word.about.Name != ""
	}
	return buttons
}

// innAction is the seat mutation door for both hosts. Geometry and list-row
// adapters supply a verb; they never choose a different talk or hire rule.
func (t *townScreen) innAction(p innProfile, seat *innSeat, verb innVerb) ui.TownAction {
	if verb == innActivate {
		verb = innTalk
		if seat != nil && seat.hire() {
			verb = innHire
		}
	}
	switch verb {
	case innGet, innAbout:
		return t.questAction(seat, verb)
	case innSleep:
		t.sleep()
	case innExit:
		p.leave(t)
	case innHire:
		if seat == nil || !seat.hire() {
			return ui.TownAction{}
		}
		return p.pressHire(t, seat.word.npc)
	case innTalk:
		if seat == nil || !t.canTalk(seat.word) || !innButtons(p, t.sess.Town, seat, false)[innTalk] {
			return ui.TownAction{}
		}
		req := innTalkRequest{building: TownTavern, offer: seat.offer(), npc: seat.word.npc, choice: seat.word}
		p.talk.ask(t, seat, &req)
		if talk := seat.word.about; talk.Name != "" && !t.speakHire(&req, talk) {
			return ui.TownAction{}
		}
		action, _ := t.startInnTalk(p, req)
		p.talk.heard(t)
		return action
	}
	return ui.TownAction{}
}

// pressInnExit is the press of a composed town's Exit plaque, which asks the
// leave sound (R2-ENGINE-3930).
func (t *townScreen) pressInnExit() {
	t.raiseShownRoomEvent(roomEventLeave)
	t.composed.leaveAsked = true
}

// leaveInn leaves a composed town's inn page or a map visit; a row or key
// reaching it without the plaque's press asks the leave sound here.
func (t *townScreen) leaveInn() {
	if t.composed != nil && t.composed.leaveAsked {
		t.composed.leaveAsked = false
	} else {
		t.raiseShownRoomEvent(roomEventLeave)
	}
	if t.visit == nil {
		t.squareView().LeaveRoom(t.roomName())
	} else {
		t.Back()
	}
}

// askFileTalk is the first game's Talk press on seat.
func (t *townScreen) askFileTalk(seat *innSeat, req *innTalkRequest) {
	if seat.hire() {
		req.candidate = seat.word.npc
	} else {
		t.composeShopFaces()
	}
}

func (t *townScreen) canTalk(word innOffer) bool {
	return !word.checksLiveConditions() || word.availableTo(t.campaignTown().stageState())
}

func (t *townScreen) originalTopic(word innOffer) bool {
	r, ok := t.campaignTown().talkRow(word)
	return ok && slices.ContainsFunc(secondBook().offerRows(), r.Equal)
}

// Only unchanged topics share the first word (R2-ENGINE-498).
func (t *townScreen) askSectionTalk(seat *innSeat, req *innTalkRequest) {
	t.raiseShownRoomEvent(roomEventTalk)
	if seat.hire() {
		req.key = fmt.Sprintf("npc%dabout", seat.word.npc)
		return
	}
	word := seat.word
	if c := t.state(); c != nil {
		if first, ok := c.innWord(word.npc); ok && first.topic != word.topic && t.originalTopic(first) && t.originalTopic(word) {
			word = first
		}
	}
	req.key, req.choice, req.section = secondTalkKey(word.npc, word.topic), word, true
}

// pressSquadHire hires or returns the squad of mercenary type npc.
func pressSquadHire(t *townScreen, npc int) ui.TownAction {
	t.pressMercenary(npc)
	return ui.TownAction{}
}

// speakHire makes req the dialogue talk of the hire it names, a page that names
// no speaker said by himself; false for one that does not read.
func (t *townScreen) speakHire(req *innTalkRequest, talk town.TalkDialogue) bool {
	row := town.ChapterOffer(0, 0, req.npc, 0)
	row.Talk = talk
	payload, voices, route, ok := t.rowTalk(row)
	if ok {
		req.key, req.section, req.plain, req.loaded = "", false, true, true
		req.payload, req.voices, req.route = payload, voices, route
	}
	return ok
}

// answerHire opens what the mods' own hire of word says to Hire: that he comes, or
// that he rests. A purse too short has no answer, as with a hire of the game.
func (t *townScreen) answerHire(word innOffer, comes, rests bool) ui.TownAction {
	c := t.state()
	r, ok := c.hireProfile().row(word.npc)
	if !ok || !comes && !rests {
		return ui.TownAction{}
	}
	talk := r.says(c.hireState(), func(row town.OfferRow) town.TalkDialogue {
		if comes {
			return row.Accept
		}
		return row.Reject
	})
	req := innTalkRequest{building: TownTavern, npc: word.npc, choice: word}
	if talk.Name == "" || !t.speakHire(&req, talk) {
		return ui.TownAction{}
	}
	action, _ := t.startInnTalk(t.innProfile(), req)
	return action
}

// pressSeatHire hires or fires the campaign's hire npc; a refusal with a text
// opens it.
func pressSeatHire(t *townScreen, npc int) ui.TownAction {
	c := t.state()
	fired := c.hired(npc)
	word, _ := c.innWord(npc)
	key := c.seatHire(npc)
	switch {
	case fired:
		t.raiseShownRoomEvent(roomEventDismiss)
	case c.hired(npc):
		t.raiseShownRoomEvent(roomEventHire)
	default:
		t.raiseShownRoomEvent(roomEventHireShort)
	}
	if key != "" {
		return t.openTownText(key)
	}
	if mapload.OwnHire(npc) && !fired {
		return t.answerHire(word, c.hired(npc), word.kind != 1)
	}
	return ui.TownAction{}
}

// innButtonSlot is button b's caption slot. A button with a fire caption
// shows its fire slot on a selected hire seat that is hired, its caption
// slot on any other selected hire seat and none without one (TOWN-391,
// TOWN-392, R2-ENGINE-246); any other button shows its caption slot.
func innButtonSlot(b town.ButtonSpec, hireSeat, hired bool) *int {
	switch {
	case b.Fire == nil:
		return b.Caption
	case !hireSeat:
		return nil
	case hired:
		return b.Fire
	}
	return b.Caption
}

// roomButtonCaption is button b's caption: the host's text, else its engine
// word, else its slot's main text word.
func (in *InstallResources) roomButtonCaption(b town.ButtonSpec, hireSeat, hired bool) string {
	if b.Text != "" {
		return b.Text
	}
	if b.Word != "" {
		return in.engineWord(b.Word)
	}
	if slot := innButtonSlot(b, hireSeat, hired); slot != nil {
		return mainWord(&in.Words, *slot, b.Authored)
	}
	return ""
}

// innButtonVerbs maps a page button's name to its verb. Leave is the session
// Inn page's Exit, on the original's third plaque.
var innButtonVerbs = map[string]innVerb{"hire": innHire, "talk": innTalk, "exit": innExit, "leave": innExit, "get": innGet, "about": innAbout}

// innButtonVerb maps a control name to its inn verb; the Sleep control is
// recognised by the one test sleep.go owns.
func innButtonVerb(name string) (innVerb, bool) {
	if sleepControlName(name) {
		return innSleep, true
	}
	verb, ok := innButtonVerbs[name]
	return verb, ok
}

func innControl(p innProfile, home *Town, seats []innSeat, selected, exitRow int, name string, button int) (ui.TownSquareControl, bool) {
	var seat *innSeat
	if selected >= 0 && selected < len(seats) {
		seat = &seats[selected]
	}
	verb, found := innButtonVerb(name)
	if found && (verb == innGet || verb == innAbout) {
		return ui.TownSquareControl{Kind: ui.TownSquareControlButton, Door: button}, true
	}
	if !found || !innButtons(p, home, seat, true)[verb] {
		return ui.TownSquareControl{}, false
	}
	row := selected + 1
	if verb == innSleep {
		row = 0
	}
	if verb == innExit {
		row = exitRow
	}
	if verb == innTalk && seat.hire() {
		return ui.TownSquareControl{Kind: ui.TownSquareControlButton, Door: button}, true
	}
	return ui.TownSquareControl{Kind: ui.TownSquareControlDoor, Door: row}, true
}

func (t *townScreen) TownSquareButton(i int) ui.TownAction {
	d := t.townDescription()
	r := t.pageRoom(d.Room(t.roomName()))
	if r == nil || i < 0 || i >= len(r.Buttons) {
		return ui.TownAction{}
	}
	seats, _ := t.innPageSeats()
	selected := t.composed.seat
	verb, ok := innButtonVerb(r.Buttons[i].Name)
	if !ok {
		return ui.TownAction{}
	}
	// About quest requests Talk on its release while the page lists offers or
	// rewards, chosen card or none (R2-ENGINE-3930).
	if verb == innAbout && len(seats) != 0 && !t.holdsInnQuest() {
		t.raiseShownRoomEvent(roomEventTalk)
	}
	if selected < 0 || selected >= len(seats) {
		return ui.TownAction{}
	}
	return t.innAction(t.innProfile(), &seats[selected], verb)
}

type innTalkRequest struct {
	building       TownBuilding
	offer          TownOffer
	npc, candidate int
	key            string
	choice         innOffer
	section        bool
	plain, loaded  bool
	payload        []byte
	// voices and giver go to the talk's page state (townDialogueState).
	voices []string
	giver  int
	// route leads through a talk whose pages offer replies, nil for any
	// other; standIn speaks for a record of the install's text.
	route   *talkWalk
	standIn speakerStandIn
}

// bindTalkRow keeps the chosen topic through the reply that grants it.
func (t *townScreen) bindTalkRow(req innTalkRequest) innTalkRequest {
	if req.plain || req.loaded || req.candidate != 0 || req.building != TownTavern || !req.section && req.key != "" {
		return req
	}
	r, ok := t.campaignTown().talkRow(req.choice)
	if !ok {
		return req
	}
	payload, voices, route, ok := t.rowTalk(r)
	if !ok {
		req.standIn = speakerStandIn{npc: r.NPC, speaker: r.Speaker}
		return req
	}
	// The recordings of the install's section do not speak a mod's words.
	req.payload, req.voices, req.route, req.loaded, req.key = payload, voices, route, true, ""
	t.sess.Town.hearOnce(t.campaignTown().book().offerTable(), r)
	return req
}

// startInnTalk opens one cursor and applies the profile's quest timing. A section
// applies its chosen word to the campaign.
// File and section sources retain their distinct missing-text policies.
func (t *townScreen) startInnTalk(p innProfile, req innTalkRequest) (ui.TownAction, bool) {
	// A talk one of whose replies takes the mission gives it, and the talk's
	// companion, at that reply.
	req = t.bindTalkRow(req)
	waits := req.route.takes()
	if !waits {
		p.opening(t, req)
	}
	wasOpen := t.room == roomTalk
	if req.candidate != 0 {
		t.resetTownSpeech()
		t.room, t.dialogueBuilding, t.npc, t.offer = roomTalk, TownTavern, 0, TownOffer{}
		t.mercenaryTalk, t.talkDiagnostic = req.candidate, ""
		t.composeShopFaces()
	}
	payload := req.payload
	if !req.loaded {
		var err error
		if payload, err = p.talk.text(t, req); err != nil {
			return ui.TownAction{Msg: err.Error()}, false
		}
	}
	if req.section && !waits {
		t.state().talkTo(req.choice)
	}
	if payload == nil && req.candidate == 0 && !req.loaded {
		if !req.section {
			return ui.TownAction{}, false
		}
		// R2-ENGINE-5163: a talk without its section says the fixed line.
		// TalkTo has run, so the page's close owes nothing (R2-ENGINE-343).
		t.endInnTalk(req.choice)
		payload = fmt.Appendf(nil, "<NPC=%d,PART=1>\r\nNothing to say", req.choice.npc)
		req.section = false
	}
	wasOpen = p.talk.turn(t, req, wasOpen)
	t.talkPage().openSection(req.key, payload)
	if req.candidate == 0 {
		t.resetTownSpeech()
	}
	t.route, t.standIn = req.route, req.standIn
	standFace := 0
	if req.building != TownTavern && t.sess != nil {
		if home := t.sess.Town; home.addedHandoutTown(req.building, 0, req.offer.Mission) == home.townID() {
			standFace = buildingFace(req.building)
		}
	}
	read := t.openTalk(t, payload, wasOpen, standFace)
	if t.route != nil {
		var take func()
		if waits {
			take = func() {
				if t.canTalk(req.choice) {
					p.taken(t, req)
				}
			}
		}
		t.giveAtReply(t.route, take)
		t.route.show(1)
	}
	t.dialogue.voices, t.dialogue.giver = req.voices, req.giver
	if req.candidate != 0 {
		t.dialogue.hasPortrait = true
		if !read {
			t.talkDiagnostic = fmt.Sprintf("Mercenary dialogue unavailable: npc%02d", req.candidate)
		}
	}
	if !waits {
		p.opened(t, req)
	}
	return ui.TownAction{}, true
}

// fileTalkText is the text of the file the town names for req.
func (t *townScreen) fileTalkText(req innTalkRequest) ([]byte, error) {
	if req.candidate != 0 {
		return t.townPayload(), nil
	}
	return t.townPayloadFor(req.building, req.offer, req.npc), nil
}

// sectionTalkText is the text of req's section of the town text file.
func (t *townScreen) sectionTalkText(req innTalkRequest) ([]byte, error) {
	return townTalkPayload(t.in, townTalkSection(req.key))
}

// turnToFileTalk moves the screen to the talk room; a hire's talk stands there
// already.
func (t *townScreen) turnToFileTalk(req innTalkRequest, wasOpen bool) bool {
	if req.candidate == 0 {
		t.room, t.dialogueBuilding, t.npc, t.offer = roomTalk, req.building, req.npc, req.offer
		t.mercenaryTalk, t.talkDiagnostic = 0, ""
	}
	return wasOpen
}

// turnToSectionTalk opens the talk over the page, its speakers the carried
// party's; every such talk is a new one.
func (t *townScreen) turnToSectionTalk(req innTalkRequest, _ bool) bool {
	if t.adapter == nil {
		t.adapter = destinationTownCampaign{t}
		t.defaults = secondDefaultTownDescription()
	}
	if req.section && !req.route.takes() {
		t.state().talking = &req.choice
	}
	t.resolver = t.townSpeakers()
	// An opened once talk has left the seats.
	t.seatActor(t.resolver, req.choice)
	return false
}

// seatActor gives r the figure of the person seated with word. A talker a mod
// gave a picture of his own keeps that picture.
func (t *townScreen) seatActor(r speakerResolver, word innOffer) {
	_, controlled := tableEdition(t.in.Table).PartyIdentity(word.npc)
	if word.speaker() && !controlled && t.in.NPCFaces[int32(word.npc)].Kind == data.NPCModPicture {
		return
	}
	if p, _, ok := t.innGuest(word.npc); ok {
		r.campaignActors[word.npc] = p
	}
}

// noTalkEffect is a row's answer to a moment of a talk it takes no part in.
func noTalkEffect(*townScreen, innTalkRequest) {}

// queueOffer gives the mission of the opened talk req: a tavern's waits in the
// visit's queue, another building's is taken at once.
func (t *townScreen) queueOffer(req innTalkRequest) {
	if req.plain || req.candidate != 0 || req.offer.Mission <= 0 || req.offer.Index < 0 || t.sess.Town == nil {
		return
	}
	if req.building == TownTavern {
		t.innQueue = append(t.innQueue, req.offer.Mission)
	} else if mission, ok := t.sess.Town.Take(req.building, req.offer.Index); ok {
		t.sess.Town.registerOfferedMission(mission)
		t.markWorldSelected(mission)
	}
}

// figureObject is the talk object of the figure a mod names.
func figureObject(fig mod.TavernFigure) tavernTalkObject {
	return tavernTalkObject{live: -1, hero: fig.Hero, mage: fig.Mage, human: !fig.Hero, sheet: fig.Sheet}
}

// platoonTalkObject is the object a Platoon record of mercenary type typ
// stands for: the first carried member of that type, else the stock unit of
// that type, which counts as live after the party.
func platoonTalkObject(typ int, party []mapload.PartyMember) tavernTalkObject {
	o := tavernTalkObject{live: len(party), sheet: typ, stock: typ, human: typ > 0 && !mapload.TableEdition(nil).TavernUnit(typ)}
	for i, p := range party {
		if p.Membership().Matches(mapload.TavernMember, typ) {
			o.live, o.stock = i, 0
			break
		}
	}
	return o
}

func (t *townScreen) wordTaken(req innTalkRequest) {
	if req.section {
		t.state().talkTo(req.choice)
		t.endInnTalk(req.choice)
	}
}

// Register at the reply so a SAVE in the room holds the mission and globals together.
func (t *townScreen) offerTaken(req innTalkRequest) {
	if req.offer.Index < 0 {
		return
	}
	t.joinAtOpen(req)
	if req.offer.Mission > 0 && t.sess.Town.registerInnMission(req.offer.Mission) {
		t.markWorldSelected(req.offer.Mission)
	}
}

// joinAtOpen adds the companions of the tavern talk req to the party.
func (t *townScreen) joinAtOpen(req innTalkRequest) {
	if !req.plain && req.building == TownTavern && req.candidate == 0 && t.sess.joinAtTalk(t.in.townInstall(), req.offer.NPC) {
		t.composeShopFaces()
	}
}

package game

import (
	"fmt"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/text"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// innTalkText is an inn profile's town conversation text source: a path
// row reads the first game's file the town names; a section row reads a
// section key of the town text file. Every row names both fields.
type innTalkText struct {
	section bool
	hireKey string
}

// innProfile is one Inn row; every row names every field. actors are the
// ways the row finds the person behind a seat's NPC number, tried in order.
// talkers are its talk seats, of the live offers less the missions heard in
// the visit or of the talk options. pressHire is the press of a hire seat and
// doubleClick the verb of a double click on any seat. opening and opened run
// before and after a talk opens; a talk that waits for a reply runs neither,
// and the reply that takes its mission runs taken's answer.
type innProfile struct {
	talkers                     func(home *Town, options []innOffer, heard []int) []innSeat
	actors                      []innActorSource
	pressHire                   func(t *townScreen, npc int) ui.TownAction
	doubleClick                 innVerb
	opening, opened             func(t *townScreen, req innTalkRequest)
	taken                       func(t *townScreen, req innTalkRequest) func()
	leaveScene, soundBeforeTalk bool
	hire                        *hireProfile
	talkText                    innTalkText
	rows                        innRowProfile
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
}

// innBoard is what a map visit's Inn page shows of its row; the zero board
// is a page of the room's own seats, captions and tip. cards: the page
// seats its cards in the room's quest seat grid under the map-quests
// plaques. visitPage: a map visit shows this page, not the delivery list.
// hidesTip: the room's tip is not shown. awardCaption: the main text row
// each caption takes while the page lists a reward; awardColumns: the
// reward list's cells per row (the list takes the cards' first cell and
// steps).
type innBoard struct {
	cards, visitPage, hidesTip bool
	awardCaption               map[int]int
	awardColumns               int
}

// pageBoard is the shown page's board: its row's on a map visit's page, the
// zero board on any other page.
func (t *townScreen) pageBoard() innBoard {
	if t == nil || t.visit == nil {
		return innBoard{}
	}
	return t.innProfile().board
}

// keepFont is the page font of a page that draws in the page's own font.
func keepFont(_ *InstallResources, base *text.Font) *text.Font { return base }

// cardPageFont is the page font of a page that draws in the card font.
func cardPageFont(in *InstallResources, _ *text.Font) *text.Font { return in.missionCardFont() }

// campaignSeatList is the seat list of the campaign's hires and talkers.
func campaignSeatList(t *townScreen, p innProfile) ([]innSeat, int) {
	options, hires := t.campaignTown().innInput(p)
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
// option with that NPC key (R2-ENGINE-968, R2-ENGINE-220, DIV-2635); its rows
// are Sleep, then HIRE or FIRE per hire seat (R2-ENGINE-246) and TALK per
// talk seat, then the exit. The chapter's rows are its talk seats only, one
// with nothing to say listed and choosable, which is REG-SCN-064's zero arm.
// The session row is the bank's with the session map Inn's page: its quest
// cards as seats, the GIVEN mark in the card font, no card selected at entry
// and the session board.
var hostInnProfiles map[town.InnMode]*innProfile

// The rows are set in init: their seat functions reach the profile lookup,
// which a package-level initializer may not.
func init() {
	hostInnProfiles = map[town.InnMode]*innProfile{
		town.InnChapter: {talkers: offerTalkers, actors: []innActorSource{actorTokens}, pressHire: pressSquadHire, doubleClick: innNoVerb,
			opening: (*townScreen).joinAtOpen, opened: (*townScreen).queueOffer, taken: (*townScreen).offerTaken,
			leaveScene: false, soundBeforeTalk: false, hire: &tavernHires, talkText: innTalkText{section: false, hireKey: ""},
			rows: innRowProfile{sleep: false, hires: false, selects: false, talk: "NPC %-3d  %s", topic: [2]string{"nothing to say", "wants to talk"},
				hire: "", fire: "", quiet: "the tavern is quiet - nobody here has work in this chapter", exit: ""},
			seatList: campaignSeatList, pageSeats: campaignPageSeats, mark: secondInnHiredMark, markAppearance: nil,
			pageFont: keepFont, openSeat: 0, board: innBoard{cards: false, visitPage: false, hidesTip: false, awardCaption: nil, awardColumns: 0}},
		town.InnBank: {talkers: optionTalkers, actors: []innActorSource{actorIdentity, actorHire, actorKeyed}, pressHire: pressSeatHire, doubleClick: innActivate,
			opening: noTalkEffect, opened: noTalkEffect, taken: (*townScreen).wordTaken,
			leaveScene: true, soundBeforeTalk: true, hire: &bankHires, talkText: innTalkText{section: true, hireKey: "npc%dabout"},
			rows: innRowProfile{sleep: true, hires: true, selects: true, talk: "TALK %d%s", topic: [2]string{"", ""},
				hire: "HIRE %d", fire: "FIRE %d", quiet: "", exit: secondInnExit},
			seatList: campaignSeatList, pageSeats: campaignPageSeats, mark: secondInnHiredMark, markAppearance: nil,
			pageFont: keepFont, openSeat: 0, board: innBoard{cards: false, visitPage: false, hidesTip: false, awardCaption: nil, awardColumns: 0}},
		innSessionMode: {talkers: optionTalkers, actors: []innActorSource{actorIdentity, actorHire, actorKeyed}, pressHire: pressSeatHire, doubleClick: innActivate,
			opening: noTalkEffect, opened: noTalkEffect, taken: (*townScreen).wordTaken,
			leaveScene: true, soundBeforeTalk: true, hire: &bankHires, talkText: innTalkText{section: true, hireKey: "npc%dabout"},
			rows: innRowProfile{sleep: true, hires: true, selects: true, talk: "TALK %d%s", topic: [2]string{"", ""},
				hire: "HIRE %d", fire: "FIRE %d", quiet: "", exit: secondInnExit},
			seatList: questSeatList, pageSeats: questPageSeats, mark: mainSlotQuestGiven,
			markAppearance: &town.SeatAppearance{Captions: []town.SeatCaption{{Value: "hired", Place: int(ui.RoomCaptionMark)}, {Value: "price", Place: int(ui.RoomCaptionBottomLeft)}}},
			pageFont:       cardPageFont, openSeat: -1, board: innBoard{cards: true, visitPage: true, hidesTip: true, awardColumns: 3,
				awardCaption: map[int]int{mainSlotGetQuest: mainSlotGetAward, mainSlotAboutQuest: mainSlotAboutAward}}},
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
	if !t.questPage() {
		return false
	}
	seats := t.questSeats()
	return len(seats) > 0 && seats[0].quest.Kind == 0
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

func innTalkRows(rows []TownOffer) []innSeat {
	var out []innSeat
	for _, o := range rows {
		out = append(out, innSeat{word: innOffer{npc: o.NPC, topic: o.Mission}, index: o.Index})
	}
	return out
}

// innRoster is the row's talk seats in order.
func innRoster(p innProfile, home *Town, options []innOffer, heard ...int) []innSeat {
	return p.talkers(home, options, heard)
}

// offerTalkers are the live offers, the missions heard counted as taken.
func offerTalkers(home *Town, _ []innOffer, heard []int) []innSeat {
	return innTalkRows(home.offersHeard(TownTavern, heard))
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

// innSeats lists hires and talkers.
func innSeats(p innProfile, home *Town, options, hires []innOffer, heard ...int) ([]innSeat, int) {
	var out []innSeat
	for _, o := range hires {
		out = append(out, innSeat{word: o})
	}
	n := len(out)
	for _, s := range innRoster(p, home, options, heard...) {
		out = append(out, s)
	}
	return out, n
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
		if person, ok := innActorBy(way, p.hire, npc, in); ok {
			return person
		}
	}
	return innPerson{}
}

// innActorBy is the person way finds behind npc with hire profile hire, ok
// false when the way does not answer for npc.
func innActorBy(way innActorSource, hire *hireProfile, npc int, in innActorInput) (innPerson, bool) {
	switch way {
	case actorIdentity:
		for _, m := range in.party {
			if m.Membership().Matches(mapload.CompanionMember, npc) || m.Membership().Matches(mapload.CampaignMember, npc) {
				return innPerson{member: m, known: true}, true
			}
		}
	case actorHire:
		if hire == nil {
			return innPerson{}, false
		}
		if _, ok := hire.row(npc); ok {
			s := in.campaign.hireState()
			s.table = in.install.Table
			members, ok := hireMembers(hire, s, npc, 1)
			if !ok {
				return innPerson{}, true
			}
			return innPerson{member: members[0], known: true}, true
		}
	case actorTokens:
		return tokenActor(npc, in), true
	case actorKeyed:
		if _, ok := tableEdition(in.install.Table).PartyIdentity(npc); ok {
			m, ok := in.install.townInstall().character(mapload.CharacterSpec{NPC: int32(npc)}, in.install.localizedNPCName(npc-1, ""), in.party)
			return innPerson{member: m, known: ok}, true
		}
		m, ok := mapload.CampaignActor(in.install.Table, mapload.CampaignActorSpec{Profile: mapload.CampaignActorProfile{ServerBase: int32(npc), PlayerCharacter: true, UnitPerson: true}}, nil)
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
		return innPerson{object: tavernTalkObject{live: -1, hero: fig.Hero, mage: fig.Mage, human: !fig.Hero, sheet: fig.Sheet}}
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
		// A price above the purse leaves the button on; the press is refused
		// with its sound (SHOP-322, R2-ENGINE-496).
		buttons[innHire] = seat.hire()
		buttons[innTalk] = true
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
		// Exit's leave sound is requested at its press (R2-ENGINE-3930); a
		// row or key reaching it asks here.
		switch {
		case !p.leaveScene:
		case t.composed != nil && t.composed.leaveAsked:
			t.composed.leaveAsked = false
		default:
			t.raiseShownRoomEvent(roomEventLeave)
		}
		if p.leaveScene && t.visit == nil {
			t.squareView().LeaveRoom(t.roomName())
		} else {
			t.Back()
		}
	case innHire:
		if seat == nil || !seat.hire() {
			return ui.TownAction{}
		}
		return p.pressHire(t, seat.word.npc)
	case innTalk:
		if seat == nil || !innButtons(p, t.sess.Town, seat, false)[innTalk] {
			return ui.TownAction{}
		}
		if p.soundBeforeTalk && !seat.hire() {
			t.raiseShownRoomEvent(roomEventTalk)
		}
		req := innTalkRequest{building: TownTavern, offer: seat.offer(), npc: seat.word.npc}
		if seat.hire() {
			if p.talkText.section {
				req.key = fmt.Sprintf(p.talkText.hireKey, seat.word.npc)
			} else {
				req.candidate = seat.word.npc
			}
		} else {
			if p.talkText.section {
				word := seat.word
				if c := t.state(); c != nil {
					if first, ok := c.innWord(seat.word.npc); ok {
						word = first
					}
				}
				req.key, req.word = secondTalkKey(word.npc, word.topic), &word
			}
			if !p.talkText.section {
				t.composeShopFaces()
			}
		}
		action, _ := t.startInnTalk(p, req)
		if !p.soundBeforeTalk {
			t.raiseRoomEvent(roomTavern, roomEventTalk)
		}
		return action
	}
	return ui.TownAction{}
}

// pressSquadHire hires or returns the squad of mercenary type npc.
func pressSquadHire(t *townScreen, npc int) ui.TownAction {
	t.pressMercenary(npc)
	return ui.TownAction{}
}

// pressSeatHire hires or fires the campaign's hire npc; a refusal with a text
// opens it.
func pressSeatHire(t *townScreen, npc int) ui.TownAction {
	c := t.state()
	fired := c.hired(npc)
	key := c.seatHire(npc)
	switch {
	case fired:
		t.raiseShownRoomEvent(roomEventDismiss)
	case c.hired(npc):
		t.raiseShownRoomEvent(roomEventHire)
	case key != "":
		t.raiseShownRoomEvent(roomEventHireShort)
	}
	if key != "" {
		return t.openTownText(key)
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

// roomButtonCaption is button b's caption: its engine word, else its slot's
// main text word.
func (in *InstallResources) roomButtonCaption(b town.ButtonSpec, hireSeat, hired bool) string {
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
	// About quest requests Talk on its release while the page lists cards,
	// chosen card or none (R2-ENGINE-3930).
	if verb == innAbout && len(seats) != 0 {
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
	word           *innOffer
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

// talkRowOf is the campaign's row behind talk req; none for a hire's talk, a
// report or another building's.
func (t *townScreen) talkRowOf(req innTalkRequest) (town.OfferRow, bool) {
	switch {
	case req.plain || req.loaded || req.candidate != 0 || req.building != TownTavern:
		return town.OfferRow{}, false
	case req.word != nil:
		if !req.word.speaker() {
			return town.OfferRow{}, false
		}
		return t.campaignTown().talkRow(req.word.npc, req.word.topic)
	case req.key != "":
		// A section with no talk word is a hire's own text.
		return town.OfferRow{}, false
	}
	return t.campaignTown().talkRow(req.npc, req.offer.Mission)
}

// bindTalkRow gives req the talk its row states: a dialogue of the row's mod
// in place of the install's text, or the row's speaker over that text.
func (t *townScreen) bindTalkRow(req innTalkRequest) innTalkRequest {
	r, ok := t.talkRowOf(req)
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
	t.sess.Town.hearOnce(r)
	return req
}

// startInnTalk opens one cursor and applies the profile's quest timing. Only a
// section row's request has a word, whose talk applies to the campaign.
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
		if p.talkText.section {
			var err error
			payload, err = townTalkPayload(t.in, townTalkSection(req.key))
			if err != nil {
				return ui.TownAction{Msg: err.Error()}, false
			}
		} else if req.candidate != 0 {
			payload = t.townPayload()
		} else {
			payload = t.townPayloadFor(req.building, req.offer, req.npc)
		}
	}
	if req.word != nil && !waits {
		t.state().talkTo(*req.word)
	}
	if payload == nil && p.talkText.section && req.word != nil && req.candidate == 0 && !req.loaded {
		// R2-ENGINE-5163: a talk without its section says the fixed line.
		// TalkTo has run, so the page's close owes nothing (R2-ENGINE-343).
		t.endInnTalk(*req.word)
		payload = fmt.Appendf(nil, "<NPC=%d,PART=1>\r\nNothing to say", req.word.npc)
		req.word = nil
	}
	if payload == nil && req.candidate == 0 && !req.loaded {
		if req.word != nil {
			t.endInnTalk(*req.word)
		}
		return ui.TownAction{}, false
	}
	if p.talkText.section {
		if t.adapter == nil {
			t.adapter = destinationTownCampaign{t}
			t.defaults = secondDefaultTownDescription()
		}
		if req.word != nil && !waits {
			t.state().talking = req.word
		}
		wasOpen = false
	} else if req.candidate == 0 {
		t.room, t.dialogueBuilding, t.npc, t.offer = roomTalk, req.building, req.npc, req.offer
		t.mercenaryTalk, t.talkDiagnostic = 0, ""
	}
	t.talkPage().openSection(req.key, payload)
	if req.candidate == 0 {
		t.resetTownSpeech()
	}
	if p.talkText.section {
		t.resolver = t.townSpeakers()
	}
	t.route, t.standIn = req.route, req.standIn
	read := t.openTalk(t, payload, wasOpen)
	if t.route != nil {
		var take func()
		if waits {
			take = p.taken(t, req)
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

// wordTaken is what the reply that takes the mission of talk req does, nil for
// a talk with no word: the word's talk applies and ends at once.
func (t *townScreen) wordTaken(req innTalkRequest) func() {
	if req.word == nil {
		return nil
	}
	word := *req.word
	return func() {
		t.state().talkTo(word)
		t.endInnTalk(word)
	}
}

// offerTaken is what the reply that takes the mission of talk req does, nil
// for a talk with none: the companion of the talk joins, and the mission is
// registered at once, so that a SAVE in the room holds it with the globals
// the reply sets.
func (t *townScreen) offerTaken(req innTalkRequest) func() {
	if req.offer.Mission <= 0 || req.offer.Index < 0 {
		return nil
	}
	return func() {
		t.joinAtOpen(req)
		if t.sess.Town.registerInnMission(req.offer.Mission) {
			t.markWorldSelected(req.offer.Mission)
		}
	}
}

// joinAtOpen adds the companions of the tavern talk req to the party.
func (t *townScreen) joinAtOpen(req innTalkRequest) {
	if !req.plain && req.building == TownTavern && req.candidate == 0 && t.sess.joinAtTalk(t.in.townInstall(), req.offer.NPC) {
		t.composeShopFaces()
	}
}

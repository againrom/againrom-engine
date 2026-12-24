package game

import (
	"slices"
	"sort"

	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
	"againrom/pkg/town"
)

// initialPlayerPurse is written when the campaign participant is created. It
// belongs to the player-level campaign state represented by Town, not to a
// hero, inventory subject, or UI label. PARTY-MONEY-024 establishes the
// shipped participant factory's value and that a later companion join adds
// zero to it.
const initialPlayerPurse = 100

// TownBuilding names which of a chapter's three offer lists a row came from
// (REG-SCN-064: the tavern's InnMission, the shop's ShopMission and the
// school's TCMission, one reader each).
type TownBuilding int

const (
	// TownTavern is the inn — the per-NPC list, and the only one of the
	// three that pairs with a second array.
	TownTavern TownBuilding = iota
	// TownShop is the shop, whose section also carries the two price
	// bounds.
	TownShop
	// TownSchool is `TC` — REG-SCN-064 established that the view reading
	// TCMission is the school's.
	TownSchool
	// TownGate is no building and names no offer list. It is the source of the
	// line the gate answers with when nothing is on offer (TOWN-475).
	TownGate
)

func (b TownBuilding) String() string {
	switch b {
	case TownTavern:
		return "tavern"
	case TownShop:
		return "shop"
	case TownSchool:
		return "school"
	case TownGate:
		return "gate"
	}
	return "unknown"
}

// offerRef addresses one element of one building's list in one chapter: the
// three coordinates that make an offer unique across a whole campaign. It is
// the key of the consumed set, which is what "the shop removed element 0"
// becomes here — a mark rather than a mutation, so the Campaign a Town was
// built over stays exactly what the registry said.
type offerRef struct {
	chapter  int
	building TownBuilding
	index    int
}

// TownOffer is one row of a building's list as the town shows it: which
// element it is, what mission it holds, and — for the tavern alone — the NPC
// holding it.
//
// Mission IS ZERO FOR THE INN'S SENTINEL and for nothing else. REG-SCN-064:
// InnMission[i] == 0 means the NPC at InnNPC[i] has nothing to give, and the
// original's zero arm speaks a line and queues nothing. So a zero here is a
// row that is shown, can be spoken to, and yields no mission — not a row that
// is missing.
type TownOffer struct {
	Index   int
	Mission int
	NPC     int
}

// Town owns current campaign progress, consumed offers, visit history and
// the resources that survive a mission. The current main also exists before
// any town building has opened; entering a side mission does not replace it.
type Town struct {
	second *secondCampaign
	// globals is the campaign's store of mod globals (modGlobalStore); nil
	// at a new campaign, whose globals are at their initials.
	globals modGlobalStore
	// registers is the campaign's state of the mods' document registers
	// (modRegisterStore); nil at a new campaign.
	registers modRegisterStore
	// reports is the campaign's reports of won mod missions
	// (modReportStore); nil at a new campaign.
	reports modReportStore
	// dead are the registry keys of the characters dead in the registry
	// (carryRegistryDead), sorted; nil at a new campaign.
	dead []string
	// locations are each party member's world-map place
	// (characterLocations), sorted by member key; nil at a new campaign.
	locations characterLocations
	// talk is the one town talk cursor of both games: the page cursor of the
	// open conversation, whose part is the last attempted, including a failed
	// lookup. It lives here, not on a town screen, because the second game
	// rebuilds its screen on every visit and its save admission reads the
	// cursor with no screen.
	talk talkCursor
	// guest is the mod mission a guest plays while the town waits, or the
	// guest who won it and waits for the town's grant; nil when there is none.
	guest       *guestMission
	camp        Campaign
	cityObjects *cityObjectTopology
	// progress holds ordinary current campaign records when present.
	progress *campaignProgress
	records  campaignRecords
	// main owns native progress until an ordinary campaign record supplies it.
	main     int
	selected int

	// open latches the first time the campaign reaches a town offer and is
	// never cleared.
	open bool

	gold int

	// knowledge is the local Player's Diary the last won mission ended with. It
	// is replaced whole, never edited, and a new campaign starts without one.
	knowledge []sim.SavedDiary

	// tally is the local Player's counts the last mission ended with.
	tally sim.PlayerTally
	// leaves are the option, panel and view leaves the last mission left;
	// nil in a town no mission of this session came home to, whose SAVE takes
	// the loaded file's. Replaced whole, never edited.
	leaves []sav.CityStateRecordData

	// playerColor is the local Player's +0x44 the last mission or a town LOAD
	// left; 0, the constructor's value, before either (SAV-1359).
	playerColor uint8

	trace traceFlags

	// loadedMark is set by a LOAD that gives the local Player a colour of a
	// map; the second game then draws its marks in that colour for the rest of
	// the session, new missions included (R2-ENGINE-5673). A SAVE holds none.
	loadedMark bool

	// tavernIDs is the campaign's one id allocator while the party is in
	// town: a won mission (takeRuntimeIDs) or a LOAD (loadedTavernIDs) sets
	// it, each tavern entry goes on from it (enterTavern), and the next
	// mission's World takes it over (seatRuntimeIDs); nil before either.
	// partyIDs are the ids of the party's members by member id.
	// tavernStockIDs are the ids the last entry gave the stock units of types
	// 1..15, nil before it, when the walk takes the rule's phase; replaced
	// whole, never edited.
	tavernIDs      *sim.RuntimeIDSet
	partyIDs       map[string]uint32
	tavernStockIDs []uint32

	// A mission is marked once and paid on that same transition.
	won map[int]bool

	available map[int]bool

	// audience answers the companion and hero conditions of the rows the
	// town offers, from the session's party (CampaignSession.bindAudience);
	// nil admits them.
	audience func() *offerAudience

	// mercPermanent is the campaign's permanent mercenary list of a town
	// without loaded campaign progress, which keeps it in progress instead
	// (permanentMercenaries). One list serves every chapter town. Replaced
	// whole, never edited in place.
	mercPermanent []int

	// townState is the state of the town the party belongs to: its consumed
	// offers and its tavern's mercenaries, keyed by the town's catalog ID.
	townState
	// others are the states of the campaign's other chapter towns, by town
	// ID. Travel swaps the party's town in and out; the map is replaced,
	// never edited in place, so a copied Town keeps its own.
	others map[int]townState

	offerLabels *currentOfferLabels

	// Consumed native campaign grants, separate from the immutable registry.
	// Original campaigns keep their current AddHero array in progress.
	heroGrants map[int]bool

	// cityGroups is the Player's group membership, replaced and never edited
	// in place so a copied Town shares it.
	cityGroups []cityLiveGroup
	// cityGroupsLoaded marks groups a LOAD read from a file; only those lose
	// an emptied group from the live list at a committed SAVE
	// (pruneCityGroupsForSave).
	cityGroupsLoaded bool

	// documents is the campaign's document collection: one append-only list
	// of (value, kind) pairs, deduplicated on the pair, in the order the
	// campaign granted them (REG-SCN-097).
	//
	// IT IS TOWN STATE FOR THE REASON EVERY OTHER FIELD HERE IS: it survives
	// a mission, it belongs to the campaign rather than to a world, and it is
	// what a save carries. The original owns it on the campaign record at
	// `app+0x548` and this build has no such record; Town is where this
	// build already keeps what survives a mission.
	documents []Document

	// docMission is the highest mission whose grants have been collected, and
	// it is the whole of REG-SCN-097's monotonic guard: the original's loader
	// runs only for a mission STRICTLY HIGHER than the current one and
	// returns 0 for a lower one, so replaying an earlier mission grants
	// nothing a second time.
	//
	// THAT CLAUSE IS MEDIUM (REG-SCN-097's own confidence line: one compare
	// read in a decompiled caller, with the campaign's mission sequence never
	// driven), so this field reproduces a guard research states rather than a
	// guard research proved. The append is deduplicated on the pair as well,
	// which is High, so the guard's failure mode here is a missing grant
	// rather than a duplicated one.
	docMission int

	// docPayload is the Againrom-only payload read from the carrier pairs of
	// the loaded SAV's document list, held from LOAD to the next SAVE and
	// written back as one block. docPayloadError says why carriers that were
	// present did not decode; they are then dropped. Neither is a document:
	// no panel, grant or counter sees them.
	docPayload      *sav.DocPayload
	docPayloadError string

	// lastMap is the map name of the last mission played, without its
	// directory, as a town SAV's head names it: every pure original town in
	// the lawful corpus names the map of the mission played before it. A
	// loaded SAV supplies its own head value; a mission's end replaces it.
	lastMap string
}

// initialMapName is the head name of a world no mission named (SAV-1392).
const initialMapName = "1.alm"

// Document is one element of the campaign document collection: the registry
// value the campaign granted, and which of the two kinds it is
// (REG-SCN-097 — 1 text, 0 picture, discriminated by each append routine's
// own reject polarity agreeing with its own kind literal).
//
// THE VALUE IS NOT AN INDEX. It formats straight into a resource path,
// `graphics\interface\Docs\%d.bmp` for a picture and `main\text\Docs\%d.txt`
// for a text (MISSION-DOC-021), so two elements of different kinds may carry
// the same value and name two different files — which mission 10's text 1
// and mission 60's picture 1 do on a stock scenario.
type Document struct {
	Value int
	Kind  int
}

// The two document kinds, as the appending routines assign them
// (REG-SCN-097).
const (
	DocumentPicture = 0
	DocumentText    = 1
)

// townState is one town's own state: what its buildings handed out and what
// its tavern holds. newTownState is its one builder.
type townState struct {
	// id is the town's catalog ID.
	id int
	// bankOffers shares the scenario bank and shop across destination rows.
	bankOffers *secondCampaign

	// taken records consumed stable offer indices. Native authored lists use
	// it as their removal set; ordinary arrays already contain the removals.
	taken map[offerRef]bool

	// mercPool, mercCapacity and mercHired are the town's tavern records per
	// type; the permanent list is the campaign's. Index zero is unused because
	// the shipped type ids are one-based.
	mercPool     [16]int
	mercCapacity [16]int
	mercHired    [16]bool
}

// newTownState builds the state of catalog town e over campaign c, with no
// offer taken. A town whose offers are the chapter keys starts its tavern's
// pools at the campaign's MercenaryCount. A town whose offers are the
// scenario bank holds no pool: the bank holds its inn and the shop records
// hold its shop, both indexed by its ID.
func newTownState(e town.Entry, c Campaign, bank *secondCampaign) townState {
	s := townState{id: e.ID, taken: make(map[offerRef]bool)}
	if e.Offers == townOffersScenarioBank {
		if bank == nil {
			initial := partyPlace{kind: placeTown, id: 1}
			bank = &secondCampaign{available: []partyPlace{initial}, current: initial, shop: newSecondShop(), bank: sim.NewGameScenarioBank()}
		}
		s.bankOffers = bank
		return s
	}
	if e.Offers != townOffersChapterKeys {
		return s
	}
	for i, n := range c.MercenaryCount {
		if i+1 >= len(s.mercPool) {
			break
		}
		if n > 0 {
			s.mercPool[i+1] = n
			s.mercCapacity[i+1] = n
		}
	}
	return s
}

// chapterTownEntry is the catalog entry of the town a chapter campaign
// without a catalog holds: town 1, offers from the chapter keys, standing at
// the world map's first object, as the first game's catalog lists it.
var chapterTownEntry = town.Entry{ID: chapterTown, Hooks: townHooksChapters, Offers: townOffersChapterKeys,
	MapPoint: town.MapPoint{Object: 1}}

// townID is the catalog ID of the town the state belongs to; a Town built by
// hand without one belongs to the chapter town.
func (t *Town) townID() int {
	if t == nil || t.id == 0 {
		return chapterTown
	}
	return t.id
}

// NewTown builds the town over a campaign. The zero campaign is legal and
// yields a town with no chapter, which is what an install declaring no campaign
// has always meant one level up.
func NewTown(c Campaign) *Town {
	t := &Town{
		camp:      c,
		gold:      initialPlayerPurse,
		lastMap:   initialMapName,
		won:       make(map[int]bool),
		available: make(map[int]bool),
	}
	t.resetTownStates(c.Towns.chapterTowns(), nil)
	if len(c.Main) != 0 {
		t.main = c.Main[0]
	}
	t.records = newCampaignRecords(c, t.main)
	return t
}

func (t *Town) resetTownStates(entries []town.Entry, bank *secondCampaign) {
	t.others = nil
	for _, e := range entries {
		state := newTownState(e, t.camp, bank)
		if state.bankOffers != nil {
			bank, t.second = state.bankOffers, state.bankOffers
		}
		if e.ID == chapterTown {
			t.townState = state
			continue
		}
		if t.others == nil {
			t.others = map[int]townState{}
		}
		t.others[e.ID] = state
	}
}

func newTownFromCampaignProgress(c Campaign, p *campaignProgress) *Town {
	t := NewTown(c)
	if p == nil {
		return t
	}
	t.progress = p
	// A campaign projection says where the player is, not that every consumer
	// behind the town boundary is already lawful. The first building-offered
	// mission is the existing campaign boundary; pre-town main records stay
	// closed until ordinary mission completion reaches it.
	t.open = campaignTownOpen(c, p.main.mission)
	t.mercPool = p.mercenaryWorking
	t.mercCapacity = p.mercenaryPristine
	t.mercHired = p.mercenaryHired
	for _, r := range append([]campaignProgressRecord{p.main}, p.children...) {
		if r.announced {
			t.available[r.mission] = true
		}
	}
	for _, d := range p.documents {
		t.addDocument(d)
	}
	t.docMission = p.main.mission
	return t
}

// CollectDocuments appends whatever mission n's own `[Mission<n>]` section
// grants to the campaign document collection (REG-SCN-097).
//
// IT IS CALLED WHEN A MISSION IS ENTERED and it is idempotent for a mission
// already collected, twice over: the monotonic guard refuses a mission at or
// below the highest one collected, and the append itself is deduplicated on
// the (value, kind) pair. Re-entering mission 10 from a save therefore grants
// nothing, and so does replaying it.
//
// TEXT IS APPENDED BEFORE PICTURE within one section. No shipped section
// carries both keys, so the order is unobservable on stock content and is
// written down rather than left to whichever loop came first.
//
// A mission whose section carries neither key still MOVES THE GUARD, which is
// what makes the guard a record of how far the campaign has come rather than
// of the last section that happened to grant something.
func (t *Town) CollectDocuments(n int) {
	if t == nil {
		return
	}
	if t.progress != nil {
		// The original persists only the pair-deduplicated collection, not
		// againrom's authored monotone guard. A restored side mission can be
		// numerically below the main record and still grant a new pair.
		ch := t.camp.Chapters[n]
		for _, v := range ch.TextDocuments {
			t.addDocument(Document{Value: v, Kind: DocumentText})
		}
		for _, v := range ch.PictureDocuments {
			t.addDocument(Document{Value: v, Kind: DocumentPicture})
		}
		t.progress.documents = append(t.progress.documents[:0], t.documents...)
		return
	}
	if n <= t.docMission {
		return
	}
	t.docMission = n
	t.appendGrants(n)
}

func (t *Town) appendGrants(n int) {
	ch := t.camp.Chapters[n]
	for _, v := range ch.TextDocuments {
		t.addDocument(Document{Value: v, Kind: DocumentText})
	}
	for _, v := range ch.PictureDocuments {
		t.addDocument(Document{Value: v, Kind: DocumentPicture})
	}
}

func (t *Town) collectWonDocuments(n int) {
	t.appendGrants(n)
	if t.progress != nil {
		t.progress.documents = append(t.progress.documents[:0], t.documents...)
	}
	if n > t.docMission {
		t.docMission = n
	}
}

// addDocument is the append REG-SCN-097 describes: one growable list, no
// clear, and the pair deduplicated.
func (t *Town) addDocument(d Document) {
	for _, have := range t.documents {
		if have == d {
			return
		}
	}
	t.documents = append(t.documents, d)
}

// Documents is the campaign document collection as it stands, in the order it
// was granted. The slice is a fresh copy: a caller that held the field could
// otherwise write into campaign state through a reader. A town of a bank
// campaign shows the campaign's own pair list.
func (t *Town) Documents() []Document {
	if t == nil {
		return nil
	}
	if out, ok := t.second.documents(); ok {
		return out
	}
	if len(t.documents) == 0 {
		return nil
	}
	out := make([]Document, len(t.documents))
	copy(out, t.documents)
	return out
}

// DocumentMission is the highest mission whose grants have been collected —
// the monotonic guard's own value, read by the save and by nothing else.
func (t *Town) DocumentMission() int {
	if t == nil {
		return 0
	}
	return t.docMission
}

// Arrive latches the town open. It is called from the one place that can know
// the campaign has reached a town — FinishMission, on the arm where the offer
// it computed is a town offer — and calling it twice is calling it once.
func (t *Town) Arrive() {
	if t == nil {
		return
	}
	if t.progress == nil {
		if first, ok := t.camp.TownBegins(); ok && t.main < first {
			for _, main := range t.camp.Main {
				if main >= first && t.camp.offers(main) && !t.won[main] {
					t.main = main
					t.records.loadMain(t.campaign(), main, false)
					t.selected = main
					break
				}
			}
		}
	}
	t.open = true
}

// Open reports whether the campaign has reached the town yet.
func (t *Town) Open() bool { return t != nil && t.open }

// Gold is what the player has.
func (t *Town) Gold() int {
	if t == nil {
		return 0
	}
	return t.gold
}

// Won records that mission n is finished and pays what its own section
// declares (REG-SCN-067).
//
// THE PAYMENT IS ADDED ON THE STATEMENT THAT MARKS THE WIN AND ONLY WHEN THE
// MARK IS NEW, so no path can pay one mission twice — and the mission leaves
// the available list on the same statement, because a mission that is done is
// not one the gates should still be offering.
//
// It reads Payment out of the CHAPTER MAP and not out of a table here: 9 of the
// shipped 24 sections declare one and the rest pay nothing, which falls out of
// a missing key rather than out of a list of exceptions.
func (t *Town) Won(n int) (side bool, accepted bool) {
	if t == nil || n <= 0 || t.won[n] {
		return false, false
	}
	if t.progress != nil {
		r := t.progress.record(n)
		if r == nil {
			return false, false
		}
		payment := r.payment
		side, accepted = t.progress.complete(t.campaign(), n)
		if !accepted {
			return false, false
		}
		t.won[n] = true
		t.collectWonDocuments(n)
		delete(t.available, n)
		// The restored record supplies ROM1's scenario payment. Againrom's
		// separately authored transition reward remains a product rule and is
		// applied on the same boundary as it is for a fresh campaign.
		t.gold += payment + t.camp.TransitionRewards[n]
		// Announced records are the restored availability source. A main
		// advance may age children out and load new unannounced candidates, so
		// rebuild the set from the records that survived the transition.
		t.refreshAvailable()
		return side, true
	}
	t.won[n] = true
	t.collectWonDocuments(n)
	delete(t.available, n)
	t.gold += t.camp.Reward(n)
	t.applyMercenaryUnlocks(n)
	side = t.records.removeChild(n)
	camp := t.campaign()
	a := camp.after(n, t.main, false)
	taken := false
	if a.declared || a.record != 0 {
		if a.follow {
			taken = t.records.follow(camp, a.record) && a.declared
			t.main, t.selected = t.records.main.mission, a.record
		} else if a.record != t.main {
			t.main = a.record
			t.records.loadMain(camp, a.record, a.announce)
		}
	}
	t.refreshAvailable()
	if !taken {
		t.selected = t.main
	}
	return side, true
}

// advanceMain moves a restored town that names no main mission past the won
// main mission completed, to the record the one win decision (after) names;
// a record that is no main mission leaves it on completed.
func (t *Town) advanceMain(completed int) {
	if !t.camp.advances(completed, t.main) {
		return
	}
	previous := t.main
	t.main = completed
	if a := t.campaign().after(completed, previous, false); containsMission(t.camp.Main, a.record) {
		t.main = a.record
	}
	if t.main != previous {
		t.records.loadMain(t.campaign(), t.main, false)
	}
}

// Mission activation changes a native main only after the new world is ready.
// An ordinary restored campaign record already owns its main independently of
// the selected mission, including a side mission or a replay of an earlier one.
func (t *Town) activateMission(mission int) {
	if t != nil && t.progress == nil {
		if mission > t.main && containsMission(t.camp.Main, mission) {
			t.main = mission
			t.records.loadMain(t.campaign(), mission, false)
			t.refreshAvailable()
		}
		t.selectMission(mission)
	}
}

// applyMercenaryUnlocks appends a won mission's EnableMercenary to the
// permanent list of a town without loaded records; a town over loaded
// progress drains the record in complete instead.
func (t *Town) applyMercenaryUnlocks(mission int) {
	if t == nil {
		return
	}
	t.addPermanentMercenaries(t.camp.Chapters[mission].EnableMercenary)
}

// permanentMercenaries is the campaign's permanent mercenary list in append
// order, repeats included: the loaded progress's list, or the town's own.
func (t *Town) permanentMercenaries() []int {
	if t == nil {
		return nil
	}
	if t.progress != nil {
		return t.progress.permanent
	}
	return t.mercPermanent
}

// addPermanentMercenaries appends types to the list permanentMercenaries
// reads.
func (t *Town) addPermanentMercenaries(types []int) {
	if t == nil {
		return
	}
	if t.progress != nil {
		t.progress.permanent = appendMercenaries(t.progress.permanent, types)
		return
	}
	t.mercPermanent = appendMercenaries(t.mercPermanent, types)
}

// appendMercenaries is the one append to a permanent mercenary list: each
// type at the tail in the order given, with no test for a type already
// listed, so a repeat is appended again (SAV-1471). A value outside the
// tavern's types 1..15 is skipped, as the campaign reader refuses one.
// The result never shares list's backing array.
func appendMercenaries(list, types []int) []int {
	out := slices.Clip(list)
	for _, typ := range types {
		if typ > 0 && typ < len(Town{}.mercHired) {
			out = append(out, typ)
		}
	}
	return out
}

// MercenaryPool reports the surviving stock for one type.
func (t *Town) MercenaryPool(typ int) int {
	if t == nil || typ <= 0 || typ >= len(t.mercPool) {
		return 0
	}
	return t.mercPool[typ]
}

// MercenaryCapacity is the campaign-authored original size of one squad.
// Unlike the live pool it is not consumed by hiring or casualties, so the
// tavern can show the surviving count as current/original.
func (t *Town) MercenaryCapacity(typ int) int {
	if t == nil || typ <= 0 || typ >= len(t.mercCapacity) {
		return 0
	}
	return t.mercCapacity[typ]
}

// MercenaryEnabled reports whether the permanent list holds one type. The
// shelf asks membership only, so a repeated type admits it once
// (MERC-SHELF-002).
func (t *Town) MercenaryEnabled(typ int) bool {
	return typ > 0 && slices.Contains(t.permanentMercenaries(), typ)
}

// MercenaryHired reports the immediate tavern toggle state for one type.
func (t *Town) MercenaryHired(typ int) bool {
	return t != nil && typ > 0 && typ < len(t.mercHired) && t.mercHired[typ]
}

// mercenaryHiredElsewhere reports whether another chapter town holds type
// typ hired. That squad marches with the party until the mission ends, so
// no other town offers the type meanwhile.
func (t *Town) mercenaryHiredElsewhere(typ int) bool {
	if t == nil || typ <= 0 || typ >= len(t.mercHired) {
		return false
	}
	for _, s := range t.others {
		if s.mercHired[typ] {
			return true
		}
	}
	return false
}

// mercenaryBoundary is MERC-DEATH-006's end-of-mission merge: the half of the
// tavern economy that runs when a mission ends rather than when a man is hired.
//
// live is that type's mercenaries still standing when the mission ended, one
// element per type, index zero unused as everywhere else here.
//
// THE TWO ARMS ARE NOT SYMMETRICAL. For a type that was hired the pool becomes
// the live tally outright, so every man who died is gone from the pool for
// good. For a type that was not hired the pool grows by one, and only while it
// is under the campaign-authored original size held in mercCapacity, which is
// the claim's MercenaryCount. A squad wiped on a mission therefore takes as
// many further missions to rebuild as it lost men, and only while it is left at
// home. A type the campaign never authored has capacity 0 and does not grow.
//
// Then all fifteen hire flags are zeroed, so no hire survives a mission.
// That is the same fact DropHired states from the party's side.
//
// Every chapter town's tavern runs the merge, the party's and each other's:
// a squad hired in one town goes home to that town's pool wherever the
// mission ended. No type is hired in two towns at once, so each live count
// has one owner.
func (t *Town) mercenaryBoundary(live [16]int) {
	if t == nil {
		return
	}
	t.townState.mercenaryBoundary(live)
	if len(t.others) == 0 {
		return
	}
	others := make(map[int]townState, len(t.others))
	for id, s := range t.others {
		s.mercenaryBoundary(live)
		others[id] = s
	}
	t.others = others
}

func (s *townState) mercenaryBoundary(live [16]int) {
	for typ := 1; typ < len(s.mercPool); typ++ {
		if s.mercHired[typ] {
			s.mercPool[typ] = live[typ]
			continue
		}
		if s.mercPool[typ] < s.mercCapacity[typ] {
			s.mercPool[typ]++
		}
	}
	s.mercHired = [16]bool{}
}

func (t *Town) spend(cost int) bool {
	if t == nil || cost < 0 || t.gold < cost {
		return false
	}
	t.gold -= cost
	return true
}

// mercenaryUnitPrice is the squad unit price factor at mission, by the
// catalog's mercenary rule.
func mercenaryUnitPrice(mission int) int { return tavernRule.UnitPrice(mission) }

// Done reports whether mission n has been finished.
func (t *Town) Done(n int) bool {
	if t == nil {
		return false
	}
	if t.progress != nil && n > 0 && n%mainMissionStride == 0 && n < t.progress.main.mission {
		return true
	}
	return t.won[n]
}

// finishedCount is how many missions have been finished, whatever they were.
//
// It is one of the three inputs the shop's seed is mixed from, and it is the
// count and not the set because the seed needs a number that moves on every
// win, including a side mission that leaves the chapter where it is.
func (t *Town) finishedCount() int {
	if t == nil {
		return 0
	}
	return len(t.won)
}

func (t *Town) currentMain() int {
	if t == nil {
		return 0
	}
	if t.progress != nil {
		return t.progress.main.mission
	}
	return t.main
}

// Chapter is the current main mission, including the closed pre-town chapter.
// Completing the final main leaves no further chapter.
func (t *Town) Chapter() int {
	main := t.currentMain()
	if t != nil && t.won[main] && (t.progress == nil || t.camp.TerminalMission(main, t.campaignStage())) {
		return 0
	}
	return main
}

// ChapterData keeps current main identity even when its section has no
// building data. Missing section values remain empty.
func (t *Town) ChapterData() Chapter {
	if t == nil {
		return Chapter{}
	}
	if t.progress != nil {
		return t.progress.chapter()
	}
	main := t.Chapter()
	chapter := t.camp.chapter(main)
	chapter.Mission = main
	return chapter
}

// Available is the sorted presentation projection of accepted live records.
func (t *Town) Available() []int {
	if t == nil {
		return nil
	}
	out := make([]int, 0, len(t.available))
	for n := range t.available {
		if !t.won[n] {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

// Offers is the live chapter's un-taken rows for one building, in the file's
// own order.
//
// THE INN'S PAIRING WALKS THE SHORTER OF THE TWO ARRAYS (plan R-1). They are
// equal in 22/22 shipped sections and a modded scenario need not be; pairing to
// the shorter loses entries rather than reading past one.
//
// THE ZERO SENTINEL IS KEPT AND ONLY THE INN CAN HOLD ONE. A tavern row with
// no mission is an NPC with nothing to give and is shown as one; a shop or
// school element of zero would be a value the registry does not ship and it is
// dropped, because those two arrays have no positional partner for a hole to
// mean anything against.
func (t *Town) Offers(b TownBuilding) []TownOffer { return t.offersHeard(b, nil) }

// offersHeard is Offers with heard, the missions the tavern's talks queued
// in the visit, which leaving registers, counted as taken.
func (t *Town) offersHeard(b TownBuilding, heard []int) []TownOffer {
	// A campaign of several towns shows each town its own rows, and a row
	// that waits for a win shows once the campaign holds it.
	out := slices.DeleteFunc(t.chapterOffers(b), func(o TownOffer) bool {
		return !t.handedHere(b, o.NPC, o.Mission) || !t.shows(b, o.NPC, o.Mission)
	})
	if b != TownTavern || len(out) < 2 {
		return out
	}
	return t.seatOnce(out, heard)
}

// seatOnce keeps one offer of each NPC record holding ordered tavern rows
// in the chapter: the lowest order whose mission is not won, taken or
// heard, else the last heard, whose talk stands until the visit ends; a
// record whose rows are all done leaves (DIV-6355).
func (t *Town) seatOnce(offers []TownOffer, heard []int) []TownOffer {
	n := t.ChapterData().Mission
	// A record holds several rows when one of its rows of the chapter
	// states an order; the scenario's pairs state none.
	ordered := map[int]bool{}
	rows, _ := t.camp.Towns.tavernRows()
	at := innState{every: true, stage: n}
	for _, r := range rows {
		if r.Place == "" && r.Order != 0 && at.admits(r) {
			ordered[r.NPC] = true
		}
	}
	if len(ordered) == 0 {
		return offers
	}
	order := func(o TownOffer) int {
		r, _ := t.camp.chapterRow(n, TownTavern, o.NPC, o.Mission)
		return r.Order
	}
	available := t.Available()
	open := func(o TownOffer) bool {
		return o.Mission <= 0 || !t.Done(o.Mission) && !slices.Contains(available, o.Mission) && !slices.Contains(heard, o.Mission)
	}
	pick := map[int]TownOffer{}
	for _, o := range offers {
		if !ordered[o.NPC] {
			continue
		}
		p, held := pick[o.NPC]
		switch {
		case !held:
			pick[o.NPC] = o
		case open(o):
			if !open(p) || order(o) < order(p) {
				pick[o.NPC] = o
			}
		case !open(p) && slices.Contains(heard, o.Mission) && (!slices.Contains(heard, p.Mission) || order(o) > order(p)):
			pick[o.NPC] = o
		}
	}
	return slices.DeleteFunc(offers, func(o TownOffer) bool {
		if !ordered[o.NPC] {
			return false
		}
		p := pick[o.NPC]
		return p.Index != o.Index || !open(p) && !slices.Contains(heard, p.Mission)
	})
}

// chapterOffers is the live chapter's un-taken rows for one building, every
// town's together.
func (t *Town) chapterOffers(b TownBuilding) []TownOffer {
	if !t.Open() || b < TownTavern || b > TownSchool {
		return nil
	}
	ch := t.ChapterData()
	var labels []TownOffer
	if t.progress != nil {
		labels = t.currentOfferLabels(b, ch)
	}
	var out []TownOffer
	if b == TownTavern {
		n := len(ch.Inn)
		if len(ch.InnNPC) < n {
			n = len(ch.InnNPC)
		}
		for i := 0; i < n; i++ {
			if t.progress == nil && t.taken[offerRef{ch.Mission, b, i}] {
				continue
			}
			out = append(out, TownOffer{Index: currentOfferIndex(labels, i), Mission: ch.Inn[i], NPC: ch.InnNPC[i]})
		}
		return out
	}
	list := ch.Shop
	if b == TownSchool {
		list = ch.School
	}
	for i, m := range list {
		if m <= 0 || t.progress == nil && t.taken[offerRef{ch.Mission, b, i}] {
			continue
		}
		out = append(out, TownOffer{Index: currentOfferIndex(labels, i), Mission: m})
	}
	return out
}

// Take accepts one of the live chapter's offers: the mission goes on the
// available list and the entry is consumed.
//
// IT REPORTS WHAT WAS ACCEPTED AND NOT WHETHER SOMETHING HAPPENED. A zero
// mission is the inn's sentinel — the NPC has nothing to give, the original
// speaks a line and queues nothing — so this consumes nothing and answers
// (0, false), and that NPC can be spoken to again. Everything else is
// consumed and answers its mission.
//
// A MISSION ALREADY WON IS STILL CONSUMED and still answers, because the entry
// is the building's and the win is the player's: leaving it on the shelf would
// offer him a mission he has finished for the rest of the chapter. It does not
// reach the available list, which Available's own filter already refuses.
//
// The index is the stable label returned by Offers. Ordinary compacted
// arrays translate that label to the current row before consumption.
func (t *Town) Take(b TownBuilding, index int) (int, bool) {
	if !t.Open() || index < 0 {
		return 0, false
	}
	if !slices.ContainsFunc(t.Offers(b), func(o TownOffer) bool { return o.Index == index }) {
		return 0, false
	}
	if t.progress != nil {
		return t.takeCurrentOffer(b, index)
	}
	ch := t.ChapterData()
	if ch.Mission == 0 {
		return 0, false
	}
	ref := offerRef{ch.Mission, b, index}
	if t.taken[ref] {
		return 0, false
	}
	var list []int
	switch b {
	case TownTavern:
		list = ch.Inn
	case TownShop:
		list = ch.Shop
	case TownSchool:
		list = ch.School
	}
	if index >= len(list) {
		return 0, false
	}
	m := list[index]
	if m <= 0 {
		// REG-SCN-064's zero arm: nothing is queued and — this is the part
		// that is easy to get wrong — nothing is REMOVED either. Only an
		// accepted mission is removed from both arrays.
		return 0, false
	}
	if !t.prepareOfferedRecord(m) {
		return 0, false
	}
	t.taken[ref] = true
	t.announceMission(m)
	return m, true
}

// registerInnMission consumes the first remaining pair by identity. Selection
// and announcement still run after the last matching offer has gone.
func (t *Town) registerInnMission(mission int) bool {
	if !t.Open() || mission <= 0 || !t.currentRecords().accepts(t.camp, mission) {
		return false
	}
	for _, offer := range t.Offers(TownTavern) {
		if offer.Mission == mission {
			t.Take(TownTavern, offer.Index)
			break
		}
	}
	return t.registerOfferedMission(mission)
}

func (t *Town) registerOfferedMission(mission int) bool {
	if !t.Open() || mission <= 0 || !t.prepareOfferedRecord(mission) {
		return false
	}
	if t.progress != nil {
		t.progress.selected = mission
	} else {
		t.selectMission(mission)
	}
	t.announceMission(mission)
	return true
}

func (t *Town) campaignPayment(n int) int {
	if t == nil {
		return 0
	}
	if t.progress != nil {
		if r := t.progress.record(n); r != nil {
			return r.payment
		}
	}
	return t.camp.Chapters[n].Payment
}

func (t *Town) canOpenMission(n int) bool {
	return t == nil || t.progress == nil || !t.progress.lowerMainBlocked(n)
}

func (t *Town) restoredCampaign() bool { return t != nil && t.progress != nil }

func (t *Town) selectedMission() int {
	if t == nil {
		return 0
	}
	if t.progress == nil {
		if t.selected != 0 {
			return t.selected
		}
		return t.currentMain()
	}
	return t.progress.selected
}

func (t *Town) selectMission(mission int) {
	if t != nil && t.progress != nil {
		t.progress.selectMission(mission)
	} else if t != nil && (containsMission(t.camp.Main, mission) || containsMission(t.camp.Side, mission)) {
		t.selected = mission
	}
}

func (t *Town) takeAddHeroes(chapter int) []int {
	return t.takeAddHeroesExcept(chapter, nil)
}

// takeAddHeroesExcept consumes the chapter's pending grants except those keep
// names, which stay pending where the save records them.
func (t *Town) takeAddHeroesExcept(chapter int, keep func(npc int) bool) []int {
	if t == nil {
		return nil
	}
	if t.progress != nil {
		return t.progress.takeAddHeroesExcept(chapter, keep)
	}
	pending := t.pendingNativeHeroGrants(chapter)
	var out []int
	kept := false
	for _, npc := range pending {
		if keep != nil && keep(npc) {
			kept = true
			continue
		}
		out = append(out, npc)
	}
	if len(pending) != 0 && !kept {
		if t.heroGrants == nil {
			t.heroGrants = make(map[int]bool)
		}
		t.heroGrants[chapter] = true
	}
	return out
}

// takeAddHero consumes the one pending grant of npc in the chapter and reports
// whether it was pending.
func (t *Town) takeAddHero(chapter, npc int) bool {
	if t == nil {
		return false
	}
	if t.progress != nil {
		return t.progress.takeAddHero(chapter, npc)
	}
	if !slices.Contains(t.pendingNativeHeroGrants(chapter), npc) {
		return false
	}
	if t.heroGrants == nil {
		t.heroGrants = make(map[int]bool)
	}
	t.heroGrants[chapter] = true
	return true
}

func (t *Town) firstMapPoint() (bool, bool) {
	if t == nil || t.progress == nil {
		return false, false
	}
	return t.progress.firstMapPoint, true
}

// marker is mission's first restored marker entry.
func (t *Town) marker(mission int) (campaignProgressMarker, bool) {
	if t == nil || t.progress == nil {
		return campaignProgressMarker{}, false
	}
	for _, m := range t.progress.markers {
		if m.value == mission {
			return m, true
		}
	}
	return campaignProgressMarker{}, false
}

func (t *Town) selectedMarkerMissions() []int {
	if t == nil || t.progress == nil {
		return nil
	}
	return t.progress.selectedMarkers()
}

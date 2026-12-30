package game

import (
	_ "embed"
	"slices"

	"againrom/pkg/base"
	"againrom/pkg/random"
	"againrom/pkg/render/terrain"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// rom1TownCatalogJSON is the first game's town catalog: its one town.
//
//go:embed towncatalogs/rom1.json
var rom1TownCatalogJSON []byte

// rom2TownCatalogJSON is the second game's town catalog: its three towns.
//
//go:embed towncatalogs/rom2.json
var rom2TownCatalogJSON []byte

// rom1TownJSON is the ROM1 town square as data for the town composer. Every
// value in it carries the claim, divergence row or owner ruling behind it.
//
//go:embed towns/rom1.json
var rom1TownJSON []byte

// rom2Town1JSON is the second game's first town as data for the town
// composer: its square and its inn page, every value beside the second-game
// claim or divergence row behind it.
//
//go:embed towns/rom2-town1.json
var rom2Town1JSON []byte

// rom2Town2JSON is the second game's second town, Kaarg, as data for the
// town composer: its square and its inn page, every value beside the
// second-game claim or divergence row behind it.
//
//go:embed towns/rom2-town2.json
var rom2Town2JSON []byte

// rom2Town3JSON is the second game's third town, the druid town, as data for
// the town composer: its square and its inn page, every value beside the
// second-game claim or divergence row behind it.
//
//go:embed towns/rom2-town3.json
var rom2Town3JSON []byte

// TownDescription is the description of the town a first-game party starts
// in: the profile's catalog town 1 under the chapters hook set; nil when the
// profile's catalog has no such town. Its art is the install's town art
// every front end shares; a screen reads the party's town's own
// (townScreen.townDescription). Callers must not change it.
func TownDescription(p base.Profile) *town.Description {
	return townBookOf(p).description(chapterTown, townHooksChapters)
}

// townPages are the room page kinds the town host draws.
var townPages = []string{"tavern", "shop", "school", "world-map", "inn"}

// townVocabulary names the host rules and campaign values descriptions use.
func townVocabulary() town.Vocabulary {
	v := town.Vocabulary{Events: append(slices.Clone(roomEvents), secondShopEvents...), Pages: slices.Clone(townPages)}
	for name := range townHooks {
		v.Hooks = append(v.Hooks, name)
	}
	for name := range townConditions {
		v.Conditions = append(v.Conditions, name)
	}
	for name := range sceneValues {
		v.Values = append(v.Values, name)
	}
	for _, words := range []*[]string{&v.Hooks, &v.Conditions, &v.Values, &v.Events, &v.Pages} {
		slices.Sort(*words)
		*words = slices.Compact(*words)
	}
	return v
}

// ROM1TownDescription answers the ROM1 town description the square is built
// from: the description of the zero profile, which is the first game's.
// Callers must not change it.
func ROM1TownDescription() *town.Description { return TownDescription(base.Profile{}) }

// LoadTownSquareArtFor resolves the square's art from the install as
// description d names it. A required entry that fails carries its address in
// the error and the square falls back to the row-button layout; an optional
// family that fails is named in Problems and leaves the others loaded. A game
// with no composed square loads no art.
func LoadTownSquareArtFor(d *town.Description, src terrain.EntrySource) (*town.Art, error) {
	if d == nil {
		return nil, nil
	}
	return town.LoadArt(d.SquareScene(), screenArtOf(src))
}

// townDescription is the description of the party's town, the town it
// stands in or left for its mission, from its campaign's catalog; a
// campaign with none reads the install profile's, and a screen bound to no
// install the zero profile's, the first game's. The screen's rooms and
// their art read it too.
func (t *townScreen) townDescription() *town.Description {
	if t == nil {
		return ROM1TownDescription()
	}
	if t.visit != nil && t.visit.page != nil {
		return t.visit.page
	}
	b := t.campaignTown().book()
	e, ok := b.entries().Town(t.campaignTown().townID())
	if !ok {
		return nil
	}
	return b.description(e.ID, e.Hooks)
}

// townBook is the book of the party's campaign; a campaign with none reads
// the install profile's.
func (t *townScreen) townBook() *townBook { return t.campaignTown().book() }

func (t *townScreen) profile() base.Profile {
	if t == nil {
		return base.Profile{}
	}
	return t.in.profile()
}

// townRoomNames binds the description's room names to the screen's rooms.
var townRoomNames = map[string]townRoom{
	"square": roomSquare,
	"tavern": roomTavern,
	"shop":   roomShop,
	"school": roomSchool,
	"gates":  roomGates,
	"talk":   roomTalk,
	"inn":    roomMapInn,
}

func townRoomName(r townRoom) string {
	for name, room := range townRoomNames {
		if room == r {
			return name
		}
	}
	return ""
}

// townConditions answers the conditions a town description names, under
// either campaign: a condition read from the scenario bank is false where
// the campaign keeps none.
var townConditions = map[string]func(t *townScreen) bool{
	// The gate opens on a mission to play or a town to travel to.
	"gate-open":     func(t *townScreen) bool { return t.campaignTown().gateOpen() },
	"save-admitted": func(t *townScreen) bool { return t.saveAdmitted() },
	// The school's tip popup exists: built at entry and not closed.
	"school-tip": func(t *townScreen) bool { return t.tipShown("school") },
	// A ware's or a teacher's recording plays in the room.
	"room-speech": func(t *townScreen) bool { return t.speech.voice != nil && t.speech.voice.Playing() },
	// A session map's Inn shows its quest cards and Get and About quest; a
	// town's Inn its campaign seats and Sleep, Hire and Talk.
	"map-quests": func(t *townScreen) bool { return t.pageBoard().plaques == "map-quests" },
	"town-inn":   func(t *townScreen) bool { return t.pageBoard().plaques == "town-inn" },
	"shelf-0":    bankCondition(func(c *secondCampaign) bool { return c.shop.category == 0 }),
	"shelf-1":    bankCondition(func(c *secondCampaign) bool { return c.shop.category == 1 }),
	"shelf-2":    bankCondition(func(c *secondCampaign) bool { return c.shop.category == 2 }),
	"shelf-3":    bankCondition(func(c *secondCampaign) bool { return c.shop.category == 3 }),
	// bank-770-set is the druid shop's fourth-category gate: Scenario query 0x302
	// in the campaign, open on a session map's visit (R2-ENGINE-259).
	"bank-770-set": func(t *townScreen) bool {
		c := t.state()
		return c != nil && (c.bank[770] != 0 || t.visit != nil && t.visit.live.mission.session())
	},
}

// sceneValues answers the values a town description names, under either
// campaign: a value read from the scenario bank is -1 where the campaign
// keeps none. The stage is Scenario variable 0x300, bank slot 768
// (R2-ENGINE-234).
var sceneValues = map[string]func(t *townScreen) int{
	"shop-chosen":  func(t *townScreen) int { return t.shopChosen },
	"member-class": (*townScreen).schoolMemberClass,
	"school-hover": func(t *townScreen) int { return t.schoolHover },
	"stage":        bankValue(func(c *secondCampaign) int { return int(c.bank[768]) }),
	"shelf":        bankValue(func(c *secondCampaign) int { return c.shop.category }),
}

// bankCondition is a condition read from the campaign's scenario bank.
func bankCondition(f func(*secondCampaign) bool) func(*townScreen) bool {
	return func(t *townScreen) bool {
		c := t.state()
		return c != nil && f(c)
	}
}

// bankValue is a value read from the campaign's scenario bank.
func bankValue(f func(*secondCampaign) int) func(*townScreen) int {
	return func(t *townScreen) int {
		if c := t.state(); c != nil {
			return f(c)
		}
		return -1
	}
}

// townHooks are the campaign hooks the description names, each run for the
// room its step belongs to. Their bodies are the campaign's room logic; their
// order is the description's.
type townHook struct {
	run    func(*townScreen, string)
	offers string
}

var townHooks = map[string]townHook{
	"shop-open":  {run: secondShopOpen, offers: "scenario-bank"},
	"shop-leave": {run: func(t *townScreen, _ string) { t.leaveSecondShop() }, offers: "scenario-bank"},
	"gate-closed": {run: func(t *townScreen, _ string) {
		if text := townTalkRule(t.hostRules().Talk).gateText; text != "" {
			t.squareAction = t.openTownText(text)
			return
		}
		t.composeShopFaces()
		if !t.openTownDialogue(TownGate, TownOffer{}, 0) {
			t.squareAction = ui.TownAction{Msg: "Town dialogue unavailable: " + townGateTextPath}
		}
	}, offers: ""},
	"release-audio": {run: func(t *townScreen, _ string) { t.destroyRoomAudio() }, offers: ""},
	"set-room":      {run: func(t *townScreen, room string) { t.campaignTown().setRoom(room); t.composed.hero = nil }, offers: ""},
	"talk-clear":    {run: func(t *townScreen, _ string) { t.npc, t.offer = 0, TownOffer{}; t.talkPage().rewind() }, offers: "chapter-keys"},
	"tip":           {run: func(t *townScreen, room string) { t.loadRoomTip(room) }, offers: ""},
	"school-reset": {run: func(t *townScreen, _ string) {
		t.enterSchoolPage()
		t.clearSchoolSelection()
	}, offers: "chapter-keys"},
	"shop-shelf": {run: func(t *townScreen, _ string) {
		t.packBase, t.shopBook = t.packPlace(t.shopPartyMember(t.shopMemberIndex())), false
		t.fillShopOnEntry()
		t.openStockedShopShelf()
	}, offers: "chapter-keys"},
	"shop-interior": {run: func(t *townScreen, _ string) { t.shopPage().Enter() }, offers: "chapter-keys"},
	"faces":         {run: func(t *townScreen, _ string) { t.composeShopFaces() }, offers: "chapter-keys"},
	"offer-on-entry": {run: func(t *townScreen, room string) {
		building := TownShop
		if room == "school" {
			building = TownSchool
		}
		for _, offer := range t.sess.Town.Offers(building) {
			if t.openOfferDialogue(building, offer, 0) {
				break
			}
		}
	}, offers: "chapter-keys"},
	"mission-report":      {run: func(t *townScreen, room string) { t.playMissionReport(room) }},
	"tavern-interior":     {run: func(t *townScreen, _ string) { t.roomView("tavern").scene().Enter() }, offers: "chapter-keys"},
	"tavern-detail-clear": {run: func(t *townScreen, _ string) { t.clearTavernDetail() }, offers: "chapter-keys"},
	"tavern-selection":    {run: func(t *townScreen, _ string) { t.activateTavernSelection(t.tavernCandidates()) }, offers: "chapter-keys"},
	"navigate": {run: func(t *townScreen, _ string) {
		t.leaveTown()
		if t.mapPage().policy().Build == "entry" {
			t.enterWorldMap()
		}
	}, offers: ""},
	"inn-queue-commit": {run: func(t *townScreen, _ string) { t.commitInnQueue() }, offers: "chapter-keys"},
	"trade-cancel": {run: func(t *townScreen, _ string) {
		t.pickTableClear()
		if s := t.sess.Shop; s != nil {
			s.dropEmptied(s.rules())
		}
	}, offers: "chapter-keys"},
	"dialogue-reset": {run: func(t *townScreen, _ string) {
		t.talkWindow.Touch()
		t.resetTownSpeech()
	}, offers: "chapter-keys"},
	"tavern-leave": {run: func(t *townScreen, _ string) { t.leaveTavernInterior() }, offers: "chapter-keys"},
	"shop-reset":   {run: func(t *townScreen, _ string) { t.shopPage().Reset() }, offers: "chapter-keys"},
	"school-leave": {run: func(t *townScreen, _ string) { t.leaveSchoolTraining() }, offers: "chapter-keys"},
}

// squareView answers the square's composer scene, building it on first use
// over the presentation's process-scoped town state.
func (t *townScreen) squareView() *town.Scene {
	d := t.townDescription()
	if d == nil {
		return nil
	}
	fresh := t.builtScene(d, d.Square.Name) == nil
	s := t.scene(d, d.Square.Name)
	if fresh && t.hostRules().Pages == town.PagesRetained {
		if st := t.draws.stream(random.TownWildlife); st != nil && st.Shared() {
			s.SetRawDraw("wildlife", st.Raw)
		}
	}
	return s
}

// resetTownExterior returns the square's scene to the state of a scene just
// built; its process-scoped state survives.
func (t *townScreen) resetTownExterior() {
	if d := t.townDescription(); d != nil {
		if s := t.builtScene(d, d.Square.Name); s != nil {
			s.Reset()
		}
	}
}

// TownSquareActive is an explicit client lifecycle policy.
// Pausing is not a blank-mask event: retained flags and sound latches remain.

// TownSquarePointer receives each admitted update, not just mask transitions
// (TOWN-399).

// AdvanceTownSquareAnimation is called by production composition. Update and
// hit-test/view readers cannot advance this paint-owned clock.

// chooseSquare runs the click program of the hotspot at list row i and
// answers the action its hooks left.
func (t *townScreen) chooseSquare(i int) ui.TownAction {
	v := t.squareView()
	h := v.HotspotForRow(i)
	if h == nil {
		return ui.TownAction{}
	}
	t.squareAction = ui.TownAction{}
	v.Click(h)
	action := t.squareAction
	t.squareAction = ui.TownAction{}
	return action
}

func boundedPresentationRoll(draw func(int) int, fallback *random.Stream, n int) int {
	return boundedPresentationRollForm(draw, fallback, "", n)
}

func boundedPresentationRollForm(draw func(int) int, fallback *random.Stream, form string, n int) int {
	if n <= 0 {
		return 0
	}
	value := 0
	if draw != nil {
		value = draw(n)
	} else if fallback != nil {
		if form == "modulo" && fallback.Shared() {
			value = fallback.Raw()
		} else {
			value = fallback.Scaled(n)
		}
	}
	value %= n
	if value < 0 {
		value += n
	}
	return value
}

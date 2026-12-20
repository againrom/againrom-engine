package base

import (
	"fmt"
	"slices"
)

// Edition is what the games differ in, stated as data. A profile selects one
// through its game's row, once, when the base is detected; code outside this
// package reads the fields and never compares a game. A field holding a name
// names a row of another package's table. Behaviour that is not a value sits
// behind the game package's campaign service, which is picked from Campaign.
type Edition struct {
	// SlotWord leads the file names of the game's quick and timed save slots.
	SlotWord string

	// Game is the game the edition belongs to.
	Game Game

	// SaveTag is the game name the engine's session record in a save carries.
	// The first game's saves predate the tag and carry none.
	SaveTag Game

	// Campaign is the campaign model the game package picks its campaign
	// service from.
	Campaign Campaign

	// CampaignEndStage is the scenario bank's stage at which a won mission
	// ends the campaign (R2-ENGINE-422); 0 means the campaign's own registry
	// states its end.
	CampaignEndStage int32

	// Towns names the game's town catalog: every town the game offers, each
	// with its description, hook set, offer source and world-map point.
	Towns string

	// Generator names the character generator description; empty when the
	// game has none.
	Generator string

	// Music names the music description: the archive, the scene lists and
	// the rules the music controller plays them by.
	Music string

	// Screens names the screen art description: the art manifest of every
	// screen no town or generator description names.
	Screens                   string
	CreatureResistanceHeading bool

	// FirstData is set for the edition whose data the first game ships; a
	// release test of that data skips an install of another edition.
	FirstData bool

	// CastNeedsSight makes the mission map's cast cursor stand only over a
	// cell one of whose four corners is in current sight; elsewhere an armed
	// cast shows the move cursor and a click moves.
	CastNeedsSight bool

	// ItemPrices names the effect-price row of shopstock.ItemPriceRows.
	ItemPrices string

	// Tips names the tip table: every tip popup the game shows, its text,
	// rectangle, raising event, once-only rule and pointer owner.
	Tips string

	// Spells names the spell presentation set: each effect identifier's
	// life, art, light and sound rules, and the spell game whose rule
	// tables the set presents.
	Spells string

	// Script names the script dialect of the game's maps: the World's game
	// profile and the script operations and limits its maps compile under.
	Script string

	// Save names the saved form a new save of the game is written in. A
	// save on disk is read by its own envelope.
	Save string

	// MapFormat names the map grammar the editor builds a new map in. A map
	// on disk is read by its own version.
	MapFormat string

	// Files names the row of readers of the game's installed files.
	Files string

	// WorldMap names the world-map description: the campaign map's art,
	// modes, pick rule, travel and text as data.
	WorldMap string

	// Options names the Game Options column a stepping option row reads its
	// offered values and its new-game value from.
	Options     string
	MissionKeys string

	// CompanionObjectiveMission is the mission whose persistent companion the
	// compiled script must keep alive; zero for none.
	CompanionObjectiveMission int

	// HeroBand is the identity source a script's literal Unit reference
	// 10001+k is bound by.
	HeroBand HeroBand
	// HeroIdentity is the party identity the starting hero carries under
	// the identity source; 10001+k then names the party member whose
	// identity is HeroIdentity+k.
	HeroIdentity int
	PartyProfile PartyProfile

	// TextCodePage is the code page the install writes a language's text
	// files in, from the language's font and Windows code pages. The second
	// game's are in the Windows one and its loaders convert them to the
	// font's (R2-ENGINE-052, R2-ENGINE-093).
	TextCodePage func(font, windows int) int

	// Cutscenes maps each speed route a player may ask for, video4 or
	// video8, to the archive its cutscenes play from.
	Cutscenes map[string]CutsceneArchive

	// DefaultCutscenes is the speed route a session plays from when the
	// player asked for none; a route Cutscenes does not map plays none.
	DefaultCutscenes string

	// StartupCutscenes are the movies that play before the menu, in order.
	StartupCutscenes []string

	// OriginalGenerator names the original random number generator this
	// game's evidence establishes, with its start-up, reseeds and draw forms;
	// empty when no evidence exists, and the launch switch for the original
	// generator then runs the default mode.
	OriginalGenerator string
}

// CutsceneArchive is one archive cutscenes play from.
type CutsceneArchive struct {
	// Path is the archive file under the install root, its components
	// separated by slashes.
	Path string
	// Name is the directory the archive addresses its members under.
	Name string
	// Logos is the speed route whose archive the logos/ movies play from;
	// a route Cutscenes does not map plays them from this archive.
	Logos string
}

// PartyIdentity is a join catalog row: identity, Humans key, trigger and loss
// reason. A town grant resolves its NPC through the campaign registry; the hero
// row supplies a loss reason without granting a member.
type PartyIdentity struct {
	Identity      int
	ServerID      int32
	TalkNPC       int
	TalkTopic     int
	FailureReason int32
	Trigger       JoinTrigger
	BankSlot      int
	Chapter       int
	Building      string
	TownGrant     bool
}

type JoinTrigger uint8

const (
	JoinNone JoinTrigger = iota
	JoinChapter
	JoinTalkOpen
	JoinTalkEnd
	JoinLeave
	JoinInnEntry
	// JoinMap is a campaign map whose script hands the companion to the
	// party; the row's Chapter is that map's mission number.
	JoinMap
)

// PartyProfile supplies the membership identities and join rows of an edition.
type PartyProfile struct {
	Rows         []PartyIdentity
	TavernTypes  []int
	TavernUnits  []int
	ComposedNPCs []int
}

func (e Edition) JoinRows() []PartyIdentity { return e.PartyProfile.Rows }

func (e Edition) TavernTypes() []int { return e.PartyProfile.TavernTypes }

func (e Edition) TavernType(id int) bool { return slices.Contains(e.TavernTypes(), id) }

func (e Edition) TavernUnit(id int) bool { return slices.Contains(e.PartyProfile.TavernUnits, id) }

func (e Edition) ComposedCompanion(id int) bool {
	return slices.Contains(e.PartyProfile.ComposedNPCs, id)
}

func (e Edition) JoinFailure(id int) int32 {
	for _, row := range e.JoinRows() {
		if row.Identity == id {
			return row.FailureReason
		}
	}
	return 0
}

// HeroBand names an identity source: what a script's hero band 10001+k is
// bound by.
type HeroBand int

const (
	// HeroBandRole binds 10001+k to the first actor that passes hero
	// ordinal k's role test (TRIG-HEROORD-075); no member carries a party
	// identity.
	HeroBandRole HeroBand = iota
	// HeroBandIdentity binds 10001+k to the member carrying party identity
	// HeroIdentity+k (R2-ENGINE-107), and no member by the role test.
	HeroBandIdentity
)

// PartyIdentity is the edition's row for identity id.
func (e Edition) PartyIdentity(id int) (PartyIdentity, bool) {
	for _, p := range e.JoinRows() {
		if p.Identity == id && p.ServerID != 0 {
			return p, true
		}
	}
	return PartyIdentity{}, false
}

// ServerIdentity is the edition's row whose Humans server id is sid.
func (e Edition) ServerIdentity(sid int32) (PartyIdentity, bool) {
	for _, p := range e.JoinRows() {
		if p.ServerID != 0 && p.ServerID == sid {
			return p, true
		}
	}
	return PartyIdentity{}, false
}

// HasRegistry reports whether the game's campaign is declared by a scenario
// registry file; a game of destinations has none.
func (e Edition) HasRegistry() bool { return e.Campaign != CampaignDestinations }

// Campaign names a campaign model.
type Campaign int

const (
	// CampaignChapters is the first game's campaign: numbered chapters over
	// the towns of its catalog, opened from the world map.
	CampaignChapters Campaign = iota
	// CampaignDestinations is the second game's campaign: a scenario bank
	// that names the towns and missions the party may travel to.
	CampaignDestinations
)

var firstEdition = Edition{
	SlotWord: "rom1",
	PartyProfile: PartyProfile{
		TavernTypes:  []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
		TavernUnits:  []int{1, 2},
		ComposedNPCs: []int{21, 22, 23, 24},
	},
	TextCodePage:              FontText,
	Game:                      GameROM1,
	Campaign:                  CampaignChapters,
	Towns:                     "rom1",
	Generator:                 "rom1",
	Music:                     "rom1",
	Screens:                   "rom1",
	WorldMap:                  "rom1",
	CreatureResistanceHeading: true,
	FirstData:                 true,
	CastNeedsSight:            true,
	ItemPrices:                "rom1",
	Tips:                      "rom1",
	Options:                   "rom1",
	Spells:                    "rom1",
	Script:                    "rom1",
	Save:                      "rom1",
	MapFormat:                 "rom1",
	Files:                     "rom1",
	CompanionObjectiveMission: 40,
	HeroBand:                  HeroBandRole,
	Cutscenes: map[string]CutsceneArchive{
		"video4": {Path: "Allods/video4.res", Name: "video4"},
		"video8": {Path: "Allods/video8.res", Name: "video8", Logos: "video4"},
	},
	StartupCutscenes:  append([]string{"logos/buka.smk", "logos/nival.smk", "logos/1c.smk"}, numberedCutscenes("intro")...),
	OriginalGenerator: "msvc",
}

var secondEdition = Edition{
	SlotWord: "rom2",
	Game:     GameROM2,
	SaveTag:  GameROM2,
	Campaign: CampaignDestinations,

	CampaignEndStage: 120,

	Towns:        "rom2",
	Generator:    "rom2",
	ItemPrices:   "rom2",
	Music:        "rom2",
	Screens:      "rom2",
	WorldMap:     "rom2",
	Tips:         "rom2",
	Options:      "rom2",
	MissionKeys:  "pickup-p",
	Spells:       "rom2",
	Script:       "rom2",
	Save:         "rom2",
	MapFormat:    "rom2",
	Files:        "rom2",
	TextCodePage: WindowsText,
	Cutscenes: map[string]CutsceneArchive{
		"video4": {Path: "video.res", Name: "video"},
		"video8": {Path: "video.res", Name: "video"},
	},
	DefaultCutscenes: "video4",
	// The second game's generator, start value, reseeds and range wrappers are
	// read in R2-ENGINE-3691, R2-ENGINE-2568 and R2-ENGINE-4449; the blow's
	// range helper is R2-ENGINE-1150 and its draws R2-ENGINE-1149.
	OriginalGenerator: "msvc",
	// The hero carries identity 21 (R2-ENGINE-105); literal 10001+k names
	// identity 21+k (R2-ENGINE-107). Identity 22 is the Humans row with
	// serverID 10220 and identity 23 the row with 10230 (R2-ENGINE-378,
	// R2-ENGINE-072). The end of the stage-30 talk with NPC 22 adds 22
	// (DIV-4186); slot 773 adds 23 at a location leave (R2-ENGINE-379).
	// The fall of identity n sends failure reason n - 19 (R2-ENGINE-625):
	// 2 for the hero, 3 for 22 and 4 for 23 (DIV-4224).
	HeroBand:     HeroBandIdentity,
	HeroIdentity: 21,
	PartyProfile: PartyProfile{
		ComposedNPCs: []int{21, 22, 23, 24},
		Rows: []PartyIdentity{
			{Identity: 21, FailureReason: 2},
			{Identity: 22, ServerID: 10220, Trigger: JoinTalkEnd, TalkNPC: 22, TalkTopic: 30, FailureReason: 3},
			{Identity: 23, ServerID: 10230, Trigger: JoinLeave, BankSlot: 773, FailureReason: 4},
			{Identity: 22, Trigger: JoinInnEntry, TalkNPC: 22, TalkTopic: 40},
			{Identity: 22, Trigger: JoinInnEntry, TalkNPC: 22, TalkTopic: 62},
			{Identity: 23, Trigger: JoinInnEntry, TalkNPC: 23, TalkTopic: 49},
		},
	},
	// The logos, then the intro cutscene, play before the menu
	// (R2-ENGINE-338); the intro is cutpaths.txt row 0, video\intro\NN.smk
	// (R2-ENGINE-423). The logos body names publisher.smk, then nival.smk
	// (R2-ENGINE-1650; DIV-4098).
	StartupCutscenes: append([]string{"logos/publisher.smk", "logos/nival.smk"}, numberedCutscenes("intro")...),
}

// AppliesTo are the names a base answers to in a mod's applies-to list: its
// id, then the family words of the game of the profile carrying that id. An id
// no profile carries answers to itself alone.
func AppliesTo(id string) []string {
	names := []string{id}
	if p, ok := Find(id); ok {
		names = append(names, p.GameOf().ModFamily()...)
	}
	return names
}

// numberedCutscenes are the 99 numbered movies of a directory.
func numberedCutscenes(directory string) []string {
	names := make([]string, 99)
	for n := range names {
		names[n] = fmt.Sprintf("%s/%02d.smk", directory, n+1)
	}
	return names
}

// Edition is the game's edition. The empty game and any game without a row
// read the default game's.
func (g Game) Edition() Edition { return g.row().Edition }

// SlotWords are the slot words of every game's edition, in table order.
func SlotWords() []string {
	words := make([]string, len(games))
	for i, r := range games {
		words[i] = r.Edition.SlotWord
	}
	return words
}

// Edition is the profile's edition.
func (p Profile) Edition() Edition { return p.GameOf().Edition() }

func (p Profile) CreatureResistanceHeading() bool { return p.Edition().CreatureResistanceHeading }

func (p Profile) CastNeedsSight() bool { return p.Edition().CastNeedsSight }

// HasFirstData reports whether the profile reads the data the first game ships.
func (p Profile) HasFirstData() bool { return p.Edition().FirstData }

// Known reports whether g is a game with a row; the empty game is the default
// game.
func (g Game) Known() bool { return g == "" || g.row().Game == g }

// Normal is g with the empty game read as the default game.
func (g Game) Normal() Game {
	if g == "" {
		return games[0].Game
	}
	return g
}

// SameGame reports whether a and b name one game, the empty game being the
// default.
func SameGame(a, b Game) bool { return a.Normal() == b.Normal() }

// FontText is the font's code page: the text is written as the font draws it.
func FontText(font, _ int) int { return font }

// WindowsText is the Windows code page, the font's when the language names
// none.
func WindowsText(font, windows int) int {
	if windows == 0 {
		return font
	}
	return windows
}

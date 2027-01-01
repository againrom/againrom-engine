package game

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"time"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/databin"
	"againrom/pkg/locale"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/menu"
	"againrom/pkg/rowtable"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// missionDollSounds is the mission inventory's profile (DIV-4586): the
// sfx.res members both games install.
var missionDollSounds = dollSoundProfile{
	mixed: dollAnyGain,
	on:    dollSoundSource{member: "put_on.wav"},
	off:   dollSoundSource{member: "put_off.wav"},
}

// gameFiles are the readers of the installed files the two games lay out
// differently, each a value the one body calls. The last three are handed to
// the definition table for the placement decoder.
type gameFiles struct {
	heroLabelSpeakers   []int64
	testMissionRefusals map[string]error
	cursorHotspots      [28]image.Point
	cursorFrames        *[28]int // the registered frame counts, nil for each sheet's own
	table               databin.Layout
	mapFormat           alm.Format
	// objectMargins are the edge cells that draw no object: the second game's
	// copy of the plane is empty there (R2-ENGINE-5732); the first game's
	// painter tests no map edge (ANIM-549).
	objectMargins objectMargins
	// editorCatalog is how the editor's unit and structure palettes list the
	// data.bin rows and name a placement whose keys reach none.
	editorCatalog editorCatalogRow
	// editorTables are the tables the map editor's routes read.
	editorTables   editorTables
	choiceCatalogs editorChoiceCatalogs
	// scriptCompiler gives the game's Worlds the dialect the edition's Script
	// names.
	scriptCompiler mapload.ScriptCompiler
	menuLayout     menu.Layout
	// task is where the game keeps a mission's briefing and sub-objectives.
	task         missionTextPages
	eventSection func(src entrySource, e base.Edition, mission, event int) ([]byte, bool)
	// missingEventDialogue opens the default dialogue for an event with no
	// message text (R2-ENGINE-3532); false keeps the first game silent.
	missingEventDialogue bool
	// heroCardSight: another player's hero card states the added damage parts
	// only for an owner who shares his sight (R2-ENGINE-1240, R2-ENGINE-2652);
	// false states them for every owner.
	heroCardSight bool
	unitKeys      mapload.UnitKeys
	stockUse      mapload.StockUse
	spellArms     func([]sim.SpellRule)
	freshPlayers  mapload.PlayerPolicy
	// creatureBooks is the creature book source; nil is the first game's.
	creatureBooks *mapload.CreatureBooks
	// creatureDifficulty is the game's arithmetic for a placed creature;
	// nil is the first game's.
	creatureDifficulty *mapload.CreatureDifficulty
	// deathItems builds a table's draw of random items; unitDeathItems lets a
	// creature's death take one.
	deathItems     func(*mapload.Table) sim.DeathItemDraw
	unitDeathItems bool
	// mintsWornSpell is mapload.Table.CarriedWornSpellBuild.
	mintsWornSpell bool
	// shippedOwnerColours is the column a shipped mission's owners take their
	// colour from: the map player row's, or the owner ordinal (R2-ENGINE-963).
	shippedOwnerColours ownerColourSource
	// itemNameKeys is the key half of the item-name table; the lines are
	// main.res text/itemname.txt in both games (R2-ENGINE-267).
	itemNameKeys string
	itemPacket   string
	// itemRows reads a carried item's code as the rows the game's composer
	// row names it by; nil for a game whose composer row names by code.
	itemRows func(code uint16) *mapload.ItemRows
	// savePages are the game's own load and save pages; the first game's
	// name no load page and keep its LOAD window. saveDetail is the hover
	// hint of a save's row, the label and the time of the last write
	// (R2-ENGINE-438); the first game's hint names no save (MENU-ROUTE-165).
	savePages  func(*FrontEnd) *ui.SavePages
	saveDetail func(label string, mod time.Time) string
	// missionAutosaveLabel is the label a mission-start autosave of the
	// given mission carries. Both originals take row 55 of patch.txt
	// (TEXT-314, R2-ENGINE-271); the first game names the mission by the
	// owner's word (DIV-2167).
	missionAutosaveLabel func(w ui.Words, mission int) string
	boundedSaveView      bool
	// liftedSkillWords: the game's Human record holds a skill level above 100,
	// base cut at 100 plus the worn bonus (R2-ENGINE-3053, R2-ENGINE-3113).
	liftedSkillWords bool
	// newTownView is the view a town save holds when no map has set one: its
	// lower bound (R2-ENGINE-667). The first game's town files hold none.
	newTownView int32
	// multiplayerMaps states the multiplayer map choice filter and level
	// column rule (SESS-100, R2-ASSET-403, R2-ENGINE-1842).
	multiplayerMaps MultiplayerMapRule
	sessionConfig   string
	// updateListSkips: a line of update.lst that begins with no letter or
	// digit is passed over, not the list's end.
	updateListSkips bool
	// sessionHeroLabels: on a session map each human player's hero carries
	// its name label.
	sessionHeroLabels bool
	// unknownChatRaw: a session chat line whose sender is no player of the
	// session stands as its raw text in white, with no name and no sound
	// (R2-ENGINE-6053); off, the local player drops it.
	unknownChatRaw bool
	// mapShop is the Shop placed at a structure of a map, by its own record.
	mapShop func(m *alm.Map, structure sim.StructureID, town int) *Shop
	// messageRestart: a message of any length posted into the empty message
	// line restarts its clock (R2-ENGINE-5523); the first game's restarts for
	// one line only (MISSION-MSGLINE-057).
	messageRestart bool
	// refusedText are the characters a save's name, a sum of gold and a chat
	// line do not take in an install's language (R2-ENGINE-5964).
	refusedText func(locale.Locale) string
	// cardHints: the upper rows of the hero sheet give their hints by the
	// original's columns (R2-ENGINE-6056).
	cardHints bool
	// hiredDropAtHolder: a thing let go over a hired man lands at its holder's
	// cell (MENU-772).
	hiredDropAtHolder bool
	// numberedPlayers: a session gives each player a number apart from his
	// slot, and his colour follows it (R2-ENGINE-5673); the first game's
	// follows the slot (PAL-SHADE-013).
	numberedPlayers bool
	// savedLine: a player, the host too, reads that his character is saved, at
	// his entry, his hero's death and a saving place (MENU-564). The second
	// game says nothing (R2-ENGINE-7540).
	savedLine bool
	// characters is the game's row of the character store.
	characters characterStoreRow
	// missionSelectedStarts are the indexes of the mission's start units a
	// new mission opens with selected: the second game's hero, so the
	// portrait, the command grid and the sheet show him under the opening
	// dialogue, as its original draws them (R2-ASSET-148).
	missionSelectedStarts []int
	// optionHints loads Game Options hints for the speed slider,
	// eight check boxes and three radio groups in the first game (MENU-073, MENU-280).
	optionHints bool
	// fallenAirPassed is the game's ui.HoverProfile.FallenAirPassed.
	fallenAirPassed bool
	// shadowsByMap: the shadows lean by the map's own angle at every hour
	// (R2-ENGINE-6023); off, by the hour.
	shadowsByMap bool
	// missionScreen is the game's mission screen layout data.
	missionScreen     ui.MissionScreen
	keepTownView      bool
	zeroWordRuins     bool
	plainScrolls      bool
	piercingTypes     []int32
	pickupInk         ui.MessageInk
	relationLines     []relationLine
	firstRelationSlot uint32
	// messagePolicy is the delivery row of the game's mission messages.
	messagePolicy missionMessagePolicy
	// gameMenu is the game's game-menu data.
	gameMenu ui.GameMenuProfile
	// humanSpeakers adds data.HumanSpeakerFaces beside the registry's
	// records, which win; heroSpeaker is the player's key.
	humanSpeakers bool
	heroSpeaker   int32
	// schoolPoolExperience grows the pools by the five school skills alone.
	schoolPoolExperience bool
	// classStatCaps caps each statistic at its class-and-sex base.
	classStatCaps bool
	// entryDerive runs the party derive after placement (UNIT-1005, MOVE-142).
	entryDerive bool
	// lastWeaponReach takes a creature's reach from its last weapon alone.
	lastWeaponReach bool
	// actorKindWords gives every actor a kind word and a main skill.
	actorKindWords bool
	// structureKeepsZeroWord names the structure kinds that keep the row's
	// health when their word 0x0c is 0; nil: the first game's Shop kinds.
	structureKeepsZeroWord func(kind uint32) bool
	// fallbackSpeakers adds data.FallbackSpeakerFace for every key that has
	// no other record.
	fallbackSpeakers    bool
	unitSpeakers        bool
	creatureRowPictures bool
	creaturePortraits   creaturePortraitProfile
	// portraitByType are the dialogue window origins of creature types that
	// differ from the authored portrait window.
	portraitByType map[int32]image.Point
	// copiedPortraits are the window origins over the head of the creature
	// types portraitByType gives none, for a face copied into a mod: the
	// authored window misses a low or a wide body.
	copiedPortraits map[int32]image.Point
	// manaSpellcaster gives a creature without a mana pool no SPELLCASTER
	// caption, as a person without one has none.
	manaSpellcaster bool
	// flight is the record producer's profile.
	flight flightProfile
	// projectileCounter tracks and seeds the World's saved projectile free
	// index across missions.
	projectileCounter bool
	// loadedTavernStock orders the tavern's mercenary cells by the stock ids
	// the allocator of a won mission or a town LOAD gives (TAVERN-ORDER-015).
	loadedTavernStock bool
	// heldMarks is the held mark of a lasting effect by the arm its spell
	// runs, where the game's geometry or picture is not the arm's own kind.
	heldMarks map[uint16]heldMark
	// unitVoices are the game's command and selection voices.
	unitVoices unitVoiceRules
	// objectives is the game's row of the objectives panel and outcome text
	// (questobjectives.go).
	objectives objectivesProfile
	// generator is the game's hero generator row (chargen.go).
	generator generatorProfile
	// hire is the game's hire rows, moment and cost (hire.go).
	hire *hireProfile
	// documents names the items whose use opens the documents panel.
	documents itemSet
	// spreadFullFirstLine is ui.DocumentPanelArt's rule of the same name; the
	// first game leaves a paragraph's last line ragged (TEXT-139).
	spreadFullFirstLine bool
	// arrowLightsByPage is ui.DocumentPanelArt's rule of the same name.
	arrowLightsByPage bool
	// packHolds names the carried items no drag lifts off the mission strip.
	packHolds itemSet
}

func (f *gameFiles) spellTakesBody(id uint32) bool {
	if id > 0xffff {
		return false
	}
	rows := []sim.SpellRule{{ID: uint16(id)}}
	if f.spellArms != nil {
		f.spellArms(rows)
	}
	return sim.SpellArmTakesBody(rows[0].ArmID())
}

// spellcasterValue is the actor value the SPELLCASTER caption tests: the
// occupied book slots (UNIT-231). A person holds a book only above
// zero maximum mana (TAVERN-035, R2-ENGINE-580).
func (g *gameFiles) spellcasterValue(maxMana int32, spells uint32, person bool) int32 {
	if (person || g.manaSpellcaster) && maxMana <= 0 {
		return 0
	}
	const slots = 1<<(sim.BookWireSlots+1) - 2
	return int32(spells & slots)
}

// ghostClass is the Ghost's unit class.
const ghostClass = 69

// boundaryAlways reports whether a unit class draws its boundary sheet with
// Smoothing off: the Ghost keeps its boundary sheet in both games
// (SPR256-167, R2-ENGINE-5554).
func boundaryAlways(class int32) bool {
	return class == ghostClass
}

// terrainCostsAddress is the installed Terrain cost table's address.
const terrainCostsAddress = worldPrefix + "data/map.reg"

// guardRangeAddress is the installed AI registry's address.
const guardRangeAddress = worldPrefix + "data/ai.reg"

var firstGameFiles = gameFiles{
	keepTownView:         false,
	zeroWordRuins:        false,
	plainScrolls:         false,
	piercingTypes:        []int32{73},
	pickupInk:            ui.MessageWhite,
	relationLines:        firstRelationLines,
	firstRelationSlot:    0,
	documents:            itemSet{codes: firstDocumentCodes()},
	packHolds:            itemSet{},
	messagePolicy:        latchMessagePolicy,
	missionAutosaveLabel: func(_ ui.Words, mission int) string { return fmt.Sprintf("autosave start mission %d", mission) },
	missingEventDialogue: false,
	heroCardSight:        false,
	heroLabelSpeakers:    []int64{21, 22, 23, 24, 25, 26},
	editorTables:         firstEditorTables,
	choiceCatalogs:       firstChoiceCatalogs,
	hire:                 &tavernHires,
	cursorHotspots:       firstCursorHotspots,
	cursorFrames:         &firstCursorFrames,
	portraitByType:       nil,
	copiedPortraits:      nil,
	optionHints:          true,
	cardHints:            false,
	hiredDropAtHolder:    true,
	shadowsByMap:         false,
	missionScreen:        ui.MissionScreen{NoticeOnScreen: true, ClearMessagesOnEntry: false},
	boundedSaveView:      true,
	liftedSkillWords:     false,
	newTownView:          0,
	multiplayerMaps:      MultiplayerMapRule{},
	numberedPlayers:      false,
	savedLine:            true,
	characters:           firstCharacterFiles,
	table:                databin.ROM1Layout,
	mapFormat:            alm.FirstFormat,
	scriptCompiler:       mapload.FirstGameScript,
	menuLayout:           menu.FirstLayout,
	eventSection:         nil,
	unitKeys:             mapload.ClassUnitKeys,
	freshPlayers:         mapload.SlotPlayers,
	creatureBooks:        mapload.FirstGameCreatureBooks,
	itemNameKeys:         ItemNameKeyAddress,

	flight: flightProfile{registryRows: true, classRule: storedFlightClass, overFog: true},

	projectileCounter: true,
	loadedTavernStock: true,
	unitVoices:        firstGameVoices,
	generator: generatorProfile{templates: false, missingProfile: [2]data.Profile{constructorDefaultProfile(), constructorDefaultProfile()},
		campaignOutfit: false, documents: true, roomCard: false, start: generatorStartMission},
	objectives: objectivesProfile{},
	// The second game's columns, which the first game leaves at their zero.
	testMissionRefusals:    nil,
	objectMargins:          objectMargins{},
	editorCatalog:          firstEditorCatalog,
	task:                   missionTextPages{},
	stockUse:               mapload.StockUse{},
	spellArms:              nil,
	creatureDifficulty:     nil,
	deathItems:             firstRandomItems,
	unitDeathItems:         false,
	mintsWornSpell:         false,
	shippedOwnerColours:    ownerOrdinalColours,
	itemPacket:             "",
	itemRows:               nil,
	savePages:              firstSavePages,
	saveDetail:             nil,
	sessionConfig:          "",
	updateListSkips:        true,
	sessionHeroLabels:      false,
	unknownChatRaw:         false,
	mapShop:                firstMapShop,
	messageRestart:         false,
	refusedText:            func(locale.Locale) string { return "" },
	spreadFullFirstLine:    false,
	arrowLightsByPage:      false,
	fallenAirPassed:        false,
	missionSelectedStarts:  nil,
	gameMenu:               ui.GameMenuProfile{},
	humanSpeakers:          false,
	heroSpeaker:            0,
	schoolPoolExperience:   false,
	classStatCaps:          false,
	entryDerive:            true,
	lastWeaponReach:        false,
	actorKindWords:         false,
	structureKeepsZeroWord: nil,
	fallbackSpeakers:       false,
	unitSpeakers:           false,
	creatureRowPictures:    false,
	creaturePortraits:      creaturePortraitProfile{},
	manaSpellcaster:        false,
	heldMarks:              nil,
}

// secondGameMenu's town popup asks for (100,100)-(440,340), 340 by 240
// (R2-ENGINE-441); the dialog base snaps it to 296 by 232.
var secondGameMenu = ui.GameMenuProfile{Rows: ui.SecondGameMenuRows, TownRootPanel: image.Rect(100, 100, 440, 340),
	NativeMissionWindows: true, MissionBackdrop: color.RGBA{A: 48},
	Conduct: ui.GameMenuConduct{EndQuestFocus: 1, AbortGameFocus: 2}}

var secondGameFiles = gameFiles{
	keepTownView:        true,
	zeroWordRuins:       true,
	plainScrolls:        true,
	piercingTypes:       []int32{70, 73, 104},
	pickupInk:           ui.MessageGrey,
	relationLines:       secondRelationLines,
	firstRelationSlot:   sessionSeat,
	messagePolicy:       reportMessagePolicy,
	testMissionRefusals: map[string]error{mod.MissionGuest: errors.New("Test play plays first-game maps only: this campaign has no guest missions")},
	characters:          secondCharacterFiles,
	editorCatalog:       secondEditorCatalog,
	editorTables:        secondEditorTables,
	choiceCatalogs:      secondChoiceCatalogs,
	shippedOwnerColours: playerRowColours,
	hire:                &bankHires,
	cursorHotspots:      secondCursorHotspots,
	cursorFrames:        nil,
	portraitByType: map[int32]image.Point{
		64:  {X: 30, Y: 72},
		65:  {X: 26, Y: 23},
		66:  {X: 10, Y: 44},
		67:  {X: -1, Y: -1},
		68:  {X: 15, Y: 21},
		69:  {X: 32, Y: 21},
		70:  {X: -1, Y: -1},
		71:  {X: 7, Y: 49},
		72:  {X: -1, Y: -1},
		73:  {X: -1, Y: -1},
		74:  {X: 8, Y: 72},
		75:  {X: -1, Y: -1},
		76:  {X: -1, Y: -1},
		77:  {X: -1, Y: -1},
		78:  {X: -1, Y: -1},
		79:  {X: 30, Y: 72},
		80:  {X: 23, Y: 31},
		81:  {X: 43, Y: 7},
		82:  {X: 37, Y: 28},
		83:  {X: 37, Y: 28},
		84:  {X: 37, Y: 28},
		85:  {X: 37, Y: 28},
		86:  {X: 37, Y: 28},
		87:  {X: 37, Y: 28},
		88:  {X: 37, Y: 28},
		89:  {X: 37, Y: 24},
		90:  {X: 37, Y: 24},
		91:  {X: 37, Y: 24},
		92:  {X: 37, Y: 24},
		93:  {X: 37, Y: 15},
		94:  {X: 37, Y: 15},
		95:  {X: 37, Y: 15},
		96:  {X: 37, Y: 15},
		97:  {X: 35, Y: 15},
		98:  {X: 35, Y: 15},
		99:  {X: 35, Y: 14},
		100: {X: 35, Y: 21},
		101: {X: 32, Y: 18},
		102: {X: 15, Y: 21},
	},
	copiedPortraits: map[int32]image.Point{26: {X: 66, Y: 18}, 70: {X: 30, Y: 45}, 72: {X: 38, Y: 11},
		73: {X: 28, Y: 12}, 75: {X: 30, Y: 40}, 76: {X: 4, Y: 100}, 103: {X: 2, Y: 78}, 104: {X: 22, Y: 110},
		105: {X: 14, Y: 60}, 106: {X: 2, Y: 34}, 107: {X: 18, Y: 96}},
	documents:             itemSet{codes: []data.ItemCode{secondQuestDocumentCode}},
	packHolds:             secondPackHolds,
	spreadFullFirstLine:   true,
	arrowLightsByPage:     true,
	fallenAirPassed:       true,
	shadowsByMap:          true,
	missionSelectedStarts: []int{0},
	missionScreen:         ui.MissionScreen{NoticeOnScreen: true, CastArmsUnpicked: true, WaterNeedsLighting: true, MinimapLocalRow0: true, Outcome: ui.SecondGameOutcomeReport(), MovieOnScreen: true, MultiUnitItemCast: true, AmbientDelay: ui.AmbientDelay{Base: 5000, Div: 7}, AnimalGroups: true, ClampedGold: true, GoldButtons: [2]image.Rectangle{image.Rect(68, 118, 138, 138), image.Rect(158, 118, 228, 138)}, UnitInManyGroups: true, GrazingBox: true, Pointer: ui.PointerKeys{CtrlSwarmsFoe: true, AltFirst: true, BookCastTakesSack: true, BookCastSelects: true}, SelectAllFliers: true, SharedSightSheet: true, ShiftStructures: true, DirectionalRelief: true, ClearMessagesOnEntry: true},
	gameMenu:              secondGameMenu,
	table:                 databin.ROM2Layout,
	mapFormat:             alm.SecondFormat,
	objectMargins:         objectMargins{left: 8, top: 8, right: 8, bottom: 4},
	scriptCompiler:        mapload.SecondGameScript,
	menuLayout:            menu.SecondLayout,
	task:                  missionTextPages{sections: true},
	missingEventDialogue:  true,
	heroCardSight:         true,
	eventSection: func(src entrySource, e base.Edition, mission, event int) ([]byte, bool) {
		text := installText(src, missionTextSource.at(mission), InstallTextCode(src, e))
		if !text.present() {
			return nil, false
		}
		body := text.numberedSection("event", event)
		return []byte(body), body != ""
	},
	unitKeys:            mapload.ServerUnitKeys,
	creatureRowPictures: true,
	creaturePortraits:   creaturePortraitProfile{bindingRow: true},
	stockUse:            mapload.StockUse{Suited: true, CreatureShieldOnly: true},
	spellArms:           mapload.SecondGameSpellArms,
	freshPlayers:        mapload.NoFreshPlayers,
	creatureBooks:       mapload.ClassCellBooks,
	creatureDifficulty:  mapload.SecondGameCreatureDifficulty,
	deathItems:          secondDeathItems,
	unitDeathItems:      true,
	mintsWornSpell:      true,
	itemNameKeys:        worldPrefix + "data/itemname.bin",
	itemPacket:          worldPrefix + "data/itemname.pkt",
	itemRows:            bagItemRows,
	savePages:           secondSavePages,
	saveDetail:          saveRowDetail,
	// R2-ENGINE-271, R2-ENGINE-571: a mission-start save carries the
	// patch.txt row 55 label.
	missionAutosaveLabel: func(w ui.Words, _ int) string { return w.RestartLastMission },
	multiplayerMaps:      MultiplayerMapRule{ShowLevel: true, Extras: true, LevelMin: 1, LevelMax: 4},
	sessionConfig:        "srv.cfg",
	updateListSkips:      false,
	sessionHeroLabels:    true,
	unknownChatRaw:       true,
	mapShop:              secondMapShop,
	messageRestart:       true,
	refusedText:          func(l locale.Locale) string { return l.SecondRefusedText },
	cardHints:            true,
	hiredDropAtHolder:    false,
	numberedPlayers:      true,
	savedLine:            false,
	// The starting rows' server ids give key 21 (R2-ENGINE-072).
	humanSpeakers: true,
	heroSpeaker:   21,
	// R2-ENGINE-579.
	schoolPoolExperience: true,
	// R2-ENGINE-290.
	classStatCaps: true,
	// R2-ENGINE-7618.
	entryDerive: false,
	// R2-ENGINE-5400.
	lastWeaponReach: true,
	// R2-ENGINE-319, R2-ENGINE-320, R2-ENGINE-525.
	actorKindWords: true,
	// R2-ENGINE-2656.
	structureKeepsZeroWord: mapedit.SecondKeepsOnZeroWord,
	// R2-ENGINE-5013.
	manaSpellcaster: true,
	// R2-ENGINE-583.
	fallbackSpeakers: true,
	unitSpeakers:     true,
	flight: flightProfile{FlightProfile: sim.FlightProfile{Release: sim.ReleaseAtClient, ShotsNeedArt: true},
		registryRows: false, classRule: (*mapWorld).drawnFlightClassRule, overFog: false},

	heldMarks:  secondHeldMarks,
	objectives: objectivesProfile{lossEntries: true, npcKeys: true},
	unitVoices: secondGameVoices,
	generator: generatorProfile{templates: true, missingProfile: [2]data.Profile{{Fighter: true, HealthColumn: true}, {Fighter: false, HealthColumn: true}},
		campaignOutfit: true, documents: false, roomCard: true, start: generatorStartTown},
	// The first game's columns, which the second game leaves at their zero.
	heroLabelSpeakers: nil,
	boundedSaveView:   false,
	liftedSkillWords:  true,
	newTownView:       8,
	projectileCounter: false,
	loadedTavernStock: false,
	optionHints:       false,
}

// speakerFaces is the speaker table of t's campaign: the catalog's portraits,
// then the campaign's Human, fallback and creature rows for keys it lacks.
func speakerFaces(t *mapload.Table) map[int32]data.NPCFace { return npcFaceList(t, true) }

// CatalogFaces is the catalog's portraits alone, the rows of speakerFaces that
// come from the catalog.
func CatalogFaces(t *mapload.Table) map[int32]data.NPCFace { return npcFaceList(t, false) }

// withCrewClasses copies faces and gives each siege engine's `Platoon` record
// that engine's class (TAVERN-066).
func withCrewClasses(t *mapload.Table, faces map[int32]data.NPCFace) map[int32]data.NPCFace {
	out, edition := maps.Clone(faces), mapload.TableEdition(t)
	for id, rec := range faces {
		if t.Units == nil || !edition.TavernUnit(int(id)) || rec.Kind != data.NPCNoPicture || !rec.Tokens.Has(data.NPCTokenPlatoon) {
			continue
		}
		if member, ok := siegeHireMember(t.Units, int(id)); ok {
			rec.Class, rec.HasClass = member.Class, true
			out[id] = rec
		}
	}
	return out
}

// npcFaceList builds speaker records. R2-ENGINE-819's BMP coordinates and final
// pixels are Medium; native conversion and clip are Unknown.
func npcFaceList(t *mapload.Table, whole bool) map[int32]data.NPCFace {
	if t == nil {
		return nil
	}
	faces := withCrewClasses(t, t.NPCCatalog.Portraits())
	files := tableFiles(t)
	if !whole || !files.humanSpeakers || t.Humans == nil && t.Units == nil {
		return faces
	}
	companions := newTownInstall(t, data.BodyList{}, Campaign{}, nil).joins().byServerID()
	out := map[int32]data.NPCFace{}
	if t.Humans != nil {
		out = data.HumanSpeakerFaces(t.Humans, files.heroSpeaker, companions, func(row int) data.Equipment {
			return mapload.RowOutfit(row, t)
		})
	}
	for k, v := range faces {
		out[k] = v
	}
	if files.fallbackSpeakers {
		for k := data.FallbackSpeakerFirst; k <= data.FallbackSpeakerLast; k++ {
			if _, held := out[k]; !held {
				out[k], _ = data.FallbackSpeakerFace(k)
			}
		}
	}
	if files.unitSpeakers && t.Units != nil {
		for row := 1; row < t.Units.Len(); row++ {
			params := t.Units.EntryParams(row)
			key, ok := data.UnitServerID(params)
			if !ok || key <= 0 || t.Units.EntryName(row) == "" {
				continue
			}
			if _, held := out[key]; held {
				continue
			}
			def, err := data.NewUnitDef(t.Units.EntryName(row), params)
			if err == nil {
				rec := data.NPCFace{Kind: data.NPCPortrait, Class: def.TypeID, HasClass: true, Face: int(def.Face),
					Tokens: data.NPCTokens(data.NPCTokenNotHuman) | data.NPCTokens(data.NPCTokenPicture) | data.NPCTokens(data.NPCTokenFace)}
				if window, own := unitPortraitWindow(files, def.TypeID); own {
					rec.WindowX, rec.WindowY, rec.HasWindow = window.Min.X, window.Min.Y, true
				}
				rec.ByNumber = true
				out[key] = rec
			}
		}
	}
	return out
}

// unitPortraitWindow is the dialogue pane's cut of class typeID's portrait
// where it differs from the authored one.
func unitPortraitWindow(files *gameFiles, typeID int32) (image.Rectangle, bool) {
	origin, found := files.portraitByType[typeID]
	if !found || origin.Y == -1 {
		return image.Rectangle{}, false
	}
	window := ui.NoticeFaceWindow(origin.X, origin.Y)
	if window == ui.AuthoredDialogueLayout().PortraitWindow {
		return image.Rectangle{}, false
	}
	return window, true
}

// gameFilesRows are the rows of file readers by the name an edition's Files
// field gives. The readers reach this table through the lookup, so init
// fills it once the rows are built, then checks every table the editions
// name.
var gameFilesRows *rowtable.Rows[*gameFiles]

func init() {
	gameFilesRows = rowtable.New("files", "Files",
		rowtable.Row[*gameFiles]{Name: "rom1", Value: &firstGameFiles}, rowtable.Row[*gameFiles]{Name: "rom2", Value: &secondGameFiles})
	if err := base.CheckEditions(); err != nil {
		panic(err)
	}
}

// editionFiles are the file readers edition e names; a name without a row
// panics.
func editionFiles(e base.Edition) *gameFiles { return gameFilesRows.Of(e.Files) }

// filesOf are the file readers of game g.
func filesOf(g base.Game) *gameFiles { return editionFiles(g.Edition()) }

// files are the file readers of the profile the install was detected as.
func (f *FrontEnd) files() *gameFiles { return filesOf(f.Base().Profile.GameOf()) }

// editionDialect is the script dialect edition e names.
func editionDialect(e base.Edition) sim.ScriptDialect { return sim.DialectNamed(e.Script) }

// MultiplayerMapRuleOf returns game g's multiplayer map choice rule.
func MultiplayerMapRuleOf(g base.Game) MultiplayerMapRule { return filesOf(g).multiplayerMaps }

// tableEdition is mapload.TableEdition(t), as a value.
func tableEdition(t *mapload.Table) base.Edition { return *mapload.TableEdition(t) }

// hireProfile is the hire of the game campaign c belongs to: the bank's, as
// the book bound last states it, and the tavern's for no bank campaign.
func (c *secondCampaign) hireProfile() *hireProfile {
	switch {
	case c == nil:
		return &tavernHires
	case c.hire != nil:
		return c.hire
	}
	return &bankHires
}

// bindHires takes the hires as layered book b states them, nil where no mod
// does. Whatever makes or restores a campaign binds it, and its town screen
// and a won mission bind it again.
func (c *secondCampaign) bindHires(b *townBook) {
	if c != nil {
		c.hire = b.hiresOver(nil)
	}
}

// hireProfile is the hire of the game whose catalog the book is, as its mods
// state it.
func (b *townBook) hireProfile() *hireProfile {
	if b.offerTable() == town.InnTable {
		return b.hiresOver(&bankHires)
	}
	return b.hiresOver(&tavernHires)
}

// hiresOver is the hires of b's mods, or the game's own without any.
func (b *townBook) hiresOver(own *hireProfile) *hireProfile {
	if b == nil || b.hires == nil {
		return own
	}
	return b.hires
}

// tableCampaign and tableFiles are the campaign service and file readers of
// that edition.
func tableCampaign(t *mapload.Table) *campaignService { return campaignOf(tableEdition(t).Game) }

func tableFiles(t *mapload.Table) *gameFiles { return editionFiles(tableEdition(t)) }

// openMap reads a map in the grammar the game's row names.
func (f *gameFiles) openMap(b []byte) (*alm.Map, error) { return alm.OpenFormat(b, f.mapFormat) }

// tableDialect is the script dialect of that edition.
func tableDialect(t *mapload.Table) sim.ScriptDialect { return editionDialect(tableEdition(t)) }

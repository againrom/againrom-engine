package game

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/databin"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/menu"
	"againrom/pkg/rowtable"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// gameFiles are the readers of the installed files the two games lay out
// differently, each a value the one body calls. The last three are handed to
// the definition table for the placement decoder.
type gameFiles struct {
	heroLabelSpeakers   []int64
	testMissionRefusals map[string]error
	hover               ui.HoverProfile
	// dollSounds state how the mission inventory decides a figure change and
	// the sfx.res members it plays; empty sources stay silent.
	dollSounds dollSoundProfile
	// characterSounds are the sfx.res members the character page's plaques
	// request; empty members stay silent.
	characterSounds ui.CharacterSounds
	cursorHotspots  [28]image.Point
	table           databin.Layout
	mapFormat       alm.Format
	// objectMargins are the edge cells that draw no object; zero, the first
	// game's, draws every cell.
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
	eventText    func(src entrySource, e base.Edition, mission, event int) ([]byte, bool)
	unitKeys     mapload.UnitKeys
	stockUse     mapload.StockUse
	spellArms    func([]sim.SpellRule)
	freshPlayers mapload.PlayerPolicy
	// storedFormMerge keeps a plain item and a constructed one of the same
	// code apart in a pack merge: no second-game claim states its equality.
	storedFormMerge bool
	// creatureBooks is the creature book source; nil is the first game's.
	creatureBooks *mapload.CreatureBooks
	// creatureDifficulty is the game's arithmetic for a placed creature;
	// nil is the first game's.
	creatureDifficulty *mapload.CreatureDifficulty
	// deathItems builds a table's death item draw; nil, the first game's,
	// draws no death item.
	deathItems func(*mapload.Table) sim.DeathItemDraw
	// storedWeaponSpell writes a worn Weapon's Spell as the World holds it,
	// without building a missing one: no second-game claim states the rule.
	storedWeaponSpell bool
	// releasedSpellReadout describes a spell weapon and states a caster's card
	// damage from the spell its attack releases, the readout this build kept
	// before ITEM-211 and HERO-172: no second-game claim states either.
	releasedSpellReadout bool
	// shippedOwnerColours is the column a shipped mission's owners take their
	// colour from: the map player row's, or the owner ordinal (R2-ENGINE-963).
	shippedOwnerColours ownerColourSource
	// itemNameKeys is the key half of the item-name table; the lines are
	// main.res text/itemname.txt in both games (R2-ENGINE-267).
	itemNameKeys string
	itemPacket   string
	// guardRange is the address of the registry the guard radius floor is in.
	guardRange string
	// itemRows reads a carried item's code as the rows the game's composer
	// row names it by; nil for a game whose composer row names by code.
	itemRows func(code uint16) *mapload.ItemRows
	// autoCastCaptions are the dialogs text lines of the automatic-casting
	// row: its label and the three levels, or none.
	// planeCosts is the address of the installed Terrain cost table every
	// World of the game prices cells with and the cell planes and the map
	// checker read; both games read it (R2-ENGINE-4393).
	planeCosts       string
	autoCastCaptions []int
	// savePages are the game's own load and save pages, or nil for the
	// first game's LOAD window and save dialog. ownSaves makes both pages
	// list only this game's game*.sav files by their label.
	savePages func(*FrontEnd) *ui.SavePages
	ownSaves  bool
	// missionAutosaveSlot is the file base a mission-start autosave
	// overwrites, or nextFreeSlot for the smallest unused gameNNNN slot.
	missionAutosaveSlot string
	// missionAutosaveLabel is the label a mission-start autosave of the
	// given mission carries.
	missionAutosaveLabel func(w ui.Words, mission int) string
	boundedSaveView      bool
	// characterDelete shows Delete on the character list page: the first
	// game's page has it (MENU-ROUTE-163); the second game's page has
	// Accept, Delete, Rename and Cancel (owner's picture of the original).
	characterDelete bool
	// multiplayerMaps states the multiplayer map choice filter and level
	// column rule (SESS-100, R2-ASSET-403, R2-ENGINE-1842).
	multiplayerMaps MultiplayerMapRule
	// netSeats are the host's and joined player's roster numbers in a network
	// session. The second game seats humans above the map's own Players at 16
	// and 17 (R2-ENGINE-2070, R2-ASSET-238); the first game keeps 1 and 2.
	netSeats      [2]uint32
	sessionConfig string
	// sessionHeroLabels: on a session map each human player's hero carries
	// its name label (DIV-6538).
	sessionHeroLabels bool
	// characters is the game's row of the character store.
	characters characterStoreRow
	// orderThresholds keeps each actor's Withdraw and Wimpy in its SAV Order
	// or command block, written on SAVE and read on LOAD (AI-WITHDRAW-027,
	// R2-ENGINE-1005).
	orderThresholds bool
	// heroSavedType writes a party hero's SAV T0E from the hero, the
	// player-character constructor's type (HERO-CLASS-013, HERO-191); no
	// second-game claim states the rule.
	heroSavedType bool
	// missionBookClosed opens a new mission with the spellbook switched off,
	// as the first game's own mission-start saves store it (DIV-4020); the
	// second game follows by owner direction while no second-game claim
	// states its mission-start panels.
	missionBookClosed bool
	// missionPackClosed opens a new mission with the inventory row switched
	// off: the first game's MISSION-ROUTE-093, the second game's R2-ENGINE-588
	// (DIV-4020).
	missionPackClosed bool
	// missionSelectedStarts are the indexes of the mission's start units a
	// new mission opens with selected: the second game's hero, so the
	// portrait, the command grid and the sheet show him under the opening
	// dialogue, as its original draws them (R2-ASSET-148).
	missionSelectedStarts []int
	// purseMoneyWord makes the inventory purse's hover the install's one-line
	// money word.
	purseMoneyWord bool
	// optionHints gives a patched Game Options caption as its box's hint too.
	optionHints bool
	// missionScreen is the game's mission screen layout data.
	missionScreen ui.MissionScreen
	// messagePolicy is the delivery row of the game's mission messages.
	messagePolicy missionMessagePolicy
	// gameMenu is the game's game-menu data.
	gameMenu ui.GameMenuProfile
	// dialogueDefault is the text a mission dialogue shows when its message
	// has no page 1 (DIALOGUE-049); empty opens no dialogue for it. The
	// second game follows the first by owner direction while no second-game
	// claim states its panel's default (DIV-4053).
	dialogueDefault string
	// humanSpeakers adds data.HumanSpeakerFaces beside the registry's
	// records, which win; heroSpeaker is the player's key.
	humanSpeakers bool
	heroSpeaker   int32
	// schoolPoolExperience grows the pools by the five school skills alone.
	schoolPoolExperience bool
	// classStatCaps caps each statistic at its class-and-sex base.
	classStatCaps bool
	// rangedFillsHands counts a ranged class as filling both hands.
	rangedFillsHands bool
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
	portraitWindows     portraitWindowProfile
	// manaSpellcaster holds the actor value the SPELLCASTER caption tests
	// nonzero only for an actor with a mana pool (DIV-4086).
	manaSpellcaster bool
	// bookSpellcaster projects the book mask for people and creatures.
	bookSpellcaster bool
	// fogStampOnMove folds a moved party body's sight into the fog between
	// the periodic refreshes; the second game stamps a body at a cell's centre
	// instead.
	fogStampOnMove bool
	// fogStampAtCentre folds a body's sight into the fog on a tick it stands at
	// the centre of a cell other than the one it last lit, also in a walk
	// (R2-ENGINE-4396, R2-ENGINE-5619).
	fogStampAtCentre bool
	// flight is the record producer's profile.
	flight flightProfile
	// targetMarkOnRelease attaches Heal and Drain showers to their actor.
	targetMarkOnRelease bool
	// teleportSoundAtStart sounds a Teleport's run at the cell the cast began
	// in (DIV-4289).
	teleportSoundAtStart bool
	// riderCastSilent leaves a fighter's weapon spell without the cast sound.
	riderCastSilent bool
	// commonBurstSound silences the cell sound of the picture 51 burst, which
	// sounds from its common driver phase.
	commonBurstSound bool
	// projectileCounter tracks and seeds the World's saved projectile free
	// index across missions.
	projectileCounter bool
	// mageCardWeaponSpell states a unit card's weapon spell from the mage's
	// worn weapon instead of the spell its attack releases.
	mageCardWeaponSpell bool
	// loadedTavernStock orders the tavern's mercenary cells after a town LOAD
	// by the stock ids the loaded allocator gives (TAVERN-ORDER-015).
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
	// opensDocuments names the item codes whose use opens the documents panel.
	opensDocuments func(data.ItemCode) bool
	// packFixed names the carried items no drag lifts off the mission strip;
	// nil lets every item be dragged.
	packFixed func(table *mapload.Table, code data.ItemCode, network bool) bool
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

// The first game's drawable receives the occupied book slots (UNIT-231,
// DIV-1809).
// Only the Human constructor gates its book on maximum mana (TAVERN-035).
func (g *gameFiles) spellcasterValue(value, maxMana int32, spells uint32, person bool) int32 {
	if g.manaSpellcaster && maxMana <= 0 {
		return 0
	}
	if g.bookSpellcaster {
		if person && maxMana <= 0 {
			return 0
		}
		const slots = 1<<(sim.BookWireSlots+1) - 2
		return int32(spells & slots)
	}
	return value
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
	opensDocuments:       data.RaisesDocuments,
	packFixed:            nil,
	messagePolicy:        latchMessagePolicy,
	missionAutosaveSlot:  nextFreeSlot,
	missionAutosaveLabel: func(_ ui.Words, mission int) string { return fmt.Sprintf("autosave start mission %d", mission) },
	heroLabelSpeakers:    []int64{21, 22, 23, 24, 25, 26},
	editorTables:         firstEditorTables,
	choiceCatalogs:       firstChoiceCatalogs,
	hire:                 &tavernHires,
	hover:                ui.KindRectangleHover,
	cursorHotspots:       firstCursorHotspots,
	portraitWindows:      portraitWindowProfile{fallback: ui.AuthoredDialogueLayout().PortraitWindow},
	missionPackClosed:    true,
	purseMoneyWord:       true,
	optionHints:          true,
	missionScreen:        ui.MissionScreen{ColumnW: ui.MissionPanelW, NoticeOnScreen: true, ShroudEdge: ui.ShroudEdgeRamp, InstalledGold: true, HeldItemToFront: true, EnterClosesDocuments: true, OwnerRampNumerals: true, TipOutlivesMission: true},
	boundedSaveView:      true,
	characterDelete:      true,
	multiplayerMaps:      MultiplayerMapRule{MinWord70: 2},
	netSeats:             [2]uint32{sim.SelfSlot, netSecondSlot},
	characters:           firstCharacterFiles,
	orderThresholds:      true,
	heroSavedType:        true,
	missionBookClosed:    true,
	table:                databin.ROM1Layout,
	mapFormat:            alm.FirstFormat,
	scriptCompiler:       mapload.FirstGameScript,
	menuLayout:           menu.FirstLayout,
	eventText: func(src entrySource, _ base.Edition, mission, event int) ([]byte, bool) {
		return ReadEventText(src, mission, event)
	},
	unitKeys:        mapload.ClassUnitKeys,
	freshPlayers:    mapload.SlotPlayers,
	creatureBooks:   mapload.FirstGameCreatureBooks,
	itemNameKeys:    ItemNameKeyAddress,
	planeCosts:      terrainCostsAddress,
	guardRange:      guardRangeAddress,
	dialogueDefault: dialogueDefaultText,

	fogStampOnMove:       true,
	flight:               flightProfile{registryRows: true, classRule: storedFlightClass, overFog: true},
	targetMarkOnRelease:  true,
	teleportSoundAtStart: false,
	riderCastSilent:      true,
	commonBurstSound:     true,
	projectileCounter:    true,
	mageCardWeaponSpell:  true,
	loadedTavernStock:    true,
	// TAVERN-035, TEXT-135.
	bookSpellcaster: true,
	unitVoices:      firstGameVoices,
	generator: generatorProfile{templates: false, missingProfile: [2]data.Profile{constructorDefaultProfile(), constructorDefaultProfile()},
		campaignOutfit: false, documents: true, roomCard: false, start: generatorStartMission},
	// DIV-6220: the second game's sub-objectives, read from page files.
	objectives: objectivesProfile{subobjectives: true},
	// The second game's columns, which the first game leaves at their zero.
	testMissionRefusals:    nil,
	objectMargins:          objectMargins{},
	dollSounds:             dollSoundProfile{},
	characterSounds:        ui.CharacterSounds{},
	editorCatalog:          firstEditorCatalog,
	task:                   missionTextPages{},
	stockUse:               mapload.StockUse{},
	spellArms:              nil,
	storedFormMerge:        false,
	creatureDifficulty:     nil,
	deathItems:             nil,
	storedWeaponSpell:      false,
	releasedSpellReadout:   false,
	shippedOwnerColours:    ownerOrdinalColours,
	itemPacket:             "",
	itemRows:               nil,
	autoCastCaptions:       nil,
	savePages:              nil,
	ownSaves:               false,
	sessionConfig:          "",
	sessionHeroLabels:      false,
	missionSelectedStarts:  nil,
	gameMenu:               ui.GameMenuProfile{Session: &sessionMenuConduct},
	humanSpeakers:          false,
	heroSpeaker:            0,
	schoolPoolExperience:   false,
	classStatCaps:          false,
	rangedFillsHands:       false,
	actorKindWords:         false,
	structureKeepsZeroWord: nil,
	fallbackSpeakers:       false,
	unitSpeakers:           false,
	creatureRowPictures:    false,
	creaturePortraits:      creaturePortraitProfile{},
	manaSpellcaster:        false,
	fogStampAtCentre:       false,
	heldMarks:              nil,
}

// secondGameMenu's town popup stands at (100,100), 440x340 (R2-ENGINE-441).
// Its windows keep their frame shadow in the panel: no claim of this game
// states the remap of the scene under a menu window.
// sessionMenuConduct is a session map's menu conduct in either game, the
// second game's (DIV-6712).
var sessionMenuConduct = ui.GameMenuConduct{WindowsCloseMenu: true, EndQuestFocus: 1, AbortGameFocus: 2}

var secondGameMenu = ui.GameMenuProfile{Session: &sessionMenuConduct, Rows: ui.SecondGameMenuRows, TownRootPanel: image.Rect(100, 100, 540, 440),
	NativeMissionWindows: true, MissionBackdrop: color.RGBA{A: 64}, ShadowInPanel: true, WindowsCloseMenu: true,
	EndQuestFocus: 1, AbortGameFocus: 2,
	DiplomacyColumns: []ui.DiplomacyColumn{ui.DiplomacyEnemy, ui.DiplomacyAlliance, ui.DiplomacyVisible, ui.DiplomacySilent},
	// DiplomacyBars: seven other Players and the local row (R2-ENGINE-4487: no row dropped).
	DiplomacyBars: 8}

var secondGameFiles = gameFiles{
	messagePolicy:       reportMessagePolicy,
	testMissionRefusals: map[string]error{mod.MissionGuest: errors.New("Test play plays first-game maps only: this campaign has no guest missions")},
	characters:          secondCharacterFiles,
	characterDelete:     true,
	editorCatalog:       secondEditorCatalog,
	editorTables:        secondEditorTables,
	choiceCatalogs:      secondChoiceCatalogs,
	shippedOwnerColours: playerRowColours,
	hire:                &bankHires,
	dollSounds: dollSoundProfile{mixed: dollAnyGain,
		on: dollSoundSource{member: "put_on.wav"}, off: dollSoundSource{member: "put_off.wav"}},
	characterSounds: ui.CharacterSounds{Accept: "Click_Ok.wav", Delete: "Delete.wav", Cancel: "Undo.wav", Rename: "Rename.wav"},
	hover:           ui.KindRectangleHover,
	cursorHotspots:  secondCursorHotspots,
	portraitWindows: portraitWindowProfile{
		fallback: ui.AuthoredDialogueLayout().PortraitWindow,
		byType: map[int32]image.Point{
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
	},
	fogStampAtCentre:      true,
	planeCosts:            terrainCostsAddress,
	guardRange:            guardRangeAddress,
	missionPackClosed:     true,
	opensDocuments:        secondOpensDocuments,
	packFixed:             secondPackFixed,
	missionSelectedStarts: []int{0},
	missionScreen:         ui.MissionScreen{ColumnW: ui.MissionPanelW, NoticeOnScreen: true, StructureSightByColumn: true, MinimapLocal: color.RGBA{R: 82, G: 121, B: 231, A: 0xff}, Outcome: ui.SecondGameOutcomeReport(), MovieOnScreen: true, ShroudEdge: ui.ShroudEdgeGradient, MultiUnitItemCast: true, AmbientDelay: ui.AmbientDelay{Base: 5000, Div: 7}, EffectBoundaryAlways: true},
	gameMenu:              secondGameMenu,
	missionBookClosed:     true,
	dialogueDefault:       dialogueDefaultText,
	table:                 databin.ROM2Layout,
	mapFormat:             alm.SecondFormat,
	objectMargins:         objectMargins{left: 8, top: 8, right: 8, bottom: 4},
	scriptCompiler:        mapload.SecondGameScript,
	menuLayout:            menu.SecondLayout,
	task:                  missionTextPages{sections: true},
	eventText: func(src entrySource, e base.Edition, mission, event int) ([]byte, bool) {
		text := installText(src, missionTextSource.at(mission), InstallTextCode(src, e))
		if !text.present() {
			return nil, false
		}
		body := text.numberedSection("event", event)
		return []byte(body), body != ""
	},
	unitKeys:             mapload.ServerUnitKeys,
	creatureRowPictures:  true,
	creaturePortraits:    creaturePortraitProfile{bindingRow: true},
	stockUse:             mapload.StockUse{Suited: true, CreatureShield: true},
	spellArms:            mapload.SecondGameSpellArms,
	freshPlayers:         mapload.NoFreshPlayers,
	storedFormMerge:      true,
	creatureBooks:        mapload.ClassCellBooks,
	creatureDifficulty:   mapload.SecondGameCreatureDifficulty,
	orderThresholds:      true,
	deathItems:           secondDeathItems,
	storedWeaponSpell:    true,
	releasedSpellReadout: true,
	itemNameKeys:         worldPrefix + "data/itemname.bin",
	itemPacket:           worldPrefix + "data/itemname.pkt",
	itemRows:             bagItemRows,
	// R2-ASSET-085.
	autoCastCaptions: []int{170, 171, 172, 173},
	savePages:        secondSavePages,
	ownSaves:         true,
	// R2-ENGINE-271, R2-ENGINE-571: a mission-start save overwrites
	// game9999.sav and carries the patch.txt row 55 label.
	missionAutosaveSlot:  "game9999",
	missionAutosaveLabel: func(w ui.Words, _ int) string { return w.RestartLastMission },
	multiplayerMaps:      MultiplayerMapRule{MinWord70: 2, ShowLevel: true, Extras: true, LevelMin: 1, LevelMax: 4},
	netSeats:             [2]uint32{netSecondGameSeat, netSecondGameSeat + 1},
	sessionConfig:        "srv.cfg",
	sessionHeroLabels:    true,
	// The starting rows' server ids give key 21 (R2-ENGINE-072).
	humanSpeakers: true,
	heroSpeaker:   21,
	// R2-ENGINE-579.
	schoolPoolExperience: true,
	// R2-ENGINE-290.
	classStatCaps: true,
	// R2-ENGINE-2973.
	rangedFillsHands: true,
	// R2-ENGINE-319, R2-ENGINE-320, R2-ENGINE-525.
	actorKindWords: true,
	// R2-ENGINE-2656.
	structureKeepsZeroWord: mapedit.SecondKeepsOnZeroWord,
	// R2-ASSET-150.
	purseMoneyWord: true,
	// R2-ENGINE-580.
	manaSpellcaster: true,
	// R2-ENGINE-583.
	fallbackSpeakers: true,
	unitSpeakers:     true,
	flight: flightProfile{FlightProfile: sim.FlightProfile{Release: sim.ReleaseAtClient, StartFromMovedCaster: true, ShotsNeedArt: true},
		registryRows: false, classRule: (*mapWorld).drawnFlightClassRule, overFog: false},
	targetMarkOnRelease: true,
	// R2-ENGINE-704: state 8 for the type's attack frame list, Sfx 554 at
	// AttackDelay from that run and none from the cast message.
	teleportSoundAtStart: true,
	riderCastSilent:      false,
	heldMarks:            secondHeldMarks,
	objectives:           objectivesProfile{subobjectives: true, lossEntries: true, npcKeys: true},
	unitVoices:           secondGameVoices,
	generator: generatorProfile{templates: true, missingProfile: [2]data.Profile{{Fighter: true, HealthColumn: true}, {Fighter: false, HealthColumn: true}},
		campaignOutfit: true, documents: false, roomCard: true, start: generatorStartTown},
	// The first game's columns, which the second game leaves at their zero.
	heroLabelSpeakers:   nil,
	boundedSaveView:     false,
	heroSavedType:       false,
	bookSpellcaster:     false,
	fogStampOnMove:      false,
	commonBurstSound:    false,
	projectileCounter:   false,
	mageCardWeaponSpell: false,
	loadedTavernStock:   false,
	optionHints:         false,
}

// speakerFaces is the speaker table of t's campaign: the catalog's portraits,
// then the campaign's Human, fallback and creature rows for keys it lacks.
func speakerFaces(t *mapload.Table) map[int32]data.NPCFace { return npcFaceList(t, true) }

// CatalogFaces is the catalog's portraits alone, the rows of speakerFaces that
// come from the catalog.
func CatalogFaces(t *mapload.Table) map[int32]data.NPCFace { return npcFaceList(t, false) }

type portraitWindowProfile struct {
	fallback image.Rectangle
	byType   map[int32]image.Point
}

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
// pixels are Medium; native conversion and clip are Unknown (DIV-4467).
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
			return equipmentFromSlots(mapload.RowOutfit(row, t))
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
				window := files.portraitWindows.fallback
				if origin, found := files.portraitWindows.byType[def.TypeID]; found && origin.Y != -1 {
					window = ui.NoticeFaceWindow(origin.X, origin.Y)
				}
				if window != ui.AuthoredDialogueLayout().PortraitWindow {
					rec.WindowX, rec.WindowY, rec.HasWindow = window.Min.X, window.Min.Y, true
				}
				out[key] = rec
			}
		}
	}
	return out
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

// tableCampaign and tableFiles are the campaign service and file readers of
// that edition.
func tableCampaign(t *mapload.Table) campaignService { return campaignOf(tableEdition(t).Game) }

func tableFiles(t *mapload.Table) *gameFiles { return editionFiles(tableEdition(t)) }

// openMap reads a map in the grammar the game's row names.
func (f *gameFiles) openMap(b []byte) (*alm.Map, error) { return alm.OpenFormat(b, f.mapFormat) }

// tableDialect is the script dialect of that edition.
func tableDialect(t *mapload.Table) sim.ScriptDialect { return editionDialect(tableEdition(t)) }

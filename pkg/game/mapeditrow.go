package game

import (
	"errors"
	"math"
	"reflect"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// kindSet is a set of inspection record kinds; nil holds every kind.
type kindSet map[ui.RecordKind]bool

func (k kindSet) has(kind ui.RecordKind) bool { return k == nil || k[kind] }

// editRow is what the map editor's one host may do on a map of one format.
// A row holds values, word keys and named seams; a seam a format does not
// have is nil in its row. The record sections and the script profile of a
// format are the row of the same format in pkg/mapedit.
type editRow struct {
	// metaRanges are the words of the map properties that have a name and a
	// range, by the field's key.
	metaRanges map[string]metaRange
	// The record kinds a tool moves, deletes and sets; nil: every kind.
	moves, deletes, sets kindSet
	// adds are the record kinds the Add palette lists, in order: the one list
	// of addable kinds. addsBeyond are the kinds a clone or a script route adds
	// besides; nil: every kind.
	adds       []ui.RecordKind
	addsBeyond kindSet
	// refusal is the word of the refusal a tool outside the row gives.
	refusal string
	// fieldKinds are the kinds that list and set fields; nil: every kind.
	fieldKinds kindSet
	// stockOwner is the kind of the record that owns a stock on this format's
	// map, and stockWord the refusal for any other kind selected.
	stockOwner    ui.RecordKind
	stockKind     ui.RecordKind
	stockChecks   []stockCheck
	stockWord     string
	stockMadeWord string // the message after the stock is made
	unitNoRowWord string
	// unitNoRowKeys are the unit record's keys the no-row line names: the first
	// that is not 0, else the last.
	unitNoRowKeys []unitKeyField
	// unitBookNote is the words under the unit window's spell book where the
	// format's record differs from the first game's; "": the first game's.
	unitBookNote    string
	structureLabels []structureLabel
	// newSteps are the keys of a new record the palettes offer; nil: all.
	newSteps map[string]bool
	// text is the byte table of the record texts.
	text textTable
	// groups says what a unit's group number is unique within: the map, or
	// its owner. The group list, the new group number and each group warning
	// are scoped by it.
	groups groupScope
	// unitSwitches are the unit window's named bits by field key, each with
	// the words of its two choices and its note; nil: none.
	unitSwitches map[string]switchWords
	// sheetWords are the words of the unit window's definition part for a
	// format whose difficulty block is not the first game's; zero: the first
	// game's.
	sheetWords sheetWords
	// sceneryLabel and sceneryDetail word a type-3 byte that names no class
	// with a name, and the line under every type-3 record; "" words the byte
	// as an object class number.
	sceneryLabel, sceneryDetail string
	// trapWord words a trap's view from its spell, power and source;
	// "" words it from the kinds its mode names.
	trapWord string
	// bookWord words a unit spell record's view from its unit and spell; ""
	// adds the power.
	bookWord string
	// powerHeldAt is the power a trap or casting structure casts at when its
	// record states a higher one without the mark; 0: at any power it states.
	powerHeldAt uint16
	// scriptRefusal, undecoded and unstated are the words of the narrower
	// script write: an edit writes a node's label and texts, the operation
	// and parameter words of a decoded node, or moves a trigger; unstated
	// refuses an operation whose slots no claim states. "" scriptRefusal: a
	// script node or trigger takes every field edit.
	scriptRefusal, undecoded, unstated string
	reportRules                        map[string]bool
	// outcomes are the rules whose outcome in the game differs from the first
	// game's, by rule id.
	outcomes map[string]ruleOutcome
	// testMission is the kind of mission row the test mod plays the map under;
	// a guest mission is refused by a campaign that has no guest missions.
	testMission string
	// testNoteWord is the word added to the line a test play answers about
	// the party the game holds; "": none.
	testNoteWord string
	// overrides are the rows of a unit's override section; nil: no section.
	overrides *overrideSet
	// seams are the optional host seams the editor may use; nil: all.
	seams            []reflect.Type
	placementSources map[ui.RecordKind][]placementSource
	unitDefaults     []string
	// centre is the fraction of its cell a placed record sits at; 0: the
	// fraction the caller gives.
	centre uint32
	// admissions are the format's cell admission rows.
	admissions map[admissionKey]cellAdmission
	// bag is how the unit window lists and writes the unit's sack; nil: no bag.
	bag             *bagCodec
	unitParts       []unitFieldPart
	identityKeys    map[string]bool
	spellSetMembers []ui.RecordKind
	castOwners      []mapedit.Kind
	stockChoices    []wordChoice
	// messages is where the map's pages and messages are kept. scopesOff are
	// the workspace scopes the row leaves off; nil: none.
	messages  messageStore
	scopesOff []string
	marks     mapload.MarkTable
	// passNoteWord is the word given when the passability view is switched on,
	// and passClosedWord the hover's word for a cell with arms; "": the plain ones.
	passNoteWord, passClosedWord string
	// passBrush are the passability brush's rows; nil: block and unblock.
	passBrush []ui.PassBrushRow
	// heightZero is the stored height the height numbers show as 0.
	heightZero int
	// heroRoles orders the party speakers before other names.
	heroRoles []heroRole
	// panelOff are the Map panel's lines the format has no field for.
	// panelReads is the word of the line that says what the game reads the
	// name and description for; "": none. panelNotes word what a claim leaves
	// Unknown beside a line.
	panelOff   map[panelLine]bool
	panelReads string
	panelNotes map[panelLine]string
	// A relation word names an ally when word&allyKeep == allyIs.
	allyKeep, allyIs uint16
	// panelWords are the words of the panel's lines for a map with no win and
	// no lose rule, "victory.none" and "defeat.none"; absent: the first
	// game's.
	panelWords       map[string]string
	descriptionField int
	winOpcodes       []uint32
	// loseReasonMin is the lowest first parameter with which an action 5
	// loses the map; 0: any.
	loseReasonMin int32
	// loseSlot is the roster slot a lose arm's unit must belong to; 0: any
	// unit. addTexts are the row's words for the rows that add an arm.
	loseSlot int
	addTexts map[addOp]string
}

// textTable is the byte table of a map's record texts under an install's
// text selector.
type textTable interface {
	codec(selector int) alm.TextCodec
}

// groupScope is what a unit's group number is unique within.
type groupScope int

const (
	// groupsOfMap: a script names a group by its number alone, so one number
	// belongs to one owner's units.
	groupsOfMap groupScope = iota
	// groupsOfOwner: a group is the pair of owner and number, so one number
	// of two owners is two groups.
	groupsOfOwner
)

// switchWords are the words of a named bit: its two choices and its note.
type switchWords struct{ off, on, note string }

// sheetWords are the heading and the scaling line of the definition part of a
// unit window.
type sheetWords struct{ head, scaling string }

// wordChoice is one extra choice row on an item dropdown: its value and word
// book key.
type wordChoice struct {
	value int64
	word  string
}

// bagCodec names the unit's item keys, the highest worn word shown in the
// bag, and the stock fields for recipe links and worn marks. A bag that
// shows worn items lets the mark be set.
type bagCodec struct {
	prefix        string
	maxWorn       uint16
	recipeFields  []string
	wornFields    []string
	stockRefusals map[stockPlacement]string
}

// secondPanelWords is the word of the Map panel line a second-game map adds.
var secondPanelWords = struct{ reads, victoryNone, defeatNone, defeatSome string }{
	reads: "editor.panel.secondreads", victoryNone: "editor.panel.second.victory.none",
	defeatNone: "editor.panel.second.defeat.none", defeatSome: "editor.panel.second.defeat.some"}

type roleSource uint8

const (
	roleCatalog roleSource = iota // offer only with a speaker record
	roleParty
	roleCompanion // use the installed NPC name
)

type heroRole struct {
	ID     int64
	Word   string
	Source roleSource
}

// secondNoteWords are the words stating what a claim leaves Unknown beside a
// line of the second game's Map panel.
var secondNoteWords = map[panelLine]string{panelMode: "editor.panel.second.modenote", panelStart: "editor.panel.second.startnote",
	panelSides: "editor.panel.second.sidesnote"}

var secondHeroRoles = []heroRole{
	{ID: 21, Word: "editor.message.role.21", Source: roleParty},
	{ID: 22, Source: roleCompanion},
	{ID: 23, Source: roleCompanion},
}

var firstHeroRoles = []heroRole{
	{ID: 21, Word: "editor.message.role.21"},
	{ID: 22, Word: "editor.message.role.22"},
	{ID: 23, Word: "editor.message.role.23"},
	{ID: 24, Word: "editor.message.role.24"},
}

// paletteKinds are the kinds of the Add palette, in its order.
var paletteKinds = []ui.RecordKind{ui.KindEnchantment, ui.KindUnit, ui.KindStructure, ui.KindSack, ui.KindPlayer,
	ui.KindTrigger, ui.KindMessage, ui.KindAction, ui.KindCondition}

// editRows is the one table of rows, keyed by the map's format.
var editRows = map[alm.Format]*editRow{
	alm.FirstFormat: {
		metaRanges:       firstMetaRanges,
		placementSources: map[ui.RecordKind][]placementSource{ui.KindUnit: {definitionUnit}, ui.KindStructure: {rosterStructure}},
		unitDefaults:     []string{"identity"},
		adds:             paletteKinds,
		stockOwner:       ui.KindUnit, stockKind: ui.KindStock, stockWord: "editor.stock.selectunit", stockMadeWord: "editor.stock.created",
		stockChecks: []stockCheck{{firstID: 1, leastOwners: 1, mostOwners: 1, mostPrior: math.MaxInt,
			note: "editor.check.stock.owner"}},
		unitNoRowWord:    "editor.unit.nodef",
		unitNoRowKeys:    []unitKeyField{unitKeyDef, unitKeyClass},
		descriptionField: shortDescription,
		testMission:      mod.MissionGuest,
		powerHeldAt:      alm.WholePowerFrom,
		loseSlot:         partySlot,
		bag:              &bagCodec{prefix: "carry", maxWorn: 0, recipeFields: []string{bagRecipe}, wornFields: []string{"use"}, stockRefusals: humanStockRefusals},
		unitParts:        []unitFieldPart{unitDefinition, unitRecordFields, unitName, unitSpeakerKeys, unitEquipment, unitBag, unitDrops},
		identityKeys:     unitKeyFields,
		overrides:        firstOverrides,
		spellSetMembers:  []ui.RecordKind{ui.KindEnchantment},
		castOwners:       []mapedit.Kind{mapedit.KindUnit, mapedit.KindStructure},
		stockChoices:     []wordChoice{{value: stockDuplicate, word: "editor.inventory.duplicate"}},
		marks:            mapload.FirstMarks, heroRoles: firstHeroRoles, heightZero: ui.HeightLabelZero,
		allyKeep: math.MaxUint16, allyIs: alliedRelation,
		admissions: cellAdmissions,
		text:       fieldTable{},
		// A message is a page file of its own; the lost notice takes 255.
		messages: messageStore{message: messagePageForm, label: "%d", least: 1, reserved: []uint32{uint32(ReservedMessageNumber)},
			fresh: newMessagePage, markup: true, firstPage: titlePage, name: missionPageNamed,
			task: briefingPage, objective: objectiveKeyForm + ".txt"},
	},
	alm.SecondFormat: {
		// The placed records, a type-9 record and a type-3 byte.
		moves: kindSet{ui.KindUnit: true, ui.KindStructure: true, ui.KindSack: true, ui.KindScenery: true, ui.KindEnchantment: true},
		// A new node holds zero in the words no compiler read names
		// (R2-ENGINE-1728); a new trigger is the first game's 184 bytes. A
		// type-9 record is the cell move its field table admits.
		adds:       paletteKinds,
		addsBeyond: kindSet{},
		reportRules: map[string]bool{
			"terrain-planes": true, ruleTextsFolder: true, ruleMapDecode: true, "mission-build": true,
			"record-outside": true, "script-reference": true, "script-cell": true, "owner-slot": true, "item-code": true,
			"structure-kind": true, "global-undeclared": true, "player-count": true, "document-copy": true, "doll-value": true, "wear-item": true, "unit-face": true, "unit-terrain": true, "unit-owner": true,
			"left-out": true, "structure-overlap": true, "structure-border": true, ui.RuleVictory: true, "stock-link": true, "build-action-slot": true,
			ruleExtendedName: true, "sack-unreadable": true, "sack-duplicate": true, ui.RuleDropCell: true, "mod-message-text": true, ruleDialogueFile: true,
			"outside-campaign": true, "registry-enemy": true, ui.RulePlayerSight: true, ui.RuleVariableCell: true,
		},
		placementSources: map[ui.RecordKind][]placementSource{ui.KindUnit: {matchingRecord, definitionUnit}, ui.KindStructure: {matchingRecord, rosterStructure}},
		// The game skips a unit of an unresolved owner with a log line, keeps
		// a structure of one, moves a unit in the band to the nearest inner
		// cell and tests it there, and reads a structure in the band; its
		// stock is the type-11b entry of a Shop (R2-ENGINE-1325, R2-ENGINE-1288,
		// R2-ENGINE-2092 to R2-ENGINE-2096, R2-ENGINE-2110).
		outcomes: map[string]ruleOutcome{
			"owner-slot":       {Warn: true, note: "editor.check.note.ownerslot"},
			"unit-owner":       {note: "editor.check.note.unitowner"},
			"structure-border": {note: "editor.check.note.structureborder"},
			// The win counter only action 4 raises is what sends victory;
			// a defeat stays possible (R2-ENGINE-2133, Medium).
			"victory": {note: "editor.check.note.victory"},
			// The load refuses neither a missing script object nor a
			// structure over a held cell (R2-ENGINE-2287, R2-ENGINE-044).
			"script-reference":  {Warn: true, note: "editor.check.note.scriptref"},
			"structure-overlap": {note: "editor.check.note.structureoverlap"},
			// Two sacks on one cell load as one (R2-ENGINE-2655); the party
			// starts from the compiled drop list (R2-ENGINE-2650).
			"sack-duplicate": {note: "editor.check.note.sackduplicate"},
			"drop-cell":      {note: "editor.check.note.dropcell"},
			// R2-ENGINE-3532; a second event waits (R2-ENGINE-3531).
			"mod-message-text": {note: "editor.check.note.modmessagetext"},
			"message-overlap":  {off: "editor.check.off.messageoverlap"},
		},
		scriptRefusal: "editor.map.secondscript",
		centre:        0x80,
		// The second game's npc.reg holds no npc record (R2-ENGINE-247):
		// the party window offers the hero alone.
		testNoteWord: "editor.testplay.nocompanions",
		// Only health and maximum health of the record replace the
		// definition's values (R2-ENGINE-2153).
		overrides: secondOverrides,
		// A node and a trigger go as the first game's; type-7 rows keep +0x28.
		deletes: kindSet{ui.KindUnit: true, ui.KindStructure: true, ui.KindSack: true, ui.KindAction: true, ui.KindCondition: true, ui.KindTrigger: true, ui.KindEnchantment: true, ui.KindShopStock: true, ui.KindInnOffer: true, ui.KindScenery: true, ui.KindPlayer: true},
		sets:    kindSet{ui.KindAction: true, ui.KindCondition: true, ui.KindTrigger: true, ui.KindEnchantment: true},
		// A trigger's 184 bytes are the first game's fields (R2-ENGINE-1316).
		fieldKinds: kindSet{ui.KindUnit: true, ui.KindStructure: true, ui.KindSack: true, ui.KindStock: true, ui.KindShopStock: true, ui.KindInnOffer: true, ui.KindPlayer: true, ui.KindTrigger: true, ui.KindEnchantment: true},
		stockOwner: ui.KindStructure, stockKind: ui.KindShopStock, stockWord: "editor.stock.selectshop", stockMadeWord: "editor.stock.createdshop",
		stockChecks: []stockCheck{
			{leastOwners: 1, mostOwners: math.MaxInt, mostPrior: math.MaxInt, note: "editor.check.stock.unowned"},
			{mostOwners: math.MaxInt, mostPrior: 0, note: "editor.check.stock.repeat"},
		},
		unitNoRowWord:   "editor.unit.norow",
		unitNoRowKeys:   []unitKeyField{unitKeyServer},
		structureLabels: []structureLabel{{named: "editor.structure.row", missing: "editor.structure.norow"}},
		// Every item of the unit's sack is in the bag, a worn one marked
		// (R2-ENGINE-1803), with the recipe it links (R2-ENGINE-6127).
		bag:          &bagCodec{prefix: "carry", maxWorn: math.MaxUint16, recipeFields: []string{bagRecipe}, wornFields: []string{"use"}},
		stockChoices: []wordChoice{{value: stockDuplicate, word: "editor.inventory.duplicate"}},
		unitParts:    []unitFieldPart{unitRecordFields, unitName, unitBag},
		refusal:      "editor.map.secondtool", undecoded: "editor.map.secondundecoded",
		unstated: "editor.map.secondunstated",
		// Placement leaves facing random. A player has no control
		// word a claim reads; a type-9 record takes the steps its field table
		// names.
		newSteps: map[string]bool{"name": true, "colour": true, "once": true, "identity": true, "owner": true, "group": true, "kind": true, "placement": true, "item": true, "template": true, "spell": true, "link": true, "power": true, "range": true},
		// The builder joins a unit to the group of its own owner that holds
		// its number (R2-ENGINE-2280).
		groups: groupsOfOwner,
		// The client draws these texts' bytes with its font (R2-ENGINE-3535).
		text: fontTextCodec{},
		// The bits a claim names an effect for (R2-ENGINE-2282, R2-ENGINE-513,
		// R2-ENGINE-537, R2-ENGINE-535); every other bit stays in the raw word.
		unitSwitches: map[string]switchWords{
			"person": {off: "editor.second.unit.person.off", on: "editor.second.unit.person.on", note: "editor.second.unit.person.note"},
			"offer1": {off: "editor.second.unit.offer.off", on: "editor.second.unit.offer.on", note: "editor.second.unit.offer1.note"},
			"offer2": {off: "editor.second.unit.offer.off", on: "editor.second.unit.offer.on", note: "editor.second.unit.offer2.note"},
			"offer4": {off: "editor.second.unit.offer.off", on: "editor.second.unit.offer.on", note: "editor.second.unit.offer4.note"},
			"nodrop": {off: "editor.second.unit.nodrop.off", on: "editor.second.unit.nodrop.on", note: "editor.second.unit.nodrop.note"},
		},
		sheetWords: sheetWords{head: "editor.second.unit.sheet", scaling: "editor.second.unit.scaling"},
		// Any nonzero type-3 byte blocks a walker inside the band
		// (R2-ENGINE-1667, R2-ENGINE-2291) until a bridge lies over it
		// (R2-ENGINE-7102); its value names the object picture (R2-ENGINE-5587).
		sceneryLabel: "editor.second.scenery", sceneryDetail: "editor.second.scenery.detail",
		// The mode-below-4 arm reads no mode bit, and a trap casts at the
		// entering unit alone (R2-ENGINE-1698, R2-ENGINE-1008).
		trapWord:    "editor.cast.secondtrap",
		bookWord:    "editor.cast.secondbook",
		testMission: mod.MissionReplace,
		seams: []reflect.Type{
			reflect.TypeFor[ui.InspectionListSource](),
			reflect.TypeFor[ui.InspectionChecker](), reflect.TypeFor[ui.InspectionTestPlay](),
			reflect.TypeFor[ui.InspectionTestPlayParty](), reflect.TypeFor[ui.InspectionTestPlayDeclared](), reflect.TypeFor[ui.InspectionTestPlayGate](),
			reflect.TypeFor[ui.InspectionSaveFolder](), reflect.TypeFor[ui.InspectionInPlace](), reflect.TypeFor[ui.InspectionHome](), reflect.TypeFor[ui.InspectionMapToMod](), reflect.TypeFor[ui.InspectionLeftParts](),
			reflect.TypeFor[ui.InspectionNewRecords](), reflect.TypeFor[ui.InspectionBrush](),
			reflect.TypeFor[ui.InspectionBrushFill](), reflect.TypeFor[ui.InspectionBrushIcons](), reflect.TypeFor[ui.InspectionDropZones](),
			reflect.TypeFor[ui.InspectionFieldSet](), reflect.TypeFor[ui.InspectionTextFields](),
			reflect.TypeFor[ui.InspectionSelection](), reflect.TypeFor[ui.InspectionGroups](),
			reflect.TypeFor[ui.InspectionItemLook](), reflect.TypeFor[ui.InspectionStock](),
			reflect.TypeFor[ui.InspectionUnitSettings](),
			reflect.TypeFor[ui.InspectionTriggerCopy](), reflect.TypeFor[ui.InspectionTriggerWizard](), reflect.TypeFor[ui.InspectionTriggerTrial](),
			reflect.TypeFor[ui.InspectionTriggerPlaces](), reflect.TypeFor[ui.InspectionPickedTargets](), reflect.TypeFor[ui.InspectionImportNote](),
			reflect.TypeFor[ui.InspectionScriptForm](), reflect.TypeFor[ui.InspectionScript](),
			reflect.TypeFor[ui.InspectionAreaAuthor](), reflect.TypeFor[ui.InspectionAreaCopy](), reflect.TypeFor[ui.InspectionMapPanel](),
			reflect.TypeFor[ui.InspectionWholeMap](), reflect.TypeFor[ui.InspectionWorkspace](),
			reflect.TypeFor[ui.InspectionMessages](), reflect.TypeFor[ui.InspectionMessageFit](),
			reflect.TypeFor[ui.InspectionMessageSender](),
			reflect.TypeFor[ui.InspectionMessageMaker](), reflect.TypeFor[ui.InspectionDialogues](),
			reflect.TypeFor[ui.InspectionSpeakerRecords](), reflect.TypeFor[ui.InspectionUnitSpeakers](),
			reflect.TypeFor[ui.InspectionObjectSet](), reflect.TypeFor[ui.InspectionCellCheck](),
			reflect.TypeFor[ui.InspectionClockCopy](), reflect.TypeFor[ui.InspectionRecovery](),
			reflect.TypeFor[ui.InspectionPlacementPreview](), reflect.TypeFor[ui.InspectionSaveNote](), reflect.TypeFor[ui.InspectionSaveWarnings](),
			reflect.TypeFor[ui.InspectionMapSet](), reflect.TypeFor[ui.InspectionModSave](), reflect.TypeFor[ui.InspectionModSaveWithout](),
			reflect.TypeFor[ui.InspectionModMaps](), reflect.TypeFor[ui.InspectionModMapActions](),
			reflect.TypeFor[ui.InspectionModList](), reflect.TypeFor[ui.InspectionModContents](), reflect.TypeFor[ui.InspectionRecent](),
			reflect.TypeFor[ui.ModWindowHost](), reflect.TypeFor[ui.ModStatusProvider](), reflect.TypeFor[ui.ModCampaignGraph](),
			reflect.TypeFor[ui.InspectionVariableLabels](),
			// The Mod window's missions, texts, pages, handouts, import and diff.
			reflect.TypeFor[ui.ModMissionPlacer](), reflect.TypeFor[ui.ModTexts](), reflect.TypeFor[ui.ModPageRows](),
			reflect.TypeFor[ui.ModHandoutWriter](), reflect.TypeFor[ui.ModFolders](), reflect.TypeFor[ui.ModGlobalRenumber](), reflect.TypeFor[ui.ModScripts](),
			// A text field takes its file width: player name 32, node name and
			// texts 64, map name 64 with its zero (R2-ENGINE-2288). The trigger
			// name keeps 64 of the 128-byte prefix and every field
			// the first game's code page.
			reflect.TypeFor[ui.InspectionInputRules](),
			// The pages ride in the texts record of an extended map, which
			// the loaders pass over as every type above 12 (R2-ENGINE-2290,
			// DIV-5751).
			reflect.TypeFor[ui.InspectionTextsInside](),
			reflect.TypeFor[ui.InspectionStore](), reflect.TypeFor[ui.InspectionClipTriggers](), reflect.TypeFor[ui.InspectionEditGroup](),
			reflect.TypeFor[ui.InspectionRegions](),
		},
		// A campaign mission's events read its own file, any other map's
		// quest.txt (R2-ENGINE-049, R2-ENGINE-047); event IDs 250, 253, 254
		// and 255 open no event section (R2-ENGINE-050).
		messages: messageStore{
			files:   missionTextFiles{{min: 1, source: missionTextSource}, {min: math.MinInt, source: questTextSource}},
			message: "event%d", label: "event%d", reserved: []uint32{250, 253, 254, 255}, name: sectionKeyNamed,
			task: briefingKey, objective: objectiveKeyForm, taskFile: missionTextSource,
		},
		admissions: secondAdmissions,
		// A mode-8 record gives the unit its key names one spell and nothing
		// else, and the unit record holds no mana word (R2-ENGINE-5589).
		unitBookNote: "editor.second.unit.book.note",
		// The arms are the ring (R2-ENGINE-1341) and the cells the terrain
		// build marks (R2-ENGINE-1340); the value they leave closes move
		// kinds by the route test (R2-ENGINE-1805, Medium). The brush sets the
		// values its file bytes reach: 1 and 0; every type-3 value of the
		// object registry draws an object (R2-ENGINE-5587).
		marks: mapload.SecondMarks, passNoteWord: "editor.view.secondpass", passClosedWord: "editor.pass.marked",
		passBrush:  []ui.PassBrushRow{{Value: 1, Word: "editor.brush.secondclose"}, {Value: 0, Word: "editor.brush.secondopen"}},
		heightZero: 0, heroRoles: secondHeroRoles,
		// The name and description are the type-0 fields of 64 and 512 bytes
		// (R2-ENGINE-2111). Mode: R2-ENGINE-2651; start: R2-ENGINE-2650;
		// sides join on bit 2, bit 0x10 is vision (R2-ENGINE-2652). Action 5
		// loses with a reason above 0 (R2-ENGINE-1729, R2-ENGINE-983).
		allyKeep: secondAllyBit, allyIs: secondAllyBit,
		panelReads: secondPanelWords.reads,
		panelNotes: secondNoteWords,
		panelWords: map[string]string{"victory.none": secondPanelWords.victoryNone, "defeat.none": secondPanelWords.defeatNone,
			"defeat.some": secondPanelWords.defeatSome},
		descriptionField: blockDescription, winOpcodes: []uint32{scriptOpWin}, loseReasonMin: 1,
		// Check 1 counts the living and unconscious members (R2-ENGINE-2285).
		// Check 21 reads word +0x42 (R2-ENGINE-2656).
		addTexts: map[addOp]string{addLoseUnit: "add: the death of a unit loses",
			addWinGroup:     "add: a group with no living or unconscious member wins",
			addWinStructure: "add: a structure whose word +0x42 falls to 0 or below wins (Medium: the word is its health)"},
	},
}

// secondAllyBit is the relation bit of an alliance (R2-ENGINE-2652).
const secondAllyBit = 2

// panelLine is a line of the Map panel a format's row can switch off: the
// mode, the start line, the prompt the name and description open, and the side
// count.
type panelLine int

const (
	panelMode panelLine = iota
	panelStart
	panelMetadata
	panelSides
)

// unitKeyField names a key of a unit record.
type unitKeyField int

const (
	unitKeyDef unitKeyField = iota
	unitKeyClass
	unitKeyServer
)

// unitNoRowID is the key the row's keys name for u: the first that is not 0,
// else the last.
func (r *editRow) unitNoRowID(u alm.Unit) int64 {
	var id int64
	for _, k := range r.unitNoRowKeys {
		switch k {
		case unitKeyDef:
			id = int64(u.DefID)
		case unitKeyClass:
			id = int64(u.ClassID)
		case unitKeyServer:
			id = int64(u.ServerID)
		}
		if id != 0 {
			break
		}
	}
	return id
}

func editFormat(m *mapedit.Editor, x *MapInspector) alm.Format {
	format := alm.FirstFormat
	if m != nil {
		format = m.Format()
	} else if x != nil {
		format = alm.FormatNamed(x.installGame().Edition().MapFormat)
	}
	if _, ok := editRows[format]; !ok {
		return alm.FirstFormat
	}
	return format
}

// rowFor is the row of m's format.
func rowFor(m *mapedit.Editor) *editRow { return editRows[editFormat(m, nil)] }

// row is the row of the open map's format; with no map open, of the install's
// game.
func (s *mapInspectionEdits) row() *editRow {
	return editRows[editFormat(s.model, s.inspector)]
}

// narrowScripts: a script node or trigger takes the narrower write, which
// scriptRefusal words.
func (r *editRow) narrowScripts() bool { return r.scriptRefusal != "" }

// pageFiles: the map's pages are files beside it, not sections of an install
// text file.
func (r *editRow) pageFiles() bool { return len(r.messages.files) == 0 }

// offersAdd reports whether a clone, an add or a check of a new record of
// kind is in the row.
func (r *editRow) offersAdd(kind ui.RecordKind) bool {
	return r.addsBeyond == nil || r.addsBeyond.has(kind) || slices.Contains(r.adds, kind)
}

// selects reports whether a selection, a group edit or a copy takes a record
// of kind on this format: the kinds the row moves, and the first game's
// placed kinds where the row names none.
func (r *editRow) selects(kind ui.RecordKind) bool {
	if r.moves == nil {
		return kind.Placed()
	}
	if _, ok := editKinds[kind]; !ok {
		return false
	}
	return r.moves.has(kind)
}

// offersScope reports whether the row's workspace offers scope.
func (r *editRow) offersScope(scope string) bool {
	return !slices.Contains(r.scopesOff, scope)
}

// hasStockChoice reports whether the row's item dropdown offers value.
func (r *editRow) hasStockChoice(value int64) bool {
	return slices.ContainsFunc(r.stockChoices, func(c wordChoice) bool { return c.value == value })
}

// refuse is the error of a tool the row leaves off.
func (s *mapInspectionEdits) refuse() error {
	return errors.New(s.inspector.word(s.row().refusal))
}

// Offers reports whether the editor may use the optional seam on this map;
// the editor reads it through ui.Seam.
func (s *mapInspectionEdits) Offers(seam reflect.Type) bool {
	seams := s.row().seams
	return seams == nil || slices.Contains(seams, seam)
}

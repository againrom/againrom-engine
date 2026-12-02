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
	stockOwner ui.RecordKind
	// stockKind is the kind of the stock record, and stockLinkAt the offset
	// in the owner record of its 1-based link to the stock; 0: the stock
	// names its owner by id only.
	stockKind     ui.RecordKind
	stockLinkAt   int
	stockWord     string
	stockMadeWord string // the message after the stock is made
	unitNoRowWord string
	// unitNoRowKeys are the unit record's keys the no-row line names: the first
	// that is not 0, else the last.
	unitNoRowKeys []unitKeyField
	// unitBookWord is the word the unit window states for the unit's spell
	// book and maximum mana and the refusal of a book edit; "" offers both.
	unitBookWord  string
	structureName func(*MapInspector, alm.Object) string
	// newSteps are the keys of a new record the palettes offer; nil: all.
	newSteps map[string]bool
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
	// sceneryLabel and sceneryDetail word a cell's type-3 byte record; ""
	// names the byte as an object class.
	sceneryLabel, sceneryDetail string
	// trapWord words a trap's view from its spell, power, source and target;
	// "" words it from the kinds its mode names.
	trapWord string
	// manyValues: one new record takes several values; off, a sack still
	// takes its items and a type-9 record its template and spell.
	manyValues bool
	// scriptRefusal, undecoded and unstated are the words of the narrower
	// script write: an edit writes a node's label and texts, the operation
	// and parameter words of a decoded node, or moves a trigger; unstated
	// refuses an operation whose slots no claim states. "" scriptRefusal: a
	// script node or trigger takes every field edit.
	scriptRefusal, undecoded, unstated string
	// kindSource is the install table whose rows name the structure kinds a
	// structure takes.
	kindSource kindSource
	// rulesHeld says which rules of the map report run, by the rule's Second
	// flag; nil: every rule.
	rulesHeld map[bool]bool
	// outcomes are the rules whose outcome in the game differs from the first
	// game's, by rule id.
	outcomes map[string]ruleOutcome
	// testMission is the kind of mission row the test mod plays the map under;
	// a guest mission is refused by a campaign that has no guest missions.
	testMission string
	// testNoteWord is the word added to the line a test play answers when the
	// map declares no party and the party window stays off; "": none.
	testNoteWord string
	// overrides are the rows of a unit's override section; nil: no section.
	overrides *overrideSet
	// seams are the optional host seams the editor may use; nil: all.
	seams []reflect.Type
	// placeCopies are the kinds a new record is made by copying a record the
	// map holds; for the others it is built from the roster and the kind tables.
	placeCopies []ui.RecordKind
	// centre is the fraction of its cell a placed record sits at; 0: the
	// fraction the caller gives.
	centre uint32
	// admissions are the format's cell admission rows; nil: the shared ones.
	admissions map[admissionKey]cellAdmission
	// The inspection of the first game's authoring model.
	unitWindow bool
	// bag is how the unit window lists and writes the unit's sack; nil: no bag.
	bag *bagRow
	// templated are the kinds whose lines show the overrides of their
	// definition; setKinds are the kinds whose cell spells group into sets and
	// go with their object.
	templated, setKinds []ui.RecordKind
	playerRecords       bool // the Players window lists the player's fields, not a raw record
	structureOwner      bool // a structure record has an owner field
	storedKeys          bool // each record has a key the model keeps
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
	// heroRoles are the speakers whose person depends on the hero the player
	// chose first; the speaker list labels each by role.
	heroRoles []heroRole
	// panelOff are the Map panel's lines the format has no field for: "mode",
	// "start" and "metadata", the prompt the name and description open.
	// panelReads is the word of the line that says what the game reads the
	// name and description for; "": no such line.
	panelOff   map[string]bool
	panelReads string
	// panelWords are the words of the panel's lines for a map with no win and
	// no lose rule, "victory.none" and "defeat.none"; absent: the first
	// game's.
	panelWords map[string]string
	// description reads the description the panel shows; nil: the first 64
	// bytes of the type-0 description.
	description func(*alm.Map) string
	// winCount counts the nodes that win the map, whoever runs them; nil: a
	// map is won only when a trigger names an action 4.
	winCount func(alm.Script) int
	// loseReasonMin is the lowest first parameter with which an action 5
	// loses the map; 0: any.
	loseReasonMin int32
	// loseSlot is the roster slot a lose arm's unit must belong to; 0: any
	// unit. addTexts are the row's words for the rows that add an arm.
	loseSlot int
	addTexts map[addOp]string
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

// bagRow is what a format's sack gives the unit window's bag. recipes: an item
// of the sack links a recipe the bag shows and edits, and the bag duplicates an
// item. worn: an item whose second word is set is worn gear the equipment rows
// list, not a carried item.
type bagRow struct{ recipes, worn bool }

// secondPanelWords is the word of the Map panel line a second-game map adds.
var secondPanelWords = struct{ reads, victoryNone, defeatNone, defeatSome string }{
	reads: "editor.panel.secondreads", victoryNone: "editor.panel.second.victory.none",
	defeatNone: "editor.panel.second.defeat.none", defeatSome: "editor.panel.second.defeat.some"}

// heroRole is one speaker labelled by its role's word.
type heroRole struct {
	ID   int64
	Word string
}

// firstHeroRoles are speakers 21 to 24. The second game's row holds the same
// list (DIV-5474).
var firstHeroRoles = []heroRole{
	{ID: 21, Word: "editor.message.role.21"},
	{ID: 22, Word: "editor.message.role.22"},
	{ID: 23, Word: "editor.message.role.23"},
	{ID: 24, Word: "editor.message.role.24"},
}

// editRows is the one table of rows, keyed by the map's format.
var editRows = map[alm.Format]*editRow{
	alm.FirstFormat: {
		manyValues: true,
		adds: []ui.RecordKind{ui.KindEnchantment, ui.KindUnit, ui.KindStructure, ui.KindSack, ui.KindPlayer,
			ui.KindTrigger, ui.KindMessage, ui.KindAction, ui.KindCondition},
		stockOwner: ui.KindUnit, stockKind: ui.KindStock, stockLinkAt: 0x18, stockWord: "editor.stock.selectunit", stockMadeWord: "editor.stock.created",
		unitNoRowWord: "editor.unit.nodef",
		unitNoRowKeys: []unitKeyField{unitKeyDef, unitKeyClass},
		kindSource:    kindsOfClasses,
		testMission:   mod.MissionGuest,
		loseSlot:      partySlot,
		unitWindow:    true, bag: &bagRow{recipes: true, worn: true}, templated: []ui.RecordKind{ui.KindUnit}, overrides: firstOverrides, setKinds: []ui.RecordKind{ui.KindEnchantment}, playerRecords: true, structureOwner: true, storedKeys: true,
		marks: mapload.FirstMarks, heroRoles: firstHeroRoles, heightZero: ui.HeightLabelZero,
		// A message is a page file of its own; the lost notice takes 255.
		messages: messageStore{message: messagePageForm, label: "%d", least: 1, reserved: []uint32{uint32(ReservedMessageNumber)},
			fresh: newMessagePage, markup: true, firstPage: "title.txt", name: missionPageNamed},
	},
	alm.SecondFormat: {
		moves: placedKinds,
		// A new node holds zero in the words no compiler read names
		// (R2-ENGINE-1728); a new trigger is the first game's 184 bytes. A
		// type-9 record is the cell move its field table admits.
		// The palette lists the units, structures and sacks of the catalog and
		// the type-9 cell records the format's field table admits; a trigger
		// and its nodes are added through the script routes.
		adds:        []ui.RecordKind{ui.KindEnchantment, ui.KindUnit, ui.KindStructure, ui.KindSack, ui.KindPlayer, ui.KindMessage},
		addsBeyond:  kindSet{ui.KindTrigger: true, ui.KindAction: true, ui.KindCondition: true},
		rulesHeld:   map[bool]bool{true: true},
		placeCopies: []ui.RecordKind{ui.KindUnit, ui.KindStructure},
		// The game skips a unit of an unresolved owner with a log line, keeps
		// a structure of one, moves a unit in the band to the nearest inner
		// cell and tests it there, and reads a structure in the band; its
		// stock is the type-11b entry of a Shop (R2-ENGINE-1325, R2-ENGINE-1288,
		// R2-ENGINE-2092 to R2-ENGINE-2096, R2-ENGINE-2110).
		outcomes: map[string]ruleOutcome{
			"owner-slot": {Warn: true, Note: "; the game keeps the structure and logs a warning"},
			"unit-owner": {Note: "; the game logs that it cannot resolve the player of unit {unit}, skips the unit and still loads the map"},
			"unit-terrain": {Clamp: true, Note: "the unit stands at cell %d,%d in the border band; the game moves it to cell %d,%d, " +
				"which its movement class cannot enter, and skips the unit"},
			"structure-border": {Note: "; the game keeps a structure there, and the original editor's reader refuses it"},
			// The win counter only action 4 raises is what sends victory;
			// a defeat stays possible (R2-ENGINE-2133, Medium).
			"victory": {Note: "no victory is sent; the map holds no action 4 node, the one action that raises the win counter, and a defeat can still be sent"},
			// The load refuses neither a missing script object nor a
			// structure over a held cell (R2-ENGINE-2287, R2-ENGINE-044).
			"script-reference":  {Warn: true, Note: "; the game does not refuse the map, and a literal reference it cannot resolve can leave the node out of the compiled script (Medium)"},
			"structure-overlap": {Note: "; the game does not refuse the map. A bridge (kind 33) keeps the cells before the first held cell; the later cells an earlier structure held stay with it and the others are kept by neither. The result for other kinds is not read"},
		},
		scriptRefusal: "editor.map.secondscript",
		centre:        0x80,
		// A one-map start builds owners without a hero (R2-ENGINE-2157).
		testNoteWord: "editor.testplay.noparty",
		// Only health and maximum health of the record replace the
		// definition's values (R2-ENGINE-2153).
		overrides: secondOverrides,
		// A node goes as the first game's does; the type-7 rows keep +0x28.
		deletes: kindSet{ui.KindUnit: true, ui.KindStructure: true, ui.KindSack: true, ui.KindAction: true, ui.KindCondition: true, ui.KindEnchantment: true, ui.KindShopStock: true},
		sets:    kindSet{ui.KindAction: true, ui.KindCondition: true, ui.KindTrigger: true, ui.KindEnchantment: true},
		// A trigger's 184 bytes are the first game's fields (R2-ENGINE-1316).
		fieldKinds: kindSet{ui.KindUnit: true, ui.KindStructure: true, ui.KindSack: true, ui.KindStock: true, ui.KindShopStock: true, ui.KindPlayer: true, ui.KindTrigger: true, ui.KindEnchantment: true},
		stockOwner: ui.KindStructure, stockKind: ui.KindShopStock, stockWord: "editor.stock.selectshop", stockMadeWord: "editor.stock.createdshop",
		unitNoRowWord:  "editor.unit.norow",
		unitNoRowKeys:  []unitKeyField{unitKeyServer},
		structureName:  (*MapInspector).structureCatalogLine,
		playerRecords:  true,
		structureOwner: true,
		unitWindow:     true,
		// Every item of the unit's sack is in the bag; the sack's recipe link
		// has no claim for this game, so the bag shows none.
		bag: &bagRow{},
		// A new record's extra values are set as fields once its add call is
		// done; each record keeps a byte-offset key across edits.
		manyValues: true, storedKeys: true,
		refusal: "editor.map.secondtool", undecoded: "editor.map.secondundecoded",
		unstated: "editor.map.secondunstated",
		// A new player takes the roster's defaults; a type-9 record takes the
		// steps its field table names.
		newSteps: map[string]bool{"identity": true, "owner": true, "group": true, "kind": true, "item": true, "template": true, "spell": true, "link": true, "power": true, "range": true},
		// The builder joins a unit to the group of its own owner that holds
		// its number (R2-ENGINE-2280).
		groups: groupsOfOwner,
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
		// A type-3 byte blocks a walker inside the band; what a value shows
		// is unread (R2-ENGINE-1667).
		sceneryLabel: "editor.second.scenery", sceneryDetail: "editor.second.scenery.detail",
		// The mode-below-4 arm reads no mode bit; the spell picks the
		// entering unit or the target cell (R2-ENGINE-1698).
		trapWord:    "editor.cast.secondtrap",
		kindSource:  kindsOfBuildings,
		testMission: mod.MissionReplace,
		seams: []reflect.Type{
			reflect.TypeFor[ui.InspectionChecker](), reflect.TypeFor[ui.InspectionErrorSave](), reflect.TypeFor[ui.InspectionTestPlay](),
			reflect.TypeFor[ui.InspectionSaveFolder](), reflect.TypeFor[ui.InspectionInPlace](),
			reflect.TypeFor[ui.InspectionNewRecords](), reflect.TypeFor[ui.InspectionBrush](),
			reflect.TypeFor[ui.InspectionBrushFill](), reflect.TypeFor[ui.InspectionBrushIcons](),
			reflect.TypeFor[ui.InspectionFieldSet](), reflect.TypeFor[ui.InspectionTextFields](),
			reflect.TypeFor[ui.InspectionSelection](), reflect.TypeFor[ui.InspectionGroups](),
			reflect.TypeFor[ui.InspectionItemLook](), reflect.TypeFor[ui.InspectionStock](),
			reflect.TypeFor[ui.InspectionUnitSettings](),
			reflect.TypeFor[ui.InspectionTriggerCopy](), reflect.TypeFor[ui.InspectionTriggerWizard](),
			reflect.TypeFor[ui.InspectionScriptForm](), reflect.TypeFor[ui.InspectionScript](),
			reflect.TypeFor[ui.InspectionAreaAuthor](), reflect.TypeFor[ui.InspectionAreaCopy](), reflect.TypeFor[ui.InspectionMapPanel](),
			reflect.TypeFor[ui.InspectionWholeMap](), reflect.TypeFor[ui.InspectionWorkspace](),
			reflect.TypeFor[ui.InspectionMessages](), reflect.TypeFor[ui.InspectionMessageFit](),
			reflect.TypeFor[ui.InspectionMessageMaker](), reflect.TypeFor[ui.InspectionDialogues](),
			reflect.TypeFor[ui.InspectionSpeakerRecords](), reflect.TypeFor[ui.InspectionUnitSpeakers](),
			reflect.TypeFor[ui.InspectionObjectSet](), reflect.TypeFor[ui.InspectionCellCheck](),
			reflect.TypeFor[ui.InspectionPlacementPreview](), reflect.TypeFor[ui.InspectionSaveNote](),
			reflect.TypeFor[ui.InspectionMapSet](), reflect.TypeFor[ui.InspectionModSave](),
			reflect.TypeFor[ui.InspectionModMaps](), reflect.TypeFor[ui.InspectionModMapActions](),
			reflect.TypeFor[ui.ModWindowHost](), reflect.TypeFor[ui.ModStatusProvider](), reflect.TypeFor[ui.ModCampaignGraph](),
			reflect.TypeFor[ui.InspectionVariableLabels](),
		},
		// A campaign mission's events read its own file, any other map's
		// quest.txt (R2-ENGINE-049, R2-ENGINE-047); event IDs 250, 253, 254
		// and 255 open no event section (R2-ENGINE-050).
		messages: messageStore{
			file: func(mission int) textAddress {
				if mission > 0 {
					return missionTextSource.at(mission)
				}
				return questTextSource.at()
			},
			message: "event%d", label: "event%d", reserved: []uint32{250, 253, 254, 255}, name: sectionKeyNamed,
		},
		// The map's name and description are the panel's, not a prompt.
		scopesOff:  []string{"metadata"},
		admissions: secondAdmissions,
		// The unit record holds no mana word, and what the mode-8 record
		// gives a unit is unread (R2-ENGINE-1292, R2-SESSION-162).
		unitBookWord: "editor.map.secondbook",
		// The arms are the ring (R2-ENGINE-1341) and the cells the terrain
		// build marks (R2-ENGINE-1340); the value they leave closes move
		// kinds by the route test (R2-ENGINE-1805, Medium). The brush sets the
		// values its file bytes reach: 1 and 0; which type-3 value stores 5
		// with no object drawn is unread (R2-ENGINE-1667).
		marks: mapload.SecondMarks, passNoteWord: "editor.view.secondpass", passClosedWord: "editor.pass.marked",
		passBrush:  []ui.PassBrushRow{{Value: 1, Word: "editor.brush.secondclose"}, {Value: 0, Word: "editor.brush.secondopen"}},
		heightZero: 0, heroRoles: firstHeroRoles,
		// The name and description are the type-0 fields of 64 and 512 bytes
		// (R2-ENGINE-2111). The mode word and the drop location of the second
		// game's map have no claim, so those lines and the metadata prompt
		// stay off.
		// The side count rests on the first game's ally word, which no claim
		// states for this game; its diplomacy words stay Unknown. Action 5
		// loses with a reason above 0 for any unit (R2-ENGINE-1729,
		// R2-ENGINE-983).
		panelOff:   map[string]bool{"mode": true, "start": true, "metadata": true, "sides": true},
		panelReads: secondPanelWords.reads,
		panelWords: map[string]string{"victory.none": secondPanelWords.victoryNone, "defeat.none": secondPanelWords.defeatNone,
			"defeat.some": secondPanelWords.defeatSome},
		description: func(m *alm.Map) string { return m.DescriptionBlock }, winCount: winNodes, loseReasonMin: 1,
		addTexts: map[addOp]string{addLoseUnit: "add: the death of a unit loses"},
	},
}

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

// kindSource is the install table that names the structure kinds of a format.
type kindSource int

const (
	kindsOfClasses kindSource = iota
	kindsOfBuildings
)

// hasKindTable says the install holds the table the row's kinds are named by.
func (r *editRow) hasKindTable(x *MapInspector) bool {
	if r.kindSource == kindsOfBuildings {
		return x.table != nil
	}
	return x.structures != nil
}

// checkStructureKind refuses a structure kind the row's table does not name.
func (r *editRow) checkStructureKind(x *MapInspector, kind int64) error {
	if r.kindSource == kindsOfBuildings {
		if _, _, ok := mapload.BuildingName(x.table, uint32(kind)); !ok || kind > math.MaxUint8 {
			return wordErr("editor.err.structurekind", kind)
		}
		return nil
	}
	return x.checkStructureKind(kind)
}

// placesByCopy says a new record of kind k is made from a record the map holds.
func (r *editRow) placesByCopy(k ui.RecordKind) bool { return slices.Contains(r.placeCopies, k) }

// hasTemplate says a record of kind k shows the overrides of its definition.
func (r *editRow) hasTemplate(k ui.RecordKind) bool { return slices.Contains(r.templated, k) }

// groupsSpells says the cell spells of kind k group into sets.
func (r *editRow) groupsSpells(k ui.RecordKind) bool { return slices.Contains(r.setKinds, k) }

// holdsRule says the row's report runs rule.
func (r *editRow) holdsRule(rule mapRule) bool { return r.rulesHeld == nil || r.rulesHeld[rule.Second] }

// placedKinds are the records the second game's palettes place: units,
// structures and ground sacks.
var placedKinds = kindSet{ui.KindUnit: true, ui.KindStructure: true, ui.KindSack: true}

// rowFor is the row of m's format.
func rowFor(m *mapedit.Editor) *editRow {
	if m != nil {
		if r, ok := editRows[m.Format()]; ok {
			return r
		}
	}
	return editRows[alm.FirstFormat]
}

func (s *mapInspectionEdits) row() *editRow { return rowFor(s.model) }

// narrowScripts: a script node or trigger takes the narrower write, which
// scriptRefusal words.
func (r *editRow) narrowScripts() bool { return r.scriptRefusal != "" }

// pageFiles: the map's pages are files beside it, not sections of an install
// text file.
func (r *editRow) pageFiles() bool { return r.messages.file == nil }

// offersAdd reports whether a clone, an add or a check of a new record of
// kind is in the row.
func (r *editRow) offersAdd(kind ui.RecordKind) bool {
	return r.addsBeyond == nil || r.addsBeyond.has(kind) || slices.Contains(r.adds, kind)
}

// offersScope reports whether the row's workspace offers scope.
func (r *editRow) offersScope(scope string) bool {
	return !slices.Contains(r.scopesOff, scope)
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

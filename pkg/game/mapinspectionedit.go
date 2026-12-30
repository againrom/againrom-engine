package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/hostfile"
	"againrom/pkg/locale"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// One retained byte-model and checkpoint own the document. A candidate clone
// retains history and is adopted only after its full inspection view succeeds.
type mapInspectionEdits struct {
	unitViews                    *inspectionUnitViews
	inspector                    *MapInspector
	model                        *mapedit.Editor
	source                       string
	saved                        []byte
	workspace                    *editorWorkspaceState
	savedWorkspace               []byte
	workspaceImage               []byte
	workspaceHistory             bool
	flowImage                    []byte
	draftFlow                    *campaignFlow
	handout                      string      // the pick of the graph's selected town or hand-out
	addMap                       *addMapForm // the picks of the graph's open Add map form
	characterAdding              bool
	ground                       int // the terrain page's pressed ground: a mod group, or below 0 one of the game's
	page                         string
	eventBase                    []byte         // the install's own event text as a UTF-8 file, what a mod without the file serves
	eventNote                    string         // why the event text cannot be edited, "" when it can
	objectiveNote                string         // the triggers whose sub-objective the last edit removed, "" for none
	spell                        string         // the spells page's chosen spell, by catalog name
	spellGlobals                 bool           // the spells page shows its globals unfolded
	spellTable                   string         // the chosen spell's open formula table by its file key, "" for none
	spellStep                    int            // the open table's chosen row
	itemBase                     string         // the items page's chosen base, "<kind>:<name or key>"
	itemCell                     int            // the items page's chosen cell of its grid (itemCellValue), 0 for none
	factor                       string         // the items page's chosen material or tier by its id, "" for its first
	worldMission                 int            // the World map page's chosen mission, 0 for its first
	worldPlay                    *worldMapState // the World map page's path preview while it runs, nil for none
	undoWorkspace, redoWorkspace []editorWorkspaceSnapshot
	undoDropped                  int // the oldest undo steps that went for their memory

	pendingRefs   *referenceNotes
	warningLines  *ui.SaveWarningLines
	importNote    string                 // what the last edit took from the other game
	saveNote      string                 // what the last save did not write
	diskKept      string                 // the copy the last save kept of another program's version
	texts         textsSeen              // the texts folder the last save, or the open, left
	unwritten     error                  // the part the save could not write beside what it wrote (settleSave)
	left          []ui.LeftPart          // the parts the last save did not write
	leftCopy      string                 // the recovery copy that holds them
	copied        string                 // the copy outside the mod the last save wrote
	over          *replacedMap           // the map this save replaces
	replaced      string                 // the folder that keeps the one the last save wrote over
	folderKept    string                 // the copy of a mod folder a packed mod is saved over, until a save told of it
	folderNote    string                 // what that save says of the folder
	others        []string               // the other open maps the last save wrote
	savedWhole    bool                   // the last save was of the whole mod
	savedParts    []ui.SavedPart         // what the last save wrote and read back
	saveProblems  []ui.InspectionFinding // what the game would refuse of the files the last save wrote
	assetAsk      *modAssetRequest       // the import that asked whether to replace a file
	openNote      string                 // what the open could not read beside the map
	labelsUnread  bool                   // the labels file beside the map could not be read
	reported      []ui.InspectionFinding // the report of the bytes in reportedFor
	reportedFor   []byte
	reportedTexts string // the texts folder stamp the report was made under
	stamp         textsStampKeep
	clock         func() time.Time // nil: the wall clock; a test sets it
	textsInside   bool             // the switch: the pages go in the map's texts record
	savedInside   bool             // the switch as the map's file last had it

	facts    *ui.InspectionMapFacts // the Map panel's facts of the bytes in factsFor
	factsFor []byte

	speakers *editorSpeakers // the map at mission start for the speaker list and its pick
	// messageOwner is where a message not yet made is to be named, and naming
	// the units the speaker previews put first while MessageFields runs.
	messageOwner *ui.InspectionMessageOwner
	naming       map[uint32]bool

	// batch is the model every edit call writes while AddRecord runs the
	// calls of one new record; nil otherwise.
	batch         *mapedit.Editor
	scriptTargets map[uint32][]ui.InspectionScriptTarget
	// stage is the workspace the change in progress writes a unit's name
	// or a copied trigger's page into; nil outside a change.
	stage *workspaceStage
	// variableNames are the names the next edits give the variables they use.
	variableNames map[uint32]string
	shownMap      shownKeep

	// carried counts the times the mod's project came to these edits from
	// another open map (Shown).
	carried   int
	dirtyKeep mapDirtyKeep
	// homeKeep and unsavedKeep hold the last answers of the home row.
	homeKeep    homeKeep
	unsavedKeep unsavedKeep
	// pageShown is the mission row, or the map no row names, whose settings
	// the mod window shows, and pagePath its map; empty shows the map these
	// edits hold.
	pageShown, pagePath string
	// contentsKeep holds the last list of what the mod holds.
	contentsKeep contentsKeep
	// ownKeep holds the last answer of which palette choices are the mod's.
	ownKeep    ownKeep
	otherKeep  otherKeep
	otherTrial *otherTrial // the mod the last preview of a class of the other game read by
	sameKeep   workspaceSameKeep
	statusKeep modStatusKeep
	// modDir is the folder of the mod these edits belong to: the mod open
	// when the map was opened or last saved into, empty for none.
	modDir         string
	textRefresh    bool
	openingMap     []byte
	inheritedTexts map[string][]byte
	built          *builtDocument // nil: none built
}

func (s *mapInspectionEdits) Dirty() bool {
	return s.mapFileChanged() || !s.workspaceSame()
}

func (s *mapInspectionEdits) mapFileChanged() bool {
	return s.model != nil && (s.TextsInside() != s.savedInside || !bytes.Equal(s.saved, s.model.Bytes()))
}

func (s *mapInspectionEdits) workspaceSame() bool {
	if len(s.savedWorkspace) == 0 || len(s.workspaceImage) == 0 {
		return sameWorkspace(s.savedWorkspace, s.workspaceImage)
	}
	k, key := &s.sameKeep, s.workspaceKey()
	if k.key == key {
		return k.same
	}
	same := sameWorkspace(s.savedWorkspace, s.workspaceImage)
	*k = workspaceSameKeep{key: key, same: same}
	return same
}

type workspaceSameKeep struct {
	key  workspaceImageKey
	same bool
}

type workspaceImageKey struct {
	saved, image       *byte
	savedLen, imageLen int
}

func (s *mapInspectionEdits) workspaceKey() workspaceImageKey {
	k := workspaceImageKey{savedLen: len(s.savedWorkspace), imageLen: len(s.workspaceImage)}
	if k.savedLen > 0 {
		k.saved = &s.savedWorkspace[0]
	}
	if k.imageLen > 0 {
		k.image = &s.workspaceImage[0]
	}
	return k
}

func (s *mapInspectionEdits) CanUndo() bool {
	if s.workspaceHistory {
		return len(s.undoWorkspace) > 0
	}
	return s.model != nil && s.model.CanUndo()
}
func (s *mapInspectionEdits) CanRedo() bool {
	if s.workspaceHistory {
		return len(s.redoWorkspace) > 0
	}
	return s.model != nil && s.model.CanRedo()
}

func (s *mapInspectionEdits) project(m *mapedit.Editor) (*ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, nil
	}
	d, err := s.keptDocument(m)
	if err == nil {
		d.Edits = s
		if d.Script != nil {
			s.scriptTargets = d.Script.Targets
		}
	}
	return d, err
}

// documentInputs is all inspectModel reads beside the labels, the mod's
// globals and the message pages. view stands for the map's bytes: any edit drops it.
type documentInputs struct {
	model      *mapedit.Editor
	view       *alm.Map
	source     string
	mission    int
	language   string
	mod        *editorMod
	archives   *Archives
	table      *mapload.Table
	tiles      *terrain.Tileset
	statics    *terrain.StaticSet
	structures *terrain.StructureSet
	units      *terrain.UnitSet
	font       *text.Font
	panelWords *ui.Words
}

func (s *mapInspectionEdits) documentInputs() documentInputs {
	x := s.inspector
	in := documentInputs{source: s.source, mod: x.mod, archives: x.archives,
		table: x.table, tiles: x.tiles, statics: x.statics, structures: x.structures, units: x.units, font: x.font, panelWords: x.panelWords}
	if s.model != nil || s.workspace != nil {
		in.mission = s.mission()
	}
	if x.archives != nil {
		in.language = x.archives.Base.Profile.Language
	}
	return in
}

func (s *mapInspectionEdits) ListStamp(panel bool) any {
	var texts string
	if panel && s.model != nil {
		texts = s.textsStamp()
	}
	in, x := s.documentInputs(), s.inspector
	st := inspectionStamp{documentInputs: in, status: s.modStatusKey(), images: s.workspaceKey(), texts: texts, page: s.page,
		eventNote: s.eventNote, objectiveNote: s.objectiveNote, saveNote: s.saveNote, openNote: s.openNote,
		handout: s.handout, filter: x.filesFilter, savedLen: len(s.saved), textsInside: s.textsInside, savedInside: s.savedInside,
		undo: len(s.undoWorkspace), redo: len(s.redoWorkspace), history: s.workspaceHistory, play: s.worldPlay, asset: s.assetAsk}
	if len(s.saved) > 0 {
		st.saved = &s.saved[0]
	}
	if m := x.mod; m != nil {
		st.selected, st.files = m.selected, len(m.files)
		if st.files > 0 {
			st.firstFile = &m.files[0]
		}
	}
	return st
}

// inspectionStamp is all the editor's windows read of the host beside the
// document: two equal stamps answer every question of theirs alike. An edit
// of the workspace or the mod hands over another of what it names.
type inspectionStamp struct {
	documentInputs
	status                                modStatusKey
	images                                workspaceImageKey
	texts, page, eventNote, objectiveNote string
	saveNote, openNote, handout, filter   string
	saved                                 *byte
	savedLen, undo, redo, files           int
	textsInside, savedInside, history     bool
	play                                  *worldMapState
	asset                                 *modAssetRequest
	selected                              string
	firstFile                             *string
}

// builtDocument is the document project built last, with what it was built
// from. doc is a copy: what is set on the document handed out stays off it.
type builtDocument struct {
	inputs    documentInputs
	variables mapVariables
	globals   []mod.Global
	// dialogues are the workspace's dialogue files: the used-by lists follow
	// the replies they hold.
	dialogues map[string][]byte
	// names are the structures' own names, which their labels show.
	names map[uint16]string
	doc   ui.InspectionDocument
}

// keptDocument is the map's document, built again only when something it
// shows changed. The message targets are written each time.
func (s *mapInspectionEdits) keptDocument(m *mapedit.Editor) (*ui.InspectionDocument, error) {
	x, w := s.inspector, s.workspace
	view, err := m.View()
	if err != nil {
		return nil, err
	}
	in := s.documentInputs()
	in.model, in.view = m, view
	globals := x.modGlobalList(w)
	var variables mapVariables
	var dialogues map[string][]byte
	if w != nil {
		variables, dialogues = w.Variables, w.Dialogues
	}
	names := w.ownNames(namedStructure)
	if k := s.built; k != nil && k.inputs == in && maps.Equal(k.variables, variables) && reflect.DeepEqual(k.globals, globals) && maps.EqualFunc(k.dialogues, dialogues, bytes.Equal) && maps.Equal(k.names, names) {
		d := ownDocument(&k.doc)
		if d.Script != nil {
			x.messageTargets(d.Script.Targets, w, rowFor(m).messages)
		}
		return d, nil
	}
	s.built = nil
	d, err := x.inspectModel(m, s.source, w)
	if err == nil {
		s.built = &builtDocument{inputs: in, variables: maps.Clone(variables), globals: slices.Clone(globals), dialogues: maps.Clone(dialogues), names: names, doc: *ownDocument(d)}
	}
	return d, err
}

// ownDocument is d with every part an owner writes as its own copy.
func ownDocument(d *ui.InspectionDocument) *ui.InspectionDocument {
	own := *d
	if d.Script != nil {
		script := *d.Script
		script.Targets = maps.Clone(script.Targets)
		own.Script = &script
	}
	return &own
}

func (s *mapInspectionEdits) change(apply func(*mapedit.Editor) (bool, error)) (_ *ui.InspectionDocument, said error) {
	if s.batch != nil {
		_, err := apply(s.batch)
		if err != nil {
			err = s.inspector.editRefusal(err)
		}
		return nil, err
	}
	defer s.referenceEdit(&said)()
	stage := &workspaceStage{root: s}
	s.stage, s.importNote = stage, ""
	// A class of the other game changes the mod's context as the edit is made;
	// an edit that does not stand leaves the context as it was.
	oldMod, stands := s.inspector.mod, false
	defer func() {
		s.stage = nil
		if !stands && s.inspector.mod != oldMod {
			s.inspector.setEditorMod(oldMod)
		}
	}()
	next := s.model.Clone()
	changed, err := false, stage.begin(next)
	if err == nil {
		stage.rememberNameHolders(next)
		changed, err = apply(next)
	}
	if err == nil && changed {
		err = s.clearReusedNames(next)
	}
	if err == nil && (changed || stage.next != nil || len(s.variableNames) > 0 || stage.variables.edited()) {
		err = s.settleVariables(stage, next)
	}
	if err == nil && changed {
		err = originalRefusal(s.model, next)
	}
	err = s.editFailure(err)
	named := stage.staged(s.workspaceImage)
	if err != nil || !changed && !named {
		return nil, err
	}
	// A unit's name changes the workspace and the map as one step, and an
	// owned mod's document follows it as it follows a page edit.
	old := s.workspace
	if named {
		s.syncModDocument(stage.next, old.Pages, old.Variables, false)
		s.workspace = stage.next
	}
	d, err := s.project(next)
	s.workspace = old
	if err == nil {
		stands = true
		s.rememberWorkspace()
		next.ForgetHistory()
		s.model = next
		if packs := s.mapPacks(); packs != nil && packs.note != "" {
			s.importNote = joinInspectionWarning(s.importNote, packs.note)
		}
		if named {
			s.workspace, s.workspaceImage = stage.next, workspaceBytes(stage.next)
		}
	}
	return d, err
}

// editFailure is err as an edit of the open map reports it.
func (s *mapInspectionEdits) editFailure(err error) error {
	err = s.checkWords(err)
	// A format with no Againrom script record refuses in its own words.
	if need := formNeeded(s.model, err, s.inspector.word); need != nil && s.Offers(reflect.TypeFor[ui.InspectionScriptForm]()) {
		return need
	}
	if err != nil {
		err = s.inspector.editRefusal(err)
	}
	return err
}

// editKinds maps an inspection record kind to the model's record section.
// A ground sack and a unit's stock are both type-8 records.
var editKinds = map[ui.RecordKind]mapedit.Kind{
	ui.KindUnit: mapedit.KindUnit, ui.KindStructure: mapedit.KindStructure,
	ui.KindSack: mapedit.KindLoot, ui.KindStock: mapedit.KindLoot, ui.KindShopStock: mapedit.KindShopStock, ui.KindInnOffer: mapedit.KindInnOffer,
	ui.KindAction: mapedit.KindAction, ui.KindCondition: mapedit.KindCondition,
	ui.KindTrigger:     mapedit.KindTrigger,
	ui.KindPlayer:      mapedit.KindPlayer,
	ui.KindEnchantment: mapedit.KindEnchantment,
}

func editKind(kind ui.RecordKind) (mapedit.Kind, error) {
	k, ok := editKinds[kind]
	if !ok {
		return 0, fmt.Errorf("a %s record cannot be edited", strings.ToLower(kind.String()))
	}
	return k, nil
}

// Stored reads what d's map stores, for the editor's change report: the
// planes as the file holds them, the passability bit in each tile word, and
// the bytes of each record an edit addresses.
func (s *mapInspectionEdits) Stored(d *ui.InspectionDocument) (_ ui.StoredMap, said error) {
	defer s.worded(&said)
	model, err := s.inspector.openModel(d.SourceBytes)
	if err != nil {
		return ui.StoredMap{}, err
	}
	m, err := model.Map()
	if err != nil {
		return ui.StoredMap{}, err
	}
	out := ui.StoredMap{Tiles: m.Tiles, Altitudes: m.Altitudes, Overlay: m.Overlay, Records: map[ui.RecordRef][]byte{}}
	for _, r := range d.Records {
		k, ok := editKinds[r.Kind]
		if !ok {
			continue
		}
		if b, err := model.Record(k, r.Index); err == nil {
			out.Records[ui.RecordRef{Kind: r.Kind, Index: r.Index}] = b
		}
	}
	return out, nil
}

// fieldValueWidth is the characters of the field's widest value in decimal,
// sign included, from the field table's bound.
func fieldValueWidth(f mapedit.Field) int {
	return max(len(strconv.FormatInt(f.Min, 10)), len(strconv.FormatInt(f.Max, 10)))
}

// cellWords keeps the source's fraction within the cell, as a move does.
func cellWords(cell image.Point, x, y uint32) (uint32, uint32) {
	return uint32(cell.X)<<8 | x&255, uint32(cell.Y)<<8 | y&255
}

// placeWords is the words of a record put on cell of m. A format whose row
// centres its cells puts the record at the cell's centre; the others keep the
// given fraction.
func placeWords(m *mapedit.Editor, cell image.Point, x, y uint32) (uint32, uint32) {
	if centre := rowFor(m).centre; centre != 0 {
		return uint32(cell.X)<<8 | centre, uint32(cell.Y)<<8 | centre
	}
	return cellWords(cell, x, y)
}

// Move moves the record onto cell as a set of one; a record left on its own
// cell is not judged.
func (s *mapInspectionEdits) Move(kind ui.RecordKind, index int, cell image.Point) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	ref := ui.RecordRef{Kind: kind, Index: index}
	if err := s.moveGate([]ui.RecordRef{ref}); err != nil {
		return nil, err
	}
	if k, err := s.selectionKind(kind); err == nil {
		x, y, err := s.model.Position(k, index)
		if err != nil {
			return nil, err
		}
		if nx, ny := placeWords(s.model, cell, x, y); x == nx && y == ny {
			return nil, nil
		}
	}
	view, err := s.model.Map()
	if err != nil {
		return nil, err
	}
	it, err := s.movePlacement(ref, cell, s.inspector.feet(view))
	if err != nil {
		return nil, err
	}
	r, err := s.moveSet(nil, []groupPlacement{it}, nil, nil)
	if err != nil {
		return nil, err
	}
	if len(r.Refusals) > 0 {
		return nil, errors.New(strings.Join(r.Refusals, "; "))
	}
	return r.Doc, nil
}

// Clone copies the record onto cell, keeping the source's fraction within
// the cell, as one edit. The model's section row chooses the copy's identity.
func (s *mapInspectionEdits) Clone(kind ui.RecordKind, index int, cell image.Point) (_ *ui.InspectionDocument, said error) {
	if !s.row().offersAdd(kind) {
		return nil, s.refuse()
	}
	defer s.worded(&said)
	k, err := editKind(kind)
	if err != nil {
		return nil, err
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		if k == mapedit.KindEnchantment {
			if err := spellRecordBound(m, index); err != nil {
				return false, err
			}
		}
		if err := s.admitCell(m, cell, wordRef("editor.cell.clone"), kind, admitMove); err != nil {
			return false, err
		}
		x, y, err := m.Position(k, index)
		if err != nil {
			return false, err
		}
		nx, ny := placeWords(m, cell, x, y)
		i, err := m.CloneRecord(k, index, nx, ny)
		if err != nil {
			return false, err
		}
		return true, s.checkPlacement(admissionFor(m, kind, admitMove), k, m, i, image.Rectangle{})
	})
}

// Delete removes the record as one edit; a Scenery record, a map object, goes
// as deleteScenery clears it.
func (s *mapInspectionEdits) Delete(kind ui.RecordKind, index int) (_ *ui.InspectionDocument, said error) {
	if err := s.deleteGate(kind); err != nil {
		return nil, err
	}
	defer s.worded(&said)
	if kind == ui.KindScenery {
		return s.deleteScenery(index)
	}
	k, err := editKind(kind)
	if err != nil {
		return nil, err
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		err := deleteRecord(m, s.numbers(), k, index)
		return err == nil, err
	})
}

func (s *mapInspectionEdits) deleteGate(kind ui.RecordKind) error {
	if !s.row().deletes.has(kind) {
		return s.refuse()
	}
	return nil
}

// deleteRecord removes record index of kind k as one history entry: a record
// a script still names is refused, an enchantment goes with its whole spell
// set, and the rest goes as deleteObject takes it. A refused part leaves m as
// it was.
func deleteRecord(m *mapedit.Editor, vars *variableNumbers, k mapedit.Kind, index int) error {
	if err := scriptDeleteAllowed(m, vars, k, index); err != nil {
		return err
	}
	if k == mapedit.KindEnchantment {
		if set := m.SpellSet(index); len(set) > 0 {
			mark := m.Mark()
			for j := len(set) - 1; j >= 0; j-- {
				if err := deleteObject(m, k, set[j]); err != nil {
					for m.Mark() > mark {
						m.Undo()
					}
					return err
				}
			}
			m.Squash(mark)
			return nil
		}
	}
	return deleteObject(m, k, index)
}

// AddSack places a new ground sack holding one item on cell, as one edit.
// Its words sit at the cell's centre and it carries no gold (DIV-3134).
func (s *mapInspectionEdits) AddSack(cell image.Point, item int64) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	return s.change(func(m *mapedit.Editor) (bool, error) {
		if err := s.admitCell(m, cell, wordRef("editor.cell.sack"), ui.KindSack, admitAdd); err != nil {
			return false, err
		}
		if !s.inspector.itemCodeBound(item) {
			return false, wordErr("editor.err.itemcode", item)
		}
		if err := s.inspector.checkItem(item); err != nil {
			return false, err
		}
		x, y := placeWords(m, cell, newSackFraction, newSackFraction)
		_, err := m.Place(mapedit.KindLoot, m.GroundSack(x, y, uint32(item)))
		return err == nil, err
	})
}

// newSackFraction is the position within its cell a new sack's words carry.
const newSackFraction = 128

// Fields lists the settable fields of the record with their current values,
// in the order of its section's field table.
func (s *mapInspectionEdits) Fields(kind ui.RecordKind, index int) []ui.InspectionField {
	if !s.row().fieldKinds.has(kind) {
		return nil
	}
	k, err := editKind(kind)
	if err != nil {
		return nil
	}
	fields, err := s.shown().Fields(k, index)
	if err != nil || k == mapedit.KindEnchantment && spellRecordBound(s.model, index) != nil {
		return nil
	}
	if k == mapedit.KindUnit {
		return s.unitFields(index, fields)
	}
	return s.recordFields(kind, k, index, fields, nil, nil)
}

type unitFieldPart uint8

const (
	unitDefinition unitFieldPart = iota
	unitRecordFields
	unitName
	unitSpeakerKeys
	unitEquipment
	unitBag
	unitDrops
)

func (s *mapInspectionEdits) unitFields(index int, fields []mapedit.Field) []ui.InspectionField {
	var out []ui.InspectionField
	var template *unitTemplateView
	for _, part := range s.row().unitParts {
		switch part {
		case unitDefinition:
			template = s.unitTemplate(mapedit.KindUnit, index)
			if template != nil && s.inspector.table.ClassPlacementFields() {
				u := template.m.AuthoredUnits[index]
				out = append(out, s.identityField(u))
				if level, ok := s.levelField(u); ok {
					out = append(out, level)
				}
			}
		case unitRecordFields:
			out = s.recordFields(ui.KindUnit, mapedit.KindUnit, index, fields, template, out)
			if out == nil {
				return nil
			}
		case unitName:
			out = append(out, s.nameField(namedUnit, index, s.unitKindName(index)))
		case unitSpeakerKeys:
			if template != nil {
				out = append(out, s.speakerField(index))
				if keys, ok := s.inspector.keysField(template.m.AuthoredUnits[index]); ok {
					out = append(out, keys)
				}
			}
		case unitEquipment:
			out = append(out, s.equipmentFields(template)...)
		case unitBag:
			out = append(out, s.inventoryFields(index)...)
		case unitDrops:
			if gold, ok := s.goldField(template); ok {
				out = append(out, gold)
			}
			if sheets := s.unitViewSheets(); template != nil && index < len(sheets) {
				out = append(out, ui.InspectionField{Key: "loot", ReadOnly: true, Lines: s.inspector.corpseDropLines(sheets[index])})
			}
		}
	}
	return append(unitSections(out), s.unitBookFields(index)...)
}

func (s *mapInspectionEdits) recordFields(kind ui.RecordKind, k mapedit.Kind, index int, fields []mapedit.Field, template *unitTemplateView, out []ui.InspectionField) []ui.InspectionField {
	var err error
	var script *alm.Script
	if scriptKind(k) {
		if view, e := s.shown().Map(); e == nil {
			sc, _ := view.Script()
			script = &sc
		}
	}
	locked := false
	for _, f := range fields {
		if f.Key == "prependitem" || strings.HasPrefix(f.Key, "duplicate") {
			continue
		}
		row := ui.InspectionField{Key: f.Key, Label: f.Label, Text: f.Text != nil, Toward: f.Toward, ValueWidth: fieldValueWidth(f), ReadOnly: f.ReadOnly, CellPair: f.CellPair, CellOwn: f.CellOwn}
		if f.Text == nil {
			row.Bounds = &[2]int64{f.Min, f.Max}
		}
		locked = locked || f.ReadOnly
		if strings.HasPrefix(f.Label, "editor.") {
			row.Label = fieldWordLabel(s.inspector, f.Key, f.Label)
		}
		if f.CellWord != "" {
			row.Label = s.inspector.word(f.CellWord) + " Y"
			if f.CellPair != "" {
				row.Label = s.inspector.word(f.CellWord) + " X"
			}
		}
		if template != nil {
			label, offered := template.label(f)
			if !offered {
				continue
			}
			if label != "" {
				row.Label = label
			}
		}
		offer := s.fieldChoiceOffer(fieldChoiceAsk{kind: kind, index: index, key: f.Key, script: script})
		row.Choices, row.ChoicePad = offer.Choices, offer.ChoicePad
		row.Groups, row.Pictures = offer.Groups, offer.Pictures
		if f.Text != nil {
			row.TextValue, err = s.model.TextFieldValue(k, index, f.Key)
		} else {
			row.Value, err = s.shown().FieldValue(k, index, f.Key)
		}
		if err != nil {
			return nil
		}
		if sw, ok := s.row().unitSwitches[f.Key]; ok && k == mapedit.KindUnit {
			row.Choices = []ui.InspectionChoice{s.inspector.wordChoice(0, sw.off), s.inspector.wordChoice(1, sw.on)}
			row.Meaning = s.inspector.word(sw.note)
		}
		if template != nil {
			template.unitFieldValue(&row)
			template.describe(&row)
		}
		out = append(out, row)
		if sec, ok := recordSections[k]; ok && sec.after != nil {
			out = append(out, sec.after(s, index, f)...)
		}
	}
	if sec, ok := recordSections[k]; ok && sec.end != nil {
		out = append(out, sec.end(s, index, locked)...)
	}
	return out
}

// recordSection is the fields a record kind adds to the shared panel: after
// follows each field the table lists, end follows the last, with whether any
// listed field is read-only.
type recordSection struct {
	after func(s *mapInspectionEdits, index int, f mapedit.Field) []ui.InspectionField
	end   func(s *mapInspectionEdits, index int, locked bool) []ui.InspectionField
}

// recordSections are the sections of the record panel by kind: a structure's
// own name, a loot stock's recipe fields, the player's note and the trigger
// order.
var recordSections map[mapedit.Kind]recordSection

// init fills recordSections apart from its declaration: the writers reach the
// panel again.
func init() {
	recordSections = map[mapedit.Kind]recordSection{
		mapedit.KindLoot: {after: func(s *mapInspectionEdits, index int, f mapedit.Field) []ui.InspectionField {
			if element, part, ok := stockItemField(f.Key); ok && part == "recipe" {
				return s.stockRecipeFields(index, element)
			}
			return nil
		}},
		mapedit.KindEnchantment: {after: func(s *mapInspectionEdits, index int, f mapedit.Field) []ui.InspectionField {
			if !f.WholePower {
				return nil
			}
			rec, err := s.shown().Record(mapedit.KindEnchantment, index)
			if err != nil {
				return nil
			}
			word := binary.LittleEndian.Uint16(rec[f.Offset:])
			power, held := alm.HeldPowerOf(word)
			if !held {
				return nil
			}
			return []ui.InspectionField{{Key: "heldnote", ReadOnly: true, Lines: []ui.InspectionLine{
				{Text: fmt.Sprintf(s.inspector.word("editor.cast.held"), power, word)}}}}
		}},
		mapedit.KindStructure: {after: func(s *mapInspectionEdits, index int, f mapedit.Field) []ui.InspectionField {
			if f.Key == "kind" {
				return []ui.InspectionField{s.nameField(namedStructure, index, s.structureClassName(index))}
			}
			return nil
		}},
		mapedit.KindPlayer: {end: func(s *mapInspectionEdits, _ int, locked bool) []ui.InspectionField {
			if locked {
				return []ui.InspectionField{s.inspector.playerNote()}
			}
			return nil
		}},
		mapedit.KindTrigger: {end: func(_ *mapInspectionEdits, index int, _ bool) []ui.InspectionField {
			return []ui.InspectionField{{Key: "order", Label: "Trigger order (0 first)", Value: int64(index)}}
		}},
	}
}

// fieldWordLabel resolves a word-book field label, substituting the field's
// item ordinal when the word holds a %d placeholder.
func fieldWordLabel(x *MapInspector, key, wordKey string) string {
	label := x.word(wordKey)
	if strings.Contains(label, "%d") {
		if n, _, ok := stockItemField(key); ok {
			return fmt.Sprintf(label, n)
		}
	}
	return label
}

// recordFieldDetails builds a record card's lines from the model's card field
// table: each field's plain label and its choice label or value.
func (s *mapInspectionEdits) recordFieldDetails(kind ui.RecordKind, index int) []string {
	k, err := editKind(kind)
	if err != nil {
		return nil
	}
	fields, err := s.model.CardFields(k, index)
	if err != nil {
		return nil
	}
	rec, err := s.model.Record(k, index)
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range fields {
		if f.Key == "additem" || f.Key == "prependitem" || strings.HasPrefix(f.Key, "duplicate") {
			continue
		}
		label := f.Label
		if strings.HasPrefix(label, "editor.") {
			label = fieldWordLabel(s.inspector, f.Key, label)
		}
		var value string
		if f.Text != nil {
			value = s.model.ReadText(f, rec)
		} else {
			v := f.Read(rec)
			value = strconv.FormatInt(v, 10)
			for _, c := range s.fieldChoiceOffer(fieldChoiceAsk{kind: kind, index: index, key: f.Key}).Choices {
				if c.Value == v {
					value = c.Label
					break
				}
			}
		}
		out = append(out, label+": "+value)
	}
	return out
}

// unitSections gives each field of a unit's window its section, for every
// kind of unit alike: a creature has no equipment and no carried items, so
// its window shows no such section. The bag lists the gold first, then what
// the corpse drops, then what the unit carries.
func unitSections(out []ui.InspectionField) []ui.InspectionField {
	for i := range out {
		f := &out[i]
		if f.Section != "" {
			continue
		}
		f.Section = "identity"
		if f.Inherit {
			f.Section = "stats"
		}
		if f.Key == "face" || f.Key == "sex" || f.Key == placedNameField {
			f.Section = "identity"
		}
		if f.Key == "speaker" {
			f.Section = "doll"
		}
		if f.Key == "gear" {
			f.Section = "equipment"
		}
		if slot, _ := equipmentField(f.Key); slot > 0 {
			f.Section = "equipment"
			f.Parent = fmt.Sprintf("wear%d", slot)
			if f.Key == f.Parent {
				f.Parent = ""
			}
		}
		if f.Key == unitGoldField || f.Key == "noloot" || f.Key == "loot" {
			f.Section = "inventory"
		}
	}
	bag := func(f ui.InspectionField) int {
		switch {
		case f.Section != "inventory":
			return 0
		case f.Key == unitGoldField:
			return 1
		case f.Key == "noloot" || f.Key == "loot":
			return 2
		}
		return 3
	}
	slices.SortStableFunc(out, func(a, b ui.InspectionField) int { return bag(a) - bag(b) })
	return out
}

// ownChoice reports whether the field's own choice list holds value, as a
// unit's identity list holds a wide value equal to a create marker.
func (s *mapInspectionEdits) ownChoice(kind ui.RecordKind, index int, key string, value int64) bool {
	for _, f := range s.Fields(kind, index) {
		if f.Key == key {
			for _, c := range f.Choices {
				if c.Value == value {
					return true
				}
			}
		}
	}
	return false
}

// SetField writes one field of the record as one edit, after the field's
// range, its reference check and the record's placement check pass on the
// edited map.
func (s *mapInspectionEdits) SetField(kind ui.RecordKind, index int, key string, value int64) (_ *ui.InspectionDocument, said error) {
	s.clearReferenceNote()
	param, create, hosted := ui.HostCreate(value)
	hosted = hosted && kind == ui.KindAction && key == "value0"
	if word, ok := ui.NewChoiceRefusal(value); ok && !s.ownChoice(kind, index, key, value) && !hosted {
		said = errors.New(word)
		s.worded(&said)
		return nil, said
	}
	if s.row().narrowScripts() && !hosted {
		return s.SetFields(kind, index, []ui.InspectionFieldValue{{Key: key, Value: value}})
	}
	defer s.worded(&said)
	if hosted {
		if view, err := s.model.Map(); err == nil {
			if sc, err := view.Script(); err == nil && index >= 0 && index < len(sc.Actions) && scriptKindIn(s.model.Profile(), false, sc.Actions[index].Opcode, sc.Actions[index].Type, 0) == param {
				return create(s, ui.InspectionMessageOwner{Kind: kind, Index: index, Key: key})
			}
		}
		if word, _ := ui.NewChoiceRefusal(value); s.row().narrowScripts() {
			return nil, errors.New(word)
		}
	}
	k, err := editKind(kind)
	if err != nil {
		return nil, err
	}
	if _, _, slot := triggerSlot(key); slot && k == mapedit.KindTrigger {
		return s.SetFields(kind, index, []ui.InspectionFieldValue{{Key: key, Value: value}})
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		return s.setFieldOn(m, kind, k, index, key, value)
	})
}

// SetFields writes several fields of one record as one edit: each through
// the checks SetField or SetTextField applies, the trigger order last. A
// refused field refuses the set and the model is unchanged.
func (s *mapInspectionEdits) SetFields(kind ui.RecordKind, index int, values []ui.InspectionFieldValue) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	for _, v := range values {
		if word, ok := ui.NewChoiceRefusal(v.Value); ok && !v.Text && !s.ownChoice(kind, index, v.Key, v.Value) {
			return nil, errors.New(word)
		}
	}
	if row := s.row(); row.narrowScripts() && !(row.fieldKinds != nil && row.fieldKinds.has(kind)) {
		return s.setScriptWords(kind, index, values)
	}
	k, err := editKind(kind)
	if err != nil {
		return nil, err
	}
	last := func(v ui.InspectionFieldValue) bool {
		return v.Key == "order" || k == mapedit.KindEnchantment && v.Key == "spell" && v.Value == 0
	}
	ordered := make([]ui.InspectionFieldValue, 0, len(values))
	for start := 0; start < len(values); {
		end := start + 1
		for end < len(values) && values[end].Step == values[start].Step {
			end++
		}
		if start > 0 && values[start].Step < values[start-1].Step {
			return nil, fmt.Errorf("edit steps are out of order")
		}
		var group []ui.InspectionFieldValue
		for _, v := range values[start:end] {
			if !last(v) {
				group = append(group, v)
			}
		}
		for _, v := range values[start:end] {
			if last(v) {
				group = append(group, v)
			}
		}
		if k == mapedit.KindUnit {
			group = orderItemFields(group, s.row().bag.parseKey)
		}
		if k == mapedit.KindLoot {
			group = orderItemFields(group, stockItemField)
		}
		ordered = append(ordered, group...)
		start = end
	}
	return s.change(func(m *mapedit.Editor) (bool, error) {
		changed, mark, todo := false, m.Mark(), ordered
		if k == mapedit.KindTrigger && wholeTrigger(m, index, todo) {
			rest, err := s.setTriggerSlots(m, index, todo)
			if err != nil {
				return false, err
			}
			changed, todo = m.Mark() != mark, rest
		}
		for _, v := range todo {
			var c bool
			var err error
			if named, ok := placedNameOf(k, v.Key); ok {
				c, err = s.setPlacedName(m, named, index, v.TextValue)
			} else if v.Text {
				c, err = setTextFieldOn(m, k, index, v.Key, v.TextValue)
			} else if v.New {
				c, err = s.setNewNodeOn(m, k, index, v.Key)
			} else {
				c, err = s.setField(m, kind, k, index, v.Key, v.Value, false)
			}
			if err != nil {
				return false, err
			}
			changed = changed || c
		}
		m.Squash(mark)
		if k == mapedit.KindUnit && m != s.model && bytes.Equal(m.Bytes(), s.model.Bytes()) {
			return false, nil
		}
		if changed {
			// A node's variable register is checked on the node the whole set
			// leaves, not between its fields.
			if err := scriptVariableAllowed(m, s.numbers(), k, index); err != nil {
				return false, err
			}
		}
		return changed, nil
	})
}

// setNewNodeOn places a new node of the kind trigger slot key names, as
// AddScript does, and points the slot at it.
func (s *mapInspectionEdits) setNewNodeOn(m *mapedit.Editor, k mapedit.Kind, index int, key string) (bool, error) {
	node := mapedit.KindCondition
	if strings.HasPrefix(key, "action") {
		node = mapedit.KindAction
	}
	if k != mapedit.KindTrigger || !(node == mapedit.KindAction || strings.HasPrefix(key, "left") || strings.HasPrefix(key, "right")) {
		return false, fmt.Errorf("no new node for the field %q", key)
	}
	id, err := addScriptRecord(m, node)
	if err != nil {
		return false, err
	}
	return s.setFieldOn(m, ui.KindTrigger, k, index, key, int64(id))
}

// fieldWrite is the writer of one section of a record kind: it answers
// handled for a key its section owns, and the generic field table writes the
// rest. The rows run in order.
type fieldWrite struct {
	kind  mapedit.Kind
	write func(s *mapInspectionEdits, m *mapedit.Editor, index int, key string, value int64) (handled, changed bool, err error)
}

// fieldWrites are the section writers of the record fields, one row per
// section of a unit, a loot stock and a trigger.
var fieldWrites []fieldWrite

// init fills fieldWrites apart from its declaration: the writers reach
// setField again.
func init() {
	fieldWrites = []fieldWrite{
		{mapedit.KindUnit, func(s *mapInspectionEdits, m *mapedit.Editor, index int, key string, value int64) (bool, bool, error) {
			bag := s.row().bag
			if prefix, field, ok := bag.unitRecipeField(key); ok {
				if element, part, ok := bag.parseKey(prefix); ok {
					c, err := bag.writeLine(s, m, index, element, part, &field, value)
					return true, c, err
				}
				c, err := s.setWornRecipeField(m, index, prefix, field, value)
				return true, c, err
			}
			if element, part, ok := bag.parseKey(key); ok {
				c, err := bag.writeLine(s, m, index, element, part, nil, value)
				return true, c, err
			}
			return false, false, nil
		}},
		{mapedit.KindUnit, func(s *mapInspectionEdits, m *mapedit.Editor, index int, key string, value int64) (bool, bool, error) {
			if slot, recipe := equipmentField(key); slot > 0 {
				c, err := s.setEquipment(m, index, slot, recipe, value)
				return true, c, err
			}
			return false, false, nil
		}},
		{mapedit.KindUnit, func(s *mapInspectionEdits, m *mapedit.Editor, index int, key string, value int64) (bool, bool, error) {
			var c bool
			var err error
			switch {
			case key == "identity":
				c, err = s.setIdentity(m, index, value)
			case key == "level":
				c, err = s.setMercenaryLevel(m, index, value)
			case key == unitGoldField:
				c, err = setUnitGold(m, index, value)
			default:
				if id, ok := unitBookSpell(key); ok {
					c, err = s.setUnitBook(m, index, id, value)
				} else if s.row().identityKeys[key] {
					err = wordErr("editor.err.unitkey", key)
				} else {
					return false, false, nil
				}
			}
			return true, c, err
		}},
		{mapedit.KindLoot, func(s *mapInspectionEdits, m *mapedit.Editor, index int, key string, value int64) (bool, bool, error) {
			return s.setStockItem(m, index, key, value)
		}},
		{mapedit.KindTrigger, func(s *mapInspectionEdits, m *mapedit.Editor, index int, key string, value int64) (bool, bool, error) {
			if key != "order" {
				return false, false, nil
			}
			if value < 0 || value >= int64(m.Count(mapedit.KindTrigger)) {
				return true, false, wordErr("editor.err.triggerposition", value)
			}
			if value == int64(index) {
				return true, false, nil
			}
			err := m.Reorder(mapedit.KindTrigger, index, int(value))
			return true, err == nil, err
		}},
	}
}

// setFieldOn sets one numeric field on the model m after its checks.
func (s *mapInspectionEdits) setFieldOn(m *mapedit.Editor, kind ui.RecordKind, k mapedit.Kind, index int, key string, value int64) (bool, error) {
	return s.setField(m, kind, k, index, key, value, true)
}

// setField is setFieldOn with the node's variable check when variable is set.
func (s *mapInspectionEdits) setField(m *mapedit.Editor, kind ui.RecordKind, k mapedit.Kind, index int, key string, value int64, variable bool) (bool, error) {
	for _, w := range fieldWrites {
		if w.kind != k {
			continue
		}
		if handled, changed, err := w.write(s, m, index, key, value); handled {
			return changed, err
		}
	}
	if err := scriptFieldAllowed(m, s.dialogueHeld, k, index, key, value); err != nil {
		return false, err
	}
	fields, err := m.Fields(k, index)
	if err != nil {
		return false, err
	}
	var f mapedit.Field
	for _, row := range fields {
		if row.Key == key {
			f = row
		}
	}
	if f.Key == "" {
		return false, fmt.Errorf("no %s field %q", strings.ToLower(kind.String()), key)
	}
	if k == mapedit.KindEnchantment && strings.HasPrefix(f.Label, "editor.cast.") {
		if key == "spell" && value == 0 {
			err := m.Delete(k, index)
			return err == nil, err
		}
		if err := spellRecordBound(m, index); err != nil {
			return false, err
		}
	}
	var look []mapedit.FieldSet
	if f.Check == mapedit.CheckUnitLook {
		look, err = s.inspector.lookFields(m, index, key, value)
		if err != nil {
			return false, err
		}
	}
	old, err := m.FieldValue(k, index, key)
	if err != nil || old == value && len(look) == 0 {
		return false, err
	}
	if k == mapedit.KindEnchantment && strings.HasPrefix(f.Label, "editor.cast.") && (value < f.Min || value > f.Max) {
		return false, wordErr("editor.err.castrange", wordRef(f.Label), value, f.Min, f.Max)
	}
	was := s.footprintOf(m, k, index)
	if err := m.SetFields(k, index, append(look, mapedit.FieldSet{Key: key, Value: value})...); err != nil {
		return false, err
	}
	if k == mapedit.KindEnchantment && strings.HasPrefix(f.Label, "editor.cast.") {
		if err := s.spellCellAllowed(m, index, f); err != nil {
			return false, err
		}
	}
	if variable {
		if err := scriptVariableAllowed(m, s.numbers(), k, index); err != nil {
			return false, err
		}
	}
	view, err := m.Map()
	if err != nil {
		return false, err
	}
	switch f.Check {
	case mapedit.CheckStructureKind:
		err = s.inspector.checkStructureKind(value)
	case mapedit.CheckStructureIdentity:
		err = s.renumberName(m, k, index, uint16(old))
	case mapedit.CheckItemCode:
		if value != 0 {
			err = s.inspector.checkItem(value)
		}
	case mapedit.CheckRosterSlot:
		err = rosterSlotError(view, uint32(value))
	case mapedit.CheckUnitGear:
		err = s.inspector.gearError(view.AuthoredUnits[index])
	case mapedit.CheckItemRecipe:
		if value != 0 {
			if value > int64(len(view.Enchantments)) {
				err = wordErr("editor.err.reciperange", value, len(view.Enchantments))
			} else if r := view.Enchantments[value-1]; r.X != 0 || r.Y != 0 {
				err = wordErr("editor.err.recipecell", value)
			}
		}
	case mapedit.CheckScriptUnit, mapedit.CheckScriptStructure, mapedit.CheckScriptGroup:
		err = checkScriptReference(f.Check, m.Profile(), view, value)
	case mapedit.CheckScriptPlayer:
		err = rosterSlotError(view, uint32(value))
	case mapedit.CheckCellSpell:
		if value == int64(cellMoveOf(m)) {
			err = wordErr("editor.err.trapmove", value)
		}
	}
	if err != nil {
		return false, err
	}
	if err := scriptCoordinateAllowed(view, m.Profile(), k, index, key, value); err != nil {
		return false, err
	}
	return true, s.checkPlacement(admissionFor(m, kind, admitField), k, m, index, was)
}

// recordFeet are the cells each structure and each unit of a map takes in
// the world the game builds from it: a structure's footprint from the
// installed tables, a unit's square of its class's TileSize at its cell.
type recordFeet struct{ structures, units []image.Rectangle }

func (x *MapInspector) feet(m *alm.Map) recordFeet {
	var f recordFeet
	for _, st := range mapload.Structures(m, x.table) {
		f.structures = append(f.structures, structureFootprint(st))
	}
	for _, u := range m.Units {
		n := 1
		if x.units != nil {
			if c := x.units.Classes[int32(u.ClassID)]; c != nil {
				n = max(1, c.TileSize)
			}
		}
		cell := unitCell(u)
		f.units = append(f.units, image.Rectangle{Min: cell, Max: cell.Add(image.Pt(n, n))})
	}
	return f
}

// of is the footprints of the records of k; none for a kind that takes no
// footprint.
func (f recordFeet) of(k mapedit.Kind) []image.Rectangle {
	switch k {
	case mapedit.KindStructure:
		return f.structures
	case mapedit.KindUnit:
		return f.units
	}
	return nil
}

// footprintOf is the footprint of k's record index on m; empty for a record
// that takes none.
func (s *mapInspectionEdits) footprintOf(m *mapedit.Editor, k mapedit.Kind, index int) image.Rectangle {
	if k != mapedit.KindStructure && k != mapedit.KindUnit {
		return image.Rectangle{}
	}
	view, err := m.Map()
	if err != nil {
		return image.Rectangle{}
	}
	if all := s.inspector.feet(view).of(k); index >= 0 && index < len(all) {
		return all[index]
	}
	return image.Rectangle{}
}

// placementRefusal is a footprint a placement refuses, worded for the
// editor.
type placementRefusal string

func (r placementRefusal) Error() string { return string(r) }

// placedRecord names one record of a kind.
type placedRecord struct {
	kind  mapedit.Kind
	index int
}

// checkPlacement refuses, for an admission that judges the footprint, a
// structure whose footprint, as the world builds it from the installed
// tables, leaves the map, and a structure or unit whose footprint shares a
// cell with another structure's or unit's. was is the record's footprint
// before the edit: a footprint the edit leaves as it was is not judged
// against the others, so a map that already holds an overlap keeps it.
func (s *mapInspectionEdits) checkPlacement(a cellAdmission, k mapedit.Kind, m *mapedit.Editor, index int, was image.Rectangle) error {
	if !a.footprint {
		return nil
	}
	view, err := m.Map()
	if err != nil {
		return err
	}
	return s.placementError(view, s.inspector.feet(view), k, index, was, nil)
}

// placementError is checkPlacement's judgement of k's record index on view,
// whose footprints are feet. A record group holds is not judged against, so
// a group placed together is judged on the settled edit.
func (s *mapInspectionEdits) placementError(view *alm.Map, feet recordFeet, k mapedit.Kind, index int, was image.Rectangle, group map[placedRecord]bool) error {
	all := feet.of(k)
	if index < 0 || index >= len(all) {
		return nil
	}
	r := all[index]
	if k == mapedit.KindStructure && !r.In(image.Rect(0, 0, view.Width, view.Height)) {
		return placementRefusal(fmt.Sprintf(s.inspector.word("editor.placement.outside"), r.Min.X, r.Min.Y, r.Dx(), r.Dy()))
	}
	if r == was {
		return nil
	}
	name := ui.KindUnit
	if k == mapedit.KindStructure {
		name = ui.KindStructure
	}
	for j, o := range all {
		if j != index && !group[placedRecord{k, j}] && r.Overlaps(o) {
			return placementRefusal(fmt.Sprintf(s.inspector.word("editor.placement.overlap"), r.Min.X, r.Min.Y, r.Dx(), r.Dy(), s.recordName(ui.RecordRef{Kind: name, Index: j})))
		}
	}
	return nil
}

// itemCodeBound reports that code is one a map's item record may hold: a word,
// or the code of an own material the table has.
func (x *MapInspector) itemCodeBound(code int64) bool {
	return code > 0 && code <= math.MaxUint32 && int64(mapload.LootCode(alm.LootElement{Code: uint32(code)}, x.table)) == code
}

// checkItem refuses an item code the installed item-name table does not
// name (DIV-3134), or on the second game's tables a code that resolves to no
// Data.bin item row (R2-ENGINE-1513, R2-ASSET-319). With a mod open, a pair the mod's items layer
// allows is named too (modItemPair).
func (x *MapInspector) checkItem(code int64) error {
	t := x.table
	if t == nil {
		return wordErr("editor.err.notables.item", code)
	}
	if code != 0 && !x.itemCodeBound(code) {
		return wordErr("editor.err.noitem", code)
	}
	if _, ok := mapload.ShippedItemName(t, data.ItemCode(code)); ok {
		return nil
	}
	if code > 0 && code <= math.MaxUint16 && itemRowsOf(t, uint16(code)).Resolves(t) {
		return nil
	}
	if code > 0 && code <= math.MaxUint16 && x.modItemPair(data.ItemCode(code)) {
		return nil
	}
	return wordErr("editor.err.noitem", code)
}

func (s *mapInspectionEdits) Undo() (_ *ui.InspectionDocument, said error) {
	s.clearReferenceNote()
	defer s.worded(&said)
	if len(s.undoWorkspace) > 0 {
		return s.travelWorkspace(true)
	}
	if s.workspaceHistory {
		return nil, nil
	}
	return s.modelHistory(true)
}

func (s *mapInspectionEdits) Redo() (_ *ui.InspectionDocument, said error) {
	s.clearReferenceNote()
	defer s.worded(&said)
	if len(s.redoWorkspace) > 0 {
		return s.travelWorkspace(false)
	}
	if s.workspaceHistory {
		return nil, nil
	}
	return s.modelHistory(false)
}

// sameSaveFile reports whether path names own, by name or by the name both
// paths resolve to. Two hard links to one file are two files to a save, which
// replaces the one name it writes.
func sameSaveFile(path, own string) bool {
	if sameSaveName(path, own) {
		return true
	}
	a, errA := hostfile.ResolvePath(path)
	b, errB := hostfile.ResolvePath(own)
	return errA == nil && errB == nil && sameSaveName(a, b)
}

// OwnFile is the host file Save writes over: the map's own file when it is an
// ordinary existing host file outside the open install and both preserved
// installs.
func (s *mapInspectionEdits) OwnFile() (string, bool) {
	src := s.source
	if src == "" || ui.ParseMapSource(src).Kind != ui.SourceHost {
		return "", false
	}
	root := ""
	if s.inspector.archives != nil {
		root = s.inspector.archives.Root
	}
	abs, err := filepath.Abs(src)
	if err != nil || !isMapExt(filepath.Ext(abs), namefold.HostEqual) || !editorOrdinaryFilename(filepath.Base(abs)) {
		return "", false
	}
	parent, err := editorPhysicalDirectory(filepath.Dir(abs))
	_, grant := s.inspector.mapsFolder()
	if err != nil || fenceEditorWrite(root, parent, "Save", grant) != nil {
		return "", false
	}
	if fi, err := os.Lstat(filepath.Join(parent, filepath.Base(abs))); err != nil || !hostfile.IsFile(fi) {
		return "", false
	}
	return abs, true
}

// SaveInPlace writes the model over the map's own file; OwnFile says whether
// there is one. An extended map whose own file is an .alm is written beside
// it as an .almx of the same name (save); an earlier file of that name is kept
// (saveOver). A map of a mod goes into the mod.
func (s *mapInspectionEdits) SaveInPlace() (_ string, said error) {
	defer s.worded(&said)
	return s.settleSave(s.saveInPlace())
}

func (s *mapInspectionEdits) saveInPlace() (string, error) {
	if s.inModHome() {
		return s.saveOverMission(true, true)
	}
	path, ok := s.OwnFile()
	if !ok {
		return "", wordErr("editor.err.nofile")
	}
	if s.savePath(path) == path {
		return s.save(path, true)
	}
	at := s.freeForm(path)
	if at == "" {
		return s.saveOver(path)
	}
	target, err := s.saveOver(at)
	if err == nil {
		s.addSaveNote(fmt.Sprintf(s.inspector.word("editor.save.almx"), filepath.Base(at)))
	}
	return target, err
}

// savePath is the path a save of the map to path writes: an extended map
// under a name that is not .almx goes into an .almx beside it, the one form
// that holds its script and texts whole. A window that is told the script folds
// (SaveFolds) folds it first and keeps the name.
func (s *mapInspectionEdits) savePath(path string) string {
	if formOf(s.model).asksForm || namefold.HostEqual(filepath.Ext(path), extendedMapExt) {
		return path
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + extendedMapExt
}

// startSave drops what the save before this one said.
func (s *mapInspectionEdits) startSave() {
	s.warningLines = nil
	s.saveNote, s.saveProblems, s.unwritten, s.diskKept = "", nil, nil, ""
	s.left, s.leftCopy, s.copied, s.others, s.savedWhole = nil, "", "", nil, false
	s.replaced = ""
}

// save writes the map to a file of its own.
func (s *mapInspectionEdits) save(path string, overwrite bool) (string, error) {
	s.startSave()
	formNote := ""
	if to := s.savePath(path); to != path {
		path, overwrite = to, s.over != nil
		formNote = fmt.Sprintf(s.inspector.word("editor.save.almx"), filepath.Base(path))
	}
	if refusal := originalRefusal(nil, s.model); refusal != nil {
		// The original record holds the script whole; the game runs it only
		// in the extended one.
		s.saveProblems = s.noteProblem(nil, s.checkWords(refusal))
	}
	pageFiles := s.row().pageFiles()
	b, err := s.encodeForSave()
	if err != nil {
		return "", err
	}
	// A map whose own file holds its pages inside is saved with them or not
	// at all: the pages go into the record or into the folder, and a save
	// that can do neither writes nothing. A map whose row keeps no page files
	// has only its names pages beside it; its edited text file goes into the
	// mod holding the map.
	c := mapCompanions{texts: s.sectionsForSave(), own: true}
	kept, tellTexts := false, func(string) {}
	if (pageFiles || s.holdsNames()) && !s.TextsInside() {
		tellTexts = s.outsideTexts()
		_, kept, _, _ = s.sourceTexts()
		var unread error
		c.pages, unread = s.pagesForSave()
		ownFolder := sameSaveName(mapTextFolder(path), mapTextFolder(s.source))
		if unread != nil || !overwrite && ownFolder {
			if err := s.pagesOverFolder(path, &c, overwrite); err != nil && kept {
				return "", s.textsKept(err)
			} else if err != nil {
				s.noteUnwritten(err)
			} else if unread != nil && (s.workspace == nil || !ownFolder) {
				s.noteUnwritten(unread) // the pages it could not read stay behind
			}
		}
	}
	maps, grant := s.inspector.mapsFolder()
	c.labels, c.dialogues = s.labelsForSave(), s.dialogueHeld()
	target, err := s.writeEdited(path, b, &c, overwrite, grant)
	if errors.As(err, new(textUnwritten)) && target != "" {
		s.saveNote, s.unwritten = s.inspector.word("editor.save.eventtext"), err
		s.left, err = append(s.left, ui.LeftPart{UnsavedPart: ui.UnsavedPart{Name: s.inspector.word("editor.saveresult.eventtext")}, Why: s.saveNote}), nil
	} else if errors.As(err, new(labelsUnwritten)) && target != "" {
		s.noteUnwritten(err)
		err = nil
	} else if err != nil {
		if kept {
			return "", s.textsKept(s.inspector.fenceRefusal(err, maps))
		}
		s.noteUnwritten(err)
		target, err = s.writeEdited(path, b, nil, overwrite, grant)
	}
	if err != nil {
		s.saveNote, s.unwritten = "", nil
		return "", s.inspector.fenceRefusal(err, maps)
	}
	if err := checkWritten(target, b); err != nil {
		return "", err
	}
	tellTexts(target)
	if !s.inModHome() {
		s.followFile(target)
	}
	s.saved, s.savedInside = s.model.Bytes(), s.TextsInside()
	s.labelsUnread = s.labelsUnread && overwrite && s.over == nil && c.labels != nil && len(c.labels) == 0
	if s.saveNote == "" {
		s.checkpointPages()
	}
	s.addSaveNote(formNote)
	s.addSaveNote(s.diskKept)
	return target, nil
}

// writeEdited is the one route an edited map takes to a host file: the map
// alone through the fenced writer, or with its companions c when the save
// keeps them. The target of Save As, of Save and of a new map is written here.
func (s *mapInspectionEdits) writeEdited(path string, b []byte, c *mapCompanions, overwrite bool, grants ...*runtimeProfileAccess) (string, error) {
	root := ""
	if s.inspector.archives != nil {
		root = s.inspector.archives.Root
	}
	x := s.inspector
	var copies map[string]string
	var mapWas *hostfile.State
	drop := func() {}
	var beside keptBeside
	switch {
	case s.over != nil:
		k := s.over
		k.wrote = b
		if original, held := k.files[filepath.Base(k.target)]; held {
			mapWas = hostfile.StateOf(original)
		}
		if c != nil && !sameSaveName(mapTextFolder(path), mapTextFolder(s.source)) {
			c.earlier = s.keepEarlierTexts(mapTextFolder(path), c.pages, &editorWorkspaceState{})
			if k.cleared(mod.MapLabelFile(k.target)) {
				c.labelsWas = hostfile.NoFile()
			} else if c.labels == nil {
				c.labels = []byte{}
			}
			c.dialoguesWas = map[string]*hostfile.State{}
			c.dialogues = maps.Clone(c.dialogues)
			for name, data := range c.dialogues {
				if k.cleared(dialogueFile(k.target, name)) {
					c.dialoguesWas[name] = hostfile.NoFile()
				} else if data == nil {
					delete(c.dialogues, name)
				}
			}
		}
	case overwrite:
		var err error
		if copies, mapWas, drop, err = x.keepLooseFile(path, b); err != nil {
			drop()
			return "", err
		}
		if c != nil && sameSaveFile(path, s.source) {
			var saved editorWorkspaceState
			decodeWorkspace(s.savedWorkspace, &saved)
			if err := s.keepLabels(path, c, &beside); err != nil {
				beside.drop()
				drop()
				return "", err
			}
			c.earlier = s.keepEarlierTexts(mapTextFolder(path), c.pages, &saved)
			c.dialogues = changedDialogues(saved.Dialogues, c.dialogues)
			c.dialoguesWas = map[string]*hostfile.State{}
			for _, name := range slices.Sorted(maps.Keys(c.dialogues)) {
				if !mod.ValidDialogueName(name) {
					continue
				}
				file := dialogueFile(path, name)
				kept, was, undo, err := x.keepLooseFile(file, c.dialogues[name], saved.Dialogues[name])
				beside.add(file, kept, undo)
				if err != nil {
					beside.drop()
					drop()
					return "", err
				}
				c.dialoguesWas[name] = was
			}
		}
	default:
		var err error
		if drop, err = s.setTextsAside(path, grants...); err != nil {
			return "", err
		}
	}
	var target string
	var err error
	if c != nil {
		c.mapWas = mapWas
		target, err = writeEditedMapPages(root, s.source, path, b, *c, x.pageLanguage(), overwrite, grants...)
	} else {
		target, err = writeEditedMap(root, s.source, path, b, overwrite, mapWas, grants...)
	}
	s.settleBeside(beside)
	if target == "" {
		for name, copy := range copies {
			if prior, readErr := os.ReadFile(copy); readErr != nil || checkWritten(path, prior) != nil {
				s.tellDisk(x.diskCopyNote(name, copy))
				return "", err
			}
		}
		drop()
		return "", err
	}
	x.noteDisk(target, b)
	if c != nil && c.own && len(c.labels) > 0 && !errors.As(err, new(labelsUnwritten)) {
		x.noteDisk(mod.MapLabelFile(target), c.labels)
	}
	for name, copy := range copies {
		s.tellDisk(x.diskCopyNote(name, copy))
	}
	return target, err
}

// tellDisk adds note to what the save says of another program's versions.
func (s *mapInspectionEdits) tellDisk(note string) {
	if s.diskKept != "" {
		s.diskKept += ". "
	}
	s.diskKept += note
}

// encodeForSave is the model's map bytes, with the pages in the texts record
// when the switch is on. When the model cannot encode the map or the pages
// cannot be read, the answer says so and that the edits are kept; nothing is
// changed.
func (s *mapInspectionEdits) encodeForSave() ([]byte, error) {
	b, err := s.mapBytes(mapSave)
	if err != nil {
		return nil, fmt.Errorf(words.For(s.inspector.menuLanguage()).Text("editor.save.noencode"), err)
	}
	return b, nil
}

// pagesForSave is the page tree a save writes with the map. When a folder of
// it cannot be read it is the pages the editor holds over those the map's own
// file holds inside, with the reason: that folder must keep its other files.
func (s *mapInspectionEdits) pagesForSave() (map[string][]byte, error) {
	unread := s.prepareWorkspace()
	if unread == nil && s.workspace != nil {
		var tree map[string][]byte
		if tree, unread = s.exportPageTree("", nil); unread == nil {
			return tree, nil
		}
	}
	pages, _, _, _ := s.sourceTexts()
	out := maps.Clone(pages)
	if out == nil {
		out = map[string][]byte{}
	}
	if s.workspace != nil {
		for name, b := range s.workspace.ownPages() {
			out[s.inspector.pageLanguage()+"/"+name] = b
		}
	}
	return out, unread
}

// pagesOverFolder writes the pages of c one by one over the texts folder of
// the map at path, outside a mod, and leaves none in c: writeEditedMapPages
// swaps that folder whole, which would drop the files pagesForSave could not
// read. A folder that is not there, or lies in a mod, stays with that writer.
// A page another program changed is kept as a copy, or left where the editor
// holds no change of it.
func (s *mapInspectionEdits) pagesOverFolder(path string, c *mapCompanions, overwrite bool) error {
	root := ""
	if s.inspector.archives != nil {
		root = s.inspector.archives.Root
	}
	_, grant := s.inspector.mapsFolder()
	_, target, err := editedMapTarget(root, s.source, path, overwrite, grant)
	if err != nil {
		return nil // the map's own write names it
	}
	folder := mapTextFolder(target)
	if _, inMod := modFolderOf(target); inMod || !isDirectory(folder) {
		return nil
	}
	pages := c.pages
	c.pages = nil
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	if overwrite && s.workspace != nil && sameSaveFile(target, s.source) {
		s.removedPages(&saved, func(local string, was []byte) {
			if checkWritten(filepath.Join(folder, filepath.FromSlash(local)), was) == nil {
				pages[local] = nil
			}
		})
	}
	return s.writePagesOver(folder, pages, &saved, grant)
}

// setTextsAside renames a texts folder that lies where a map new at path keeps
// its own and belongs to another map: its pages neither become the new map's
// nor are lost, and the save's note names the folder's new name. drop puts it
// back when the save then fails.
func (s *mapInspectionEdits) setTextsAside(path string, grants ...*runtimeProfileAccess) (drop func(), err error) {
	drop = func() {}
	root := ""
	if s.inspector.archives != nil {
		root = s.inspector.archives.Root
	}
	_, target, err := editedMapTarget(root, s.source, path, false, grants...)
	if err != nil {
		return drop, nil // the map's own write names it
	}
	folder := mapTextFolder(target)
	if _, err := os.Lstat(folder); err != nil || sameSaveName(folder, mapTextFolder(s.source)) {
		return drop, nil
	}
	aside := freeAside(folder)
	if err := moveTextsFolder(folder, aside); err != nil {
		return drop, err
	}
	s.tellDisk(fmt.Sprintf(s.inspector.word("editor.save.textsaside"), folder, aside))
	return func() {
		_ = moveTextsFolder(aside, folder)
		s.diskKept = ""
	}, nil
}

func isDirectory(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// noteUnwritten records that the pages were not written, and why.
func (s *mapInspectionEdits) noteUnwritten(err error) {
	s.unwritten = err
	t := words.For(s.inspector.menuLanguage())
	format, part := t.Text("editor.save.pages"), t.Text("editor.saveresult.pages")
	if errors.As(err, new(labelsUnwritten)) {
		format, part = t.Text("editor.save.labels"), t.Text("editor.saveresult.labels")
	}
	s.leaveOut(ui.LeftPart{UnsavedPart: ui.UnsavedPart{Name: part}}, err)
	if s.saveNote != "" {
		return
	}
	s.saveNote = fmt.Sprintf(format, err)
}

// mapOutputDirectory is the physical folder a map save of abs writes into.
// A save creates no folder, so a missing one is named as missing.
func mapOutputDirectory(abs string) (string, error) {
	dir := filepath.Dir(abs)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return "", wordErr("editor.err.nofolder", dir)
	}
	parent, err := editorPhysicalDirectory(dir)
	if err != nil {
		return "", wordCause(err, "editor.err.outputdir", dir)
	}
	return parent, nil
}

// editedMapTarget validates an edited map's path against its fences and
// returns the resolved folder and file it is written to.
func editedMapTarget(root, source, path string, overwrite bool, grants ...*runtimeProfileAccess) (parent, target string, err error) {
	if strings.TrimSpace(path) == "" || !isMapExt(filepath.Ext(path), namefold.HostEqual) {
		return "", "", wordErr("editor.err.saveas.path")
	}
	// Require a resolvable existing parent. Unlike the shared save-directory
	// helper, an ambiguous reparse point fails closed for this explicit writer.
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	base := filepath.Base(abs)
	if !editorOrdinaryFilename(base) {
		return "", "", wordErr("editor.err.saveas.name")
	}
	parent, err = mapOutputDirectory(abs)
	if err != nil {
		return "", "", err
	}
	target = filepath.Join(parent, base)
	if err := fenceEditorWrite(root, parent, "Save As", grants...); err != nil {
		return "", "", err
	}
	return parent, target, nil
}

// fenceEditorWrite refuses a map write into the resolved directory parent
// when it lies in the install at root or in a preserved pair beside it.
func fenceEditorWrite(root, parent, verb string, grants ...*runtimeProfileAccess) error {
	if admittedByGrant(parent, grants) {
		return nil
	}
	roots := []string{root}
	if root != "" {
		resolvedRoot, err := editorPhysicalDirectory(root)
		if err != nil {
			return wordCause(err, "editor.err.installdir", root)
		}
		// A preserved pair is fenced explicitly, independently of the selected
		// language and of whether its archives are presently readable.
		roots = append(roots, preservedPairRoots(resolvedRoot)...)
	}
	if err := refuseOriginalWriteTargets(parent, roots); err != nil {
		return &editorFenceError{verb: verb, folder: parent, cause: err}
	}
	return nil
}

// admittedByGrant reports whether one of grants admits writes in the folder
// dir: the one exception every writer the install fence refuses may ask.
func admittedByGrant(dir string, grants []*runtimeProfileAccess) bool {
	for _, grant := range grants {
		if allowed, err := grant.allows(dir); err == nil && allowed {
			return true
		}
	}
	return false
}

// editorFenceError is a refusal of fenceEditorWrite: the folder refused and
// the fence's own answer.
type editorFenceError struct {
	verb, folder string
	cause        error
}

func (e *editorFenceError) Error() string { return e.verb + ": " + e.cause.Error() }
func (e *editorFenceError) Unwrap() error { return e.cause }

// fenceRefusal answers err in the editor's language when the install fence
// refused the folder, naming the folder and the maps folder to save in; any
// other error is answered as it is.
func (x *MapInspector) fenceRefusal(err error, maps string) error {
	var fence *editorFenceError
	if !errors.As(err, &fence) || !errors.Is(fence.cause, errWriteUnderInstall) {
		return err
	}
	t := words.For(x.menuLanguage())
	if maps == "" {
		return fmt.Errorf(t.Text("editor.save.fenced.plain"), fence.folder)
	}
	return fmt.Errorf(t.Text("editor.save.fenced"), fence.folder, maps)
}

// editorMapsFolder is the folder of the player profile the map editor saves
// maps in, beside the profile's saves.
const editorMapsFolder = "maps"

// mapsFolder is the editor's maps folder, made when absent, and the grant that
// admits writes beneath it when the profile sits inside the install. It
// answers none when the editor has no player profile.
func (x *MapInspector) mapsFolder() (string, *runtimeProfileAccess) {
	return x.profileFolder(editorMapsFolder)
}

// MapsFolder is the folder of the player profile the editor saves maps in,
// where the Open window starts; empty when the editor has no player profile.
func (x *MapInspector) MapsFolder() string {
	dir, _ := x.mapsFolder()
	return dir
}

// SaveFolder is the folder the Save As window starts in: the folder of the
// map's own host file when the editor may write there, else the maps folder.
func (s *mapInspectionEdits) SaveFolder() string {
	maps, grant := s.inspector.mapsFolder()
	src := s.source
	if src != "" && ui.ParseMapSource(src).Kind == ui.SourceHost {
		root := ""
		if s.inspector.archives != nil {
			root = s.inspector.archives.Root
		}
		if abs, err := filepath.Abs(src); err == nil {
			if parent, err := editorPhysicalDirectory(filepath.Dir(abs)); err == nil && fenceEditorWrite(root, parent, "Save", grant) == nil {
				return parent
			}
		}
	}
	return maps
}

func editorOrdinaryFilename(name string) bool {
	if !filepath.IsLocal(name) || strings.Contains(name, ":") {
		return false
	}
	return !namefold.WindowsReserved(name)
}

// preservedPairRoots are the sibling installs, one per locale code, of an
// install kept under a gameversions directory; none for any other root.
func preservedPairRoots(resolvedRoot string) []string {
	parent := filepath.Dir(resolvedRoot)
	if !namefold.HostEqual(filepath.Base(parent), "gameversions") {
		return nil
	}
	var roots []string
	for _, l := range locale.All() {
		roots = append(roots, filepath.Join(parent, l.Code))
	}
	return roots
}

// checkScriptReference refuses a script target the map does not hold: a
// Target_Unit below the hero band no placed unit carries, a Target_Structure
// no structure is keyed by (mapload.StructureKey), or a Target_Group no unit
// holds (ALM-TRIG-046). A binding is a cell spell's object id: the hero band
// is not exempt. A Player's group names a Player below the game's width
// (limits).
func checkScriptReference(check mapedit.FieldCheck, limits scriptprofile.Profile, m *alm.Map, value int64, binding ...bool) error {
	bind := len(binding) > 0 && binding[0]
	matches := scriptReferenceCount(check, m, value)
	switch check {
	case mapedit.CheckScriptUnit:
		if value >= scriptHeroBand && !bind || matches == 1 {
			return nil
		}
		if matches == 0 {
			return wordErr("editor.err.nounitid", value)
		}
		return wordErr("editor.err.manyunitid", value, matches)
	case mapedit.CheckScriptStructure:
		if matches == 1 {
			return nil
		}
		if matches == 0 {
			return wordErr("editor.err.nostructid", value)
		}
		return wordErr("editor.err.manystructid", value, matches)
	}
	if matches > 0 || value == int64(scriptprofile.PartyHeroesGroup) {
		return nil
	}
	if value > 0 && value <= 0xffffffff {
		if player, ok := limits.PlayerGroupOf(uint32(value)); ok {
			return rosterSlotError(m, player)
		}
	}
	return wordErr("editor.err.nogroup", value)
}

// scriptReferenceCount is the number of the map's objects value names.
func scriptReferenceCount(check mapedit.FieldCheck, m *alm.Map, value int64) int {
	matches := 0
	switch check {
	case mapedit.CheckScriptUnit:
		for _, u := range m.Units {
			if int64(u.UnitID) == value {
				matches++
			}
		}
	case mapedit.CheckScriptStructure:
		for _, o := range m.Objects {
			if int64(mapload.StructureKey(o)) == value {
				matches++
			}
		}
	default:
		for _, u := range m.Units {
			if int64(u.GroupID) == value {
				matches++
			}
		}
	}
	return matches
}

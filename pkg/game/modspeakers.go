package game

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// speakerPictureSize is the size of a mod speaker record's picture: the
// message window's face pane, so the picture is drawn whole and the pane
// cuts nothing.
func speakerPictureSize() image.Point { return ui.NoticeFaceWindow(0, 0).Size() }

// speakerLayer turns merged mod records into the catalog's layer, each name in
// the install's own byte alphabet. A record bound to a unit carries the unit
// and, by choice, a picture. A refusal names the mod, the file and the line.
func speakerLayer(records []mod.Speaker, selector int) ([]data.NPCLayerRecord, error) {
	var layer []data.NPCLayerRecord
	for _, r := range records {
		face := data.NPCFace{Kind: data.NPCModPicture, HasWindow: true}
		entry := data.NPCEntry{ID: r.ID, Section: fmt.Sprintf("npc%d", r.ID), Mod: r.Mod, Map: r.Map, Unit: r.Unit, Bound: r.Bound, BoundMod: r.BoundMod, Figure: r.Figure}
		if r.Bound {
			face.Unit = entry.BoundUnit()
		}
		if len(r.PictureBytes) != 0 || !r.Bound {
			pic, err := modPictureRGBA(r.PictureBytes, speakerPictureRule())
			if err != nil {
				return nil, r.Errorf("picture", "%v", err)
			}
			face.Picture = pic
		}
		name, err := encodeSaveLabel(r.Name, selector)
		if err != nil {
			return nil, r.Errorf("name", "the name %q cannot be drawn by this install: %v", r.Name, err)
		}
		entry.Name = name
		layer = append(layer, data.NPCLayerRecord{NPCEntry: entry, Face: face})
	}
	return layer, nil
}

// speakerSourceLayer is the catalog layer of one speaker source, the mods'
// merged records or the map's own rows made records: declared, the records the
// source's files hold, pass the figure check, then records become the layer.
// A map's row holds no figure, so the check passes it.
func speakerSourceLayer(declared, records []mod.Speaker, selector int) ([]data.NPCLayerRecord, error) {
	if err := checkSpeakerFigures(declared); err != nil {
		return nil, err
	}
	return speakerLayer(records, selector)
}

// setModSpeakers lays the mods' speaker records over the table's one NPC
// catalog and rebuilds the speaker table from it, so every reader of a
// speaker sees them.
func (f *FrontEnd) setModSpeakers(d mod.SpeakerData) ([]mod.Override, error) {
	records, overrides, err := mod.MergeSpeakers(d)
	if err != nil {
		return nil, err
	}
	layer, err := speakerSourceLayer(d.Speakers, records, f.textSelector())
	if err != nil {
		return nil, err
	}
	f.Table.NPCCatalog = f.Table.NPCCatalog.WithLayer(layer)
	f.NPCFaces = speakerFaces(f.Table)
	return overrides, nil
}

// checkSpeakerFigures refuses a record of a mod's file whose figure is a
// sheet the first game's tavern does not load, naming the mod, the file and
// the figure's line. A loaded sheet the install lacks draws the cell's
// ground alone, as for the install's own talkers (DIV-1408).
func checkSpeakerFigures(records []mod.Speaker) error {
	sheets := tavernSheets(ROM1TownDescription())
	for _, r := range records {
		fig, _ := mod.ParseTavernFigure(r.Figure)
		if r.Off || r.Figure == "" || slices.Contains(sheets, fig) {
			continue
		}
		names := make([]string, len(sheets))
		for k, s := range sheets {
			names[k] = s.String()
		}
		return r.Errorf("figure", "figure %s is not a sheet the tavern draws; it draws %s", r.Figure, strings.Join(names, ", "))
	}
	return nil
}

// checkRowSpeakers refuses a talk row of towns that names a speaker
// record no loaded mod holds in catalog, naming the row's mod, file and the
// speaker's line. The speakers kind applies after the towns, so it judges
// the rows.
func checkRowSpeakers(towns mod.TownData, catalog *data.NPCCatalog) error {
	for _, r := range towns.Offers {
		src, stated := speakerLine(r)
		if !stated {
			continue
		}
		if e, ok := catalog.Entry(int32(r.Row.Speaker)); !ok || e.Mod == "" {
			return src.Errorf("%s row %v: speaker %d is not a speaker record of a loaded mod (%s)", r.Table, r.Key(), r.Row.Speaker, mod.SpeakersFile)
		}
	}
	return nil
}

// speakerLine is where talk row r names its speaker; false for a row that
// names none or is off.
func speakerLine(r mod.OfferRecord) (mod.Source, bool) {
	at := slices.IndexFunc(r.Fields, func(f mod.PatchField) bool { return f.Name == "speaker" })
	if r.Off || at < 0 {
		return mod.Source{}, false
	}
	src := r.Source
	src.Line = r.Fields[at].Line
	return src, true
}

// speakerMapKey is the map's path in the mod the editor saves into, when the
// open map lives in that mod.
func (s *mapInspectionEdits) speakerMapKey() (string, bool) {
	m := s.inspector.mod
	if m == nil {
		return "", false
	}
	e, ok := m.entryFor(s.source)
	return e.Map, ok
}

// speakerUnitID is the script number a speaker record binds placement unit
// of the open map by. A unit whose number is 0 or held by another unit of the
// map has no number that names it alone, and is refused.
func (s *mapInspectionEdits) speakerUnitID(unit int) (uint16, error) {
	m, err := s.model.Map()
	if err != nil {
		return 0, err
	}
	if unit < 0 || unit >= len(m.Units) {
		return 0, s.inspector.inLanguage(wordErr("editor.speaker.err.nounit", unit))
	}
	x, id := s.inspector, m.Units[unit].UnitID
	if id == 0 {
		return 0, errors.New(x.word("editor.speaker.bind.noid"))
	}
	for i, u := range m.Units {
		if i != unit && u.UnitID == id {
			return 0, fmt.Errorf(x.word("editor.speaker.bind.shared"), id)
		}
	}
	return id, nil
}

// speakerUnitNumber is the script number a record bound to placement unit
// takes: the unit's own when it holds one alone, else the number a speaker
// write gives it (renumber), which no other unit and no script target holds. A
// unit sharing its number with a stock of its own is refused: renumbering it
// would cut the stock from it.
func (s *mapInspectionEdits) speakerUnitNumber(unit int) (id uint16, renumber bool, err error) {
	if id, err = s.speakerUnitID(unit); err == nil {
		return id, false, nil
	}
	m, mapErr := s.model.Map()
	if mapErr != nil || unit < 0 || unit >= len(m.Units) {
		return 0, false, err
	}
	if m.Units[unit].UnitID != 0 {
		if _, stockErr := s.model.UnitStock(unit, true); stockErr != nil {
			return 0, false, err
		}
	}
	next := s.model.Clone()
	if id, mapErr = next.NumberUnit(unit); mapErr != nil {
		return 0, false, mapErr
	}
	return id, true, nil
}

// SpeakerBindRefusal says why a speaker record cannot be bound to placement
// unit, nil when it can.
func (s *mapInspectionEdits) SpeakerBindRefusal(unit int) (said error) {
	defer s.worded(&said)
	_, _, err := s.speakerUnitNumber(unit)
	return err
}

// speakerCatalog is the install's catalog with the open map's speakers
// record laid over it, as a mission on the map reads it.
func (s *mapInspectionEdits) speakerCatalog() *data.NPCCatalog {
	var rows []alm.MapSpeaker
	if s.model != nil {
		rows, _ = s.model.MapSpeakers()
	}
	return mapSpeakerCatalog(s.inspector.table, rows, s.inspector.textSelector())
}

// modSpeakerLayer is the open mod's speaker records as a catalog layer,
// each record's picture read from the project's drafts; none when no mod
// folder is open with a workspace.
func (s *mapInspectionEdits) modSpeakerLayer() []data.NPCLayerRecord {
	x := s.inspector
	if x == nil || x.mod == nil || x.mod.packed || s.workspace == nil || s.workspace.Project == nil {
		return nil
	}
	records := s.modSpeakerRecords()
	if len(records) == 0 {
		return nil
	}
	layer, err := speakerSourceLayer(records, records, x.textSelector())
	if err != nil {
		return nil
	}
	return layer
}

// speakerLabel is speaker id's label as the message popup builds it, read
// over the open map's own speakers record too; false when no record holds id.
func (s *mapInspectionEdits) speakerLabel(id int64) (string, bool) {
	roles := s.row().heroRoles
	if alm.InMapSpeakerBand(id) || id >= int64(mod.FirstModSpeaker) {
		if e, ok := s.speakerCatalog().Entry(int32(id)); ok {
			return s.inspector.npcName(e, roles), true
		}
		for _, r := range s.modSpeakerLayer() {
			if int64(r.ID) == id {
				return s.inspector.npcName(r.NPCEntry, roles), true
			}
		}
	}
	return s.inspector.speakerLabel(roles, id)
}

// boundSpeaker is the record bound to placement unit of the open map, the
// map's own or a mod's, by the unit's script number. A unit with no number
// of its own answers none.
func (s *mapInspectionEdits) boundSpeaker(unit int) (int64, bool) {
	here := s.speakerHere()
	id, err := s.speakerUnitID(unit)
	if err != nil {
		return 0, false
	}
	for _, e := range s.speakerCatalog().Records() {
		if e.Bound && e.Unit == int32(id) && here.holds(e.BoundUnit()) {
			return int64(e.ID), true
		}
	}
	return 0, false
}

// speakerMissOffersRecord reports whether a unit the pick answers with miss
// stands at mission start where a dialogue can show it though no record of
// the list shows it: no record fits it, another unit is shown first, or no
// record carries its picture. Its record is a row of the map's own speakers
// record, which any map holds. A unit a record of the list shows takes that
// record, which the original shows too.
func speakerMissOffersRecord(miss ui.SpeakerMiss) bool {
	switch miss.Cause {
	case ui.SpeakerNoFit, ui.SpeakerNotFirst, ui.SpeakerNoPicture:
		return true
	}
	return false
}

// CanAddSpeaker reports whether make speaker can write a record for
// placement unit, which the pick answers with miss. It cannot for a unit a
// record is bound to already.
func (s *mapInspectionEdits) CanAddSpeaker(unit int, miss ui.SpeakerMiss) bool {
	if _, own := s.boundSpeaker(unit); own {
		return false
	}
	return speakerMissOffersRecord(miss)
}

// AddSpeaker adds a bound record and the face at host path picture to the
// project draft in one undo. The picture is drawn only where no picture of
// the unit is composed; make speaker writes no picture (AddUnitSpeaker).
func (s *mapInspectionEdits) AddSpeaker(unit int, name, picture string) (_ int64, said error) {
	defer s.referenceEdit(&said)()
	defer s.worded(&said)
	return s.writeSpeaker(unit, name, func(file string) (string, []byte, error) {
		return s.modAssetDraft(speakerAssets, picture, file, noSlot)
	})
}

// AddUnitSpeaker is make speaker: a record bound to placement unit, named
// name or, for an empty name, by the unit's own label. It holds no picture:
// the dialogue shows the unit itself.
func (s *mapInspectionEdits) AddUnitSpeaker(unit int, name string) (_ int64, said error) {
	defer s.referenceEdit(&said)()
	defer s.worded(&said)
	if _, err := s.unitSpeakerLook(unit); err != nil {
		return 0, err
	}
	if name == "" {
		sp := s.missionStart()
		name = s.inspector.unitText(sp.m.Units[sp.placed[unit]], s.mission())
	}
	return s.writeSpeaker(unit, name, nil)
}

// UnitSpeakerRecord is the record that shows placement unit itself: the
// record bound to it, or one make speaker writes for it.
func (s *mapInspectionEdits) UnitSpeakerRecord(unit int) (_ int64, _ bool, said error) {
	s.clearReferenceNote()
	defer s.worded(&said)
	if id, ok := s.boundSpeaker(unit); ok {
		return id, false, nil
	}
	id, err := s.AddUnitSpeaker(unit, "")
	return id, err == nil, err
}

// UnitSpeakerChoice is the speaker that shows placement unit itself, as a
// choice of the speaker list: the record bound to it, or the row of the map's
// speakers record UnitSpeakerRecord writes for it, named by the unit's label,
// with the first number free of the record's rows and of held. Nothing is
// written; the refusal is AddUnitSpeaker's.
func (s *mapInspectionEdits) UnitSpeakerChoice(unit int, held []int64) (_ ui.InspectionChoice, said error) {
	defer s.worded(&said)
	x := s.inspector
	if id, ok := s.boundSpeaker(unit); ok {
		label, _ := s.speakerLabel(id)
		return x.textChoice(id, fmt.Sprintf("%d: %s", id, label)), nil
	}
	if _, err := s.unitSpeakerLook(unit); err != nil {
		return ui.InspectionChoice{}, err
	}
	if _, _, err := s.speakerUnitNumber(unit); err != nil {
		return ui.InspectionChoice{}, err
	}
	rows, err := s.model.MapSpeakers()
	if err != nil {
		return ui.InspectionChoice{}, err
	}
	for _, n := range held {
		rows = append(rows, alm.MapSpeaker{Number: int32(n)})
	}
	number, err := s.freeMapSpeaker(rows)
	if err != nil {
		return ui.InspectionChoice{}, err
	}
	sp := s.missionStart()
	name := x.unitText(sp.m.Units[sp.placed[unit]], s.mission())
	return x.textChoice(int64(number), fmt.Sprintf("%d: %s", number, name)), nil
}

// Map speakers share their band with the numbers still used in local texts.
func (s *mapInspectionEdits) freeMapSpeaker(rows []alm.MapSpeaker) (int32, error) {
	if s.workspace != nil {
		refs := modRefs{s: s, w: s.workspace}
		uses, unread := refs.unitSpeakers()
		rows = slices.Clip(rows)
		for id := range uses {
			if alm.InMapSpeakerBand(int64(id)) {
				rows = append(rows, alm.MapSpeaker{Number: int32(id)})
			}
		}
		if s.pendingRefs != nil && len(unread) != 0 {
			s.warnReferences(&s.pendingRefs.speakers, s.inspector.word("editor.refs.addspeaker"), unread)
		}
	}
	n, ok := alm.FreeMapSpeaker(rows)
	if !ok {
		return 0, s.inspector.inLanguage(wordErr("editor.speaker.err.numbers", alm.FirstMapSpeaker, alm.LastMapSpeaker))
	}
	return n, nil
}

// OneStep runs write, whose writes may each be a step of the edit history,
// and leaves them one step: the records a message write makes for its unit
// speakers go with it. A write that fails leaves none of its steps.
func (s *mapInspectionEdits) OneStep(write func() error) (said error) {
	defer s.referenceEdit(&said)()
	defer s.worded(&said)
	mark, redo := s.undoMark(), s.redoWorkspace
	if err := write(); err != nil {
		for s.undoMark() > mark && len(s.undoWorkspace) > 0 {
			if _, undoErr := s.travelWorkspace(true); undoErr != nil {
				break
			}
		}
		s.redoWorkspace = redo
		return err
	}
	s.joinUndo(mark, mark+1)
	return nil
}

// unitSpeakerLook is the picture a record made of placement unit shows at
// mission start: the picture the unit window shows the unit in (a person's
// figure; a creature's info picture). A unit is made a speaker unless a
// record is bound to it already or the game shows no dialogue of it: it is
// withdrawn at the border, makes no unit, starts down, or is made from the
// starting hero.
func (s *mapInspectionEdits) unitSpeakerLook(unit int) (*image.RGBA, error) {
	x := s.inspector
	if _, own := s.boundSpeaker(unit); own {
		return nil, x.inLanguage(wordErr("editor.speaker.err.shown"))
	}
	_, miss := s.unitSpeaker(unit)
	switch miss.Cause {
	case ui.SpeakerNoFit, ui.SpeakerNotFirst, ui.SpeakerNoPicture, ui.SpeakerShown:
	default:
		return nil, x.inLanguage(wordErr("editor.speaker.err.nolook", ui.SpeakerMissText(x.word, &miss, "")))
	}
	var face *image.RGBA
	if _, _, view, err := s.UnitSettings(unit, nil); err == nil && view != nil {
		face = view.Doll
	}
	if face == nil {
		sp := s.missionStart()
		if e, ok := sp.world.Entity(sim.EntityID(sp.placed[unit])); ok && !data.ComposesFigure(e.Class) {
			r := s.speakerResolver(sp)
			face = infoPortrait(r.src, r.units, e.Class, sp.tiers[e.ID], r.portraits)
		}
	}
	if face == nil {
		return nil, x.inLanguage(wordErr("editor.speaker.err.nopicture"))
	}
	return face, nil
}

// writeSpeaker is the one writer of a bound speaker record: the record named
// name for placement unit, in one step. Where it writes is the data's: a nil
// picture writes a row of the map's own speakers record, which shows the unit
// itself and needs no mod; else picture answers the face for the file name it
// is to take, and the record and its face go to the project draft of the mod
// the map lives in.
func (s *mapInspectionEdits) writeSpeaker(unit int, name string, picture func(file string) (string, []byte, error)) (int64, error) {
	x := s.inspector
	key := ""
	if picture != nil {
		if !s.inModHome() {
			return 0, x.inLanguage(wordErr("editor.speaker.err.nomod"))
		}
		if err := s.writableMod(); err != nil {
			return 0, err
		}
		k, ok := s.speakerMapKey()
		if !ok || x.mod.packed {
			return 0, x.inLanguage(wordErr("editor.speaker.err.nomod"))
		}
		if refusal := x.modContextRefusal(); refusal != "" {
			return 0, errors.New(refusal)
		}
		key = k
	}
	if name == "" {
		return 0, x.inLanguage(wordErr("editor.speaker.add.noname"))
	}
	if _, err := encodeSaveLabel(name, x.textSelector()); err != nil {
		return 0, x.inLanguage(wordErr("editor.speaker.err.undrawable", name))
	}
	unitID, renumber, err := s.speakerUnitNumber(unit)
	if err != nil {
		return 0, err
	}
	if picture == nil {
		return s.writeMapSpeaker(unit, name, unitID, renumber)
	}
	return s.writeModSpeaker(unit, name, key, unitID, renumber, picture)
}

// writeMapSpeaker is writeSpeaker's map source: a row of the open map's own
// speakers record, written with the unit's new number in one step.
func (s *mapInspectionEdits) writeMapSpeaker(unit int, name string, unitID uint16, renumber bool) (int64, error) {
	// The unit's new number and the row that names it are one step.
	row := alm.MapSpeaker{Unit: unitID, Name: name}
	_, err := s.change(func(m *mapedit.Editor) (bool, error) {
		if renumber {
			var err error
			if row.Unit, err = m.NumberUnit(unit); err != nil {
				return false, err
			}
		}
		rows, err := m.MapSpeakers()
		if err != nil {
			return false, err
		}
		if row.Number, err = s.freeMapSpeaker(rows); err != nil {
			return false, err
		}
		at, _ := slices.BinarySearchFunc(rows, row.Unit, func(r alm.MapSpeaker, u uint16) int { return cmp.Compare(r.Unit, u) })
		return true, m.SetMapSpeakers(slices.Insert(rows, at, row))
	})
	if err != nil {
		return 0, err
	}
	return int64(row.Number), nil
}

// writeModSpeaker is writeSpeaker's mod source: a record and its face in the
// project draft of the mod the map lives in, in one undo step.
func (s *mapInspectionEdits) writeModSpeaker(unit int, name, key string, unitID uint16, renumber bool, picture func(file string) (string, []byte, error)) (int64, error) {
	x := s.inspector
	m := x.mod
	id, err := s.freeSpeakerNumber()
	if err != nil {
		return 0, err
	}
	im, err := s.speakerAddImport(id, name, func(r *mod.Speaker) { r.Bind(key, int32(unitID)) }, picture)
	if err != nil {
		return 0, err
	}
	im.own = true
	write := func(w *editorWorkspaceState) error {
		if err := w.openProject(m); err != nil {
			return err
		}
		_, _, err := s.importModFiles(w, im, false, nil)
		return err
	}
	if !renumber {
		_, err = s.changeWorkspace(write)
	} else {
		// The unit's new number and the record that names it are one undo
		// step: the record never binds a number the map does not hold.
		oldMod := x.mod
		_, err = s.change(func(m *mapedit.Editor) (bool, error) {
			if _, err := m.NumberUnit(unit); err != nil {
				return false, err
			}
			w, err := s.stage.workspace()
			if err != nil {
				return false, err
			}
			if err := write(w); err != nil {
				return false, err
			}
			if !bytes.Equal(s.workspace.contextDraft(), w.contextDraft()) {
				if err := s.draftModContext(w); err != nil {
					return false, err
				}
			}
			return true, nil
		})
		if err != nil {
			x.setEditorMod(oldMod)
		}
	}
	if err != nil {
		return 0, err
	}
	return int64(id), nil
}

// speakerDraftFiles is the project's drafts with picture's data drafted
// over them, as the speakers reader asks a picture.
func speakerDraftFiles(w *editorWorkspaceState, picture string, data []byte) func(string) ([]byte, bool) {
	files := map[string][]byte{}
	if w != nil && w.Project != nil {
		for name, b := range w.Project.Files {
			files[name] = b
		}
	}
	files[picture] = data
	return projectView(nil, files).Draft
}

func (s *mapInspectionEdits) draftSpeakersFile() ([]byte, error) {
	if w := s.workspace; w != nil && w.Project != nil {
		if b, ok := projectView(nil, w.Project.Files).Draft(mod.SpeakersFile); ok {
			return b, nil
		}
	}
	return s.inspector.mod.speakersFile()
}

// speakerAssets is the folder under assets that holds the speakers' faces.
const speakerAssets = "speakers"

// speakerPictureFile is the path in the mod of the picture record id's add
// imports.
func speakerPictureFile(id int32) string {
	return fmt.Sprintf("%s/%s/%d.png", mod.AssetsFolder, speakerAssets, id)
}

// speakersFile is the text of the mod's speakers file, nil when it holds none.
func (m *editorMod) speakersFile() ([]byte, error) { return modSpeakersFile(m.dir) }

// modSpeakersFile is the text of the speakers file of the mod at dir, a
// folder or a packed file, nil when it holds none.
func modSpeakersFile(dir string) ([]byte, error) { return modDataFile(dir, mod.SpeakersFile) }

// modDataFile is the text of data file name of the mod at dir, a folder or
// a packed file, nil when it holds none.
func modDataFile(dir, name string) ([]byte, error) {
	t, err := mod.OpenTree(dir)
	if err != nil {
		return nil, err
	}
	if st, err := t.Stat(name); err != nil || st.IsDir() {
		return nil, nil
	}
	b, _, err := t.ReadInside(name)
	return b, err
}

// speakerNumberStart is where the number of a new record of the mod id is
// looked for from.
func speakerNumberStart(id string) int32 {
	return int32(modNumberStart(id, mod.FirstModSpeaker, mod.LastModSpeaker))
}

// modNumberStart is where a free number of the mod id from first to last is
// looked for from: a stable hash of the id into the band, so two mods made
// apart start at different numbers.
func modNumberStart(id string, first, last int) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return first + int(h.Sum32()%uint32(last-first+1))
}

// Only an add needs to check the project and the neighbouring rosters.
func (s *mapInspectionEdits) freeSpeakerNumber() (_ int32, said error) {
	defer s.referenceEdit(&said)()
	if err := s.prepareWorkspace(); err != nil {
		return 0, err
	}
	x := s.inspector
	held, pictures, unread, err := s.references(s.workspace).forChange().speakerNumbers()
	if err != nil {
		return 0, err
	}
	if len(unread) != 0 {
		s.warnReferences(&s.pendingRefs.speakers, x.word("editor.refs.addspeaker"), unread)
	}
	if x.table != nil {
		for _, e := range x.table.NPCCatalog.Records() {
			held[e.ID] = true
		}
	}
	span := int32(mod.LastModSpeaker - mod.FirstModSpeaker + 1)
	offset := speakerNumberStart(x.mod.id) - mod.FirstModSpeaker
	for i := int32(0); i < span; i++ {
		id := mod.FirstModSpeaker + (offset+i)%span
		if !held[id] && !pictures[speakerPictureFile(id)] {
			return id, nil
		}
	}
	return 0, x.inLanguage(wordErr("editor.speaker.err.numbers", mod.FirstModSpeaker, mod.LastModSpeaker))
}

// carryModSpeakers puts the speaker records of the mod the open map lives in
// on the test mission, so a test play shows them.
func (s *mapInspectionEdits) carryModSpeakers(m *mod.Mission) error {
	x := s.inspector
	if x.mod == nil {
		return nil
	}
	src, err := s.draftSpeakersFile()
	if err != nil || src == nil {
		return err
	}
	d, err := mod.ReadSpeakers(x.mod.id, x.mod.dir, mod.SpeakersFile, src, speakerDraftFiles(s.workspace, "", nil))
	if err != nil {
		return x.libraryRefusal(err)
	}
	if m.Carried == nil {
		m.Carried = map[string][]byte{}
	}
	m.Carried[mod.SpeakersFile] = src
	for _, r := range d.Speakers {
		if r.Picture != "" {
			m.Carried[r.Picture] = r.PictureBytes
		}
	}
	return nil
}

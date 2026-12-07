package game

import (
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/draw"
	"image/png"
	"path"
	"path/filepath"

	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// speakerPictureSize is the size of a mod speaker record's picture: the
// message window's face pane, so the picture is drawn whole and the pane
// cuts nothing.
func speakerPictureSize() image.Point { return ui.NoticeFaceWindow(0, 0).Size() }

// decodeSpeakerPicture is the face a mod's PNG gives, refused unless it is a
// PNG of the pane's size.
func decodeSpeakerPicture(b []byte) (*image.RGBA, error) {
	return decodeFixedPicture(b, speakerPictureSize(), wordRef("editor.speaker.err.size"))
}

// decodeFixedPicture is a mod's PNG of exactly want pixels; sizeWord is the
// refusal of another size, given the size it is and the size it must be.
func decodeFixedPicture(b []byte, want image.Point, sizeWord wordRef) (*image.RGBA, error) {
	decoded, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, wordErr("editor.speaker.err.notpng")
	}
	if got := decoded.Bounds().Size(); got != want {
		return nil, wordErr(string(sizeWord), got.X, got.Y, want.X, want.Y)
	}
	out := image.NewRGBA(image.Rect(0, 0, want.X, want.Y))
	draw.Draw(out, out.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return out, nil
}

// speakerLayer turns merged mod records into the catalog's layer, each name in
// the install's own byte alphabet. A refusal names the mod, the file and the
// line.
func speakerLayer(records []mod.Speaker, selector int) ([]data.NPCLayerRecord, error) {
	var layer []data.NPCLayerRecord
	for _, r := range records {
		pic, err := decodeSpeakerPicture(r.PictureBytes)
		if err != nil {
			return nil, r.Errorf("picture", "%v", err)
		}
		name, err := encodeSaveLabel(r.Name, selector)
		if err != nil {
			return nil, r.Errorf("name", "the name %q cannot be drawn by this install: %v", r.Name, err)
		}
		layer = append(layer, data.NPCLayerRecord{
			NPCEntry: data.NPCEntry{ID: r.ID, Section: fmt.Sprintf("npc%d", r.ID), Name: name, Mod: r.Mod, Map: r.Map, Unit: r.Unit, Bound: r.Bound},
			Face:     data.NPCFace{Kind: data.NPCModPicture, Picture: pic, HasWindow: true},
		})
	}
	return layer, nil
}

// setModSpeakers lays the mods' speaker records over the table's one NPC
// catalog and rebuilds the speaker table from it, so every reader of a
// speaker sees them.
func (f *FrontEnd) setModSpeakers(d mod.SpeakerData) ([]mod.Override, error) {
	if d.Empty() {
		return nil, nil
	}
	records, overrides, err := mod.MergeSpeakers(d)
	if err != nil {
		return nil, err
	}
	if f.Table == nil {
		return nil, errors.New("the install has no speaker records for the mods to add to")
	}
	layer, err := speakerLayer(records, f.textSelector())
	if err != nil {
		return nil, err
	}
	f.Table.NPCCatalog = f.Table.NPCCatalog.WithLayer(layer)
	f.NPCFaces = speakerFaces(f.Table)
	return overrides, nil
}

// speakerSelector is the install's text selector, 0 with no install open.
func (x *MapInspector) speakerSelector() int {
	if x.archives == nil || x.archives.Containers == nil {
		return 0
	}
	return LanguageSelector(x.archives.Containers)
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

// SpeakerBindRefusal says why a speaker record cannot be bound to placement
// unit, nil when it can.
func (s *mapInspectionEdits) SpeakerBindRefusal(unit int) error {
	_, err := s.speakerUnitID(unit)
	return err
}

// SpeakerPictureFolder is the mod folder a new speaker's picture window
// starts in.
func (s *mapInspectionEdits) SpeakerPictureFolder() string {
	if m := s.inspector.mod; m != nil {
		return m.dir
	}
	return ""
}

// boundSpeaker is the mod record bound to placement unit of the open map, by
// the unit's script number. A unit with no number of its own answers none.
func (s *mapInspectionEdits) boundSpeaker(unit int) (int64, bool) {
	key, ok := s.speakerMapKey()
	if !ok {
		return 0, false
	}
	id, err := s.speakerUnitID(unit)
	if err != nil {
		return 0, false
	}
	for _, e := range s.inspector.table.NPCCatalog.Records() {
		if e.Bound && e.Map == key && e.Unit == int32(id) {
			return int64(e.ID), true
		}
	}
	return 0, false
}

// speakerMissOffersRecord reports whether the map lives in a mod folder the
// editor may write and a unit missed for the reason miss gives stands at
// mission start.
func (s *mapInspectionEdits) speakerMissOffersRecord(miss ui.SpeakerMiss) bool {
	if m := s.inspector.mod; m == nil || m.packed {
		return false
	}
	switch miss.Cause {
	case ui.SpeakerNoFit, ui.SpeakerNotFirst, ui.SpeakerNoPicture, ui.SpeakerByHero, ui.SpeakerDown:
		_, ok := s.speakerMapKey()
		return ok
	}
	return false
}

// CanAddSpeaker reports whether a speaker record for placement unit, which
// no record shows for the reason miss gives, can be written. It cannot while
// the mod's records did not load: their numbers are unknown.
func (s *mapInspectionEdits) CanAddSpeaker(unit int, miss ui.SpeakerMiss) bool {
	return s.inspector.modContextRefusal() == "" && s.speakerMissOffersRecord(miss)
}

// SpeakerAddRefusal says why a miss that would offer a record does not: the
// mod's records did not load. It is empty otherwise.
func (s *mapInspectionEdits) SpeakerAddRefusal(miss ui.SpeakerMiss) string {
	if !s.speakerMissOffersRecord(miss) {
		return ""
	}
	return s.inspector.modContextRefusal()
}

// AddSpeaker adds a bound record and the face at host path picture to the
// project draft in one undo.
func (s *mapInspectionEdits) AddSpeaker(unit int, name, picture string) (int64, error) {
	return s.writeSpeaker(unit, name, func(file string) (string, []byte, error) {
		return s.modAssetDraft(speakerAssets, picture, file)
	})
}

// AddUnitSpeaker is AddSpeaker with the face the unit window shows the unit
// in, and the unit's own label for an empty name.
func (s *mapInspectionEdits) AddUnitSpeaker(unit int, name string) (int64, error) {
	pic, err := s.unitSpeakerLook(unit)
	if err != nil {
		return 0, err
	}
	if name == "" {
		sp := s.missionStart()
		name = s.inspector.unitLabel(sp.m.Units[sp.placed[unit]], s.mission())
	}
	return s.writeSpeaker(unit, name, func(file string) (string, []byte, error) {
		rel, err := s.modAssetBytes(speakerAssets, file, pic)
		return rel, pic, err
	})
}

// unitSpeakerLook is the PNG of a speaker record made of placement unit: the
// picture the unit window shows the unit in (a person's figure; a creature's
// info picture), cut as the dialogue pane cuts a face with no window. A unit
// is made a speaker only when no record shows it, no record of the list fits
// it, or another unit is shown first by the one that fits.
func (s *mapInspectionEdits) unitSpeakerLook(unit int) ([]byte, error) {
	x := s.inspector
	_, miss := s.unitSpeaker(unit)
	switch miss.Cause {
	case ui.SpeakerNoFit, ui.SpeakerNotFirst, ui.SpeakerNoPicture:
	case ui.SpeakerShown:
		return nil, x.inLanguage(wordErr("editor.speaker.err.shown"))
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
	size, shown := speakerPictureSize(), ui.SpeakerPortrait(face, image.Rectangle{})
	pane := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
	draw.Draw(pane, pane.Bounds(), shown, image.Pt((shown.Bounds().Dx()-size.X)/2, 0), draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, pane); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// writeSpeaker is the one writer of a bound speaker record: the record named
// name for placement unit and the face picture answers for the file name it is
// to take, in one step of the project draft.
func (s *mapInspectionEdits) writeSpeaker(unit int, name string, picture func(file string) (string, []byte, error)) (int64, error) {
	x := s.inspector
	key, ok := s.speakerMapKey()
	if !ok || x.mod.packed {
		return 0, x.inLanguage(wordErr("editor.speaker.err.nomod"))
	}
	if refusal := x.modContextRefusal(); refusal != "" {
		return 0, errors.New(refusal)
	}
	m := x.mod
	if name == "" {
		return 0, x.inLanguage(wordErr("editor.speaker.add.noname"))
	}
	if _, err := encodeSaveLabel(name, x.speakerSelector()); err != nil {
		return 0, x.inLanguage(wordErr("editor.speaker.err.undrawable", name))
	}
	unitID, err := s.speakerUnitID(unit)
	if err != nil {
		return 0, err
	}
	if err := s.prepareWorkspace(); err != nil {
		return 0, err
	}
	before, err := s.draftSpeakersFile()
	if err != nil {
		return 0, err
	}
	id, err := x.freeSpeakerNumber(before)
	if err != nil {
		return 0, err
	}
	face, pic, err := picture(path.Base(speakerPictureFile(id)))
	if err != nil {
		return 0, err
	}
	rec := mod.NewSpeaker(id, name, face)
	rec.Bind(key, int32(unitID))
	own, err := mod.ParseSpeakers(m.id, mod.SpeakersFile, before)
	if err != nil {
		return 0, s.inspector.libraryRefusal(err)
	}
	own.Speakers = append(own.Speakers, rec)
	src, err := writeHeld(mod.SpeakersFile, before, mod.Data{Speakers: own})
	if err != nil {
		return 0, s.inspector.libraryRefusal(err)
	}
	if _, err := mod.ReadSpeakers(m.id, m.dir, mod.SpeakersFile, src, speakerDraftFiles(s.workspace, rec.Picture, pic)); err != nil {
		return 0, s.inspector.libraryRefusal(err)
	}
	_, err = s.changeWorkspace(func(w *editorWorkspaceState) error {
		if err := w.openProject(m); err != nil {
			return err
		}
		w.Project.Files[mod.SpeakersFile] = src
		w.Project.Files[rec.Picture] = bytes.Clone(pic)
		return nil
	})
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
// looked for from: a stable hash of the id into the mods' band, so two mods
// made apart start at different numbers.
func speakerNumberStart(id string) int32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return int32(mod.FirstModSpeaker + h.Sum32()%uint32(mod.LastModSpeaker-mod.FirstModSpeaker+1))
}

// freeSpeakerNumber is the number a new record of the current mod takes: the
// first number from the mod's start, going up through the band and round to
// its bottom, that no record holds. It reads the mod's own speakers file src,
// the layered catalog and the speakers file of every mod beside this one. A
// number whose picture file a record of this mod names counts as held.
func (x *MapInspector) freeSpeakerNumber(src []byte) (int32, error) {
	own, err := mod.ParseSpeakers(x.mod.id, mod.SpeakersFile, src)
	if err != nil {
		return 0, err
	}
	held := map[int32]bool{}
	pictures := map[string]bool{}
	for _, r := range own.Speakers {
		held[r.ID] = true
		pictures[r.Picture] = true
	}
	if x.table != nil {
		for _, e := range x.table.NPCCatalog.Records() {
			held[e.ID] = true
		}
	}
	// A mods folder that cannot be listed, or a neighbour whose file cannot
	// be read, holds no number the add can see; it refuses nothing here.
	entries, _ := mod.Scan(filepath.Dir(filepath.Clean(x.mod.dir)))
	for _, e := range entries {
		b, err := modSpeakersFile(e.Dir)
		if err != nil {
			continue
		}
		other, err := mod.ParseSpeakers(e.Folder, mod.SpeakersFile, b)
		if err != nil {
			continue
		}
		for _, r := range other.Speakers {
			held[r.ID] = true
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

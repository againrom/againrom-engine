package game

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/data"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The second man fighter of the speaker pick map's fighter class: his place
// on the map and his script number.
const (
	speakerSecondFighter       = 4
	speakerSecondFighterNumber = 5
	speakerFirstFighterNumber  = 2
)

// The ink of the sword layer and of the record pictures the unit tests write.
var (
	speakerSwordInk   = color.RGBA{R: 0x20, G: 0x90, B: 0x90, A: 0xff}
	speakerPictureInk = color.RGBA{R: 0x90, G: 0x90, B: 0x20, A: 0xff}
)

// speakerSwordSheet is a weapon layer that paints a block of the sword ink
// inside the dialogue's default window of a 160x240 canvas.
func speakerSwordSheet() []byte {
	pixels := make([]synth.Pixel256, data.PortraitW*data.PortraitH)
	for y := 20; y < 30; y++ {
		for x := 40; x < 80; x++ {
			pixels[y*data.PortraitW+x] = synth.Pixel256{Index: 1, Opaque: true}
		}
	}
	return synth.Sheet256(synth.Sheet256Options{
		Palette: []color.RGBA{{}, speakerSwordInk},
		Frames:  []synth.Frame256{{Width: data.PortraitW, Height: data.PortraitH, Pixels: pixels}},
	})
}

// twoFighterSpeakers is the speaker pick mod with a second man fighter of the
// first one's class beside him, records 12 and 13 of the trait search
// answering both, a sword layer for men and women fighters, and one record
// with a picture bound to each fighter.
func twoFighterSpeakers(t *testing.T) (s *mapInspectionEdits, first, second int64) {
	t.Helper()
	_, s, _ = modSpeakerEditor(t)
	remodel(t, s, []synth.ALMUnit{
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
		pickUnit(pickFighterCell, 3, 0, 0, speakerFirstFighterNumber),
		pickUnit(pickLadyCell, 4, 0, 0, speakerLadyNumber),
		pickUnit(pickGoblinCell, pickGoblinClass, 2, 0, 4),
		pickUnit(image.Pt(40, 16), 3, 0, 0, speakerSecondFighterNumber),
	})
	wearableSword(s)
	first = boundPictureSpeaker(t, s, 1, "First")
	second = boundPictureSpeaker(t, s, speakerSecondFighter, "Second")
	return s, first, second
}

// wearableSword gives s's install the sword's layer for men and women
// fighters.
func wearableSword(s *mapInspectionEdits) {
	for _, dir := range []data.FigureDir{data.FigureDirManFighter, data.FigureDirWomanFighter} {
		path := graphicsPrefix + data.ItemFigureLayerPath(dir, data.ItemCode(eqSwordCode))
		s.inspector.archives.Containers.Overlay(path, func() ([]byte, error) { return speakerSwordSheet(), nil })
	}
}

// boundPictureSpeaker is a record bound to placement unit, with a picture in
// the picture ink, as the add-speaker path writes one.
func boundPictureSpeaker(t *testing.T, s *mapInspectionEdits, unit int, name string) int64 {
	t.Helper()
	pngFile := filepath.Join(t.TempDir(), name+".png")
	speakerPNG(t, pngFile, speakerPictureInk)
	id, err := s.AddSpeaker(unit, name, pngFile)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// scriptEntity is the live entity of script number n in mw's world.
func scriptEntity(t *testing.T, mw *mapWorld, n uint16) sim.EntityID {
	t.Helper()
	for _, e := range mw.world.EntityView() {
		if e.MapUnitID == n && e.Alive() {
			return e.ID
		}
	}
	t.Fatalf("no live unit of script number %d", n)
	return 0
}

// wearSword puts the sword in the weapon slot of the unit of script number n.
func wearSword(t *testing.T, mw *mapWorld, n uint16) {
	t.Helper()
	id := scriptEntity(t, mw, n)
	if !mw.world.ReceiveStockItem(id, sim.PlainItem(eqSwordCode), 1, 0, true) {
		t.Fatalf("the unit of script number %d took no sword", n)
	}
	if slots, _ := mw.world.Equipped(id); slots[0] != eqSwordCode {
		t.Fatalf("the unit of script number %d wears %v", n, slots)
	}
}

// shownFace is speaker id's face in mw's dialogue, cut as the pane cuts it.
func shownFace(t *testing.T, mw *mapWorld, id int64) *image.RGBA {
	t.Helper()
	face, window, ok := mw.SpeakerFace(int(id))
	if !ok {
		t.Fatalf("the mission resolves no face for speaker %d", id)
	}
	return ui.SpeakerPortrait(face, window)
}

// holdsInk says whether any pixel of pic is c.
func holdsInk(pic *image.RGBA, c color.RGBA) bool {
	for i := 0; i+3 < len(pic.Pix); i += 4 {
		if pic.Pix[i] == c.R && pic.Pix[i+1] == c.G && pic.Pix[i+2] == c.B && pic.Pix[i+3] == c.A {
			return true
		}
	}
	return false
}

// Two units of one class, both answered by one record of the trait search,
// each bound to his own record: each record shows its own unit as he is, the
// one with a sword with his sword and the other without, and neither shows
// the record's picture.
func TestBoundSpeakersOfOneClassShowEachTheirOwnUnit(t *testing.T) {
	s, first, second := twoFighterSpeakers(t)
	mw := missionStart(t, s)
	wearSword(t, mw, speakerSecondFighterNumber)
	a, b := shownFace(t, mw, first), shownFace(t, mw, second)
	if !holdsInk(a, pickFighterInk) || holdsInk(a, speakerSwordInk) || holdsInk(a, speakerPictureInk) {
		t.Errorf("the first fighter's record draws other than his bare figure")
	}
	if !holdsInk(b, pickFighterInk) || !holdsInk(b, speakerSwordInk) || holdsInk(b, speakerPictureInk) {
		t.Errorf("the second fighter's record draws other than his figure with his sword")
	}
}

// A record make speaker writes shows its unit in what he wears when the line
// opens: the lady takes a sword after the record was written, and the line
// shows the sword.
func TestBoundSpeakerShowsTheWornSetOfNow(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	wearableSword(s)
	id, err := s.AddUnitSpeaker(speakerLady, "")
	if err != nil {
		t.Fatal(err)
	}
	mw := missionStart(t, s)
	if before := shownFace(t, mw, id); !holdsInk(before, pickLadyFaceInk) || holdsInk(before, speakerSwordInk) {
		t.Fatal("before the sword the lady's record draws other than her bare figure")
	}
	wearSword(t, mw, speakerLadyNumber)
	if after := shownFace(t, mw, id); !holdsInk(after, pickLadyFaceInk) || !holdsInk(after, speakerSwordInk) {
		t.Fatal("after the sword the lady's record does not draw her sword")
	}
}

// A dead unit's record shows his placement's figure with nothing worn: not
// the sword he died in, not the other fighter the trait search finds alive,
// and not the record's picture.
func TestDeadBoundSpeakerShowsHisBareFigure(t *testing.T) {
	s, first, second := twoFighterSpeakers(t)
	mw := missionStart(t, s)
	wearSword(t, mw, speakerFirstFighterNumber)
	wearSword(t, mw, speakerSecondFighterNumber)
	sim.Step(mw.world, []sim.Command{sim.Kill(scriptEntity(t, mw, speakerSecondFighterNumber))})
	for _, e := range mw.world.EntityView() {
		if e.MapUnitID == speakerSecondFighterNumber && e.Alive() {
			t.Fatal("the second fighter stands after the kill")
		}
	}
	dead := shownFace(t, mw, second)
	if !holdsInk(dead, pickFighterInk) || holdsInk(dead, speakerSwordInk) || holdsInk(dead, speakerPictureInk) {
		t.Error("the dead fighter's record draws other than his bare figure")
	}
	if alive := shownFace(t, mw, first); !holdsInk(alive, speakerSwordInk) {
		t.Error("the living fighter's record lost his sword")
	}
}

// A bound record that holds a picture, as the add-speaker path wrote before
// make speaker held none, shows its unit where his figure is composed, and
// its picture where the map holds no unit of its number.
func TestBoundSpeakerRecordWithAPictureStillDraws(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	id := boundPictureSpeaker(t, s, speakerLady, "Lady")
	if face := shownFace(t, missionStart(t, s), id); !holdsInk(face, pickLadyFaceInk) || holdsInk(face, speakerPictureInk) {
		t.Fatal("on her map the lady's record draws other than her figure")
	}
	remodel(t, s, []synth.ALMUnit{
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
		pickUnit(pickFighterCell, 3, 0, 0, speakerFirstFighterNumber),
		pickUnit(pickGoblinCell, pickGoblinClass, 2, 0, 4),
	})
	if face := shownFace(t, missionStart(t, s), id); !holdsInk(face, speakerPictureInk) {
		t.Fatal("with the lady gone from the map her record does not draw its picture")
	}
}

// write_message and write_dialogue take a unit as the speaker: the line names
// the record bound to the unit, which the first write makes, with no picture,
// and the second names again.
func TestMCPWritesTakeAUnitAsTheSpeaker(t *testing.T) {
	e, s, _ := modSpeakerEditor(t)
	if _, err := s.ExtendScript(); err != nil {
		t.Fatal(err)
	}
	_, must := editorMCP(t, e)
	must("write_message", map[string]any{"page": 1,
		"parts": []any{map[string]any{"body": "Hello", "speaker_unit": speakerLady}}})
	parts := s.MessageParts(1)
	if len(parts) != 1 || parts[0].Speaker == 0 {
		t.Fatalf("page 1 holds %+v", parts)
	}
	id := parts[0].Speaker
	if got, why := s.UnitSpeaker(speakerLady); got != id || why.Cause != ui.SpeakerShown {
		t.Fatalf("the lady answers %d %+v, the line names %d", got, why, id)
	}
	must("write_dialogue", map[string]any{"name": "talk", "nodes": []map[string]any{
		{"id": 1, "text": map[string]string{"en": "Hi", "ru": "Привет"}, "speaker_unit": speakerLady}}})
	d, err := s.ReadDialogue("talk")
	if err != nil || len(d.Nodes) != 1 || !d.Nodes[0].Speaks || int64(d.Nodes[0].Speaker) != id {
		t.Fatalf("the dialogue reads %+v (%v), want speaker %d", d.Nodes, err, id)
	}
	src, err := s.draftSpeakersFile()
	if err != nil {
		t.Fatal(err)
	}
	own, err := mod.ParseSpeakers("ambush", mod.SpeakersFile, src)
	if err != nil || len(own.Speakers) != 1 || own.Speakers[0].Picture != "" {
		t.Fatalf("the draft holds %+v (%v), want one record with no picture", own.Speakers, err)
	}
}

// missionWith is the driver openMission makes of s's map played as mission
// number of table, with faces the speaker records.
func missionWith(t *testing.T, s *mapInspectionEdits, table *mapload.Table, number int, faces map[int32]data.NPCFace) *mapWorld {
	t.Helper()
	model, err := mapedit.New(s.model.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Map()
	if err != nil {
		t.Fatal(err)
	}
	built, _ := model.Map()
	w, err := mapload.FromALMWith(built, table, openDifficulty)
	if err != nil {
		t.Fatal(err)
	}
	return openMission(&Mission{Number: number, Map: m, World: w}, table, s.inspector.units,
		worldFixtureViewer(t, m), s.inspector.archives.artSource(), nil, faces)
}

// The record make speaker writes holds no picture; the saved mod loads the
// mods' way, and the mission its row names shows the unit through it.
func TestUnitSpeakerWithNoPictureLoadsAndPlays(t *testing.T) {
	_, s, dir := modSpeakerEditor(t)
	id, err := s.AddUnitSpeaker(speakerLady, "Lady")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err != nil {
		t.Fatal(err)
	}
	result, err := modrt.Load(entries, BaseID(InspectInstall(filepath.Dir(dir))), nil, modrt.Options{})
	if err != nil {
		t.Fatalf("the saved mod is refused: %v", err)
	}
	f := &FrontEnd{}
	f.Table = speakerPickTable()
	f.NPCFaces = speakerFaces(f.Table)
	if _, err := f.setModSpeakers(result.Data.Speakers); err != nil {
		t.Fatal(err)
	}
	face, held := f.NPCFaces[int32(id)]
	if !held || face.Picture != nil {
		t.Fatalf("the started game's record %d is %+v (held %v)", id, face, held)
	}
	f.Table.Mods.Missions = result.Missions
	if len(result.Missions.Missions) != 1 {
		t.Fatalf("the mod plays %d missions", len(result.Missions.Missions))
	}
	mw := missionWith(t, s, f.Table, result.Missions.Missions[0].Number, f.NPCFaces)
	if pic := shownFace(t, mw, id); !holdsInk(pic, pickLadyFaceInk) {
		t.Fatal("the mission does not show the lady through her record")
	}
}

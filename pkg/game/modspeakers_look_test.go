package game

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// paneColumns is the 72 columns of the square face the pane shows, the part a
// speaker picture of the pane's size fills.
func paneColumns(face *image.RGBA) *image.RGBA {
	size := speakerPictureSize()
	out := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
	for y := range size.Y {
		for x := range size.X {
			out.SetRGBA(x, y, face.RGBAAt(x+(face.Bounds().Dx()-size.X)/2, y))
		}
	}
	return out
}

func picturesEqual(a, b *image.RGBA) bool {
	return a != nil && b != nil && a.Bounds() == b.Bounds() && string(a.Pix) == string(b.Pix)
}

// speakerWrote is the project draft's speakers file, empty when it holds none.
func speakerWrote(s *mapInspectionEdits) string {
	if s.workspace == nil || s.workspace.Project == nil {
		return ""
	}
	return string(s.workspace.Project.Files[mod.SpeakersFile])
}

// A person no record fits is made a speaker from the unit window's look: the
// record is a row of the map bound to the unit, the mission's dialogue
// resolves it to the unit's figure, and one undo takes the row away.
func TestModSpeakerOfAUnitNoRecordFitsTakesTheUnitWindowLook(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	// Record 3 states no token and fits any person; with it gone nothing fits her.
	delete(s.inspector.table.NPCCatalog.Faces, 3)
	s.speakers = nil
	_, miss := s.UnitSpeaker(speakerLady)
	if miss.Cause != ui.SpeakerNoFit || !s.CanAddSpeaker(speakerLady, miss) {
		t.Fatalf("the lady's refusal is %+v", miss)
	}
	_, _, view, err := s.UnitSettings(speakerLady, nil)
	if err != nil || view == nil || view.Doll == nil {
		t.Fatalf("the unit window shows no figure: %v", err)
	}
	before := speakerWrote(s)
	id, err := s.AddUnitSpeaker(speakerLady, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, why := s.UnitSpeaker(speakerLady); got != id || why.Cause != ui.SpeakerShown {
		t.Fatalf("the unit answers %d %+v", got, why)
	}
	if got, _ := s.UnitSpeaker(3); got == id {
		t.Fatal("the record shows a unit it is not bound to")
	}
	face := missionStartFace(t, s, int(id))
	if want := ui.SpeakerPortrait(view.Doll, image.Rectangle{}); !picturesEqual(paneColumns(face), paneColumns(want)) {
		t.Fatal("the dialogue's face is not the unit window's figure")
	}
	if label, _ := s.speakerLabel(id); !strings.Contains(label, "M12_Lady, unit 3 at 28,16") {
		t.Fatalf("the record is named %q, not by the unit's label", label)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.model.MapSpeakers(); len(rows) != 0 || err != nil || speakerWrote(s) != before {
		t.Fatalf("one undo left the map's rows %v (%v), the mod's draft %q", rows, err, speakerWrote(s))
	}
	if got, _ := s.UnitSpeaker(speakerLady); got == id {
		t.Fatal("the record still shows the unit after the undo")
	}
	if err := s.prepareWorkspace(); err != nil {
		t.Fatal(err)
	}
	s.workspace.Pages = map[string][]byte{"event01.txt": []byte("<part=1,npc=10000>Hello")}
	s.workspace.Dialogues = map[string][]byte{"broken": []byte("[[")}
	id, err = s.AddUnitSpeaker(speakerLady, "")
	if err != nil || id == 10000 || !strings.Contains(s.SaveNote(), "broken.toml") {
		t.Fatalf("unit speaker %d, warning %q, %v", id, s.SaveNote(), err)
	}
}

// A second person a record fits is refused as not first on the list; the
// editor makes him a speaker of his own, bound to him alone.
func TestModSpeakerOfAUnitAnotherUnitFitsFirst(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	second := image.Pt(40, 16)
	remodel(t, s, []synth.ALMUnit{
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
		pickUnit(second, 3, 0, 0, 5),
		pickUnit(pickLadyCell, 4, 0, 0, 3),
		pickUnit(pickFighterCell, 3, 0, 0, 2), // the newest answers first (R2-ENGINE-5254)
	})
	if _, miss := s.UnitSpeaker(1); miss.Cause != ui.SpeakerNotFirst {
		t.Fatalf("the second man's refusal is %+v", miss)
	}
	id, err := s.AddUnitSpeaker(1, "Twin")
	if err != nil {
		t.Fatal(err)
	}
	if got, why := s.UnitSpeaker(1); got != id || why.Cause != ui.SpeakerShown {
		t.Fatalf("the second man answers %d %+v", got, why)
	}
	if got, _ := s.UnitSpeaker(3); got == id || got == 0 {
		t.Fatalf("the first man answers %d", got)
	}
	if label, _ := s.speakerLabel(id); label != "Twin" {
		t.Fatalf("name %q", label)
	}
}

// A creature whose class picture no record carries takes the picture its info
// window shows.
func TestModSpeakerOfACreatureTakesItsInfoPicture(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	for _, n := range []int32{40, 41, 42} {
		delete(s.inspector.table.NPCCatalog.Faces, n)
	}
	s.speakers = nil
	if _, miss := s.UnitSpeaker(3); miss.Cause != ui.SpeakerNoPicture {
		t.Fatalf("the goblin's refusal is %+v", miss)
	}
	id, err := s.AddUnitSpeaker(3, "")
	if err != nil {
		t.Fatal(err)
	}
	face := missionStartFace(t, s, int(id))
	sp := s.missionStart()
	e, _ := sp.world.Entity(3)
	r := s.speakerResolver(sp)
	want := infoPortrait(r.src, r.units, e.Class, sp.tiers[e.ID], r.portraits)
	if want == nil || !picturesEqual(paneColumns(face), paneColumns(ui.SpeakerPortrait(want, image.Rectangle{}))) {
		t.Fatal("the goblin's face is not its info picture")
	}
}

// The units the game itself cannot show stay refused with their reasons;
// nothing is written. A unit with no script number is given one with its
// record. A unit a record is bound to already is refused a second record.
func TestModSpeakerOfAUnitStillRefusesWhatTheGameCannotShow(t *testing.T) {
	_, s, _ := modSpeakerEditor(t)
	remodel(t, s, []synth.ALMUnit{
		pickUnit(pickPaladinCell, 1, 25, 1, 1),
		pickUnit(pickFighterCell, 3, 0, 0, 2),
		pickUnit(pickLadyCell, 4, 0, 0, 0),
		pickUnit(pickGoblinCell, pickGoblinClass, 2, 0, 4),
	})
	if _, err := s.AddUnitSpeaker(99, ""); err == nil {
		t.Fatal("a unit that is not on the map was made a speaker")
	}
	if got := speakerWrote(s); got != "" {
		t.Fatalf("a refusal wrote %q", got)
	}
	if _, err := s.AddUnitSpeaker(speakerLady, ""); err != nil {
		t.Fatalf("a unit with no number answered %v", err)
	}
	if _, ok := s.boundSpeaker(speakerLady); !ok {
		t.Fatal("the unit with no number was given no record of its own")
	}
	if _, err := s.AddUnitSpeaker(0, ""); err != nil {
		t.Fatalf("the paladin, whom his own record shows, answered %v", err)
	}
	if _, err := s.AddUnitSpeaker(0, ""); err == nil || !strings.Contains(err.Error(), "already shows") {
		t.Fatalf("a unit a record is bound to answered %v", err)
	}
}

// The second game's person no record fits is made a speaker by the same
// writer: the record is bound to the unit by its script number, the speaker
// pick answers it, and one undo takes it away.
func TestSecondModSpeakerOfAUnitTakesTheUnitWindowLook(t *testing.T) {
	host, _ := secondSpeakerHost(t)
	x := host.inspector
	delete(x.table.NPCCatalog.Faces, 12)
	host.speakers = nil
	// The fixture's active base is the one the mod manifest names.
	manifest := editorModManifest
	dir := filepath.Join(t.TempDir(), "ambush")
	for name, body := range map[string]string{"mod.toml": manifest, "data/missions.toml": treeModMissions,
		"main.star": "def init(game, settings):\n    game.data.add(\"data/missions.toml\")\n"} {
		writeFileAll(t, filepath.Join(dir, filepath.FromSlash(name)), []byte(body))
	}
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	entry := x.mod.missions.Missions[0]
	file := filepath.Join(dir, filepath.FromSlash(entry.Map))
	writeFileAll(t, file, host.model.Bytes())
	if err := x.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	host.source = file
	digest, err := mod.ContentDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	x.mod.digest = digest

	_, miss := host.UnitSpeaker(1)
	if miss.Cause != ui.SpeakerNoFit || !host.CanAddSpeaker(1, miss) {
		_, keyed := host.speakerMapKey()
		t.Fatalf("the man's refusal is %+v; mod keyed %v, packed %v, context %q", miss, keyed, x.mod.packed, x.modContextRefusal())
	}
	_, _, view, err := host.UnitSettings(1, nil)
	if err != nil || view == nil || view.Doll == nil {
		t.Fatalf("the unit window shows no figure: %v", err)
	}
	before := speakerWrote(host)
	id, err := host.AddUnitSpeaker(1, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, why := host.UnitSpeaker(1); got != id || why.Cause != ui.SpeakerShown {
		t.Fatalf("the man answers %d %+v", got, why)
	}
	if got, _ := host.UnitSpeaker(0); got == id {
		t.Fatal("the record shows a unit it is not bound to")
	}
	r := host.speakerResolver(host.missionStart())
	face, window, ok := r.SpeakerFace(int(id))
	if !ok || !picturesEqual(paneColumns(ui.SpeakerPortrait(face, window)), paneColumns(ui.SpeakerPortrait(view.Doll, image.Rectangle{}))) {
		t.Fatal("the dialogue's face is not the unit window's figure")
	}
	if _, err := host.Undo(); err != nil {
		t.Fatal(err)
	}
	if speakerWrote(host) != before {
		t.Fatalf("one undo left the record: %q", speakerWrote(host))
	}
	if got, _ := host.UnitSpeaker(1); got == id {
		t.Fatal("the record still shows the unit after the undo")
	}
}

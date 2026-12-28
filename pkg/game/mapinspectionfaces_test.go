package game

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The card of a placed person offers the open mod's dolls of his figure folder
// after the game's faces, writes one into the map and draws it; a doll the mod
// no longer holds is named in the card and in the map check, not drawn.
func TestEditorPersonCardOffersTheOpenModsDolls(t *testing.T) {
	_, s, _ := nativeLookEditor(t)
	x := s.inspector
	doll := []byte("[[doll]]\nfigure = \"mfighter\"\nface = 70\npicture = \"assets/dolls/knight.png\"\n")
	files := map[string][]byte{"data/dolls.toml": doll, "assets/dolls/knight.png": dollFixturePNG(t, dollPictureSize(), 255)}
	x.mod = &editorMod{id: "cardfixture"}
	project := &editorModDocument{Files: files}
	s.workspace = &editorWorkspaceState{Project: project}

	card := func(changes ...ui.InspectionFieldValue) (string, *ui.InspectionUnitPreview) {
		t.Helper()
		_, fields, preview, err := s.UnitSettings(0, changes)
		if err != nil {
			t.Fatal(err)
		}
		var labels []string
		face := fields[fieldIndex(t, fields, "face")]
		for _, c := range face.Choices {
			labels = append(labels, c.Label)
			if c.Value == 70 && c.Label == "70" && face.Icons[70] == nil {
				t.Fatal("the doll has no picture")
			}
		}
		return strings.Join(labels[1:], ","), preview
	}
	male := []ui.InspectionFieldValue{{Key: "face", Value: 70}, {Key: "sex", Value: 0}}
	offered, preview := card(male...)
	if offered != "2,7,70" || preview == nil {
		t.Fatalf("male faces %q, preview %v", offered, preview)
	}
	if offered, _ = card(ui.InspectionFieldValue{Key: "sex", Value: 1}); offered != "2,7" {
		t.Fatalf("female faces %q", offered)
	}
	if _, err := s.SetFields(ui.KindUnit, 0, male); err != nil {
		t.Fatal(err)
	}
	m, err := s.model.View()
	if err != nil || m.Units[0].ClassSubID&0x7f != 70 {
		t.Fatal("the map does not hold face 70", err)
	}
	if _, drawn := card(); drawn == nil || drawn.Doll.RGBAAt(80, 100).B != 90 {
		t.Fatal("the card does not draw the mod's doll")
	}
	warned := func() bool {
		for _, f := range x.report(s.model, "look.alm", nil, s.workspace) {
			if strings.Contains(f.Text, "70") && strings.Contains(f.Text, string(data.FigureDirManFighter)) {
				return true
			}
		}
		return false
	}
	if warned() {
		t.Fatal("a held doll is reported")
	}
	project.Files["data/dolls.toml"] = []byte("")
	offered, preview = card()
	if !strings.HasPrefix(offered, "2,7,") || offered == "2,7,70" || preview != nil || !warned() {
		t.Fatalf("removed doll: faces %q, preview %v, reported %v", offered, preview, warned())
	}

	playedCardDoll(t)
}

// playedCardDoll plays the face on the install: the editor saves a mod whose
// copy of mission 10, declared as mission 21 after mission 20, gives a person
// the mod's doll; the mission's figure panel draws it where nothing is worn,
// and SAVE and a cold LOAD keep it.
func playedCardDoll(t *testing.T) {
	t.Helper()
	firstgame.SkipOnSecondGame(t)
	root := releaseRoot(t)
	x, err := NewMapInspector(root)
	if err != nil {
		t.Fatal(err)
	}
	x.SetTestPlay(TestPlayHost{})
	e := x.Editor()
	e.Layout(1280, 800)
	if err := e.Open(ui.MapSourceKey(ui.SourceScenario, "10.alm")); err != nil {
		t.Fatal(err)
	}
	mods := t.TempDir()
	const id = "authored-map" // the ID the editor gives a new mod
	doc, err := e.Document().Edits.(*mapInspectionEdits).SetWorkspaceField("package", "folder", filepath.Join(mods, id))
	if err != nil {
		t.Fatal(err)
	}
	s := doc.Edits.(*mapInspectionEdits)
	m, err := s.model.View()
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(m.Units, func(u alm.Unit) bool {
		dir, _, ok := mapload.PlacedFigure(u, x.table)
		u.ClassSubID = mod.MinDollFace
		_, _, stored := mapload.AuthoredFace(u, x.table)
		return ok && stored && dir == data.FigureDirManFighter
	})
	if index < 0 {
		t.Fatal("mission 10 places no man fighter whose face it can set")
	}
	sheet := dollFixturePNG(t, dollPictureSize(), 255)
	picture := filepath.Join(t.TempDir(), "doll.png")
	writeFileAll(t, picture, sheet)
	pageStep(t, s, ui.ModDollsScope, dollsAddKey, picture)
	held := x.modDollList(s.workspace)
	if len(held) != 1 {
		t.Fatalf("dolls %+v", held)
	}
	if held[0].Figure != string(data.FigureDirManFighter) {
		pageStep(t, s, ui.ModDollsScope, "doll.0.figure", strconv.Itoa(slices.Index(mod.DollFigures, string(data.FigureDirManFighter))+1))
	}
	face := int(x.modDollList(s.workspace)[0].Face)
	if _, err := s.SetFields(ui.KindUnit, index, []ui.InspectionFieldValue{{Key: "face", Value: int64(face)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	want, err := modPictureRGBA(sheet, dollPictureRule())
	if err != nil {
		t.Fatal(err)
	}
	// drawn is the person in the running mission whose figure panel draws the
	// doll at every unworn pixel of its picture.
	drawn := func(f *FrontEnd, when string) {
		t.Helper()
		mw := f.live
		people := 0
		for unit, fig := range mw.figures {
			if fig.Face != face || fig.Dir != data.FigureDirManFighter {
				continue
			}
			people++
			panel := mw.inspectionUnitPicture(uint32(unit))
			_, worn := composeUnitFigure(mw.archive(), mw.equipmentOf(unit), fig)
			if panel == nil {
				t.Fatalf("%s: no figure panel picture", when)
			}
			bare, differ := 0, 0
			for y := 0; y < want.Rect.Dy(); y++ {
				for px := 0; px < want.Rect.Dx(); px++ {
					if _, covered := worn.At(px, y); covered || want.RGBAAt(px, y).A != 255 {
						continue
					}
					bare++
					if panel.RGBAAt(px, y) != want.RGBAAt(px, y) {
						differ++
					}
				}
			}
			if bare < 1000 || differ != 0 {
				t.Fatalf("%s: %d unworn pixels of the doll, %d differ", when, bare, differ)
			}
			t.Logf("%s: entity %d draws doll %d, %d unworn pixels equal the picture", when, unit, face, bare)
		}
		if people != 1 {
			t.Fatalf("%s: %d people wear face %d", when, people, face)
		}
	}

	f := landingModFront(t, mods, id)
	app, _ := guestRoute(t, f, []int{0, 0, 0})
	if err := app.OpenMission(f.MissionOpener(21)); err != nil {
		t.Fatal(err)
	}
	drawn(f, "mission")
	saved := guestMissionSave(t, f)
	g := landingModFront(t, mods, id)
	open, town, err := g.RestoreOriginal(saved)
	if err != nil || town {
		t.Fatalf("cold LOAD: town %v %v", town, err)
	}
	if err := g.App("card doll load").OpenMission(open); err != nil {
		t.Fatal(err)
	}
	drawn(g, "load")
}

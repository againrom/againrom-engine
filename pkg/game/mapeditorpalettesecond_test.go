package game

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/internal/witness"
	"againrom/pkg/launch"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// editorWithOtherGame is a first-game editor over the opened ambush mod with
// its mission map: the install's structures hold the Hut, and the main page
// stored the other game's install, whose classes are the fixture's Windmill
// and Oak.
func editorWithOtherGame(t *testing.T) (*MapInspector, *mapInspectionEdits, string, string) {
	t.Helper()
	x, s := contextEditor(t)
	x.structures = &terrain.StructureSet{}
	x.structures.Classes[1] = &terrain.StructureClass{ID: 1, Name: "Hut", TileWidth: 1, TileHeight: 1, FullHeight: 1}
	x.table.Buildings = append(dbCollection{{}, {name: "Hut", params: []int32{1, 1, 0, 50, 1, 1}}}, make(dbCollection, 63)...)
	node := func(name string, v int32) synth.RegNode { return synth.RegNode{Name: name, Kind: 0x02, Int: v} }
	reg := synth.StructuresReg([]synth.RegNode{node("ID", 1), {Name: "DescText", Kind: 0x00, Str: "Hut"}})
	x.archives.Containers.Overlay(StructureRegistry, func() ([]byte, error) { return reg, nil })
	raw := synth.ALM(synth.ALMOptions{Width: 40, Height: 56, Name: "mission", Type7Payload: scriptPayloadWithDrop(nil, nil)})
	x.archives.Containers.Overlay("scenario/20.alm", func() ([]byte, error) { return raw, nil })
	dir := writeEditorMod(t, t.TempDir(), editorModMissions)
	writeTestPlayInput(t, filepath.Join(dir, "mission", "en", "map.alm"), raw)
	writeTestPlayInput(t, filepath.Join(dir, "mission", "en", "text", "event01.txt"), []byte("Page one"))
	s = firstModMapEdits(t, openInW(t, s, dir))
	x.statics = &terrain.StaticSet{}
	root := otherGameRoot(t, 1, color.RGBA{R: 0x80, B: 0x80, A: 0xff})
	x.testPlay.Installs = func() []string { return []string{root} }
	pageStep(t, s, "package", secondGameKey, root)
	return x, s, dir, root
}

// otherClassID is the runtime class id a row appended to the mod's
// structures rows takes.
func otherClassID(t *testing.T, x *MapInspector, s *mapInspectionEdits) int64 {
	t.Helper()
	rows := structuresDraft(t, s).Structures
	base := x.contextBase()
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), len(rows), "structures", true)
	if err != nil {
		t.Fatal(err)
	}
	return int64(ids[len(rows)-1])
}

// otherTile checks the palette tile pic of the other game's class: its
// sheet's standing block, cell for cell in otherStructurePalette's colours.
func otherTile(t *testing.T, pic *image.RGBA, cells image.Point) {
	t.Helper()
	want := image.Pt(cells.X*terrain.CellSize, cells.Y*terrain.CellSize)
	if pic == nil || pic.Bounds().Size() != want {
		t.Fatalf("the class tile %v, want %v", pic, want)
	}
	sheet := otherStructurePalette()
	for row := 0; row < cells.Y; row++ {
		for col := 0; col < cells.X; col++ {
			got := pic.RGBAAt(col*terrain.CellSize+terrain.CellSize/2, row*terrain.CellSize+terrain.CellSize/2)
			if got != sheet[row*cells.X+col+1] {
				t.Fatalf("tile cell %d,%d is %v, want %v", col, row, got, sheet[row*cells.X+col+1])
			}
		}
	}
}

// saveOpenMod saves the open mod into its folder.
func saveOpenMod(t *testing.T, s *mapInspectionEdits) {
	t.Helper()
	if _, err := s.SetWorkspaceField("package", "save", ""); err != nil {
		t.Fatal(err)
	}
}

// firstGameRoot writes a stand-in install of the editor's own game: the five
// archives and no mark of the other game.
func firstGameRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"main.res", "graphics.res", "scenario.res", "world.res", "movies.res"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The main page's folder choice names the stored folder's game and language
// with the structures and objects it adds, or why it is refused, and a
// folder that is not an install of the other game is refused. The palettes
// list the other game's classes in a group of their own with their pictures,
// and an imported class draws its picture at once.
func TestPalettesListTheOtherGamesClassesAndTheMainPageChecksItsFolder(t *testing.T) {
	x, s, _, root := editorWithOtherGame(t)
	choose := pageField(t, s, "package", secondGameChooseKey)
	if !choose.Action || choose.Of != secondGameKey || choose.Label != x.word("editor.mod.second-game.choose") {
		t.Fatalf("the folder button %+v", choose)
	}
	note := pageField(t, s, "package", secondGameKey+".info")
	added := fmt.Sprintf(x.word("editor.mod.second-game.added"), x.baseName(InspectInstall(root).BaseID()), 1, 1, 0)
	if note.Note != ui.NoteInfo || len(note.Lines) != 1 || note.Lines[0].Text != plainText(added) {
		t.Fatalf("the Сведения line %+v, want %q", note, added)
	}
	_, err := s.SetWorkspaceField("package", secondGameKey, t.TempDir())
	if missing := fmt.Sprintf(x.word("editor.mod.second-game.err.install"), "main.res, graphics.res, scenario.res, world.res, movies.res"); err == nil || err.Error() != missing {
		t.Fatalf("a folder that is no install: %v, want %q", err, missing)
	}
	same := fmt.Sprintf(x.word("editor.mod.second-game.err.same"), x.baseName("rom1"))
	if _, err := s.SetWorkspaceField("package", secondGameKey, firstGameRoot(t)); err == nil || err.Error() != same {
		t.Fatalf("the editor's own game as second game: %v, want %q", err, same)
	}
	if got := s.workspace.Package.Manifest.SecondGame; got != root {
		t.Fatalf("a refused folder changed the stored folder to %q", got)
	}

	other := otherStructureKind.value(otherStructureID)
	head := plainText(x.word("editor.structures.othergame"))
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindStructure}, "kind")
	if len(step.Groups) != 2 || step.Groups[0].Head != "" || step.Groups[1].Head != head ||
		!slices.Equal(step.Groups[0].Values, []int64{1}) || !slices.Equal(step.Groups[1].Values, []int64{other}) {
		t.Fatalf("the palette's groups %+v", step.Groups)
	}
	if step.Palettes[1] != ui.PaletteStructures || step.Palettes[other] != ui.PaletteStructures {
		t.Fatalf("the palettes %v", step.Palettes)
	}
	otherTile(t, s.NewRecordPreview(ui.KindStructure, "kind-grid", other), image.Pt(2, 2))

	pageStep(t, s, ui.ModStructuresScope, structureImportKey, strconv.Itoa(otherStructureID))
	id := otherClassID(t, x, s)
	otherTile(t, s.NewRecordPreview(ui.KindStructure, "kind-grid", id), image.Pt(2, 2))
	step = s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindStructure}, "kind")
	if len(step.Choices) != 2 || !slices.Equal(step.Groups[0].Values, []int64{1}) || !slices.Equal(step.Groups[1].Values, []int64{other}) {
		t.Fatalf("the imported class lists choices %+v in %+v", step.Choices, step.Groups)
	}
	saveOpenMod(t, s)
	otherTile(t, s.NewRecordPreview(ui.KindStructure, "kind-grid", id), image.Pt(2, 2))
}

// Placing an other-game class on the map writes its mod row and pictures
// into the mod once; a second placement reuses the row. Save mod writes them
// to the mod folder and test play plays the mod with its placed classes.
func TestPlacingAnOtherGamesClassWritesItsModRowOnceAndTestPlayPlaysIt(t *testing.T) {
	x, s, dir, _ := editorWithOtherGame(t)
	other := otherStructureKind.value(otherStructureID)
	// A row written by hand with the other game's class name and key stem
	// stays in the palette and is not the class's row.
	source, _ := assetFile(t, "windmill.png", assetPNG(t, 32, 64, color.RGBA{R: 60, G: 120, B: 180, A: 255}))
	pageStep(t, s, ui.ModStructuresScope, structuresAddKey, source)
	hand := len(structuresDraft(t, s).Structures) - 1
	pageStep(t, s, ui.ModStructuresScope, fmt.Sprintf("structure.%d.name", hand), otherStructureName)
	rows := structuresDraft(t, s).Structures
	handID := otherClassID(t, x, s)
	if listed := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindStructure}, "kind"); !slices.ContainsFunc(listed.Choices, func(c ui.InspectionChoice) bool { return c.Value == handID }) {
		t.Fatalf("the hand-written row %d is not in the palette %+v", handID, listed.Choices)
	}
	base := x.contextBase()
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), len(rows)+1, "structures", true)
	if err != nil {
		t.Fatal(err)
	}
	wantID := int64(ids[len(rows)])
	place := func(cell image.Point) {
		t.Helper()
		_, err := s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, HasCell: true, Cell: cell,
			Values: []ui.InspectionFieldValue{{Key: "kind", Value: other}, {Key: "owner", Value: 1}}})
		if err != nil {
			t.Fatalf("place at %v: %v", cell, err)
		}
	}
	place(image.Pt(21, 17))
	after := structuresDraft(t, s).Structures
	if len(after) != len(rows)+1 {
		t.Fatalf("the placement left %d rows", len(after))
	}
	r := after[len(after)-1]
	if h := after[hand]; h.Origin != "" || h.Picture != "assets/structures/windmill.png" || r.Origin != otherOrigin(otherStructureID) {
		t.Fatalf("the hand-written row %+v and the placed class's row %+v", h, r)
	}
	if listed := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindStructure}, "kind"); !slices.ContainsFunc(listed.Choices, func(c ui.InspectionChoice) bool { return c.Value == handID }) ||
		slices.ContainsFunc(listed.Choices, func(c ui.InspectionChoice) bool { return c.Value == wantID }) {
		t.Fatalf("the palette after the placement %+v", listed.Choices)
	}
	if r.Key != "windmill_2" || r.Name != otherStructureName || r.Width != 2 || r.Height != 1 || r.FullHeight != 2 ||
		r.Health != otherStructureHealth || r.Picture != "assets/structures/windmill_2.png" || r.Destroyed != "assets/structures/windmill_2-ruin.png" {
		t.Fatalf("the placed class's row %+v", r)
	}
	files := s.workspace.Project.Files
	for _, rel := range []string{r.Picture, r.Destroyed} {
		if _, err := witness.Decode(bytes.NewReader(files[rel])); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
	view, err := s.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Objects) != 1 || view.Objects[0].Kind != uint32(wantID) || int(view.Objects[0].X>>8) != 21 || int(view.Objects[0].Y>>8) != 17 {
		t.Fatalf("the placed record %+v, want kind %d", view.Objects, wantID)
	}
	place(image.Pt(24, 17))
	if again := structuresDraft(t, s).Structures; len(again) != len(rows)+1 {
		t.Fatalf("the second placement left %d rows", len(again))
	}
	view, err = s.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Objects) != 2 || view.Objects[0].Kind != uint32(wantID) || view.Objects[1].Kind != uint32(wantID) {
		t.Fatalf("the two placed records %+v", view.Objects)
	}
	step := s.NewRecordStep(ui.InspectionNewRecord{Kind: ui.KindStructure}, "kind")
	if !slices.Equal(step.Groups[1].Values, []int64{other}) {
		t.Fatalf("after the placement the other game's group holds %+v", step.Groups)
	}

	row, pic, ruin := mod.StructuresFile, r.Picture, r.Destroyed
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(row))); err == nil {
		t.Fatal("the mod folder held a structures file before Save mod")
	}
	profile, err := x.testPlay.Profile()
	if err != nil {
		t.Fatal(err)
	}
	played := filepath.Join(profile.Directory, TestPlayModID, "ambush")
	play := func() {
		t.Helper()
		line, err := s.TestPlay()
		if err != nil {
			t.Fatalf("test play with the placed class: %v", err)
		}
		if !strings.Contains(line, "20") {
			t.Fatalf("test play said %q", line)
		}
		if files := tree(t, played); !strings.Contains(files[row], `key = "windmill_2"`) || len(files[pic]) == 0 || len(files[ruin]) == 0 {
			t.Fatalf("the test mod holds structures %q and pictures %d/%d bytes", files[row], len(files[pic]), len(files[ruin]))
		}
	}
	play()
	otherTile(t, s.NewRecordPreview(ui.KindStructure, "kind-grid", other), image.Pt(2, 2))
	saveOpenMod(t, s)
	play()
	onDisk := tree(t, dir)
	if !strings.Contains(onDisk[row], `key = "windmill_2"`) || len(onDisk[pic]) == 0 || len(onDisk[ruin]) == 0 {
		t.Fatalf("Save mod wrote structures %q and pictures %d/%d bytes", onDisk[row], len(onDisk[pic]), len(onDisk[ruin]))
	}
	otherTile(t, s.NewRecordPreview(ui.KindStructure, "kind-grid", other), image.Pt(2, 2))
}

// An object of the other game is painted as one of the game's own: the first
// stroke writes its marked row, and the page's import and the next stroke use
// that row and say so. The preview of a building the mod does not hold yet is
// taken and leaves the mod as it was.
func TestAnOtherGamesObjectIsOneRowWhicheverWayItComes(t *testing.T) {
	x, s, _, _ := editorWithOtherGame(t)
	const oak = 1
	code := int(otherObjectKind.value(oak))
	paint := func(cell image.Point) {
		t.Helper()
		if !slices.ContainsFunc(s.BrushObjects(), func(o ui.BrushObject) bool { return o.Code == code }) || s.BrushObjectIcon(code) == nil {
			t.Fatalf("the brush lists %+v", s.BrushObjects())
		}
		if _, err := s.Paint(ui.BrushStroke{Plane: ui.BrushPlaneObjects, Value: code, Cells: []image.Point{cell}}); err != nil {
			t.Fatal(err)
		}
	}
	one := func(word string) {
		t.Helper()
		rows := objectsDraft(t, s)
		if len(rows) != 1 || rows[0].Key != "oak" || rows[0].Origin != otherOrigin(oak) {
			t.Fatalf("the object rows %+v", rows)
		}
		if note, want := s.ImportNote(), fmt.Sprintf(x.word(word), "Oak", "oak"); note != want {
			t.Fatalf("the edit said %q, want %q", note, want)
		}
	}
	paint(image.Pt(20, 20))
	one("editor.other.made")
	pageKept(t, s, ui.ModObjectsScope, objectImportKey, strconv.Itoa(oak))
	one("editor.other.used")
	paint(image.Pt(22, 20))
	one("editor.other.used")
	m, err := s.model.Map()
	if err != nil {
		t.Fatal(err)
	}
	if a, b := m.Overlay[20*m.Width+20], m.Overlay[20*m.Width+22]; a == 0 || a != b {
		t.Fatalf("the cells hold objects %d and %d", a, b)
	}

	open := x.mod
	if err := s.CheckNewRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, HasCell: true, Cell: image.Pt(24, 24),
		Values: []ui.InspectionFieldValue{{Key: "kind", Value: otherStructureKind.value(otherStructureID)}, {Key: "owner", Value: 1}}}, "kind"); err != nil {
		t.Fatal(err)
	}
	if _, held := s.workspace.Project.Files[mod.StructuresFile]; held || x.mod != open || s.ImportNote() != "" {
		t.Fatal("the preview changed the mod")
	}
}

// A doll and a speaker of the other game are offered on their pages with a
// picture, each becomes one row with its picture, a second press makes no
// second row, and undo leaves no file.
func TestAnOtherGamesDollAndSpeakerAreTakenOnce(t *testing.T) {
	x, s, _, _ := editorWithOtherGame(t)
	doll := int(mod.DollValue(mod.DollFigures[0], otherFace))
	take := func(scope, key string, n int, label string) {
		t.Helper()
		f := pageField(t, s, scope, key)
		label = fmt.Sprintf(x.word("editor.other.object"), label)
		if len(f.Choices) != 1 || f.Choices[0].Value != int64(n) || f.Choices[0].Label != label || f.Pictures == nil || f.Pictures(f.Choices)[int64(n)] == nil {
			t.Fatalf("%s offers %+v, want %q", scope, f.Choices, label)
		}
		const broken = "maps/other.dialogs/broken.toml"
		if scope == ui.ModSpeakersScope {
			x.mod.files = append(x.mod.files, broken)
		}
		pageStep(t, s, scope, key, strconv.Itoa(n))
		if scope == ui.ModSpeakersScope && !strings.Contains(s.SaveNote(), broken) {
			t.Fatalf("missing speaker warning %q", s.SaveNote())
		}
		pageKept(t, s, scope, key, strconv.Itoa(n))
		if strings.Contains(s.SaveNote(), broken) {
			t.Fatalf("repeated warning %q", s.SaveNote())
		}
	}
	inked := func(b []byte, rule modPictureRule) {
		t.Helper()
		if pic, err := modPictureRGBA(b, rule); err != nil || pic.RGBAAt(pic.Rect.Dx()/2, pic.Rect.Dy()/2) != otherFaceInk {
			t.Fatalf("the picture: %v", err)
		}
	}
	take(ui.ModDollsScope, dollImportKey, doll, fmt.Sprintf("%s %d", mod.DollFigures[0], otherFace))
	take(ui.ModSpeakersScope, speakerImportKey, otherSpeaker, fmt.Sprintf("npc%d (%d)", otherSpeaker, otherSpeaker))
	held, err := s.heldRows(s.workspace.Project, nil, mod.DollsFile, mod.SpeakersFile)
	if err != nil || len(held.Dolls.Dolls) != 1 || len(held.Speakers.Speakers) != 1 {
		t.Fatalf("the rows: %+v, %+v, %v", held.Dolls, held.Speakers, err)
	}
	d, r := held.Dolls.Dolls[0], held.Speakers.Speakers[0]
	if d.Figure != mod.DollFigures[0] || d.Face != mod.MinDollFace || d.Origin != otherOrigin(doll) || r.Origin != otherOrigin(otherSpeaker) || r.ID < mod.FirstModSpeaker {
		t.Fatalf("the doll %+v, the speaker %+v", d, r)
	}
	inked(d.PictureBytes, dollPictureRule())
	inked(r.PictureBytes, speakerPictureRule())
	for range 2 {
		if _, err := s.Undo(); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{mod.DollsFile, d.Picture, mod.SpeakersFile, r.Picture} {
		if len(s.workspace.Project.Files[rel]) != 0 {
			t.Fatalf("undo left %s", rel)
		}
	}
}

func TestImportedDollKeepsTheRequiredModsFace(t *testing.T) {
	x, s, dir, _ := editorWithOtherGame(t)
	parent := filepath.Dir(dir)
	faces := filepath.Join(parent, "faces")
	writeModText(t, faces, mod.ManifestName, "id = 'faces'\ntitle = 'Faces'\nversion = '1'\napplies-to = ['rom1']\n")
	writeModText(t, faces, mod.DollsFile, "[[doll]]\nfigure = 'mfighter'\nface = 64\npicture = 'assets/dolls/man.png'\norigin = 'second-game:1002'\n")
	writeFileAll(t, filepath.Join(faces, "assets", "dolls", "man.png"), dollFixturePNG(t, dollPictureSize(), 255))
	x.testPlay.ModsFolder = parent
	x.testPlay.StarterMods = func(string) launch.StarterMods {
		return launch.StarterMods{GameMods: launch.GameMods{On: []string{"faces", "ambush"}}}
	}
	pageStep(t, s, "package", "requires", "faces")
	value := strconv.Itoa(int(mod.DollValue("mfighter", otherFace)))
	pageStep(t, s, ui.ModDollsScope, dollImportKey, value)
	pageKept(t, s, ui.ModDollsScope, dollImportKey, value)
	choices, icons := s.figureFaces("mfighter")
	if !hasFace(choices, 64) || !hasFace(choices, 65) || icons[64] == nil || icons[65] == nil {
		t.Fatal("the card must offer both the required and the imported doll")
	}
	if names := importedNames(x.mod.loaded.Data, x.mod.id); !slices.Equal(names, []string{"mfighter 65"}) {
		t.Fatalf("publish warns about %v", names)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if rows := x.modDollList(s.workspace); len(rows) != 1 || rows[0].Mod != "faces" || rows[0].Face != 64 {
		t.Fatal("undo should leave only the required doll")
	}
}

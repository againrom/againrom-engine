package game

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/internal/witness"
	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/render/text"
	"againrom/pkg/ui"
)

// moveOldProject is the older-layout mod of form opened as the editor's
// project, its speaker picture a real picture on the old path
// speakers/karl.png.
func moveOldProject(t *testing.T, formName string) (*mapInspectionEdits, string, map[string]string) {
	t.Helper()
	_, s, dir, moves := moveOldEditor(t, formName)
	return s, dir, moves
}

// moveOldEditor is moveOldProject with the editor that holds the project.
func moveOldEditor(t *testing.T, formName string) (*ui.MapEditor, *mapInspectionEdits, string, map[string]string) {
	t.Helper()
	for _, form := range oldLayoutForms {
		if form.name != formName {
			continue
		}
		f, e := workspaceFixture(t)
		dir := writeEditorMod(t, t.TempDir(), form.decl)
		for name, body := range form.files {
			file := filepath.Join(dir, filepath.FromSlash(name))
			b := []byte(body)
			switch body {
			case "map":
				b = e.Document().SourceBytes
			case "png":
				writeTestPlayInput(t, file, nil)
				b = speakerPNG(t, file, color.RGBA{R: 9, G: 8, B: 7, A: 255})
			}
			writeTestPlayInput(t, file, b)
		}
		return e, selectProject(t, f, e, dir, form.opened), dir, form.moves
	}
	t.Fatalf("no form %s", formName)
	return nil, nil, "", nil
}

// The mod window's button row holds the button and pressing it moves the
// files; with AGAINROM_MOVEOLD_FRAMES set the window is drawn at 1920x1080
// into that folder before the press.
func TestModWindowMoveOldPathsButton(t *testing.T) {
	if root := os.Getenv("AGAINROM_ASSETS"); root != "" && os.Getenv("AGAINROM_MOVEOLD_FRAMES") != "" {
		a, err := OpenArchives(root)
		if err != nil {
			t.Fatal(err)
		}
		font, err := LoadFont(a.Containers, DefaultFont, FontShades)
		if err != nil {
			t.Fatal(err)
		}
		font.Selector = LanguageSelector(a.Containers)
		body, err := LoadFont(a.Containers, DocumentFont, FontCoverage)
		if err != nil {
			body = font
		}
		body.Selector = font.Selector
		workspaceFonts = []*text.Font{font, body}
		t.Cleanup(func() { workspaceFonts = nil })
	}
	e, s, dir, _ := moveOldEditor(t, "assembled")
	e.Layout(1920, 1080)
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	if !e.FocusModField(modMoveOldKey) {
		t.Fatal("the mod window has no Move old paths button")
	}
	_ = s
	if out := os.Getenv("AGAINROM_MOVEOLD_FRAMES"); out != "" {
		pic := e.ChromeImage()
		if !pic.Bounds().Eq(image.Rect(0, 0, 1920, 1080)) {
			t.Fatalf("the window is drawn %v", pic.Bounds())
		}
		witness.PNG(t, filepath.Join(out, "mod-window-moveold-1920x1080.png"), pic)
	}
	if err := e.Key("enter"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", "speakers", "karl.png")); err != nil {
		t.Errorf("the button moved nothing: %v", err)
	}
}

// The button moves the mission files into the maps folder and the speaker
// picture into assets/speakers, rewrites the rows that name them and nothing
// else; the check then names no old path, every language reads the same maps
// and pages, and the packed mod holds the moved files.
func TestMoveOldPathsCarriesEveryRowFileIntoTheTree(t *testing.T) {
	for _, name := range []string{"package", "added", "assembled"} {
		t.Run(name, func(t *testing.T) {
			s, dir, moves := moveOldProject(t, name)
			if name == "assembled" {
				moves = map[string]string{"speakers/karl.png": "assets/speakers/karl.png"}
				for from, to := range oldLayoutForms[2].moves {
					moves[from] = to
				}
			}
			before := tree(t, dir)
			viewBefore, warned := layoutView(t, mod.Load(dir))
			if len(oldPaths(warned)) == 0 {
				t.Fatalf("the check names no old path before the move: %q", warned)
			}
			if _, err := s.SetWorkspaceField("package", modMoveOldKey, ""); err != nil {
				t.Fatal(err)
			}
			after := tree(t, dir)
			for from, to := range moves {
				if body, ok := before[from]; !ok || after[to] != body || after[from] != "" {
					t.Errorf("%s did not move to %s", from, to)
				}
			}
			if len(after) != len(before) {
				t.Errorf("the move left %d files of %d", len(after), len(before))
			}
			if name == "assembled" {
				want := "[[speaker]]\nid = 20001\nname = 'Karl'\npicture = \"assets/speakers/karl.png\"\nmap = \"maps/en/map.alm\" # bound\nunit = 7\n"
				if after[mod.SpeakersFile] != want {
					t.Errorf("the speakers file is\n%s\nwant\n%s", after[mod.SpeakersFile], want)
				}
			}
			opened, err := mod.OpenTree(dir)
			if err != nil {
				t.Fatal(err)
			}
			described, err := opened.Describe()
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range described.Warnings {
				if strings.Contains(w, "uses an old path") {
					t.Errorf("the check still warns: %s", w)
				}
			}
			if len(described.OldPaths) != 0 {
				t.Errorf("old paths remain: %v", described.OldPaths)
			}
			for _, to := range moves {
				if !described.Admits(to) {
					t.Errorf("the tree does not admit %s", to)
				}
			}
			viewAfter, warned := layoutView(t, mod.Load(dir))
			if len(oldPaths(warned)) != 0 || !reflect.DeepEqual(viewAfter, viewBefore) {
				t.Errorf("the mod reads\n%q %q\nafter the move, before\n%q", viewAfter, warned, viewBefore)
			}
			if packed, _ := layoutView(t, packedEntry(t, dir)); !reflect.DeepEqual(packed, viewBefore) {
				t.Errorf("the packed mod reads\n%q\nwant\n%q", packed, viewBefore)
			}
			// A second press finds nothing to move and changes nothing.
			if _, err := s.SetWorkspaceField("package", modMoveOldKey, ""); err != nil {
				t.Fatal(err)
			}
			if s.saveNote != s.inspector.word("editor.mod.nomove") || !reflect.DeepEqual(after, tree(t, dir)) {
				t.Errorf("the second press said %q or changed the mod", s.saveNote)
			}
		})
	}
}

// A target that holds a different file refuses the whole move, naming both
// paths, and writes and removes nothing.
func TestMoveOldPathsRefusesToWriteOverADifferentFile(t *testing.T) {
	s, dir, _ := moveOldProject(t, "assembled")
	writeTestPlayInput(t, filepath.Join(dir, "assets", "speakers", "karl.png"), []byte("another picture"))
	before := tree(t, dir)
	_, err := s.SetWorkspaceField("package", modMoveOldKey, "")
	if err == nil || !strings.Contains(err.Error(), "speakers/karl.png") || !strings.Contains(err.Error(), "assets/speakers/karl.png") {
		t.Fatalf("the move answers %v, want a refusal naming both paths", err)
	}
	if !reflect.DeepEqual(before, tree(t, dir)) {
		t.Error("a refused move changed the mod")
	}
}

// A file another program changed, removed or made after the mod was opened
// refuses the move, named, with the folder left as it was; the reopened mod
// moves and keeps what the other program wrote.
func TestMoveOldPathsRefusesAFileAnotherProgramTouched(t *testing.T) {
	const line = "# a line of another program\n"
	for _, c := range []struct {
		name, file string
		touch      func(t *testing.T, path string)
	}{
		{"changed", mod.MissionsFile, func(t *testing.T, path string) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeTestPlayInput(t, path, append(b, line...))
		}},
		{"removed", mod.MissionsFile, func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}},
		{"moved file removed", "mission/map.alm", func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}},
		{"newly made", mod.SpeakersFile, func(t *testing.T, path string) {
			writeTestPlayInput(t, path, []byte(line+"[[speaker]]\nid = 20001\nname = 'Karl'\nmap = 'mission/map.alm'\nunit = 7\n"))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, dir, _ := moveOldProject(t, "package")
			c.touch(t, filepath.Join(dir, filepath.FromSlash(c.file)))
			before := tree(t, dir)
			_, err := s.SetWorkspaceField("package", modMoveOldKey, "")
			if err == nil || !strings.Contains(err.Error(), c.file) {
				t.Fatalf("the move answers %v, want a refusal naming %s", err, c.file)
			}
			if !reflect.DeepEqual(before, tree(t, dir)) {
				t.Error("a refused move changed the mod")
			}
			if c.name != "changed" {
				return
			}
			if err := s.inspector.SetMod(dir); err != nil {
				t.Fatal(err)
			}
			s.joinMod()
			if _, err := s.SetWorkspaceField("package", modMoveOldKey, ""); err != nil {
				t.Fatal(err)
			}
			after := tree(t, dir)
			if !strings.Contains(after[mod.MissionsFile], line) || after["maps/map.alm"] == "" {
				t.Errorf("the reopened mod moved to %q", after[mod.MissionsFile])
			}
		})
	}
}

// The move carries a creature's sheet with its outline, colour tables,
// picture and sounds, and a .256 body sheet with its outline, keeping each
// old folder under the kind's folder; the check names only the unread file,
// and the loaded bytes, folder and packed, stay the same.
func TestMoveOldPathsCarriesCreatureAndBodyCompanions(t *testing.T) {
	_, s, dir, _ := moveOldEditor(t, "package")
	sheet := func(tint color.RGBA) []byte {
		return synth.Sheet256(synth.Sheet256Options{Palette: []color.RGBA{{}, tint}, Frames: []synth.Frame256{{Width: 2, Height: 2}, {Width: 2, Height: 2}}})
	}
	files := map[string][]byte{
		"gfx/bear/bear.256":                  sheet(color.RGBA{R: 0x10, A: 0xff}),
		"gfx/bear/spritesb.256":              sheet(color.RGBA{G: 0x20, A: 0xff}),
		"gfx/bear/palette.pal":               synthBMP8(1, 1, 1),
		"gfx/bear/palette2.pal":              synthBMP8(1, 1, 2),
		"gfx/bear/info.bmp":                  synthBMP8(4, 4, 3),
		"gfx/bear/sound1.wav":                speechWAV(1),
		"gfx/bear/sound2.wav":                speechWAV(2),
		"assets/creatures/wolf/sprites.256":  sheet(color.RGBA{B: 0x30, A: 0xff}),
		"assets/creatures/wolf/spritesb.256": sheet(color.RGBA{R: 0x40, G: 0x40, A: 0xff}),
		"assets/creatures/wolf/palette.pal":  synthBMP8(1, 1, 4),
		"assets/creatures/wolf/info.bmp":     synthBMP8(4, 4, 5),
		"assets/creatures/wolf/sound1.wav":   speechWAV(3),
		"assets/creatures/unused.pal":        synthBMP8(1, 1, 6),
		"assets/bodies/x/wolf.256":           sheet(color.RGBA{R: 0x90, A: 0xff}),
		"assets/bodies/x/sprites.256":        sheet(color.RGBA{G: 0x90, A: 0xff}),
		"assets/bodies/x/spritesb.256":       sheet(color.RGBA{B: 0x90, A: 0xff}),
		"assets/spells/a.wav":                speechWAV(4),
		"gfx/heroes/sprites.256":             sheet(color.RGBA{R: 0x50, B: 0x50, A: 0xff}),
		"gfx/heroes/spritesb.256":            sheet(color.RGBA{G: 0x60, A: 0xff}),
		"gfx/heroes_l/sprites.256":           sheet(color.RGBA{B: 0x70, A: 0xff}),
		"gfx/heroes_l/spritesb.256":          sheet(color.RGBA{R: 0x80, G: 0x80, A: 0xff}),
	}
	for rel, b := range files {
		writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(rel)), b)
	}
	creaturesSrc := strings.Join([]string{
		"# first creature on an old path",
		"[[creature]]",
		`key = "old_bear"`,
		`name = "Old Bear"`,
		`sheet = "gfx/bear/bear.256" # old sheet`,
		`info_picture = "gfx/bear/info.bmp"`,
		"sounds = [ # voices",
		`  "gfx/bear/sound1.wav", # first`,
		`  "", # silent slot`,
		`  "gfx/bear/sound2.wav",`,
		"]",
		"face = 1 # one tier",
		"stats = [1, 2, 3]",
		"",
		"# a creature already in place",
		"[[creature]]",
		`key = "wolf"`,
		`name = "Wolf"`,
		`sheet = "assets/creatures/wolf/sprites.256"`,
		`info_picture = "assets/creatures/wolf/info.bmp"`,
		`sounds = ["", "assets/creatures/wolf/sound1.wav"]`,
		"face = 1",
		"stats = [1, 2, 3]",
		"",
		"# a creature sharing its files",
		"[[creature]]",
		`key = "shared"`,
		`name = "Shared"`,
		`sheet = "assets/bodies/x/wolf.256"`,
		`sounds = ["assets/spells/a.wav"]`,
		"face = 1 # one tier",
		"stats = [1, 2, 3]",
	}, "\r\n") + "\r\n"
	bodySrc := strings.Join([]string{
		"# a body on an old path",
		"[[body]]",
		`name = "old_body"`,
		`heroes = "gfx/heroes/sprites.256" # plain`,
		`heroes_l = "gfx/heroes_l/sprites.256" # light`,
		"class = { Width = 2, Height = 2, CenterX = 1, CenterY = 1, MovePhases = 1, MoveAnimTime = [1], MoveAnimFrame = [0], AttackPhases = 1, AttackAnimTime = [1], AttackAnimFrame = [0] } # keys",
		"",
		"# a body already in place",
		"[[body]]",
		`name = "placed_body"`,
		`heroes = "assets/bodies/x/sprites.256"`,
		`heroes_l = "assets/bodies/x/sprites.256"`,
		"class = { Width = 2, Height = 2, CenterX = 1, CenterY = 1, MovePhases = 1, MoveAnimTime = [1], MoveAnimFrame = [0], AttackPhases = 1, AttackAnimTime = [1], AttackAnimFrame = [0] }",
	}, "\r\n") + "\r\n"
	spellsSrc := "[[spell]]\ntarget = \"Fire_Ball\"\ncast_sound = \"assets/spells/a.wav\"\n"
	writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(mod.CreaturesFile)), []byte(creaturesSrc))
	writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(mod.BodiesFile)), []byte(bodySrc))
	writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(mod.SpellsFile)), []byte(spellsSrc))
	// The move writes over no file the editor has not read: the mod is
	// opened again over the files written here.
	if err := s.inspector.SetMod(dir); err != nil {
		t.Fatal(err)
	}
	s.joinMod()

	type creatureBytes struct {
		sheet, overlay, info string
		palettes, sounds     []string
	}
	loadedCreatures := func(entry mod.Entry) map[string]creatureBytes {
		t.Helper()
		res, err := modrt.Load([]mod.Entry{entry}, "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]creatureBytes{}
		for _, c := range res.Data.Creatures.Creatures {
			got := creatureBytes{sheet: string(c.SheetBytes), overlay: string(c.OverlayBytes), info: string(c.InfoPicBytes)}
			for _, p := range c.PaletteBytes {
				got.palettes = append(got.palettes, string(p))
			}
			for _, b := range c.SoundBytes {
				got.sounds = append(got.sounds, string(b))
			}
			out[c.Key] = got
		}
		return out
	}
	type bodyBytes struct {
		heroes, heroesLight, outlineHeroes, outlineLight string
	}
	loadedBodies := func(entry mod.Entry) []bodyBytes {
		t.Helper()
		res, err := modrt.Load([]mod.Entry{entry}, "rom1-en", nil, modrt.Options{})
		if err != nil {
			t.Fatal(err)
		}
		read := func(rel string) string {
			if rel == "" {
				return ""
			}
			b, _, err := mod.ReadInside(entry.Dir, rel)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
		var out []bodyBytes
		for _, b := range res.Data.Bodies.Bodies {
			got := bodyBytes{heroes: read(b.Heroes), heroesLight: read(b.HeroesLight)}
			for _, c := range mod.BodySheetPicture.BesideNames(b.Heroes) {
				got.outlineHeroes = read(c.Path)
			}
			for _, c := range mod.BodySheetPicture.BesideNames(b.HeroesLight) {
				got.outlineLight = read(c.Path)
			}
			out = append(out, got)
		}
		return out
	}
	beforeCreatures := loadedCreatures(mod.Load(dir))
	beforeBodies := loadedBodies(mod.Load(dir))
	if len(beforeCreatures) != 3 || len(beforeBodies) != 2 {
		t.Fatalf("loaded %d creatures and %d bodies", len(beforeCreatures), len(beforeBodies))
	}
	beforeModTree, err := mod.OpenTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	beforeCheck, err := beforeModTree.Describe()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"gfx/bear/bear.256 uses an old path", "gfx/bear/info.bmp uses an old path",
		"gfx/bear/sound1.wav uses an old path", "gfx/bear/sound2.wav uses an old path",
		"assets/bodies/x/wolf.256 uses an old path", "assets/spells/a.wav uses an old path",
		"gfx/heroes/sprites.256 uses an old path", "gfx/heroes_l/sprites.256 uses an old path",
	} {
		if !slices.ContainsFunc(beforeCheck.Warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("the check before the move does not warn %q: %q", want, beforeCheck.Warnings)
		}
	}
	for _, rel := range []string{"assets/creatures/wolf/spritesb.256", "assets/creatures/wolf/palette.pal", "assets/creatures/wolf/sound1.wav",
		"assets/bodies/x/sprites.256", "assets/bodies/x/spritesb.256", "assets/spells/a.wav"} {
		if slices.ContainsFunc(beforeCheck.Warnings, func(w string) bool { return strings.HasPrefix(w, rel+":") }) {
			t.Errorf("the check before the move warns of %s: %q", rel, beforeCheck.Warnings)
		}
	}
	unread := "assets/creatures/unused.pal: no row names this file of creatures; the game does not read it"
	if !slices.Contains(beforeCheck.Warnings, unread) {
		t.Errorf("the check before the move does not name the unread file: %q", beforeCheck.Warnings)
	}
	beforeTree := tree(t, dir)
	carried := []string{
		"gfx/bear/spritesb.256", "gfx/bear/palette.pal", "gfx/bear/palette2.pal",
		"gfx/bear/sound1.wav", "gfx/bear/sound2.wav",
		"gfx/heroes/spritesb.256", "gfx/heroes_l/spritesb.256",
	}
	var gotCarried []string
	for _, f := range beforeCheck.Files {
		if f.Carried {
			gotCarried = append(gotCarried, f.Path)
		}
	}
	slices.Sort(gotCarried)
	wantCarried := slices.Clone(carried)
	slices.Sort(wantCarried)
	if !slices.Equal(gotCarried, wantCarried) {
		t.Errorf("carried files are %q, want %q", gotCarried, wantCarried)
	}
	listed, err := beforeModTree.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range carried {
		if !slices.Contains(listed, rel) {
			t.Errorf("Tree.Files leaves out %s", rel)
		}
	}
	fingerprint, err := mod.ContentDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	trimmed := filepath.Join(t.TempDir(), "trimmed")
	for rel, body := range beforeTree {
		if slices.Contains(carried, rel) {
			continue
		}
		writeTestPlayInput(t, filepath.Join(trimmed, filepath.FromSlash(rel)), []byte(body))
	}
	trimmedDigest, err := mod.ContentDigest(trimmed)
	if err != nil {
		t.Fatal(err)
	}
	if trimmedDigest != fingerprint {
		t.Errorf("the fingerprint covers carried files: %s, trimmed %s", fingerprint, trimmedDigest)
	}
	beforePacked := packedEntry(t, dir)
	packedDigest, err := mod.ContentDigest(beforePacked.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if packedDigest != fingerprint {
		t.Errorf("the packed fingerprint is %s, want %s", packedDigest, fingerprint)
	}
	for _, rel := range carried {
		if got, _, err := mod.ReadInside(beforePacked.Dir, rel); err != nil || string(got) != beforeTree[rel] {
			t.Errorf("the packed mod does not hold %s: %v", rel, err)
		}
	}
	if got := loadedCreatures(beforePacked); !reflect.DeepEqual(got, beforeCreatures) {
		t.Errorf("the packed mod before the move loads\n%+v\nwant\n%+v", got, beforeCreatures)
	}
	if got := loadedBodies(beforePacked); !reflect.DeepEqual(got, beforeBodies) {
		t.Errorf("the packed mod before the move loads bodies\n%+v\nwant\n%+v", got, beforeBodies)
	}
	if _, err := s.SetWorkspaceField("package", modMoveOldKey, ""); err != nil {
		t.Fatal(err)
	}
	afterTree := tree(t, dir)
	moved := map[string]string{
		"gfx/bear/bear.256":         "assets/creatures/gfx/bear/bear.256",
		"gfx/bear/spritesb.256":     "assets/creatures/gfx/bear/spritesb.256",
		"gfx/bear/palette.pal":      "assets/creatures/gfx/bear/palette.pal",
		"gfx/bear/palette2.pal":     "assets/creatures/gfx/bear/palette2.pal",
		"gfx/bear/info.bmp":         "assets/creatures/gfx/bear/info.bmp",
		"gfx/bear/sound1.wav":       "assets/creatures/gfx/bear/sound1.wav",
		"gfx/bear/sound2.wav":       "assets/creatures/gfx/bear/sound2.wav",
		"assets/bodies/x/wolf.256":  "assets/creatures/assets/bodies/x/wolf.256",
		"gfx/heroes/sprites.256":    "assets/bodies/gfx/heroes/sprites.256",
		"gfx/heroes/spritesb.256":   "assets/bodies/gfx/heroes/spritesb.256",
		"gfx/heroes_l/sprites.256":  "assets/bodies/gfx/heroes_l/sprites.256",
		"gfx/heroes_l/spritesb.256": "assets/bodies/gfx/heroes_l/spritesb.256",
	}
	for from, to := range moved {
		if afterTree[to] != beforeTree[from] || afterTree[from] != "" {
			t.Errorf("%s did not move to %s", from, to)
		}
	}
	shared := map[string]string{
		"assets/bodies/x/spritesb.256": "assets/creatures/assets/bodies/x/spritesb.256",
		"assets/spells/a.wav":          "assets/creatures/assets/spells/a.wav",
	}
	for from, to := range shared {
		if afterTree[to] != beforeTree[from] || afterTree[from] != beforeTree[from] {
			t.Errorf("%s was not copied to %s and kept", from, to)
		}
	}
	for _, rel := range []string{
		"assets/creatures/wolf/sprites.256", "assets/creatures/wolf/spritesb.256",
		"assets/creatures/wolf/palette.pal", "assets/creatures/wolf/info.bmp",
		"assets/creatures/wolf/sound1.wav", "assets/creatures/unused.pal",
		"assets/bodies/x/sprites.256", "assets/bodies/x/spritesb.256", "assets/spells/a.wav",
	} {
		if afterTree[rel] != beforeTree[rel] {
			t.Errorf("the move changed %s", rel)
		}
	}
	if len(afterTree) != len(beforeTree)+len(shared) {
		t.Errorf("the move left %d files of %d", len(afterTree), len(beforeTree))
	}
	creaturesWant := strings.NewReplacer(
		`"gfx/bear/bear.256"`, `"assets/creatures/gfx/bear/bear.256"`,
		`"gfx/bear/info.bmp"`, `"assets/creatures/gfx/bear/info.bmp"`,
		`"gfx/bear/sound1.wav"`, `"assets/creatures/gfx/bear/sound1.wav"`,
		`"gfx/bear/sound2.wav"`, `"assets/creatures/gfx/bear/sound2.wav"`,
		`"assets/bodies/x/wolf.256"`, `"assets/creatures/assets/bodies/x/wolf.256"`,
		`"assets/spells/a.wav"`, `"assets/creatures/assets/spells/a.wav"`,
	).Replace(creaturesSrc)
	if afterTree[mod.CreaturesFile] != creaturesWant {
		t.Errorf("the creature row is\n%s\nwant\n%s", afterTree[mod.CreaturesFile], creaturesWant)
	}
	for _, comment := range []string{"# old sheet", "# voices", "# first", "# silent slot", "# one tier", "# a creature already in place", "# a creature sharing its files"} {
		if !strings.Contains(afterTree[mod.CreaturesFile], comment) {
			t.Errorf("the moved creature file lost %q", comment)
		}
	}
	if strings.Count(afterTree[mod.CreaturesFile], "\r\n") != strings.Count(creaturesSrc, "\r\n") {
		t.Errorf("the moved creature file lost its CRLF line ends")
	}
	if strings.Count(afterTree[mod.BodiesFile], "\r\n") != strings.Count(bodySrc, "\r\n") {
		t.Errorf("the moved body file lost its CRLF line ends")
	}
	bodiesWant := strings.NewReplacer(
		`"gfx/heroes/sprites.256"`, `"assets/bodies/gfx/heroes/sprites.256"`,
		`"gfx/heroes_l/sprites.256"`, `"assets/bodies/gfx/heroes_l/sprites.256"`,
	).Replace(bodySrc)
	if afterTree[mod.BodiesFile] != bodiesWant {
		t.Errorf("the body row is\n%s\nwant\n%s", afterTree[mod.BodiesFile], bodiesWant)
	}
	afterModTree, err := mod.OpenTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	afterCheck, err := afterModTree.Describe()
	if err != nil {
		t.Fatal(err)
	}
	if len(afterCheck.OldPaths) != 0 {
		t.Errorf("old paths remain: %v", afterCheck.OldPaths)
	}
	if !slices.Contains(afterCheck.Warnings, unread) {
		t.Errorf("the check after the move does not name the unread file: %q", afterCheck.Warnings)
	}
	if slices.ContainsFunc(afterCheck.Warnings, func(w string) bool {
		return strings.Contains(w, "uses an old path") || strings.HasPrefix(w, "assets/creatures/gfx/bear/") ||
			strings.HasPrefix(w, "assets/creatures/wolf/") || strings.HasPrefix(w, "assets/bodies/") ||
			strings.HasPrefix(w, "assets/spells/")
	}) {
		t.Errorf("the check after the move warns of moved or companion files: %q", afterCheck.Warnings)
	}
	if got := loadedCreatures(mod.Load(dir)); !reflect.DeepEqual(got, beforeCreatures) {
		t.Errorf("the moved mod loads\n%+v\nwant\n%+v", got, beforeCreatures)
	}
	if got := loadedBodies(mod.Load(dir)); !reflect.DeepEqual(got, beforeBodies) {
		t.Errorf("the moved mod loads bodies\n%+v\nwant\n%+v", got, beforeBodies)
	}
	afterPacked := packedEntry(t, dir)
	if got := loadedCreatures(afterPacked); !reflect.DeepEqual(got, beforeCreatures) {
		t.Errorf("the packed moved mod loads\n%+v\nwant\n%+v", got, beforeCreatures)
	}
	if got := loadedBodies(afterPacked); !reflect.DeepEqual(got, beforeBodies) {
		t.Errorf("the packed moved mod loads bodies\n%+v\nwant\n%+v", got, beforeBodies)
	}
}

func TestMoveOldPathsKeepsSharedCreatureSounds(t *testing.T) {
	const voice = "files/common/sfx/voice/quest.wav"
	for _, tc := range []struct{ name, creature, spell, module string }{
		{"shared voice", voice, voice, "lib/voice.star"},
		{"destination is a source", "gfx/quest.wav", "assets/creatures/gfx/QUEST.wav", "lib/voice.star"},
		{"module beside dialogue", "gfx/quest.wav", "assets/spells/quest.wav", "mission/ford.dialogs/voice.star"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, e := workspaceFixture(t)
			dir := writeEditorMod(t, t.TempDir(), `[[mission]]
key = "first"
number = 25
map = "mission/ford.alm"
after = 20
party = [{character = "npc22"}]
report = "quest"
`)
			put := func(rel string, data []byte) {
				writeTestPlayInput(t, filepath.Join(dir, filepath.FromSlash(rel)), data)
			}
			put(mod.ManifestName, []byte(strings.Replace(editorModManifest, `["rom1"]`, `["rom1", "rom2"]`, 1)))
			put(tc.module, []byte("spells = \"data/spells.toml\"\n"))
			put(mod.EntryName, []byte(`load("`+tc.module+`", "spells")
def init(game, settings):
    game.data.add("data/missions.toml")
    game.data.add(spells)
`))
			put("mission/ford.alm", e.Document().SourceBytes)
			put("mission/ford.dialogs/quest.toml", []byte(`[[node]]
id = 1
en = "Hello"
voice = "sfx/voice/quest.wav"
`))
			put("assets/creatures/bear/sprites.256", spellPictureSheet256(32, color.RGBA{G: 255, A: 255}))
			put(mod.CreaturesFile, []byte(`[[creature]]
key = "bear"
name = "Bear"
sheet = "assets/creatures/bear/sprites.256"
sounds = ["`+tc.creature+`"]
face = 1
class = { Width = 2, Height = 2, CenterX = 1, CenterY = 1, MovePhases = 1, MoveAnimTime = [1], MoveAnimFrame = [0], AttackPhases = 1, AttackAnimTime = [1], AttackAnimFrame = [0] }
stats = [1, 2, 3]
`))
			put(mod.SpellsFile, []byte(`[[spell]]
target = "Fire_Ball"
cast_sound = "`+tc.spell+`"
`))
			wav := speechWAV(1000)
			for _, name := range slices.Compact([]string{voice, tc.creature, tc.spell}) {
				put(name, wav)
			}
			s := selectProject(t, f, e, dir, "mission/ford.alm")
			check := func(entry mod.Entry, game base.Game, creature, spell string) {
				t.Helper()
				res, err := modrt.Load([]mod.Entry{entry}, base.ModFamilyOf(game)+"-en", nil, modrt.Options{})
				if err != nil {
					t.Fatal(err)
				}
				if len(res.Creatures.Creatures) != 1 || len(res.Spells.Rows) != 1 || len(res.Missions.Missions) != 1 {
					t.Fatal("expected a creature, a spell and a mission")
				}
				c := res.Creatures.Creatures[0]
				if !slices.Equal(c.Sounds, []string{creature}) || len(c.SoundBytes) != 1 || !slices.Equal(c.SoundBytes[0], wav) {
					t.Fatalf("creature sounds %q, want the voice at %s", c.Sounds, creature)
				}
				cast := res.Spells.Rows[0].CastSound
				b, err := modSpellPicture(mod.SpellSound, cast, res.Spells.Pictures)
				if err != nil || cast.Path != spell || !slices.Equal(b, wav) {
					t.Fatalf("spell sound %q, want the voice at %s: %v", cast.Path, spell, err)
				}
				files := []synth.File{{Path: "text/none.txt", Data: []byte("x")}}
				a := &Archives{Base: base.Match{Profile: base.Profile{Game: game}}, Containers: townTextFS(t, files)}
				sounds := townTextFS(t, files)
				layer := newModFileLayer(a, mod.Precedence{}, sounds)
				if err := layer.serveInstallFiles(a, res.Files.Files); err != nil {
					t.Fatal(err)
				}
				m := res.Missions.Missions[0]
				if err := layer.checkDialogueVoices(m); err != nil {
					t.Fatal(err)
				}
				pages, err := m.ReportPages()
				if err != nil || len(pages) != 1 {
					t.Fatalf("report pages %d: %v", len(pages), err)
				}
				in := InstallResources{SoundBank: &SoundBank{src: sounds}}
				rec := &tavernInteriorRecorder{}
				in.playVoice(rec, "town-dialogue", pages[0].Voice)
				if got := heardVoices(rec); !slices.Equal(got, []int16{1000}) {
					t.Fatalf("%s played %v", pages[0].Voice, got)
				}
			}
			verify := func(creature, spell string) {
				t.Helper()
				for _, entry := range []mod.Entry{mod.Load(dir), packedEntry(t, dir)} {
					for _, game := range []base.Game{base.GameROM1, base.GameROM2} {
						check(entry, game, creature, spell)
					}
				}
			}
			verify(tc.creature, tc.spell)
			if _, err := s.SetWorkspaceField("package", modMoveOldKey, ""); err != nil {
				t.Fatal(err)
			}
			verify("assets/creatures/"+tc.creature, "assets/spells/quest.wav")
		})
	}
}

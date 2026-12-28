package game

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/formats/alm"
	"againrom/pkg/formats/bmp"
	"againrom/pkg/formats/pal"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// terrainAddKey is the terrain page's button that adds a ground from the
// picture its value names; a ground's fields are "<group>.<field>". The key
// differs from W's own Add button, which the same window routes by key.
const terrainAddKey = "newground"

// groundSquares is the most squares a ground's picture may hold: four
// strips of the most frames a strip takes.
const groundSquares = 4 * terrain.MaxStripFrames

// freeTerrainGroup is the first group number past the install's that rows
// leave free; false when every one is taken.
func freeTerrainGroup(rows mod.TerrainData) (int, bool) {
	for g := alm.InstallTileGroups; g < alm.TileGroupCount; g++ {
		if _, taken := rows.Group(g); !taken {
			return g, true
		}
	}
	return 0, false
}

// terrainKindWord is the editor's word for land kind class (1 to 10).
func (x *MapInspector) terrainKindWord(class uint8) string {
	if class < 1 || int(class) > len(mod.TerrainKinds) {
		return strconv.Itoa(int(class))
	}
	return x.word("editor.terrain." + mod.TerrainKinds[class-1])
}

// groundKind is the kind of a ground's row on the terrain page read whole:
// its fields are "ground.<group>.<field>", the page's "<group>.<field>".
const groundKind = "ground"

type terrainRowAt = recordAt[mod.TerrainGroup]

var groundNameBytes = [2]int{1, 32}

// terrainRows is the terrain page: the button that adds a ground, the pressed
// mod ground's controls, then one grid of every ground, the game's then the
// mod's. Read and written whole it has each mod ground's controls.
var terrainRows = pageRows{files: heldFiles(mod.TerrainFile),
	full: func(_ *mapInspectionEdits, key string) string {
		if key == terrainAddKey || key == terrainGridKey {
			return key
		}
		return groundKind + "." + key
	},
	records: []pageRecords{
		pageOwn("editor.terrain.", fieldRow[mod.Data]{key: terrainAddKey, word: "add", file: addGround, show: func(at *pageAt) shown {
			if _, ok := freeTerrainGroup(at.d.Terrain); !ok {
				return shown{at.x.pageLine(ui.NoteInfo, "full", "", at.x.word("editor.terrain.full"))}
			}
			return at.picks("png", "bmp")
		}}),
		&recordKind[mod.TerrainGroup]{words: "editor.terrain.", pageKind: pageKind{name: groundKind, ids: func(_ *mapInspectionEdits, d mod.Data) []string {
			return rowKeys(d.Terrain.Groups, func(g mod.TerrainGroup) string { return strconv.Itoa(g.Group) })
		}},
			list: func(at *fieldAt) *[]mod.TerrainGroup { return &at.d.Terrain.Groups },
			place: func(at *fieldAt) int {
				return slices.IndexFunc(at.d.Terrain.Groups, func(g mod.TerrainGroup) bool { return strconv.Itoa(g.Group) == at.id })
			},
			one: func(at *fieldAt) (string, string) {
				id := strconv.Itoa(at.chosenGround())
				return id, id + "."
			},
			gone: func(key string) error {
				return wordErr("editor.terrain.err.gone", strings.TrimPrefix(key, groundKind+"."))
			},
			head: func(at *terrainRowAt) string { return at.r.Name },
			rows: []fieldRow[mod.TerrainGroup]{
				{key: "state", word: "incomplete", show: func(at *terrainRowAt) shown {
					return at.only(at.x.heldGroundWords(*at.r) == nil, func() shown { return at.line(ui.NoteWarning, at.label()) })
				}},
				{key: "name", show: func(at *terrainRowAt) shown {
					f := at.typed(at.r.Name)
					f[0].ByteBounds = &groundNameBytes
					return f
				}, set: func(at *terrainRowAt) error {
					if len(at.value) < groundNameBytes[0] || len(at.value) > groundNameBytes[1] {
						return wordErr("editor.terrain.err.name")
					}
					at.r.Name = at.value
					return nil
				}},
				{key: "kind", show: func(at *terrainRowAt) shown {
					return at.choice(int64(at.r.Class), at.x.groundChoices(false)...)
				}, set: groundNumber(1, len(mod.TerrainKinds), func(at *terrainRowAt, n int) error {
					if at.r.Secondary != 0 {
						if err := at.x.stripsFit(at.r.Group, n == mod.TerrainWater, "editor.terrain.err.layout", at.r.Name); err != nil {
							return err
						}
					}
					at.r.Class = uint8(n)
					return nil
				})},
				{key: "secondary", show: func(at *terrainRowAt) shown {
					return at.choice(int64(at.r.Secondary), at.x.groundChoices(true)...)
				}, set: groundNumber(0, len(mod.TerrainKinds), func(at *terrainRowAt, n int) error {
					if n != 0 {
						if err := at.x.stripsFit(at.r.Group, at.r.Class == mod.TerrainWater, "editor.terrain.err.layout", at.r.Name); err != nil {
							return err
						}
					}
					at.r.Secondary = uint8(n)
					return nil
				})},
				// A joint's water is the game's or a water row that names its
				// shore; its strips are a water row with no shore and no joint.
				{key: "water", word: "joint", show: func(at *terrainRowAt) shown {
					return at.joint(at.r.Class, int64(at.r.Water), func(o mod.TerrainGroup) bool { return o.Secondary != 0 }, at.x.textChoice(mod.TerrainWater, at.x.terrainKindWord(mod.TerrainWater)))
				}, set: groundNumber(0, math.MaxInt, func(at *terrainRowAt, n int) error {
					if at.r.Water = n; n == 0 {
						at.r.WaterStrips = 0
					}
					return nil
				})},
				{key: "water_strips", word: "editor.terrain.joint.strips", show: func(at *terrainRowAt) shown {
					return at.joint(at.r.Class, int64(at.r.WaterStrips), func(o mod.TerrainGroup) bool { return o.Secondary == 0 && o.Water == 0 })
				}, set: groundNumber(0, math.MaxInt, func(at *terrainRowAt, n int) error {
					if n == 0 {
						at.r.Water, at.r.WaterStrips = 0, 0
						return nil
					}
					if o, ok := at.d.Terrain.Group(n); ok {
						if err := at.x.stripsFit(n, true, "editor.terrain.err.jointlayout", o.Name); err != nil {
							return err
						}
					}
					if at.r.WaterStrips = n; at.r.Water == 0 {
						at.r.Water = mod.TerrainWater
					}
					return nil
				})},
				{key: "remove", show: (*terrainRowAt).action, set: func(at *terrainRowAt) error {
					g := at.r.Group
					if painted := at.s.groupPainters(g); len(painted) > 0 {
						return wordErr("editor.terrain.err.painted", at.r.Name, strings.Join(painted, ", "))
					}
					err := removeRecord(at)
					for b := range 4 {
						if err == nil {
							err = at.k.drop(modStripFile(g, b))
						}
					}
					return err
				}},
			}},
		pageOwn("editor.terrain.", fieldRow[mod.Data]{key: terrainGridKey, show: showGrounds, press: func(at *fieldAt) (*ui.InspectionDocument, error) {
			g, err := strconv.Atoi(at.value)
			if err == nil {
				at.s.ground = g
			}
			return nil, err
		}}),
	}}

// chosenGround is the ground whose controls the page shows: the pressed one,
// the first of the mod's when it holds that one no more.
func (at *fieldAt) chosenGround() int {
	groups := at.d.Terrain.Groups
	if _, held := at.d.Terrain.Group(at.s.ground); !held && len(groups) > 0 && at.s.ground >= 0 {
		return groups[0].Group
	}
	return at.s.ground
}

// heldGroundWords are the tile words of ground g over the strips the mod
// holds; nil while a strip is missing.
func (x *MapInspector) heldGroundWords(g mod.TerrainGroup) []uint16 {
	held := x.mod.strips[g.Group]
	if slices.Contains(held[:], 0) {
		return nil
	}
	g.Frames = held
	return groupWords(g)
}

// groundChoices are the kinds of land; with none, what may lie under a
// ground: no water, and nothing first.
func (x *MapInspector) groundChoices(none bool) []ui.InspectionChoice {
	var out []ui.InspectionChoice
	if none {
		out = append(out, x.textChoice(0, x.word("editor.terrain.secondary.none")))
	}
	for i := range mod.TerrainKinds {
		if !none || i+1 != mod.TerrainWater {
			out = append(out, x.textChoice(int64(i+1), x.terrainKindWord(uint8(i+1))))
		}
	}
	return out
}

// groundNumber takes a number of lo to hi for set.
func groundNumber(lo, hi int, set func(at *terrainRowAt, n int) error) func(at *terrainRowAt) error {
	return func(at *terrainRowAt) error {
		n, err := at.whole(lo, hi, at.gone)
		if err == nil {
			err = set(at, n)
		}
		return err
	}
}

// joint is a water ground's choice of v among none, more and the other water
// grounds that fit; nothing for land.
func (at *fieldAt) joint(class uint8, v int64, fits func(o mod.TerrainGroup) bool, more ...ui.InspectionChoice) shown {
	if class != mod.TerrainWater {
		return nil
	}
	choices := append([]ui.InspectionChoice{at.x.textChoice(0, at.x.word("editor.terrain.secondary.none"))}, more...)
	for _, o := range at.d.Terrain.Groups {
		if strconv.Itoa(o.Group) != at.id && o.Class == mod.TerrainWater && fits(o) {
			choices = append(choices, at.x.textChoice(int64(o.Group), o.Name))
		}
	}
	return at.choice(v, choices...)
}

// showGrounds is the grid of every ground, each with its variations as its
// hover pictures.
func showGrounds(at *pageAt) shown {
	x := at.x
	grid := ui.InspectionField{Key: at.key, Label: at.label(), Grid: true, Value: int64(at.chosenGround()),
		Icons: map[int64]*image.RGBA{}, Variations: map[int64][]*image.RGBA{}, Captions: map[int64]string{}}
	gameCells, modCells := ui.InspectionChoiceGroup{Head: x.word("editor.terrain.captiongame")}, ui.InspectionChoiceGroup{Head: x.word("editor.terrain.captionmod")}
	cell := func(value int64, name string, words []uint16) {
		grid.Choices = append(grid.Choices, x.textChoice(value, name))
		if value < 0 {
			gameCells.Values = append(gameCells.Values, value)
		} else {
			modCells.Values = append(modCells.Values, value)
			grid.Captions[value] = name
		}
		for _, w := range words {
			if pic := swatchOf(x.tiles, w); pic != nil {
				grid.Variations[value] = append(grid.Variations[value], pic)
			}
		}
		if len(grid.Variations[value]) > 0 {
			grid.Icons[value] = grid.Variations[value][0]
		}
	}
	for i, p := range mapedit.Palette {
		cell(int64(-i-1), x.terrainKindWord(p.Class), mapedit.Variants(p.Class))
	}
	for _, g := range at.d.Terrain.Groups {
		cell(int64(g.Group), g.Name, x.heldGroundWords(g))
	}
	grid.Groups = []ui.InspectionChoiceGroup{gameCells}
	if len(modCells.Values) > 0 {
		grid.Groups = append(grid.Groups, modCells)
	}
	return shown{grid}
}

// terrainGridKey is the terrain page's grid of grounds; a press picks the
// ground whose controls the page shows above it.
const terrainGridKey = "grounds"

// stripsFit refuses a ground g whose held strips fall short of the blend
// layout of water or of land, in the page's word with the ground's name and
// the frames each column needs.
func (x *MapInspector) stripsFit(g int, water bool, word, name string) error {
	held, need := x.mod.strips[g], mapedit.BlendFrames(water)
	for b := range need {
		if held[b] < need[b] {
			return wordErr(word, name, need[0], need[1], need[2], need[3])
		}
	}
	return nil
}

// addGround adds a ground from the host picture the value names: its squares
// in four strips of one colour table, the first free group, and a row of land
// kind 1 named for the file with the picture's average colour on the minimap.
// The page then shows the ground.
func addGround(at *pageAt) (pageImport, error) {
	x, source := at.x, at.value
	if source == "" {
		return pageImport{}, wordErr("editor.terrain.err.nofile")
	}
	g, ok := freeTerrainGroup(at.d.Terrain)
	if !ok {
		return pageImport{}, wordErr("editor.terrain.full")
	}
	file := filepath.Base(source)
	unread := func(err error) error { return wordErr("editor.terrain.err.picture", file, err) }
	data, err := x.hostFileBytes(source, mod.MaxFileBytes, func([]byte) error { return nil }, unread(wordErr("editor.err.afolder")))
	if err != nil {
		return pageImport{}, err
	}
	pic, err := modPictureRGBA(data, groundPictureRule)
	if err != nil {
		var wrong *wrongPictureSize
		if errors.As(err, &wrong) {
			if !wrong.aligned {
				return pageImport{}, wordErr("editor.terrain.err.size", file, wrong.got.X, wrong.got.Y)
			}
			return pageImport{}, wordErr("editor.terrain.err.count", file, wrong.count, groundSquares)
		}
		return pageImport{}, unread(err)
	}
	strips, err := groundStrips(pic)
	if err != nil {
		return pageImport{}, unread(err)
	}
	var files []modDraftFile
	for b, data := range strips {
		if !mod.HeldDraft(modStripFile(g, b)) {
			return pageImport{}, wordErr("editor.err.nokind.held", modStripFile(g, b))
		}
		files = append(files, modDraftFile{modStripFile(g, b), data})
	}
	slices.SortFunc(files, func(a, b modDraftFile) int { return strings.Compare(a.rel, b.rel) })
	row := mod.TerrainGroup{Group: g, Class: 1, Name: groundName(file), Minimap: averageColour(pic), HasMinimap: true}
	return at.brings(files, false, func(at *pageAt, _ []string) error {
		at.d.Terrain.Groups = append(at.d.Terrain.Groups, row)
		at.s.ground = g
		return nil
	}), nil
}

// groundStrips are the four strips of the squares of pic, a whole number of
// cells each way, in reading order: square i goes to strip i mod 4, and with
// fewer than four squares strip b takes square b mod their count. Every
// strip shares the one colour table the reduction makes.
func groundStrips(pic *image.RGBA) ([4][]byte, error) {
	var out [4][]byte
	reduced, err := pal.Reduce(pic, pal.EntryCount)
	if err != nil {
		return out, err
	}
	across := pic.Bounds().Dx() / terrain.CellSize
	n := across * (pic.Bounds().Dy() / terrain.CellSize)
	for b := range out {
		var squares []int
		for i := b; i < n; i += 4 {
			squares = append(squares, i)
		}
		if n < 4 {
			squares = []int{b % n}
		}
		strip := image.NewPaletted(image.Rect(0, 0, terrain.CellSize, terrain.CellSize*len(squares)), reduced.Palette)
		for k, i := range squares {
			at := image.Pt(i%across*terrain.CellSize, i/across*terrain.CellSize)
			draw.Draw(strip, image.Rect(0, k*terrain.CellSize, terrain.CellSize, (k+1)*terrain.CellSize), reduced, at, draw.Src)
		}
		if out[b], err = bmp.EncodePaletted(strip); err != nil {
			return out, err
		}
	}
	return out, nil
}

// averageColour is the mean colour of pic's pixels.
func averageColour(pic *image.RGBA) color.RGBA {
	var sum [3]int
	n := 0
	for i := 0; i+3 < len(pic.Pix); i += 4 {
		sum[0], sum[1], sum[2] = sum[0]+int(pic.Pix[i]), sum[1]+int(pic.Pix[i+1]), sum[2]+int(pic.Pix[i+2])
		n++
	}
	mean := func(v int) uint8 { return uint8((v + n/2) / max(1, n)) }
	return color.RGBA{R: mean(sum[0]), G: mean(sum[1]), B: mean(sum[2]), A: 0xff}
}

// groundName is a new ground's name: the picture's file name without its
// extension, cut to the 32 bytes a name takes.
func groundName(file string) string {
	name := strings.TrimSpace(strings.TrimSuffix(file, filepath.Ext(file)))
	for len(name) > 32 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if strings.TrimSpace(name) == "" {
		return "ground"
	}
	return name
}

// groupPainters are the mod's maps that paint tile group g.
func (s *mapInspectionEdits) groupPainters(g int) []string {
	return s.mapsHolding(func(m *alm.Map) bool {
		return slices.ContainsFunc(m.Tiles, func(w uint16) bool { return alm.TileGroup(w) == g })
	})
}

// mapsHolding are the mod's maps that hold what holds says of the map: the
// map these edits hold as it stands, every other map as the project or the
// folder holds it. A map that cannot be read is named too.
func (s *mapInspectionEdits) mapsHolding(holds func(*alm.Map) bool) []string {
	d := s.project0()
	if d == nil {
		return nil
	}
	view := projectView(nil, d.Files)
	own := namefold.ModTree(s.ownMap())
	paints := func(m *alm.Map) bool { return m != nil && holds(m) }
	var out []string
	for _, e := range s.modMaps() {
		for _, rel := range e.Files {
			var m *alm.Map
			unread := false
			if own != "" && namefold.ModTree(rel) == own && s.model != nil {
				m, _ = s.model.Map()
			} else {
				b, drafted := view.Draft(rel)
				var err error
				if !drafted {
					b, err = modDataFile(s.inspector.mod.dir, rel)
				}
				if err != nil {
					unread = true
				} else if model, openErr := s.inspector.openModel(b); openErr != nil {
					unread = true
				} else if m, err = model.Map(); err != nil {
					unread = true
				}
			}
			if unread || paints(m) {
				out = append(out, rel)
				break
			}
		}
	}
	return out
}

// kindFiles is one draft step's hold on the project w's files of the kinds
// the project holds whole (mod.HeldDraft); a file of another kind is
// refused. replace answers the held-file question yes.
type kindFiles struct {
	s         *mapInspectionEdits
	w         *editorWorkspaceState
	replace   bool
	questions *ui.WorkspaceConfirmation
	approved  *ui.WorkspaceConfirmation
	// before is the files the step found (editKind); nil for none.
	before map[string][]byte
}

func (k kindFiles) collectQuestions(edit func(kindFiles) error) error {
	k.questions = &ui.WorkspaceConfirmation{}
	if err := edit(k); err != nil {
		return err
	}
	if k.approved != nil {
		if *k.approved != *k.questions {
			return wordErr("editor.mod.noquestion")
		}
		return nil
	}
	if k.questions.Action != "" {
		return k.questions
	}
	return nil
}

func (k kindFiles) question(ask *ui.WorkspaceConfirmation) error {
	if ask == nil || k.replace {
		return nil
	}
	if k.questions == nil {
		return ask
	}
	if k.questions.Action == "" {
		*k.questions = *ask
	} else {
		k.questions.Message += "\n" + ask.Message
	}
	return nil
}

// editKind is one draft step of the project's files of the held kinds:
// edit writes them through k; the answer to a held-file question repeats it.
func (s *mapInspectionEdits) editKind(edit func(k kindFiles) error) (*ui.InspectionDocument, error) {
	return s.editKindReplacing(edit, false)
}

// editKindReplacing is editKind answering a held-file question replace.
func (s *mapInspectionEdits) editKindReplacing(edit func(k kindFiles) error, replace bool) (*ui.InspectionDocument, error) {
	m := s.inspector.mod
	d, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		if err := w.openProject(m); err != nil {
			return err
		}
		before := map[string][]byte{}
		if s.workspace != nil && s.workspace.Project != nil {
			before = s.workspace.Project.Files
		}
		return edit(kindFiles{s: s, w: w, replace: replace, before: before})
	})
	var ask *ui.WorkspaceConfirmation
	if errors.As(err, &ask) {
		s.assetAsk = &modAssetRequest{again: func() (*ui.InspectionDocument, error) { return s.editKindReplacing(edit, true) }}
	}
	return d, err
}

// put makes out the draft of the file rel names.
func (k kindFiles) put(rel string, out []byte) error {
	if !mod.HeldDraft(rel) && (rel == "" || rel != k.w.Project.ScriptEntry) {
		return wordErr("editor.err.nokind.held", rel)
	}
	k.w.Project.Files[rel] = out
	return nil
}

// rowText is a page's text lookup over the project d.
type rowText func(d *editorModDocument) (func(key string) (string, bool), error)

// heldRows is the records of the held files rels name in the project d
// (nil: the mod's), each read by its kind's row; text, when set, is the
// lookup a kind citing text asks.
func (s *mapInspectionEdits) heldRows(d *editorModDocument, text rowText, rels ...string) (mod.Data, error) {
	return s.inspector.heldRows(d, text, rels...)
}

func (x *MapInspector) heldRows(d *editorModDocument, text rowText, rels ...string) (mod.Data, error) {
	m := x.mod
	if d == nil {
		var err error
		if d, err = m.document(); err != nil {
			return mod.Data{}, err
		}
	}
	r, err := m.dataReader(x.pageLanguage(), projectView(nil, d.Files).Draft)
	if err != nil {
		return mod.Data{}, err
	}
	var out mod.Data
	if text != nil {
		look, err := text(d)
		if err != nil {
			return out, err
		}
		r.Text = look
	}
	return out, readHeldRows(r, &out, d.Files, rels...)
}

// readHeldRows reads into out the records files holds under rels, each
// through its kind's reader.
func readHeldRows(r mod.DataReader, out *mod.Data, files map[string][]byte, rels ...string) error {
	for _, rel := range rels {
		kind, ok := mod.WrittenKind(rel)
		if !ok {
			return wordErr("editor.err.nokind.written", rel)
		}
		if err := kind.ReadHeld(r, out, rel, files[rel]); err != nil {
			return err
		}
	}
	return nil
}

// editRows is the one page step of the held files rels name: it reads
// their records (heldRows), lets edit change them, and writes each file
// through its kind's writer over the draft's bytes. A file whose bytes
// change is put, or leaves the mod when it writes blank: each writer reads
// its file back as the records given, so a blank file holds none.
func (k kindFiles) editRows(text rowText, rels []string, edit func(*mod.Data) error) error {
	d, err := k.s.heldRows(k.w.Project, text, rels...)
	if err != nil {
		return err
	}
	d.Before = k.w.Project.data().Before
	if err := edit(&d); err != nil {
		return err
	}
	for _, rel := range rels {
		src := k.w.Project.Files[rel]
		out, err := writeHeld(rel, src, d)
		switch {
		case err != nil:
		case bytes.Equal(out, src):
		case strings.TrimSpace(string(out)) == "":
			err = k.drop(rel)
		default:
			err = k.put(rel, out)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// writeHeld is the file source of rel's kind with the records of data.
func writeHeld(rel string, source []byte, data mod.Data) ([]byte, error) {
	kind, ok := mod.WrittenKind(rel)
	if !ok {
		return nil, wordErr("editor.err.nokind.written", rel)
	}
	return kind.Write(rel, source, data)
}

// namesFile reports that one of names is the file rel of the mod's folder,
// which matches names without letter case.
func namesFile(rel string, names ...string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return namefold.ModTree(n) == namefold.ModTree(rel) })
}

// drop takes the file rel names out of the project: the next save removes
// it from the folder when the folder holds it.
func (k kindFiles) drop(rel string) error {
	if !mod.HeldDraft(rel) {
		return wordErr("editor.err.nokind.held", rel)
	}
	for _, name := range slices.Collect(maps.Keys(k.w.Project.Files)) {
		if mod.FoldAddress(name) == mod.FoldAddress(rel) {
			delete(k.w.Project.Files, name)
		}
	}
	if st, err := os.Stat(filepath.Join(k.s.inspector.mod.dir, filepath.FromSlash(rel))); err == nil && !st.IsDir() {
		k.w.Project.Files[rel] = nil
	}
	return nil
}

// modStripFile is the mod file of tile group g's strip in column b.
func modStripFile(g, b int) string {
	return mod.FilesDir + "/" + mod.CommonFiles + "/" + terrain.GroupStripPath(g, b)
}

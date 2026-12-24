package game

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	terrain "againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// structuresAddKey is the Structures page's adder, and structureImportKey
// its choice of a class of the other game; the value is the class ID.
const (
	structuresAddKey   = "newstructure"
	structureImportKey = "structureimport"
)

// structureAssets is the folder under assets that holds a mod's structure
// pictures.
const structureAssets = "structures"

// structureHealthDefault is the health a new class starts with.
const structureHealthDefault = 100

// structurePicture is a picture a class has: its key on the page, the field
// of the row that names it and the suffix of the file an import gives it.
type structurePicture struct {
	page, field, suffix string
	of                  func(r *mod.Structure) *string
	look                func(r *mod.Structure) []byte
}

var structurePictures = []structurePicture{
	{"picture", "picture", "", func(r *mod.Structure) *string { return &r.Picture }, func(r *mod.Structure) []byte { return r.PictureBytes }},
	{"destroyed", "destroyed", "-ruin", func(r *mod.Structure) *string { return &r.Destroyed }, func(r *mod.Structure) []byte { return r.DestroyedBytes }},
	{"info", "info_picture", "-info", func(r *mod.Structure) *string { return &r.InfoPicture }, func(r *mod.Structure) []byte { return r.InfoPicBytes }},
}

// structureRowName names a row where the page shows it.
func structureRowName(r mod.Structure) string { return fmt.Sprintf("%s (%s)", r.Name, r.Key) }

type structureRowAt = recordAt[mod.Structure]

// structuresRows is the Structures page: the Add field, the other game's
// classes, then each class. Its save gate refuses a class the game cannot
// build, naming the row and what to do; it builds each class with the
// loader's own builder.
var structuresRows = pageRows{files: heldFiles(mod.StructuresFile), save: "editor.structures.err.save", records: []pageRecords{
	pageOwn("editor.structures.",
		fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says},
		fieldRow[mod.Data]{key: structuresAddKey, word: "add", show: (*pageAt).png, file: addStructure},
		fieldRow[mod.Data]{key: structureImportKey, word: "import", show: showStructureImport, file: importStructure}),
	&recordKind[mod.Structure]{pageKind: pageKind{name: "structure"}, words: "editor.structures.",
		list:  func(at *fieldAt) *[]mod.Structure { return &at.d.Structures.Structures },
		isOff: func(r *mod.Structure) bool { return r.Off },
		head:  func(at *structureRowAt) string { return structureRowName(*at.r) },
		rows: slices.Concat([]fieldRow[mod.Structure]{
			{key: "key", word: "editor.structures.key.is", off: true, show: func(at *structureRowAt) shown { return at.data(at.r.Key, fmt.Sprintf(at.label(), at.r.Key)) }},
			{key: "off", word: "isoff", off: true, when: func(r *mod.Structure) bool { return r.Off }, show: (*structureRowAt).says},
			{key: "name", show: func(at *structureRowAt) shown { return at.typed(at.r.Name) }, set: func(at *structureRowAt) error {
				if at.value == "" {
					return wordErr("editor.structures.err.noname")
				}
				at.r.Name = at.value
				at.r.SetField("name")
				return nil
			}},
			{key: "size", show: func(at *structureRowAt) shown {
				return at.line(ui.NoteNone, fmt.Sprintf(at.label(), at.r.Width, at.r.Rows()))
			}},
			{key: "height", show: func(at *structureRowAt) shown { return at.number(int64(at.r.Height)) }, set: structureNumber(1, (*mod.Structure).Rows, func(r *mod.Structure, n int) error {
				if n*r.Width > mod.MaxStructureCells {
					return wordErr("editor.structures.err.cells", r.Width*n, mod.MaxStructureCells)
				}
				r.Height = n
				return nil
			})},
			{key: "health", show: func(at *structureRowAt) shown { return at.number(int64(at.r.Health)) }, set: structureNumber(0, func(*mod.Structure) int { return mod.MaxStructureHealth }, func(r *mod.Structure, n int) error {
				r.Health = n
				return nil
			})},
			{key: "hover", show: func(at *structureRowAt) shown {
				v := int64(1)
				if at.r.NoHover {
					v = 0
				}
				return at.choice(v, at.x.wordChoices("editor.structures.hover.no", "editor.structures.hover.yes")...)
			}, set: structureNumber(0, func(*mod.Structure) int { return 1 }, func(r *mod.Structure, n int) error {
				r.NoHover = n == 0
				return nil
			})},
			{key: "card", show: showStructureCard},
		}, structurePictureRows(), []fieldRow[mod.Structure]{{key: "remove", off: true, show: (*structureRowAt).action, set: removeStructure}})},
},
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		fail := func(r mod.Structure, err error) error {
			return wordErr("editor.structures.err.save", structureRowName(r), x.inLanguage(err).Error())
		}
		records, _, err := mod.MergeStructures(held.Structures)
		if err != nil {
			return wordErr("editor.structures.err.save", mod.StructuresFile, err)
		}
		for _, r := range records {
			if _, err := modStructureClass(0, r, r.Name); err != nil {
				return fail(r, err)
			}
		}
		return nil
	}}

// structureNumber takes a number of lo to hi for the field of its key.
func structureNumber(lo int, hi func(r *mod.Structure) int, set func(r *mod.Structure, n int) error) func(at *structureRowAt) error {
	return func(at *structureRowAt) error {
		n, err := at.whole(lo, hi(at.r), wordErr("editor.structures.err.number", at.value, lo, hi(at.r)))
		if err == nil {
			err = set(at.r, n)
		}
		if err == nil {
			at.r.SetField(strings.TrimPrefix(at.key, at.prefix))
		}
		return err
	}
}

// structurePictureRows are the file line and the pick of each picture; the
// info picture shows beside them, as the card holds the other two. A
// destroyed or info picture given no value is taken away.
func structurePictureRows() []fieldRow[mod.Structure] {
	var out []fieldRow[mod.Structure]
	for _, p := range structurePictures {
		out = append(out, fieldRow[mod.Structure]{key: p.page + ".file", word: p.page, show: func(at *structureRowAt) shown { return at.pictureFile(*p.of(at.r)) }},
			fieldRow[mod.Structure]{key: p.page, show: func(at *structureRowAt) shown {
				f := at.png()
				word := ".new"
				if p.page == "destroyed" {
					word = ".replace"
					if *p.of(at.r) == "" {
						word = ".add"
					}
				}
				f[0].Label = at.x.word(at.word + word)
				return f
			}, set: func(at *structureRowAt) error {
				if p.page == "picture" {
					return wordErr("editor.structures.err.nopath")
				}
				return setStructurePicture(at, p, "")
			}, file: func(at *structureRowAt) (pageImport, error) { return importStructurePicture(at, p) }})
	}
	return append(out, fieldRow[mod.Structure]{key: "info.look", show: func(at *structureRowAt) shown { return at.look(structureLook(at.r.InfoPicBytes)) }})
}

// showStructureCard is the one row that shows a class's picture and its ruin
// picture side by side: each card holds its picture with its caption and
// replace line, or, when the picture is missing, a box that says so and
// imports on a press. The pick fields and file lines stay behind it as the
// import path and the file names.
func showStructureCard(at *structureRowAt) shown {
	return shown{{Key: at.key, ReadOnly: true, Covers: []string{at.prefix + "picture.file", at.prefix + "destroyed.file"},
		Slots: []ui.InspectionSlot{
			at.x.pictureSlot(at.prefix+"picture", "editor.structures.picture", "editor.structures.picture.none", at.r.Picture, at.r.PictureBytes),
			at.x.pictureSlot(at.prefix+"destroyed", "editor.structures.destroyed", "editor.structures.destroyed.empty", at.r.Destroyed, at.r.DestroyedBytes)}}}
}

// pictureSlot is one card of a class's picture: the picture with its caption
// and replace line, or, when the class has none, a box that says so and
// imports on a press. The words are caption and empty; have is the file.
func (x *MapInspector) pictureSlot(key, caption, empty, have string, look []byte) ui.InspectionSlot {
	slot := ui.InspectionSlot{Key: key, Caption: x.word(caption), Empty: x.word(empty), Picture: structureLook(look)}
	if have != "" {
		slot.Caption = fmt.Sprintf(x.word("editor.structures.file.is"), slot.Caption, path.Base(have))
		slot.Action = x.word("editor.structures.replace")
	}
	return slot
}

// structureLook is the picture of b to show, nil when b is none or unreadable.
func structureLook(b []byte) *image.RGBA {
	if len(b) == 0 {
		return nil
	}
	out, err := modPictureRGBA(b, plainPictureRule)
	if err != nil {
		return nil
	}
	return out
}

// rowKeys are the keys of rows.
func rowKeys[R any](rows []R, key func(R) string) []string {
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = key(r)
	}
	return keys
}

func structureKeys(rows []mod.Structure) []string {
	return rowKeys(rows, func(r mod.Structure) string { return r.Key })
}

// classKeyOf is the key a class made from the host file source takes:
// its stem in a-z, 0-9 and _, led by a letter, made free among taken.
func classKeyOf(source string, taken []string) string {
	name := namefold.Host(filepath.Base(source))
	stem := strings.TrimSuffix(name, path.Ext(name))
	var b strings.Builder
	for _, r := range stem {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	base := b.String()
	if base == "" || base[0] < 'a' || base[0] > 'z' {
		base = "s" + base
	}
	base = base[:min(len(base), 28)]
	key := base
	for n := 2; slices.Contains(taken, key); n++ {
		key = base + strconv.Itoa(n)
	}
	return key
}

// structureSize is the cells a picture of b covers, refusing a size the class
// grid cannot cut.
func (x *MapInspector) structureSize(b []byte) (image.Point, error) {
	img, err := decodeModPicture(b, structureGridRule)
	if err != nil {
		return image.Point{}, x.inLanguage(err)
	}
	cs := terrain.CellSize
	return image.Pt(img.Bounds().Dx()/cs, img.Bounds().Dy()/cs), nil
}

// fitFootprint sets row r to a picture of cells: its width, its picture
// rows, and a footprint that stays inside the picture and the cell bound.
func fitFootprint(r *mod.Structure, cells image.Point) {
	r.Width, r.FullHeight = cells.X, cells.Y
	r.Height = min(max(r.Height, 1), cells.Y)
	for r.Width*r.Height > mod.MaxStructureCells {
		r.Height--
	}
	r.SetField("width")
	r.SetField("height")
	r.SetField("full_height")
}

// addStructure is the add of a class made from the host file value: its
// picture imported, its key from the file's name, its footprint the
// picture's cells and its health the default.
func addStructure(at *pageAt) (pageImport, error) {
	if at.value == "" {
		return pageImport{}, wordErr("editor.structures.err.nopath")
	}
	key := classKeyOf(at.value, structureKeys(at.d.Structures.Structures))
	_, data, err := at.s.modAssetDraft(structureAssets, at.value, key+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	cells, err := at.x.structureSize(data)
	if err != nil {
		return pageImport{}, err
	}
	return at.s.structureRowImport(at.x.word("editor.structures.add.name"), key, data, nil, cells, cells.Y, structureHealthDefault, "", nil)
}

// structureRowImport is a class of name and key added to the structures
// file: its picture bytes and, when ruin is not nil, its ruined picture
// written into the mod's assets/structures as key.png and key-ruin.png; the
// row blocks height rows of the picture's cells cells, with the given health.
// An info picture, when info is not nil, is written as key-info.png.
func (s *mapInspectionEdits) structureRowImport(name, key string, picture, ruin []byte, cells image.Point, height, health int, origin string, info []byte) (pageImport, error) {
	rel, err := s.modAssetBytes(mod.StructurePicture.Kind, key+".png", picture)
	if err != nil {
		return pageImport{}, err
	}
	files := []modDraftFile{{rel, picture}}
	ruinRel := ""
	if ruin != nil {
		if ruinRel, err = s.modAssetBytes(mod.StructurePicture.Kind, key+structurePictureSuffix("destroyed")+".png", ruin); err != nil {
			return pageImport{}, err
		}
		files = append(files, modDraftFile{ruinRel, ruin})
	}
	infoAt := len(files)
	if info != nil {
		infoRel, err := s.modAssetBytes(mod.StructurePicture.Kind, key+structurePictureSuffix("info")+".png", info)
		if err != nil {
			return pageImport{}, err
		}
		files = append(files, modDraftFile{infoRel, info})
	}
	return pageImport{files: files, edit: func(w *editorWorkspaceState, rels []string) error {
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
			r := mod.NewStructure(key, name, rels[0], cells.X, cells.Y)
			r.Height = height
			fitFootprint(&r, cells)
			r.Health = health
			r.SetField("health")
			if origin != "" {
				r.Origin = origin
				r.SetField("origin")
			}
			if ruinRel != "" {
				r.Destroyed = rels[1]
				r.SetField("destroyed")
			}
			if info != nil {
				r.InfoPicture = rels[infoAt]
				r.SetField("info_picture")
			}
			d.Structures.Structures = append(d.Structures.Structures, r)
			return nil
		})
	}}, nil
}

// structureInfoRemoved ends the origin of a row whose info picture was taken
// away, so that a later import or placement of the class leaves it without one.
const structureInfoRemoved = ";no-info"

// structureRowOrigin is the origin of r without that mark.
func structureRowOrigin(r mod.Structure) string {
	return strings.TrimSuffix(r.Origin, structureInfoRemoved)
}

// fillStructureInfo adds to im the info picture of row's class for each of
// rows that an earlier import made of the class and left without one: the row
// is on, was not marked as cleared and still has the class's map picture.
func (s *mapInspectionEdits) fillStructureInfo(im pageImport, rows []mod.Structure, row otherStructure) (pageImport, error) {
	if row.info == nil {
		return im, nil
	}
	first := len(im.files)
	var keys []string
	for _, r := range rows {
		if r.Off || r.Origin != row.origin || r.InfoPicture != "" || !bytes.Equal(r.PictureBytes, row.picture) {
			continue
		}
		rel, err := s.modAssetBytes(mod.StructurePicture.Kind, r.Key+structurePictureSuffix("info")+".png", row.info)
		if err != nil {
			return pageImport{}, err
		}
		im.files = append(im.files, modDraftFile{rel, row.info})
		keys = append(keys, r.Key)
	}
	if len(keys) == 0 {
		return im, nil
	}
	before := im.edit
	im.edit = func(w *editorWorkspaceState, rels []string) error {
		if before != nil {
			if err := before(w, rels); err != nil {
				return err
			}
		}
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
			for i := range d.Structures.Structures {
				r := &d.Structures.Structures[i]
				if n := slices.Index(keys, r.Key); n >= 0 && r.Origin == row.origin && r.InfoPicture == "" {
					r.InfoPicture = rels[first+n]
					r.SetField("info_picture")
				}
			}
			return nil
		})
	}
	return im, nil
}

// structurePictureSuffix is the file suffix an import gives page's picture,
// as structurePictures states.
func structurePictureSuffix(page string) string {
	for _, p := range structurePictures {
		if p.page == page {
			return p.suffix
		}
	}
	return ""
}

// otherStructureClass is the other game's structure class id that an import
// offers and the palettes list: a fixed-size class whose sheet holds its whole
// grid. Nil for any other id.
func otherStructureClass(set *terrain.StructureSet, id int) (*terrain.StructureClass, bool) {
	if set == nil || id < 1 || id >= len(set.Classes) {
		return nil, false
	}
	c := set.Classes[id]
	if c == nil || c.VariableSize || c.TileWidth <= 0 || c.TileHeight <= 0 || c.FullHeight <= 0 || len(c.Frames) < c.TileWidth*c.FullHeight {
		return nil, false
	}
	return c, true
}

// otherObjectClass is the other game's object class placement byte b that an
// import offers: a class the catalog names with a drawn frame.
func otherObjectClass(set *terrain.StaticSet, b int) (*terrain.StaticClass, bool) {
	if set == nil || b < 1 || b > 0xff || set.Classes[b] == nil || set.Classes[b].Frame == nil {
		return nil, false
	}
	return set.Classes[b], true
}

// otherStructureValue is the palette choice value of the other game's
// structure class id: a negative value no installed kind takes.
// otherStructureOrigin is the origin key the editor writes in the mod row it
// makes for the other game's structure class id; a row written by hand does
// not carry it.
func otherStructureOrigin(id int) string { return otherStructureOriginPrefix + strconv.Itoa(id) }

const otherStructureOriginPrefix = "second-game:"

func otherStructureValue(id int) int64 { return -1 - int64(id) }

// otherStructureID is the other game's structure class id a palette choice
// value names; false for an installed kind.
func otherStructureIDOf(v int64) (int, bool) {
	if v <= -2 && v >= -256 {
		return int(-1 - v), true
	}
	return 0, false
}

// otherStructure is the mod row an import writes for one of the other game's
// structure classes: its name, the file its key comes from, the class picture
// and, when the class has them, its ruin and its info picture as PNG, its
// footprint in cells, its picture rows and its health.
type otherStructure struct {
	name, source   string
	origin         string
	picture, ruin  []byte
	info           []byte
	cells          image.Point
	height, health int
}

// otherStructureRow is the row of the other game's structure class id, read
// from the other game's install.
func (s *mapInspectionEdits) otherStructureRow(id int) (otherStructure, error) {
	x := s.inspector
	set, ok := s.otherGameStructures()
	if !ok {
		return otherStructure{}, wordErr("editor.structures.import.none")
	}
	c, ok := otherStructureClass(set, id)
	if !ok {
		return otherStructure{}, wordErr("editor.structures.err.gone", strconv.Itoa(id))
	}
	name, source := x.otherStructureName(c)
	n := c.TileWidth * c.FullHeight
	encode := func(img image.Image) ([]byte, error) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	picture, err := encode(composeCellSheets(c.Frames[:n], c.TileWidth, c.FullHeight))
	if err != nil {
		return otherStructure{}, err
	}
	var ruin []byte
	if len(c.Frames) >= 2*n {
		// The ruin is the sheet's last block; animation frames lie between.
		if ruin, err = encode(composeCellSheets(c.Frames[len(c.Frames)-n:], c.TileWidth, c.FullHeight)); err != nil {
			return otherStructure{}, err
		}
	}
	var info []byte
	if own := ownStructurePortrait(c); own != nil {
		b, err := encode(own)
		if err != nil {
			return otherStructure{}, err
		}
		// A picture the page would refuse from a file is left out.
		if _, err := decodeModPicture(b, structureInfoRule); err == nil {
			info = b
		}
	}
	health := s.otherStructureHealth(id)
	if c.Indestructible {
		health = 0
	}
	return otherStructure{name: name, source: source, origin: otherStructureOrigin(id), picture: picture, ruin: ruin, info: info,
		cells: image.Pt(c.TileWidth, c.FullHeight), height: c.TileHeight, health: health}, nil
}

// showStructureImport is the Structures page's choice of the other game's
// structure classes, after the Add button; nothing when the manifest names no
// install of the other game.
func showStructureImport(at *pageAt) shown {
	set, ok := at.s.otherGameStructures()
	if !ok {
		return nil
	}
	f := at.choice(0)
	for id := 1; id < len(set.Classes); id++ {
		c, ok := otherStructureClass(set, id)
		if !ok {
			continue
		}
		label := strconv.Itoa(id)
		if c.Name != "" {
			label = fmt.Sprintf("%s (%d)", c.Name, id)
		}
		f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(id), label))
	}
	if len(f[0].Choices) == 0 {
		return shown{at.x.pageLine(ui.NoteInfo, at.key+".none", "", at.x.word("editor.structures.import.none"))}
	}
	return f
}

// importStructure is the add of the other game's structure class value into
// the structures file: its sheet composed into the class picture and, when the
// class has twice the frames, the ruined picture; its name, footprint and
// health taken from the class and the mod's own key made free among its rows.
func importStructure(at *pageAt) (pageImport, error) {
	if _, ok := at.s.otherGameStructures(); !ok {
		return pageImport{}, wordErr("editor.structures.import.none")
	}
	id, err := strconv.Atoi(at.value)
	if err != nil || id < 1 {
		return pageImport{}, wordErr("editor.structures.err.gone", at.value)
	}
	row, err := at.s.otherStructureRow(id)
	if err != nil {
		return pageImport{}, err
	}
	rows := at.d.Structures.Structures
	return at.s.otherStructureImport(rows, row, classKeyOf(row.source, structureKeys(rows)), true)
}

// otherStructureImport is the import of the second game's building row: with
// add, a class of key with its pictures, and in both cases the info picture
// for the earlier rows of the class that have none.
func (s *mapInspectionEdits) otherStructureImport(rows []mod.Structure, row otherStructure, key string, add bool) (im pageImport, err error) {
	if add {
		if im, err = s.structureRowImport(row.name, key, row.picture, row.ruin, row.cells, row.height, row.health, row.origin, row.info); err != nil {
			return pageImport{}, err
		}
	}
	return s.fillStructureInfo(im, rows, row)
}

// importStructurePicture is the host file value as the class's picture p.
func importStructurePicture(at *structureRowAt, p structurePicture) (pageImport, error) {
	x, r := at.x, at.r
	rel, data, err := at.s.modAssetDraft(structureAssets, at.value, r.Key+p.suffix+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	var cells image.Point
	switch p.page {
	case "picture":
		cells, err = x.structureSize(data)
	case "destroyed":
		var want image.Point
		if want, err = x.structureSize(r.PictureBytes); err == nil {
			if cells, err = x.structureSize(data); err == nil && cells != want {
				err = wordErr("editor.structures.err.ruinsize", cells.X*terrain.CellSize, cells.Y*terrain.CellSize, want.X*terrain.CellSize, want.Y*terrain.CellSize)
			}
		}
	default:
		if _, err = decodeModPicture(data, structureEditorInfoRule); err != nil {
			err = x.inLanguage(err)
		}
	}
	own := slices.ContainsFunc(structurePictures, func(p structurePicture) bool { return namefold.ModTree(*p.of(r)) == namefold.ModTree(rel) })
	return at.brings([]modDraftFile{{rel, data}}, own, func(at *structureRowAt, rels []string) error {
		if err := setStructurePicture(at, p, rels[0]); err != nil {
			return err
		}
		if p.page == "picture" {
			fitFootprint(at.r, cells)
		}
		return nil
	}), err
}

// setStructurePicture makes rel ("": none) the class's picture p, and drops
// the file it had when no class names it any more.
func setStructurePicture(at *structureRowAt, p structurePicture, rel string) error {
	r := at.r
	old := *p.of(r)
	*p.of(r) = rel
	if p.page == "info" && rel == "" && strings.HasPrefix(r.Origin, otherStructureOriginPrefix) {
		r.Origin = structureRowOrigin(*r) + structureInfoRemoved
		r.SetField("origin")
	}
	if rel == "" {
		r.Fields = slices.DeleteFunc(slices.Clone(r.Fields), func(f mod.PatchField) bool { return f.Name == p.field })
	} else {
		r.SetField(p.field)
	}
	if old == "" || old == rel || !strings.HasPrefix(namefold.ModTree(old), mod.AssetsFolder+"/"+structureAssets+"/") || namesStructurePicture(*at.list, old) {
		return nil
	}
	return at.k.drop(old)
}

// namesStructurePicture reports that a class of rows has the picture pic.
func namesStructurePicture(rows []mod.Structure, pic string) bool {
	return slices.ContainsFunc(rows, func(o mod.Structure) bool { return o.Picture == pic || o.Destroyed == pic || o.InfoPicture == pic })
}

// removeStructure takes the class out. A removal of a class a map places, or
// of one that moves the number of a class a map places, is asked first.
func removeStructure(at *structureRowAt) error {
	if !at.k.replace {
		if ask := at.s.structureRemoveAsk(at.d.Structures, at.i); ask != nil {
			return ask
		}
	}
	pics := []string{at.r.Picture, at.r.Destroyed, at.r.InfoPicture}
	err := removeRecord(at)
	for _, pic := range pics {
		if err == nil && pic != "" && mod.HeldDraft(pic) && !namesStructurePicture(*at.list, pic) {
			err = at.k.drop(pic)
		}
	}
	return err
}

// structureRemoveAsk is the question a removal of class i of d puts: the
// maps that place it, or a class after it whose number the removal moves.
// Nil when no map does or when the editor holds no install registry to number
// the classes by.
func (s *mapInspectionEdits) structureRemoveAsk(d mod.StructureData, i int) *ui.WorkspaceConfirmation {
	base := s.inspector.contextBase()
	if base.structures == nil || base.table == nil || base.table.Buildings == nil {
		return nil
	}
	return s.classRemoveAsk(classRemoval{name: structureRowName(d.Structures[i]), keys: structureKeys(d.Structures[i:]), ordinals: mod.StructureIDs(d),
		first: firstFreeStructureID(base.structures, base.table.Buildings), noun: "structures", behaviour: true,
		places: func(m *alm.Map, moved map[int]bool) bool {
			return slices.ContainsFunc(m.Objects, func(o alm.Object) bool { return moved[int(o.Kind)] })
		}})
}

// classRemoval is the removal of a row of a class kind: the row's name, the
// keys of the row and of those after it, every key's ordinal, the kind's
// numbering (modClassIDs) and whether a map places a class of a number.
type classRemoval struct {
	name      string
	keys      []string
	ordinals  map[string]int
	first     int
	noun      string
	behaviour bool
	places    func(m *alm.Map, moved map[int]bool) bool
}

// classRemoveAsk is the question the removal r puts: the maps that place its
// class, or a class after it whose number the removal moves; nil for none.
func (s *mapInspectionEdits) classRemoveAsk(r classRemoval) *ui.WorkspaceConfirmation {
	x := s.inspector
	ids, err := modClassIDs(r.first, len(r.ordinals), r.noun, r.behaviour)
	if err != nil {
		return nil
	}
	moved := map[int]bool{}
	for _, key := range r.keys {
		moved[ids[r.ordinals[key]]] = true
	}
	placed := s.mapsHolding(func(m *alm.Map) bool { return r.places(m, moved) })
	if len(placed) == 0 {
		return nil
	}
	return &ui.WorkspaceConfirmation{Action: modAssetReplaceKey, Confirm: x.word("editor.structures.removego"),
		Message: fmt.Sprintf(x.word("editor.structures.removeask"), r.name, strings.Join(placed, ", "))}
}

// otherStructureHealth is the maximum health of the other game's class id: its
// Buildings row's health column, 1000 when that is 0; the default when the
// install's table has no such row.
func (s *mapInspectionEdits) otherStructureHealth(id int) int {
	art, ok := s.otherGameArt()
	if !ok || art.table == nil {
		return structureHealthDefault
	}
	hp, ok := mapload.StructureMaxHealth(art.table, byte(id))
	switch {
	case !ok:
		return structureHealthDefault
	case hp == 0:
		return 1000
	}
	return int(hp)
}

// otherStructureChoice is one of the other game's structure classes the map
// editor's palettes list: its class id and the palette it lists in.
type otherStructureChoice struct {
	id      int
	palette ui.Palette
}

// otherStructureChoices are the other game's structure classes the palettes
// list, in class id order: a class lists in the palette the editor's one
// palette rule gives its class data, with the health the other game's
// Buildings table gives it where that table names its row.
func (s *mapInspectionEdits) otherStructureChoices() []otherStructureChoice {
	if !s.modPageHolds() {
		return nil
	}
	if base := s.inspector.contextBase(); base.structures == nil || base.table == nil {
		return nil
	}
	set, ok := s.otherGameStructures()
	if !ok {
		return nil
	}
	art, _ := s.otherGameArt()
	tables := s.inspector.editorTables()
	var out []otherStructureChoice
	for id := 1; id < len(set.Classes); id++ {
		c, ok := otherStructureClass(set, id)
		if !ok {
			continue
		}
		_, inTable := mapload.StructureMaxHealth(art.table, byte(id))
		if palette, _ := editorPalette(structurePaletteInput(c, inTable, tables)); palette != ui.PaletteNone {
			out = append(out, otherStructureChoice{id: id, palette: palette})
		}
	}
	return out
}

// otherGameCounts are how many structure and object classes the other
// game's install offers to import; zero each when it names no valid install
// or holds no such class.
func (s *mapInspectionEdits) otherGameCounts() (structures, objects int) {
	set, ok := s.otherGameStructures()
	if !ok {
		return 0, 0
	}
	for id := 1; id < len(set.Classes); id++ {
		if _, ok := otherStructureClass(set, id); ok {
			structures++
		}
	}
	if statics, catalog, ok := s.otherGameObjects(); ok && catalog != nil {
		for b := 1; b <= 0xff; b++ {
			if _, ok := otherObjectClass(statics, b); ok {
				objects++
			}
		}
	}
	return structures, objects
}

// otherStructureName is the name an import gives the row of class c, and what
// its key is made of.
func (x *MapInspector) otherStructureName(c *terrain.StructureClass) (name, source string) {
	if name = strings.TrimSpace(c.Name); name == "" {
		return x.word("editor.structures.add.name"), c.Picture
	}
	return name, name
}

// otherStructureKey is the mod row key the other game's structure class
// takes among the rows held: the key of the row the editor wrote for it (the
// row's origin and name are the class's), and whether that row exists; else a
// new key made free among them. A row written by hand is never that row.
func otherStructureKey(source, origin, name string, rows []mod.Structure) (string, bool) {
	for _, r := range rows {
		if structureRowOrigin(r) == origin && r.Name == name {
			return r.Key, true
		}
	}
	return classKeyOf(source, structureKeys(rows)), false
}

// otherStructureRowValues are the class ids of the mod rows the editor wrote
// for the other game's classes in other, each with the other class's id: of
// each the row otherStructureKey names. A row written by hand, a renamed one
// and a second one are the mod's own classes.
func (s *mapInspectionEdits) otherStructureRowValues(other []otherStructureChoice) map[int64]int {
	out := map[int64]int{}
	if len(other) == 0 || s.workspace == nil || s.workspace.Project == nil {
		return out
	}
	held, err := s.heldRows(s.workspace.Project, nil, mod.StructuresFile)
	if err != nil {
		return out
	}
	set, ok := s.otherGameStructures()
	if !ok {
		return out
	}
	rows := held.Structures.Structures
	for _, o := range other {
		name, _ := s.inspector.otherStructureName(set.Classes[o.id])
		key, found := otherStructureKey("", otherStructureOrigin(o.id), name, rows)
		if !found {
			continue
		}
		if id, err := s.inspector.otherStructureRowID(rows, key); err == nil {
			out[id] = o.id
		}
	}
	return out
}

// otherStructureRowID is the runtime class id of the mod row key among the
// rows held: the id the row holds when it exists, else the id a row appended
// after the held rows takes.
func (x *MapInspector) otherStructureRowID(rows []mod.Structure, key string) (int64, error) {
	base := x.contextBase()
	if base.structures == nil || base.table == nil {
		return 0, wordErr("editor.structures.import.none")
	}
	ordinals := mod.StructureIDs(mod.StructureData{Structures: rows})
	ord, held := ordinals[key]
	n := len(ordinals)
	if !held {
		ord, n = n, n+1
	}
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), n, "structures", true)
	if err != nil {
		return 0, err
	}
	return int64(ids[ord]), nil
}

// checkOtherStructure refuses a structure kind step value that names the
// other game's class the install does not offer: the other game's folder is
// not a valid install or its class is not importable.
func (s *mapInspectionEdits) checkOtherStructure(v int64) error {
	id, ok := otherStructureIDOf(v)
	if !ok {
		return nil
	}
	set, ok := s.otherGameStructures()
	if !ok {
		return wordErr("editor.structures.import.none")
	}
	if _, ok := otherStructureClass(set, id); !ok {
		return wordErr("editor.structures.err.gone", strconv.Itoa(id))
	}
	return nil
}

// resolveOtherStructure is the class id a structure kind step value v places:
// an installed kind answers v, and the other game's class value writes its
// mod row and pictures when the mod holds none for it, gives an earlier row
// the info picture it lacks, and answers the row's runtime class id. In a draft step the row is staged into the step's
// workspace and the mod context is built again; a preview writes nothing and
// answers the id a row appended to the mod's rows takes.
func (s *mapInspectionEdits) resolveOtherStructure(v int64) (int64, error) {
	id, other := otherStructureIDOf(v)
	if !other {
		return v, nil
	}
	x := s.inspector
	if err := s.checkOtherStructure(v); err != nil {
		return 0, err
	}
	w := s.workspace
	var staged *editorWorkspaceState
	if s.stage != nil {
		var err error
		if staged, err = s.stage.workspace(); err != nil {
			return 0, err
		}
		w = staged
	}
	if w == nil || w.Project == nil {
		return 0, wordErr("editor.structures.import.none")
	}
	held, err := s.heldRows(w.Project, nil, mod.StructuresFile)
	if err != nil {
		return 0, err
	}
	row, err := s.otherStructureRow(id)
	if err != nil {
		return 0, err
	}
	key, found := otherStructureKey(row.source, row.origin, row.name, held.Structures.Structures)
	if staged != nil {
		im, err := s.otherStructureImport(held.Structures.Structures, row, key, !found)
		if err != nil {
			return 0, err
		}
		if len(im.files) > 0 {
			rels := make([]string, len(im.files))
			for i, f := range im.files {
				rels[i] = f.rel
			}
			putDraftFiles(staged, im.files, rels)
			if err := im.edit(staged, rels); err != nil {
				return 0, err
			}
			if err := s.draftModContext(staged); err != nil {
				return 0, err
			}
			if held, err = s.heldRows(staged.Project, nil, mod.StructuresFile); err != nil {
				return 0, err
			}
		}
	}
	return x.otherStructureRowID(held.Structures.Structures, key)
}

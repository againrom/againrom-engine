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

// The pictures a class has, each with the field of the row that names it and
// the suffix of the file an import gives it.
var structurePictures = []struct{ page, field, suffix string }{
	{"picture", "picture", ""}, {"destroyed", "destroyed", "-ruin"}, {"info", "info_picture", "-info"},
}

// structureRowName names a row where the page shows it.
func structureRowName(r mod.Structure) string { return fmt.Sprintf("%s (%s)", r.Name, r.Key) }

// structuresRows is the Structures page as rows: written whole, and its save
// gate, which refuses a class the game cannot build, naming the row and
// what to do. The gate builds each class with the loader's own builder.
var structuresRows = pageRows{kinds: []pageKind{placedKind("structure", func(d mod.Data) int { return len(d.Structures.Structures) })},
	draft: (*mapInspectionEdits).structuresDraft, files: heldFiles(mod.StructuresFile, mod.ObjectsFile), save: "editor.structures.err.save",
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

// structuresFields is W's Structures page: the Add button, then each class's
// lines and fields.
func (s *mapInspectionEdits) structuresFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, nil, mod.StructuresFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	add := workspaceText(structuresAddKey, x.word("editor.structures.add"), "")
	add.Pick = []string{"png"}
	add.Meaning = x.word("editor.structures.add.help")
	out := []ui.InspectionField{x.pageLine(ui.NoteInfo, "explain", "", x.word("editor.structures.help")), add}
	if f, ok := s.objectImportField(); ok {
		out = append(out, f)
	}
	if f, ok := s.structureImportField(); ok {
		out = append(out, f)
	}
	for i, r := range held.Structures.Structures {
		key := "structure." + strconv.Itoa(i) + "."
		start := len(out)
		out = append(out, x.dataLine(key+"key", r.Key, fmt.Sprintf(x.word("editor.structures.key.is"), r.Key)))
		if r.Off {
			out = append(out, x.pageLine(ui.NoteInfo, key+"off", "", x.word("editor.structures.isoff")))
		} else {
			out = append(out, s.structureRowFields(key, r)...)
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.structures.remove"), Meaning: x.word("editor.structures.remove.help"), Action: true, Column: 1})
		for k := start; k < len(out); k++ {
			out[k].Group = structureRowName(r)
		}
	}
	return out
}

// structureRowFields are the fields of a class that is on.
func (s *mapInspectionEdits) structureRowFields(key string, r mod.Structure) []ui.InspectionField {
	x := s.inspector
	name := workspaceText(key+"name", x.word("editor.structures.name"), r.Name)
	name.Meaning = x.word("editor.structures.name.help")
	number := func(field string, v int) ui.InspectionField {
		f := workspaceText(key+field, x.word("editor.structures."+field), strconv.Itoa(v))
		f.Meaning = x.word("editor.structures." + field + ".help")
		return f
	}
	hover := ui.InspectionField{Key: key + "hover", Label: x.word("editor.structures.hover"), Meaning: x.word("editor.structures.hover.help"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.structures.hover.no"), x.wordChoice(1, "editor.structures.hover.yes")}}
	if !r.NoHover {
		hover.Value = 1
	}
	out := []ui.InspectionField{name, x.pageLine(ui.NoteNone, key+"size", "", fmt.Sprintf(x.word("editor.structures.size"), r.Width, r.Rows())),
		number("height", r.Height), number("health", r.Health), hover}
	out = append(out, s.structureCard(key, r))
	for _, p := range structurePictures {
		have, bytes := r.Picture, r.PictureBytes
		switch p.page {
		case "destroyed":
			have, bytes = r.Destroyed, r.DestroyedBytes
		case "info":
			have, bytes = r.InfoPicture, r.InfoPicBytes
		}
		is := x.word("editor.structures." + p.page + ".none")
		if have != "" {
			is = fmt.Sprintf(x.word("editor.structures.file.is"), x.word("editor.structures."+p.page), have)
		}
		pickWord := ".new"
		if p.page == "destroyed" {
			pickWord = ".replace"
			if have == "" {
				pickWord = ".add"
			}
		}
		pick := workspaceText(key+p.page, x.word("editor.structures."+p.page+pickWord), "")
		pick.Pick = []string{"png"}
		pick.Meaning = x.word("editor.structures." + p.page + ".help")
		out = append(out, x.dataLine(key+p.page+".file", have, is), pick)
		if look := structureLook(bytes); look != nil && p.page == "info" {
			out = append(out, ui.InspectionField{Key: key + p.page + ".look", ReadOnly: true, Picture: look})
		}
	}
	return out
}

// structureCard is the one row that shows a class's picture and its ruin
// picture side by side: each card holds its picture with its caption and
// replace line, or, when the picture is missing, a box that says so and
// imports on a press. The pick fields and file lines stay behind it as the
// import path and the file names.
func (s *mapInspectionEdits) structureCard(key string, r mod.Structure) ui.InspectionField {
	x := s.inspector
	card := ui.InspectionField{Key: key + "card", ReadOnly: true, Covers: []string{key + "picture.file", key + "destroyed.file"}}
	for _, c := range []struct {
		page, have string
		look       []byte
	}{{"picture", r.Picture, r.PictureBytes}, {"destroyed", r.Destroyed, r.DestroyedBytes}} {
		slot := ui.InspectionSlot{Key: key + c.page, Caption: x.word("editor.structures." + c.page), Empty: x.word("editor.structures." + c.page + ".none")}
		if c.page == "destroyed" {
			slot.Empty = x.word("editor.structures.destroyed.empty")
		}
		if c.have != "" {
			slot.Caption = fmt.Sprintf(x.word("editor.structures.file.is"), slot.Caption, path.Base(c.have))
			slot.Action = x.word("editor.structures.replace")
		}
		slot.Picture = structureLook(c.look)
		card.Slots = append(card.Slots, slot)
	}
	return card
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

// setStructuresField makes one edit of the Structures page a draft step.
func (s *mapInspectionEdits) setStructuresField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, func(key, value string) (*ui.InspectionDocument, error) {
		return s.editKind(func(k kindFiles) error { return s.structuresDraft(k, key, value) })
	})
}

// structuresDraft is the Structures page's edit of key to value in the draft
// step k. An add or a picture imports its file in the same step.
func (s *mapInspectionEdits) structuresDraft(k kindFiles, key, value string) error {
	if key == structuresAddKey {
		im, err := s.structureAddImport(k.w, value)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	if key == objectImportKey {
		im, err := s.objectImport(k.w, value)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	if key == structureImportKey {
		im, err := s.structureImport(k.w, value)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	gone := wordErr("editor.structures.err.gone", key)
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "structure" {
		return gone
	}
	if slices.ContainsFunc(structurePictures, func(p struct{ page, field, suffix string }) bool { return p.page == field }) {
		im, ok, err := s.structurePictureImport(k.w, i, field, value, gone)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		return k.importFiles(im)
	}
	return k.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
		if i >= len(d.Structures.Structures) {
			return gone
		}
		return s.editStructure(k, d, i, field, value, gone)
	})
}

// structureKeyOf is the key a class made from the host file source takes:
// its stem in a-z, 0-9 and _, led by a letter, made free among taken.
func structureKeyOf(source string, taken []mod.Structure) string {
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
	for n := 2; slices.ContainsFunc(taken, func(o mod.Structure) bool { return o.Key == key }); n++ {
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

// structureAddImport is the add of a class made from the host file value: its
// picture imported, its key from the file's name, its footprint the
// picture's cells and its health the default.
func (s *mapInspectionEdits) structureAddImport(w *editorWorkspaceState, value string) (pageImport, error) {
	x := s.inspector
	if value == "" {
		return pageImport{}, wordErr("editor.structures.err.nopath")
	}
	held, err := s.heldRows(w.Project, nil, mod.StructuresFile)
	if err != nil {
		return pageImport{}, err
	}
	key := structureKeyOf(value, held.Structures.Structures)
	_, data, err := s.modAssetDraft(structureAssets, value, key+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	cells, err := x.structureSize(data)
	if err != nil {
		return pageImport{}, err
	}
	return s.structureRowImport(x.word("editor.structures.add.name"), key, data, nil, cells, cells.Y, structureHealthDefault, "", nil)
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
	name := strings.TrimSpace(c.Name)
	source := name
	if name == "" {
		name, source = x.word("editor.structures.add.name"), c.Picture
	}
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

// structureImportField is the Structures page's choice of the other game's
// structure classes, after the Add button; false when the manifest names no
// install of the other game.
func (s *mapInspectionEdits) structureImportField() (ui.InspectionField, bool) {
	x := s.inspector
	set, ok := s.otherGameStructures()
	if !ok {
		return ui.InspectionField{}, false
	}
	f := ui.InspectionField{Key: structureImportKey, Label: x.word("editor.structures.import"), Meaning: x.word("editor.structures.import.help")}
	for id := 1; id < len(set.Classes); id++ {
		c, ok := otherStructureClass(set, id)
		if !ok {
			continue
		}
		label := strconv.Itoa(id)
		if c.Name != "" {
			label = fmt.Sprintf("%s (%d)", c.Name, id)
		}
		f.Choices = append(f.Choices, x.textChoice(int64(id), label))
	}
	if len(f.Choices) == 0 {
		return x.pageLine(ui.NoteInfo, structureImportKey+".none", "", x.word("editor.structures.import.none")), true
	}
	return f, true
}

// structureImport is the add of the other game's structure class value into
// the structures file: its sheet composed into the class picture and, when the
// class has twice the frames, the ruined picture; its name, footprint and
// health taken from the class and the mod's own key made free among its rows.
func (s *mapInspectionEdits) structureImport(w *editorWorkspaceState, value string) (pageImport, error) {
	id, err := strconv.Atoi(strings.TrimSpace(value))
	if _, ok := s.otherGameStructures(); !ok {
		return pageImport{}, wordErr("editor.structures.import.none")
	}
	if err != nil || id < 1 {
		return pageImport{}, wordErr("editor.structures.err.gone", value)
	}
	row, err := s.otherStructureRow(id)
	if err != nil {
		return pageImport{}, err
	}
	held, err := s.heldRows(w.Project, nil, mod.StructuresFile)
	if err != nil {
		return pageImport{}, err
	}
	key := structureKeyOf(row.source, held.Structures.Structures)
	return s.otherStructureImport(held.Structures.Structures, row, key, true)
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

// structurePictureImport is the host file value as class i's picture of the
// page's field. A destroyed or info picture given no value is taken away
// (ok false: nothing to import).
func (s *mapInspectionEdits) structurePictureImport(w *editorWorkspaceState, i int, page, value string, gone error) (pageImport, bool, error) {
	x := s.inspector
	held, err := s.heldRows(w.Project, nil, mod.StructuresFile)
	if err != nil {
		return pageImport{}, false, err
	}
	if i >= len(held.Structures.Structures) || held.Structures.Structures[i].Off {
		return pageImport{}, false, gone
	}
	r := held.Structures.Structures[i]
	suffix := ""
	for _, p := range structurePictures {
		if p.page == page {
			suffix = p.suffix
		}
	}
	if value == "" {
		if page == "picture" {
			return pageImport{}, false, wordErr("editor.structures.err.nopath")
		}
		return pageImport{edit: func(w *editorWorkspaceState, _ []string) error {
			return kindFiles{s: s, w: w}.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
				return s.setStructurePicture(kindFiles{s: s, w: w}, &d.Structures, i, page, "")
			})
		}}, true, nil
	}
	rel, data, err := s.modAssetDraft(structureAssets, value, r.Key+suffix+".png", noSlot)
	if err != nil {
		return pageImport{}, false, err
	}
	var cells image.Point
	switch page {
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
	if err != nil {
		return pageImport{}, false, err
	}
	own := namefold.ModTree(r.Picture) == namefold.ModTree(rel) || namefold.ModTree(r.Destroyed) == namefold.ModTree(rel) || namefold.ModTree(r.InfoPicture) == namefold.ModTree(rel)
	return pageImport{files: []modDraftFile{{rel, data}}, own: own, edit: func(w *editorWorkspaceState, rels []string) error {
		k := kindFiles{s: s, w: w}
		return k.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
			if err := s.setStructurePicture(k, &d.Structures, i, page, rels[0]); err != nil {
				return err
			}
			if page == "picture" {
				fitFootprint(&d.Structures.Structures[i], cells)
			}
			return nil
		})
	}}, true, nil
}

// setStructurePicture makes rel ("": none) class i's picture of page, and
// drops the file it had when no class names it any more.
func (s *mapInspectionEdits) setStructurePicture(k kindFiles, d *mod.StructureData, i int, page, rel string) error {
	r := &d.Structures[i]
	field, old := "", ""
	switch page {
	case "picture":
		field, old, r.Picture = "picture", r.Picture, rel
	case "destroyed":
		field, old, r.Destroyed = "destroyed", r.Destroyed, rel
	default:
		field, old, r.InfoPicture = "info_picture", r.InfoPicture, rel
	}
	if page == "info" && rel == "" && strings.HasPrefix(r.Origin, otherStructureOriginPrefix) {
		r.Origin = structureRowOrigin(*r) + structureInfoRemoved
		r.SetField("origin")
	}
	if rel == "" {
		r.Fields = slices.DeleteFunc(slices.Clone(r.Fields), func(f mod.PatchField) bool { return f.Name == field })
	} else {
		r.SetField(field)
	}
	if old == "" || old == rel || !strings.HasPrefix(namefold.ModTree(old), mod.AssetsFolder+"/"+structureAssets+"/") {
		return nil
	}
	if slices.ContainsFunc(d.Structures, func(o mod.Structure) bool {
		return o.Picture == old || o.Destroyed == old || o.InfoPicture == old
	}) {
		return nil
	}
	return k.drop(old)
}

// editStructure makes the edit of class i's field to value in step k. A
// removal of a class a map places, or of one that moves the number of a
// class a map places, is asked first.
func (s *mapInspectionEdits) editStructure(k kindFiles, d *mod.Data, i int, field, value string, gone error) error {
	r := &d.Structures.Structures[i]
	if field == "remove" {
		if !k.replace {
			if ask := s.structureRemoveAsk(d.Structures, i); ask != nil {
				return ask
			}
		}
		pics := []string{r.Picture, r.Destroyed, r.InfoPicture}
		d.Structures.Structures = slices.Delete(d.Structures.Structures, i, i+1)
		for _, pic := range pics {
			if pic == "" || !mod.HeldDraft(pic) || slices.ContainsFunc(d.Structures.Structures, func(o mod.Structure) bool {
				return o.Picture == pic || o.Destroyed == pic || o.InfoPicture == pic
			}) {
				continue
			}
			if err := k.drop(pic); err != nil {
				return err
			}
		}
		return nil
	}
	if r.Off {
		return gone
	}
	number := func(lo, hi int) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < lo || n > hi {
			return 0, wordErr("editor.structures.err.number", value, lo, hi)
		}
		return n, nil
	}
	switch field {
	case "name":
		if value == "" {
			return wordErr("editor.structures.err.noname")
		}
		r.Name = value
		r.SetField("name")
	case "height":
		n, err := number(1, r.Rows())
		if err != nil {
			return err
		}
		if n*r.Width > mod.MaxStructureCells {
			return wordErr("editor.structures.err.cells", r.Width*n, mod.MaxStructureCells)
		}
		r.Height = n
		r.SetField("height")
	case "health":
		n, err := number(0, mod.MaxStructureHealth)
		if err != nil {
			return err
		}
		r.Health = n
		r.SetField("health")
	case "hover":
		n, err := number(0, 1)
		if err != nil {
			return err
		}
		r.NoHover = n == 0
		r.SetField("hover")
	default:
		return gone
	}
	return nil
}

// structureRemoveAsk is the question a removal of class i of d puts: the
// maps that place it, or a class after it whose number the removal moves.
// Nil when no map does or when the editor holds no install registry to number
// the classes by.
func (s *mapInspectionEdits) structureRemoveAsk(d mod.StructureData, i int) *ui.WorkspaceConfirmation {
	x := s.inspector
	base := x.contextBase()
	if base.structures == nil || base.table == nil || base.table.Buildings == nil {
		return nil
	}
	ordinals := mod.StructureIDs(d)
	ids, err := modClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), len(ordinals), "structures", true)
	if err != nil {
		return nil
	}
	moved := map[uint32]bool{}
	for _, r := range d.Structures[i:] {
		moved[uint32(ids[ordinals[r.Key]])] = true
	}
	placed := s.mapsHolding(func(m *alm.Map) bool {
		return slices.ContainsFunc(m.Objects, func(o alm.Object) bool { return moved[o.Kind] })
	})
	if len(placed) == 0 {
		return nil
	}
	return &ui.WorkspaceConfirmation{Action: modAssetReplaceKey, Confirm: x.word("editor.structures.removego"),
		Message: fmt.Sprintf(x.word("editor.structures.removeask"), structureRowName(d.Structures[i]), strings.Join(placed, ", "))}
}

// objectImportKey is the Structures page's choice of an object class of the
// other game; the value is its placement byte.
const objectImportKey = "objectimport"

// objectImportField is the page's choice of the other game's object classes;
// false when the manifest names no install of the other game.
func (s *mapInspectionEdits) objectImportField() (ui.InspectionField, bool) {
	x := s.inspector
	set, catalog, ok := s.otherGameObjects()
	if !ok {
		return ui.InspectionField{}, false
	}
	f := ui.InspectionField{Key: objectImportKey, Label: x.word("editor.objects.import"), Meaning: x.word("editor.objects.import.help")}
	for b := 1; b <= 0xff; b++ {
		if _, ok := otherObjectClass(set, b); ok {
			f.Choices = append(f.Choices, x.textChoice(int64(b), fmt.Sprintf("%s (%d)", otherObjectName(catalog, b), b)))
		}
	}
	if len(f.Choices) == 0 {
		return x.pageLine(ui.NoteInfo, objectImportKey+".none", "", x.word("editor.objects.import.none")), true
	}
	return f, true
}

// otherObjectName is the catalog's text of placement byte b, "object" when it
// has none.
func otherObjectName(catalog *ObjectCatalog, b int) string {
	if catalog != nil {
		if name := strings.TrimSpace(catalog.Name(byte(b))); name != "" {
			return name
		}
	}
	return "object"
}

// objectImport is the add of the other game's object class value into the
// objects file: its frame as the mod's PNG, its name and tree flag from the
// catalog and its key made free among the mod's rows.
func (s *mapInspectionEdits) objectImport(w *editorWorkspaceState, value string) (pageImport, error) {
	set, catalog, ok := s.otherGameObjects()
	gone := wordErr("editor.structures.err.gone", value)
	b, err := strconv.Atoi(strings.TrimSpace(value))
	if !ok || err != nil {
		return pageImport{}, gone
	}
	if _, frame := otherObjectClass(set, b); !frame {
		return pageImport{}, gone
	}
	held, err := s.heldRows(w.Project, nil, mod.ObjectsFile)
	if err != nil {
		return pageImport{}, err
	}
	taken := make([]mod.Structure, len(held.Objects.Objects))
	for i, o := range held.Objects.Objects {
		taken[i].Key = o.Key
	}
	name := otherObjectName(catalog, b)
	key := structureKeyOf(name, taken)
	var buf bytes.Buffer
	if err := png.Encode(&buf, set.Classes[b].Frame.RGBA()); err != nil {
		return pageImport{}, err
	}
	rel, err := s.modAssetBytes(mod.ObjectPicture.Kind, key+".png", buf.Bytes())
	if err != nil {
		return pageImport{}, err
	}
	tree := false
	if oc, ok := catalog.ByCode(byte(b)); ok {
		tree = objectPaletteInput(oc).Tree
	}
	return pageImport{files: []modDraftFile{{rel, buf.Bytes()}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.ObjectsFile}, func(d *mod.Data) error {
			d.Objects.Objects = append(d.Objects.Objects, mod.NewObject(key, name, rels[0], tree))
			return nil
		})
	}}, nil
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
	taken := make([]mod.Structure, len(rows))
	for i, r := range rows {
		taken[i].Key = r.Key
	}
	return structureKeyOf(source, taken), false
}

// otherStructureRowValues are the class ids of the mod rows the editor wrote
// for the other game's classes in other: a row carrying the origin of one of
// them. A row written by hand is not among them.
func (s *mapInspectionEdits) otherStructureRowValues(other []otherStructureChoice) map[int64]bool {
	out := map[int64]bool{}
	if len(other) == 0 || s.workspace == nil || s.workspace.Project == nil {
		return out
	}
	held, err := s.heldRows(s.workspace.Project, nil, mod.StructuresFile)
	if err != nil {
		return out
	}
	rows := held.Structures.Structures
	for _, o := range other {
		for _, r := range rows {
			if structureRowOrigin(r) == otherStructureOrigin(o.id) {
				if id, err := s.inspector.otherStructureRowID(rows, r.Key); err == nil {
					out[id] = true
				}
			}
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

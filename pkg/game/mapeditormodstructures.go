package game

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	terrain "againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// structuresAddKey is the Structures page's adder.
const structuresAddKey = "newstructure"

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
	draft: (*mapInspectionEdits).structuresDraft, files: heldFiles(mod.StructuresFile), save: "editor.structures.err.save",
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		fail := func(r mod.Structure, err error) error {
			return fmt.Errorf(x.word("editor.structures.err.save"), structureRowName(r), x.inLanguage(err).Error())
		}
		records, _, err := mod.MergeStructures(held.Structures)
		if err != nil {
			return fmt.Errorf(x.word("editor.structures.err.save"), mod.StructuresFile, err)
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
	out := []ui.InspectionField{add}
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
		pick := workspaceText(key+p.page, x.word("editor.structures."+p.page+".new"), "")
		pick.Pick = []string{"png"}
		pick.Meaning = x.word("editor.structures." + p.page + ".help")
		out = append(out, x.dataLine(key+p.page+".file", have, is), pick)
		if look := structureLook(bytes); look != nil {
			out = append(out, ui.InspectionField{Key: key + p.page + ".look", ReadOnly: true, Picture: look})
		}
	}
	return out
}

// structureLook is the picture of b to show, nil when b is none or unreadable.
func structureLook(b []byte) *image.RGBA {
	if len(b) == 0 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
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
	gone := s.inspector.modGone("editor.structures.err.gone", key)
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
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return image.Point{}, errors.New(x.word("editor.structures.err.notpng"))
	}
	cs := terrain.CellSize
	if cfg.Width%cs != 0 || cfg.Height%cs != 0 || cfg.Width/cs > mod.MaxStructureSide || cfg.Height/cs > mod.MaxStructureSide || cfg.Width == 0 || cfg.Height == 0 {
		return image.Point{}, fmt.Errorf(x.word("editor.structures.err.size"), cfg.Width, cfg.Height, cs, mod.MaxStructureSide*cs)
	}
	return image.Pt(cfg.Width/cs, cfg.Height/cs), nil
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
		return pageImport{}, errors.New(x.word("editor.structures.err.nopath"))
	}
	held, err := s.heldRows(w.Project, nil, mod.StructuresFile)
	if err != nil {
		return pageImport{}, err
	}
	key := structureKeyOf(value, held.Structures.Structures)
	rel, data, err := s.modAssetDraft(structureAssets, value, key+".png")
	if err != nil {
		return pageImport{}, err
	}
	cells, err := x.structureSize(data)
	if err != nil {
		return pageImport{}, err
	}
	return pageImport{files: []modDraftFile{{rel, data}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
			r := mod.NewStructure(key, x.word("editor.structures.add.name"), rels[0], cells.X, cells.Y)
			r.Height = cells.Y
			fitFootprint(&r, cells)
			r.Health = structureHealthDefault
			r.SetField("health")
			d.Structures.Structures = append(d.Structures.Structures, r)
			return nil
		})
	}}, nil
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
			return pageImport{}, false, errors.New(x.word("editor.structures.err.nopath"))
		}
		return pageImport{edit: func(w *editorWorkspaceState, _ []string) error {
			return kindFiles{s: s, w: w}.editRows(nil, []string{mod.StructuresFile}, func(d *mod.Data) error {
				return s.setStructurePicture(kindFiles{s: s, w: w}, &d.Structures, i, page, "")
			})
		}}, true, nil
	}
	rel, data, err := s.modAssetDraft(structureAssets, value, r.Key+suffix+".png")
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
				err = fmt.Errorf(x.word("editor.structures.err.ruinsize"), cells.X*terrain.CellSize, cells.Y*terrain.CellSize, want.X*terrain.CellSize, want.Y*terrain.CellSize)
			}
		}
	default:
		cfg, cerr := png.DecodeConfig(bytes.NewReader(data))
		if cerr != nil {
			err = errors.New(x.word("editor.structures.err.notpng"))
		} else if cfg.Width > mod.MaxInfoWidth || cfg.Height > mod.MaxInfoHeight {
			err = fmt.Errorf(x.word("editor.structures.err.infosize"), cfg.Width, cfg.Height, mod.MaxInfoWidth, mod.MaxInfoHeight)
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
	x := s.inspector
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
			return 0, fmt.Errorf(x.word("editor.structures.err.number"), value, lo, hi)
		}
		return n, nil
	}
	switch field {
	case "name":
		if value == "" {
			return errors.New(x.word("editor.structures.err.noname"))
		}
		r.Name = value
		r.SetField("name")
	case "height":
		n, err := number(1, r.Rows())
		if err != nil {
			return err
		}
		if n*r.Width > mod.MaxStructureCells {
			return fmt.Errorf(x.word("editor.structures.err.cells"), r.Width*n, mod.MaxStructureCells)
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
	ids, err := modStructureClassIDs(firstFreeStructureID(base.structures, base.table.Buildings), len(ordinals))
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

package game

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// objectsAddKey is the Objects page's adder, and objectImportKey its choice
// of an object class of the other game; the value is its placement byte.
const (
	objectsAddKey   = "newobject"
	objectImportKey = "objectimport"
)

// objectRowName names a row where the page shows it.
func objectRowName(o mod.Object) string { return fmt.Sprintf("%s (%s)", o.Name, o.Key) }

// objectsRows is the Objects page as rows: written whole, and its save gate,
// which builds each class with the loader's own builder and names the row it
// refuses.
var objectsRows = pageRows{kinds: []pageKind{placedKind("object", func(d mod.Data) int { return len(d.Objects.Objects) })},
	draft: (*mapInspectionEdits).objectsDraft, page: (*mapInspectionEdits).objectsFields, files: heldFiles(mod.ObjectsFile), save: "editor.objects.err.save",
	check: func(s *mapInspectionEdits, held mod.Data) error {
		records, _, err := mod.MergeObjects(held.Objects)
		if err != nil {
			return wordErr("editor.objects.err.save", mod.ObjectsFile, err)
		}
		for _, o := range records {
			if _, err := modObjectClass(o, o.Name); err != nil {
				return wordErr("editor.objects.err.save", objectRowName(o), s.inspector.inLanguage(err).Error())
			}
		}
		return nil
	}}

// objectsFields is W's Objects page: the Add button, the other game's
// classes, then each class's lines and fields.
func (s *mapInspectionEdits) objectsFields(held pageView) ([]ui.InspectionField, error) {
	x := s.inspector
	add := workspaceText(objectsAddKey, x.word("editor.objects.add"), "")
	add.Pick = []string{"png"}
	add.Meaning = x.word("editor.objects.add.help")
	out := []ui.InspectionField{x.pageLine(ui.NoteInfo, "explain", "", x.word("editor.objects.help")), add}
	if f, ok := s.objectImportField(); ok {
		out = append(out, f)
	}
	for i, o := range held.Objects.Objects {
		key := "object." + strconv.Itoa(i) + "."
		start := len(out)
		out = append(out, x.dataLine(key+"key", o.Key, fmt.Sprintf(x.word("editor.structures.key.is"), o.Key)))
		if o.Off {
			out = append(out, x.pageLine(ui.NoteInfo, key+"off", "", x.word("editor.objects.isoff")))
		} else {
			out = append(out, s.objectRowFields(key, o)...)
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.objects.remove"), Meaning: x.word("editor.objects.remove.help"), Action: true, Column: 1})
		inGroup(objectRowName(o), out[start:])
	}
	return out, nil
}

// objectRowFields are the fields of a class that is on.
func (s *mapInspectionEdits) objectRowFields(key string, o mod.Object) []ui.InspectionField {
	x := s.inspector
	name := workspaceText(key+"name", x.word("editor.structures.name"), o.Name)
	name.Meaning = x.word("editor.objects.name.help")
	tree := ui.InspectionField{Key: key + "tree", Label: x.word("editor.objects.tree"), Meaning: x.word("editor.objects.tree.help"),
		Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.bar.objects"), x.wordChoice(1, "editor.bar.trees")}}
	if o.Tree {
		tree.Value = 1
	}
	card := ui.InspectionField{Key: key + "card", ReadOnly: true, Covers: []string{key + "picture.file"},
		Slots: []ui.InspectionSlot{x.pictureSlot(key+"picture", "editor.structures.picture", "editor.structures.picture.none", o.Picture, o.PictureBytes)}}
	is := x.word("editor.structures.picture.none")
	if o.Picture != "" {
		is = fmt.Sprintf(x.word("editor.structures.file.is"), x.word("editor.structures.picture"), o.Picture)
	}
	pick := workspaceText(key+"picture", x.word("editor.structures.picture.new"), "")
	pick.Pick = []string{"png"}
	pick.Meaning = x.word("editor.objects.picture.help")
	return []ui.InspectionField{name, tree, card, x.dataLine(key+"picture.file", o.Picture, is), pick}
}

// objectsDraft is the Objects page's edit of key to value in the draft step
// k. An add or a picture imports its file in the same step.
func (s *mapInspectionEdits) objectsDraft(k kindFiles, key, value string) error {
	gone := wordErr("editor.objects.err.gone", key)
	kind, i, field, row := modRowKey(key)
	var im pageImport
	var err error
	switch {
	case key == objectsAddKey:
		im, err = s.objectAddImport(k.w, value)
	case key == objectImportKey:
		im, err = s.objectImport(k.w, value)
	case !row || kind != "object":
		return gone
	case field == "picture":
		im, err = s.objectPictureImport(k.w, i, value, gone)
	default:
		return k.editRows(nil, []string{mod.ObjectsFile}, func(d *mod.Data) error {
			if i >= len(d.Objects.Objects) {
				return gone
			}
			return s.editObject(k, d, i, field, value, gone)
		})
	}
	if err != nil {
		return err
	}
	return k.importFiles(im)
}

// editObject makes the edit of class i's field to value in step k. A removal
// of a class a map places, or of one that moves the placement byte of a
// class a map places, is asked first.
func (s *mapInspectionEdits) editObject(k kindFiles, d *mod.Data, i int, field, value string, gone error) error {
	o := &d.Objects.Objects[i]
	if field == "remove" {
		if !k.replace {
			if ask := s.objectRemoveAsk(d.Objects, i); ask != nil {
				return ask
			}
		}
		pic := o.Picture
		d.Objects.Objects = slices.Delete(d.Objects.Objects, i, i+1)
		return k.dropObjectPicture(d.Objects.Objects, pic)
	}
	if o.Off {
		return gone
	}
	switch field {
	case "name":
		if value == "" {
			return wordErr("editor.objects.err.noname")
		}
		o.Name = value
	case "tree":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 0 || n > 1 {
			return wordErr("editor.structures.err.number", value, 0, 1)
		}
		o.Tree = n == 1
	default:
		return gone
	}
	o.SetField(field)
	return nil
}

// dropObjectPicture takes the object picture rel out of the mod when none of
// rows names it any more.
func (k kindFiles) dropObjectPicture(rows []mod.Object, rel string) error {
	if !strings.HasPrefix(namefold.ModTree(rel), mod.AssetsFolder+"/"+mod.ObjectPicture.Kind+"/") || !mod.HeldDraft(rel) ||
		slices.ContainsFunc(rows, func(o mod.Object) bool { return namefold.ModTree(o.Picture) == namefold.ModTree(rel) }) {
		return nil
	}
	return k.drop(rel)
}

// objectRemoveAsk is the question a removal of class i of d puts, nil when no
// map places the class or one after it, or when the editor holds no install
// registry to number the classes by.
func (s *mapInspectionEdits) objectRemoveAsk(d mod.ObjectData, i int) *ui.WorkspaceConfirmation {
	base := s.inspector.contextBase()
	if base.statics == nil {
		return nil
	}
	return s.classRemoveAsk(classRemoval{name: objectRowName(d.Objects[i]), ordinals: mod.ObjectIDs(d), noun: "objects",
		keys: objectKeys(d.Objects[i:]), first: firstFreeObjectID(base.statics),
		places: func(m *alm.Map, moved map[int]bool) bool {
			return slices.ContainsFunc(m.Overlay, func(b uint8) bool { return moved[int(b)] })
		}})
}

func objectKeys(rows []mod.Object) []string {
	return rowKeys(rows, func(o mod.Object) string { return o.Key })
}

// objectRowImport is a class of name and key added to the objects file, its
// picture written into the mod's assets/objects as key.png.
func (s *mapInspectionEdits) objectRowImport(name, key string, picture []byte, tree bool) (pageImport, error) {
	if _, err := decodeModPicture(picture, objectEditorPictureRule); err != nil {
		return pageImport{}, s.inspector.inLanguage(err)
	}
	rel, err := s.modAssetBytes(mod.ObjectPicture.Kind, key+".png", picture)
	if err != nil {
		return pageImport{}, err
	}
	return pageImport{files: []modDraftFile{{rel, picture}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.ObjectsFile}, func(d *mod.Data) error {
			d.Objects.Objects = append(d.Objects.Objects, mod.NewObject(key, name, rels[0], tree))
			return nil
		})
	}}, nil
}

// freeObjectKey is the key a class made from source takes among the rows of
// the draft w.
func (s *mapInspectionEdits) freeObjectKey(w *editorWorkspaceState, source string) (string, error) {
	held, err := s.heldRows(w.Project, nil, mod.ObjectsFile)
	if err != nil {
		return "", err
	}
	return classKeyOf(source, objectKeys(held.Objects.Objects)), nil
}

// objectAddImport is the add of a class made from the host file value: its
// key from the file's name, listed among the objects.
func (s *mapInspectionEdits) objectAddImport(w *editorWorkspaceState, value string) (pageImport, error) {
	if value == "" {
		return pageImport{}, wordErr("editor.structures.err.nopath")
	}
	key, err := s.freeObjectKey(w, value)
	if err != nil {
		return pageImport{}, err
	}
	_, data, err := s.modAssetDraft(mod.ObjectPicture.Kind, value, key+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	return s.objectRowImport(s.inspector.word("editor.objects.add.name"), key, data, false)
}

// objectPictureImport is the host file value as class i's picture. The file
// it had leaves the mod when no class names it any more.
func (s *mapInspectionEdits) objectPictureImport(w *editorWorkspaceState, i int, value string, gone error) (pageImport, error) {
	held, err := s.heldRows(w.Project, nil, mod.ObjectsFile)
	if err != nil {
		return pageImport{}, err
	}
	if i >= len(held.Objects.Objects) || held.Objects.Objects[i].Off {
		return pageImport{}, gone
	}
	if value == "" {
		return pageImport{}, wordErr("editor.structures.err.nopath")
	}
	o := held.Objects.Objects[i]
	rel, data, err := s.modAssetDraft(mod.ObjectPicture.Kind, value, o.Key+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	if _, err := decodeModPicture(data, objectEditorPictureRule); err != nil {
		return pageImport{}, s.inspector.inLanguage(err)
	}
	own := namefold.ModTree(o.Picture) == namefold.ModTree(rel)
	return pageImport{files: []modDraftFile{{rel, data}}, own: own, edit: func(w *editorWorkspaceState, rels []string) error {
		k := kindFiles{s: s, w: w}
		return k.editRows(nil, []string{mod.ObjectsFile}, func(d *mod.Data) error {
			r := &d.Objects.Objects[i]
			old := r.Picture
			r.Picture = rels[0]
			r.SetField("picture")
			return k.dropObjectPicture(d.Objects.Objects, old)
		})
	}}, nil
}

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
	gone := wordErr("editor.objects.err.gone", value)
	b, err := strconv.Atoi(strings.TrimSpace(value))
	if !ok || err != nil {
		return pageImport{}, gone
	}
	if _, frame := otherObjectClass(set, b); !frame {
		return pageImport{}, gone
	}
	name := otherObjectName(catalog, b)
	key, err := s.freeObjectKey(w, name)
	if err != nil {
		return pageImport{}, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, set.Classes[b].Frame.RGBA()); err != nil {
		return pageImport{}, err
	}
	tree := false
	if oc, ok := catalog.ByCode(byte(b)); ok {
		tree = objectPaletteInput(oc).Tree
	}
	return s.objectRowImport(name, key, buf.Bytes(), tree)
}

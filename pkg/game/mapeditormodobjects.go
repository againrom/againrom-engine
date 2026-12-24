package game

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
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

type objectAt = recordAt[mod.Object]

// objectsRows is the Objects page: the Add field, the other game's classes,
// then each class. Its save gate builds each class with the loader's own
// builder and names the row it refuses.
var objectsRows = pageRows{files: heldFiles(mod.ObjectsFile), save: "editor.objects.err.save", records: []pageRecords{
	pageOwn("editor.objects.",
		fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says},
		fieldRow[mod.Data]{key: objectsAddKey, word: "add", show: (*pageAt).png, file: addObject},
		fieldRow[mod.Data]{key: objectImportKey, word: "import", show: showObjectImport, file: importObject}),
	&recordKind[mod.Object]{pageKind: pageKind{name: "object"}, words: "editor.objects.",
		list:  func(at *fieldAt) *[]mod.Object { return &at.d.Objects.Objects },
		isOff: func(r *mod.Object) bool { return r.Off },
		head:  func(at *objectAt) string { return objectRowName(*at.r) },
		rows: []fieldRow[mod.Object]{
			{key: "key", word: "editor.structures.key.is", off: true, show: func(at *objectAt) shown { return at.data(at.r.Key, fmt.Sprintf(at.label(), at.r.Key)) }},
			{key: "off", word: "isoff", off: true, when: func(r *mod.Object) bool { return r.Off }, show: (*objectAt).says},
			{key: "name", word: "editor.structures.name", help: "name.help", show: func(at *objectAt) shown { return at.typed(at.r.Name) }, set: func(at *objectAt) error {
				if at.value == "" {
					return wordErr("editor.objects.err.noname")
				}
				at.r.Name = at.value
				at.r.SetField("name")
				return nil
			}},
			{key: "tree", show: func(at *objectAt) shown {
				v := int64(0)
				if at.r.Tree {
					v = 1
				}
				return at.choice(v, at.x.wordChoices("editor.bar.objects", "editor.bar.trees")...)
			}, set: func(at *objectAt) error {
				n, err := at.whole(0, 1, wordErr("editor.structures.err.number", at.value, 0, 1))
				if err == nil {
					at.r.Tree = n == 1
					at.r.SetField("tree")
				}
				return err
			}},
			{key: "card", show: func(at *objectAt) shown {
				return shown{{Key: at.key, ReadOnly: true, Covers: []string{at.prefix + "picture.file"},
					Slots: []ui.InspectionSlot{at.x.pictureSlot(at.prefix+"picture", "editor.structures.picture", "editor.structures.picture.none", at.r.Picture, at.r.PictureBytes)}}}
			}},
			{key: "picture.file", word: "editor.structures.picture", show: func(at *objectAt) shown { return at.pictureFile(at.r.Picture) }},
			{key: "picture", word: "editor.structures.picture.new", help: "picture.help", show: (*objectAt).png, file: importObjectPicture},
			{key: "remove", off: true, show: (*objectAt).action, set: removeObject},
		}},
},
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

// pictureFile is the line of a class's picture file, the field's word its
// caption.
func (at *fieldAt) pictureFile(have string) shown {
	if have == "" {
		return at.data("", at.x.word(at.word+".none"))
	}
	return at.data(have, fmt.Sprintf(at.x.word("editor.structures.file.is"), at.label(), have))
}

// removeObject takes the class out. A removal of a class a map places, or of
// one that moves the placement byte of a class a map places, is asked first.
func removeObject(at *objectAt) error {
	if !at.k.replace {
		if ask := at.s.objectRemoveAsk(at.d.Objects, at.i); ask != nil {
			return ask
		}
	}
	pic := at.r.Picture
	if err := removeRecord(at); err != nil {
		return err
	}
	return at.k.dropObjectPicture(*at.list, pic)
}

// dropObjectPicture takes the object picture rel out of the mod when none of
// rows names it any more.
func (k kindFiles) dropObjectPicture(rows []mod.Object, rel string) error {
	if !strings.HasPrefix(namefold.ModTree(rel), mod.AssetsFolder+"/"+mod.ObjectPicture.Kind+"/") || !mod.HeldDraft(rel) ||
		slices.ContainsFunc(rows, func(o mod.Object) bool { return namesFile(rel, o.Picture) }) {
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
// picture written into the mod's assets/objects as key.png. origin marks a
// class of the other game.
func (s *mapInspectionEdits) objectRowImport(name, key string, picture []byte, tree bool, origin string) (pageImport, error) {
	if _, err := decodeModPicture(picture, objectEditorPictureRule); err != nil {
		return pageImport{}, s.inspector.inLanguage(err)
	}
	rel, err := s.modAssetBytes(mod.ObjectPicture.Kind, key+".png", picture)
	return pageImport{files: []modDraftFile{{rel, picture}}, edit: func(w *editorWorkspaceState, rels []string) error {
		return kindFiles{s: s, w: w}.editRows(nil, []string{mod.ObjectsFile}, func(d *mod.Data) error {
			o := mod.NewObject(key, name, rels[0], tree)
			if origin != "" {
				o.Origin = origin
				o.SetField("origin")
			}
			d.Objects.Objects = append(d.Objects.Objects, o)
			return nil
		})
	}}, err
}

// addObject is the add of a class made from the host file value: its key
// from the file's name, listed among the objects.
func addObject(at *pageAt) (pageImport, error) {
	if at.value == "" {
		return pageImport{}, wordErr("editor.structures.err.nopath")
	}
	key := classKeyOf(at.value, objectKeys(at.d.Objects.Objects))
	_, data, err := at.s.modAssetDraft(mod.ObjectPicture.Kind, at.value, key+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	return at.s.objectRowImport(at.x.word("editor.objects.add.name"), key, data, false, "")
}

// importObjectPicture is the host file value as the class's picture. The file
// it had leaves the mod when no class names it any more.
func importObjectPicture(at *objectAt) (pageImport, error) {
	if at.value == "" {
		return pageImport{}, wordErr("editor.structures.err.nopath")
	}
	rel, data, err := at.s.modAssetDraft(mod.ObjectPicture.Kind, at.value, at.r.Key+".png", noSlot)
	if err != nil {
		return pageImport{}, err
	}
	if _, err := decodeModPicture(data, objectEditorPictureRule); err != nil {
		return pageImport{}, at.x.inLanguage(err)
	}
	return at.brings([]modDraftFile{{rel, data}}, namefold.ModTree(at.r.Picture) == namefold.ModTree(rel), func(at *objectAt, rels []string) error {
		old := at.r.Picture
		at.r.Picture = rels[0]
		at.r.SetField("picture")
		return at.k.dropObjectPicture(*at.list, old)
	}), nil
}

// showObjectImport is the page's choice of the other game's object classes;
// nothing when the manifest names no install of the other game.
func showObjectImport(at *pageAt) shown {
	set, catalog, ok := at.s.otherGameObjects()
	if !ok {
		return nil
	}
	f := at.choice(0)
	for b := 1; b <= 0xff; b++ {
		if _, ok := otherObjectClass(set, b); ok {
			f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(b), fmt.Sprintf("%s (%d)", otherObjectName(catalog, b), b)))
		}
	}
	if len(f[0].Choices) == 0 {
		return shown{at.x.pageLine(ui.NoteInfo, at.key+".none", "", at.x.word("editor.objects.import.none"))}
	}
	return f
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

// importObject is the page's import of an object class of the other game.
func importObject(at *pageAt) (pageImport, error) { return importOtherOn(at, otherObjectKind) }

// otherObjectImport is the other game's object class b as the row key: its
// frame as the mod's PNG, its name and tree flag from the catalog.
func (s *mapInspectionEdits) otherObjectImport(b int, key string) (pageImport, error) {
	set, catalog, _ := s.otherGameObjects()
	var buf bytes.Buffer
	if err := png.Encode(&buf, set.Classes[b].Frame.RGBA()); err != nil {
		return pageImport{}, err
	}
	tree := false
	if catalog != nil {
		if oc, ok := catalog.ByCode(byte(b)); ok {
			tree = objectPaletteInput(oc).Tree
		}
	}
	return s.objectRowImport(otherObjectName(catalog, b), key, buf.Bytes(), tree, otherOrigin(b))
}

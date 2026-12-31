package mod

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"againrom/pkg/namefold"
)

type referenceRole uint8

const (
	referenceFile referenceRole = iota
	referenceMap
	referencePages
	referenceTown
)

// Reference is the one rule a value that names a file of the mod passes: a
// row field of a data file, or a "mod:" art key of a town description. The
// value is a relative slash path inside the mod with no dotted component,
// each component within the packed-name bound, and the extension the kind's
// reader takes when it takes one.
type Reference struct {
	// Kind is the data kind whose rows hold the value.
	Kind string
	// tables and fields are the rows and keys the tree description reads
	// the value from; none for a value that is not a row's.
	tables, fields []string
	// exts are the extensions the kind's reader takes; none takes any.
	exts []string
	// loose reads an unclean spelling as its clean path; otherwise it is
	// refused.
	loose bool
	role  referenceRole
	// list marks a field whose value is a list of paths; an empty element
	// names no file.
	list bool
	// keepFolder marks a reference whose files keep their old folder under
	// the kind's folder on a move, so companions and same-named files stay
	// together and apart.
	keepFolder bool
	// beside lists the files read beside each file the value names.
	beside []companion
}

// CompanionRole says how a companion file is read beside a row's file.
type CompanionRole uint8

const (
	// CompanionOutline is an outline sheet paired with a .256 sheet.
	CompanionOutline CompanionRole = iota + 1
	// CompanionPalette is a colour table beside a creature sheet.
	CompanionPalette
)

// BesideFile is one file read beside a row's file, in its folder.
type BesideFile struct {
	Path string
	Role CompanionRole
}

// BesideData is a companion file read from the mod.
type BesideData struct {
	BesideFile
	Bytes []byte
}

// companion is a group of files read beside a named file, in its folder:
// names in order, a gap ending the run at its first absent name, and ext
// limiting the group to files with one of these extensions.
type companion struct {
	names []string
	gap   bool
	ext   []string
	role  CompanionRole
}

func (c companion) applies(rel string) bool {
	if len(c.ext) == 0 {
		return true
	}
	return slices.ContainsFunc(c.ext, func(ext string) bool { return namefold.HostEqual(path.Ext(rel), ext) })
}

// Beside lists the companion files of rel that the mod holds, asking present
// whether it holds a path; a run with a gap ends at its first absent name.
func (r Reference) Beside(rel string, present func(path string) bool) []BesideFile {
	var out []BesideFile
	dir := path.Dir(rel)
	for _, c := range r.beside {
		if !c.applies(rel) {
			continue
		}
		for _, name := range c.names {
			p := path.Join(dir, name)
			if !present(p) {
				if c.gap {
					break
				}
				continue
			}
			out = append(out, BesideFile{Path: p, Role: c.role})
		}
	}
	return out
}

// BesideNames lists every companion file rel can be read with, in reading
// order, whether or not the mod holds it.
func (r Reference) BesideNames(rel string) []BesideFile {
	return r.Beside(rel, func(string) bool { return true })
}

// ReadBeside reads the companion files of rel from the mod at dir or from
// pending, which holds a file not written yet; a missing companion is
// skipped, and a run with a gap ends at its first missing name.
func (r Reference) ReadBeside(dir, rel string, pending func(rel string) ([]byte, bool)) ([]BesideData, error) {
	bytes := map[string][]byte{}
	var err error
	present := func(p string) bool {
		if err != nil {
			return false
		}
		b, e := readBeside(dir, p, pending)
		if e != nil {
			err = e
			return false
		}
		if b == nil {
			return false
		}
		bytes[p] = b
		return true
	}
	var out []BesideData
	for _, f := range r.Beside(rel, present) {
		out = append(out, BesideData{BesideFile: f, Bytes: bytes[f.Path]})
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// KeepsFolder reports whether a file a row names as rel keeps its old folder
// under the kind's folder on a move.
func (r Reference) KeepsFolder(rel string) bool {
	if r.keepFolder {
		return true
	}
	return slices.ContainsFunc(r.beside, func(c companion) bool { return c.applies(rel) })
}

// creaturePaletteNames are the colour tables beside a creature sheet, in
// tier order.
func creaturePaletteNames() []string {
	out := make([]string, MaxCreatureFace)
	for t := 1; t <= MaxCreatureFace; t++ {
		out[t-1] = CreaturePaletteName(t)
	}
	return out
}

// The values of a mod's files that name another file of the mod.
var (
	ItemSprite       = Reference{Kind: "items", tables: []string{"item", "change", "weapon", "material", "treasure", "thing"}, fields: []string{"sprite", "doll_mfighter", "doll_mmage", "doll_ffighter", "doll_fmage"}, exts: []string{".png"}}
	BodySheetPicture = Reference{Kind: "body sheets", tables: []string{"body"}, fields: []string{"heroes", "heroes_l"}, exts: []string{".png", ".256"},
		beside: []companion{{names: []string{CreatureOverlay}, ext: []string{Sheet256Ext}, role: CompanionOutline}}}
	MissionMap       = Reference{Kind: "missions", tables: []string{"mission"}, fields: []string{"map"}, loose: true, role: referenceMap}
	MissionTexts     = Reference{Kind: "missions", tables: []string{"mission"}, fields: []string{"texts"}, loose: true, role: referencePages}
	TownDescription  = Reference{Kind: "towns", tables: []string{"town"}, fields: []string{"description"}, exts: []string{".json"}, loose: true, role: referenceTown}
	TownArt          = Reference{Kind: "towns", loose: true}
	TownPicture      = Reference{Kind: "towns", tables: []string{"town"}, fields: []string{"picture"}, exts: []string{".png"}, loose: true}
	SpeakerPicture   = Reference{Kind: "speakers", tables: []string{"speaker"}, fields: []string{"picture"}, loose: true}
	StructurePicture = Reference{Kind: "structures", tables: []string{"structure"}, fields: []string{"picture", "destroyed", "info_picture"}, exts: []string{".png"}}
	ButtonIcon       = Reference{Kind: "button pictures", exts: []string{".png"}}
	ObjectPicture    = Reference{Kind: "objects", tables: []string{"object"}, fields: []string{"picture"}, exts: []string{".png"}}
	SpellIcon        = Reference{Kind: "spells", tables: []string{"spell"}, fields: []string{"icon"}, exts: []string{".png"}}
	SpellEffect      = Reference{Kind: "spells", tables: []string{"spell"}, fields: []string{"cast", "burst"}, exts: []string{".16a", ".256"}}
	SpellSound       = Reference{Kind: "spells", tables: []string{"spell"}, fields: []string{"cast_sound", "burst_sound"}, exts: []string{".wav"}}
	CreatureSheet    = Reference{Kind: "creatures", tables: []string{"creature"}, fields: []string{"sheet"}, exts: []string{".256"}, keepFolder: true,
		beside: []companion{
			{names: []string{CreatureOverlay}, role: CompanionOutline},
			{names: creaturePaletteNames(), gap: true, role: CompanionPalette},
		}}
	CreaturePicture = Reference{Kind: "creatures", tables: []string{"creature"}, fields: []string{"info_picture"}, exts: []string{".bmp"}, keepFolder: true}
	CreaturePalette = Reference{Kind: "creatures", exts: []string{".pal"}}
	CreatureSound   = Reference{Kind: "creatures", tables: []string{"creature"}, fields: []string{"sounds"}, exts: []string{".wav"}, list: true, keepFolder: true}
)

// The files a creature row's folder holds by name: the sheet the editor
// writes, the outline sheet the loader reads beside any sheet, and the
// portrait the editor writes.
const (
	CreatureSheetName    = "sprites.256"
	CreatureOverlay      = "spritesb.256"
	CreaturePortraitName = "info.bmp"
)

// Sheet256Ext is the extension of a 256-colour unit sheet a body row may
// name instead of a PNG picture.
const Sheet256Ext = ".256"

// NamesSheet256 reports whether value names a 256-colour unit sheet.
func NamesSheet256(value string) bool { return namefold.HostEqual(path.Ext(value), Sheet256Ext) }

// Names reports whether value carries an extension the kind's reader takes,
// without case: the test that tells a file of the mod from another name.
func (r Reference) Names(value string) bool {
	return slices.ContainsFunc(r.exts, func(ext string) bool { return namefold.HostEqual(path.Ext(value), ext) })
}

// Path is the clean path inside the mod that value names, or why it names
// none.
func (r Reference) Path(value string) (string, error) {
	rel, err := modFilePath(value)
	if err != nil {
		return "", err
	}
	if !r.loose && rel != value {
		return "", Refuse("editor.mod.why.ref.clean", fmt.Errorf("%q is not a clean path inside the mod folder", value), value)
	}
	if len(r.exts) != 0 && !r.Names(rel) {
		return "", Refuse("editor.mod.why.ref.ext", fmt.Errorf("%q is not a %s file", value, strings.Join(r.exts, " or ")), value, strings.Join(r.exts, ", "))
	}
	for _, c := range strings.Split(rel, "/") {
		if err := checkPackedComponent(c); err != nil {
			return "", refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %v", rel, err), err, rel)
		}
	}
	return rel, nil
}

// Check is Path for the value of field at line of file, its refusal naming
// them.
func (r Reference) Check(file string, line int, field, value string) (string, error) {
	rel, err := r.Path(value)
	if err != nil {
		return "", atRow(file, line, refuseIn("editor.mod.wrap.fieldof", fmt.Errorf("%s %w", field, err), err, field))
	}
	return rel, nil
}

// Read reads the file value names from the tree, with its clean path. A
// value the rule refuses and a file the tree does not hold are both errors.
func (r Reference) Read(t Tree, value string) ([]byte, string, error) {
	rel, err := r.Path(value)
	if err != nil {
		return nil, "", err
	}
	return t.ReadInside(rel)
}

// ReadIn is Read from the mod at dir, a folder or a packed file.
func (r Reference) ReadIn(dir, value string) ([]byte, string, error) {
	t, err := OpenTree(dir)
	if err != nil {
		return nil, "", err
	}
	return r.Read(t, value)
}

// AssetPlace is the folder under assets a mod's own files of the kind lie in
// and the extensions the tree takes there; "" for a kind with none.
func (k DataKind) AssetPlace() (folder string, exts []string) {
	for _, p := range k.Paths {
		parts := strings.Split(p, "/")
		if len(parts) < 3 || parts[0] != AssetsFolder {
			continue
		}
		folder = parts[0] + "/" + parts[1]
		exts = append(exts, path.Ext(p))
	}
	return folder, exts
}

// AssetsFolder holds a mod's own pictures and other files, one folder a
// kind.
const AssetsFolder = "assets"

// MaxNameBytes is the most bytes one component of a path in a mod holds.
const MaxNameBytes = maxPackedNameBytes

// AssetKind is the data kind whose own files lie in assets/<folder>.
func AssetKind(folder string) (DataKind, bool) {
	for _, k := range dataKinds {
		if place, _ := k.AssetPlace(); place == AssetsFolder+"/"+folder {
			return k, true
		}
	}
	return DataKind{}, false
}

// inPlace reports whether rel lies where the tree keeps the kind's own
// files; a kind with no such place keeps them anywhere.
func (k DataKind) inPlace(rel string) bool {
	place, _ := k.AssetPlace()
	return place == "" || slices.ContainsFunc(k.Paths, func(p string) bool { return treeMatch(p, rel) })
}

// inFolder reports whether rel lies in the kind's folder under assets,
// whatever its extension: the place of a file an art key names, which the
// game reads in every art format.
func (k DataKind) inFolder(rel string) bool {
	place, _ := k.AssetPlace()
	return place == "" || strings.HasPrefix(namefold.ModTree(rel), namefold.ModTree(place)+"/")
}

// folderAdvice names where a file an art key names as rel belongs.
func (k DataKind) folderAdvice(rel string) string {
	place, _ := k.AssetPlace()
	return place + "/<name>" + path.Ext(rel)
}

// placeAdvice names where a file of the kind named as rel belongs.
func (k DataKind) placeAdvice(rel string) string {
	place, exts := k.AssetPlace()
	ext := exts[0]
	for _, e := range exts {
		if namefold.HostEqual(path.Ext(rel), e) {
			ext = e
		}
	}
	return place + "/<name>" + ext
}

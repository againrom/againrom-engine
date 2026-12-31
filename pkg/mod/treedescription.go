package mod

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
)

func (r Reference) paths(value string) []string {
	if r.role != referenceMap && r.role != referencePages {
		return []string{value}
	}
	var out []string
	for _, l := range locale.All() {
		out = append(out, missionPath(value, l.Code))
	}
	return out
}

type TreeFile struct {
	Path   string
	Kind   string
	Digest bool
	// Carried marks a file admitted only by a row's list field or a beside
	// rule; it stays admitted and listed, but out of the fingerprint.
	Carried bool
}

// TreeDescription is the table's admission of held files, including old row paths.
type TreeDescription struct {
	Files    []TreeFile
	Warnings []string
	// OldPaths are the data rows whose file value carries an old-path
	// warning, one each; a mission row's old map and pages are moved by
	// TreeLayout.
	OldPaths []OldPath
	// Kept lists files that scripts, install layers or unchanged rows
	// still read at their original paths, including sheet companions and
	// town artwork.
	Kept []string
}

func (d TreeDescription) HoldsDialogues() bool {
	return slices.ContainsFunc(d.Files, func(f TreeFile) bool { return f.Kind == dialoguesKind })
}

// OldPath is the value of Key at Line of data file File that names the file
// Rel outside the folder under assets that holds the kind's files. Index is
// the element of a list value, from 0, or -1 for a string value; Ref is the
// reference rule that names Rel.
type OldPath struct {
	File, Key, Rel, Folder string
	Line                   int
	Index                  int
	Ref                    Reference
}

func (d TreeDescription) Admits(rel string) bool {
	return slices.ContainsFunc(d.Files, func(f TreeFile) bool { return namefold.ModTree(f.Path) == namefold.ModTree(rel) })
}

func treeMatch(pattern, rel string) bool {
	a, b := strings.Split(namefold.ModTree(pattern), "/"), strings.Split(namefold.ModTree(rel), "/")
	var match func([]string, []string) bool
	match = func(a, b []string) bool {
		if len(a) == 0 {
			return len(b) == 0
		}
		if a[0] == "**" {
			return match(a[1:], b) || len(b) > 0 && match(a, b[1:])
		}
		if len(b) == 0 {
			return false
		}
		switch a[0] {
		case "{lang}":
			if !locale.Known(b[0]) {
				return false
			}
		case "{layer}":
			if b[0] != CommonFiles && !locale.Known(b[0]) {
				return false
			}
		default:
			if strings.HasPrefix(a[0], "<n>") {
				ext := path.Ext(a[0])
				if _, ok := missionMapNumber(strings.TrimSuffix(b[0], ext) + ".alm"); !ok || ext != path.Ext(b[0]) {
					return false
				}
			} else if ok, _ := path.Match(a[0], b[0]); !ok {
				return false
			}
		}
		return match(a[1:], b[1:])
	}
	return match(a, b)
}

func (k DataKind) takes(rel string) bool {
	for _, p := range append(slices.Clone(k.Files), k.Paths...) {
		if treeMatch(p, rel) {
			return true
		}
	}
	return false
}

func kindForPath(rel string) (DataKind, bool) {
	for _, k := range dataKinds {
		if k.takes(rel) {
			return k, true
		}
	}
	return DataKind{}, false
}

// KeptByKey reports files the game reads even without a row naming them.
func KeptByKey(rel string) bool {
	k, ok := kindForPath(rel)
	return ok && k.keptByKey(rel)
}

func (k DataKind) keptByKey(rel string) bool {
	return k.install != "" || ScriptPath(rel) || ButtonPicture(rel)
}

// describe is the file description read from the files.
func (t Tree) describe() (TreeDescription, error) {
	var out TreeDescription
	references := map[string]string{}
	plainRef := map[string]bool{}
	carriedRef := map[string]bool{}
	addFile := func(rel, kind string, carried bool) {
		if resolved, err := modFilePath(rel); err == nil {
			key := namefold.ModTree(resolved)
			references[key] = kind
			if carried {
				carriedRef[key] = true
			} else {
				plainRef[key] = true
			}
		}
	}
	add := func(rel, kind string) { addFile(rel, kind, false) }
	addCarried := func(rel, kind string) { addFile(rel, kind, true) }
	patterns := map[string]string{}
	warn := func(file string, line int, format string, args ...any) {
		out.Warnings = append(out.Warnings, (&ItemFileError{File: file, Line: line, Msg: fmt.Sprintf(format, args...)}).Error())
	}
	present := func(rel string) bool {
		st, err := t.Stat(rel)
		return err == nil && !st.IsDir()
	}
	keptByKey := map[string]string{}
	keep := func(rel string) {
		if resolved, err := modFilePath(rel); err == nil && present(resolved) {
			keptByKey[namefold.ModTree(resolved)] = resolved
		}
	}
	manifest, err := t.ReadFile(ManifestName)
	if err == nil {
		m, err := ParseManifest(manifest)
		if err == nil && m.Entry != "" {
			add(m.Entry, "entry script")
			keep(m.Entry)
		}
	} else if !fsNotExist(err) {
		return out, err
	}
	for _, k := range dataKinds {
		if !k.Validates() {
			continue
		}
		for index, file := range k.Files {
			if st, err := t.Stat(file); fsNotExist(err) || err == nil && st.IsDir() {
				continue
			} else if err != nil {
				return out, err
			}
			src, _, err := t.ReadInside(file)
			if err != nil {
				return out, err
			}
			if index > 0 {
				warn(file, 0, "use %s for %s", k.Files[0], k.Name)
			}
			if len(k.references) == 0 {
				continue
			}
			tables, err := parseTOMLWith(src, tomlOptions{arrays: true, quotedKeys: true})
			if err != nil && t.draft {
				continue
			}
			if err != nil {
				return out, refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", file, err), err, file)
			}
			for _, row := range tables {
				for _, field := range k.referenceFields(row) {
					ref, pair := field.ref, field.pair
					for _, value := range rowRefValues(ref, pair) {
						rel, err := ref.Path(value.name)
						if err != nil {
							continue
						}
						old := (ref.role == referenceFile || ref.role == referenceTown) && !k.inPlace(rel)
						if old {
							warn(file, pair.line, "%s %s uses an old path; use %s", pair.key, rel, k.placeAdvice(rel))
							place, _ := k.AssetPlace()
							out.OldPaths = append(out.OldPaths, OldPath{File: file, Line: pair.line, Key: pair.key, Rel: rel, Folder: path.Base(place), Index: value.index, Ref: ref})
						}
						switch ref.role {
						case referenceMap:
							place := MissionPlace{Map: rel}
							add(rel, missionMapsKind)
							patterns[namefold.ModTree(place.Pages("")+"/"+pagePattern)] = missionPagesKind
							add(place.Labels(), mapLabelsKind)
							patterns[namefold.ModTree(place.Dialogs()+"/*.toml")] = dialoguesKind
						case referencePages:
							patterns[namefold.ModTree(path.Join(rel, pagePattern))] = missionPagesKind
							if locale.Known(path.Base(rel)) {
								patterns[namefold.ModTree(path.Join(path.Dir(rel), path.Base(pagePattern)))] = missionPagesKind
							}
						case referenceTown:
							add(rel, k.Name)
							if err := t.describeTownArt(k, rel, add, warn, keep); err != nil {
								return out, err
							}
							if !old {
								keep(rel)
							}
						default:
							if ref.list {
								addCarried(rel, k.Name)
							} else {
								add(rel, k.Name)
							}
							beside := ref.Beside(rel, present)
							for _, b := range beside {
								addCarried(b.Path, k.Name)
							}
							if !old {
								keep(rel)
								for _, b := range beside {
									keep(b.Path)
								}
							}
						}
					}
					if ref.role == referenceMap && !(MissionPlace{Map: pair.val.str}).InTree() {
						folder := MapsFolder
						if strings.Contains(pair.val.str, langToken) {
							folder = path.Join(folder, langToken)
						}
						warn(file, pair.line, "map %s uses an old path; use %s/<stem>%s", pair.val.str, folder, path.Ext(pair.val.str))
					}
				}
				if row.name == "mission" && k.Name == "missions" {
					t.describeMissionPages(file, row, warn)
				}
				if row.name == "spell" && k.Name == "spells" {
					for _, pair := range row.pairs {
						if pair.key == "imported" && pair.val.kind == tomlBool && pair.val.flag {
							warn(file, pair.line, ImportedPicturesWarning)
						}
					}
				}
			}
		}
	}
	err = t.WalkVisible(func(rel string, d fs.DirEntry) error {
		if d.IsDir() {
			return nil
		}
		key := namefold.ModTree(rel)
		kind, digest := references[key], true
		named := kind != ""
		k, covered := kindForPath(rel)
		if covered {
			kind, digest = k.Name, !k.NoDigest
			if k.keptByKey(rel) {
				keptByKey[key] = rel
			}
			if place, _ := k.AssetPlace(); place != "" && !named && !k.keptByKey(rel) && !slices.Contains(k.Files, rel) {
				warn(rel, 0, "no row names this file of %s; the game does not read it", k.Name)
			}
		}
		pattern := ""
		if kind == "" {
			var matching []string
			for p := range patterns {
				if treeMatch(p, rel) {
					matching = append(matching, p)
				}
			}
			slices.Sort(matching)
			if len(matching) > 0 {
				pattern = matching[0]
				kind = patterns[pattern]
			}
		} else if carriedRef[key] && !plainRef[key] && !covered {
			for p := range patterns {
				if treeMatch(p, rel) {
					pattern = p
					break
				}
			}
		}
		if kind == "" {
			warn(rel, 0, "no fixed-tree kind reads this file; it is excluded from packing and the digest")
			return nil
		}
		carried := carriedRef[key] && !plainRef[key] && !covered && pattern == ""
		out.Files = append(out.Files, TreeFile{Path: rel, Kind: kind, Digest: digest, Carried: carried})
		return nil
	})
	slices.Sort(out.Warnings)
	for _, rel := range keptByKey {
		out.Kept = append(out.Kept, rel)
	}
	slices.Sort(out.Kept)
	return out, err
}

func fsNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// rowRefValue is one path a row field names: the value itself or one string
// element of its list, with the element's index or -1 for a string value.
type rowRefValue struct {
	name  string
	index int
}

func rowRefValues(ref Reference, pair tomlPair) []rowRefValue {
	if ref.list {
		if pair.val.kind != tomlArray {
			return nil
		}
		var out []rowRefValue
		for i, e := range pair.val.list {
			if e.kind == tomlString && e.str != "" {
				out = append(out, rowRefValue{name: e.str, index: i})
			}
		}
		return out
	}
	if pair.val.kind != tomlString {
		return nil
	}
	var out []rowRefValue
	for _, name := range ref.paths(pair.val.str) {
		out = append(out, rowRefValue{name: name, index: -1})
	}
	return out
}

func (t Tree) describeTownArt(k DataKind, rel string, add func(string, string), warn func(string, int, string, ...any), keep func(string)) error {
	if _, err := t.Stat(rel); fsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	src, _, err := t.ReadInside(rel)
	if fsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	d, err := town.Parse(src)
	if err != nil {
		return nil
	}
	files, err := TownArtFiles(d)
	if err != nil {
		return err
	}
	for _, f := range files {
		add(f.Path, k.Name)
		keep(f.Path)
		if !k.inFolder(f.Path) {
			warn(rel, 0, "art %s uses an old path; use %s%s", f.Key, ModArtPrefix, k.folderAdvice(f.Path))
		}
	}
	return nil
}

func (t Tree) describeMissionPages(file string, row tomlTable, warn func(string, int, string, ...any)) {
	values := map[string]tomlPair{}
	for _, p := range row.pairs {
		values[p.key] = p
	}
	mapPath, texts := path.Clean(values["map"].val.str), values["texts"].val.str
	if texts != "" {
		texts = path.Clean(texts)
	}
	place := MissionPlace{Map: mapPath}
	if texts != "" && !place.holdsPages(texts) {
		p := values["texts"]
		preferred := place
		if !place.InTree() {
			preferred = PlaceMission(MissionStem(mapPath), false)
			if strings.Contains(mapPath, langToken) {
				preferred = PlaceLanguageMission(langToken, MissionStem(mapPath), false)
			}
		}
		warn(file, p.line, "texts %s uses an old path; use %s or its language folder", texts, preferred.Pages(""))
	}
	for _, key := range []string{"title", "briefing"} {
		p := values[key]
		if p.val.str == "" {
			continue
		}
		for _, l := range locale.All() {
			lang := l.Code
			m := Mission{Map: missionPath(mapPath, lang), Texts: missionPath(texts, lang), textsTemplate: texts}
			layer, err := m.ReadPageLayer(PageMod, t.Path(), lang)
			if _, held := ResolvePages(nil, layer)[key+".txt"]; err == nil && held {
				warn(file, p.line, "%s key overrides %s.txt for %s", key, key, lang)
			}
		}
	}
}

type referenceField struct {
	ref  Reference
	pair tomlPair
}

func (k DataKind) referenceFields(row tomlTable) []referenceField {
	var out []referenceField
	for _, ref := range k.references {
		if !slices.Contains(ref.tables, row.name) {
			continue
		}
		for _, pair := range row.pairs {
			if slices.Contains(ref.fields, pair.key) {
				out = append(out, referenceField{ref, pair})
			}
		}
	}
	return out
}

type RowReference struct {
	Path, Field string
	Line        int
	Ref         Reference
}

func (r RowReference) TownDescription() bool { return r.Ref.role == referenceTown }

// CanNameAny limits read failures to the kinds that could own a candidate.
func (k DataKind) CanNameAny(candidates map[string]string) bool {
	for _, ref := range k.references {
		if ref.role == referenceTown || len(ref.exts) == 0 {
			return true
		}
		for _, rel := range candidates {
			if ref.Names(rel) {
				return true
			}
			for _, group := range ref.beside {
				if slices.ContainsFunc(group.names, func(n string) bool { return namefold.ModTree(n) == namefold.ModTree(path.Base(rel)) }) {
					return true
				}
			}
		}
	}
	return false
}

func (k DataKind) NamesFiles() bool { return len(k.references) > 0 }

func (k DataKind) RowReferences(src []byte) ([]RowReference, error) {
	tables, err := parseTOMLWith(src, tomlOptions{arrays: true, quotedKeys: true})
	if err != nil {
		return nil, err
	}
	var out []RowReference
	for _, row := range tables {
		for _, field := range k.referenceFields(row) {
			for _, value := range rowRefValues(field.ref, field.pair) {
				if value.name == "" {
					continue
				}
				rel, err := field.ref.Path(value.name)
				if err != nil {
					continue
				}
				out = append(out, RowReference{rel, field.pair.key, field.pair.line, field.ref})
			}
		}
	}
	return out, nil
}

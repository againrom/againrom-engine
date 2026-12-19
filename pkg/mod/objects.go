package mod

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// MaxObjectSide is the bound of an object picture's width and height in
// pixels.
const MaxObjectSide = 256

var objectKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// Object is one object class a mod declares: a tree or a decoration a map
// places by its placement byte. The engine gives it the next free placement
// byte above the install's classes (ObjectIDs).
type Object struct {
	Mod, File string
	Line      int
	// Dir is the mod's folder or RES file.
	Dir string

	Key  string
	Name string
	// Picture is the class's PNG, Width x Height pixels within the mod;
	// PictureBytes is its content when the mod loaded.
	Picture      string
	PictureBytes []byte
	// Tree lists the class in the editor's Trees palette; otherwise it lists
	// in Decor.
	Tree bool
	Off  bool

	Fields []PatchField
}

// ObjectData is the object rows the mods declare, in load order.
type ObjectData struct {
	Objects []Object
	Order   Precedence
}

// Empty reports whether no mod declares an object.
func (d ObjectData) Empty() bool { return len(d.Objects) == 0 }

// ParseObjects reads data/objects.toml of the mod id: [[object]] tables
// with the keys key, name, picture, tree and off. A refusal names the file
// and the line.
func ParseObjects(id, file string, data []byte) (ObjectData, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return ObjectData{}, fileError(file, err)
	}
	bad := func(line int, format string, args ...any) error {
		return &ItemFileError{File: file, Line: line, Msg: fmt.Sprintf(format, args...)}
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return ObjectData{}, bad(p.line, "%s is outside a [[object]] table", p.key)
	}
	var out ObjectData
	seen := map[string]bool{}
	for _, t := range tables[1:] {
		if t.name != "object" || !t.array {
			return ObjectData{}, bad(t.line, "unknown table %q (this file holds [[object]])", t.name)
		}
		o := Object{Mod: id, File: file, Line: t.line}
		hasKey := false
		for _, p := range t.pairs {
			var err error
			text := func(dst *string) {
				if p.val.kind != tomlString || p.val.str == "" {
					err = bad(p.line, "%s must be a string that is not empty", p.key)
					return
				}
				*dst = p.val.str
			}
			switch p.key {
			case "key":
				text(&o.Key)
				if err == nil && !objectKeyPattern.MatchString(o.Key) {
					err = bad(p.line, "key %q must be 1 to 32 characters of a-z, 0-9 and _, starting with a letter", o.Key)
				}
				hasKey = true
			case "name":
				text(&o.Name)
			case "picture":
				text(&o.Picture)
			case "tree":
				if p.val.kind != tomlBool {
					err = bad(p.line, "tree must be true or false, not %s", p.val.kind)
				}
				o.Tree = p.val.flag
			case OffField:
				if p.val.kind != tomlBool {
					err = bad(p.line, "off must be true or false, not %s", p.val.kind)
				}
				o.Off = p.val.flag
			default:
				err = bad(p.line, "unknown key %q (keys: key, name, picture, tree, off)", p.key)
			}
			if err != nil {
				return ObjectData{}, err
			}
			if p.key != "key" {
				o.Fields = append(o.Fields, PatchField{Name: p.key, Line: p.line})
			}
		}
		if !hasKey {
			return ObjectData{}, bad(t.line, "[[object]] has no key")
		}
		if seen[o.Key] {
			return ObjectData{}, bad(t.line, "object %q stands twice in this file", o.Key)
		}
		seen[o.Key] = true
		out.Objects = append(out.Objects, o)
	}
	return out, nil
}

func (o Object) fieldLine(name string) int {
	if i := slices.IndexFunc(o.Fields, func(f PatchField) bool { return f.Name == name }); i >= 0 {
		return o.Fields[i].Line
	}
	return o.Line
}

// Errorf is a refusal of the row's field, naming the mod and its file.
func (o Object) Errorf(field, format string, args ...any) error {
	return Source{Mod: o.Mod, File: o.File, Line: o.fieldLine(field)}.Errorf(format, args...)
}

// apply writes the fields o sets into r.
func (o Object) apply(r *Object) {
	r.Mod, r.File, r.Line, r.Dir, r.Key = o.Mod, o.File, o.Line, o.Dir, o.Key
	for _, f := range o.Fields {
		switch f.Name {
		case "name":
			r.Name = o.Name
		case "picture":
			r.Picture, r.PictureBytes = o.Picture, o.PictureBytes
		case "tree":
			r.Tree = o.Tree
		}
	}
}

// ObjectIDs is the ordinal of each object key of d: the key's place among
// the distinct keys in the order the mods and their rows state them, off rows
// included, so switching a row off leaves every other class its byte.
func ObjectIDs(d ObjectData) map[string]int {
	ids := map[string]int{}
	for _, o := range d.Objects {
		if _, ok := ids[o.Key]; !ok {
			ids[o.Key] = len(ids)
		}
	}
	return ids
}

// MergeObjects is the object rows of the set after the layer step. Layer 0
// holds none. The result is in the order of ObjectIDs; a row the layers
// leave without a name or a picture is refused at its line.
func MergeObjects(d ObjectData) ([]Object, []Override, error) {
	patches := make([]Patch[string, Object], 0, len(d.Objects))
	for _, o := range d.Objects {
		patches = append(patches, Patch[string, Object]{Source: Source{Mod: o.Mod, File: o.File, Line: o.Line},
			Key: o.Key, Fields: o.Fields, Off: o.Off, Apply: o.apply})
	}
	l, err := Merge("object", nil, func(o Object) string { return o.Key }, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	for i := range l.Records {
		o := &l.Records[i]
		if o.Name == "" {
			return nil, nil, o.Errorf("name", "object %q has no name", o.Key)
		}
		if len(o.PictureBytes) == 0 {
			return nil, nil, o.Errorf("picture", "object %q has no picture", o.Key)
		}
	}
	ids := ObjectIDs(d)
	slices.SortFunc(l.Records, func(a, b Object) int { return ids[a.Key] - ids[b.Key] })
	return l.Records, l.Overrides, nil
}

// NewObject is a row of the key that sets a name, a picture and a tree flag.
func NewObject(key, name, picture string, tree bool) Object {
	o := Object{Key: key, Name: name, Picture: picture, Tree: tree}
	for _, f := range []string{"name", "picture", "tree"} {
		o.SetField(f)
	}
	return o
}

// SetField marks name as a key the row sets, so the writer writes it.
func (o *Object) SetField(name string) {
	if !slices.ContainsFunc(o.Fields, func(f PatchField) bool { return f.Name == name }) {
		o.Fields = append(slices.Clone(o.Fields), PatchField{Name: name, Line: o.Line})
	}
}

// writeObjects is the objects kind's writer: source made to hold
// d.Objects.Objects, each [[object]] table kept where it stands with its
// lines but for the keys it changes.
func writeObjects(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Objects.Objects, rowFile[[]Object]{
		parse: func(b []byte) ([]Object, error) {
			o, err := ParseObjects("", rel, b)
			return o.Objects, err
		},
		rows:     objectSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

func objectSourceRows(list []Object) ([]sourceRow, error) {
	rows := make([]sourceRow, len(list))
	for i, o := range list {
		sets := func(name string) bool {
			return slices.ContainsFunc(o.Fields, func(f PatchField) bool { return f.Name == name })
		}
		q, err := writeString(o.Key)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.object", fmt.Errorf("object %q: key: %w", o.Key, err), err, o.Key, "key")
		}
		pairs := []missionPair{{"key", q}}
		for _, f := range []struct{ key, value string }{{"name", o.Name}, {"picture", o.Picture}} {
			if !sets(f.key) || f.value == "" {
				continue
			}
			q, err := writeString(f.value)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.object", fmt.Errorf("object %q: %s: %w", o.Key, f.key, err), err, o.Key, f.key)
			}
			pairs = append(pairs, missionPair{f.key, q})
		}
		if sets("tree") {
			pairs = append(pairs, missionPair{"tree", strconv.FormatBool(o.Tree)})
		}
		if sets(OffField) {
			pairs = append(pairs, missionPair{OffField, strconv.FormatBool(o.Off)})
		}
		rows[i] = sourceRow{table: "object", identity: o.Key, pairs: pairs}
	}
	return rows, nil
}

// ReadObjects parses an objects file of the mod at dir and reads each
// picture a row names, refusing a missing one at its line. A picture
// pending holds is taken from there and not from the mod, for a file not
// written yet.
func ReadObjects(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (ObjectData, error) {
	d, err := ParseObjects(id, rel, src)
	if err != nil {
		return ObjectData{}, err
	}
	for i := range d.Objects {
		o := &d.Objects[i]
		o.Dir = dir
		if o.Picture == "" {
			continue
		}
		if pending != nil {
			if b, ok := pending(o.Picture); ok {
				o.PictureBytes = b
				continue
			}
		}
		b, _, err := ObjectPicture.ReadIn(dir, o.Picture)
		if err != nil {
			return ObjectData{}, WithWords(&ItemFileError{File: rel, Line: o.fieldLine("picture"), Msg: fmt.Sprintf("picture %q: %v", o.Picture, err)}, err)
		}
		o.PictureBytes = b
	}
	return d, nil
}

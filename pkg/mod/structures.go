package mod

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// The bounds of a structure row: a footprint of at most 32 cells (the
// definition entry's two cell sets are 32-bit), a picture at most eight
// cells tall, a health the game's 16-bit health word holds.
const (
	MaxStructureCells  = 32
	MaxStructureSide   = 8
	MaxStructureHealth = 30000
	// MaxInfoWidth and MaxInfoHeight bound the info window's picture.
	MaxInfoWidth  = 160
	MaxInfoHeight = 240
)

var structureKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// Structure is one structure class a mod declares: a building or other
// still object placed on a map as a type-4 record. The engine gives it a
// class id above the install's (StructureIDs).
type Structure struct {
	Mod, File string
	Line      int
	// Dir is the mod's folder or RES file.
	Dir string

	Key  string
	Name string
	// Picture is the class's PNG, Width x FullHeight cells of 32 pixels;
	// Destroyed the same grid shown once the structure is destroyed;
	// InfoPicture the figure of the info window. Each is relative to the
	// mod; the Bytes are their content when the mod loaded.
	Picture, Destroyed, InfoPicture            string
	PictureBytes, DestroyedBytes, InfoPicBytes []byte
	// Width and Height are the cells the class blocks; FullHeight the
	// picture's rows, at least Height, the rows above the back row standing
	// over the cells behind.
	Width, Height, FullHeight int
	// Health is the maximum health; 0 is indestructible.
	Health int
	// NoHover reports a class the cursor passes over without a card.
	NoHover bool
	Off     bool
	// Origin marks a row the editor wrote for a class of the other game: the
	// text "second-game:" and that class's id. A row written by hand has none.
	Origin string

	Fields []PatchField
}

// StructureData is the structure rows the mods declare, in load order.
type StructureData struct {
	Structures []Structure
	Order      Precedence
}

// Empty reports whether no mod declares a structure.
func (d StructureData) Empty() bool { return len(d.Structures) == 0 }

// Rows is the cell count of the picture's grid.
func (s Structure) Rows() int {
	if s.FullHeight == 0 {
		return s.Height
	}
	return s.FullHeight
}

// ParseStructures reads data/structures.toml of the mod id: [[structure]]
// tables with the keys key, name, picture, destroyed, info_picture, width,
// height, full_height, health, hover, origin and off. A refusal names the file and
// the line.
func ParseStructures(id, file string, data []byte) (StructureData, error) {
	tables, err := parseTOMLWith(data, tomlOptions{arrays: true})
	if err != nil {
		return StructureData{}, fileError(file, err)
	}
	bad := func(line int, format string, args ...any) error {
		return &ItemFileError{File: file, Line: line, Msg: fmt.Sprintf(format, args...)}
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return StructureData{}, bad(p.line, "%s is outside a [[structure]] table", p.key)
	}
	var out StructureData
	seen := map[string]bool{}
	for _, t := range tables[1:] {
		if t.name != "structure" || !t.array {
			return StructureData{}, bad(t.line, "unknown table %q (this file holds [[structure]])", t.name)
		}
		s := Structure{Mod: id, File: file, Line: t.line}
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
			number := func(dst *int, lo, hi int64) {
				if p.val.kind != tomlInt || p.val.num < lo || p.val.num > hi {
					err = bad(p.line, "%s must be an integer from %d to %d", p.key, lo, hi)
					return
				}
				*dst = int(p.val.num)
			}
			switch p.key {
			case "key":
				text(&s.Key)
				if err == nil && !structureKeyPattern.MatchString(s.Key) {
					err = bad(p.line, "key %q must be 1 to 32 characters of a-z, 0-9 and _, starting with a letter", s.Key)
				}
				hasKey = true
			case "name":
				text(&s.Name)
			case "origin":
				text(&s.Origin)
			case "picture":
				text(&s.Picture)
			case "destroyed":
				text(&s.Destroyed)
			case "info_picture":
				text(&s.InfoPicture)
			case "width":
				number(&s.Width, 1, MaxStructureSide)
			case "height":
				number(&s.Height, 1, MaxStructureSide)
			case "full_height":
				number(&s.FullHeight, 1, MaxStructureSide)
			case "health":
				number(&s.Health, 0, MaxStructureHealth)
			case "hover":
				if p.val.kind != tomlBool {
					err = bad(p.line, "hover must be true or false, not %s", p.val.kind)
				}
				s.NoHover = !p.val.flag
			case OffField:
				if p.val.kind != tomlBool {
					err = bad(p.line, "off must be true or false, not %s", p.val.kind)
				}
				s.Off = p.val.flag
			default:
				err = bad(p.line, "unknown key %q (keys: key, name, picture, destroyed, info_picture, width, height, full_height, health, hover, origin, off)", p.key)
			}
			if err != nil {
				return StructureData{}, err
			}
			if p.key != "key" {
				s.Fields = append(s.Fields, PatchField{Name: p.key, Line: p.line})
			}
		}
		if !hasKey {
			return StructureData{}, bad(t.line, "[[structure]] has no key")
		}
		if seen[s.Key] {
			return StructureData{}, bad(t.line, "structure %q stands twice in this file", s.Key)
		}
		seen[s.Key] = true
		out.Structures = append(out.Structures, s)
	}
	return out, nil
}

func (s Structure) fieldLine(name string) int {
	if i := slices.IndexFunc(s.Fields, func(f PatchField) bool { return f.Name == name }); i >= 0 {
		return s.Fields[i].Line
	}
	return s.Line
}

// Errorf is a refusal of the row's field, naming the mod and its file.
func (s Structure) Errorf(field, format string, args ...any) error {
	return Source{Mod: s.Mod, File: s.File, Line: s.fieldLine(field)}.Errorf(format, args...)
}

// apply writes the fields s sets into r.
func (s Structure) apply(r *Structure) {
	r.Mod, r.File, r.Line, r.Dir, r.Key = s.Mod, s.File, s.Line, s.Dir, s.Key
	for _, f := range s.Fields {
		switch f.Name {
		case "name":
			r.Name = s.Name
		case "origin":
			r.Origin = s.Origin
		case "picture":
			r.Picture, r.PictureBytes = s.Picture, s.PictureBytes
		case "destroyed":
			r.Destroyed, r.DestroyedBytes = s.Destroyed, s.DestroyedBytes
		case "info_picture":
			r.InfoPicture, r.InfoPicBytes = s.InfoPicture, s.InfoPicBytes
		case "width":
			r.Width = s.Width
		case "height":
			r.Height = s.Height
		case "full_height":
			r.FullHeight = s.FullHeight
		case "health":
			r.Health = s.Health
		case "hover":
			r.NoHover = s.NoHover
		}
	}
}

// StructureIDs is the runtime class id offset of each structure key of d:
// the key's place among the distinct keys in the order the mods and their
// rows state them, off rows included, so switching a row off leaves every
// other class its id and a map that places one keeps its meaning.
func StructureIDs(d StructureData) map[string]int {
	ids := map[string]int{}
	for _, s := range d.Structures {
		if _, ok := ids[s.Key]; !ok {
			ids[s.Key] = len(ids)
		}
	}
	return ids
}

// MergeStructures is the structure rows of the set after the layer step.
// Layer 0 holds none. The result is in the order of StructureIDs; a row the
// layers leave without a name, a picture or a footprint is refused at its
// line.
func MergeStructures(d StructureData) ([]Structure, []Override, error) {
	patches := make([]Patch[string, Structure], 0, len(d.Structures))
	for _, s := range d.Structures {
		patches = append(patches, Patch[string, Structure]{Source: Source{Mod: s.Mod, File: s.File, Line: s.Line},
			Key: s.Key, Fields: s.Fields, Off: s.Off, Apply: s.apply})
	}
	l, err := Merge("structure", nil, func(s Structure) string { return s.Key }, patches, d.Order, nil)
	if err != nil {
		return nil, nil, err
	}
	for i := range l.Records {
		s := &l.Records[i]
		if s.Name == "" {
			return nil, nil, s.Errorf("name", "structure %q has no name", s.Key)
		}
		if len(s.PictureBytes) == 0 {
			return nil, nil, s.Errorf("picture", "structure %q has no picture", s.Key)
		}
		if s.Width == 0 || s.Height == 0 {
			return nil, nil, s.Errorf("width", "structure %q has no width and height", s.Key)
		}
		if s.FullHeight == 0 {
			s.FullHeight = s.Height
		}
		if s.FullHeight < s.Height {
			return nil, nil, s.Errorf("full_height", "structure %q: full_height %d is less than height %d", s.Key, s.FullHeight, s.Height)
		}
		if s.Width*s.Height > MaxStructureCells {
			return nil, nil, s.Errorf("width", "structure %q: a footprint of %d cells is over %d", s.Key, s.Width*s.Height, MaxStructureCells)
		}
	}
	ids := StructureIDs(d)
	slices.SortFunc(l.Records, func(a, b Structure) int { return ids[a.Key] - ids[b.Key] })
	return l.Records, l.Overrides, nil
}

// NewStructure is a row of the key that sets a name, a picture and a
// footprint.
func NewStructure(key, name, picture string, width, height int) Structure {
	s := Structure{Key: key, Name: name, Picture: picture, Width: width, Height: height}
	for _, f := range []string{"name", "picture", "width", "height"} {
		s.SetField(f)
	}
	return s
}

// SetField marks name as a key the row sets, so the writer writes it.
func (s *Structure) SetField(name string) {
	if !slices.ContainsFunc(s.Fields, func(f PatchField) bool { return f.Name == name }) {
		s.Fields = append(slices.Clone(s.Fields), PatchField{Name: name, Line: s.Line})
	}
}

// writeStructures is the structures kind's writer: source made to hold
// d.Structures.Structures, each [[structure]] table kept where it stands
// with its lines but for the keys it changes.
func writeStructures(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Structures.Structures, rowFile[[]Structure]{
		parse: func(b []byte) ([]Structure, error) {
			s, err := ParseStructures("", rel, b)
			return s.Structures, err
		},
		rows:     structureSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

func structureSourceRows(list []Structure) ([]sourceRow, error) {
	rows := make([]sourceRow, len(list))
	for i, s := range list {
		sets := func(name string) bool {
			return slices.ContainsFunc(s.Fields, func(f PatchField) bool { return f.Name == name })
		}
		q, err := writeString(s.Key)
		if err != nil {
			return nil, refuseIn("editor.mod.wrap.structure", fmt.Errorf("structure %q: key: %w", s.Key, err), err, s.Key, "key")
		}
		pairs := []missionPair{{"key", q}}
		for _, f := range []struct{ key, value string }{{"name", s.Name}, {"origin", s.Origin}, {"picture", s.Picture}, {"destroyed", s.Destroyed}, {"info_picture", s.InfoPicture}} {
			if !sets(f.key) || f.value == "" {
				continue
			}
			q, err := writeString(f.value)
			if err != nil {
				return nil, refuseIn("editor.mod.wrap.structure", fmt.Errorf("structure %q: %s: %w", s.Key, f.key, err), err, s.Key, f.key)
			}
			pairs = append(pairs, missionPair{f.key, q})
		}
		for _, f := range []struct {
			key   string
			value int
		}{{"width", s.Width}, {"height", s.Height}, {"full_height", s.FullHeight}, {"health", s.Health}} {
			if sets(f.key) {
				pairs = append(pairs, missionPair{f.key, strconv.Itoa(f.value)})
			}
		}
		if sets("hover") {
			pairs = append(pairs, missionPair{"hover", strconv.FormatBool(!s.NoHover)})
		}
		if sets(OffField) {
			pairs = append(pairs, missionPair{OffField, strconv.FormatBool(s.Off)})
		}
		rows[i] = sourceRow{table: "structure", identity: s.Key, pairs: pairs}
	}
	return rows, nil
}

// ReadStructures parses a structures file of the mod at dir and reads each
// picture a row names, refusing a missing one at its line. A picture
// pending holds is taken from there and not from the mod, for a file not
// written yet.
func ReadStructures(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (StructureData, error) {
	d, err := ParseStructures(id, rel, src)
	if err != nil {
		return StructureData{}, err
	}
	for i := range d.Structures {
		s := &d.Structures[i]
		s.Dir = dir
		for _, f := range []struct {
			field string
			rel   string
			dst   *[]byte
		}{{"picture", s.Picture, &s.PictureBytes}, {"destroyed", s.Destroyed, &s.DestroyedBytes}, {"info_picture", s.InfoPicture, &s.InfoPicBytes}} {
			if f.rel == "" {
				continue
			}
			if pending != nil {
				if b, ok := pending(f.rel); ok {
					*f.dst = b
					continue
				}
			}
			b, _, err := StructurePicture.ReadIn(dir, f.rel)
			if err != nil {
				return StructureData{}, WithWords(&ItemFileError{File: rel, Line: s.fieldLine(f.field), Msg: fmt.Sprintf("%s %q: %v", f.field, f.rel, err)}, err)
			}
			*f.dst = b
		}
	}
	return d, nil
}

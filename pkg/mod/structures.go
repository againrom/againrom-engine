package mod

import "strconv"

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

// Structure is one structure class a mod declares: a building or other
// still object placed on a map as a type-4 record. The engine gives it a
// class id above the install's (StructureIDs).
type Structure struct {
	RowHead

	Key string
	// Name is the text key of the display name; Word is that key's text in the
	// game's language, empty when it has none.
	Name string
	Word string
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
	// Origin marks a row the editor wrote for a class of the other game: the
	// text "second-game:" and that class's id. A row written by hand has none.
	Origin string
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

// structureKind is the structures kind: [[structure]] rows named by key.
var structureKind = rowKind[string, Structure]{
	table: "structure",
	id:    func(s Structure) string { return s.Key },
	head:  func(s *Structure) *RowHead { return &s.RowHead },
	rows:  func(d *Data) *[]Structure { return &d.Structures.Structures },
	fields: []kindField[Structure]{
		keyField(func(s *Structure) *string { return &s.Key }),
		structureNameField(),
		textField("origin", func(s *Structure) *string { return &s.Origin }),
		fileField("picture", StructurePicture, func(s *Structure) (*string, *[]byte) { return &s.Picture, &s.PictureBytes }),
		fileField("destroyed", StructurePicture, func(s *Structure) (*string, *[]byte) { return &s.Destroyed, &s.DestroyedBytes }),
		fileField("info_picture", StructurePicture, func(s *Structure) (*string, *[]byte) { return &s.InfoPicture, &s.InfoPicBytes }),
		wholeField("width", 1, MaxStructureSide, func(s *Structure) *int { return &s.Width }),
		wholeField("height", 1, MaxStructureSide, func(s *Structure) *int { return &s.Height }),
		wholeField("full_height", 1, MaxStructureSide, func(s *Structure) *int { return &s.FullHeight }),
		wholeField("health", 0, MaxStructureHealth, func(s *Structure) *int { return &s.Health }),
		{name: "hover",
			read:  func(v rowValue, s *Structure) error { on, err := v.flag(); s.NoHover = !on; return err },
			write: func(s Structure) (string, error) { return strconv.FormatBool(!s.NoHover), nil },
			lay:   func(s *Structure, from Structure) { s.NoHover = from.NoHover }},
		flagField(OffField, func(s *Structure) *bool { return &s.Off }),
	},
	record: func(s *Structure) error {
		if s.FullHeight == 0 {
			s.FullHeight = s.Height
		}
		switch {
		case s.Name == "":
			return s.Errorf("name", "structure %q has no name", s.Key)
		case len(s.PictureBytes) == 0:
			return s.Errorf("picture", "structure %q has no picture", s.Key)
		case s.Width == 0 || s.Height == 0:
			return s.Errorf("width", "structure %q has no width and height", s.Key)
		case s.FullHeight < s.Height:
			return s.Errorf("full_height", "structure %q: full_height %d is less than height %d", s.Key, s.FullHeight, s.Height)
		case s.Width*s.Height > MaxStructureCells:
			return s.Errorf("width", "structure %q: a footprint of %d cells is over %d", s.Key, s.Width*s.Height, MaxStructureCells)
		}
		return nil
	},
}

// ParseStructures reads data/structures.toml of the mod id.
func ParseStructures(id, file string, data []byte) (StructureData, error) {
	list, err := structureKind.parse(id, file, data)
	return StructureData{Structures: list}, err
}

// StructureIDs is the runtime class id offset of each structure key of d.
func StructureIDs(d StructureData) map[string]int { return structureKind.ordinals(d.Structures) }

// MergeStructures is the structure rows of the set after the layer step, in
// the order of StructureIDs; a row the layers leave without a name, a picture
// or a footprint is refused at its line.
func MergeStructures(d StructureData) ([]Structure, []Override, error) {
	return structureKind.merge(d.Structures, d.Order)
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

// structureNameField is the name key; a later layer that states it takes its
// word too.
func structureNameField() kindField[Structure] {
	f := textField("name", func(s *Structure) *string { return &s.Name })
	f.lay = func(s *Structure, from Structure) { s.Name, s.Word = from.Name, from.Word }
	return f
}

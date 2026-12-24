package mod

// MaxObjectSide is the bound of an object picture's width and height in
// pixels.
const MaxObjectSide = 256

// Object is one object class a mod declares: a tree or a decoration a map
// places by its placement byte. The engine gives it the next free placement
// byte above the install's classes (ObjectIDs).
type Object struct {
	RowHead

	Key  string
	Name string
	// Origin marks a row the editor wrote for a class of the other game, as a
	// structure's does.
	Origin string
	// Picture is the class's PNG, Width x Height pixels within the mod;
	// PictureBytes is its content when the mod loaded.
	Picture      string
	PictureBytes []byte
	// Tree lists the class in the editor's Trees palette; otherwise it lists
	// in Decor.
	Tree bool
}

// ObjectData is the object rows the mods declare, in load order.
type ObjectData struct {
	Objects []Object
	Order   Precedence
}

// Empty reports whether no mod declares an object.
func (d ObjectData) Empty() bool { return len(d.Objects) == 0 }

// objectKind is the objects kind: [[object]] rows named by key.
var objectKind = rowKind[string, Object]{
	table: "object",
	id:    func(o Object) string { return o.Key },
	head:  func(o *Object) *RowHead { return &o.RowHead },
	rows:  func(d *Data) *[]Object { return &d.Objects.Objects },
	fields: []kindField[Object]{
		keyField(func(o *Object) *string { return &o.Key }),
		textField("name", func(o *Object) *string { return &o.Name }),
		textField("origin", func(o *Object) *string { return &o.Origin }),
		fileField("picture", ObjectPicture, func(o *Object) (*string, *[]byte) { return &o.Picture, &o.PictureBytes }),
		flagField("tree", func(o *Object) *bool { return &o.Tree }),
		flagField(OffField, func(o *Object) *bool { return &o.Off }),
	},
	record: func(o *Object) error {
		if o.Name == "" {
			return o.Errorf("name", "object %q has no name", o.Key)
		}
		if len(o.PictureBytes) == 0 {
			return o.Errorf("picture", "object %q has no picture", o.Key)
		}
		return nil
	},
}

// ParseObjects reads data/objects.toml of the mod id.
func ParseObjects(id, file string, data []byte) (ObjectData, error) {
	list, err := objectKind.parse(id, file, data)
	return ObjectData{Objects: list}, err
}

// ObjectIDs is the ordinal of each object key of d.
func ObjectIDs(d ObjectData) map[string]int { return objectKind.ordinals(d.Objects) }

// MergeObjects is the object rows of the set after the layer step, in the
// order of ObjectIDs; a row the layers leave without a name or a picture is
// refused at its line.
func MergeObjects(d ObjectData) ([]Object, []Override, error) {
	return objectKind.merge(d.Objects, d.Order)
}

// NewObject is a row of the key that sets a name, a picture and a tree flag.
func NewObject(key, name, picture string, tree bool) Object {
	o := Object{Key: key, Name: name, Picture: picture, Tree: tree}
	for _, f := range []string{"name", "picture", "tree"} {
		o.SetField(f)
	}
	return o
}

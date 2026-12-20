package data

import "fmt"

// UnitClassKeys are the key names of a units.reg class section, in the
// registry's inventory order: the names a mod's creature row states its class
// by.
func UnitClassKeys() []string {
	out := make([]string, len(unitKeys))
	for i, k := range unitKeys {
		out[i] = k.name
	}
	return out
}

// UnitClassKeyKind is "int", "str" or "array" for a key of UnitClassKeys, ""
// for any other name.
func UnitClassKeyKind(name string) string {
	for _, k := range unitKeys {
		if k.name == name {
			return k.kind.String()
		}
	}
	return ""
}

// KeyValue is the value of key name: an int32, a string or a []int32.
func (c *UnitClass) KeyValue(name string) (any, bool) {
	for _, k := range unitKeys {
		if k.name != name {
			continue
		}
		switch p := k.ptr(c).(type) {
		case *int32:
			return *p, true
		case *string:
			return *p, true
		case *[]int32:
			return append([]int32(nil), (*p)...), true
		}
	}
	return nil, false
}

// SetKeyValue sets key name to v, which is of the key's kind.
func (c *UnitClass) SetKeyValue(name string, v any) error {
	for _, k := range unitKeys {
		if k.name != name {
			continue
		}
		ok := false
		switch p := k.ptr(c).(type) {
		case *int32:
			var n int32
			n, ok = v.(int32)
			*p = n
		case *string:
			var s string
			s, ok = v.(string)
			*p = s
		case *[]int32:
			var a []int32
			a, ok = v.([]int32)
			*p = append([]int32(nil), a...)
		}
		if !ok {
			return fmt.Errorf("%s takes %s values", name, k.kind)
		}
		return nil
	}
	return fmt.Errorf("units.reg has no key %s", name)
}

// NewUnitClassesAt is a class set of classes, each drawn from the sheet at
// the base path beside it (a path inside the graphics container without the
// extension, as SpritePath and PalettePath extend it).
func NewUnitClassesAt(classes []UnitClass, bases []string) (*UnitClasses, error) {
	if len(classes) != len(bases) {
		return nil, fmt.Errorf("%d classes and %d sheet paths", len(classes), len(bases))
	}
	set := classSet[UnitClass]{index: map[int32]*UnitClass{}}
	for i := range classes {
		c := classes[i]
		c.base = bases[i]
		if _, dup := set.index[c.ID]; dup {
			return nil, fmt.Errorf("two classes take the ID %d", c.ID)
		}
		set.list = append(set.list, &c)
		set.index[c.ID] = &c
	}
	return &UnitClasses{set}, nil
}

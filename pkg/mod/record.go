package mod

import (
	"fmt"
	"strconv"
)

// SetRecord is the stored form of a Set: what a save keeps of the mod set it
// was written under. Values are held as their canonical text with the kind that
// reads them back.
type SetRecord struct {
	Base string        `json:"base"`
	Mods []EntryRecord `json:"mods"`
}

// EntryRecord is the stored form of one mod of a set.
type EntryRecord struct {
	ID       string          `json:"id"`
	Version  string          `json:"version"`
	Digest   string          `json:"digest"`
	Settings []SettingRecord `json:"settings,omitempty"`
	// Rest is SetEntry.Rest of a mod that adds a material, empty for another.
	Rest string `json:"rest,omitempty"`
}

// SettingRecord is the stored form of one setting value.
type SettingRecord struct {
	Key   string `json:"key"`
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Record returns the stored form of the value.
func (v SettingValue) Record() SettingRecord {
	return SettingRecord{Key: v.Key, Kind: v.Value.Kind.String(), Value: v.Value.String()}
}

// Record returns the stored form of the set.
func (s Set) Record() SetRecord {
	r := SetRecord{Base: s.Base, Mods: []EntryRecord{}}
	for _, m := range s.Mods {
		e := EntryRecord{ID: m.ID, Version: m.Version, Digest: m.Digest}
		if m.Materials {
			e.Rest = m.Rest
		}
		for _, v := range m.Settings {
			e.Settings = append(e.Settings, v.Record())
		}
		r.Mods = append(r.Mods, e)
	}
	return r
}

// Set reads the stored form back. It refuses a kind or value it cannot read.
func (r SetRecord) Set() (Set, error) {
	s := Set{Base: r.Base}
	for _, m := range r.Mods {
		e := SetEntry{ID: m.ID, Version: m.Version, Digest: m.Digest, Rest: m.Rest, Materials: m.Rest != ""}
		for _, v := range m.Settings {
			val, err := v.Parse()
			if err != nil {
				return Set{}, refuseIn("editor.mod.wrap.modsetting", fmt.Errorf("mod %q setting %s: %v", m.ID, v.Key, err), err, m.ID, v.Key)
			}
			e.Settings = append(e.Settings, SettingValue{Key: v.Key, Value: val})
		}
		s.Mods = append(s.Mods, e)
	}
	return s, nil
}

// Parse reads the stored value back. It refuses a kind or value it cannot read.
func (v SettingRecord) Parse() (Value, error) {
	switch v.Kind {
	case "int":
		n, err := strconv.ParseInt(v.Value, 10, 64)
		if err != nil {
			return Value{}, Refuse("editor.mod.why.value.notint", fmt.Errorf("%q is not an integer", v.Value), v.Value)
		}
		return Value{Kind: KindInt, Int: n}, nil
	case "bool":
		b, err := strconv.ParseBool(v.Value)
		if err != nil {
			return Value{}, Refuse("editor.mod.why.value.notbool", fmt.Errorf("%q is not a boolean", v.Value), v.Value)
		}
		return Value{Kind: KindBool, Bool: b}, nil
	case "choice":
		return Value{Kind: KindChoice, Str: v.Value}, nil
	}
	return Value{}, Refuse("editor.mod.why.value.badkind", fmt.Errorf("unknown kind %q", v.Kind), v.Kind)
}

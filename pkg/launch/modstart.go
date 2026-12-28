package launch

import (
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/mod"
)

// ModStart is what a game starts with besides its install: the mods, the
// folder that holds them and the player's values of their settings. The
// starter, the map editor, its test play and the check before one take it from
// this file, and Row is the one place that turns it into arguments.
type ModStart struct {
	IDs []string
	// Folder is the mods folder. Copy, when not blank, is the folder of one of
	// the mods, read in place of the one Folder holds.
	Folder, Copy string
	Settings     []mod.SettingFlag
}

// Row is the values of the row st of Table when m decides that row.
func (m ModStart) Row(st Setting) (values []string, mine bool) {
	switch st.Key {
	case Mods.Key:
		return []string{strings.Join(m.IDs, ",")}, true
	case ModsDir.Key:
		return []string{m.Folder}, true
	case ModFolder.Key:
		return []string{m.Copy}, true
	case ModSetting.Key:
		for _, f := range m.Settings {
			values = append(values, f.String())
		}
		return values, true
	}
	return nil, false
}

// From is m with one of its mods read from the folder dir. A mod that starts
// alone needs no other folder than the one dir lies in.
func (m ModStart) From(dir string) ModStart {
	if len(m.IDs) == 1 {
		m.Folder, m.Copy = filepath.Dir(dir), ""
	} else {
		m.Copy = dir
	}
	return m
}

// ProjectStart is the start of project with the mods it requires and nothing
// else, read from the mods folder dir, and the mods it loads. player is what
// the starter holds for the game; known is false when it cannot be asked, and
// then no mod counts as off. A required mod that is missing, off or of another
// version, and a value its setting refuses, are errors that name the mod.
func ProjectStart(project mod.Entry, base, dir string, player GameMods, known bool) (ModStart, []mod.Entry, error) {
	if dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	var on func(id string) bool
	if known {
		on = func(id string) bool { return slices.Contains(player.Active(), id) }
	}
	entries, err := mod.WithRequired(project, dir, on)
	if err == nil {
		err = mod.Order(entries, base).Err()
	}
	if err != nil {
		return ModStart{}, nil, err
	}
	m := ModStart{Folder: dir}
	for _, e := range entries {
		m.IDs = append(m.IDs, e.Manifest.ID)
	}
	m.Settings, err = EntrySettings(entries, player.Settings)
	return m, entries, err
}

// Entries is the mods the player runs the game with, read from the mods folder
// dir, with project in place of the one of its id.
func (m GameMods) Entries(dir string, project mod.Entry) ([]mod.Entry, error) {
	var entries []mod.Entry
	for _, id := range m.Active() {
		if id == project.Manifest.ID {
			entries = append(entries, project)
			continue
		}
		e, err := mod.Resolve(dir, []string{id})
		if err != nil {
			return nil, err
		}
		entries = append(entries, e...)
	}
	return entries, nil
}

// SettingFlags is the player's values of the settings the mods ids declare, in
// that order. A stored value the mod no longer takes at a start is left out; a
// value its declaration refuses is an error naming the mod and the setting.
func SettingFlags(ids []string, declared func(id string) ([]mod.Setting, error), stored func(id, key string) (string, bool)) ([]mod.SettingFlag, error) {
	var out []mod.SettingFlag
	for _, id := range ids {
		decl, err := declared(id)
		if err != nil {
			return nil, err
		}
		flags, err := mod.SettingFlags(id, decl, func(key string) (string, bool) { return stored(id, key) })
		if err != nil {
			return nil, err
		}
		out = append(out, flags...)
	}
	return out, nil
}

// EntrySettings is SettingFlags of entries with the values the starter's
// settings file holds. An entry that cannot be read has none.
func EntrySettings(entries []mod.Entry, values []ModSettingValue) ([]mod.SettingFlag, error) {
	if len(values) == 0 {
		return nil, nil
	}
	var ids []string
	byID := map[string]mod.Entry{}
	for _, e := range entries {
		if e.Err == nil {
			ids, byID[e.Manifest.ID] = append(ids, e.Manifest.ID), e
		}
	}
	return SettingFlags(ids,
		func(id string) ([]mod.Setting, error) { return mod.LoadSettings(byID[id].Dir, byID[id].Manifest.API) },
		func(id, key string) (string, bool) {
			i := slices.IndexFunc(values, func(v ModSettingValue) bool { return v.Mod == id && v.Key == key })
			if i < 0 {
				return "", false
			}
			return values[i].Value, true
		})
}

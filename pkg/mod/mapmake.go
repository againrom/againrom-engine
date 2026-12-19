package mod

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/namefold"
)

// The refusals of MakeMission.
var (
	ErrMapNamed    = errors.New("map is already named by a mission")
	ErrNotByName   = errors.New("map does not replace a mission by its file name")
	ErrNotCampaign = errors.New("number is not a mission of the install")
	ErrReplaced    = errors.New("number already replaces a mission")
)

// ReplaceTarget is the mission a made row replaces: the zero value makes a guest
// mission, Number names a mission number, and ByName takes the number from the
// map's own file name.
type ReplaceTarget struct {
	Number int
	ByName bool
}

// MakeMission is the one builder of a mission row of map e in mod id: a guest
// mission for the zero target, else a replacement of the target mission. A
// guest or numbered row makes an unused map a mission; a by-name row is the
// replacing row of a map that replaces its mission by file name. lang reads a
// language map. held is the install's answer for a number; nil refuses any
// replacement.
func MakeMission(id string, d MissionData, e MapEntry, guest Mission, replace ReplaceTarget, lang string, held func(n int) error) (Mission, error) {
	if replace.ByName {
		if e.Role() != MapByName {
			return Mission{}, ErrNotByName
		}
		replace.Number = e.Number
	} else if e.Role() != MapUnused {
		return Mission{}, ErrMapNamed
	}
	if replace.Number == 0 && !replace.ByName {
		return missionRow(guest, id, d, e, lang), nil
	}
	if held == nil || held(replace.Number) != nil {
		return Mission{}, fmt.Errorf("%w: %d", ErrNotCampaign, replace.Number)
	}
	if _, ok := d.Replacing(replace.Number); ok && !replace.ByName {
		return Mission{}, fmt.Errorf("%w: %d", ErrReplaced, replace.Number)
	}
	return missionRow(Mission{Kind: MissionReplace, Number: replace.Number}, id, d, e, lang), nil
}

// missionRow is the one builder of a row of map e.
func missionRow(row Mission, id string, d MissionData, e MapEntry, lang string) Mission {
	row.Mod, row.File, row.Key, row.language = id, MissionsFile, mapKey(d, e.Stem), lang
	row.placeMap(e.Path)
	return row
}

// MakeCampaign is the row that places map e in mod id as campaign mission n,
// played by the whole waiting party; lang reads a language map.
func MakeCampaign(id string, d MissionData, e MapEntry, n int, lang string) Mission {
	return missionRow(Mission{Kind: MissionCampaign, Number: n, MainParty: true}, id, d, e, lang)
}

// ReplaceNumbers are the candidates, lowest first, that the install holds and
// no mission of d replaces.
func (d MissionData) ReplaceNumbers(candidates []int, held func(n int) error) []int {
	var out []int
	for _, n := range candidates {
		if _, taken := d.Replacing(n); !taken && held != nil && held(n) == nil && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// mapKey is the stem as a mission row key, with _2, _3 and so on where d holds it.
func mapKey(d MissionData, stem string) string {
	return RecordKey(stem, func(key string) bool {
		return slices.ContainsFunc(d.Missions, func(m Mission) bool { return m.Key == key })
	})
}

// RecordKey is the one rule of a key the editor makes for a record of a mod:
// the stem in lower-case letters, digits and underscores, led by a letter and
// at most 28 bytes, with _2, _3 and so on while taken holds the key.
func RecordKey(stem string, taken func(string) bool) string {
	var b strings.Builder
	for _, r := range namefold.ModTree(stem) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	stem = b.String()
	if stem == "" || stem[0] < 'a' || stem[0] > 'z' {
		stem = "m" + stem
	}
	stem = stem[:min(len(stem), 28)]
	key := stem
	for suffix := 2; taken(key); suffix++ {
		key = stem + "_" + strconv.Itoa(suffix)
	}
	return key
}

// FolderMap is one map of a folder being added to a mod, with the folder files
// that belong to it.
type FolderMap struct {
	Name, Stem, Ext string
	Files           []string
}

// FolderMaps are the maps among a folder's top-level names, in name order. A
// stem's pages and labels go with its first map only.
func FolderMaps(names []string) []FolderMap {
	sorted := slices.Clone(names)
	slices.Sort(sorted)
	var out []FolderMap
	seen := map[string]bool{}
	for _, name := range sorted {
		if strings.Contains(name, "/") || !isMapFile(name) {
			continue
		}
		ext := path.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		f := FolderMap{Name: name, Stem: stem, Ext: ext, Files: []string{name}}
		if !seen[namefold.ModTree(stem)] {
			seen[namefold.ModTree(stem)] = true
			for _, other := range sorted {
				if belongsTo(other, stem) && other != name {
					f.Files = append(f.Files, other)
				}
			}
		}
		out = append(out, f)
	}
	return out
}

// belongsTo reports a folder file that holds the pages or labels of stem's map.
func belongsTo(name, stem string) bool {
	return MissionPlace{Map: stem + MapExt}.Companion(name)
}

// PlaceFolderMaps is where each folder file goes in the mod, by the one
// placement rule (MissionPlace.Free); a repeated stem takes the next suffix.
func PlaceFolderMaps(files []string, folder []FolderMap) map[string]string {
	held := slices.Clone(files)
	out := map[string]string{}
	for _, f := range folder {
		place := PlaceMission(MissionStem(f.Stem), f.Ext == ExtendedMapExt).Free(held)
		held = append(held, place.Map)
		stem := strings.TrimSuffix(place.Map, path.Ext(place.Map))
		for _, name := range f.Files {
			out[name] = stem + name[len(f.Stem):]
		}
	}
	return out
}

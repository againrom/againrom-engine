package game

import (
	"maps"
	"reflect"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/ui"
)

// modMapChecks are the answers the mission checks gave each mission row of
// the mod open in the editor. The mod's run holds one; a check reads a row's
// map again only when the row, its files or what it is checked against
// changed. A nil *modMapChecks keeps nothing: the game checks every row.
type modMapChecks struct {
	against    modMapContext
	set        mod.Set
	structures *terrain.StructureSet // what the map rules read, nil: not loaded
	rows       map[int]*modMapAnswer // by mission number
	files      map[int]modRowFiles   // by mission number
}

// modRowFiles is what reading a row's files gave at their stamp.
type modRowFiles struct {
	row   mod.Mission // as declared
	stamp string
	read  mod.Mission
}

// readFiles is m.ReadFiles, read again only when the files' stamp changed.
func (k *modMapChecks) readFiles(m *mod.Mission, dir string, stamps *mod.MissionStamps) error {
	stamp := ""
	if k != nil {
		stamp = stamps.Of(*m)
	}
	if stamp == "" {
		return m.ReadFiles(dir)
	}
	row := unlined(*m)
	row.MapBytes, row.TextFiles, row.OtherLanguageTexts, row.DialogueFiles = nil, nil, nil, nil
	f, held := k.files[m.Number]
	if !held || f.stamp != stamp || !reflect.DeepEqual(f.row, row) {
		f = modRowFiles{row: row, stamp: stamp, read: *m}
		if err := f.read.ReadFiles(dir); err != nil {
			*m = f.read
			return err
		}
		if k.files == nil {
			k.files = map[int]modRowFiles{}
		}
		k.files[m.Number] = f
	}
	m.MapBytes, m.TextFiles = f.read.MapBytes, maps.Clone(f.read.TextFiles)
	m.OtherLanguageTexts, m.DialogueFiles = maps.Clone(f.read.OtherLanguageTexts), maps.Clone(f.read.DialogueFiles)
	return nil
}

// unlined is m without the lines it stands on, which no check reads.
func unlined(m mod.Mission) mod.Mission {
	m.Line, m.PartyLine, m.OffLine, m.AutoLine = 0, 0, 0, 0
	m.AfterLine, m.ReportPlaceLine, m.RoadLine = 0, 0, 0
	return m
}

// modMapContext is what rows are checked against beside the mod's run.
type modMapContext struct {
	base      *mapload.Table
	source    *Archives
	language  string
	files     []mod.InstallFile
	towns     mod.TownData
	dolls     []mod.Doll
	documents mod.DocumentData
}

// modMapAnswer is what one row answered: opened, its map decoded; checked,
// the rule table's findings.
type modMapAnswer struct {
	row      mod.Mission
	opened   bool
	checked  bool
	findings []ui.InspectionFinding
}

// within is k for rows checked against c, empty when c is another.
func (k *modMapChecks) within(c modMapContext) *modMapChecks {
	if k == nil {
		return nil
	}
	was := k.against
	if was.base != c.base || was.source != c.source || was.language != c.language ||
		!equalFiles(was.files, c.files) || !reflect.DeepEqual(was.towns, c.towns) || !reflect.DeepEqual(was.dolls, c.dolls) ||
		!reflect.DeepEqual(was.documents, c.documents) {
		*k = modMapChecks{against: c, files: k.files}
	}
	return k
}

func equalFiles(a, b []mod.InstallFile) bool {
	return slices.EqualFunc(a, b, func(x, y mod.InstallFile) bool {
		x.Read, y.Read = nil, nil // a function equals none
		return reflect.DeepEqual(x, y)
	})
}

// settle drops the answers given under another mod set.
func (k *modMapChecks) settle(s mod.Set) {
	if k != nil && !reflect.DeepEqual(k.set, s) {
		k.set, k.rows = s, nil
	}
}

// structureSet is the structure art of src, loaded once per context.
func (k *modMapChecks) structureSet(src terrain.EntrySource) (*terrain.StructureSet, error) {
	if k != nil && k.structures != nil {
		return k.structures, nil
	}
	set, err := LoadStructures(src)
	if k != nil && err == nil {
		k.structures = set
	}
	return set, err
}

// answer is the answer kept for m, or a new one holding nothing.
func (k *modMapChecks) answer(m mod.Mission) *modMapAnswer {
	m = unlined(m)
	if k == nil {
		return &modMapAnswer{row: m}
	}
	a := k.rows[m.Number]
	if a == nil || !reflect.DeepEqual(a.row, m) {
		a = &modMapAnswer{row: m}
		if k.rows == nil {
			k.rows = map[int]*modMapAnswer{}
		}
		k.rows[m.Number] = a
	}
	return a
}

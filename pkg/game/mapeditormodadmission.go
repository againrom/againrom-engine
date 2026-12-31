package game

import (
	"slices"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
)

// checkMissionProjection refuses the rows expected that the missions actual,
// read from the mod's files, do not hold one for one. A file-form mission
// is no row.
func checkMissionProjection(word func(string) string, expected []mod.Mission, actual mod.MissionData, owner ...string) error {
	if len(owner) > 0 {
		actual.Missions = slices.DeleteFunc(slices.Clone(actual.Missions), func(m mod.Mission) bool { return m.Mod != owner[0] })
	}
	want, _, err := mod.MergeMissions(mod.MissionData{}.WithMissions(expected))
	if err != nil {
		return err
	}
	got, _, err := mod.MergeMissions(actual)
	if err != nil {
		return err
	}
	if len(want.Missions) != len(got.Missions) {
		return wordErr("editor.mod.err.entryall")
	}
	for _, m := range want.Missions {
		if !slices.ContainsFunc(got.Missions, func(v mod.Mission) bool { return v.Key == m.Key && v.Number == m.Number && v.Kind == m.Kind }) {
			return wordErr("editor.mod.err.entryone", m.Key, m.Number)
		}
	}
	return nil
}

// admitMissionPackage refuses a staged package the game would refuse: through
// the admitted fork when an install table is open, else by the mission set
// and map checks alone.
func (x *MapInspector) admitMissionPackage(result modrt.Result) error {
	return x.admitPackage(result, nil)
}

// admitPackage is admitMissionPackage over the answers kept from an earlier
// copy of the same package; nil keeps none.
func (x *MapInspector) admitPackage(result modrt.Result, kept *modMapChecks) error {
	if x.contextBase().table == nil {
		if err := x.checkMissionSet(result.Missions.Missions, draftView{}); err != nil {
			return err
		}
		for _, m := range result.Missions.Missions {
			address, _ := MissionMap(m.Number)
			if rows := x.CheckModMap(m, address); hasError(rows) {
				return wordErr("editor.mod.err.mission", m.Key, rows[0].Line())
			}
		}
		return nil
	}
	result.Files.Whole = true
	if kept == nil {
		kept = &modMapChecks{}
	}
	f, _, err := x.admittedFork(result, kept)
	if err != nil || f == nil {
		return err
	}
	// A LOAD only warns of an error the game plays through; no package takes it.
	for _, m := range result.Missions.Missions {
		checked := f.Archives.mapChecks.rows[m.Number]
		if checked == nil {
			continue
		}
		for _, finding := range checked.findings {
			if finding.Error {
				return wordErr("editor.mod.err.mission", m.Key, finding.Line())
			}
		}
	}
	return nil
}

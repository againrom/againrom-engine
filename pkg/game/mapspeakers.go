package game

import (
	"againrom/pkg/data"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
)

// THE MAP'S OWN SPEAKERS. A speaker made of a unit with no picture of its own
// is a row of the map's speakers record, not a mod's record: it needs no mod.
// The rows are the catalog's map layer, laid over the catalog for the one map
// that carries them, so a dialogue on that map shows the unit as it shows a
// mod's record bound to it, and no other map sees them.

// mapSpeakerCatalog is t's catalog with rows, a map's speakers record, laid
// over it as the map layer, each name in the install's byte alphabet. It is
// t's own catalog for no rows, or for a name the install cannot draw: such a
// map shows none of its speakers.
func mapSpeakerCatalog(t *mapload.Table, rows []alm.MapSpeaker, selector int) *data.NPCCatalog {
	if t == nil {
		return nil
	}
	if len(rows) == 0 {
		return t.NPCCatalog
	}
	records := make([]mod.Speaker, len(rows))
	for i, r := range rows {
		records[i] = mod.Speaker{ID: r.Number, Name: r.Name, Unit: int32(r.Unit), Bound: true}
	}
	layer, err := speakerSourceLayer(records, records, selector)
	if err != nil {
		return t.NPCCatalog
	}
	return t.NPCCatalog.WithLayer(layer)
}

// missionSpeakerFaces is the speaker table of a mission on a map whose
// speakers record holds rows: faces, t's own table, when the rows lay no
// speaker over the catalog, else t's table built again over
// mapSpeakerCatalog.
func missionSpeakerFaces(t *mapload.Table, rows []alm.MapSpeaker, selector int, faces map[int32]data.NPCFace) map[int32]data.NPCFace {
	catalog := mapSpeakerCatalog(t, rows, selector)
	if t == nil || catalog == t.NPCCatalog {
		return faces
	}
	layered := *t
	layered.NPCCatalog = catalog
	return speakerFaces(&layered)
}

// mapSpeakerRows are the rows of m's speakers record; none for a map that
// carries none or one the reader refuses.
func mapSpeakerRows(m *alm.Map) []alm.MapSpeaker {
	rows, err := m.Speakers()
	if err != nil {
		return nil
	}
	return rows
}

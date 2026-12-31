package mod

import (
	"slices"
	"strconv"

	"againrom/pkg/town"
)

// missionPointTable is the table of the missions file that moves the
// world-map point of one mission and states nothing else of it.
const missionPointTable = "mission-point"

// MissionPoint is one [[mission-point]] table: the world-map point a mod
// gives mission Number. It is no row of the mission, so the mission keeps its
// map, words, party, payment and links.
type MissionPoint struct {
	Mod      string
	File     string
	Line     int
	Number   int
	MapPoint town.MapPoint
}

// CloneMissionPoints is points sharing no list with them.
func CloneMissionPoints(points []MissionPoint) []MissionPoint {
	out := slices.Clone(points)
	for i := range out {
		p := &out[i].MapPoint
		p.Point, p.Rect = slices.Clone(p.Point), slices.Clone(p.Rect)
	}
	return out
}

// PointOf is the world-map point the mods give mission n and the mod that
// gives it: of a table, else of the mission's row; ok is false when none does.
func (d MissionData) PointOf(n int) (at town.MapPoint, by string, ok bool) {
	for i := len(d.Points) - 1; i >= 0; i-- {
		if p := d.Points[i]; p.Number == n {
			return p.MapPoint, p.Mod, true
		}
	}
	for _, m := range d.Missions {
		if m.Number == n && !m.Off && m.MapPoint != nil {
			return *m.MapPoint, m.Mod, true
		}
	}
	return town.MapPoint{}, "", false
}

// PointMods are the mods of d, not merged yet, that give mission n a point.
func (d MissionData) PointMods(n int) []string {
	var out []string
	for _, m := range d.Missions {
		if m.Number == n && !m.Off && m.MapPoint != nil {
			out = append(out, m.Mod)
		}
	}
	for _, p := range d.Points {
		if p.Number == n && !slices.Contains(out, p.Mod) {
			out = append(out, p.Mod)
		}
	}
	return out
}

// PointsOf are the point tables of mod id.
func (d MissionData) PointsOf(id string) []MissionPoint {
	return slices.DeleteFunc(slices.Clone(d.Points), func(p MissionPoint) bool { return p.Mod != id })
}

// loaded notes mod id as the last loaded of the mods that give points, when
// it gives one.
func (d *MissionData) loaded(id string) {
	d.loads = slices.DeleteFunc(slices.Clone(d.loads), func(m string) bool { return m == id })
	if slices.ContainsFunc(d.Points, func(p MissionPoint) bool { return p.Mod == id }) ||
		slices.ContainsFunc(d.Missions, func(m Mission) bool { return m.Mod == id && m.MapPoint != nil }) {
		d.loads = append(d.loads, id)
	}
}

// parseMissionPoint reads one [[mission-point]] table.
func parseMissionPoint(id, file string, t tomlTable) (MissionPoint, error) {
	out := MissionPoint{Mod: id, File: file, Line: t.line}
	have := map[string]bool{}
	for _, p := range t.pairs {
		have[p.key] = true
		switch p.key {
		case "number":
			if p.val.kind != tomlInt {
				return out, badAt(file, p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
			}
			if p.val.num < 1 || p.val.num > maxMissionNumber {
				return out, badAt(file, p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, 1, maxMissionNumber)
			}
			out.Number = int(p.val.num)
		case "map-point":
			at, err := missionMapPoint(file, p)
			if err != nil {
				return out, err
			}
			out.MapPoint = at
		default:
			return out, badAt(file, p.line, "unknownkey", "unknown key %q in [[%s]]", p.key, missionPointTable)
		}
	}
	for _, key := range []string{"number", "map-point"} {
		if !have[key] {
			return out, badAt(file, t.line, "nofield", "[[%s]] has no %s", missionPointTable, key)
		}
	}
	return out, nil
}

// missionMapPoint is the checked map-point of pair p.
func missionMapPoint(file string, p tomlPair) (town.MapPoint, error) {
	at, err := townMapPoint(file, p)
	if err == nil {
		if cerr := at.Check(); cerr != nil {
			err = badAt(file, p.line, "field", "%s: %v", "map-point", cerr)
		}
	}
	return at, err
}

// mergePoints makes d.Points the points the tables of all win: the last mod
// in load order gives a mission's point, by a table or by the row that stands
// after the merge of the rows. Two mods that give one point are never
// refused, so every mod counts as ordered after those loaded before it.
func (d *MissionData) mergePoints(all []MissionPoint) ([]Override, error) {
	type given struct {
		MissionPoint
		table bool
	}
	var list []given
	for _, m := range d.Missions {
		if !m.Off && m.MapPoint != nil {
			list = append(list, given{MissionPoint: MissionPoint{Mod: m.Mod, File: m.File, Line: m.Line, Number: m.Number, MapPoint: *m.MapPoint}})
		}
	}
	for _, p := range all {
		list = append(list, given{p, true})
	}
	var mods []string
	for _, g := range list {
		if !slices.Contains(d.loads, g.Mod) && !slices.Contains(mods, g.Mod) {
			mods = append(mods, g.Mod)
		}
	}
	mods = append(mods, d.loads...)
	order := Precedence{}
	for i, m := range mods[min(1, len(mods)):] {
		order[m] = []string{mods[i]}
	}
	slices.SortStableFunc(list, func(a, b given) int { return slices.Index(mods, a.Mod) - slices.Index(mods, b.Mod) })
	var patches []Patch[int, given]
	for _, g := range list {
		patches = append(patches, Patch[int, given]{
			Source: Source{Mod: g.Mod, File: g.File, Line: g.Line}, Key: g.Number,
			Fields: []PatchField{{Name: "map-point", Line: g.Line}},
			Apply:  func(r *given) { *r = g },
		})
	}
	l, err := Merge("mission", nil, func(g given) int { return g.Number }, patches, order, nil)
	if err != nil {
		return nil, err
	}
	d.Points = nil
	for _, g := range l.Records {
		if g.table {
			d.Points = append(d.Points, g.MissionPoint)
		}
	}
	return l.Overrides, nil
}

// pointsAlone reports that mod id's missions file holds point tables and no
// mission, which changes no state of the game.
func (d MissionData) pointsAlone(id string) bool {
	return slices.ContainsFunc(d.Points, func(p MissionPoint) bool { return p.Mod == id }) &&
		!slices.ContainsFunc(d.Missions, func(m Mission) bool { return m.Mod == id })
}

// pointSourceRow is p as the row writer sees it.
func pointSourceRow(p MissionPoint) (sourceRow, error) {
	value, ok := writeTownMapPoint(p.MapPoint)
	if !ok {
		return sourceRow{}, badAt(MissionsFile, p.Line, "nofield", "[[%s]] has no %s", missionPointTable, "map-point")
	}
	number := strconv.Itoa(p.Number)
	return sourceRow{table: missionPointTable, identity: "point:" + number, pairs: []missionPair{{"number", number}, {"map-point", value}}}, nil
}

// missionFileRows is a missions file as read, as the row writer sees it: its
// rows and its point tables in the order of the file.
func missionFileRows(d MissionData) ([]sourceRow, error) {
	rows, err := missionSourceRows(d.Missions)
	if err != nil {
		return nil, err
	}
	at := 0
	var out []sourceRow
	for _, p := range d.Points {
		for ; at < len(rows) && d.Missions[at].Line < p.Line; at++ {
			out = append(out, rows[at])
		}
		row, err := pointSourceRow(p)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return append(out, rows[at:]...), nil
}

// missionFilePlan is the tables source holds and those it is to hold for the
// rows and points of after in place of before's. A point table of the file
// neither names stays as it is. One that stays keeps its place behind the
// row it follows, and a new one ends the file.
func missionFilePlan(source []byte, before, after MissionData) (was, next []sourceRow, err error) {
	tables, err := parseTOMLWith(source, tomlOptions{arrays: true, decimals: true})
	if err != nil {
		return nil, nil, err
	}
	rows, err := missionSourceRows(before.Missions)
	if err != nil {
		return nil, nil, err
	}
	keep, err := missionSourceRows(after.Missions)
	if err != nil {
		return nil, nil, err
	}
	stays := map[string]bool{}
	for _, r := range keep {
		stays[r.identity] = true
	}
	numbered := func(points []MissionPoint, n int) int {
		return slices.IndexFunc(points, func(p MissionPoint) bool { return p.Number == n })
	}
	behind, placed, row, last := map[string][]sourceRow{}, map[int]bool{}, 0, ""
	for _, t := range tables {
		switch {
		case t.name == "":
		case t.array && t.name == missionPointTable:
			p, err := parseMissionPoint("", MissionsFile, t)
			if err != nil {
				return nil, nil, err
			}
			i, j := numbered(before.Points, p.Number), numbered(after.Points, p.Number)
			if i >= 0 {
				p = before.Points[i]
			}
			r, err := pointSourceRow(p)
			if err != nil {
				return nil, nil, err
			}
			was = append(was, r)
			if j >= 0 {
				if r, err = pointSourceRow(after.Points[j]); err != nil {
					return nil, nil, err
				}
			} else if i >= 0 {
				continue
			}
			behind[last], placed[p.Number] = append(behind[last], r), true
		case row < len(rows):
			was = append(was, rows[row])
			if stays[rows[row].identity] {
				last = rows[row].identity
			}
			row++
		}
	}
	was = append(was, rows[row:]...)
	next = append(next, behind[""]...)
	for _, r := range keep {
		next = append(append(next, r), behind[r.identity]...)
	}
	for _, p := range after.Points {
		if placed[p.Number] {
			continue
		}
		r, err := pointSourceRow(p)
		if err != nil {
			return nil, nil, err
		}
		next = append(next, r)
	}
	return was, next, nil
}

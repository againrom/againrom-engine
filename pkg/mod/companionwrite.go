package mod

import "slices"

// writeCompanions is the companions kind's writer: source made to hold
// d.Companions.Joins, each [[join]] table kept where it stands with its lines
// but for the keys it changes. A condition the source does not hold, its Line
// zero, is appended; one d lacks leaves with its table.
func writeCompanions(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Companions.Joins, rowFile[[]CompanionJoin]{
		parse: func(b []byte) ([]CompanionJoin, error) {
			c, err := ParseCompanions("", rel, b)
			return c.Joins, err
		},
		rows: companionSourceRows,
		file: rel,
	})
}

// companionSourceRows is the conditions as the row writer sees them: a kept
// condition is matched by its line, and writes the keys its record sets.
func companionSourceRows(joins []CompanionJoin) ([]sourceRow, error) {
	return sourceRowsOf(joins, func(j CompanionJoin) int { return j.Line }, func(j CompanionJoin, p *rowPairs) sourceRow {
		row := sourceRow{table: "join"}
		p.number("companion", j.Companion)
		p.number("chapter", j.Chapter)
		if j.Off {
			p.raw(OffField, "true")
			return row
		}
		set := func(name string) bool {
			return slices.ContainsFunc(j.PatchFields(), func(f PatchField) bool { return f.Name == name })
		}
		if set("key") {
			p.text("key", j.Key)
		}
		if set("building") {
			p.text("building", j.Building)
		}
		if set("talk") {
			p.number("talk", j.Talk)
		}
		return row
	})
}

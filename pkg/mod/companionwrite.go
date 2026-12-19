package mod

import (
	"fmt"
	"slices"
	"strconv"
)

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
		rows:     companionSourceRows,
		mismatch: rel + ": the written rows do not read back as the rows given",
	})
}

// companionSourceRows is the conditions as the row writer sees them: a kept
// condition is matched by its line, and writes the keys its record sets.
func companionSourceRows(joins []CompanionJoin) ([]sourceRow, error) {
	rows, lines := make([]sourceRow, len(joins)), make([]int, len(joins))
	for i, j := range joins {
		pairs := []missionPair{{"companion", strconv.Itoa(j.Companion)}, {"chapter", strconv.Itoa(j.Chapter)}}
		if j.Off {
			pairs = append(pairs, missionPair{OffField, "true"})
		} else {
			set := func(name string) bool {
				return slices.ContainsFunc(j.PatchFields(), func(f PatchField) bool { return f.Name == name })
			}
			if set("key") {
				q, err := writeString(j.Key)
				if err != nil {
					return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("key: %w", err), err, "key")
				}
				pairs = append(pairs, missionPair{"key", q})
			}
			if set("building") {
				q, err := writeString(j.Building)
				if err != nil {
					return nil, refuseIn("editor.mod.wrap.field", fmt.Errorf("building: %w", err), err, "building")
				}
				pairs = append(pairs, missionPair{"building", q})
			}
			if set("talk") {
				pairs = append(pairs, missionPair{"talk", strconv.Itoa(j.Talk)})
			}
		}
		rows[i], lines[i] = sourceRow{table: "join", pairs: pairs}, j.Line
	}
	numberRows(rows, lines)
	return rows, nil
}

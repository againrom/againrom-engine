package mod

import (
	"fmt"
	"slices"
)

// Buildings a join condition can name: the tavern of the first game, whose
// condition fires when the conversation opens, and the inn of the second,
// whose condition fires when the talk ends or at its take reply.
const (
	BuildingTavern = "tavern"
	BuildingInn    = "inn"
)

// MaxJoinNumber is the largest number a join condition names: the campaign
// registry stores its record numbers as 16-bit values.
const MaxJoinNumber = 65535

// CompanionJoin is one join condition: the campaign companion Companion, whom
// the town of chapter Chapter grants on arrival, joins the party only when the
// player opens the conversation Talk of Building in that town. In a campaign
// of inns he joins at the talk of record Talk on Topic, in place of the
// campaign's own coming of the pair or as one more. As a layer record it names
// its condition by Chapter and Companion.
type CompanionJoin struct {
	RowHead

	Key       string
	Companion int
	Chapter   int
	Building  string
	Talk      int
	Topic     int
}

// CompanionKey names one join condition: the companion and the chapter whose
// town grants it.
type CompanionKey struct {
	Companion, Chapter int
}

func (k CompanionKey) String() string {
	return fmt.Sprintf("%d of chapter %d", k.Companion, k.Chapter)
}

// CompanionData is the join conditions the mods of a set declare, in load
// order, with the load order the mods state.
type CompanionData struct {
	Joins []CompanionJoin
	Order Precedence
	// Cancelled are the campaign's own comings the merged set switched off.
	Cancelled []CompanionKey
}

// Empty reports that no mod declares a join condition or cancels a coming.
func (d CompanionData) Empty() bool { return len(d.Joins)+len(d.Cancelled) == 0 }

// WithProjectRows is d with the conditions of mod id replaced by listed.
func (d CompanionData) WithProjectRows(id string, listed []CompanionJoin) CompanionData {
	d.Joins = withModRows(d.Joins, id, func(j CompanionJoin) string { return j.Mod }, listed)
	return d
}

// Find returns the condition for the companion granted by a chapter.
func (d CompanionData) Find(chapter, companion int) (CompanionJoin, bool) {
	for _, j := range d.Joins {
		if j.Chapter == chapter && j.Companion == companion {
			return j, true
		}
	}
	return CompanionJoin{}, false
}

// ForTalk returns the conditions the conversation talk of building in the town
// of chapter starts, in load order.
func (d CompanionData) ForTalk(chapter int, building string, talk int) []CompanionJoin {
	var out []CompanionJoin
	for _, j := range d.Joins {
		if j.Chapter == chapter && j.Building == building && j.Talk == talk {
			out = append(out, j)
		}
	}
	return out
}

// joinKind is the companions kind: [[join]] rows named by companion and
// chapter. One that adds a condition sets every key but off, which the layer
// step judges.
var joinKind = rowKind[CompanionKey, CompanionJoin]{
	table:  "join",
	noun:   "companion",
	id:     func(j CompanionJoin) CompanionKey { return CompanionKey{Companion: j.Companion, Chapter: j.Chapter} },
	head:   func(j *CompanionJoin) *RowHead { return &j.RowHead },
	rows:   func(d *Data) *[]CompanionJoin { return &d.Companions.Joins },
	byLine: true,
	fields: []kindField[CompanionJoin]{
		named(wholeField("companion", 1, MaxJoinNumber, func(j *CompanionJoin) *int { return &j.Companion })),
		named(wholeField("chapter", 1, MaxJoinNumber, func(j *CompanionJoin) *int { return &j.Chapter })),
		nameField("key", func(j *CompanionJoin) *string { return &j.Key }),
		judged(textField("building", func(j *CompanionJoin) *string { return &j.Building }), func(v rowValue, j *CompanionJoin) error {
			if j.Building != BuildingTavern && j.Building != BuildingInn {
				return v.bad("join.buildingisonlyconversations", "building is %q; a join names %q in the first game and %q in the second", j.Building, BuildingTavern, BuildingInn)
			}
			return nil
		}),
		wholeField("talk", 1, MaxJoinNumber, func(j *CompanionJoin) *int { return &j.Talk }),
		wholeField("topic", 1, MaxJoinNumber, func(j *CompanionJoin) *int { return &j.Topic }),
		flagField(OffField, func(j *CompanionJoin) *bool { return &j.Off }),
	},
	row: func(j *CompanionJoin, above []CompanionJoin) error {
		switch {
		case len(j.Fields) == 0:
			return j.bad("", "join.joinforcompanionof", "[[join]] for companion %d of chapter %d changes nothing", j.Companion, j.Chapter)
		case j.Off && len(j.Fields) > 1:
			return j.bad("", "join.joinforcompanionof2", "[[join]] for companion %d of chapter %d switches the condition off and sets other keys; off = true stands alone", j.Companion, j.Chapter)
		}
		if i := slices.IndexFunc(above, func(o CompanionJoin) bool { return j.Key != "" && o.Key == j.Key }); i >= 0 {
			return j.bad("", "join.joinkeyisalready", "join key %q is already used at line %d", j.Key, above[i].Line)
		}
		return nil
	},
	record: func(j *CompanionJoin) error {
		need := ""
		switch {
		case j.Key == "":
			need = "key"
		case j.Building == "":
			need = "building"
		case j.Talk == 0:
			need = "talk"
		default:
			return nil
		}
		return refuseSource(Source{Mod: j.Mod, File: j.File, Line: j.Line}, "nofield", "[[%s]] has no %s", "join", need)
	},
}

// ParseCompanions reads data/companions.toml of the mod id.
func ParseCompanions(id, file string, data []byte) (CompanionData, error) {
	list, err := joinKind.parse(id, file, data)
	return CompanionData{Joins: list}, err
}

// MergeCompanions is the join conditions of the set after the layer step, in
// the order they were added, over own, layer 0: the comings a campaign of inns
// has itself, each its companion and chapter alone, so a row that replaces one
// states the whole condition. A campaign whose towns grant every companion on
// arrival has none.
func MergeCompanions(d CompanionData, own ...CompanionJoin) (CompanionData, []Override, error) {
	joins, overrides, err := joinKind.merge(d.Joins, d.Order, own...)
	if err != nil {
		return CompanionData{Order: d.Order}, overrides, err
	}
	out := CompanionData{Joins: joins, Order: d.Order}
	for _, o := range own {
		k := joinKind.id(o)
		if _, stands := out.Find(k.Chapter, k.Companion); !stands && slices.ContainsFunc(d.Joins, func(j CompanionJoin) bool { return joinKind.id(j) == k }) {
			out.Cancelled = append(out.Cancelled, k)
		}
	}
	return out, overrides, nil
}

package modrt

import (
	"fmt"
	"slices"

	"go.starlark.net/starlark"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

var playerNames = []string{"human", "id", "name", "playing", "units"}

// relationWords are the words of a relation, by rules.Relation.
var relationWords = []string{"neutral", "hostile", "ally"}

func relationWord(word string) (rules.Relation, error) {
	if i := slices.Index(relationWords, word); i >= 0 {
		return rules.Relation(i), nil
	}
	return 0, fmt.Errorf("unknown relation %q: use hostile, neutral or ally", word)
}

// playerValue is a player of the map. page is the source of a window, nil in
// an event.
type playerValue struct {
	scriptValue
	row  rules.Player
	page modui.Units
}

func (v *playerValue) String() string    { return fmt.Sprintf("<player %d>", v.row.ID) }
func (*playerValue) Type() string        { return "player" }
func (*playerValue) AttrNames() []string { return playerNames }

func (v *playerValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "id":
		return starlark.MakeUint64(uint64(v.row.ID)), nil
	case "human":
		return starlark.Bool(v.row.Human), nil
	case "playing":
		return starlark.Bool(v.row.Playing), nil
	case "units":
		if v.row.Units == rules.UnitsUntold {
			return starlark.None, nil
		}
		return starlark.MakeInt64(int64(v.row.Units)), nil
	case "name":
		if err := unnamed(v.page, v.Type()); err != nil {
			return nil, err
		}
		return starlark.String(v.page.PlayerName(v.row.ID)), nil
	}
	return nil, nil
}

// playerCall is get_players and get_relation, the players as they are now.
func playerCall(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var from, to int64
	params := []any{"a", &from, "b", &to}
	if b.Name() == "get_players" {
		params = nil
	}
	if err := starlark.UnpackArgs(b.Name(), args, kw, params...); err != nil {
		return nil, err
	}
	if err := charge(t, cellSteps, 0); err != nil {
		return nil, err
	}
	units, _ := t.Local("items").(rules.UnitSource)
	if units == nil {
		units = noUnits{}
	}
	if b.Name() == "get_relation" {
		relation, err := units.Relation(from, to)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", b.Name(), err)
		}
		return starlark.String(relationWords[relation]), nil
	}
	rows, err := units.Players()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", b.Name(), err)
	}
	if err := charge(t, len(rows), 96*len(rows)); err != nil {
		return nil, err
	}
	page, _ := units.(modui.Units)
	out := make(starlark.Tuple, len(rows))
	for i, row := range rows {
		out[i] = &playerValue{row: row, page: page}
	}
	return out, nil
}

// setRelation is set_relation: one player's word about another.
func (a *action) setRelation(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var from, to int64
	var word string
	if err := starlark.UnpackArgs(call, args, kw, "a", &from, "b", &to, "relation", &word); err != nil {
		return nil, err
	}
	relation, err := relationWord(word)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", call, err)
	}
	refused, err := a.State.SetRelation(from, to, relation)
	if err := a.mapRefusal(call, refused, err); err != nil {
		return nil, err
	}
	return starlark.None, nil
}

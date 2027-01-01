package modrt

import (
	"errors"
	"fmt"
	"slices"

	"go.starlark.net/starlark"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
)

var hireNames = []string{"count", "full", "id", "level", "open", "price", "removed", "rest"}

// hireLevel is the level set_hire gets, 0 for None.
func hireLevel(v starlark.Value) (int32, error) {
	if v == starlark.None {
		return 0, nil
	}
	n, err := starlark.AsInt32(v)
	if _, whole := v.(starlark.Int); !whole || err != nil || n < 1 || n > mod.MaxHireLevel {
		return 0, fmt.Errorf("set_hire: level is %s. Write a whole number from 1 to %d", v, mod.MaxHireLevel)
	}
	return int32(n), nil
}

// hireValue is a hire as get_hires found him.
type hireValue struct {
	scriptValue
	row rules.Hire
}

func (v *hireValue) String() string    { return fmt.Sprintf("<hire %d>", v.row.ID) }
func (*hireValue) Type() string        { return "hire" }
func (*hireValue) AttrNames() []string { return hireNames }

func (v *hireValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "id":
		return starlark.MakeInt64(int64(v.row.ID)), nil
	case "count":
		return starlark.MakeInt64(int64(v.row.Men)), nil
	case "full":
		return starlark.MakeInt64(int64(v.row.Full)), nil
	case "level":
		return starlark.MakeInt64(int64(v.row.Level)), nil
	case "price":
		return starlark.MakeInt64(int64(v.row.Price)), nil
	case "rest":
		return starlark.MakeInt64(int64(v.row.Rest)), nil
	case "open":
		return flagValue(v.row.Open), nil
	case "removed":
		return flagValue(v.row.Removed), nil
	}
	return nil, nil
}

func getHires(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if err := callHere(t, b.Name()); err != nil {
		return nil, err
	}
	if err := starlark.UnpackArgs(b.Name(), args, kw); err != nil {
		return nil, err
	}
	a, _ := t.Local("action").(*action)
	if a == nil {
		return nil, errors.New(b.Name() + ": " + hiresBetween)
	}
	act, ok := a.State.(rules.HireAct)
	if !ok {
		return nil, errors.New(b.Name() + ": " + hiresBetween)
	}
	rows := act.Hires()
	if err := charge(t, cellSteps+len(rows), 96*len(rows)); err != nil {
		return nil, err
	}
	out := make(starlark.Tuple, len(rows))
	for i, row := range rows {
		out[i] = &hireValue{row: row}
	}
	return out, nil
}

// hireNumbers names the numbers of rows: the game's own run from 1, the mods'
// each.
func hireNumbers(rows []rules.Hire) string {
	n := 0
	for n < len(rows) && rows[n].ID == int32(n+1) {
		n++
	}
	out := fmt.Sprintf("1 to %d", n)
	for _, r := range rows[n:] {
		out += fmt.Sprintf(", %d", r.ID)
	}
	return out
}

// hire is set_hire, modify_hire and remove_hire.
func (a *action) hire(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var number, amount starlark.Value
	open, level := starlark.Value(starlark.None), starlark.Value(starlark.None)
	params := []any{"id", &number}
	switch call {
	case "set_hire":
		params = append(params, "open?", &open, "level?", &level)
	case "modify_hire":
		params = append(params, "amount", &amount)
	}
	if err := starlark.UnpackArgs(call, args, kw, params...); err != nil {
		return nil, err
	}
	act, ok := a.State.(rules.HireAct)
	if !ok {
		return nil, errors.New(call + ": " + hiresBetween)
	}
	rows := act.Hires()
	id, err := starlark.AsInt32(number)
	if err != nil || !slices.ContainsFunc(rows, func(h rules.Hire) bool { return h.ID == int32(id) }) {
		return nil, fmt.Errorf("%s: no hire has the number %s. The numbers are %s", call, number, hireNumbers(rows))
	}
	answer := starlark.Value(starlark.None)
	switch call {
	case "set_hire":
		to, err := hireLevel(level)
		if err != nil {
			return nil, err
		}
		var opened *bool
		if flag, is := open.(starlark.Bool); is {
			opened = (*bool)(&flag)
		} else if open != starlark.None || to == 0 {
			return nil, errors.New("set_hire: open needs True or False")
		}
		var known bool
		if ok, known = act.SetHire(int32(id), opened, to); !known {
			return nil, fmt.Errorf("set_hire: the game has no row of level %d for hire %d", to, id)
		}
	case "modify_hire":
		var by int64
		if err := starlark.AsInt(amount, &by); err != nil {
			return nil, fmt.Errorf("modify_hire: %w", err)
		}
		var men int32
		men, ok = act.ModifyHire(int32(id), by)
		answer = starlark.MakeInt64(int64(men))
	default:
		ok = act.RemoveHire(int32(id))
	}
	if !ok {
		return nil, a.decline("hire", rules.Refusal{})
	}
	return answer, nil
}

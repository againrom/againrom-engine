package modrt

import (
	"fmt"
	"math"
	"slices"

	"go.starlark.net/starlark"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
)

type stateSource struct {
	rules.UnitSource
	picture rules.UnitSource
	fields  []boundSetting
}

func withMemory(from rules.UnitSource, fields []boundSetting) rules.UnitSource {
	if len(fields) == 0 {
		return from
	}
	if from == nil {
		from = noUnits{}
	}
	return stateSource{from, from, fields}
}

// globalField is the field of e.state that global g is to the scripts of its
// mod. It takes every value the actions of a map can give it.
func globalField(g mod.Global) rules.LiveField {
	return rules.LiveField{Mod: g.Mod, Key: g.Name, State: true, Global: g.ID, Min: math.MinInt32, Max: math.MaxInt32, Default: g.Initial}
}

type eventState struct {
	starlark.HasAttrs
	from rules.UnitSource
}

func (*eventState) asksByField() {}

func (e *eventState) Attr(name string) (starlark.Value, error) {
	if name == "state" {
		return stateOf(e.from, 0, false), nil
	}
	return e.HasAttrs.Attr(name)
}

type stateRecord struct {
	scriptValue
	stateSource
	id   uint32
	hero bool
}

func stateOf(from rules.UnitSource, id uint32, hero bool) starlark.Value {
	s, ok := from.(stateSource)
	if !ok {
		return starlark.None
	}
	for _, f := range s.fields {
		if f.Hero != hero {
			continue
		}
		if hero {
			if _, ok := s.picture.Live(id, f.index); !ok {
				return starlark.None
			}
		}
		return &stateRecord{stateSource: s, id: id, hero: hero}
	}
	return starlark.None
}

func (*stateRecord) Type() string   { return "state" }
func (*stateRecord) String() string { return "<state>" }
func (s *stateRecord) AttrNames() []string {
	var keys []string
	for _, f := range s.fields {
		if f.Hero == s.hero {
			keys = append(keys, f.Key)
		}
	}
	return keys
}

func (s *stateRecord) Attr(name string) (starlark.Value, error) {
	for _, f := range s.fields {
		if f.Key == name && f.Hero == s.hero {
			n, ok := s.picture.Live(s.id, f.index)
			if !ok {
				n = f.Default
			}
			return f.scriptValue(n), nil
		}
	}
	return nil, nil
}

func (s boundSetting) scriptValue(v int32) starlark.Value {
	if len(s.Choices) > 0 {
		return starlark.String(s.Choices[v])
	}
	if s.State && s.Boolean {
		return starlark.Bool(v != 0)
	}
	return starlark.MakeInt64(int64(v))
}

func (a *action) noteSetting(key, call string) error {
	if a.settings == nil {
		a.settings = make(map[string]string)
	}
	if prior := a.settings[key]; prior != "" && prior != call {
		return fmt.Errorf("change and set_setting on the same setting %q", key)
	}
	a.settings[key] = call
	return nil
}

func (a *action) writeValue(place callPlace, call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	fields, reason, word := a.memory, "state", "mods.act.state"
	if call == "set_setting" {
		fields, reason, word = a.live, "setting", "mods.act.setting"
	}
	arg := "value"
	if call == "modify_state" {
		arg = "amount"
	}
	var key string
	var value starlark.Value
	hero := starlark.Value(starlark.None)
	if err := starlark.UnpackArgs(call, args, kw, "name", &key, arg, &value, "hero?", &hero); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(fields, func(s boundSetting) bool { return s.Key == key })
	if i < 0 {
		return nil, fmt.Errorf("%s: unknown %s %q", call, reason, key)
	}
	f := fields[i]
	if !f.Hero && hero != starlark.None {
		return nil, fmt.Errorf("%s: %q takes no hero", call, key)
	}
	if f.Mission && place == inBetween {
		return nil, fmt.Errorf("%s: %q: %s", call, key, memoryOver)
	}
	if call == "set_setting" {
		if err := a.noteSetting(key, call); err != nil {
			return nil, err
		}
	}
	refuse := func() (starlark.Value, error) {
		return nil, a.decline(reason, rules.Refusal{Word: word})
	}
	var id uint32
	if f.Hero {
		u, ok := hero.(*unitRecord)
		if !ok {
			return refuse()
		}
		id = u.unit.ID
	}
	if a.store == nil {
		return refuse()
	}
	var n int32
	var answer starlark.Value = starlark.None
	if call == "modify_state" {
		amount, ok := value.(starlark.Int)
		if !ok {
			return nil, fmt.Errorf("%s: expected an integer amount", call)
		}
		delta, fits := amount.Int64()
		if !fits {
			return nil, fmt.Errorf("%s: amount outside signed 64-bit range", call)
		}
		if f.Boolean || len(f.Choices) > 0 {
			return refuse()
		}
		old, ok := a.store.Live(id, f.index)
		if !ok || delta < int64(f.Min)-int64(old) || delta > int64(f.Max)-int64(old) {
			return refuse()
		}
		n = int32(int64(old) + delta)
		answer = starlark.MakeInt64(int64(n))
	} else {
		var ok bool
		n, ok = f.value(value)
		if !ok {
			return refuse()
		}
	}
	if !a.store.WriteLive(id, f.index, n) {
		return refuse()
	}
	return answer, nil
}

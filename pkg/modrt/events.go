package modrt

import (
	"fmt"
	"strings"
	"sync"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
)

type eventSpec struct {
	name   string
	kind   rules.EventKind
	calls  uint8
	steps  uint64
	fields func(rules.Event) starlark.StringDict
	answer func(starlark.Value) (int64, error)
}

var events = []eventSpec{
	{"on_training", rules.Training, 32, 256, trainingFields, percentage},
	{"on_cast", rules.Casting, 1, 24576, castFields, castPair},
}

func eventByName(name string) (eventSpec, bool) {
	for _, spec := range events {
		if name == spec.name {
			return spec, true
		}
	}
	return eventSpec{}, false
}

func flagValue(b bool) starlark.Int {
	if b {
		return starlark.MakeInt(1)
	}
	return starlark.MakeInt(0)
}

func record(fields starlark.StringDict) *starlarkstruct.Struct {
	return starlarkstruct.FromStringDict(starlarkstruct.Default, fields)
}

func unitFields(u rules.Unit) *starlarkstruct.Struct {
	return record(starlark.StringDict{
		"id": starlark.MakeUint64(uint64(u.ID)), "hp": starlark.MakeInt64(int64(u.HP)),
		"max_hp": starlark.MakeInt64(int64(u.MaxHP)), "mana": starlark.MakeInt64(int64(u.Mana)),
	})
}

func trainingFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"hero": unitFields(e.Hero), "enemy": unitFields(e.Enemy), "miss": flagValue(e.Miss), "amount": starlark.MakeInt64(e.Amount)}
}

func spellFields(s rules.CastSpell) *starlarkstruct.Struct {
	targets := make(starlark.Tuple, len(s.Targets))
	for i, t := range s.Targets {
		targets[i] = unitFields(t)
	}
	return record(starlark.StringDict{
		"id": starlark.MakeInt(int(s.ID)), "cost": starlark.MakeInt64(int64(s.Cost)),
		"school": starlark.MakeInt(int(s.School)), "level": starlark.MakeInt64(int64(s.Level)),
		"attack": flagValue(s.Attack), "targets": targets,
	})
}

func castFields(e rules.Event) starlark.StringDict {
	spells := make(starlark.Tuple, len(e.Spells))
	for i, s := range e.Spells {
		spells[i] = spellFields(s)
	}
	return starlark.StringDict{"hero": unitFields(e.Hero), "spells": spells}
}

func castPair(v starlark.Value) (int64, error) {
	if pair, ok := v.(starlark.Tuple); ok && len(pair) == 2 {
		var spell uint16
		var target uint32
		if starlark.AsInt(pair[0], &spell) == nil && spell != 0 && starlark.AsInt(pair[1], &target) == nil {
			return rules.CastAnswer(spell, target), nil
		}
	}
	return 0, fmt.Errorf("expected (spell_id, target_id)")
}

func percentage(v starlark.Value) (int64, error) {
	if i, ok := v.(starlark.Int); ok {
		if n, ok := i.Int64(); ok && n >= 0 && n <= 100 {
			return n, nil
		}
		return 0, fmt.Errorf("expected 0..100, got %s", i.String())
	}
	return 0, fmt.Errorf("expected 0..100, got %s", v.Type())
}

type provider struct {
	eventSpec
	mod.Source
	fn       *starlark.Function
	settings *starlarkstruct.Struct
}

func (l *loader) register(rel string, g starlark.StringDict, settings *starlarkstruct.Struct, sh *shared) (bool, error) {
	found := false
	for _, name := range g.Keys() {
		if !strings.HasPrefix(name, "on_") && name != "init" {
			continue
		}
		fn, ok := g[name].(*starlark.Function)
		if !ok {
			return false, fmt.Errorf("mod %q: %s:%d: %s must be a function", l.id, rel, max(1, l.script.declarations[name]), name)
		}
		pos := fn.Position()
		at := mod.Source{Mod: l.id, File: pos.Filename(), Line: int(pos.Line)}
		arity := 1
		if name == "init" {
			arity = 2
		}
		if fn.NumParams() != arity || fn.NumKwonlyParams() != 0 || fn.HasVarargs() || fn.HasKwargs() || fn.ParamDefault(arity-1) != nil {
			return false, at.Errorf("%s needs %d required positional parameters", name, arity)
		}
		if name == "init" {
			continue
		}
		spec, known := eventByName(name)
		if !known {
			return false, at.Errorf("unknown event %s", name)
		}
		p := provider{spec, at, fn, settings}
		sh.events = append(sh.events, mod.Patch[string, provider]{Source: at, Key: name, Fields: []mod.PatchField{{Name: "handler", Line: at.Line}}, Apply: func(dst *provider) { *dst = p }})
		found = true
	}
	if !found && g["init"] == nil {
		return false, fmt.Errorf("mod %q: %s:1: define an event or init", l.id, rel)
	}
	return found, nil
}

func (p provider) bind(opt Options, digest string) rules.Decision {
	var seen sync.Map
	d := rules.Decision{Digest: digest, Calls: p.calls}
	trace := func(e rules.Event, outcome string, gain int32) {
		if opt.Trace != nil {
			if p.kind == rules.Casting {
				opt.Trace(fmt.Sprintf("tick %d %s %s hero %d -> %s", e.Tick, p.Mod, p.name, e.Hero.ID, outcome))
				return
			}
			opt.Trace(fmt.Sprintf("tick %d %s %s hero %d enemy %d miss %s amount %d -> %s, XP %d", e.Tick, p.Mod, p.name, e.Hero.ID, e.Enemy.ID, flagValue(e.Miss).String(), e.Amount, outcome, gain))
		}
	}
	if opt.Trace != nil {
		d.Trace = func(e rules.Event, answer int64, gain int32) {
			if p.kind == rules.Casting {
				spell, target, _ := e.CastChoice(answer)
				trace(e, fmt.Sprintf("spell %d target %d", spell, target), 0)
				return
			}
			trace(e, fmt.Sprintf("%d%%", answer), gain)
		}
	}
	refuse := func(e rules.Event, reason, detail string) int64 {
		trace(e, reason, 0)
		if opt.Report != nil {
			site, _, located := strings.Cut(detail, ": ")
			if !located {
				site = ""
			}
			if _, loaded := seen.LoadOrStore([2]string{reason, site}, true); !loaded {
				opt.Report(fmt.Sprintf("%s/%s %s: %s", p.Mod, p.Position(), p.name, strings.Join(strings.Fields(detail), " ")))
			}
		}
		return 0
	}
	d.Reject = func(e rules.Event, reason string) { refuse(e, reason, reason) }
	d.Decide = func(e rules.Event, over bool) int64 {
		if over {
			return refuse(e, "call limit", "call limit per tick exceeded")
		}
		fields := p.fields(e)
		fields["settings"] = p.settings
		input := record(fields)
		input.Freeze()
		t := &starlark.Thread{Name: p.Mod}
		limitThread(t, p.steps)
		v, err := starlark.Call(t, p.fn, starlark.Tuple{input}, nil)
		if err != nil {
			detail := where(err)
			reason := "script error"
			if strings.Contains(detail, "too many steps") {
				reason = "step limit"
			}
			return refuse(e, reason, detail)
		}
		if v == starlark.None {
			trace(e, "pass", 0)
			return 0
		}
		n, err := p.answer(v)
		if err != nil {
			return refuse(e, "bad answer", err.Error())
		}
		if n == 0 {
			trace(e, "0%", 0)
		}
		return n
	}
	return d
}

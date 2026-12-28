package modrt

import (
	"errors"
	"fmt"
	"slices"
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
	{"on_cast", rules.Casting, 1, 49152, castFields, castPair},
	{"on_weapon", rules.Weapon, 4, 512, weaponFields, handSetNumber},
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
	// attacks stands for castEvent's offers, so that a script may name it.
	return starlark.StringDict{"hero": unitFields(e.Hero), "spells": spells, "attacks": starlark.Tuple{},
		"heal_cost": starlark.MakeInt64(int64(e.HealCost))}
}

func attackFields(a rules.CastAttack) *starlarkstruct.Struct {
	pick := starlark.Tuple{starlark.MakeInt(int(a.Spell)), starlark.MakeUint64(uint64(a.Target)), flagValue(a.Lead)}
	return record(starlark.StringDict{
		"spell": pick[0], "target": pick[1], "lead": pick[2], "pick": pick,
		"cost": starlark.MakeInt64(int64(a.Cost)), "level": starlark.MakeInt64(int64(a.Level)),
		"hp": starlark.MakeInt64(int64(a.HP)), "damage": starlark.MakeInt64(a.Damage),
		"friends": starlark.MakeInt64(int64(a.Friends)), "overlap": flagValue(a.Overlap),
	})
}

var errForecastLimit = errors.New(forecastLimit)

const forecastLimit = "cast visit limit"

// castEvent is the on_cast record. Its attack offers are made when the script
// first reads them, so a script that does not ask spends nothing on them.
type castEvent struct {
	fields *starlarkstruct.Struct
	offers func() ([]rules.CastAttack, bool)
	made   starlark.Value
}

func (v *castEvent) String() string        { return v.fields.String() }
func (v *castEvent) Type() string          { return v.fields.Type() }
func (v *castEvent) Freeze()               { v.fields.Freeze() }
func (v *castEvent) Truth() starlark.Bool  { return v.fields.Truth() }
func (v *castEvent) Hash() (uint32, error) { return 0, errors.New("unhashable: cast event") }

func (v *castEvent) AttrNames() []string { return v.fields.AttrNames() }

func (v *castEvent) Attr(name string) (starlark.Value, error) {
	if name != "attacks" {
		return v.fields.Attr(name)
	}
	if v.made == nil {
		var offers []rules.CastAttack
		if v.offers != nil {
			list, ok := v.offers()
			if !ok {
				return nil, errForecastLimit
			}
			offers = list
		}
		out := make(starlark.Tuple, len(offers))
		for i, a := range offers {
			out[i] = attackFields(a)
		}
		out.Freeze()
		v.made = out
	}
	return v.made, nil
}

func castPair(v starlark.Value) (int64, error) {
	if pick, ok := v.(starlark.Tuple); ok && (len(pick) == 2 || len(pick) == 3) {
		var spell uint16
		var target uint32
		var led uint8
		if starlark.AsInt(pick[0], &spell) == nil && spell != 0 && starlark.AsInt(pick[1], &target) == nil &&
			(len(pick) == 2 || starlark.AsInt(pick[2], &led) == nil && led <= 1) {
			if led == 1 {
				return rules.LeadAnswer(spell, target), nil
			}
			return rules.CastAnswer(spell, target), nil
		}
	}
	return 0, fmt.Errorf("expected (spell_id, target_id) or an attack's pick")
}

func handSetFields(s rules.HandSet) *starlarkstruct.Struct {
	return record(starlark.StringDict{
		"weapon": starlark.MakeInt(int(s.Weapon)), "shield": starlark.MakeInt(int(s.Shield)),
		"ready": flagValue(s.Ready), "worn": flagValue(s.Worn),
	})
}

func weaponFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"hero": unitFields(e.Hero), "enemy": unitFields(e.Enemy), "distance": starlark.MakeInt64(int64(e.Distance)),
		"casting": flagValue(e.Casting), "first": handSetFields(e.Sets[0]), "second": handSetFields(e.Sets[1])}
}

func handSetNumber(v starlark.Value) (int64, error) {
	if i, ok := v.(starlark.Int); ok {
		if n, ok := i.Int64(); ok && (n == 1 || n == 2) {
			return n, nil
		}
		return 0, fmt.Errorf("expected 1 or 2, got %s", i.String())
	}
	return 0, fmt.Errorf("expected 1 or 2, got %s", v.Type())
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
	live     []boundSetting
}

func requiredParams(fn *starlark.Function, arity int) bool {
	return fn != nil && fn.NumParams() == arity && fn.NumKwonlyParams() == 0 && !fn.HasVarargs() && !fn.HasKwargs() && fn.ParamDefault(arity-1) == nil
}

func (l *loader) register(rel string, g starlark.StringDict, settings *starlarkstruct.Struct, sh *shared) (bool, error) {
	found := false
	var press *starlark.Function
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
		if !requiredParams(fn, arity) {
			return false, at.Errorf("%s needs %d required positional parameters", name, arity)
		}
		if name == "init" {
			continue
		}
		if name == "on_press" && len(l.script.pages) > 0 {
			press = fn
			continue
		}
		spec, known := eventByName(name)
		if !known {
			return false, at.Errorf("unknown event %s", name)
		}
		p := provider{eventSpec: spec, Source: at, fn: fn, settings: settings}
		sh.events = append(sh.events, mod.Patch[string, provider]{Source: at, Key: name, Fields: []mod.PatchField{{Name: "handler", Line: at.Line}}, Apply: func(dst *provider) { *dst = p }})
		found = true
	}
	if len(l.script.pages) > 0 {
		return found, l.bindPages(sh, settings, press)
	}
	if !found && g["init"] == nil {
		return false, fmt.Errorf("mod %q: %s:1: define an event or init", l.id, rel)
	}
	return found, nil
}

func (p provider) bind(opt Options, digest string) rules.Decision {
	var seen sync.Map
	d := rules.Decision{Mod: p.Mod, Digest: digest, Calls: p.calls}
	trace := func(e rules.Event, outcome string, gain int32) {
		if opt.Trace != nil {
			if p.kind == rules.Weapon {
				opt.Trace(fmt.Sprintf("tick %d %s %s hero %d enemy %d distance %d -> %s", e.Tick, p.Mod, p.name, e.Hero.ID, e.Enemy.ID, e.Distance, outcome))
				return
			}
			if p.kind == rules.Casting {
				opt.Trace(fmt.Sprintf("tick %d %s %s hero %d -> %s", e.Tick, p.Mod, p.name, e.Hero.ID, outcome))
				return
			}
			opt.Trace(fmt.Sprintf("tick %d %s %s hero %d enemy %d miss %s amount %d -> %s, XP %d", e.Tick, p.Mod, p.name, e.Hero.ID, e.Enemy.ID, flagValue(e.Miss).String(), e.Amount, outcome, gain))
		}
	}
	if opt.Trace != nil {
		d.Trace = func(e rules.Event, answer int64, gain int32) {
			if p.kind == rules.Weapon {
				trace(e, fmt.Sprintf("set %d", answer), 0)
				return
			}
			if p.kind == rules.Casting {
				spell, target, led := rules.SplitCast(answer)
				aim := ""
				if led {
					aim = " lead"
				}
				trace(e, fmt.Sprintf("spell %d target %d%s", spell, target, aim), 0)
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
		fields["settings"] = withLive(p.settings, p.live, e.Read, e.Read != nil)
		event := record(fields)
		var input starlark.Value = event
		if p.kind == rules.Casting {
			input = &castEvent{fields: event, offers: e.Attacks}
		}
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
			if strings.Contains(detail, forecastLimit) {
				reason = forecastLimit
			}
			return refuse(e, reason, detail)
		}
		var write rules.Change
		if wrapper, ok := v.(*changedAnswer); ok {
			write = p.change(wrapper)
			if !write.Set || e.Change == nil || e.Read == nil {
				return refuse(e, "bad change", "expected one declared live setting and an allowed value")
			}
			v = wrapper.answer
		}
		var n int64
		if v != starlark.None {
			n, err = p.answer(v)
			if err != nil {
				return refuse(e, "bad answer", err.Error())
			}
		}
		if write.Set {
			*e.Change = write
		}
		if v == starlark.None {
			trace(e, "pass", 0)
		} else if n == 0 {
			trace(e, "0%", 0)
		}
		return n
	}
	return d
}

type boundSetting struct {
	index int32
	rules.LiveField
}

func liveField(id, lang string, s mod.Setting, lookup func(string) (string, bool)) rules.LiveField {
	f := rules.LiveField{Mod: id, Key: s.Key, Label: s.Label(lang),
		Hero: s.Scope == "hero", RuleOnly: s.RuleOnly, Choices: s.Choices, Min: int32(s.Min), Max: int32(s.Max), Default: int32(s.Default.Int)}
	switch s.Kind {
	case mod.KindBool:
		f.Boolean, f.Max = true, 1
		if s.Default.Bool {
			f.Default = 1
		}
	case mod.KindChoice:
		f.ChoiceLabels = slices.Clone(s.Choices)
		for i, key := range s.Choices {
			if label, ok := lookup(key); ok {
				f.ChoiceLabels[i] = label
			}
		}
		f.Max = int32(len(s.Choices) - 1)
		f.Default = int32(slices.Index(s.Choices, s.Default.Str))
	}
	return f
}

type changedAnswer struct {
	key, value, answer starlark.Value
}

func (*changedAnswer) String() string        { return "change" }
func (*changedAnswer) Type() string          { return "change" }
func (*changedAnswer) Freeze()               {}
func (*changedAnswer) Truth() starlark.Bool  { return true }
func (*changedAnswer) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable change") }

func (s boundSetting) value(v starlark.Value) (int32, bool) {
	var n int32
	if len(s.Choices) > 0 {
		name, ok := starlark.AsString(v)
		if !ok {
			return 0, false
		}
		n = int32(slices.Index(s.Choices, name))
	} else if b, ok := v.(starlark.Bool); ok && s.Boolean {
		if b {
			n = 1
		}
	} else {
		i, err := starlark.AsInt32(v)
		if err != nil {
			return 0, false
		}
		n = int32(i)
	}
	return n, n >= s.Min && n <= s.Max
}

func (sh *shared) liveOf(mod string) []boundSetting {
	var out []boundSetting
	for _, s := range sh.live {
		if s.Mod == mod {
			out = append(out, s)
		}
	}
	return out
}

// A nil read gives the defaults.
func withLive(starter *starlarkstruct.Struct, live []boundSetting, read func(int32) int32, hero bool) *starlarkstruct.Struct {
	if len(live) == 0 {
		return starter
	}
	dict := starlark.StringDict{}
	starter.ToStringDict(dict)
	for _, s := range live {
		if s.Hero && !hero {
			dict[s.Key] = starlark.None
			continue
		}
		v := s.Default
		if read != nil {
			v = read(s.index)
		}
		if len(s.Choices) > 0 {
			dict[s.Key] = starlark.String(s.Choices[v])
		} else {
			dict[s.Key] = starlark.MakeInt64(int64(v))
		}
	}
	return record(dict)
}

func (p provider) change(a *changedAnswer) rules.Change {
	for _, s := range p.live {
		if a.key != starlark.String(s.Key) {
			continue
		}
		if v, ok := s.value(a.value); ok {
			return rules.Change{Field: s.index, Value: v, Set: true}
		}
		break
	}
	return rules.Change{}
}

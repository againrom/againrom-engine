package modrt

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

type eventSpec struct {
	name        string
	kind        rules.EventKind
	calls       uint16
	steps       uint64
	fields      func(rules.Event) starlark.StringDict
	answer      func(starlark.Value) (int64, error)
	allowChange bool
	traceEvent  func(rules.Event, string, int32) string
	traceAnswer func(int64) string
}

var events = []eventSpec{
	{"on_experience", rules.Experience, 64, 512, experienceFields, nil, false, experienceTrace, nil},
	{"on_attack_started", rules.AttackStarted, 64, 512, startedFields, nil, false, attackTrace, nil},
	{"on_attack_finished", rules.AttackFinished, 128, 512, finishedFields, nil, false, finishedTrace, nil},
	{"on_damage", rules.Damage, 240, 512, damageFields, nil, false, damageTrace, nil},
	{"on_spell_hit", rules.SpellHit, 128, 512, spellHitFields, nil, false, spellHitTrace, nil},
	{"on_before_damage", rules.BeforeDamage, 4096, 512, beforeDamageFields, harmAnswer, false, beforeDamageTrace, harmTrace},
	{"on_kill", rules.Kill, 240, 1024, killFields, nil, false, attackTrace, nil},
	{"on_training", rules.Training, 32, 256, trainingFields, percentage, true, trainingTrace, percentageTrace},
	{"on_cast", rules.Casting, 1, 49152, castFields(false), castPair, true, castTrace, spellTrace},
	{"on_weapon", rules.Weapon, 4, 512, weaponFields, handSetNumber, true, weaponTrace, setTrace},
	{"on_walk_cast", rules.WalkCasting, 8, 8192, castFields(true), walkCastPair, true, castTrace, spellTrace},
	{"on_clear_path", rules.ClearingPath, 8, 1024, clearPathFields, clearPathAnswer, false, clearPathTrace, clearPathAnswerTrace},
	{"on_item_used", rules.ItemUsed, 64, 512, itemUsedFields, nil, false, itemUsedTrace, nil},
	{"on_gear_changed", rules.GearChanged, 64, 2048, gearChangedFields, nil, false, gearChangedTrace, nil},
	{"on_mission_started", rules.MissionStarted, 64, 4096, partyFields, nil, false, partyTrace, nil},
	{"on_mission_won", rules.MissionWon, 64, 4096, partyFields, nil, false, partyTrace, nil},
	{"on_second", rules.MissionSecond, 1, 16384, partyFields, nil, false, partyTrace, nil},
	{"on_between_missions", rules.BetweenMissions, 1, 4096, betweenFields, nil, false, betweenTrace, nil},
}

// chained reports that every mod's function runs, in load order. The others
// are questions: the last mod is asked first, and None passes one back.
func (s eventSpec) chained() bool { return s.answer == nil || s.kind == rules.BeforeDamage }

// input omits settings during source checks.
func (s eventSpec) input(e rules.Event, settings starlark.Value) starlark.StringDict {
	f := s.fields(e)
	if settings != nil {
		f["settings"] = settings
	}
	f["mission"] = starlark.MakeInt64(int64(e.Mission))
	f["time"] = starlark.MakeUint64(e.Tick / rules.ScriptSecond)
	f["state"] = starlark.None
	return f
}

func eventByName(name string) (eventSpec, bool) {
	for _, spec := range events {
		if name == spec.name {
			return spec, true
		}
	}
	return eventSpec{}, false
}

func clearPathFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"attacker": unitFields(e.Units, e.Hero), "target": unitFields(e.Units, e.Enemy),
		"fallen": unitFields(e.Units, e.Fallen), "ally": flagValue(e.Ally)}
}

func clearPathAnswer(v starlark.Value) (int64, error) {
	b, ok := v.(starlark.Bool)
	if !ok {
		return 0, errors.New(yesNoAnswer)
	}
	if b {
		return 1, nil
	}
	return 0, nil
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

func trainingFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"hero": unitFields(e.Units, e.Hero), "enemy": unitFields(e.Units, e.Enemy), "miss": flagValue(e.Miss), "amount": starlark.MakeInt64(e.Amount)}
}

func participant(from rules.UnitSource, u rules.Unit, absent bool) starlark.Value {
	if absent {
		return starlark.None
	}
	return unitFields(from, u)
}

func partyFields(e rules.Event) starlark.StringDict {
	if e.Party == nil {
		return starlark.StringDict{"party": starlark.None}
	}
	units := make([]starlark.Value, len(e.Party))
	for i, u := range e.Party {
		units[i] = unitFields(e.Units, u)
	}
	return starlark.StringDict{"party": starlark.NewList(units)}
}

func betweenFields(e rules.Event) starlark.StringDict {
	f := partyFields(e)
	f["next"] = starlark.None
	if e.Next != 0 {
		f["next"] = starlark.MakeInt64(int64(e.Next))
	}
	return f
}

func participants(e rules.Event, hero, enemy string) starlark.StringDict {
	f := partyFields(e)
	f[hero], f[enemy] = participant(e.Units, e.Hero, e.NoHero), participant(e.Units, e.Enemy, e.NoEnemy)
	f["skill"] = starlark.MakeInt64(int64(e.Skill))
	return f
}

func startedFields(e rules.Event) starlark.StringDict {
	return participants(e, "attacker", "target")
}

func killFields(e rules.Event) starlark.StringDict {
	f := startedFields(e)
	f["value"] = starlark.MakeInt64(e.Value)
	return f
}

func finishedFields(e rules.Event) starlark.StringDict {
	f := killFields(e)
	f["hit"] = flagValue(e.Hit)
	f["damage"] = starlark.MakeInt64(e.Damage)
	f["felled"] = flagValue(e.Felled)
	f["hit_worth"] = starlark.MakeInt64(e.HitWorth)
	return f
}

func damageFields(e rules.Event) starlark.StringDict {
	f := startedFields(e)
	f["damage"] = starlark.MakeInt64(e.Damage)
	f["cause"] = starlark.String(e.Cause)
	f["spell"] = textValue(e.Spell)
	f["felled"] = flagValue(e.Felled)
	return f
}

// beforeDamageFields leaves the party and the skill to lateFields.
func beforeDamageFields(e rules.Event) starlark.StringDict {
	f := damageFields(e)
	delete(f, "felled")
	f["rolled"] = starlark.MakeInt64(e.Rolled)
	return f
}

func harmAnswer(v starlark.Value) (int64, error) {
	if v == starlark.String("miss") {
		return rules.Missed, nil
	}
	i, ok := v.(starlark.Int)
	if !ok {
		return 0, errors.New(`return the harm as a whole number, "miss" or None`)
	}
	n, fits := i.Int64()
	if !fits {
		n = int64(i.Sign()) * math.MaxInt32
	}
	return rules.HarmAnswer(n), nil
}

// harmChain asks own after prior, with the harm prior left. A miss or no harm
// ends it.
func harmChain(prior, own func(rules.Event, bool) int64) func(rules.Event, bool) int64 {
	return func(e rules.Event, over bool) int64 {
		answer := prior(e, over)
		if over {
			return own(e, true)
		}
		if e.Damage, _ = rules.HarmLeft(answer, e.Damage); e.Damage <= 0 {
			return answer
		}
		if n := own(e, false); n != 0 {
			return n
		}
		return answer
	}
}

func spellHitFields(e rules.Event) starlark.StringDict {
	f := startedFields(e)
	f["spell"] = textValue(e.Spell)
	f["damage"] = starlark.MakeInt64(e.Damage)
	f["healed"] = starlark.MakeInt64(e.Healed)
	f["effect"] = textValue(e.Effect)
	return f
}

// itemUsedFields tells the thing the unit spent and the health it gave.
func itemUsedFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"unit": unitFields(e.Units, e.Hero), "item": itemUsedValue(e), "healed": starlark.MakeInt64(e.Healed)}
}

func itemUsedValue(e rules.Event) starlark.Value {
	return eventItem(e.Units, e.Item)
}

// eventItem is the thing a word names, or None for the empty word.
func eventItem(from rules.UnitSource, word string) starlark.Value {
	if word == "" {
		return starlark.None
	}
	page, _ := from.(modui.Units)
	return &itemValue{from: from, page: page, ref: rules.ItemRef{Word: word}}
}

// gearChangedFields tells the pieces the unit put on and took off.
func gearChangedFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"unit": unitFields(e.Units, e.Hero), "put_on": eventItems(e.Units, e.PutOn), "taken_off": eventItems(e.Units, e.TakenOff)}
}

func eventItems(from rules.UnitSource, words []string) starlark.Tuple {
	out := make(starlark.Tuple, len(words))
	for i, word := range words {
		out[i] = eventItem(from, word)
	}
	return out
}

func experienceFields(e rules.Event) starlark.StringDict {
	f := participants(e, "hero", "enemy")
	f["cause"] = starlark.String(e.Cause)
	f["amount"] = starlark.MakeInt64(e.Amount)
	f["value"] = starlark.MakeInt64(e.Value)
	f["worth"] = starlark.MakeInt64(e.Worth)
	return f
}

type experienceCall struct {
	admit  func(starlark.Value) (int32, error)
	event  starlark.Value
	fields starlark.StringDict
	now    rules.UnitSource
	start  rules.UnitSource
	// page, in a press, gives the units as they are after a gift.
	page         func() modui.Units
	give         func(rules.Recipient, int64, int32) ([]rules.Gain, error)
	current      func() []rules.Gain
	trace        func([]rules.Gain, int64)
	called, paid bool
}

func experienceSlot(skill starlark.Value) (int32, error) {
	var slot int32
	if skill != nil && (starlark.AsInt(skill, &slot) != nil || slot < 1 || slot > 5) {
		return 0, errors.New("expected skill in 1..5")
	}
	return slot, nil
}

func experienceMethod(t *starlark.Thread, b *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if err := callHere(t, b.Name()); err != nil {
		return nil, err
	}
	c := t.Local("experience").(*experienceCall)
	award := b.Name() == "current_action"
	var gains []rules.Gain
	if award {
		if len(a) != 1 || len(kw) != 0 || a[0] != c.event {
			return nil, errors.New("current_action: " + needsAward)
		}
		if c.called {
			return nil, errors.New("current_action may be called only once")
		}
		c.called = true
		gains = c.current()
	} else {
		var to, amount, skill starlark.Value
		if err := starlark.UnpackArgs(b.Name(), a, kw, "to", &to, "amount", &amount, "skill?", &skill); err != nil {
			return nil, err
		}
		var n int32
		if starlark.AsInt(amount, &n) != nil || n < 0 {
			return nil, errors.New("expected experience in 0..2147483647")
		}
		slot, err := c.admit(skill)
		if err != nil {
			return nil, err
		}
		var rec rules.Recipient
		switch {
		case to == starlark.None:
		case to == c.fields["party"]:
			rec.Party = true
		default:
			u, ok := to.(*unitRecord)
			if !ok {
				if c.page != nil {
					return nil, errors.New("give_experience: give experience to one hero at a time in a press")
				}
				return nil, errors.New("expected a unit or party")
			}
			rec.ID = u.unit.ID
		}
		if to != starlark.None && n > 0 && c.give != nil {
			gains, err = c.give(rec, int64(n), slot)
			if err != nil {
				return nil, err
			}
			c.paid = c.paid || len(gains) > 0
			if c.trace != nil {
				c.trace(gains, int64(n))
			}
		}
	}
	list := make([]starlark.Value, len(gains))
	var page modui.Units
	if c.page != nil && len(gains) > 0 {
		page = c.page()
	}
	for i, g := range gains {
		u := unitFields(c.now, g.Unit)
		if page != nil {
			u = &unitRecord{unit: g.Unit, from: page, page: page}
		}
		if source, ok := c.start.(stateSource); ok {
			source.UnitSource = u.from
			u.from = source
		}
		list[i] = record(starlark.StringDict{"unit": u, "amount": starlark.MakeInt64(g.Amount)})
	}
	return starlark.NewList(list), nil
}

type eventTexts struct {
	lines []rules.UnitText
}

func (x eventTexts) tell(e rules.Event) {
	if e.Texts != nil {
		*e.Texts = append(*e.Texts, x.lines...)
	}
}

// risingWords joins the parts of a rising text in lang.
func risingWords(parts starlark.Tuple, lang string) (string, error) {
	var words strings.Builder
	for _, part := range parts {
		var s string
		switch v := translated(part, lang).(type) {
		case starlark.String:
			s = string(v)
		case starlark.Int:
			s = v.String()
		default:
			return "", fmt.Errorf("ui.float_text draws texts and numbers, here %s", part.Type())
		}
		if len(s) > 128-words.Len() {
			return "", errors.New("text exceeds 32 characters")
		}
		words.WriteString(s)
	}
	s := words.String()
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 32 ||
		strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return "", errors.New("expected 1..32 printable characters")
	}
	return s, nil
}

func floatText(t *starlark.Thread, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if len(a) > 0 && a[0] == starlark.None {
		return starlark.None, nil
	}
	if callPlaceOf(t) == inMapPress {
		// The press goes on as an order: every machine shows the line at its step.
		if _, err := acting(t, "ui.float_text"); err != nil {
			return nil, err
		}
	}
	out := t.Local("eventTexts").(*eventTexts)
	if len(out.lines) >= 16 {
		return starlark.None, nil
	}
	if err := charge(t, len(a)+len(kw), 192); err != nil {
		return nil, err
	}
	if len(a) < 2 {
		return nil, errors.New("expected a unit and text")
	}
	u, ok := unitFromValue(a[0])
	if !ok {
		return nil, errors.New("expected a unit from the event")
	}
	// Both languages are checked, so every machine of a network game takes or
	// refuses the same call.
	lang, _ := t.Local("lang").(string)
	s, err := risingWords(a[1:], locale.Fallback)
	if err != nil {
		return nil, err
	}
	other, err := risingWords(a[1:], locale.Other(locale.Fallback))
	if err != nil {
		return nil, fmt.Errorf("%w, in the words for %s", err, locale.Other(locale.Fallback))
	}
	if lang == locale.Other(locale.Fallback) {
		s = other
	}
	label := rules.RisingText{Words: s, RGB: 0xffffff, AutoSide: true, Rise: 3}
	for _, pair := range kw {
		n, err := starlark.AsInt32(pair[1])
		if err != nil {
			return nil, err
		}
		switch pair[0] {
		case starlark.String("color"):
			if n < 0 || n > 0xffffff {
				return nil, errors.New("expected color in 0..0xffffff")
			}
			label.RGB = uint32(n)
		case starlark.String("side"):
			if n < -4 || n > 4 {
				return nil, errors.New("expected side in -4..4")
			}
			label.Drift, label.AutoSide = int(n), false
		case starlark.String("speed"):
			if n < 1 || n > 6 {
				return nil, errors.New("expected speed in 1..6")
			}
			label.Rise = int(n)
		default:
			return nil, errors.New("expected color, side or speed")
		}
	}
	out.lines = append(out.lines, rules.UnitText{Target: u.ID, Text: label})
	return starlark.None, nil
}

func castFields(walking bool) func(rules.Event) starlark.StringDict {
	return func(e rules.Event) starlark.StringDict {
		spells := make(starlark.Tuple, len(e.Spells))
		for i := range e.Spells {
			spells[i] = &spellValue{from: e.Units, spell: &e.Spells[i]}
		}
		// At rest lateFields makes attacks.
		return starlark.StringDict{"hero": unitFields(e.Units, e.Hero), "spells": spells,
			"heal_cost": starlark.MakeInt64(int64(e.HealCost)), "walking": flagValue(walking), "attacks": starlark.Tuple{}}
	}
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

// lateEvent is an event record with fields made when the script first reads
// them, so a script that does not ask spends nothing on them.
type lateEvent struct {
	fields *starlarkstruct.Struct
	// late makes the late field name and those that come with it, nil for a
	// field that stands in fields.
	late func(name string) (starlark.StringDict, error)
	made starlark.StringDict
}

func (v *lateEvent) String() string        { return v.fields.String() }
func (v *lateEvent) Type() string          { return v.fields.Type() }
func (v *lateEvent) Freeze()               { v.fields.Freeze() }
func (v *lateEvent) Truth() starlark.Bool  { return v.fields.Truth() }
func (v *lateEvent) Hash() (uint32, error) { return 0, errors.New("unhashable: event") }

func (v *lateEvent) AttrNames() []string { return v.fields.AttrNames() }

func (v *lateEvent) Attr(name string) (starlark.Value, error) {
	if f, ok := v.made[name]; ok {
		return f, nil
	}
	made, err := v.late(name)
	if err != nil {
		return nil, err
	}
	if made == nil {
		return v.fields.Attr(name)
	}
	made.Freeze()
	v.made = made
	return made[name], nil
}

// lateFields is what lateEvent.late makes for an event of kind, nil for a kind
// without such fields.
func lateFields(kind rules.EventKind, e rules.Event) func(string) (starlark.StringDict, error) {
	switch kind {
	case rules.Casting:
		return lateAttacks(e.Attacks)
	case rules.BeforeDamage:
		return lateSide(e)
	}
	return nil
}

func lateAttacks(list func() ([]rules.CastAttack, bool)) func(string) (starlark.StringDict, error) {
	return func(name string) (starlark.StringDict, error) {
		if name != "attacks" {
			return nil, nil
		}
		var offers []rules.CastAttack
		if list != nil {
			made, ok := list()
			if !ok {
				return nil, errForecastLimit
			}
			offers = made
		}
		out := make(starlark.Tuple, len(offers))
		for i, a := range offers {
			out[i] = attackFields(a)
		}
		return starlark.StringDict{"attacks": out}, nil
	}
}

func lateSide(e rules.Event) func(string) (starlark.StringDict, error) {
	return func(name string) (starlark.StringDict, error) {
		if name != "party" && name != "skill" {
			return nil, nil
		}
		if e.Side != nil {
			e.Party, e.Skill = e.Side()
		}
		f := partyFields(e)
		f["skill"] = starlark.MakeInt64(int64(e.Skill))
		return f, nil
	}
}

func walkCastPair(v starlark.Value) (int64, error) {
	if pick, ok := v.(starlark.Tuple); ok && len(pick) == 3 {
		return 0, errors.New("on_walk_cast helps friends: return (spell_id, target_id) without lead")
	}
	return castPair(v)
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
		"allowed": flagValue(s.Allowed), "reach": starlark.MakeInt(int(s.Reach)),
	})
}

func weaponFields(e rules.Event) starlark.StringDict {
	return starlark.StringDict{"hero": unitFields(e.Units, e.Hero), "enemy": unitFields(e.Units, e.Enemy), "distance": starlark.MakeInt64(int64(e.Distance)),
		"phase": starlark.String(e.WeaponPhase), "current": handSetFields(e.Held),
		"by_hand": flagValue(e.ByHand), "casting": flagValue(e.Casting), "first": handSetFields(e.Sets[0]), "second": handSetFields(e.Sets[1])}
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
	fn           *starlark.Function
	settings     *starlarkstruct.Struct
	live, memory []boundSetting
	lang         string
	print        *printing
	texts        *modTexts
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
			return false, mod.InMod(l.id, fmt.Errorf("%s:%d: %s must be a function", rel, max(1, l.script.declarations[name]), name))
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
		if len(l.script.pages) > 0 && name == "on_press" {
			press = fn
			continue
		}
		spec, known := eventByName(name)
		if !known {
			return false, at.Errorf("unknown event %s", name)
		}
		l.script.draw.events = append(l.script.draw.events, eventRoot{drawName{pos.Filename(), fn.Name()}, eventPlace(spec), spec.input(rules.Event{}, nil)})
		p := provider{eventSpec: spec, Source: at, fn: fn, settings: settings, lang: sh.lang, print: l.print, texts: l.script.draw.texts}
		if spec.chained() {
			sh.listeners = append(sh.listeners, p)
		} else {
			sh.questions = append(sh.questions, p)
		}
		found = true
	}
	if len(l.script.pages) > 0 {
		return found, l.bindPages(sh, settings, press)
	}
	if !found && g["init"] == nil {
		return false, mod.InMod(l.id, fmt.Errorf("%s:1: define an event or init", rel))
	}
	return found, nil
}

func experienceTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("%s hero %d enemy %d skill %d amount %d worth %d value %d -> %s",
		e.Cause, e.Hero.ID, e.Enemy.ID, e.Skill, e.Amount, e.Worth, e.Value, outcome)
}

func traceUnit(u rules.Unit, absent bool) string {
	if absent {
		return "None"
	}
	return fmt.Sprint(u.ID)
}

func attackDetails(e rules.Event) string {
	return fmt.Sprintf("attacker %s target %d skill %d value %d", traceUnit(e.Hero, e.NoHero), e.Enemy.ID, e.Skill, e.Value)
}

func traceWord(word string) string {
	if word == "" {
		return "None"
	}
	return word
}

func spellHitTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("attacker %s target %s skill %d spell %s damage %d healed %d effect %s -> %s",
		traceUnit(e.Hero, e.NoHero), traceUnit(e.Enemy, e.NoEnemy), e.Skill, traceWord(e.Spell), e.Damage, e.Healed, traceWord(e.Effect), outcome)
}

func itemUsedTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("unit %d item %s healed %d -> %s", e.Hero.ID, traceWord(e.Item), e.Healed, outcome)
}

func gearChangedTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("unit %d put_on %v taken_off %v -> %s", e.Hero.ID, e.PutOn, e.TakenOff, outcome)
}

func damageTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("attacker %s target %s skill %d damage %d cause %s spell %s felled %s -> %s",
		traceUnit(e.Hero, e.NoHero), traceUnit(e.Enemy, e.NoEnemy), e.Skill, e.Damage, e.Cause, traceWord(e.Spell), flagValue(e.Felled), outcome)
}

func beforeDamageTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("attacker %s target %d damage %d rolled %d cause %s spell %s -> %s",
		traceUnit(e.Hero, e.NoHero), e.Enemy.ID, e.Damage, e.Rolled, e.Cause, traceWord(e.Spell), outcome)
}

func harmTrace(answer int64) string {
	left, missed := rules.HarmLeft(answer, 0)
	if missed {
		return "miss"
	}
	return fmt.Sprint(left)
}

func attackTrace(e rules.Event, outcome string, _ int32) string {
	return attackDetails(e) + " -> " + outcome
}

func finishedTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("%s hit %s damage %d felled %s hit_worth %d -> %s",
		attackDetails(e), flagValue(e.Hit), e.Damage, flagValue(e.Felled), e.HitWorth, outcome)
}

func trainingTrace(e rules.Event, outcome string, gain int32) string {
	return fmt.Sprintf("hero %d enemy %d miss %s amount %d -> %s, XP %d",
		e.Hero.ID, e.Enemy.ID, flagValue(e.Miss).String(), e.Amount, outcome, gain)
}

func percentageTrace(answer int64) string { return fmt.Sprintf("%d%%", answer) }

func weaponTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("hero %d enemy %d distance %d -> %s", e.Hero.ID, e.Enemy.ID, e.Distance, outcome)
}

func setTrace(answer int64) string { return fmt.Sprintf("set %d", answer) }

func clearPathTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("attacker %d target %d fallen %d ally %t -> %s", e.Hero.ID, e.Enemy.ID, e.Fallen.ID, e.Ally, outcome)
}

func partyTrace(e rules.Event, outcome string, _ int32) string {
	ids := make([]uint32, len(e.Party))
	for i, u := range e.Party {
		ids[i] = u.ID
	}
	return fmt.Sprintf("party %d -> %s", ids, outcome)
}

func betweenTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("mission %d next %d %s", e.Mission, e.Next, partyTrace(e, outcome, 0))
}

func clearPathAnswerTrace(answer int64) string { return starlark.Bool(answer == 1).String() }

func castTrace(e rules.Event, outcome string, _ int32) string {
	return fmt.Sprintf("hero %d -> %s", e.Hero.ID, outcome)
}

func spellTrace(answer int64) string {
	spell, target, led := rules.SplitCast(answer)
	aim := ""
	if led {
		aim = " lead"
	}
	return fmt.Sprintf("spell %d target %d%s", spell, target, aim)
}

func (p provider) bind(opt Options, digest string, prior rules.Decision) rules.Decision {
	var seen sync.Map
	place := eventPlace(p.eventSpec)
	d := rules.Decision{Mod: p.Mod, Digest: digest, Calls: p.calls}
	if prior.Decide != nil {
		d.Mod = prior.Mod + "," + p.Mod
	}
	trace := func(e rules.Event, outcome string, gain int32) {
		if opt.Trace != nil {
			if p.answer == nil && e.SkillAtLimit {
				outcome += " (skill at its limit)"
			}
			opt.Trace(fmt.Sprintf("tick %d %s %s %s", e.Tick, p.Mod, p.name, p.traceEvent(e, outcome, gain)))
		}
	}
	if opt.Trace != nil && p.answer != nil {
		d.Trace = func(e rules.Event, answer int64, gain int32) {
			trace(e, p.traceAnswer(answer), gain)
		}
	}
	refuse := func(e rules.Event, reason, detail string) int64 {
		if p.answer != nil {
			trace(e, reason, 0)
		}
		if opt.Report != nil || reason == "call limit" && opt.Trace != nil {
			site, _, located := strings.Cut(detail, ": ")
			if !located {
				site = ""
			}
			if _, loaded := seen.LoadOrStore([2]string{reason, site}, true); !loaded {
				if reason == "call limit" && p.answer == nil && opt.Trace != nil {
					opt.Trace(fmt.Sprintf("tick %d %s %s: %s", e.Tick, p.Mod, p.name, detail))
				}
				if opt.Report != nil {
					opt.Report(fmt.Sprintf("%s/%s %s: %s", p.Mod, p.Position(), p.name, strings.Join(strings.Fields(detail), " ")))
				}
			}
		}
		return 0
	}
	d.Reject = func(e rules.Event, reason string) { refuse(e, reason, reason) }
	before := prior
	if p.answer != nil {
		prior.Decide = nil
	}
	// run also tells whether the function answered.
	run := func(e rules.Event, over bool) (int64, bool) {
		if prior.Decide != nil && (over || p.kind != rules.Experience) {
			prior.Decide(e, over)
		}
		if over {
			return refuse(e, "call limit", "call limit per tick exceeded"), false
		}
		// The function reads the units as they are at its start; what it is paid
		// it reads as it is then.
		seen := e
		if e.Units != nil {
			seen.Units = e.Units.Open()
			defer seen.Units.Close()
		}
		settings := withLive(p.settings, p.live, e.Read, e.Read != nil && !e.NoHero)
		var values starlark.Value = settings
		if p.answer == nil && len(settings.AttrNames()) == 0 {
			values = starlark.None
		}
		members, _ := seen.Units.(modui.Units)
		seen.Units = withMemory(seen.Units, p.memory)
		fields := p.input(seen, values)
		event := record(fields)
		var input starlark.HasAttrs = event
		if late := lateFields(p.kind, seen); late != nil {
			input = &lateEvent{fields: event, late: late}
		}
		if len(p.memory) > 0 {
			input = &eventState{HasAttrs: input, from: seen.Units}
		}
		input.Freeze()
		t := &starlark.Thread{Name: p.Mod}
		limitThread(t, p.steps)
		act := &action{Press: modui.Press{State: e.Act, Unavailable: "no running mission"}, event: true, store: e.Store, chance: e.Chance,
			live: p.live, memory: p.memory, fields: fields}
		t.SetLocal("place", place)
		t.SetLocal("action", act)
		t.SetLocal("lang", p.lang)
		t.SetLocal("texts", p.texts)
		t.SetLocal("items", seen.Units)
		t.SetLocal("eventTexts", &act.texts)
		p.print.run(t).inStep(uint64(e.Tick))
		call := act.experience(t, seen.Units)
		call.event, call.now, call.page, call.give = input, e.Units, nil, nil
		if e.Give != nil {
			call.give = func(to rules.Recipient, n int64, slot int32) ([]rules.Gain, error) { return e.Give(to, n, slot), nil }
		}
		if p.kind == rules.BetweenMissions {
			// The town changes a member it finds by his name.
			act.units = members
			call.give = func(to rules.Recipient, n int64, slot int32) ([]rules.Gain, error) {
				target := act.target(to.ID)
				target.Party = to.Party
				gains, err := e.Act.GiveExperience(target, n, slot)
				call.now = e.Act.Units()
				return gains, err
			}
		}
		call.trace = func(gains []rules.Gain, asked int64) {
			if opt.Trace != nil {
				for _, g := range gains {
					opt.Trace(fmt.Sprintf("tick %d %s %s payment receiver %d skill %d asked %d paid %d", e.Tick, p.Mod, p.name, g.Unit.ID, g.Skill, asked, g.Amount))
				}
			}
		}
		if p.kind == rules.Experience {
			call.current = func() []rules.Gain {
				if prior.Decide != nil {
					return runPrior(prior, e)
				}
				if e.Current == nil {
					return nil
				}
				gains := e.Current()
				call.trace(gains, e.Amount)
				return gains
			}
		}
		t.SetLocal("experience", call)
		v, err := starlark.Call(t, p.fn, starlark.Tuple{input}, nil)
		if p.answer == nil {
			failed := err != nil || v != starlark.None
			if failed && call.current != nil && !call.called && !call.paid {
				call.current()
			}
			if opt.Trace != nil && act.notice == "" {
				result := fmt.Sprintf("steps %d", t.Steps)
				if call.current != nil {
					result += fmt.Sprintf(" current_action %t", call.called)
				}
				if failed {
					result += " error"
				}
				trace(e, result, 0)
			}
		}
		if err != nil {
			detail := where(err)
			if act.notice != "" {
				if opt.Trace != nil {
					trace(e, detail, 0)
				}
				act.texts.tell(e)
				return 0, false
			}
			reason := "script error"
			if strings.Contains(detail, "too many steps") {
				reason = "step limit"
			}
			if strings.Contains(detail, forecastLimit) {
				reason = forecastLimit
			}
			return refuse(e, reason, detail), false
		}
		var write rules.Change
		if wrapper, changed := v.(*changedAnswer); changed {
			if r := callRules["change"].at[place]; r.kind != works {
				return refuse(e, "bad answer", r.line("change")), false
			}
			var fault string
			if write, fault = p.change(wrapper); fault != "" {
				return refuse(e, "bad change", fault), false
			}
			if e.Change == nil || e.Read == nil {
				return refuse(e, "bad change", "expected one declared live setting and an allowed value"), false
			}
			v = wrapper.answer
		} else if p.answer == nil && v != starlark.None {
			return refuse(e, "bad answer", p.name+" "+factAnswer), false
		}
		var n int64
		if v != starlark.None {
			n, err = p.answer(v)
			if err != nil {
				return refuse(e, "bad answer", err.Error()), false
			}
		}
		act.texts.tell(e)
		if v == starlark.None && e.Passed != nil && e.Texts != nil {
			*e.Passed = len(*e.Texts)
		}
		if write.Set {
			write.Next = e.Change.Next
			*e.Change = write
		}
		if p.answer == nil {
			return 0, false
		}
		if v == starlark.None {
			trace(e, "pass", 0)
		} else if (n == 0 || p.kind == rules.BeforeDamage) && opt.Trace != nil {
			trace(e, p.traceAnswer(n), 0)
		}
		return n, v != starlark.None
	}
	d.Decide = func(e rules.Event, over bool) int64 {
		n, _ := run(e, over)
		return n
	}
	switch {
	case p.kind == rules.BeforeDamage && before.Decide != nil:
		d.Decide = harmChain(before.Decide, d.Decide)
	case !p.chained():
		return askBefore(before, d, run)
	}
	return d
}

// askBefore asks d, the later mod, and passes the question back to before where
// it gave no answer. The answer, its trace and its refusal are those of the mod
// that gave it.
func askBefore(before, d rules.Decision, run func(rules.Event, bool) (int64, bool)) rules.Decision {
	place := strings.Count(d.Mod, ",") + 1
	d.Decide = func(e rules.Event, over bool) int64 {
		if e.By == nil {
			e.By = new(int)
		}
		n, answered := run(e, over)
		if answered {
			*e.By = place
			return n
		}
		if before.Decide == nil {
			return n
		}
		if e.Change != nil && e.Change.Set {
			passed := *e.Change
			*e.Change = rules.Change{Next: &passed}
		}
		return before.Decide(e, over)
	}
	if before.Decide == nil {
		return d
	}
	// of tells whose answer e is about: the earlier mods, this one, or all when
	// nobody gave it yet.
	of := func(e rules.Event) (theirs, own bool) {
		by := 0
		if e.By != nil {
			by = *e.By
		}
		return by != place, by == 0 || by == place
	}
	if trace := d.Trace; trace != nil {
		d.Trace = func(e rules.Event, answer int64, gain int32) {
			theirs, own := of(e)
			if theirs {
				before.Trace(e, answer, gain)
			}
			if own {
				trace(e, answer, gain)
			}
		}
	}
	reject := d.Reject
	d.Reject = func(e rules.Event, reason string) {
		theirs, own := of(e)
		if theirs {
			before.Reject(e, reason)
		}
		if own {
			reject(e, reason)
		}
	}
	return d
}

func runPrior(prior rules.Decision, e rules.Event) []rules.Gain {
	var paid []rules.Gain
	if give := e.Give; give != nil {
		e.Give = func(to rules.Recipient, n int64, slot int32) []rules.Gain {
			gains := give(to, n, slot)
			paid = append(paid, gains...)
			return gains
		}
	}
	if current := e.Current; current != nil {
		e.Current = func() []rules.Gain {
			gains := current()
			paid = append(paid, gains...)
			return gains
		}
	}
	prior.Decide(e, false)
	return paid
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
		if lookup != nil {
			f.ChoiceLabels = slices.Clone(s.Choices)
			for i, key := range s.Choices {
				if label, ok := lookup(key); ok {
					f.ChoiceLabels[i] = label
				}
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

func (sh *shared) liveOf(mod string, state bool) []boundSetting {
	var out []boundSetting
	for _, s := range sh.live {
		if s.Mod == mod && s.State == state {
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
		dict[s.Key] = s.scriptValue(v)
	}
	return record(dict)
}

func (p provider) change(a *changedAnswer) (rules.Change, string) {
	key, _ := starlark.AsString(a.key)
	s := settingNamed(p.live, key)
	if fault := (settingUse{key, a.value, -1}).fault("change", s); fault != "" {
		return rules.Change{}, fault
	}
	v, _ := s.value(a.value)
	return rules.Change{Field: s.index, Value: v, Set: true}, ""
}

func settingNamed(live []boundSetting, key string) *boundSetting {
	for i := range live {
		if live[i].Key == key {
			return &live[i]
		}
	}
	return nil
}

// settingUse is a call that names a live setting. A nil value and a negative
// count of labels are not known.
type settingUse struct {
	key    string
	value  starlark.Value
	labels int
}

// fault is reason behind the name of the call.
func (u settingUse) fault(call string, s *boundSetting) string {
	if why := u.reason(call, s); why != "" {
		return call + ": " + why
	}
	return ""
}

// reason says why call cannot use the setting; s is nil when none has the name.
func (u settingUse) reason(call string, s *boundSetting) string {
	if s == nil {
		return fmt.Sprintf("%q is no setting with a scope. Correct the name or give it a scope in %s", u.key, mod.SettingsName)
	}
	fits, takes := "ui.slider or ui.number", fmt.Sprintf("%d to %d", s.Min, s.Max)
	switch {
	case len(s.Choices) > 0:
		fits, takes = "ui.select or ui.radio", "one of "+strings.Join(s.Choices, ", ")
	case s.Boolean:
		fits, takes = "ui.check", "True or False"
	}
	icons := len(s.Choices)
	if s.Boolean {
		icons = 2
	}
	switch {
	case call != "change" && s.RuleOnly:
		return fmt.Sprintf("only rules change %q. Show it with ui.value", u.key)
	case call == "change" || call == "ui.set":
		if u.value != nil {
			if _, ok := s.value(u.value); !ok {
				return fmt.Sprintf("%q takes %s", u.key, takes)
			}
		}
	case call == "ui.button" && icons == 0:
		return fmt.Sprintf("%q is a number, and setting= takes a bool or a choice. Use %s", u.key, fits)
	case call == "ui.button":
		if u.labels >= 0 && u.labels != icons {
			return fmt.Sprintf("%q needs icon= with a list of %d icons", u.key, icons)
		}
	case !slices.Contains(strings.Split(fits, " or "), call):
		return fmt.Sprintf("wrong type of %q. Use %s", u.key, fits)
	case u.labels >= 0 && u.labels != len(s.Choices):
		return fmt.Sprintf("%q needs a list of %d labels", u.key, len(s.Choices))
	case call == "ui.radio" && len(s.Choices) > maxRadio:
		return fmt.Sprintf("at most %d choices, use ui.select", maxRadio)
	}
	return ""
}

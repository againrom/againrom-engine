package modrt

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"go.starlark.net/starlark"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

// cellSteps is what cell costs on a map of any size.
const cellSteps = 16

// mapWords are the shown texts of the refusals of the calls that act on a map.
var mapWords = map[string]string{"cell": "mods.act.cell", "owner": "mods.act.owner", "limit": "mods.act.limit", "diplomacy": "mods.act.diplomacy",
	"unit": "mods.act.unit", "hero": "mods.act.hero", "mission": "mods.act.mission"}

// mapRefusal is how a call that acts on a map stops, nil when it did its work.
func (a *action) mapRefusal(call, refused string, err error) error {
	switch {
	case errors.Is(err, rules.ErrNoMap):
		return a.decline("map", rules.Refusal{Word: "mods.act.map"})
	case err != nil:
		return fmt.Errorf("%s: %w", call, err)
	case refused != "":
		return a.decline(refused, rules.Refusal{Word: mapWords[refused]})
	}
	return nil
}

// lattice is a coordinate, off every map when it is too large to be one.
func lattice(n int64) int32 {
	if n < 0 || n > math.MaxInt16 {
		return -1
	}
	return int32(n)
}

func wholeNumber(call, name string, v starlark.Value) (int64, error) {
	n, ok := v.(starlark.Int)
	if ok {
		if i, fits := n.Int64(); fits {
			return i, nil
		}
	}
	return 0, fmt.Errorf("%s: %s needs a whole number", call, name)
}

// noEnemy is the plain word of a spawn_unit that found no player for its unit.
const noEnemy = "owner: the map has no computer player hostile to the party; name an owner"

// spawnUnit is spawn_unit: it answers with the unit it made.
func (a *action) spawnUnit(t *starlark.Thread, call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var name string
	var x, y int64
	var owner, tier starlark.Value = starlark.None, starlark.None
	if err := starlark.UnpackArgs(call, args, kw, "name", &name, "x", &x, "y", &y, "owner?", &owner, "tier?", &tier); err != nil {
		return nil, err
	}
	who, err := unitName(call, name, tier)
	if err != nil {
		return nil, err
	}
	var to rules.UnitOwnerChoice
	if owner != starlark.None {
		if to.Player, err = wholeNumber(call, "owner", owner); err != nil {
			return nil, err
		}
		to.Named = true
	}
	id, refused, err := a.State.SpawnUnit(who, lattice(x), lattice(y), to)
	if err == nil && refused == "owner" && !to.Named {
		return nil, a.decline(noEnemy, rules.Refusal{Word: mapWords[refused]})
	}
	if err := a.mapRefusal(call, refused, err); err != nil {
		return nil, err
	}
	from, _ := t.Local("items").(rules.UnitSource)
	made := unitFields(from, rules.Unit{ID: id})
	made.page, _ = from.(modui.Units)
	return made, nil
}

// removeUnit is remove_unit. A value that is no unit is refused as a unit that
// has gone is.
func (a *action) removeUnit(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var unit starlark.Value
	if err := starlark.UnpackArgs(call, args, kw, "unit", &unit); err != nil {
		return nil, err
	}
	refused, err := "unit", error(nil)
	if u, ok := unitFromValue(unit); ok {
		refused, err = a.State.RemoveUnit(a.target(u.ID))
	}
	if err := a.mapRefusal(call, refused, err); err != nil {
		return nil, err
	}
	return starlark.None, nil
}

// mostHarm is the most health one deal_damage takes, as much as a unit can have.
const mostHarm = math.MaxInt16

// dealDamage is deal_damage: it answers with the health taken.
func (a *action) dealDamage(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var unit, amount starlark.Value
	var source, kind starlark.Value = starlark.None, starlark.None
	if err := starlark.UnpackArgs(call, args, kw, "unit", &unit, "amount", &amount, "source?", &source, "kind?", &kind); err != nil {
		return nil, err
	}
	n, err := wholeNumber(call, "amount", amount)
	if err != nil {
		return nil, err
	}
	if n < 1 || n > mostHarm {
		return nil, outOfRange(call, "amount", 1, mostHarm)
	}
	harm := rules.Harm{Amount: n}
	if source != starlark.None {
		by, ok := unitFromValue(source)
		if !ok {
			return nil, fmt.Errorf("%s: source is a unit or None", call)
		}
		harm.By, harm.Sourced = a.target(by.ID), true
	}
	if kind != starlark.None {
		word, ok := starlark.AsString(kind)
		if !ok {
			return nil, fmt.Errorf("%s: kind is a word in quotes or None", call)
		}
		if harm.Kind, err = harmKind(word); err != nil {
			return nil, fmt.Errorf("%s: %w", call, err)
		}
	}
	taken, refused := int64(0), "unit"
	if u, ok := unitFromValue(unit); ok {
		taken, refused, err = a.State.DealDamage(a.target(u.ID), harm)
	}
	if err := a.mapRefusal(call, refused, err); err != nil {
		return nil, err
	}
	return starlark.MakeInt64(taken), nil
}

// mostPower is the greatest power cast_spell takes.
const mostPower = math.MaxUint8

// castWords are the texts of a refused cast_spell.
var castWords = map[string]string{"unit": "mods.act.unit", "cell": "mods.act.aim", "target": "mods.act.target", "limit": "mods.act.spells"}

// castSpell is cast_spell.
func (a *action) castSpell(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var source, target starlark.Value
	var power starlark.Value = starlark.None
	c := rules.SpellCast{}
	if err := starlark.UnpackArgs(call, args, kw, "source", &source, "spell", &c.Spell, "target", &target, "power?", &power); err != nil {
		return nil, err
	}
	if _, err := rules.ScriptSpell(c.Spell); err != nil {
		return nil, fmt.Errorf("%s: %w", call, err)
	}
	if power != starlark.None {
		n, err := wholeNumber(call, "power", power)
		if err != nil {
			return nil, err
		}
		if n < 1 || n > mostPower {
			return nil, outOfRange(call, "power", 1, mostPower)
		}
		c.Power = int32(n)
	}
	var err error
	if c.From, err = a.spellPlace(call, "source", source); err != nil {
		return nil, err
	}
	if c.At, err = a.spellPlace(call, "target", target); err != nil {
		return nil, err
	}
	refused, err := a.State.CastSpell(c)
	if err == nil && refused != "" {
		return nil, a.decline(refused, rules.Refusal{Word: castWords[refused]})
	}
	if err := a.mapRefusal(call, refused, err); err != nil {
		return nil, err
	}
	return starlark.None, nil
}

// orderWords are the texts of a refused order_unit.
var orderWords = map[string]string{"unit": "mods.act.unit", "owner": "mods.act.order_owner",
	"mission": "mods.act.order_mission", "target": "mods.act.order_target", "cell": "mods.act.aim"}

// orderFault names the fault of an order call: an unknown word, or a target
// missing or not one the order takes. aimed says the call names a target and
// cell says that target is a cell. It is empty when the call fits.
func orderFault(call, word string, aimed, cell bool) string {
	takesUnit, takesCell, ok := rules.OrderTarget(word)
	switch {
	case !ok:
		return fmt.Sprintf("%s: unknown order %q; the orders are %s", call, word, strings.Join(rules.OrderWords(), ", "))
	case !aimed && (takesUnit || takesCell):
		need := "a unit or a cell"
		if !takesCell {
			need = "a unit"
		}
		return fmt.Sprintf("%s: %s needs %s as its target", call, word, need)
	case aimed && !takesUnit && !takesCell:
		return fmt.Sprintf("%s: %s takes no target", call, word)
	case aimed && cell && !takesCell:
		return fmt.Sprintf("%s: %s needs a unit as its target", call, word)
	}
	return ""
}

// orderUnit is order_unit.
func (a *action) orderUnit(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var unit starlark.Value
	var target starlark.Value = starlark.None
	var word string
	if err := starlark.UnpackArgs(call, args, kw, "unit", &unit, "order", &word, "target?", &target); err != nil {
		return nil, err
	}
	o := rules.UnitOrder{Word: word, Aimed: target != starlark.None}
	cell := false
	if o.Aimed {
		if u, ok := unitFromValue(target); ok {
			o.At = rules.SpellPlace{Unit: a.target(u.ID), OnUnit: true}
		} else {
			_, cell = target.(starlark.Tuple)
		}
	}
	if fault := orderFault(call, word, o.Aimed, cell); fault != "" {
		return nil, errors.New(fault)
	}
	if o.Aimed && !o.At.OnUnit {
		at, err := cellOf(call, "target", target)
		if err != nil {
			return nil, err
		}
		o.At = rules.SpellPlace{X: at[0], Y: at[1]}
	}
	refused, err := "unit", error(nil)
	if u, ok := unitFromValue(unit); ok {
		refused, err = a.State.OrderUnit(a.target(u.ID), o)
	}
	if err == nil && refused != "" {
		return nil, a.decline(refused, rules.Refusal{Word: orderWords[refused]})
	}
	if err := a.mapRefusal(call, refused, err); err != nil {
		return nil, err
	}
	return starlark.None, nil
}

func (a *action) spellPlace(call, name string, v starlark.Value) (rules.SpellPlace, error) {
	if u, ok := unitFromValue(v); ok {
		return rules.SpellPlace{Unit: a.target(u.ID), OnUnit: true}, nil
	}
	at, err := cellOf(call, name, v)
	return rules.SpellPlace{X: at[0], Y: at[1]}, err
}

// cellOf is the cell a value (x, y) names, off every map for a number too large
// to be one.
func cellOf(call, name string, v starlark.Value) (at [2]int32, err error) {
	pair, ok := v.(starlark.Tuple)
	if !ok || len(pair) != 2 {
		return at, fmt.Errorf("%s: %s is a unit or a cell (x, y)", call, name)
	}
	for i := range at {
		n, err := wholeNumber(call, "a cell of "+name, pair[i])
		if err != nil {
			return at, err
		}
		at[i] = lattice(n)
	}
	return at, nil
}

// harmKind is the skill whose protection a kind of harm meets.
func harmKind(word string) (rules.Field, error) {
	field, err := skillField(word)
	if err != nil {
		return field, fmt.Errorf("unknown kind %q", word)
	}
	return field, nil
}

func unitName(call, name string, tier starlark.Value) (rules.UnitName, error) {
	who := rules.UnitName{Name: name}
	if tier != starlark.None {
		n, err := wholeNumber(call, "tier", tier)
		if err != nil {
			return who, err
		}
		if n < math.MinInt32 || n > math.MaxInt32 {
			return who, fmt.Errorf("%s: the unit %q has no tier %d", call, name, n)
		}
		who.Tier, who.Tiered = int32(n), true
	}
	return who, nil
}

// cellCall is cell: what the cell is to a unit now.
func cellCall(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var x, y int64
	var who starlark.Value = starlark.None
	if err := starlark.UnpackArgs(b.Name(), args, kw, "x", &x, "y", &y, "who?", &who); err != nil {
		return nil, err
	}
	ask := rules.CellAsk{X: lattice(x), Y: lattice(y)}
	switch v := who.(type) {
	case starlark.NoneType:
	case starlark.String:
		if v == "" {
			return nil, fmt.Errorf("%s: no unit is called %q", b.Name(), "")
		}
		ask.Name.Name = string(v)
	default:
		u, ok := unitFromValue(who)
		if !ok {
			return nil, fmt.Errorf("%s: who is a unit, a name or None", b.Name())
		}
		ask.Unit, ask.Standing = u.ID, true
	}
	if err := charge(t, cellSteps, 64); err != nil {
		return nil, err
	}
	state, err := rules.CellState{Hidden: true}, error(nil)
	switch from := t.Local("items").(type) {
	case nil:
		err = rules.ErrNoMap
	case rules.UnitSource:
		state, err = from.Cell(ask)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", b.Name(), err)
	}
	passable, free := starlark.Value(starlark.Bool(state.Passable)), starlark.Value(starlark.Bool(state.Free))
	if state.Hidden {
		passable, free = starlark.None, starlark.None
	}
	out := record(starlark.StringDict{"passable": passable, "free": free})
	out.Freeze()
	return out, nil
}

const (
	// unitsSteps is what get_units costs beside one step for each unit it gives.
	unitsSteps = 64
	farthest   = 255
)

// outOfRange is the fault of a number the call does not take, for the check and
// the game alike.
func outOfRange(call, name string, low, high int64) error {
	return fmt.Errorf("%s: %s takes %d to %d", call, name, low, high)
}

// unitsCall is get_units: the units near a unit or a cell, or all, as they are
// now. The one who presses a button finds only those he is shown.
func unitsCall(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	call := b.Name()
	if err := callHere(t, call); err != nil {
		return nil, err
	}
	var near, reach, owner starlark.Value = starlark.None, starlark.None, starlark.None
	if err := starlark.UnpackArgs(call, args, kw, "near?", &near, "reach?", &reach, "owner?", &owner); err != nil {
		return nil, err
	}
	ask, err := unitsAsk(call, near, reach, owner)
	if err != nil {
		return nil, err
	}
	if err := charge(t, unitsSteps, 0); err != nil {
		return nil, err
	}
	source, _ := t.Local("items").(rules.UnitSource)
	var ids []uint32
	if source == nil || callRules[call].at[callPlaceOf(t)].kind == declined {
		err = rules.ErrNoMap
	} else {
		ids, err = source.UnitsNear(ask)
	}
	if err != nil {
		if a, _ := t.Local("action").(*action); a != nil {
			return nil, a.mapRefusal(call, "", err)
		}
		return nil, fmt.Errorf("%s: %w", call, err)
	}
	if err := charge(t, len(ids), 80*len(ids)); err != nil {
		return nil, err
	}
	from, _ := t.Local("from").(rules.UnitSource)
	if from == nil {
		from = source
	}
	page, _ := source.(modui.Units)
	out := make(starlark.Tuple, len(ids))
	for i, id := range ids {
		u := unitFields(from, rules.Unit{ID: id})
		u.page = page
		out[i] = u
	}
	return out, nil
}

func unitsAsk(call string, near, reach, owner starlark.Value) (ask rules.UnitsAsk, err error) {
	switch v := near.(type) {
	case starlark.NoneType:
	case *unitRecord:
		ask.From, ask.Unit = rules.NearUnit, v.unit.ID
	default:
		at, err := cellOf(call, "near", near)
		if err != nil {
			return ask, err
		}
		ask.From, ask.X, ask.Y = rules.NearCell, at[0], at[1]
	}
	ask.Reach = farthest
	if reach != starlark.None {
		n, err := wholeNumber(call, "reach", reach)
		switch {
		case err != nil:
			return ask, err
		case n < 1 || n > farthest:
			return ask, outOfRange(call, "reach", 1, farthest)
		case ask.From == rules.NearNothing:
			return ask, fmt.Errorf("%s: reach needs near", call)
		}
		ask.Reach = uint8(n)
	}
	if owner != starlark.None {
		ask.Owned = true
		ask.Owner, err = wholeNumber(call, "owner", owner)
	}
	return ask, err
}

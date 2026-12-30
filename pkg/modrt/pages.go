package modrt

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
)

var pageCalls = []string{"entry", "hud", "window", "text", "heading", "value", "progress", "picture", "art", "list", "tabs", "page", "button", "tip", "open", "close", "check", "slider", "set", "reset", "row", "item", "hero", "spell", "field", "number", "select", "radio", "cycle", "kit", "swap", "take", "float_text", "room", "panel", "message"}

var pageArity = map[string]int{"tr": 2, "text": 1, "heading": 1, "value": 2, "progress": 3, "button": 2, "art": 1, "picture": 1, "list": 2, "open": 1, "close": 0, "tip": 2, "check": 1, "slider": 1, "set": 2, "reset": 0, "item": 1, "hero": 1, "spell": 1, "field": 2, "number": 1, "select": 2, "radio": 2, "cycle": 3, "kit": 1, "swap": 0, "take": 1}

// maxRadio is the most choices a radio group stands on one page.
const maxRadio, maxCells = 10, 256

var rowKinds = []string{"text", "heading", "value", "progress", "picture", "button", "check", "slider", "list", "item", "hero", "spell", "field", "number", "select", "radio", "cycle", "kit"}

type registration struct {
	entry         modui.Entry
	caption, hint starlark.Value
	fn            *starlark.Function
}

type pageToken struct {
	row          modui.Row
	count, cells int
	fn           *starlark.Function
}

// gearValue is one entry of v.items or v.book.
type gearValue struct {
	cell  modui.Cell
	spell bool
}

func (v *gearValue) String() string      { return "<" + v.Type() + ">" }
func (*gearValue) Freeze()               {}
func (*gearValue) Truth() starlark.Bool  { return true }
func (*gearValue) Hash() (uint32, error) { return 0, errors.New("unhashable UI value") }
func (v *gearValue) Type() string {
	if v.spell {
		return "spell"
	}
	return "item"
}

func (v *gearValue) AttrNames() []string {
	if v.spell {
		return []string{"id", "name"}
	}
	return []string{"count", "name", "worn"}
}

func (v *gearValue) Attr(name string) (starlark.Value, error) {
	switch {
	case name == "name":
		return starlark.String(v.cell.Name), nil
	case name == "id" && v.spell:
		return starlark.MakeInt(v.cell.ID), nil
	case name == "worn" && !v.spell:
		return starlark.MakeInt(v.cell.Slot), nil
	case name == "count" && !v.spell:
		if v.cell.Purse {
			return starlark.MakeInt64(v.cell.Balance), nil
		}
		return starlark.MakeUint64(uint64(max(v.cell.Count, 1))), nil
	}
	return nil, nil
}

func gearValues(cells []modui.Cell, spell bool) starlark.Tuple {
	out := make(starlark.Tuple, len(cells))
	for i := range cells {
		out[i] = &gearValue{cells[i], spell}
	}
	return out
}

func (v *pageToken) String() string      { return "<" + v.Type() + ">" }
func (v *pageToken) Type() string        { return "ui." + v.row.Kind }
func (*pageToken) Freeze()               {}
func (*pageToken) Truth() starlark.Bool  { return true }
func (*pageToken) Hash() (uint32, error) { return 0, errors.New("unhashable UI value") }

func pageLabel(v starlark.Value, lang string) (string, error) {
	if tok, ok := v.(*pageToken); ok && tok.row.Kind == "tr" {
		if lang == locale.Other(locale.Fallback) {
			return tok.row.Hint, nil
		}
		return tok.row.Label, nil
	}
	s, ok := starlark.AsString(v)
	if !ok || len(s) > 1024 || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 256 || strings.TrimSpace(s) == "" || strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return "", errors.New("expected a label of 1..256 characters")
	}
	return s, nil
}

func (s *scriptLimits) addPage(source, name string, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if s == nil || s.depth != 1 {
		return nil, errors.New("register in the main file at load")
	}
	var fill starlark.Value
	var r registration
	e := &r.entry
	e.Source = source
	if name == "hud" {
		if err := starlark.UnpackArgs(name, a, kw, "fill", &fill); err != nil {
			return nil, err
		}
		e.Place = "hud"
	} else {
		var hero starlark.Value = starlark.None
		var style, icon, replaces starlark.Value
		var at, town starlark.Value = starlark.None, starlark.None
		r.hint = starlark.None
		args := []any{"place", &e.Place, "caption", &r.caption, "fill", &fill, "hero?", &hero}
		if len(a) > 0 && a[0] == starlark.String("town") && (len(a) < 5 || a[4].Type() != "bool") {
			args = append(args, "at?", &at, "town?", &town, "tip?", &r.hint, "key?", &e.Key)
		} else {
			args = append(args, "key?", &e.Key, "tip?", &r.hint, "at?", &at, "town?", &town)
		}
		args = append(args, "style?", &style, "icon?", &icon, "replaces?", &replaces)
		if err := starlark.UnpackArgs(name, a, kw, args...); err != nil {
			return nil, err
		}
		if (icon != nil || replaces != nil) && e.Place != "portrait" {
			return nil, errors.New("icon and replaces need a portrait entry")
		}
		if style != nil {
			if e.Place != "town" {
				return nil, errors.New("style needs a town entry")
			}
			word, err := buttonStyle(style)
			if err != nil {
				return nil, err
			}
			e.Style = word
		}
		if (town != starlark.None || at != starlark.None) && e.Place != "town" {
			return nil, errors.New("at and town need a town entry")
		}
		if town != starlark.None {
			e.Town, _ = starlark.AsString(town)
			if !mod.ValidTownKey(e.Town) {
				return nil, errors.New("expected a town word")
			}
		}
		if at != starlark.None {
			pt, err := pagePoint(at)
			if err != nil || pt.X < 0 || pt.Y < 0 || pt.X > 640-80 || pt.Y > 480-36 {
				return nil, errors.New("entry outside 640x480")
			}
			e.At = &pt
		}
		switch e.Place {
		case "main", "settings":
			if hero != starlark.None || e.Key {
				return nil, fmt.Errorf("%s takes no hero or key", e.Place)
			}
		case "portrait":
			if hero != starlark.String("fighter") {
				return nil, errors.New("portrait needs hero=\"fighter\"")
			}
			e.Icon = "book"
			if icon != nil {
				e.Icon, _ = starlark.AsString(icon)
				if e.Icon != "book" && e.Icon != "weapons" {
					return nil, errors.New("portrait icon must be book or weapons")
				}
			}
			if replaces != nil {
				keys, err := s.replacedSettings(replaces)
				if err != nil {
					return nil, err
				}
				e.Replaces = keys
			}
		case "game", "panel", "hero", "inventory", "book":
		default:
			if !modui.IsTownPlace(e.Place) {
				return nil, fmt.Errorf("unknown place %q", e.Place)
			}
			if e.Key {
				return nil, fmt.Errorf("%s takes no key", e.Place)
			}
		}
		if hero != starlark.None {
			e.Hero, _ = starlark.AsString(hero)
			if e.Hero != "any" && e.Hero != "fighter" && e.Hero != "mage" {
				return nil, errors.New("expected any, fighter or mage")
			}
		}
	}
	r.fn, _ = fill.(*starlark.Function)
	if !requiredParams(r.fn, 1) {
		return nil, errors.New("fill needs one required positional parameter")
	}
	e.Name = r.fn.Name()
	n := 0
	for _, p := range s.pages {
		if p.entry.Place != "hud" {
			n++
		}
		reuse := p.fn == r.fn && (p.entry.Place != e.Place || p.entry.Town != e.Town) && e.Place != "hud" && p.entry.Place != "hud" &&
			(modui.IsTownPlace(p.entry.Place) || modui.IsTownPlace(e.Place))
		if p.entry.Name == e.Name && !reuse || e.Place == "hud" && p.entry.Place == "hud" {
			return nil, errors.New("duplicate fill or HUD")
		}
	}
	if e.Place != "hud" && n >= 16 {
		return nil, errors.New("at most 16 entries")
	}
	s.pages = append(s.pages, r)
	return starlark.None, nil
}

func (s *scriptLimits) replacedSettings(v starlark.Value) ([]string, error) {
	list, ok := v.(*starlark.List)
	if !ok || list.Len() > len(s.decl) {
		return nil, errors.New("replaces needs a list of distinct hero settings")
	}
	var keys []string
	for i := range list.Len() {
		key, _ := starlark.AsString(list.Index(i))
		hero := slices.ContainsFunc(s.decl, func(d mod.Setting) bool {
			return d.Scope == "hero" && d.Key == key
		})
		if !hero || slices.Contains(keys, key) {
			return nil, fmt.Errorf("replaces item %d must name a distinct hero setting of this mod", i+1)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

type pageContext struct {
	lang     string
	pictures map[string]*image.RGBA
	live     []boundSetting
	hero     bool
	portrait bool
	unit     uint32
	gear     *modui.Gear
}

const badPress = "on_press needs a function name with one required argument or ui.close"
const noPress = "button needs on_press= or a common on_press(p)"

func attachPress(r *modui.Row, value starlark.Value) error {
	switch fn := value.(type) {
	case *starlark.Function:
		if !requiredParams(fn, 1) {
			return errors.New(badPress)
		}
	case *starlark.Builtin:
		if fn.Name() != "close" {
			return errors.New(badPress)
		}
	default:
		return errors.New(badPress)
	}
	value.Freeze()
	r.OnPress = value
	return nil
}

func pageCall(t *starlark.Thread, b *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	name := b.Name()
	var act *action
	var err error
	if actingPageCall(name) {
		act, err = acting(t)
		if err != nil {
			return nil, err
		}
	}
	if name == "message" {
		var v starlark.Value
		if err := starlark.UnpackArgs(name, a, kw, "text", &v); err != nil {
			return nil, err
		}
		msg, err := pageLabel(v, act.lang)
		if err != nil {
			return nil, err
		}
		act.messages = append(act.messages, msg)
		return starlark.None, nil
	}
	if name == "float_text" {
		return floatText(t, a, kw)
	}
	if name == "entry" || name == "hud" {
		s, _ := t.Local("pages").(*scriptLimits)
		return s.addPage(fmt.Sprint(t.CallFrame(1).Pos), name, a, kw)
	}
	ctx, _ := t.Local("view").(*pageContext)
	if ctx == nil && name != "tr" && name != "art" {
		return nil, errors.New("UI call outside a view")
	}
	if name == "cycle" && !ctx.portrait {
		return nil, errors.New("cycle needs a portrait entry")
	}
	if err := charge(t, len(a), 192+len(a)*192); err != nil {
		return nil, err
	}
	tok := &pageToken{count: 1}
	r := &tok.row
	r.Kind = name
	n, fixed := pageArity[name]
	var commands starlark.Tuple
	var handler starlark.Value
	switch name {
	case "room":
		if commands, err = ctx.roomArgs(r, kw); err != nil {
			return nil, err
		}
	case "button":
		if len(a) > 5 {
			return nil, errors.New(badPress)
		}
		var id, label, style starlark.Value
		var line, tip starlark.Value = starlark.None, starlark.None
		if err = starlark.UnpackArgs(name, a, kw, "id", &id, "label", &label, "line?", &line, "tip?", &tip, "style?", &style, "on_press?", &handler); err != nil {
			return nil, err
		}
		if style != nil {
			if r.Style, err = buttonStyle(style); err != nil {
				return nil, err
			}
		}
		a = starlark.Tuple{id, label}
		if line != starlark.None {
			if r.Line, err = buttonLabel(line, ctx.lang); err != nil {
				return nil, err
			}
		}
		if tip != starlark.None {
			if r.Hint, err = pageLabel(tip, ctx.lang); err != nil {
				return nil, err
			}
		}
	default:
		if len(kw) > 0 {
			var v starlark.Value = starlark.None
			names := []any{"tip?", &v}
			if name == "list" {
				r.Max = 4
				names = append(names, "rows?", &r.Max, "on_press?", &handler)
			}
			if !takesHint(name) || starlark.UnpackArgs(name, nil, kw, names...) != nil || name == "list" && (r.Max < 1 || r.Max > 12) {
				return nil, fmt.Errorf("%s: wrong arguments", name)
			}
			if v != starlark.None {
				if r.Hint, err = pageLabel(v, ctx.lang); err != nil {
					return nil, err
				}
			}
		}
	}
	if handler != nil {
		if err := attachPress(r, handler); err != nil {
			return nil, err
		}
	}
	if fixed && len(a) != n || !fixed && (len(a) < 1 && name != "room" || len(a) > maxCells+2 || name == "panel" && len(a) < 2) {
		return nil, fmt.Errorf("%s: wrong arguments", name)
	}
	switch name {
	case "room":
	case "panel":
		pt, e1 := pagePoint(a[0])
		size, e2 := pagePoint(a[1])
		if e1 != nil || e2 != nil || size.X < 108 || size.Y < 108 || pt.X < 0 || pt.Y < 0 || pt.X > 464-size.X || pt.Y > 480-size.Y {
			return nil, errors.New("panel needs at least 108x108 inside 464x480")
		}
		r.Rect = image.Rectangle{Min: pt, Max: pt.Add(size)}
	case "tr":
		if r.Label, err = pageLabel(a[0], locale.Fallback); err == nil {
			r.Hint, err = pageLabel(a[1], locale.Other(locale.Fallback))
		}
	case "art":
		r.ID, err = pageLabel(a[0], "")
	case "picture":
		r.Picture, err = ctx.picture(a[0])
	case "tip":
		child, ok := a[0].(*pageToken)
		if !ok || !takesHint(child.row.Kind) {
			return nil, errors.New("expected a row")
		}
		if child.row.Hint != "" {
			return nil, errors.New(duplicateTip)
		}
		*tok = *child
		r.Hint, err = pageLabel(a[1], ctx.lang)
	case "open":
		tok.fn, _ = a[0].(*starlark.Function)
		if tok.fn == nil {
			return nil, errors.New("expected a fill function")
		}
	case "close", "reset", "swap":
	case "kit", "take":
		n, ferr := starlark.AsInt32(a[0])
		if ferr != nil || n < 1 || n > 2 {
			return nil, fmt.Errorf("%s: expected set 1 or 2", name)
		}
		if name == "kit" && !ctx.hero {
			return nil, errors.New("kit needs an entry with hero")
		}
		r.Value = n
	case "item", "spell":
		g, ok := a[0].(*gearValue)
		if !ok || g.spell != (name == "spell") {
			return nil, fmt.Errorf("%s: expected an entry of v.%s", name, map[string]string{"item": "items", "spell": "book"}[name])
		}
		r.Cells, tok.count, tok.cells = []modui.Cell{g.cell}, 0, 1
	case "hero":
		u, ok := unitFromValue(a[0])
		if !ok || !ctx.hero || u.ID != ctx.unit {
			return nil, errors.New("hero: expected v.hero of an entry with hero")
		}
		if ctx.gear != nil {
			r.Picture = ctx.gear.Figure
		}
	case "field":
		id, ok := starlark.AsString(a[0])
		if !ok || len(id) > 64 || len(id) == 0 {
			return nil, errors.New("expected a short control ID")
		}
		r.ID = id
		r.Label, err = pageLabel(a[1], ctx.lang)
	case "check", "slider", "set", "number", "select", "radio", "cycle":
		key, _ := starlark.AsString(a[0])
		i := slices.IndexFunc(ctx.live, func(s boundSetting) bool { return s.Key == key })
		if i < 0 {
			return nil, fmt.Errorf("%s: %q is no setting with a scope", name, key)
		}
		s := ctx.live[i]
		if s.RuleOnly {
			return nil, fmt.Errorf("%s: only rules change %q", name, key)
		}
		if s.Hero && !ctx.hero {
			return nil, fmt.Errorf("%s: %q needs an entry with hero", name, key)
		}
		r.ID = key
		if name == "set" {
			n, ok := s.value(a[1])
			if !ok {
				return nil, fmt.Errorf("set: a value %q does not take", key)
			}
			r.Value = int(n)
			break
		}
		r.Label, r.Value, r.Min, r.Max = s.Label, int(s.Default), int(s.Min), int(s.Max)
		if name == "cycle" {
			r.Label, err = pageLabel(a[1], ctx.lang)
			if err == nil {
				err = cycleOptions(t, r, s, a[2], ctx.lang)
			}
			break
		}
		choice := name == "select" || name == "radio"
		if len(s.Choices) > 0 != choice || s.Boolean != (name == "check") {
			return nil, fmt.Errorf("%s: wrong type of %q", name, key)
		}
		if !choice {
			break
		}
		list, ok := a[1].(*starlark.List)
		if !ok || list.Len() != len(s.Choices) {
			return nil, fmt.Errorf("%s: expected a list of %d labels", name, len(s.Choices))
		}
		if name == "radio" && len(s.Choices) > maxRadio {
			return nil, fmt.Errorf("radio: at most %d choices, use select", maxRadio)
		}
		if err := charge(t, list.Len(), list.Len()*16); err != nil {
			return nil, err
		}
		for i := 0; i < list.Len(); i++ {
			label, err := pageLabel(list.Index(i), ctx.lang)
			if err != nil {
				return nil, err
			}
			r.Labels = append(r.Labels, label)
		}
	case "button", "list", "tabs":
		id, ok := starlark.AsString(a[0])
		if !ok || len(id) > 64 || len(id) == 0 {
			return nil, errors.New("expected a short control ID")
		}
		r.ID = id
		switch name {
		case "button":
			r.Label, err = buttonLabel(a[1], ctx.lang)
		case "list":
			list, ok := a[1].(*starlark.List)
			if !ok || list.Len() > 256 {
				return nil, errors.New("expected a list of up to 256 labels")
			}
			if err := charge(t, list.Len(), list.Len()*16); err != nil {
				return nil, err
			}
			for i := 0; i < list.Len(); i++ {
				item := list.Index(i)
				if pair, ok := item.(starlark.Tuple); ok && len(pair) == 2 {
					if r.Values == nil {
						if err := charge(t, 0, list.Len()*16); err != nil {
							return nil, err
						}
						r.Values = make([]string, list.Len())
					}
					if r.Values[i], err = buttonLabel(pair[1], ctx.lang); err != nil {
						return nil, err
					}
					item = pair[0]
				}
				label, err := pageLabel(item, ctx.lang)
				if err != nil {
					return nil, err
				}
				r.Labels = append(r.Labels, label)
			}
		case "tabs":
			if len(a) < 2 {
				return nil, errors.New("expected a tab page")
			}
		}
	case "row":
	default:
		r.Label, err = pageLabel(a[0], ctx.lang)
		if name == "value" {
			if !scalar(a[1]) {
				return nil, errors.New("expected a scalar value")
			}
			value, ok := starlark.AsString(a[1])
			if !ok {
				value = a[1].String()
			}
			if err == nil {
				value, err = pageLabel(starlark.String(value), ctx.lang)
			}
			r.Labels = []string{value}
		}
		if name == "progress" {
			value, e1 := starlark.AsInt32(a[1])
			limit, e2 := starlark.AsInt32(a[2])
			if e1 != nil || e2 != nil || limit <= 0 {
				return nil, errors.New("expected progress and positive maximum")
			}
			r.Value, r.Max = int(min(max(value, 0), limit)), int(limit)
		}
	}
	if err != nil {
		return nil, err
	}
	if !fixed {
		args := a
		switch name {
		case "panel":
			tok.count = 0
			args = a[2:]
		case "window":
			tok.count = 0
			args = a[1:]
		case "row", "room":
			tok.count = 0
		default:
			args = a[1:]
		}
		children, err := pageChildren(t, args)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if name == "tabs" && len(children) == 0 {
			return nil, errors.New("expected a tab page")
		}
		panels := len(children)
		if name == "room" && panels > 8 {
			return nil, errors.New("at most 8 panels")
		}
		for i, v := range append(children, commands...) {
			child, ok := v.(*pageToken)
			if !ok || i < panels && !pageChild(name, child.row.Kind) || i >= panels && child.row.Kind != "button" {
				return nil, fmt.Errorf("%s: invalid child", name)
			}
			tok.count += child.count
			tok.cells += child.cells
			if tok.count > 64 {
				return nil, errors.New("at most 64 controls")
			}
			if tok.cells > maxCells {
				return nil, fmt.Errorf("at most %d cells", maxCells)
			}
			r.Children = append(r.Children, child.row)
		}
	}
	if act != nil {
		act.answers = append(act.answers, tok)
	}
	return tok, nil
}

func cycleOptions(t *starlark.Thread, r *modui.Row, setting boundSetting, options starlark.Value, lang string) error {
	list, ok := options.(*starlark.List)
	if !ok || list.Len() < 2 || list.Len() > 32 {
		return errors.New("cycle: expected a list of 2..32 pairs")
	}
	if err := charge(t, list.Len(), list.Len()*24); err != nil {
		return err
	}
	r.Cycle = make([]int, list.Len())
	r.Labels = make([]string, list.Len())
	for i := range list.Len() {
		pair, ok := list.Index(i).(starlark.Tuple)
		if !ok || len(pair) != 2 {
			return errors.New("cycle: expected a (value, label) pair")
		}
		value, ok := setting.value(pair[0])
		if !ok || slices.Contains(r.Cycle[:i], int(value)) {
			return fmt.Errorf("cycle: invalid or repeated value for %q", setting.Key)
		}
		label, err := pageLabel(pair[1], lang)
		if err != nil {
			return err
		}
		r.Cycle[i], r.Labels[i] = int(value), label
	}
	return nil
}

func checkPortraitRows(rows []modui.Row) error {
	if len(rows) > 0 && rows[0].Kind == "row" {
		kits := rows[0].Children
		if len(kits) != 2 || kits[0].Kind != "kit" || kits[0].Value != 1 || kits[1].Kind != "kit" || kits[1].Value != 2 {
			return errors.New("portrait: only ui.row(ui.kit(1), ui.kit(2)) may come first as a group")
		}
		rows = rows[1:]
	}
	if len(rows) > modui.MaxPortraitRows {
		return fmt.Errorf("portrait: at most %d rows", modui.MaxPortraitRows)
	}
	for _, r := range rows {
		switch r.Kind {
		case "button":
			if r.Line != "" || r.Style != "" {
				return errors.New("portrait: button takes no line or style")
			}
		case "cycle", "text", "heading", "value":
		case "row":
			return errors.New("portrait: a group must come first")
		default:
			return fmt.Errorf("portrait: unsupported control %q", r.Kind)
		}
	}
	return nil
}

// pageChildren takes a list of rows as its rows and None as no row: a script
// builds a variable number of rows with a comprehension.
func pageChildren(t *starlark.Thread, args starlark.Tuple) (starlark.Tuple, error) {
	var out starlark.Tuple
	for _, v := range args {
		if list, ok := v.(starlark.Indexable); ok && (v.Type() == "list" || v.Type() == "tuple") {
			for i := range list.Len() {
				if list.Index(i) != starlark.None {
					out = append(out, list.Index(i))
				}
			}
		} else if v != starlark.None {
			out = append(out, v)
		}
		if len(out) > maxCells+64 {
			return nil, errors.New("too many rows")
		}
	}
	return out, charge(t, len(out), len(out)*32)
}

// pageChild reports whether a row of kind child stands in the call name.
func pageChild(name, child string) bool {
	switch name {
	case "room":
		return child == "panel"
	case "tabs":
		return child == "page"
	case "row":
		return child == "row" || slices.Contains(rowKinds, child)
	}
	return child == "row" || child == "tabs" || slices.Contains(rowKinds, child)
}

// pageFault names one line: the one that failed, else the function's own.
func pageFault(mod string, at syntax.Position, name string, err error) error {
	if place, _, ok := strings.Cut(err.Error(), ": "); ok && strings.Contains(place, ".star:") {
		return fmt.Errorf("%s/%w", mod, err)
	}
	return fmt.Errorf("%s/%s %s: %w", mod, at, name, err)
}

func (l *loader) bindPages(sh *shared, settings *starlarkstruct.Struct, press *starlark.Function) error {
	ctx := &pageContext{lang: sh.lang, pictures: map[string]*image.RGBA{}}
	pixels := 0
	for _, reg := range sh.data.Documents.Registers {
		if reg.Mod != l.id {
			continue
		}
		for _, item := range reg.Entries {
			if item.PictureBytes == nil {
				continue
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(item.PictureBytes))
			if err != nil || cfg.Width > 1024 || cfg.Height > 1024 || pixels+cfg.Width*cfg.Height > 4<<20 {
				continue
			}
			pic, err := mod.DecodePNG(item.PictureBytes)
			if err != nil {
				continue
			}
			pixels += cfg.Width * cfg.Height
			img := image.NewRGBA(pic.Bounds())
			draw.Draw(img, img.Bounds(), pic, image.Point{}, draw.Src)
			ctx.pictures[fmt.Sprintf("%d.%d", reg.ID, item.ID)] = img
		}
	}
	l.script.draw.common = press != nil
	pages := l.script.pages
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].entry.Name < pages[j].entry.Name })
	for _, p := range pages {
		e := p.entry
		e.Mod = l.id
		if e.Place != "hud" {
			label, err := pageLabel(p.caption, ctx.lang)
			if err != nil {
				return fmt.Errorf("%s/%s: %w", l.id, p.fn.Position(), err)
			}
			e.Caption = label
			if p.hint != nil && p.hint != starlark.None {
				if e.Hint, err = pageLabel(p.hint, ctx.lang); err != nil {
					return fmt.Errorf("%s/%s: %w", l.id, p.fn.Position(), err)
				}
			}
		}
		call := func(view modui.View, fn starlark.Callable, id string, index int, act *action) (*pageToken, error) {
			var hero starlark.Value = starlark.None
			if view.HasHero {
				hero = pageHero(view.Snapshot)
			}
			local := starlark.NewDict(len(view.Local) + len(view.Texts))
			for _, key := range slices.Sorted(maps.Keys(view.Local)) {
				n := view.Local[key]
				if err := local.SetKey(starlark.String(key), starlark.MakeInt(n)); err != nil {
					return nil, err
				}
			}
			for _, key := range slices.Sorted(maps.Keys(view.Texts)) {
				if err := local.SetKey(starlark.String(key), starlark.String(view.Texts[key])); err != nil {
					return nil, err
				}
			}
			var read func(int32) int32
			if len(view.Live) > 0 {
				read = func(i int32) int32 { return view.Live[i] }
			}
			live := *ctx
			live.portrait = e.Place == "portrait"
			live.live, live.hero, live.unit, live.gear = sh.liveOf(e.Mod), view.HasHero, view.Hero.ID, view.Gear
			var gear modui.Gear
			if view.HasHero && view.Gear != nil {
				gear = *view.Gear
			}
			settings := withLive(settings, live.live, read, live.hero)
			input := record(starlark.StringDict{"gold": starlark.MakeInt64(view.Gold), "place": starlark.String(e.Place), "hero": hero, "kills": starlark.MakeUint64(uint64(view.Kills)), "settings": settings, "local": local, "items": gearValues(gear.Items, false), "book": gearValues(gear.Book, true)})
			if act != nil {
				var pos starlark.Value = starlark.None
				if index >= 0 {
					pos = starlark.MakeInt(index)
				}
				input = record(starlark.StringDict{"hero": hero, "view": input, "id": starlark.String(id), "index": pos})
			}
			input.Freeze()
			t := &starlark.Thread{Name: e.Mod}
			steps := uint64(32768)
			if e.Place == "hud" {
				steps = 2048
			}
			limitThread(t, steps)
			t.SetLocal("view", &live)
			if act != nil {
				t.SetLocal("action", act)
			}
			args := starlark.Tuple{input}
			if _, closeButton := fn.(*starlark.Builtin); closeButton {
				args = nil
			}
			v, err := starlark.Call(t, fn, args, nil)
			if err != nil {
				return nil, errors.New(where(err))
			}
			if v == starlark.None {
				return &pageToken{}, nil
			}
			tok, ok := v.(*pageToken)
			if !ok {
				return nil, errors.New("expected a UI result")
			}
			return tok, nil
		}
		e.Fill = func(v modui.View) (modui.Row, error) {
			tok, err := call(v, p.fn, "", -1, nil)
			if err == nil {
				if e.Place == "hud" {
					if tok.row.Hint == "" && slices.Contains([]string{"", "value", "text", "progress"}, tok.row.Kind) {
						return tok.row, nil
					}
					err = errors.New("expected a map line")
				} else if tok.row.Kind == "window" || tok.row.Kind == "room" && e.Place == "town" {
					err = checkPageIDs(tok.row, map[string]bool{})
					if err == nil && e.Place == "portrait" {
						err = checkPortraitRows(tok.row.Children)
					}
					if err == nil {
						return tok.row, nil
					}
				} else {
					err = errors.New("expected ui.window")
				}
			}
			return modui.Row{}, pageFault(e.Mod, p.fn.Position(), e.Name, err)
		}
		e.Press = func(v modui.View, row modui.Row, i int) (modui.Row, error) {
			fn, _ := row.OnPress.(starlark.Callable)
			if fn == nil && press != nil {
				fn = press
			}
			if fn == nil {
				if i >= 0 {
					return modui.Row{}, nil
				}
				return modui.Row{}, fmt.Errorf("%s/%s %q: %s", e.Mod, p.fn.Position(), row.ID, noPress)
			}
			act := &action{lang: ctx.lang}
			tok, err := call(v, fn, row.ID, i, act)
			result, fault := act.result(tok, pages, e.Place)
			if err == nil {
				err = fault
			}
			if err != nil {
				pos := p.fn.Position()
				if handler, ok := fn.(*starlark.Function); ok {
					pos = handler.Position()
				}
				return result, pageFault(e.Mod, pos, fn.Name(), err)
			}
			return result, nil
		}
		sh.views = append(sh.views, e)
	}
	return nil
}

func checkPageIDs(r modui.Row, ids map[string]bool) error {
	if r.ID != "" {
		if ids[r.ID] {
			return errors.New("duplicate control ID")
		}
		ids[r.ID] = true
	}
	for _, c := range r.Children {
		if err := checkPageIDs(c, ids); err != nil {
			return err
		}
	}
	return nil
}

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

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
)

var pageCalls = []string{"entry", "hud", "window", "text", "heading", "value", "progress", "picture", "art", "list", "tabs", "page", "button", "tip", "open", "close", "check", "slider", "set", "reset", "row", "item", "hero", "spell", "field", "number", "select", "radio", "kit", "swap", "take"}

var pageArity = map[string]int{"tr": 2, "text": 1, "heading": 1, "value": 2, "progress": 3, "button": 2, "art": 1, "picture": 1, "list": 2, "open": 1, "close": 0, "tip": 2, "check": 1, "slider": 1, "set": 2, "reset": 0, "item": 1, "hero": 1, "spell": 1, "field": 2, "number": 1, "select": 2, "radio": 2, "kit": 1, "swap": 0, "take": 1}

// maxRadio is the most choices a radio group stands on one page.
const maxRadio, maxCells = 10, 256

var rowKinds = []string{"text", "heading", "value", "progress", "picture", "button", "check", "slider", "list", "item", "hero", "spell", "field", "number", "select", "radio", "kit"}

type registration struct {
	entry   modui.Entry
	caption starlark.Value
	fn      *starlark.Function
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

func (s *scriptLimits) addPage(name string, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if s == nil || s.depth != 1 {
		return nil, errors.New("register in the main file at load")
	}
	var fill starlark.Value
	var r registration
	e := &r.entry
	if name == "hud" {
		if err := starlark.UnpackArgs(name, a, kw, "fill", &fill); err != nil {
			return nil, err
		}
		e.Place = "hud"
	} else {
		var hero starlark.Value = starlark.None
		if err := starlark.UnpackArgs(name, a, kw, "place", &e.Place, "caption", &r.caption, "fill", &fill, "hero?", &hero, "key?", &e.Key); err != nil {
			return nil, err
		}
		switch e.Place {
		case "main", "settings":
			if hero != starlark.None || e.Key {
				return nil, fmt.Errorf("%s takes no hero or key", e.Place)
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
		reuse := p.fn == r.fn && p.entry.Place != e.Place && e.Place != "hud" && p.entry.Place != "hud" &&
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

type pageContext struct {
	lang     string
	pictures map[string]*image.RGBA
	live     []boundSetting
	hero     bool
	unit     uint32
	gear     *modui.Gear
}

func pageCall(t *starlark.Thread, b *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	name := b.Name()
	if name == "entry" || name == "hud" {
		s, _ := t.Local("pages").(*scriptLimits)
		return s.addPage(name, a, kw)
	}
	ctx, _ := t.Local("view").(*pageContext)
	if ctx == nil && name != "tr" && name != "art" {
		return nil, errors.New("UI call outside a view")
	}
	if err := charge(t, len(a), 192+len(a)*192); err != nil {
		return nil, err
	}
	tok := &pageToken{count: 1}
	r := &tok.row
	r.Kind = name
	n, fixed := pageArity[name]
	if len(kw) > 0 || fixed && len(a) != n || !fixed && (len(a) < 1 || len(a) > maxCells+1) {
		return nil, fmt.Errorf("%s: wrong arguments", name)
	}
	var err error
	switch name {
	case "tr":
		if r.Label, err = pageLabel(a[0], locale.Fallback); err == nil {
			r.Hint, err = pageLabel(a[1], locale.Other(locale.Fallback))
		}
	case "art":
		r.ID, err = pageLabel(a[0], "")
	case "picture":
		art, ok := a[0].(*pageToken)
		if !ok || art.row.Kind != "art" {
			return nil, errors.New("expected ui.art")
		}
		r.Picture = ctx.pictures[art.row.ID]
		if r.Picture == nil {
			return nil, errors.New("unknown picture")
		}
	case "tip":
		child, ok := a[0].(*pageToken)
		if !ok || child.row.Kind == "tr" {
			return nil, errors.New("expected a row")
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
		u, ok := a[0].(*starlarkstruct.Struct)
		var id uint64
		if ok {
			if v, err := u.Attr("id"); err == nil {
				n, isInt := v.(starlark.Int)
				if isInt {
					id, ok = n.Uint64()
				} else {
					ok = false
				}
			} else {
				ok = false
			}
		}
		if !ok || !ctx.hero || id != uint64(ctx.unit) {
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
	case "check", "slider", "set", "number", "select", "radio":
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
		choice := name == "select" || name == "radio"
		if len(s.Choices) > 0 != choice || s.Boolean != (name == "check") {
			return nil, fmt.Errorf("%s: wrong type of %q", name, key)
		}
		r.Label, r.Value, r.Min, r.Max = s.Label, int(s.Default), int(s.Min), int(s.Max)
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
			r.Label, err = pageLabel(a[1], ctx.lang)
		case "list":
			list, ok := a[1].(*starlark.List)
			if !ok || list.Len() > 256 {
				return nil, errors.New("expected a list of up to 256 labels")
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
		if name == "window" || name == "row" {
			tok.count = 0
		}
		args := a[1:]
		if name == "row" {
			args = a
		}
		children, err := pageChildren(t, args)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if name == "tabs" && len(children) == 0 {
			return nil, errors.New("expected a tab page")
		}
		for _, v := range children {
			child, ok := v.(*pageToken)
			if !ok || !pageChild(name, child.row.Kind) {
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
	return tok, nil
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
	case "tabs":
		return child == "page"
	case "row":
		return child == "row" || slices.Contains(rowKinds, child)
	}
	return child == "row" || child == "tabs" || slices.Contains(rowKinds, child)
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
		}
		call := func(view modui.View, fn *starlark.Function, id string, index int) (*pageToken, error) {
			var hero starlark.Value = starlark.None
			if view.HasHero {
				hero = unitFields(view.Hero)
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
			live.live, live.hero, live.unit, live.gear = sh.liveOf(e.Mod), view.HasHero, view.Hero.ID, view.Gear
			var gear modui.Gear
			if view.HasHero && view.Gear != nil {
				gear = *view.Gear
			}
			settings := withLive(settings, live.live, read, live.hero)
			input := record(starlark.StringDict{"place": starlark.String(e.Place), "hero": hero, "kills": starlark.MakeUint64(uint64(view.Kills)), "settings": settings, "local": local, "items": gearValues(gear.Items, false), "book": gearValues(gear.Book, true)})
			if id != "" {
				var pos starlark.Value = starlark.None
				if index >= 0 {
					pos = starlark.MakeInt(index)
				}
				input = record(starlark.StringDict{"view": input, "id": starlark.String(id), "index": pos})
			}
			input.Freeze()
			t := &starlark.Thread{Name: e.Mod}
			steps := uint64(32768)
			if e.Place == "hud" {
				steps = 2048
			}
			limitThread(t, steps)
			t.SetLocal("view", &live)
			v, err := starlark.Call(t, fn, starlark.Tuple{input}, nil)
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
			tok, err := call(v, p.fn, "", -1)
			if err == nil {
				if e.Place == "hud" {
					if slices.Contains([]string{"", "value", "text", "progress"}, tok.row.Kind) {
						return tok.row, nil
					}
					err = errors.New("expected a map line")
				} else if tok.row.Kind == "window" {
					err = checkPageIDs(tok.row, map[string]bool{})
					if err == nil {
						return tok.row, nil
					}
				} else {
					err = errors.New("expected ui.window")
				}
			}
			return modui.Row{}, fmt.Errorf("%s/%s %s: %w", e.Mod, p.fn.Position(), e.Name, err)
		}
		if press == nil {
			e.Press = func(_ modui.View, id string, i int) (modui.Row, error) {
				if i >= 0 {
					return modui.Row{}, nil
				}
				return modui.Row{}, fmt.Errorf("%s/%s button %q needs on_press(p)", e.Mod, p.fn.Position(), id)
			}
		} else {
			e.Press = func(v modui.View, id string, i int) (modui.Row, error) {
				tok, err := call(v, press, id, i)
				if err == nil {
					switch tok.row.Kind {
					case "", "close", "set", "reset", "swap", "take":
						return tok.row, nil
					case "open":
						for _, dest := range pages {
							if dest.fn == tok.fn && dest.entry.Place == e.Place {
								return modui.Row{Kind: "open", ID: dest.entry.Name}, nil
							}
						}
					}
					err = errors.New("expected None, close, set, reset, swap, take or open in this place")
				}
				return modui.Row{}, fmt.Errorf("%s/%s on_press: %w", e.Mod, press.Position(), err)
			}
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

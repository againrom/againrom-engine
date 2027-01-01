package modrt

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"maps"
	"path"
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
	"againrom/pkg/rules"
)

// pageCalls are the calls of ui, the short forms among them.
var pageCalls = append([]string{"entry", "hud", "window", "text", "heading", "value", "progress", "picture", "art", "list", "tabs", "page", "button", "tip", "open", "close", "check", "slider", "set", "reset", "row", "item", "hero", "spell", "field", "number", "select", "radio", "kit", "swap", "take", "float_text", "room", "panel", "message"}, shortNames()...)

var pageArity = map[string]int{"tr": 2, "text": 1, "heading": 1, "value": 2, "progress": 3, "button": 2, "art": 1, "picture": 1, "list": 2, "open": 1, "close": 0, "tip": 2, "check": 1, "slider": 1, "set": 2, "reset": 0, "item": 1, "hero": 1, "spell": 1, "field": 2, "number": 1, "select": 2, "radio": 2, "kit": 1, "swap": 0, "take": 1}

// maxRadio is the most choices a radio group stands on one page.
const maxRadio, maxCells = 10, 256

var rowKinds = []string{"text", "heading", "value", "progress", "picture", "button", "check", "slider", "list", "item", "hero", "spell", "field", "number", "select", "radio", "kit"}

type registration struct {
	entry         modui.Entry
	caption, hint starlark.Value
	fn            *starlark.Function
}

type pageToken struct {
	row          modui.Row
	count, cells int
	// call is the call the author wrote for a small button.
	call string
}

func (v *pageToken) String() string      { return "<" + v.Type() + ">" }
func (v *pageToken) Type() string        { return "ui." + v.row.Kind }
func (*pageToken) Freeze()               {}
func (*pageToken) Truth() starlark.Bool  { return true }
func (*pageToken) Hash() (uint32, error) { return 0, errors.New("unhashable UI value") }

// translated is the words in lang of a text of tr; any other value is itself.
func translated(v starlark.Value, lang string) starlark.Value {
	tok, ok := v.(*pageToken)
	if !ok || tok.row.Kind != "tr" {
		return v
	}
	if lang == locale.Other(locale.Fallback) {
		return starlark.String(tok.row.Hint)
	}
	return starlark.String(tok.row.Label)
}

func pageLabel(v starlark.Value, lang string) (string, error) {
	v = translated(v, lang)
	s, ok := starlark.AsString(v)
	if !ok || len(s) > 1024 || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 256 || strings.TrimSpace(s) == "" || strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return "", errors.New("expected a label of 1..256 characters")
	}
	return s, nil
}

func (s *scriptLimits) addPage(source, name string, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if s == nil || s.depth != 1 {
		return nil, errors.New(lateEntry)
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
		var style starlark.Value
		var at, town starlark.Value = starlark.None, starlark.None
		r.hint = starlark.None
		args := []any{"place", &e.Place, "caption", &r.caption, "fill", &fill, "hero?", &hero}
		if len(a) > 0 && a[0] == starlark.String("town") && (len(a) < 5 || a[4].Type() != "bool") {
			args = append(args, "at?", &at, "town?", &town, "tip?", &r.hint, "key?", &e.Key)
		} else {
			args = append(args, "key?", &e.Key, "tip?", &r.hint, "at?", &at, "town?", &town)
		}
		args = append(args, "style?", &style)
		if err := starlark.UnpackArgs(name, a, kw, args...); err != nil {
			return nil, err
		}
		if style != nil {
			if e.Place != "town" {
				return nil, errors.New("style needs a town entry")
			}
			word, err := buttonStyle(style)
			if err != nil {
				return nil, err
			}
			if word == smallStyle {
				return nil, errors.New(entryNoSmall)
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
		case "game", "panel", "hero", "inventory", "book":
		case "portrait", "stats-top-left", "stats-top-right", "stats-bottom-left", "stats-bottom-right":
			if r.hint != starlark.None {
				return nil, fmt.Errorf("%s takes no tip=: give it to the button", e.Place)
			}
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

type pageContext struct {
	lang     string
	pictures map[string]*image.RGBA
	// buttons are the sizes of the pictures of small buttons by their path,
	// zero for one that cannot be read.
	buttons map[string]image.Point
	live    []boundSetting
	hero    bool
	unit    uint32
	gear    *modui.Gear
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
	call := "ui." + name
	if name == "tr" {
		call = name
	}
	if err := callHere(t, call); err != nil {
		return nil, err
	}
	if short, ok := shortForms[name]; ok {
		var err error
		if kw, err = short.arguments(a, kw); err != nil {
			return nil, fmt.Errorf("%s: %w", call, err)
		}
		name, a = short.call, nil
	}
	v, err := pageElement(t, name, call, a, kw)
	if name != "button" || !smallArgs(a, kw) {
		return v, err
	}
	if err != nil {
		if strings.HasPrefix(err.Error(), call+": ") {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", call, err)
	}
	v.(*pageToken).call = call
	return v, nil
}

// pageElement runs the call name of ui; call is how the author wrote it.
func pageElement(t *starlark.Thread, name, call string, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	// act stays nil for a call that draws: only an answer of the press is kept.
	var act *action
	var err error
	if callRules[call].acts == pageAction {
		act, err = acting(t, call)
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
	if err := charge(t, len(a), 192+len(a)*192); err != nil {
		return nil, err
	}
	tok := &pageToken{count: 1}
	r := &tok.row
	r.Kind = name
	if name == "tr" {
		return tok, translation(t, r, a, kw)
	}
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
		var id, label, style, icon, state, setting starlark.Value
		var line, tip, off starlark.Value = starlark.None, starlark.None, starlark.None
		if err = starlark.UnpackArgs(call, a, kw, "id", &id, "label", &label, "line?", &line, "tip?", &tip, "style?", &style, "on_press?", &handler,
			"icon?", &icon, "state?", &state, "setting?", &setting, "off?", &off); err != nil {
			return nil, err
		}
		if style != nil {
			if r.Style, err = buttonStyle(style); err != nil {
				return nil, err
			}
		}
		if err = ctx.faces(t, r, faceArgs{label, line, tip, icon, state, setting, handler != nil}); err != nil {
			return nil, err
		}
		if off != starlark.None {
			if r.Off, err = pageLabel(off, ctx.lang); err != nil {
				return nil, err
			}
		}
		a = starlark.Tuple{id, label}
		if line != starlark.None {
			if r.Line, err = buttonLabel(line, ctx.lang); err != nil {
				return nil, err
			}
		}
		if tip != starlark.None && len(r.Faces) == 0 {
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
	case "art":
		r.ID, err = pageLabel(a[0], "")
	case "picture":
		r.Picture, err = ctx.picture(a[0])
	case "tip":
		child, ok := a[0].(*pageToken)
		if !ok || !takesHint(child.row.Kind) {
			return nil, errors.New("expected a row")
		}
		if child.row.Hint != "" || slices.ContainsFunc(child.row.Faces, func(f modui.Face) bool { return f.Hint != "" }) {
			return nil, errors.New(duplicateTip)
		}
		*tok = *child
		r.Hint, err = pageLabel(a[1], ctx.lang)
	case "open":
		fn, _ := a[0].(*starlark.Function)
		if fn == nil {
			return nil, errors.New("expected a fill function")
		}
		r.ID = act.open(fn)
		if r.ID == "" {
			return nil, errors.New(invalidAnswer)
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
		var cell *modui.Cell
		switch v := a[0].(type) {
		case *itemValue:
			if name == "item" {
				if cell, err = ctx.cellOf(v); err != nil {
					return nil, err
				}
			}
		case *spellValue:
			if name == "spell" {
				cell = v.cell
			}
		}
		if cell == nil {
			return nil, fmt.Errorf("%s: expected an entry of v.%s", name, map[string]string{"item": "items", "spell": "book"}[name])
		}
		r.Cells, tok.count, tok.cells = []modui.Cell{*cell}, 0, 1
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
	case "check", "slider", "set", "number", "select", "radio":
		key, _ := starlark.AsString(a[0])
		s := settingNamed(ctx.live, key)
		use := settingUse{key: key, labels: -1}
		var list *starlark.List
		switch name {
		case "set":
			use.value = a[1]
		case "select", "radio":
			if list, _ = a[1].(*starlark.List); list != nil {
				use.labels = list.Len()
			} else {
				use.labels = 0
			}
		}
		if fault := use.fault(call, s); fault != "" {
			return nil, errors.New(fault)
		}
		if s.Hero && !ctx.hero {
			return nil, fmt.Errorf("%s: %q needs an entry with hero", call, key)
		}
		r.ID = key
		if name == "set" {
			n, _ := s.value(a[1])
			r.Value = int(n)
			break
		}
		r.Label, r.Value, r.Min, r.Max = s.Label, int(s.Default), int(s.Min), int(s.Max)
		if list == nil {
			break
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
			if len(r.Faces) == 0 {
				r.Label, err = buttonLabel(a[1], ctx.lang)
			}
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
				label, err := buttonLabel(item, ctx.lang)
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
			shown := translated(a[1], ctx.lang)
			if !scalar(shown) {
				return nil, fmt.Errorf("ui.value: draws a number or a text, here %s", a[1].Type())
			}
			value, ok := starlark.AsString(shown)
			if !ok {
				value = shown.String()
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
			if i >= panels && child.row.Style == smallStyle {
				return nil, fmt.Errorf("%s: %s", child.call, iconCommand)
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
	ctx := &pageContext{lang: sh.lang, pictures: map[string]*image.RGBA{}, buttons: map[string]image.Point{}}
	pixels := 0
	add := func(key string, data []byte) image.Point {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 1024 || cfg.Height > 1024 || pixels+cfg.Width*cfg.Height > 4<<20 {
			return image.Point{}
		}
		pic, err := mod.DecodePNG(data)
		if err != nil {
			return image.Point{}
		}
		pixels += cfg.Width * cfg.Height
		img := image.NewRGBA(pic.Bounds())
		draw.Draw(img, img.Bounds(), pic, image.Point{}, draw.Src)
		ctx.pictures[key] = img
		return img.Bounds().Size()
	}
	for _, reg := range sh.data.Documents.Registers {
		if reg.Mod != l.id {
			continue
		}
		for _, item := range reg.Entries {
			if item.PictureBytes != nil {
				add(fmt.Sprintf("%d.%d", reg.ID, item.ID), item.PictureBytes)
			}
		}
	}
	tree, err := mod.OpenTree(l.dir)
	if err != nil {
		return err
	}
	// The one folder is listed: a mod without it pays nothing.
	pictures, err := tree.ReadDir(mod.ButtonsFolder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return mod.InMod(l.id, err)
	}
	for _, file := range pictures {
		name := path.Join(mod.ButtonsFolder, file.Name())
		if file.IsDir() || !mod.ButtonPicture(name) {
			continue
		}
		data, _, err := tree.ReadInside(name)
		if err != nil {
			return mod.InMod(l.id, err)
		}
		ctx.buttons[name] = add(name, data)
	}
	l.script.draw.buttons = ctx.buttons
	if press != nil {
		l.script.draw.common = drawName{press.Position().Filename(), press.Name()}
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
			if p.hint != nil && p.hint != starlark.None {
				if e.Hint, err = pageLabel(p.hint, ctx.lang); err != nil {
					return fmt.Errorf("%s/%s: %w", l.id, p.fn.Position(), err)
				}
			}
		}
		call := func(view modui.View, fn starlark.Callable, id string, index int, act *action) (*pageToken, error) {
			units := view.Units
			if units == nil {
				units = sampleUnits{s: &view.Snapshot}
			}
			var reads *modui.Reads
			if act == nil {
				reads = &modui.Reads{Units: units}
				units = reads
			}
			if act != nil {
				// A press reads its own start; what its calls return is new.
				act.units = units
				if picture, ok := units.Open().(modui.Units); ok {
					units = picture
					defer picture.Close()
				}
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
			live.live, live.hero, live.unit, live.gear = sh.liveOf(e.Mod, false), view.HasHero, view.Hero.ID, view.Gear
			settings := withLive(settings, live.live, read, live.hero)
			memory := sh.liveOf(e.Mod, true)
			input := newView(&view, units, e.Place, settings, local, memory...)
			if act != nil {
				act.live, act.memory = live.live, memory
				if act.store == nil {
					act.store, _ = act.State.(rules.LiveStore)
				}
				if c, ok := act.State.(interface{ Chance(int32) (bool, bool) }); ok && act.chance == nil {
					act.chance = c.Chance
				}
				input = input.press(act, id, index)
			}
			input.Freeze()
			t := &starlark.Thread{Name: e.Mod}
			steps := uint64(32768)
			if e.Place == "hud" || modui.IsCorner(e.Place) && act == nil {
				steps = 2048
			}
			limitThread(t, steps)
			place := inDrawing
			if act != nil {
				place = pressPlace(e.Place)
			}
			t.SetLocal("place", place)
			t.SetLocal("lang", ctx.lang)
			t.SetLocal("texts", l.script.draw.texts)
			t.SetLocal("view", &live)
			printed := l.print.run(t)
			printed.draws, printed.holds = act == nil, act != nil && act.Order != nil
			defer func() {
				if act == nil || !act.sent {
					printed.told()
				}
			}()
			if view.Units == nil && view.SampleItems != nil {
				t.SetLocal("items", view.SampleItems)
			} else {
				t.SetLocal("items", units)
			}
			t.SetLocal("from", input.from)
			if act != nil {
				t.SetLocal("from", input.pressView.from)
				t.SetLocal("action", act)
				t.SetLocal("eventTexts", &act.texts)
				t.SetLocal("experience", act.experience(t, input.pressView.from))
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
				return &pageToken{row: modui.Row{Read: reads.Kept()}}, nil
			}
			if _, changed := v.(*changedAnswer); changed {
				return nil, errors.New(callRules["change"].at[place].line("change"))
			}
			// A map line may answer with its words alone.
			if words, ok := translated(v, ctx.lang).(starlark.String); ok && e.Place == "hud" {
				label, err := pageLabel(words, ctx.lang)
				if err != nil {
					return nil, err
				}
				return &pageToken{row: modui.Row{Kind: "text", Label: label, Read: reads.Kept()}}, nil
			}
			tok, ok := v.(*pageToken)
			if !ok {
				return nil, errors.New("expected a UI result")
			}
			tok.row.Read = reads.Kept()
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
				} else if modui.IsCorner(e.Place) {
					if tok.row.Kind == "" || tok.row.Kind == "button" && tok.row.Style == smallStyle {
						return tok.row, nil
					}
					err = errors.New(cornerFill(e.Place))
				} else if tok.row.Kind == "window" || tok.row.Kind == "room" && e.Place == "town" {
					err = checkPageIDs(tok.row, map[string]bool{})
					if err == nil {
						return tok.row, nil
					}
				} else {
					err = errors.New("expected ui.window")
				}
			}
			return modui.Row{}, pageFault(e.Mod, p.fn.Position(), e.Name, err)
		}
		open := func(here func(*modui.Entry) bool) func(*starlark.Function) string {
			return func(fn *starlark.Function) string {
				for _, dest := range pages {
					entry := dest.entry
					entry.Mod = e.Mod
					if dest.fn == fn && modui.Opens(e.Place, entry.Place) && (here == nil || here(&entry)) {
						return entry.Name
					}
				}
				return ""
			}
		}
		handlers := l.script.pressed(e.Place, p.fn)
		if len(handlers) > 0 {
			// At a step a page of the place opens whatever the player sees.
			sh.presses = append(sh.presses, pagePress{mod: e.Mod, page: e.Name, hero: e.Hero, lang: ctx.lang, handlers: handlers, open: open(nil), call: call})
		}
		e.Press = func(v modui.View, row modui.Row, i int, caller modui.Press) (modui.Row, error) {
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
			if pressPlace(e.Place) != inMapPress {
				caller.Order = nil
			}
			act := &action{Press: caller, lang: ctx.lang, open: open(caller.Here)}
			act.carry(handlers, fn, rules.PressOrder{Mod: e.Mod, Page: e.Name, ID: row.ID, Index: i, Local: v.Local, Texts: v.Texts})
			tok, err := call(v, fn, row.ID, i, act)
			if act.sent {
				*caller.Order = act.order
				return modui.Row{}, nil
			}
			result, fault := act.result(tok)
			if err == nil {
				err = fault
			}
			if err != nil {
				if act.notice != "" {
					result.Messages = append(result.Messages, act.notice)
					return result, nil
				}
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

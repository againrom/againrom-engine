package modrt

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

const (
	maxFaces     = 8
	buttonsPlace = mod.ButtonsFolder + "/<name>.png"
	smallStyle   = "small"
	iconAlone    = "state= and setting= stand on a small button with icon="
	iconNoSmall  = `icon= stands on a small button: write ui.icon, or add style="small"`
	smallNoIcon  = "a small button needs icon="
	iconNoLine   = "a small button takes no line="
	entryNoSmall = `ui.entry takes no style="small": a small button stands in a window or at the place "portrait"`
	settingAlone = "setting= changes the setting itself: leave out on_press= and state="
	manyIcons    = "several icons need state= or setting="
	stateIcons   = "state= needs icon= with a list of 2 to 8 icons"
	iconCommand  = "a small button cannot stand in commands= of a room"
	portraitFill = `the place "portrait" takes one small button (ui.icon) or None`
)

// lookCount says why a list of n labels or tips does not go with icons ones.
func lookCount(name string, n, icons int) string {
	if n == icons {
		return ""
	}
	if icons == 1 {
		return name + "= takes a list only beside a list of icons"
	}
	return fmt.Sprintf("%s= needs one text, or a list of %d as icon= has", name, icons)
}

// buttonPicturePath reports a word of icon= that names a file, not an item.
func buttonPicturePath(word string) bool {
	return strings.HasPrefix(word, mod.AssetsFolder+"/") || strings.HasSuffix(strings.ToLower(word), ".png")
}

func buttonPictureFault(word string, size image.Point, held bool) string {
	switch {
	case !mod.ButtonPicture(word):
		return fmt.Sprintf("icon= takes a picture as %q, not %q", buttonsPlace, word)
	case !held:
		return fmt.Sprintf("the mod has no picture %q", word)
	case size == image.Point{}:
		return fmt.Sprintf("the picture %q cannot be read, or the pictures of the mod are too large", word)
	}
	return iconSize(size)
}

func iconSize(size image.Point) string {
	if size == image.Pt(modui.ButtonSide, modui.ButtonSide) {
		return ""
	}
	return fmt.Sprintf("the picture is %dx%d and a small button takes %dx%d", size.X, size.Y, modui.ButtonSide, modui.ButtonSide)
}

// absent is an argument left out or given as None.
func absent(v starlark.Value) bool { return v == nil || v == starlark.None }

// looks is v as the values of the states of a button, one for a value that is
// no list.
func looks(v starlark.Value) (out []starlark.Value, list bool) {
	if _, list = v.(*starlark.List); !list {
		if _, list = v.(starlark.Tuple); !list {
			return []starlark.Value{v}, false
		}
	}
	values := v.(starlark.Indexable)
	for i := range values.Len() {
		out = append(out, values.Index(i))
	}
	return out, true
}

type faceArgs struct {
	label, line, tip, icon, state, setting starlark.Value
	pressed                                bool
}

// smallArgs reports whether the arguments of a button, by place and by name,
// ask for a small one.
func smallArgs(a starlark.Tuple, kw []starlark.Tuple) bool {
	if len(a) > 4 && a[4] == starlark.String(smallStyle) {
		return true
	}
	return slices.ContainsFunc(kw, func(pair starlark.Tuple) bool {
		switch pair[0] {
		case starlark.String("style"):
			return pair[1] == starlark.String(smallStyle)
		case starlark.String("icon"), starlark.String("state"), starlark.String("setting"):
			return !absent(pair[1])
		}
		return false
	})
}

// faces gives the small button r its states with their icons, labels and
// hints, and what says which of them stands. Any other button has none.
func (ctx *pageContext) faces(t *starlark.Thread, r *modui.Row, a faceArgs) error {
	small, bound, several := r.Style == smallStyle, !absent(a.setting), !absent(a.state)
	switch {
	case !small && !absent(a.icon):
		return errors.New(iconNoSmall)
	case !small && (several || bound):
		return errors.New(iconAlone)
	case !small:
		return nil
	case absent(a.icon):
		return errors.New(smallNoIcon)
	case !absent(a.line):
		return errors.New(iconNoLine)
	case bound && (several || a.pressed):
		return errors.New(settingAlone)
	}
	icons, list := looks(a.icon)
	n := len(icons)
	if err := charge(t, n, n*256); err != nil {
		return err
	}
	switch {
	case bound:
		key, _ := starlark.AsString(a.setting)
		s := settingNamed(ctx.live, key)
		if why := (settingUse{key: key, labels: n}).reason("ui.button", s); why != "" {
			return errors.New(why)
		}
		if s.Hero && !ctx.hero {
			return fmt.Errorf("%q needs an entry with hero", key)
		}
		r.Setting, r.Value = key, int(s.Default)
	case several:
		if !list || n < 2 || n > maxFaces {
			return errors.New(stateIcons)
		}
		state, err := starlark.AsInt32(a.state)
		if b, ok := a.state.(starlark.Bool); ok {
			state, err = 0, nil
			if b {
				state = 1
			}
		}
		if err != nil {
			return errors.New("state= takes a whole number, True or False")
		}
		if state < 0 || state >= n {
			return fmt.Errorf("state %d is not one of 0 to %d", state, n-1)
		}
		r.Value = state
	case list:
		return errors.New(manyIcons)
	}
	r.Faces = make([]modui.Face, n)
	for i, icon := range icons {
		if err := ctx.faceIcon(t, &r.Faces[i], icon); err != nil {
			return err
		}
	}
	labels, err := ctx.lookTexts("label", a.label, n, buttonLabel)
	if err != nil {
		return err
	}
	tips := make([]string, n)
	if !absent(a.tip) {
		if tips, err = ctx.lookTexts("tip", a.tip, n, pageLabel); err != nil {
			return err
		}
	}
	for i := range r.Faces {
		r.Faces[i].Label, r.Faces[i].Hint = labels[i], tips[i]
	}
	r.Label = r.Faces[0].Label
	return nil
}

// lookTexts are the texts of n states: a list of them, or one for all.
func (ctx *pageContext) lookTexts(name string, v starlark.Value, n int, text func(starlark.Value, string) (string, error)) ([]string, error) {
	values, each := looks(v)
	if each {
		if fault := lookCount(name, len(values), n); fault != "" {
			return nil, errors.New(fault)
		}
	}
	out := make([]string, n)
	for i := range out {
		if !each && i > 0 {
			out[i] = out[0]
			continue
		}
		var err error
		if out[i], err = text(values[i], ctx.lang); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// faceIcon is the picture an icon of a small button names.
func (ctx *pageContext) faceIcon(t *starlark.Thread, f *modui.Face, icon starlark.Value) error {
	switch v := icon.(type) {
	case *itemValue:
		cell, err := ctx.cellOf(v)
		if err != nil {
			return err
		}
		f.Icon, f.Item = cell.Icon, true
		return nil
	case *pageToken:
		img, err := ctx.picture(v)
		if err != nil {
			return err
		}
		f.Icon = img
	case starlark.String:
		word := string(v)
		if !buttonPicturePath(word) {
			f.Item = true
			source, _ := t.Local("items").(modui.Units)
			if source == nil || source.Catalogue() == nil {
				return nil
			}
			found := source.Catalogue().FindItem(word, "", "")
			if found == "" {
				return fmt.Errorf("unknown item %q", word)
			}
			f.Icon = source.ItemCell(rules.ItemRef{Word: found}).Icon
			return nil
		}
		size, held := ctx.buttons[word]
		if fault := buttonPictureFault(word, size, held); fault != "" {
			return errors.New(fault)
		}
		f.Icon = ctx.pictures[word]
	default:
		return errors.New("icon= takes an item word, a picture of the mod, an item or ui.art")
	}
	if fault := iconSize(f.Icon.Bounds().Size()); fault != "" {
		return errors.New(fault)
	}
	return nil
}

// buttonCheck is what the check reads of icon= and the words beside it: the
// fault of the call, whether the button is small, and the setting it changes.
// The style is nil when none is given; one that is not known passes.
func (d *drawChecks) buttonCheck(x *syntax.CallExpr, call *drawCall, constants, values map[string]syntax.Expr, style syntax.Expr, known map[string]starlark.Value) {
	given := func(name string, position int) syntax.Expr {
		if v := elementArgument(x, name, position); v != nil && pageCallee(v) != "None" {
			return v
		}
		return nil
	}
	icon, state, setting := given("icon", -1), given("state", -1), given("setting", -1)
	word, told := "", style == nil
	if literalText(style) {
		word, told = style.(*syntax.Literal).Value.(string), true
	}
	told = told && !slices.ContainsFunc(x.Args, spreads)
	call.small, call.bound = icon != nil || state != nil || setting != nil || word == smallStyle, setting != nil
	call.maySmall = call.small || !told
	fault := func(text string) {
		if call.fault == "" {
			call.fault = text
		}
	}
	if icon == nil {
		if !told {
			return
		}
		if word == smallStyle {
			fault(smallNoIcon)
		} else if state != nil || setting != nil {
			fault(iconAlone)
		}
		return
	}
	if told && word != smallStyle {
		fault(iconNoSmall)
	}
	d.icons(call.written, icon, constants, values)
	n, listed := listLength(icon)
	if literalText(icon) {
		n = 1
	}
	if given("line", 2) != nil {
		fault(iconNoLine)
	}
	if setting != nil {
		if state != nil || elementArgument(x, "on_press", 5) != nil {
			fault(settingAlone)
		}
		if key, ok := starlark.AsString(writeLiteral(setting, known)); ok {
			call.setting = &settingUse{key: key, labels: n}
		}
	} else if listed && state == nil {
		fault(manyIcons)
	} else if state != nil && (listed && (n < 2 || n > maxFaces) || literalText(icon)) {
		fault(stateIcons)
	}
	for i, name := range []string{"label", "tip"} {
		if v := given(name, 1+2*i); v != nil {
			if texts, each := listLength(v); each && n > 0 {
				if text := lookCount(name, texts, n); text != "" {
					fault(text)
				}
			}
		}
	}
}

func literalText(x syntax.Expr) bool {
	lit, ok := x.(*syntax.Literal)
	return ok && lit.Token == syntax.STRING
}

// listLength is how many values a list written in place has, -1 when x is none.
func listLength(x syntax.Expr) (int, bool) {
	switch v := x.(type) {
	case *syntax.ParenExpr:
		return listLength(v.X)
	case *syntax.ListExpr:
		return len(v.List), true
	case *syntax.TupleExpr:
		return len(v.List), true
	}
	return -1, false
}

// icons keeps every text that icon= of a call can read, for the check of the
// words. It looks at an expression once, for all buttons.
func (d *drawChecks) icons(call string, x syntax.Expr, constants, values map[string]syntax.Expr) {
	if d.iconSeen[x] {
		return
	}
	if d.iconSeen == nil {
		d.iconSeen = map[syntax.Expr]bool{}
	}
	d.iconSeen[x] = true
	each := func(list ...syntax.Expr) {
		for _, v := range list {
			d.icons(call, v, constants, values)
		}
	}
	switch v := x.(type) {
	case *syntax.ParenExpr:
		each(v.X)
	case *syntax.ListExpr:
		each(v.List...)
	case *syntax.TupleExpr:
		each(v.List...)
	case *syntax.CondExpr:
		each(v.True, v.False)
	case *syntax.IndexExpr:
		if _, listed := listLength(v.X); listed {
			each(v.X)
		}
	case *syntax.Ident:
		if from, local := values[v.Name]; local {
			each(from)
		} else if from := constants[v.Name]; from != nil {
			each(from)
		}
	case *syntax.Literal:
		if word, ok := v.Value.(string); ok && v.Token == syntax.STRING {
			d.words = append(d.words, drawCall{name: "icon", pos: v.TokenPos, id: word, written: call})
		}
	}
}

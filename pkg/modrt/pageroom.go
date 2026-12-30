package modrt

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"go.starlark.net/starlark"

	"againrom/pkg/modui"
)

const outsideAction = "Drawing and loading change nothing. Call this from a function the game runs for an action, such as on_press."
const duplicateTip = "ui.tip and tip= on one element"

func actingPageCall(name string) bool {
	switch name {
	case "message", "close", "open", "set", "reset", "swap", "take":
		return true
	}
	return false
}

const invalidAnswer = "expected None, close, set, reset, swap, take or open in this place"

func (a *action) result(returned *pageToken) (modui.Row, error) {
	out := modui.Row{Messages: a.messages}
	for _, answer := range a.answers {
		out.Children = append(out.Children, answer.row)
	}
	if returned != nil && returned.row.Kind != "" && !slices.Contains(a.answers, returned) {
		return out, errors.New(invalidAnswer)
	}
	return out, nil
}

func takesHint(name string) bool {
	return name == "panel" || name == "row" || name == "tabs" || name == "page" || slices.Contains(rowKinds, name)
}

func buttonStyle(v starlark.Value) (string, error) {
	switch word, _ := starlark.AsString(v); word {
	case "button", "frame", "plate":
		return word, nil
	default:
		return "", fmt.Errorf("unknown button style %s", v)
	}
}

func buttonLabel(v starlark.Value, lang string) (string, error) {
	if n, ok := v.(starlark.Int); ok {
		v = starlark.String(n.String())
	}
	return pageLabel(v, lang)
}

func pagePoint(v starlark.Value) (image.Point, error) {
	pair, ok := v.(starlark.Tuple)
	if ok && len(pair) == 2 {
		x, xe := starlark.AsInt32(pair[0])
		y, ye := starlark.AsInt32(pair[1])
		if xe == nil && ye == nil {
			return image.Pt(x, y), nil
		}
	}
	return image.Point{}, errors.New("expected a pair of integers")
}

func (ctx *pageContext) picture(v starlark.Value) (*image.RGBA, error) {
	art, ok := v.(*pageToken)
	if !ok || art.row.Kind != "art" {
		return nil, errors.New("expected ui.art")
	}
	img := ctx.pictures[art.row.ID]
	if img == nil {
		return nil, errors.New("unknown picture")
	}
	return img, nil
}

func (ctx *pageContext) roomArgs(r *modui.Row, kw []starlark.Tuple) (starlark.Tuple, error) {
	var bg starlark.Value = starlark.None
	var commands starlark.Value = starlark.Tuple{}
	if err := starlark.UnpackArgs("room", nil, kw, "commands?", &commands, "background?", &bg, "pack?", &r.Pack, "book?", &r.Book); err != nil {
		return nil, err
	}
	if bg != starlark.None {
		img, err := ctx.picture(bg)
		if err != nil {
			return nil, err
		}
		if img.Bounds().Size() != image.Pt(464, 480) {
			return nil, errors.New("room background must be 464x480")
		}
		r.Picture = img
	}
	list, ok := commands.(starlark.Indexable)
	if !ok || commands.Type() != "list" && commands.Type() != "tuple" || list.Len() > 4 {
		return nil, errors.New("expected a list of at most 4 commands")
	}
	out := make(starlark.Tuple, list.Len())
	for i := range out {
		out[i] = list.Index(i)
	}
	return out, nil
}

func pageHero(s modui.Snapshot) *unitRecord {
	fields := unitAttributes(s.Hero)
	fields["mage"] = starlark.Bool(s.Mage)
	fields["max_mana"] = starlark.MakeInt64(int64(s.MaxMana))
	ratings := func(rows []modui.Rating, skill bool) starlark.Tuple {
		out := make(starlark.Tuple, len(rows))
		for i, r := range rows {
			d := starlark.StringDict{"id": starlark.String(r.ID), "name": starlark.String(r.Name), "limit": starlark.MakeInt64(int64(r.Limit))}
			n := starlark.MakeInt64(int64(r.Value))
			if skill {
				d["level"], d["school_price"] = n, starlark.MakeInt64(int64(r.Price))
			} else {
				d["value"] = n
			}
			out[i] = record(d)
		}
		return out
	}
	fields["stats"] = ratings(s.Stats[:], false)
	fields["skills"] = ratings(s.Skills[:], true)
	return &unitRecord{unit: s.Hero, Struct: record(fields)}
}

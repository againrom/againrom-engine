package modrt

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
)

// modTexts reads the strings of one mod in both languages, so that a script
// goes the same way whatever language a machine shows.
type modTexts struct {
	find [2]func(key string) (string, bool)
	err  error
}

var textLanguages = [2]string{locale.Fallback, locale.Other(locale.Fallback)}

// textsOf keeps a fault of the files for the call that needs them.
func textsOf(dir string) *modTexts {
	m := &modTexts{}
	for i, lang := range textLanguages {
		if m.find[i], m.err = mod.TextLookup(dir, lang); m.err != nil {
			break
		}
	}
	return m
}

// pair is the text of key in English and in the other language.
func (m *modTexts) pair(key string) (out [2]string, err error) {
	if m == nil {
		return out, errors.New("tr: there are no texts here")
	}
	if m.err != nil {
		return out, m.err
	}
	for i, find := range m.find {
		text, ok := find(key)
		if !ok {
			return out, fmt.Errorf("tr: no text has the key %q in %s or %s", key, mod.StringsFile(textLanguages[0]), mod.StringsFile(textLanguages[1]))
		}
		if _, err := pageLabel(starlark.String(text), ""); err != nil {
			return out, fmt.Errorf("tr: the text of %q: %w", key, err)
		}
		out[i] = text
	}
	return out, nil
}

// translation is tr: a key of the strings files or a text in each language,
// with whole numbers put where a text has their names in braces.
func translation(t *starlark.Thread, r *modui.Row, a starlark.Tuple, kw []starlark.Tuple) error {
	if len(a) != 1 && len(a) != 2 {
		return errors.New("tr: wrong arguments: write a key, or a text in English and one in Russian")
	}
	var texts [2]string
	var err error
	if len(a) == 1 {
		key, ok := starlark.AsString(a[0])
		if !ok {
			return errors.New("tr: expected the key of a text in quotes")
		}
		held, _ := t.Local("texts").(*modTexts)
		if texts, err = held.pair(key); err != nil {
			return err
		}
	} else {
		for i := range texts {
			if texts[i], err = pageLabel(a[i], textLanguages[i]); err != nil {
				return err
			}
		}
	}
	if len(kw) > 0 {
		if err := charge(t, len(kw), len(kw)*64); err != nil {
			return err
		}
		pairs := make([]string, 0, 2*len(kw))
		for _, pair := range kw {
			name := string(pair[0].(starlark.String))
			n, ok := pair[1].(starlark.Int)
			if !ok {
				return fmt.Errorf("tr: %s must be a whole number", name)
			}
			pairs = append(pairs, "{"+name+"}", n.String())
		}
		put := strings.NewReplacer(pairs...)
		for i := range texts {
			if texts[i], err = pageLabel(starlark.String(put.Replace(texts[i])), ""); err != nil {
				return err
			}
		}
	}
	r.Label, r.Hint = texts[0], texts[1]
	return nil
}

var textPlace = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

const textFault, textNote = "tr", "tr note"

// textCheck reads a call of tr whose texts stand in the script.
func (d *drawChecks) textCheck(target drawName, x *syntax.CallExpr, known map[string]starlark.Value) {
	var texts, names []string
	places := 0
	for _, arg := range x.Args {
		if pair, ok := arg.(*syntax.BinaryExpr); ok && pair.Op == syntax.EQ {
			names = append(names, pageCallee(pair.X))
			continue
		}
		places++
		if text, ok := starlark.AsString(writeLiteral(arg, known)); ok {
			texts = append(texts, text)
		}
	}
	if places == 0 || len(texts) != places {
		return
	}
	say := func(kind, text string) {
		d.words = append(d.words, drawCall{name: kind, handler: target.file, pos: syntax.Start(x), id: text})
	}
	if places == 1 {
		pair, err := d.texts.pair(texts[0])
		if err != nil {
			say(textFault, err.Error())
			return
		}
		texts = pair[:]
	} else if len(names) == 0 {
		return
	}
	if texts[0] == texts[1] {
		texts = texts[:1]
	}
	for _, text := range texts {
		var held []string
		for _, m := range textPlace.FindAllStringSubmatch(text, -1) {
			held = append(held, m[1])
		}
		for _, name := range names {
			if !slices.Contains(held, name) {
				say(textNote, fmt.Sprintf("tr: %q has no {%s}", text, name))
			}
		}
		for _, name := range held {
			if !slices.Contains(names, name) {
				say(textNote, fmt.Sprintf("tr: %q needs %s=", text, name))
			}
		}
	}
}

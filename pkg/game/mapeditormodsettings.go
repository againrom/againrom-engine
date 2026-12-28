package game

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/words"
)

// settingsAddKey is the Settings page's adder.
const settingsAddKey = "newsetting"

type settingAt = recordAt[mod.Setting]

// settingsRows is the Settings page: the Add button, then each setting.
var settingsRows = pageRows{files: heldFiles(mod.SettingsName), save: "editor.settings.err.save", records: []pageRecords{
	pageOwn("editor.settings.",
		fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says},
		fieldRow[mod.Data]{key: settingsAddKey, word: "add", show: (*pageAt).action, set: addSetting}),
	&recordKind[mod.Setting]{pageKind: pageKind{name: "setting"}, words: "editor.settings.", head: settingHead,
		list: func(at *fieldAt) *[]mod.Setting { return &at.d.Settings.Settings },
		rows: []fieldRow[mod.Setting]{
			{key: "label.", show: func(at *settingAt) shown { return at.langs(func(l string) string { return at.r.Labels[l] }) }, set: setSettingLabel},
			{key: "key", show: func(at *settingAt) shown { return at.typed(at.r.Key) }, set: setSettingKey},
			{key: "type", show: func(at *settingAt) shown {
				return at.choice(int64(at.r.Kind), at.x.wordChoice(int64(mod.KindInt), "editor.settings.type.int"),
					at.x.wordChoice(int64(mod.KindBool), "editor.settings.type.bool"), at.x.wordChoice(int64(mod.KindChoice), "editor.settings.type.choice"))
			}, set: setSettingType},
			{key: "default", when: settingOf(mod.KindInt), show: func(at *settingAt) shown { return withBounds(at.number(at.r.Default.Int), at.r.Min, at.r.Max) }, set: func(at *settingAt) error {
				n, err := settingNumber(at)
				if err == nil && (n < at.r.Min || n > at.r.Max) {
					err = wordErr("editor.settings.err.range", at.r.Min, at.r.Max)
				}
				if err == nil {
					at.r.Default.Int = n
				}
				return err
			}},
			{key: "min", when: settingOf(mod.KindInt), show: func(at *settingAt) shown { return withBounds(at.number(at.r.Min), math.MinInt64, at.r.Max) }, set: func(at *settingAt) error {
				n, err := settingNumber(at)
				return settingBounds(at, n, at.r.Max, err)
			}},
			{key: "max", when: settingOf(mod.KindInt), show: func(at *settingAt) shown { return withBounds(at.number(at.r.Max), at.r.Min, math.MaxInt64) }, set: func(at *settingAt) error {
				n, err := settingNumber(at)
				return settingBounds(at, at.r.Min, n, err)
			}},
			{key: "default", when: settingOf(mod.KindBool), show: func(at *settingAt) shown {
				v := int64(0)
				if at.r.Default.Bool {
					v = 1
				}
				return at.choice(v, at.x.wordChoices("editor.settings.no", "editor.settings.yes")...)
			}, set: func(at *settingAt) error {
				n, err := at.whole(0, 1, at.gone)
				if err == nil {
					at.r.Default.Bool = n == 1
				}
				return err
			}},
			{key: "default", when: settingOf(mod.KindChoice), show: func(at *settingAt) shown {
				f := at.choice(int64(slices.Index(at.r.Choices, at.r.Default.Str)))
				for j, c := range at.r.Choices {
					f[0].Choices = append(f[0].Choices, at.x.textChoice(int64(j), c))
				}
				return f
			}, set: func(at *settingAt) error {
				n, err := at.whole(0, len(at.r.Choices)-1, at.gone)
				if err == nil {
					at.r.Default.Str = at.r.Choices[n]
				}
				return err
			}},
			{key: "choices", when: settingOf(mod.KindChoice), show: showSettingChoices, set: setSettingChoices},
			{key: "remove", show: (*settingAt).action, set: removeRecord[mod.Setting]},
		}},
}}

// settingOf tells the settings of kind.
func settingOf(kind mod.Kind) func(*mod.Setting) bool {
	return func(r *mod.Setting) bool { return r.Kind == kind }
}

// settingHead is the heading of a setting in the list: its label in the
// editor's language, then its key, which tells two alike apart.
func settingHead(at *settingAt) string {
	if label := at.r.Labels[at.x.editorTextLanguage()]; label != "" {
		return fmt.Sprintf(at.x.word("editor.settings.head"), label, at.r.Key)
	}
	return at.r.Key
}

// addSetting appends an int setting of a key none holds, labelled in each
// language.
func addSetting(at *pageAt) error {
	d := &at.d.Settings
	key := mod.RecordKey("setting", func(k string) bool {
		return slices.ContainsFunc(d.Settings, func(o mod.Setting) bool { return o.Key == k })
	})
	labels := map[string]string{}
	for _, l := range textLanguages() {
		labels[l] = words.For(l).Text("editor.settings.newlabel")
	}
	d.Settings = append(d.Settings, mod.Setting{Key: key, Labels: labels, Kind: mod.KindInt, Max: 10, Default: mod.Value{Kind: mod.KindInt}})
	return nil
}

func setSettingLabel(at *settingAt) error {
	return langText{gone: at.gone, store: func(lang, value string) error {
		labels := map[string]string{}
		for k, v := range at.r.Labels {
			labels[k] = v
		}
		labels[lang] = value
		at.r.Labels = labels
		return nil
	}}.set(at.rest, at.value)
}

func setSettingKey(at *settingAt) error {
	if !mod.ValidSettingKey(at.value) {
		return wordErr("editor.settings.err.key")
	}
	if slices.ContainsFunc(at.d.Settings.Settings, func(o mod.Setting) bool { return o.Key == at.value }) && at.value != at.r.Key {
		return wordErr("editor.settings.err.keytaken", at.value)
	}
	at.r.Key = at.value
	return nil
}

// setSettingType makes the setting one of the kind chosen, with the bounds
// or the choices and the default a new one has.
func setSettingType(at *settingAt) error {
	n, err := at.whole(0, int(mod.KindChoice), at.gone)
	st := at.r
	if err != nil || mod.Kind(n) == st.Kind {
		return err
	}
	st.Kind, st.Min, st.Max, st.Choices, st.Default = mod.Kind(n), 0, 0, nil, mod.Value{Kind: mod.Kind(n)}
	switch st.Kind {
	case mod.KindInt:
		st.Max = 10
	case mod.KindChoice:
		st.Choices, st.Default.Str = []string{"first", "second"}, "first"
	}
	return nil
}

// settingNumber is the whole number typed.
func settingNumber(at *settingAt) (int64, error) {
	n, err := strconv.ParseInt(at.value, 10, 64)
	if err != nil {
		return 0, wordErr("editor.settings.err.number")
	}
	return n, nil
}

// settingBounds gives the setting the bounds lo and hi and moves its default
// into them.
func settingBounds(at *settingAt, lo, hi int64, err error) error {
	if err == nil && lo > hi {
		err = wordErr("editor.settings.err.bounds", lo, hi)
	}
	if err == nil {
		at.r.Min, at.r.Max, at.r.Default.Int = lo, hi, max(lo, min(hi, at.r.Default.Int))
	}
	return err
}

// Quote only choices that would change on a second reading.
func showSettingChoices(at *settingAt) shown {
	list := slices.Clone(at.r.Choices)
	for i, c := range list {
		if strings.TrimSpace(c) != c || strings.ContainsAny(c, ",\"\r\n\t") {
			list[i] = strconv.Quote(c)
		}
	}
	return at.typed(strings.Join(list, ", "))
}

// setSettingChoices keeps the default unless the author removes its value.
func setSettingChoices(at *settingAt) error {
	var list []string
	rest := at.value
	for {
		rest = strings.TrimSpace(rest)
		var c string
		if strings.HasPrefix(rest, "\"") {
			q, err := strconv.QuotedPrefix(rest)
			if err != nil {
				return wordErr("editor.settings.err.choices")
			}
			c, err = strconv.Unquote(q)
			if err != nil {
				return wordErr("editor.settings.err.choices")
			}
			rest = strings.TrimSpace(rest[len(q):])
		} else {
			c, _, _ = strings.Cut(rest, ",")
			rest = rest[len(c):]
			c = strings.TrimSpace(c)
		}
		if c == "" || slices.Contains(list, c) {
			return wordErr("editor.settings.err.choices")
		}
		list = append(list, c)
		if rest == "" {
			break
		}
		if rest[0] != ',' {
			return wordErr("editor.settings.err.choices")
		}
		rest = rest[1:]
	}
	at.r.Choices = list
	if !slices.Contains(list, at.r.Default.Str) {
		at.r.Default.Str = list[0]
	}
	return nil
}

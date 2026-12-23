package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// screensAddKey and screensActionKey are the Screens page's adders.
const (
	screensAddKey    = "newscreen"
	screensActionKey = "newaction"
)

// screenFiles are the screens file and the strings files its texts are in.
func screenFiles() []string { return append([]string{mod.ScreensFile}, textFiles()...) }

// screenStructure is the page's rowText: every text key reads as a text, so
// the page holds a screen whose text is missing or too long; the save gate
// reports that.
func (s *mapInspectionEdits) screenStructure(*editorModDocument) (func(key string) (string, bool), error) {
	return func(string) (string, bool) { return "x", true }, nil
}

// screenKinds are the kinds of a screen, in the order of their choice values.
var screenKinds = []string{mod.ScreenInfo, mod.ScreenList, mod.ScreenTable}

// screenActions are the actions of an action entry, in choice order.
var screenActions = []string{mod.ActionAbandon, mod.ActionRestart}

// screenPlaces are the menus a screen opens from, in choice order.
var screenPlaces = []string{mod.PlaceMain, mod.PlaceGame, mod.PlaceBoth}

// screenPlace is the index in screenPlaces of where s opens from.
func screenPlace(s mod.Screen) int {
	switch {
	case s.Main && s.Game:
		return 2
	case s.Game:
		return 1
	}
	return 0
}

// setScreenPlace makes s open from the menu screenPlaces[n] names.
func setScreenPlace(s *mod.Screen, n int) { s.Main, s.Game = n != 1, n != 0 }

type screenAt = recordAt[mod.Screen]

// screensRows is the Screens page. Its save gate refuses a screen the game
// cannot show, naming the screen: a text key with no text, a text too long for
// its place, or more entries than a menu has slots.
var screensRows = pageRows{save: "editor.screens.err.save", files: heldFiles(mod.ScreensFile), writes: screenFiles(),
	text: func(s *mapInspectionEdits) rowText { return s.screenStructure },
	kinds: []pageKind{
		screenBody("text", mod.ScreenInfo, func(sc mod.Screen) int { return len(sc.TextKeys) }),
		screenBody("items", mod.ScreenList, func(sc mod.Screen) int { return len(sc.ItemKeys) }),
		screenBody("rows", mod.ScreenTable, func(sc mod.Screen) int { return len(sc.RowKeys) })},
	records: []pageRecords{
		pageOwn("editor.screens.",
			fieldRow[mod.Data]{key: "explain", word: "help", show: (*pageAt).says},
			fieldRow[mod.Data]{key: screensAddKey, word: "add", show: (*pageAt).action, set: addScreen},
			fieldRow[mod.Data]{key: screensActionKey, word: "addaction", show: (*pageAt).action, set: addScreenAction}),
		&recordKind[mod.Screen]{pageKind: pageKind{name: "screen"}, words: "editor.screens.",
			list: func(at *fieldAt) *[]mod.Screen { return &at.d.Screens.Screens },
			head: func(at *screenAt) string { return at.s.screenHead(*at.r, at.d.Strings) },
			rows: []fieldRow[mod.Screen]{
				{key: "key", show: func(at *screenAt) shown { return at.typed(at.r.Key) }, set: func(at *screenAt) error { at.r.Key = at.value; return nil }},
				{key: "preview", show: func(at *screenAt) shown { return shown{at.s.screenPreview(at.key, *at.r, at.d.Strings)} }},
				{key: "action", when: screenIsAction, show: func(at *screenAt) shown {
					return at.choice(int64(slices.Index(screenActions, at.r.Kind)), at.x.wordChoices(screenActionWords...)...)
				}, set: screenChoice(len(screenActions), func(sc *mod.Screen, n int) { sc.Kind = screenActions[n] })},
				{key: "kind", when: screenIsPage, show: func(at *screenAt) shown {
					return at.choice(int64(slices.Index(screenKinds, at.r.Kind)), at.x.wordChoices(screenKindWords...)...)
				}, set: screenChoice(len(screenKinds), func(sc *mod.Screen, n int) { changeScreenKind(sc, screenKinds[n]) })},
				{key: "place", when: screenIsPage, show: func(at *screenAt) shown {
					return at.choice(int64(screenPlace(*at.r)), at.x.wordChoices(screenPlaceWords...)...)
				}, set: screenChoice(len(screenPlaces), setScreenPlace)},
				screenText("title", screenIsPage, false, func(sc *mod.Screen) *string { return &sc.TitleKey }),
				screenText("menu", nil, false, func(sc *mod.Screen) *string { return &sc.MenuKey }),
				screenText("confirm", screenIsAction, true, func(sc *mod.Screen) *string { return &sc.ConfirmKey }),
				under(1, screenLines(mod.ScreenInfo, func(sc *mod.Screen) *[]string { return &sc.TextKeys }), screenLine("text", "paragraph", "removeparagraph", true)),
				under(1, screenLines(mod.ScreenList, func(sc *mod.Screen) *[]string { return &sc.ItemKeys }), screenLine("items", "line", "removeline", false)),
				under(1, screenLines(mod.ScreenTable, func(sc *mod.Screen) *[][2]string { return &sc.RowKeys }), &recordKind[[2]string]{pageKind: pageKind{name: "rows"}, words: "editor.screens.",
					rows: []fieldRow[[2]string]{
						screenLineText("0.", "rowlabel", "label", false, func(r *[2]string) *string { return &r[0] }),
						screenLineText("1.", "rowvalue", "value", false, func(r *[2]string) *string { return &r[1] }),
						screenLineRemove[[2]string]("removerow", ".0"),
					}}),
				{key: "addline", show: func(at *screenAt) shown {
					f := at.action()
					f[0].Label = at.x.word("editor.screens.addline." + at.r.Kind)
					return at.only(screenIsPage(at.r), func() shown { return f })
				}, set: addScreenLine},
				{key: "remove", show: func(at *screenAt) shown {
					if screenIsAction(at.r) {
						at.word = "editor.screens.removeaction"
					}
					return at.action()
				}, set: removeRecord[mod.Screen]},
			}},
	},
	check: func(s *mapInspectionEdits, held mod.Data) error {
		x := s.inspector
		d := s.workspace.Project
		src := d.Files[mod.ScreensFile]
		for _, l := range textLanguages() {
			look, err := d.textLookup(l)
			if err != nil {
				return err
			}
			_, err = mod.ParseScreens(x.mod.id, mod.ScreensFile, src, look, l)
			if err == nil {
				continue
			}
			name, msg := mod.ScreensFile, err.Error()
			var item *mod.ItemFileError
			if errors.As(err, &item) {
				name, msg = mod.ScreensFile, item.Msg
				for _, sc := range held.Screens.Screens {
					if sc.Line <= item.Line {
						name = sc.Key
					}
				}
			}
			return wordErr("editor.screens.err.save", name, wordErr("editor.screens.err.lang", languageLabel(l), msg))
		}
		return nil
	}}

// screenPreview shows screen sc as the game draws it: the game's own screen
// builder gives the title, the menu entry and the body.
func (s *mapInspectionEdits) screenPreview(key string, sc mod.Screen, sets map[string]mod.Strings) ui.InspectionField {
	x := s.inspector
	lang := x.editorTextLanguage()
	text := func(k string) string { return sets[lang][k] }
	sc.Title, sc.MenuLabel = text(sc.TitleKey), text(sc.MenuKey)
	sc.Paragraphs, sc.Items, sc.Rows = nil, nil, nil
	for _, k := range sc.TextKeys {
		sc.Paragraphs = append(sc.Paragraphs, text(k))
	}
	for _, k := range sc.ItemKeys {
		sc.Items = append(sc.Items, text(k))
	}
	for _, r := range sc.RowKeys {
		sc.Rows = append(sc.Rows, [2]string{text(r[0]), text(r[1])})
	}
	shown := ModScreens(mod.ScreenData{Screens: []mod.Screen{sc}}, rules.Rules{}, words.For(lang))[0]
	lines := []string{fmt.Sprintf(x.word("editor.screens.preview.menu"), shown.MenuLabel)}
	if mod.IsAction(sc.Kind) {
		lines = append(lines, fmt.Sprintf(x.word("editor.screens.preview.confirm"), text(sc.ConfirmKey)))
	} else {
		lines = append(lines, fmt.Sprintf(x.word("editor.screens.preview.title"), shown.Title))
		lines = append(lines, shown.Paragraphs...)
		lines = append(lines, shown.Items...)
		for _, r := range shown.Rows {
			lines = append(lines, r[0]+": "+r[1])
		}
	}
	f := x.pageLine(ui.NoteNone, key, "", strings.Join(lines, "\n"))
	f.Label, f.Wrap = x.word("editor.screens.preview"), true
	f.Lines = nil
	for _, l := range lines {
		f.Lines = append(f.Lines, ui.InspectionLine{Text: l})
	}
	return f
}

// screenHead is the heading a screen has in the list: what it is, its title
// or menu text, and its key, which tells two alike apart.
func (s *mapInspectionEdits) screenHead(sc mod.Screen, sets map[string]mod.Strings) string {
	x := s.inspector
	lang := x.editorTextLanguage()
	kind, text := "", sets[lang][sc.TitleKey]
	if i := slices.Index(screenActions, sc.Kind); i >= 0 {
		kind, text = x.word(screenActionWords[i]), ""
	} else if i := slices.Index(screenKinds, sc.Kind); i >= 0 {
		kind = x.word(screenKindWords[i])
	}
	if text == "" {
		text = sets[lang][sc.MenuKey]
	}
	if text == "" || utf8.RuneCountInString(text) > 40 {
		return fmt.Sprintf(x.word("editor.screens.head.untitled"), kind, sc.Key)
	}
	return fmt.Sprintf(x.word("editor.screens.head"), kind, text, sc.Key)
}

// screenBody is the kind of body row name of the screens of kind, under
// their screen, numbered from 1 as the page shows them.
func screenBody(name, kind string, count func(sc mod.Screen) int) pageKind {
	return pageKind{name: name, in: "screen", placed: true, ids: func(_ *mapInspectionEdits, d mod.Data) []string {
		var ids []string
		for i, sc := range d.Screens.Screens {
			for j := range count(sc) {
				if sc.Kind == kind {
					ids = append(ids, fmt.Sprintf("%d.%d", i, j+1))
				}
			}
		}
		return ids
	}}
}

// screenValues are the text a new text key holds in each language.
func screenValues(what string) map[string]string {
	values := map[string]string{}
	for _, l := range textLanguages() {
		values[l] = words.For(l).Text(screenNewWords[what])
	}
	return values
}

func screenIsAction(sc *mod.Screen) bool { return mod.IsAction(sc.Kind) }

func screenIsPage(sc *mod.Screen) bool { return !mod.IsAction(sc.Kind) }

// screenChoice takes one of count choices for set.
func screenChoice(count int, set func(sc *mod.Screen, n int)) func(at *screenAt) error {
	return func(at *screenAt) error {
		n, err := at.whole(0, count-1, at.gone)
		if err == nil {
			set(at.r, n)
		}
		return err
	}
}

// screenText is a text of a screen in each language, shown for the screens
// when tells.
func screenText(key string, when func(sc *mod.Screen) bool, optional bool, of func(sc *mod.Screen) *string) fieldRow[mod.Screen] {
	return fieldRow[mod.Screen]{key: key + ".", show: func(at *screenAt) shown {
		return at.only(when == nil || when(at.r), func() shown { return at.screenLangs(*of(at.r)) })
	}, set: func(at *screenAt) error { return at.setScreenText(of(at.r), at.r.Key+"."+key, optional) }}
}

// screenLines are the body lines of the screens of kind.
func screenLines[E any](kind string, of func(sc *mod.Screen) *[]E) func(sc *mod.Screen) *[]E {
	return func(sc *mod.Screen) *[]E {
		if sc.Kind != kind {
			return nil
		}
		return of(sc)
	}
}

// screenLine is a body line of one text.
func screenLine(name, word, remove string, wrap bool) *recordKind[string] {
	return &recordKind[string]{pageKind: pageKind{name: name}, words: "editor.screens.", rows: []fieldRow[string]{
		screenLineText(".", word, "text", wrap, func(r *string) *string { return r }), screenLineRemove[string](remove, "")}}
}

func screenLineText[E any](key, word, base string, wrap bool, of func(r *E) *string) fieldRow[E] {
	return fieldRow[E]{key: key, word: word, help: "body.help", show: func(at *recordAt[E]) shown {
		out := at.screenLangs(*of(at.r))
		for i := range out {
			out[i].Label, out[i].Wrap = fmt.Sprintf(at.label(), at.i+1), wrap || out[i].Wrap
		}
		return out
	}, set: func(at *recordAt[E]) error {
		return at.setScreenText(of(at.r), at.owner.(*mod.Screen).Key+"."+base, false)
	}}
}

// screenLineRemove takes a body line out; it stands by the line's text of key
// tail. A screen keeps its last line.
func screenLineRemove[E any](word, tail string) fieldRow[E] {
	return fieldRow[E]{key: "remove", word: word, show: func(at *recordAt[E]) shown {
		return shown{{Key: at.key, Label: at.x.word("editor.screens.removeone"), Meaning: fmt.Sprintf(at.label(), at.i+1) + ". " + at.x.word("editor.screens.removeline.help"),
			Action: true, Of: strings.TrimSuffix(at.prefix, ".") + tail + "." + at.x.editorTextLanguage()}}
	}, set: func(at *recordAt[E]) error {
		if len(*at.list) == 1 {
			return wordErr("editor.screens.err.last")
		}
		return removeRecord(at)
	}}
}

// screenLangs is the text of key in each language, "" for no key.
func (at *fieldAt) screenLangs(key string) shown {
	return at.langs(func(l string) string {
		if key == "" {
			return ""
		}
		return at.d.Strings[l][key]
	})
}

// addScreen appends an information screen of a key none holds, with new texts
// of its own in each language.
func addScreen(at *pageAt) error {
	d := at.d
	main, game := d.Screens.Count()
	sc := mod.Screen{Key: at.screenKey("screen"), Kind: mod.ScreenInfo}
	switch {
	case main < mod.MaxMainMenuScreens:
		sc.Main = true
	case game < mod.MaxGameMenuScreens:
		sc.Game = true
	default:
		return wordErr("editor.screens.err.slots", mod.MaxMainMenuScreens, mod.MaxGameMenuScreens)
	}
	sc.TitleKey = newModText(d.Strings, "screen."+sc.Key+".title", screenValues("title"))
	sc.MenuKey = newModText(d.Strings, "screen."+sc.Key+".menu", screenValues("menu"))
	sc.TextKeys = []string{newModText(d.Strings, "screen."+sc.Key+".text", screenValues("text"))}
	d.Screens.Screens = append(d.Screens.Screens, sc)
	return nil
}

// addScreenAction appends a menu action no screen holds, with a new text of
// its own in each language.
func addScreenAction(at *pageAt) error {
	d := at.d
	i := slices.IndexFunc(screenActions, func(a string) bool {
		return !slices.ContainsFunc(d.Screens.Screens, func(o mod.Screen) bool { return o.Kind == a })
	})
	if i < 0 {
		return wordErr("editor.screens.err.noaction")
	}
	key := at.screenKey(screenActions[i])
	d.Screens.Screens = append(d.Screens.Screens, mod.Screen{Key: key, Kind: screenActions[i], Game: true,
		MenuKey: newModText(d.Strings, "screen."+key+".menu", screenValues("action"))})
	return nil
}

// screenKey is a key made of base that no screen holds.
func (at *fieldAt) screenKey(base string) string {
	return mod.RecordKey(base, func(k string) bool {
		return slices.ContainsFunc(at.d.Screens.Screens, func(o mod.Screen) bool { return o.Key == k })
	})
}

// screenKeyCount counts how many slots across all screens cite key.
func screenKeyCount(screens mod.ScreenData, key string) int {
	if key == "" {
		return 0
	}
	n := 0
	for _, sc := range screens.Screens {
		for _, k := range []string{sc.TitleKey, sc.MenuKey, sc.ConfirmKey} {
			if k == key {
				n++
			}
		}
		for _, k := range sc.TextKeys {
			if k == key {
				n++
			}
		}
		for _, k := range sc.ItemKeys {
			if k == key {
				n++
			}
		}
		for _, r := range sc.RowKeys {
			if r[0] == key {
				n++
			}
			if r[1] == key {
				n++
			}
		}
	}
	return n
}

// setScreenText writes the value in the language of the key into the text
// cited at dst, base naming a new one, forking a shared key when another slot
// or file cites it.
func (at *fieldAt) setScreenText(dst *string, base string, optional bool) error {
	return langText{gone: at.gone,
		bad: func(lang, value string) error {
			if value == "" && *dst != "" && !optional && lang == locale.Fallback {
				return wordErr("editor.screens.err.needtext")
			}
			return nil
		},
		store: keyText{sets: at.d.Strings, key: dst, base: "screen." + base,
			shared: func(k string) bool {
				return screenKeyCount(at.d.Screens, k) > 1 || at.s.keyCitedElsewhere(at.project, k, mod.ScreensFile)
			},
			emptied: func(string) {
				if optional {
					*dst = ""
				}
			}}.set,
	}.set(at.rest, at.value)
}

// changeScreenKind makes sc a screen of kind, its body the keys it held, a
// table row naming each key as its label and its value.
func changeScreenKind(sc *mod.Screen, kind string) {
	var keys []string
	switch sc.Kind {
	case mod.ScreenInfo:
		keys = sc.TextKeys
	case mod.ScreenList:
		keys = sc.ItemKeys
	default:
		for _, r := range sc.RowKeys {
			keys = append(keys, r[0])
		}
	}
	sc.Kind, sc.TextKeys, sc.ItemKeys, sc.RowKeys = kind, nil, nil, nil
	switch kind {
	case mod.ScreenInfo:
		sc.TextKeys = keys
	case mod.ScreenList:
		sc.ItemKeys = keys
	default:
		for _, k := range keys {
			sc.RowKeys = append(sc.RowKeys, [2]string{k, k})
		}
	}
}

// addScreenLine appends a paragraph, a line or a row with new texts.
func addScreenLine(at *screenAt) error {
	sc := at.r
	text := func(what string) string {
		return newModText(at.d.Strings, "screen."+sc.Key+"."+what, screenValues(what))
	}
	switch sc.Kind {
	case mod.ScreenInfo:
		sc.TextKeys = append(sc.TextKeys, text("text"))
	case mod.ScreenList:
		sc.ItemKeys = append(sc.ItemKeys, text("text"))
	case mod.ScreenTable:
		sc.RowKeys = append(sc.RowKeys, [2]string{text("label"), text("value")})
	default:
		return wordErr("editor.screens.err.noline")
	}
	return nil
}

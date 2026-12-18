package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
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

// screensRows is the Screens page as rows: each screen by its place, its
// body rows under it by their number from 1. Its save gate refuses a screen
// the game cannot show, naming the screen: a text key with no text, a text
// too long for its place, or more entries than a menu has slots.
var screensRows = pageRows{save: "editor.screens.err.save", files: heldFiles(mod.ScreensFile),
	kinds: []pageKind{placedKind("screen", func(d mod.Data) int { return len(d.Screens.Screens) }),
		screenBody("text", mod.ScreenInfo, func(sc mod.Screen) int { return len(sc.TextKeys) }),
		screenBody("items", mod.ScreenList, func(sc mod.Screen) int { return len(sc.ItemKeys) }),
		screenBody("rows", mod.ScreenTable, func(sc mod.Screen) int { return len(sc.RowKeys) })},
	draft: (*mapInspectionEdits).screensDraft,
	text:  func(s *mapInspectionEdits) rowText { return s.screenStructure },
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
			return fmt.Errorf(x.word("editor.screens.err.save"), name, fmt.Sprintf(x.word("editor.screens.err.lang"), languageLabel(l), msg))
		}
		return nil
	}}

// screensFields is W's Screens page: the adders, then each screen's key,
// kind, menu, inline EN/RU texts and removal.
func (s *mapInspectionEdits) screensFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, s.screenStructure, mod.ScreensFile)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	strs, err := s.heldRows(project, nil, textFiles()...)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	sets := strs.Strings
	out := []ui.InspectionField{x.pageLine(ui.NoteInfo, "explain", "", x.word("editor.screens.explain")),
		{Key: screensAddKey, Label: x.word("editor.screens.add"), Meaning: x.word("editor.screens.add.help"), Action: true, Column: 1},
		{Key: screensActionKey, Label: x.word("editor.screens.addaction"), Meaning: x.word("editor.screens.addaction.help"), Action: true, Column: 1}}
	textPair := func(prefix, label, hint, cur string) []ui.InspectionField {
		return langTextPair(x.editorTextLanguage(), prefix, label, hint, func(l string) string {
			if cur == "" {
				return ""
			}
			return sets[l][cur]
		}, 0)
	}
	names := x.wordChoices
	remove := func(key, label, of string) ui.InspectionField {
		return ui.InspectionField{Key: key, Label: x.word("editor.screens.removeone"), Meaning: label + ". " + x.word("editor.screens.removeline.help"), Action: true, Of: of + "." + x.editorTextLanguage()}
	}
	for i, sc := range held.Screens.Screens {
		key := "screen." + strconv.Itoa(i) + "."
		start := len(out)
		keyField := workspaceText(key+"key", x.word("editor.screens.key"), sc.Key)
		keyField.Meaning = x.word("editor.screens.key.help")
		out = append(out, keyField, s.screenPreview(key+"preview", sc, sets))
		if mod.IsAction(sc.Kind) {
			out = append(out, ui.InspectionField{Key: key + "action", Label: x.word("editor.screens.action"), Meaning: x.word("editor.screens.action.help"),
				Value: int64(slices.Index(screenActions, sc.Kind)), Choices: names(screenActionWords...)})
			out = append(out, textPair(key+"menu", x.word("editor.screens.menu"), x.word("editor.screens.menu.help"), sc.MenuKey)...)
			out = append(out, textPair(key+"confirm", x.word("editor.screens.confirm"), x.word("editor.screens.confirm.help"), sc.ConfirmKey)...)
		} else {
			out = append(out, ui.InspectionField{Key: key + "kind", Label: x.word("editor.screens.kind"), Meaning: x.word("editor.screens.kind.help"),
				Value: int64(slices.Index(screenKinds, sc.Kind)), Choices: names(screenKindWords...)},
				ui.InspectionField{Key: key + "place", Label: x.word("editor.screens.place"), Meaning: x.word("editor.screens.place.help"),
					Value: int64(screenPlace(sc)), Choices: names(screenPlaceWords...)})
			out = append(out, textPair(key+"title", x.word("editor.screens.title"), x.word("editor.screens.title.help"), sc.TitleKey)...)
			out = append(out, textPair(key+"menu", x.word("editor.screens.menu"), x.word("editor.screens.menu.help"), sc.MenuKey)...)
			switch sc.Kind {
			case mod.ScreenInfo:
				for j, k := range sc.TextKeys {
					n := strconv.Itoa(j + 1)
					para := textPair(key+"text."+n, fmt.Sprintf(x.word("editor.screens.paragraph"), j+1), x.word("editor.screens.body.help"), k)
					for p := range para {
						para[p].Wrap = true
					}
					out = append(out, para...)
					out = append(out, remove(key+"text."+n+".remove", fmt.Sprintf(x.word("editor.screens.removeparagraph"), j+1), key+"text."+n))
				}
			case mod.ScreenList:
				for j, k := range sc.ItemKeys {
					n := strconv.Itoa(j + 1)
					out = append(out, textPair(key+"items."+n, fmt.Sprintf(x.word("editor.screens.line"), j+1), x.word("editor.screens.body.help"), k)...)
					out = append(out, remove(key+"items."+n+".remove", fmt.Sprintf(x.word("editor.screens.removeline"), j+1), key+"items."+n))
				}
			case mod.ScreenTable:
				for j, r := range sc.RowKeys {
					n := strconv.Itoa(j + 1)
					out = append(out, textPair(key+"rows."+n+".0", fmt.Sprintf(x.word("editor.screens.rowlabel"), j+1), x.word("editor.screens.body.help"), r[0])...)
					out = append(out, textPair(key+"rows."+n+".1", fmt.Sprintf(x.word("editor.screens.rowvalue"), j+1), x.word("editor.screens.body.help"), r[1])...)
					out = append(out, remove(key+"rows."+n+".remove", fmt.Sprintf(x.word("editor.screens.removerow"), j+1), key+"rows."+n+".0"))
				}
			}
			out = append(out, ui.InspectionField{Key: key + "addline", Label: x.word("editor.screens.addline." + sc.Kind), Meaning: x.word("editor.screens.addline.help"), Action: true, Column: 1})
		}
		removeLabel, removeHelp := x.word("editor.screens.remove"), x.word("editor.screens.remove.help")
		if mod.IsAction(sc.Kind) {
			removeLabel, removeHelp = x.word("editor.screens.removeaction"), x.word("editor.screens.removeaction.help")
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: removeLabel, Meaning: removeHelp, Action: true, Column: 1})
		head := s.screenHead(sc, sets)
		for k := start; k < len(out); k++ {
			out[k].Group = head
		}
	}
	return out
}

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
		f.Lines = append(f.Lines, ui.InspectionLine{Text: x.inspectionUTF8(l)})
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

// setScreensField makes one edit of the Screens page a draft step.
func (s *mapInspectionEdits) setScreensField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.screensEdit)
}

func (s *mapInspectionEdits) screensEdit(key, value string) (*ui.InspectionDocument, error) {
	return s.editKind(func(k kindFiles) error { return s.screensDraft(k, key, value) })
}

// screensDraft is the Screens page's edit of key to value in the draft
// step k.
func (s *mapInspectionEdits) screensDraft(k kindFiles, key, value string) error {
	gone := s.inspector.modGone("editor.screens.err.gone", key)
	return k.editRows(s.screenStructure, screenFiles(), func(d *mod.Data) error {
		switch key {
		case screensAddKey, screensActionKey:
			return s.addScreen(d, key == screensActionKey)
		}
		kind, i, field, ok := modRowKey(key)
		if !ok || kind != "screen" || i >= len(d.Screens.Screens) {
			return gone
		}
		return s.editScreen(k.w.Project, d, i, field, value, gone)
	})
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

// addScreen appends an information screen of a key none holds, or a menu
// action no screen holds, with new texts of its own in each language.
func (s *mapInspectionEdits) addScreen(d *mod.Data, action bool) error {
	x := s.inspector
	list := d.Screens.Screens
	taken := func(k string) bool { return slices.ContainsFunc(list, func(o mod.Screen) bool { return o.Key == k }) }
	if action {
		kind := ""
		for _, a := range screenActions {
			if kind == "" && !slices.ContainsFunc(list, func(o mod.Screen) bool { return o.Kind == a }) {
				kind = a
			}
		}
		if kind == "" {
			return errors.New(x.word("editor.screens.err.noaction"))
		}
		key := mod.RecordKey(kind, taken)
		d.Screens.Screens = append(list, mod.Screen{Key: key, Kind: kind, Game: true,
			MenuKey: newModText(d.Strings, "screen."+key+".menu", screenValues("action"))})
		return nil
	}
	main, game := d.Screens.Count()
	sc := mod.Screen{Key: mod.RecordKey("screen", taken), Kind: mod.ScreenInfo}
	switch {
	case main < mod.MaxMainMenuScreens:
		sc.Main = true
	case game < mod.MaxGameMenuScreens:
		sc.Game = true
	default:
		return fmt.Errorf(x.word("editor.screens.err.slots"), mod.MaxMainMenuScreens, mod.MaxGameMenuScreens)
	}
	sc.TitleKey = newModText(d.Strings, "screen."+sc.Key+".title", screenValues("title"))
	sc.MenuKey = newModText(d.Strings, "screen."+sc.Key+".menu", screenValues("menu"))
	sc.TextKeys = []string{newModText(d.Strings, "screen."+sc.Key+".text", screenValues("text"))}
	d.Screens.Screens = append(list, sc)
	return nil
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

// setScreenText updates one inline language string of a screen slot, forking
// a shared key when another slot or file cites it.
func (s *mapInspectionEdits) setScreenText(project *editorModDocument, d *mod.Data, dst *string, base, lang, value string, optional bool, gone error) error {
	if !slices.Contains(textLanguages(), lang) {
		return gone
	}
	shared := func(k string) bool {
		return k != "" && (screenKeyCount(d.Screens, k) > 1 || s.keyCitedElsewhere(project, k, mod.ScreensFile))
	}
	fork := func() {
		values := map[string]string{}
		for _, l := range textLanguages() {
			values[l] = d.Strings[l][*dst]
		}
		*dst = newModText(d.Strings, base, values)
		for _, l := range textLanguages() {
			if values[l] == "" {
				delete(d.Strings[l], *dst)
			}
		}
	}
	if value == "" {
		if *dst == "" {
			return nil
		}
		if !optional && lang == locale.Fallback {
			return errors.New(s.inspector.word("editor.screens.err.needtext"))
		}
		if shared(*dst) {
			fork()
		}
		delete(d.Strings[lang], *dst)
		if optional {
			anyText := false
			for _, l := range textLanguages() {
				if d.Strings[l][*dst] != "" {
					anyText = true
					break
				}
			}
			if !anyText {
				*dst = ""
			}
		}
		return nil
	}
	if *dst == "" {
		*dst = makeTextKey(d.Strings, base)
	} else if shared(*dst) {
		fork()
	}
	if d.Strings[lang] == nil {
		d.Strings[lang] = mod.Strings{}
	}
	d.Strings[lang][*dst] = value
	return nil
}

// editScreen makes the edit of field of screen i.
func (s *mapInspectionEdits) editScreen(project *editorModDocument, d *mod.Data, i int, field, value string, gone error) error {
	sc := &d.Screens.Screens[i]
	if field == "remove" {
		d.Screens.Screens = slices.Delete(d.Screens.Screens, i, i+1)
		return nil
	}
	if field == "key" {
		sc.Key = value
		return nil
	}
	if slot, lang, ok := strings.Cut(field, "."); ok {
		switch slot {
		case "title":
			return s.setScreenText(project, d, &sc.TitleKey, "screen."+sc.Key+".title", lang, value, false, gone)
		case "menu":
			return s.setScreenText(project, d, &sc.MenuKey, "screen."+sc.Key+".menu", lang, value, false, gone)
		case "confirm":
			return s.setScreenText(project, d, &sc.ConfirmKey, "screen."+sc.Key+".confirm", lang, value, true, gone)
		}
	}
	n, numErr := strconv.Atoi(value)
	switch field {
	case "kind":
		if numErr != nil || n < 0 || n >= len(screenKinds) || mod.IsAction(sc.Kind) {
			return gone
		}
		changeScreenKind(sc, screenKinds[n])
	case "action":
		if numErr != nil || n < 0 || n >= len(screenActions) || !mod.IsAction(sc.Kind) {
			return gone
		}
		sc.Kind = screenActions[n]
	case "place":
		if numErr != nil || n < 0 || n >= len(screenPlaces) || mod.IsAction(sc.Kind) {
			return gone
		}
		setScreenPlace(sc, n)
	case "addline":
		return s.addScreenLine(d, sc)
	default:
		return s.editScreenBody(project, d, sc, field, value, gone)
	}
	return nil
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
func (s *mapInspectionEdits) addScreenLine(d *mod.Data, sc *mod.Screen) error {
	text := func(what string) string {
		return newModText(d.Strings, "screen."+sc.Key+"."+what, screenValues(what))
	}
	switch sc.Kind {
	case mod.ScreenInfo:
		sc.TextKeys = append(slices.Clone(sc.TextKeys), text("text"))
	case mod.ScreenList:
		sc.ItemKeys = append(slices.Clone(sc.ItemKeys), text("text"))
	case mod.ScreenTable:
		sc.RowKeys = append(slices.Clone(sc.RowKeys), [2]string{text("label"), text("value")})
	default:
		return errors.New(s.inspector.word("editor.screens.err.noline"))
	}
	return nil
}

// editScreenBody makes the edit of a body entry field names: text.N.<lang>,
// items.N.<lang>, rows.N.0.<lang> and rows.N.1.<lang>, plus .remove.
func (s *mapInspectionEdits) editScreenBody(project *editorModDocument, d *mod.Data, sc *mod.Screen, field, value string, gone error) error {
	x := s.inspector
	parts := strings.Split(field, ".")
	if len(parts) < 3 {
		return gone
	}
	j, err := strconv.Atoi(parts[1])
	if err != nil || j < 1 {
		return gone
	}
	j--
	removing := parts[len(parts)-1] == "remove"
	var keys *[]string
	switch {
	case parts[0] == "text" && sc.Kind == mod.ScreenInfo:
		keys = &sc.TextKeys
	case parts[0] == "items" && sc.Kind == mod.ScreenList:
		keys = &sc.ItemKeys
	case parts[0] == "rows" && sc.Kind == mod.ScreenTable:
		if j >= len(sc.RowKeys) {
			return gone
		}
		sc.RowKeys = slices.Clone(sc.RowKeys)
		if removing {
			if len(sc.RowKeys) == 1 {
				return errors.New(x.word("editor.screens.err.last"))
			}
			sc.RowKeys = slices.Delete(sc.RowKeys, j, j+1)
			return nil
		}
		if len(parts) == 4 && (parts[2] == "0" || parts[2] == "1") {
			base := "screen." + sc.Key + ".label"
			if parts[2] == "1" {
				base = "screen." + sc.Key + ".value"
			}
			return s.setScreenText(project, d, &sc.RowKeys[j][int(parts[2][0]-'0')], base, parts[3], value, false, gone)
		}
		return gone
	default:
		return gone
	}
	if j >= len(*keys) {
		return gone
	}
	list := slices.Clone(*keys)
	if removing {
		if len(list) == 1 {
			return errors.New(x.word("editor.screens.err.last"))
		}
		*keys = slices.Delete(list, j, j+1)
		return nil
	}
	if len(parts) != 3 {
		return gone
	}
	if err := s.setScreenText(project, d, &list[j], "screen."+sc.Key+".text", parts[2], value, false, gone); err != nil {
		return err
	}
	*keys = list
	return nil
}

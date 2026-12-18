package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// settingsAddKey is the Settings page's adder.
const settingsAddKey = "newsetting"

// settingsRows is the Settings page as rows: written whole, and its save
// gate, which refuses a file the game cannot read, naming the file and the
// row the reader names.
var settingsRows = pageRows{kinds: []pageKind{placedKind("setting", func(d mod.Data) int { return len(d.Settings.Settings) })},
	draft: (*mapInspectionEdits).settingsDraft, files: heldFiles(mod.SettingsName), save: "editor.settings.err.save"}

// settingsFields is W's Settings page: the Add button, then each setting's
// label per language, type, default, bounds or choices, and removal.
func (s *mapInspectionEdits) settingsFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	project, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	held, err := s.heldRows(project, nil, mod.SettingsName)
	if err != nil {
		return []ui.InspectionField{x.pageLine(ui.NoteWarning, "error", "", err.Error())}
	}
	out := []ui.InspectionField{x.pageLine(ui.NoteInfo, "explain", "", x.word("editor.settings.explain")), {Key: settingsAddKey, Label: x.word("editor.settings.add"), Meaning: x.word("editor.settings.add.help"), Action: true, Column: 1}}
	kinds := []ui.InspectionChoice{x.wordChoice(int64(mod.KindInt), "editor.settings.type.int"),
		x.wordChoice(int64(mod.KindBool), "editor.settings.type.bool"), x.wordChoice(int64(mod.KindChoice), "editor.settings.type.choice")}
	for i, st := range held.Settings.Settings {
		key := "setting." + strconv.Itoa(i) + "."
		start := len(out)
		out = append(out, langTextPair(x.editorTextLanguage(), key+"label", x.word("editor.settings.label"), x.word("editor.settings.label.help"), func(l string) string { return st.Labels[l] }, 0)...)
		keyField := workspaceText(key+"key", x.word("editor.settings.key"), st.Key)
		keyField.Meaning = x.word("editor.settings.key.help")
		out = append(out, keyField, ui.InspectionField{Key: key + "type", Label: x.word("editor.settings.type"), Meaning: x.word("editor.settings.type.help"), Value: int64(st.Kind), Choices: kinds})
		switch st.Kind {
		case mod.KindInt:
			out = append(out, s.settingNumber(key+"default", x.word("editor.settings.default"), x.word("editor.settings.default.help"), st.Default.Int),
				s.settingNumber(key+"min", x.word("editor.settings.min"), x.word("editor.settings.min.help"), st.Min), s.settingNumber(key+"max", x.word("editor.settings.max"), x.word("editor.settings.max.help"), st.Max))
		case mod.KindBool:
			v := int64(0)
			if st.Default.Bool {
				v = 1
			}
			out = append(out, ui.InspectionField{Key: key + "default", Label: x.word("editor.settings.default"), Meaning: x.word("editor.settings.default.help"), Value: v,
				Choices: []ui.InspectionChoice{x.wordChoice(0, "editor.settings.no"), x.wordChoice(1, "editor.settings.yes")}})
		case mod.KindChoice:
			f := ui.InspectionField{Key: key + "default", Label: x.word("editor.settings.default"), Meaning: x.word("editor.settings.default.help"),
				Value: int64(slices.Index(st.Choices, st.Default.Str))}
			for j, c := range st.Choices {
				f.Choices = append(f.Choices, x.textChoice(int64(j), c))
			}
			choices := workspaceText(key+"choices", x.word("editor.settings.choices"), strings.Join(st.Choices, ", "))
			choices.Meaning = x.word("editor.settings.choices.help")
			out = append(out, f, choices)
		}
		out = append(out, ui.InspectionField{Key: key + "remove", Label: x.word("editor.settings.remove"), Meaning: x.word("editor.settings.remove.help"), Action: true, Column: 1})
		for k := start; k < len(out); k++ {
			out[k].Group = settingHead(x, st)
		}
	}
	return out
}

// settingHead is the heading of a setting in the list: its label in the
// editor's language, then its key, which tells two alike apart.
func settingHead(x *MapInspector, st mod.Setting) string {
	if label := st.Labels[x.editorTextLanguage()]; label != "" {
		return fmt.Sprintf(x.word("editor.settings.head"), label, st.Key)
	}
	return st.Key
}

// settingNumber is the text field of a number of a setting.
func (s *mapInspectionEdits) settingNumber(key, label, hint string, v int64) ui.InspectionField {
	f := workspaceText(key, label, strconv.FormatInt(v, 10))
	f.Meaning = hint
	return f
}

// editSettings is one draft step of the settings file in the project w.
func (s *mapInspectionEdits) editSettings(w *editorWorkspaceState, edit func(*mod.SettingData) error) error {
	return kindFiles{s: s, w: w}.editRows(nil, []string{mod.SettingsName}, func(d *mod.Data) error { return edit(&d.Settings) })
}

// setSettingsField makes one edit of the Settings page a draft step.
func (s *mapInspectionEdits) setSettingsField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.settingsEdit)
}

func (s *mapInspectionEdits) settingsEdit(key, value string) (*ui.InspectionDocument, error) {
	return s.editKind(func(k kindFiles) error { return s.settingsDraft(k, key, value) })
}

// settingsDraft is the Settings page's edit of key to value in the draft
// step k.
func (s *mapInspectionEdits) settingsDraft(k kindFiles, key, value string) error {
	x := s.inspector
	gone := x.modGone("editor.settings.err.gone", key)
	if key == settingsAddKey {
		return s.editSettings(k.w, func(d *mod.SettingData) error { s.addSetting(d); return nil })
	}
	kind, i, field, ok := modRowKey(key)
	if !ok || kind != "setting" {
		return gone
	}
	return s.editSettings(k.w, func(d *mod.SettingData) error {
		if i >= len(d.Settings) {
			return gone
		}
		return s.editSetting(d, i, field, value, gone)
	})
}

// addSetting appends an int setting of a key none holds, labelled in each
// language.
func (s *mapInspectionEdits) addSetting(d *mod.SettingData) {
	key := mod.RecordKey("setting", func(k string) bool {
		return slices.ContainsFunc(d.Settings, func(o mod.Setting) bool { return o.Key == k })
	})
	labels := map[string]string{}
	for _, l := range textLanguages() {
		labels[l] = words.For(l).Text("editor.settings.newlabel")
	}
	d.Settings = append(d.Settings, mod.Setting{Key: key, Labels: labels, Kind: mod.KindInt, Min: 0, Max: 10})
	d.Settings[len(d.Settings)-1].Default = mod.Value{Kind: mod.KindInt}
}

// settingNumberOf is the whole number text names.
func (x *MapInspector) settingNumberOf(text string) (int64, error) {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, errors.New(x.word("editor.settings.err.number"))
	}
	return n, nil
}

// editSetting makes the edit of field of setting i. A change of a bound or of
// the choices moves the default into the new range.
func (s *mapInspectionEdits) editSetting(d *mod.SettingData, i int, field, value string, gone error) error {
	x := s.inspector
	st := &d.Settings[i]
	if field == "remove" {
		d.Settings = slices.Delete(d.Settings, i, i+1)
		return nil
	}
	if field == "key" {
		if !mod.ValidSettingKey(value) {
			return errors.New(x.word("editor.settings.err.key"))
		}
		if slices.ContainsFunc(d.Settings, func(o mod.Setting) bool { return o.Key == value }) && value != st.Key {
			return fmt.Errorf(x.word("editor.settings.err.keytaken"), value)
		}
		st.Key = value
		return nil
	}
	if lang, ok := strings.CutPrefix(field, "label."); ok {
		if !slices.Contains(textLanguages(), lang) {
			return gone
		}
		labels := map[string]string{}
		for k, v := range st.Labels {
			labels[k] = v
		}
		labels[lang] = value
		st.Labels = labels
		return nil
	}
	switch field {
	case "type":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > int(mod.KindChoice) || mod.Kind(n) == st.Kind {
			if err == nil && mod.Kind(n) == st.Kind {
				return nil
			}
			return gone
		}
		st.Kind, st.Min, st.Max, st.Choices = mod.Kind(n), 0, 0, nil
		switch st.Kind {
		case mod.KindInt:
			st.Max, st.Default = 10, mod.Value{Kind: mod.KindInt}
		case mod.KindBool:
			st.Default = mod.Value{Kind: mod.KindBool}
		case mod.KindChoice:
			st.Choices = []string{"first", "second"}
			st.Default = mod.Value{Kind: mod.KindChoice, Str: "first"}
		}
	case "default":
		switch st.Kind {
		case mod.KindInt:
			n, err := x.settingNumberOf(value)
			if err != nil {
				return err
			}
			if n < st.Min || n > st.Max {
				return fmt.Errorf(x.word("editor.settings.err.range"), st.Min, st.Max)
			}
			st.Default.Int = n
		case mod.KindBool:
			if value != "0" && value != "1" {
				return gone
			}
			st.Default.Bool = value == "1"
		case mod.KindChoice:
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || n >= len(st.Choices) {
				return gone
			}
			st.Default.Str = st.Choices[n]
		}
	case "min", "max":
		if st.Kind != mod.KindInt {
			return gone
		}
		n, err := x.settingNumberOf(value)
		if err != nil {
			return err
		}
		lo, hi := st.Min, st.Max
		if field == "min" {
			lo = n
		} else {
			hi = n
		}
		if lo > hi {
			return fmt.Errorf(x.word("editor.settings.err.bounds"), lo, hi)
		}
		st.Min, st.Max = lo, hi
		st.Default.Int = max(lo, min(hi, st.Default.Int))
	case "choices":
		if st.Kind != mod.KindChoice {
			return gone
		}
		var list []string
		for _, c := range strings.Split(value, ",") {
			c = strings.TrimSpace(c)
			if c == "" || slices.Contains(list, c) {
				return errors.New(x.word("editor.settings.err.choices"))
			}
			list = append(list, c)
		}
		st.Choices = list
		if !slices.Contains(list, st.Default.Str) {
			st.Default.Str = list[0]
		}
	default:
		return gone
	}
	return nil
}

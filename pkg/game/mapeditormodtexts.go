package game

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// The mission row fields that hold translatable text.
const (
	missionTitleKey = "missiontitle"
	missionBriefKey = "missionbriefing"
)

// missionPageText is the text the mission row of w cites for the field key,
// in the language the game reads: its own string, else the English one.
func (x *MapInspector) missionPageText(w *editorWorkspaceState, field string) (string, bool) {
	r := w.Project.Missions[w.Project.Selected]
	cited := r.TitleKey
	if field == missionBriefKey {
		cited = r.BriefKey
	}
	if cited == "" {
		return "", false
	}
	look, err := w.Project.textLookup(x.pageLanguage())
	if err != nil {
		return "", false
	}
	text, ok := look(cited)
	return text, ok && text != ""
}

// putMissionPage sets the title or briefing page of w: the text goes into
// the mission row's text keys, the one store the mod window and the game
// read. The text is held to the rules of a page.
func (s *mapInspectionEdits) putMissionPage(w *editorWorkspaceState, field, text string) error {
	if err := s.inspector.checkPageText(text, false); err != nil {
		return err
	}
	return s.editMissionText(w, field+"."+s.inspector.editorTextLanguage(), text)
}

// textLanguages is the codes of the languages a mod's strings files hold,
// English first.
func textLanguages() []string {
	var out []string
	for _, l := range locale.All() {
		out = append(out, l.Code)
	}
	slices.SortStableFunc(out, func(a, b string) int {
		switch {
		case a == locale.Fallback:
			return -1
		case b == locale.Fallback:
			return 1
		}
		return 0
	})
	return out
}

// languageLabel is a language code as an inline pair labels it.
func languageLabel(code string) string { return strings.ToUpper(code) }

// textFiles are the strings files of the text languages; a language
// without its file reads with no text.
func textFiles() []string {
	var out []string
	for _, l := range textLanguages() {
		out = append(out, mod.StringsFile(l))
	}
	return out
}

// editorTextLanguage is the language the text fields show: the language of the
// install the editor runs on, English when that is not a text language.
func (x *MapInspector) editorTextLanguage() string {
	if l := x.pageLanguage(); slices.Contains(textLanguages(), l) {
		return l
	}
	return locale.Fallback
}

// langTextPair is the one builder of a text input: "<prefix>.<lang>" for the
// editor's own language lang, tagged with its language code. The other
// language's strings stay in their files as they are; Langs holds every
// language's text for a read of the page as data.
func langTextPair(lang, prefix, label, help string, values func(lang string) string, col int) []ui.InspectionField {
	f := workspaceText(prefix+"."+lang, label, values(lang))
	f.Meaning, f.Tag, f.Column = help, languageLabel(lang), col
	f.Langs = map[string]string{}
	for _, l := range textLanguages() {
		f.Langs[l] = values(l)
	}
	return []ui.InspectionField{f}
}

// isMissionTextKey reports that key is one of the mission row's inline title
// or briefing language fields.
func isMissionTextKey(key string) bool {
	base, lang, ok := strings.Cut(key, ".")
	return ok && (base == missionTitleKey || base == missionBriefKey) && slices.Contains(textLanguages(), lang)
}

// textLookup is the one text lookup over the project's strings files for a
// game in lang: its own string, else the English one.
func (d *editorModDocument) textLookup(lang string) (func(key string) (string, bool), error) {
	return mod.DraftText(lang, func(rel string) ([]byte, bool) { b, ok := d.Files[rel]; return b, ok })
}

// textKeys is every key the languages of sets hold, sorted.
func textKeys(sets map[string]mod.Strings) []string {
	held := map[string]bool{}
	for _, s := range sets {
		for k := range s {
			held[k] = true
		}
	}
	return slices.Sorted(maps.Keys(held))
}

// keyCitedElsewhere reports that key is cited by any mod data file other than
// skipFiles.
func (s *mapInspectionEdits) keyCitedElsewhere(d *editorModDocument, key string, skipFiles ...string) bool {
	if key == "" {
		return false
	}
	x, m := s.inspector, s.inspector.mod
	if !slices.Contains(skipFiles, mod.MissionsFile) {
		for _, r := range d.Missions {
			if r.TitleKey == key || r.BriefKey == key {
				return true
			}
		}
	}
	if !slices.Contains(skipFiles, mod.ItemsFile) {
		if read, err := s.heldRows(s.workspace.Project, s.itemNames, mod.ItemsFile); err == nil {
			items := read.Items
			for _, r := range items.Rows {
				if r.NameKey == key {
					return true
				}
			}
			for _, r := range items.Weapons {
				if r.NameKey == key {
					return true
				}
			}
			for _, r := range items.Materials {
				if r.NameKey == key {
					return true
				}
			}
			for _, r := range items.Treasures {
				if r.NameKey == key {
					return true
				}
			}
		}
	}
	for _, k := range mod.DataKinds() {
		for _, rel := range k.Files {
			if rel == mod.MissionsFile || rel == mod.ItemsFile || slices.Contains(skipFiles, rel) {
				continue
			}
			src, held := d.Files[rel]
			var err error
			if !held && m != nil {
				src, err = modDataFile(m.dir, rel)
			}
			if err != nil || src == nil || m == nil {
				continue
			}
			keys, _ := k.Cites(mod.DataReader{Mod: m.id, Dir: m.dir, Lang: x.pageLanguage()}, rel, src)
			if slices.Contains(keys, key) {
				return true
			}
		}
	}
	return false
}

// itemPlaceName names an added item where its name shows: the name it
// reads as, else its row.
func itemPlaceName(name, key string) string {
	if name != "" && name != "?" {
		return name
	}
	return key
}

// missionTextBase is the base of the key of mission row r's name or
// briefing.
func missionTextBase(r mod.Mission, title bool) string {
	if title {
		return "mission." + r.RowID() + ".name"
	}
	return "mission." + r.RowID() + ".briefing"
}

// citeMissionText makes row r's name or briefing cite key.
func citeMissionText(r *mod.Mission, title bool, key string) {
	if title {
		r.TitleKey, r.Title = key, ""
	} else {
		r.BriefKey, r.Brief = key, ""
	}
}

// makeTextKey is the key the editor adds a text under: the record key rule
// over base, never a key sets hold.
func makeTextKey(sets map[string]mod.Strings, base string) string {
	held := textKeys(sets)
	return mod.RecordKey(base, func(k string) bool { return slices.Contains(held, k) })
}

func newModText(sets map[string]mod.Strings, kind string, values map[string]string) string {
	key := makeTextKey(sets, kind)
	for _, l := range textLanguages() {
		if values[l] == "" {
			continue
		}
		if sets[l] == nil {
			sets[l] = mod.Strings{}
		}
		sets[l][key] = values[l]
	}
	return key
}

// citedTexts makes each mission row's title and briefing the text of the
// keys they cite in the project's strings files, for a game in lang.
func (d *editorModDocument) citedTexts(lang string) error {
	look, err := d.textLookup(lang)
	if err != nil {
		return err
	}
	for i := range d.Missions {
		r := &d.Missions[i]
		if r.TitleKey != "" {
			r.Title, _ = look(r.TitleKey)
		}
		if r.BriefKey != "" {
			r.Brief, _ = look(r.BriefKey)
		}
	}
	return nil
}

// missionTextFields are the selected row's inline EN/RU title or briefing
// fields; nil when no active mission row is selected.
func (s *mapInspectionEdits) missionTextFields(key string) []ui.InspectionField {
	x, d := s.inspector, s.workspace.Project
	if x.mod == nil || d == nil || d.Selected < 0 || d.Selected >= len(d.Missions) || d.Missions[d.Selected].Off {
		return nil
	}
	read, err := s.heldRows(d, nil, textFiles()...)
	if err != nil {
		return nil
	}
	sets := read.Strings
	cited := d.Missions[d.Selected].TitleKey
	if key == missionBriefKey {
		cited = d.Missions[d.Selected].BriefKey
	}
	return langTextPair(x.editorTextLanguage(), key, x.modFieldLabel(key), x.word("editor.mod."+key+".help"), func(l string) string {
		if cited == "" {
			return ""
		}
		return sets[l][cited]
	}, 1)
}

// dropModText empties the key's text in lang. When no language holds text
// any more, the citation is cleared (of the one mission field only names, or
// of every citing field when only is nil) and the key is removed unless
// something else still cites it.
func (s *mapInspectionEdits) dropModText(d *editorModDocument, sets map[string]mod.Strings, key, lang string, only *mod.Mission, title bool) {
	delete(sets[lang], key)
	for _, l := range textLanguages() {
		if sets[l][key] != "" {
			return
		}
	}
	if only != nil {
		citeMissionText(only, title, "")
	} else {
		for i := range d.Missions {
			if r := &d.Missions[i]; r.TitleKey == key {
				citeMissionText(r, true, "")
			}
			if r := &d.Missions[i]; r.BriefKey == key {
				citeMissionText(r, false, "")
			}
		}
	}
	if !s.keyCitedElsewhere(d, key) {
		for _, l := range textLanguages() {
			delete(sets[l], key)
		}
	}
}

// editMissionText sets the selected mission row's title or briefing in one
// language, allocating a key on first write and clearing the citation when
// every language is empty.
func (s *mapInspectionEdits) editMissionText(w *editorWorkspaceState, key, value string) error {
	x, d := s.inspector, w.Project
	if d == nil || d.Selected < 0 || d.Selected >= len(d.Missions) {
		return errors.New(x.word("editor.mod.err.nomission"))
	}
	base, lang, ok := strings.Cut(key, ".")
	if !ok || (base != missionTitleKey && base != missionBriefKey) || !slices.Contains(textLanguages(), lang) {
		return x.modGone("editor.mod.err.packagefield", key)
	}
	r, title := &d.Missions[d.Selected], base == missionTitleKey
	cited := r.TitleKey
	if !title {
		cited = r.BriefKey
	}
	otherMissionCites := func(k string) bool {
		for i, m := range d.Missions {
			if i == d.Selected {
				if title && m.BriefKey == k || !title && m.TitleKey == k {
					return true
				}
				continue
			}
			if m.TitleKey == k || m.BriefKey == k {
				return true
			}
		}
		return false
	}
	err := kindFiles{s: s, w: w}.editRows(nil, textFiles(), func(t *mod.Data) error {
		sets := t.Strings
		if cited != "" && (otherMissionCites(cited) || s.keyCitedElsewhere(d, cited, mod.MissionsFile)) {
			values := map[string]string{}
			for _, l := range textLanguages() {
				values[l] = sets[l][cited]
			}
			cited = newModText(sets, missionTextBase(*r, title), values)
			citeMissionText(r, title, cited)
		}
		if value == "" {
			if cited == "" {
				return nil
			}
			s.dropModText(d, sets, cited, lang, r, title)
			return nil
		}
		k := cited
		if k == "" {
			k = makeTextKey(sets, missionTextBase(*r, title))
			citeMissionText(r, title, k)
		}
		if sets[lang] == nil {
			sets[lang] = mod.Strings{}
		}
		sets[lang][k] = value
		return nil
	})
	if err != nil {
		return err
	}
	return d.citedTexts(x.pageLanguage())
}

// ModTexts is the open mod's strings files as the text reader reads them:
// every language's texts by key, each with the mission rows citing its key.
// A map outside a mod has none.
func (s *mapInspectionEdits) ModTexts() (_ []ui.ModText, said error) {
	defer s.worded(&said)
	if !s.modPageHolds() {
		return nil, nil
	}
	d, err := s.projectOrOpen()
	if err != nil {
		return nil, err
	}
	held, err := s.heldRows(d, nil, textFiles()...)
	if err != nil {
		return nil, err
	}
	cites := map[string][]string{}
	for _, r := range d.Missions {
		for key, what := range map[string]string{r.TitleKey: "title", r.BriefKey: "briefing"} {
			if key != "" {
				cites[key] = append(cites[key], r.Key+" "+what)
			}
		}
	}
	var out []ui.ModText
	for _, l := range textLanguages() {
		for _, k := range slices.Sorted(maps.Keys(held.Strings[l])) {
			slices.Sort(cites[k])
			out = append(out, ui.ModText{Lang: l, Key: k, Text: held.Strings[l][k], Cite: strings.Join(cites[k], ", ")})
		}
	}
	return out, nil
}

// WriteModTexts writes each text over its key in its language's strings
// file as one draft step, through the strings files' row step (editRows)
// behind the gate of every page edit. A key the file does not hold is
// refused and nothing changes.
func (s *mapInspectionEdits) WriteModTexts(texts []ui.ModText) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if err := s.modPageGate(); err != nil {
		return nil, err
	}
	return s.editKind(func(k kindFiles) error {
		doc := k.w.Project
		err := k.editRows(nil, textFiles(), func(d *mod.Data) error {
			for _, t := range texts {
				if _, ok := d.Strings[t.Lang][t.Key]; !ok {
					return s.inspector.modGone("editor.texts.err.gone", t.Lang, t.Key)
				}
				if t.Text == "" {
					s.dropModText(doc, d.Strings, t.Key, t.Lang, nil, false)
					continue
				}
				d.Strings[t.Lang][t.Key] = t.Text
			}
			return nil
		})
		if err != nil {
			return err
		}
		return doc.citedTexts(s.inspector.pageLanguage())
	})
}

package game

import (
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

// textCiters are, for every text key a record cites, the mod files citing it,
// other than skipFiles: the records of the draft d, the item rows those of rows.
func (s *mapInspectionEdits) textCiters(d, rows *editorModDocument, skipFiles ...string) map[string][]string {
	out := map[string][]string{}
	add := func(key, rel string) {
		if key != "" && !slices.Contains(out[key], rel) {
			out[key] = append(out[key], rel)
		}
	}
	x, m := s.inspector, s.inspector.mod
	if !slices.Contains(skipFiles, mod.MissionsFile) {
		for _, r := range d.Missions {
			add(r.TitleKey, mod.MissionsFile)
			add(r.BriefKey, mod.MissionsFile)
		}
	}
	if !slices.Contains(skipFiles, mod.ItemsFile) {
		if read, err := s.heldRows(rows, s.itemNames, mod.ItemsFile); err == nil {
			items := read.Items
			for _, r := range items.Rows {
				add(r.NameKey, mod.ItemsFile)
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
			for _, key := range keys {
				add(key, rel)
			}
		}
	}
	return out
}

// keyCitedElsewhere reports that key is cited by any mod data file other than
// skipFiles.
func (s *mapInspectionEdits) keyCitedElsewhere(d *editorModDocument, key string, skipFiles ...string) bool {
	return len(s.textCiters(d, s.workspace.Project, skipFiles...)[key]) > 0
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

// langText is the one builder of a text the mod window keeps per language:
// a language outside textLanguages answers gone, bad (nil admits every
// value) refuses a value, and store keeps it. A text the strings files hold
// under a key stores through keyText; a setting's labels and a talk file are
// the stores the mod's format keeps elsewhere.
type langText struct {
	gone  error
	bad   func(lang, value string) error
	store func(lang, value string) error
}

func (t langText) set(lang, value string) error {
	if !slices.Contains(textLanguages(), lang) {
		return t.gone
	}
	if t.bad != nil {
		if err := t.bad(lang, value); err != nil {
			return err
		}
	}
	return t.store(lang, value)
}

// keyText is the store of a text the strings files sets hold under the key
// a record cites at key. A record citing no key, or a key shared reports
// another citer of, takes a new key over base holding every language's text,
// seed (nil: none) filling a language the text lacks. An empty value drops
// the language; emptied (nil: nothing) runs when no language holds text.
type keyText struct {
	sets    map[string]mod.Strings
	key     *string
	base    string
	shared  func(key string) bool
	seed    func(lang string) string
	emptied func(key string)
}

func (t keyText) set(lang, value string) error {
	key := *t.key
	if key == "" && value == "" {
		return nil
	}
	if key == "" || t.shared != nil && t.shared(key) {
		values := map[string]string{}
		for _, l := range textLanguages() {
			if key != "" {
				values[l] = t.sets[l][key]
			}
			if values[l] == "" && t.seed != nil {
				values[l] = t.seed(l)
			}
		}
		key = newModText(t.sets, t.base, values)
		*t.key = key
	}
	if value == "" {
		delete(t.sets[lang], key)
	} else {
		if t.sets[lang] == nil {
			t.sets[lang] = mod.Strings{}
		}
		t.sets[lang][key] = value
	}
	if t.emptied != nil && !slices.ContainsFunc(textLanguages(), func(l string) bool { return t.sets[l][key] != "" }) {
		t.emptied(key)
	}
	return nil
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
	m := d.chosen()
	if x.mod == nil || m == nil || m.Off {
		return nil
	}
	read, err := s.heldRows(d, nil, textFiles()...)
	if err != nil {
		return nil
	}
	sets := read.Strings
	cited := m.TitleKey
	if key == missionBriefKey {
		cited = m.BriefKey
	}
	return langTextPair(x.editorTextLanguage(), key, x.modFieldLabel(key), x.word("editor.mod."+key+".help"), func(l string) string {
		if cited == "" {
			return s.missionPageOf(*m, key, l)
		}
		return sets[l][cited]
	}, 1)
}

// missionPageOf is the title or briefing page beside the map of mission m in
// language lang, which the game shows while the row names no text of its own.
// The pages the workspace holds are the open map's: any other mission's are
// read from its own folder.
func (s *mapInspectionEdits) missionPageOf(m mod.Mission, key, lang string) string {
	x, page := s.inspector, titlePage
	if key == missionBriefKey {
		page = briefingPage
	}
	b, ok := s.workspace.ownPage(page)
	if !ok || !s.opensMission(m) || lang != x.pageLanguage() {
		layer, err := m.ReadPageLayer(mod.PageMod, x.mod.dir, lang)
		if err != nil || layer.Lang != lang {
			return ""
		}
		b = layer.Files[page]
	}
	return installText(nil, editorPageSource.holding(b), x.pageCode()).text()
}

// opensMission reports that the open map is the map of mission m. A mission
// of a map file alone may be shown as the row the graph would write for it,
// so its map names it.
func (s *mapInspectionEdits) opensMission(m mod.Mission) bool {
	if s.model == nil {
		return false
	}
	own, ok := s.inspector.mod.entryFor(s.source)
	return ok && (own.RowID() == m.RowID() || own.ByFileName() && own.Map == m.Map)
}

// textEmptied clears the citation of key, which no language holds text
// under any more (of the one mission field only names, or of every citing
// field when only is nil), and removes the key unless something else still
// cites it.
func (s *mapInspectionEdits) textEmptied(d *editorModDocument, sets map[string]mod.Strings, key string, only *mod.Mission, title bool) {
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
	r := d.chosen()
	if r == nil {
		return wordErr("editor.mod.err.nomission")
	}
	gone := wordErr("editor.mod.err.packagefield", key)
	base, lang, ok := strings.Cut(key, ".")
	if !ok || (base != missionTitleKey && base != missionBriefKey) {
		return gone
	}
	if value != "" {
		var err error
		if r, err = s.makeRow(w, d.Selected); err != nil {
			return err
		}
	}
	title := base == missionTitleKey
	cited, name := r.TitleKey, titlePage
	if !title {
		cited, name = r.BriefKey, briefingPage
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
	page := func(l string) string {
		layer, err := r.ReadPageLayer(mod.PageMod, x.mod.dir, l)
		if err != nil || layer.Other[name] {
			return ""
		}
		return s.missionPageOf(*r, base, l)
	}
	store := func(lang, value string) error {
		return kindFiles{s: s, w: w}.editRows(nil, textFiles(), func(t *mod.Data) error {
			was := cited
			shared := func(k string) bool { return otherMissionCites(k) || s.keyCitedElsewhere(d, k, mod.MissionsFile) }
			seed := page
			if was != "" {
				seed = nil
				if value == "" && !shared(was) && !slices.ContainsFunc(textLanguages(), func(l string) bool { return l != lang && t.Strings[l][was] != page(l) }) {
					for _, set := range t.Strings {
						delete(set, was)
					}
				}
			}
			err := keyText{sets: t.Strings, key: &cited, base: missionTextBase(*r, title), shared: shared, seed: seed,
				emptied: func(k string) {
					s.textEmptied(d, t.Strings, k, r, title)
					cited = ""
				}}.set(lang, value)
			if cited != was {
				citeMissionText(r, title, cited)
			}
			return err
		})
	}
	if err := (langText{gone: gone, store: store}).set(lang, value); err != nil {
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
	return s.modTexts(d, textFiles()...)
}

func (s *mapInspectionEdits) modTexts(d *editorModDocument, files ...string) ([]ui.ModText, error) {
	held, err := s.heldRows(d, nil, files...)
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

func (s *mapInspectionEdits) writeModTexts(k kindFiles, texts []ui.ModText) error {
	doc := k.w.Project
	err := k.editRows(nil, textFiles(), func(d *mod.Data) error {
		for _, t := range texts {
			if _, ok := d.Strings[t.Lang][t.Key]; !ok {
				return wordErr("editor.texts.err.gone", t.Lang, t.Key)
			}
			key := t.Key
			err := langText{gone: wordErr("editor.texts.err.gone", t.Lang, t.Key), store: keyText{sets: d.Strings, key: &key,
				emptied: func(k string) { s.textEmptied(doc, d.Strings, k, nil, false) }}.set}.set(t.Lang, t.Text)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return doc.citedTexts(s.inspector.pageLanguage())
}

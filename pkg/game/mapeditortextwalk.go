package game

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/locale"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// A text pass has one draft per stored file, even for pages shared by several maps.
type textPass struct {
	ui.TextWalk
	root          *mapInspectionEdits
	w             *editorWorkspaceState
	view          draftView
	seen          map[string]bool
	changed       map[string][]byte
	closedMap     *closedTextFile
	closedTexts   []closedTextFile
	failed, dirty bool
}

type closedTextFile struct {
	mapPath, name string
	changes       []closedTextChange
}

type closedTextChange struct {
	page          string
	before, after []byte
}

func (p *textPass) keepClosed(name string, before, after []byte) {
	if p.closedMap != nil && !bytes.Equal(before, after) {
		p.closedTexts = append(p.closedTexts, closedTextFile{
			mapPath: p.closedMap.mapPath, name: name,
			changes: []closedTextChange{{before: before, after: after}},
		})
	}
}

func splitTextMap(b []byte) ([]byte, map[string][]byte, error) {
	pages, held, err := alm.TextsOf(b)
	if held && err == nil {
		b, _ = alm.WithoutTextsRecord(b)
	}
	return b, pages, err
}

func (file closedTextFile) restoredParts(b []byte, undo bool) ([]byte, map[string][]byte, error) {
	var pages map[string][]byte
	if file.name == file.mapPath {
		var err error
		b, pages, err = splitTextMap(b)
		if err != nil {
			return nil, nil, wordErr("editor.texts.filechanged", file.name)
		}
	}
	for _, change := range file.changes {
		expected, target := change.before, change.after
		if undo {
			expected, target = target, expected
		}
		if change.page != "" {
			if current, ok := pages[change.page]; !ok || !bytes.Equal(current, expected) {
				return nil, nil, wordErr("editor.texts.filechanged", file.name+"#"+change.page)
			}
			pages[change.page] = target
			continue
		}
		if !bytes.Equal(b, expected) && (file.name == file.mapPath || !bytes.Equal(b, target)) {
			return nil, nil, wordErr("editor.texts.filechanged", file.name)
		}
		b = target
	}
	return b, pages, nil
}

func (file closedTextFile) restore(x *MapInspector, current []byte, undo bool) ([]byte, error) {
	b, pages, err := file.restoredParts(current, undo)
	if err != nil || pages == nil {
		return b, err
	}
	model, err := x.openModel(b)
	if err != nil || !bytes.Equal(model.Bytes(), b) {
		return nil, wordErr("editor.texts.filechanged", file.name)
	}
	tab := mapInspectionEdits{inspector: x, model: model, textsInside: true}
	if !tab.TextsInside() {
		return nil, wordErr("editor.texts.filechanged", file.name)
	}
	return tab.mapBytes(mapDraft, pages)
}

func (s *mapInspectionEdits) inheritTexts(project *editorModDocument) bool {
	rel, reopen := s.ownMap(), false
	take := func(file closedTextFile, undo bool) {
		if !namesFile(file.mapPath, rel) {
			return
		}
		b, ok := project.Files[file.name]
		if !ok {
			return
		}
		if _, _, err := file.restoredParts(b, undo); err != nil {
			return
		}
		if s.inheritedTexts == nil {
			s.inheritedTexts = make(map[string][]byte)
		}
		s.inheritedTexts[file.name] = b
		if !bytes.Equal(s.project0().Files[file.name], b) {
			reopen = true
		}
	}
	for _, owner := range s.openEdits() {
		for i, history := range [][]editorWorkspaceSnapshot{owner.undoWorkspace, owner.redoWorkspace} {
			for _, step := range history {
				for _, file := range step.closedTexts {
					take(file, i == 0)
				}
			}
		}
	}
	return reopen
}

type linkedTextMap struct {
	tab       *mapInspectionEdits
	model     *mapedit.Editor
	workspace *editorWorkspaceState
	expected  *mapedit.Editor
	texts     *editorWorkspaceState
}

func (s *mapInspectionEdits) TextRefresh() (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if !s.textRefresh {
		return nil, nil
	}
	doc, err := s.project(s.model)
	if err == nil {
		s.textRefresh = false
	}
	return doc, err
}

func (s *mapInspectionEdits) swapTextMaps(list []linkedTextMap, undo bool) []linkedTextMap {
	var back []linkedTextMap
	for _, l := range list {
		t := l.tab
		if !slices.Contains(s.openEdits(), t) {
			continue
		}
		if undo {
			t.undoWorkspace = slices.Delete(t.undoWorkspace, len(t.undoWorkspace)-1, len(t.undoWorkspace))
			t.redoWorkspace = nil
		} else {
			t.rememberWorkspace()
			t.undoWorkspace[len(t.undoWorkspace)-1].textOwner = s
		}
		back = append(back, linkedTextMap{t, t.model, t.workspace, l.model, l.workspace})
		t.model, t.workspace = l.model, l.workspace
		t.workspaceImage = workspaceBytes(t.workspace)
		t.speakers = nil
		t.textRefresh = true
	}
	return back
}

func (p *textPass) wants(scope string) bool { return p.Scope == "all" || p.Scope == scope }
func (p *textPass) selected(src string) bool {
	return len(p.Sources) == 0 || slices.Contains(p.Sources, src)
}
func (p *textPass) source(scope, src, lang string) bool {
	if !p.wants(scope) || !p.selected(src) || lang != "" && p.Lang != "" && p.Lang != lang {
		return false
	}
	p.seen[src] = true
	return true
}
func (p *textPass) fail(src string, err error) {
	p.failed = true
	if p.Refuse != nil {
		p.Refuse(src, p.root.inspector.inLanguage(err).Error())
		return
	}
	p.unread(src, err)
}
func (p *textPass) unread(src string, err error) {
	p.seen[src] = true
	p.Skip(src, p.root.inspector.inLanguage(err).Error())
}
func (p *textPass) read(rel string) ([]byte, error) {
	if b, ok := p.view.Draft(rel); ok {
		return b, nil
	}
	b, _, err := mod.ReadInside(p.root.inspector.mod.dir, rel)
	return b, err
}

func (s *mapInspectionEdits) WalkTexts(q ui.TextWalk) (_ *ui.InspectionDocument, said error) {
	defer s.worded(&said)
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	p := textPass{TextWalk: q, root: s, w: cloneWorkspace(s.workspace), seen: map[string]bool{}, changed: map[string][]byte{}}
	d := p.w.Project
	if d != nil && s.inspector.mod == nil {
		return nil, wordErr("editor.mod.err.nofolder")
	}
	if d != nil {
		p.view = projectView(s.inspector.mod.files, s.workspace.Project.Files)
		slices.Sort(p.view.names)
	}
	model := s.model
	var linked []linkedTextMap
	opened := map[string]bool{}
	languages := map[string]string{}
	var list []mod.MapEntry
	if d != nil {
		list, _ = s.mapList(d)
		for _, entry := range list {
			for i, rel := range entry.Files {
				if i < len(entry.Languages) {
					languages[namefold.ModTree(rel)] = entry.Languages[i]
				}
			}
		}
	}
	for _, tab := range s.openEdits() {
		if tab.model == nil || tab != s && (d == nil || !tab.InMod()) {
			continue
		}
		rel := tab.ownMap()
		if m, ok := tab.ownMission(tab.project0()); ok {
			rel = strings.ReplaceAll(draftPlace(m).Map, "{lang}", tab.inspector.pageLanguage())
		}
		if rel == "" {
			if tab != s {
				continue
			}
			rel = "map"
		}
		opened[namefold.ModTree(rel)] = true
		next := *tab
		next.speakers = nil
		if tab == s {
			next.workspace = p.w
		} else {
			next.workspace = cloneWorkspace(tab.workspace)
		}
		if !p.needsMap(rel) && !next.workspace.hasSections() {
			continue
		}
		next.model = tab.model.Clone()
		p.walkMap(&next, rel, languages[namefold.ModTree(rel)], true, nil)
		if bytes.Equal(next.model.Bytes(), tab.model.Bytes()) {
			next.model = tab.model
		} else {
			if err := originalRefusal(tab.model, next.model); err != nil {
				p.fail(rel, err)
			}
			next.model.ForgetHistory()
		}
		if tab == s {
			model = next.model
			continue
		}
		if next.model != tab.model || !sameTexts(next.workspace, tab.workspace) {
			linked = append(linked, linkedTextMap{tab, next.model, next.workspace, tab.model, tab.workspace})
		}
	}
	if d != nil {
		for _, entry := range list {
			for _, rel := range entry.Lacking {
				if !opened[namefold.ModTree(rel)] && p.needsMap(rel) {
					p.unread(rel, wordErr("editor.mod.err.mapmissing"))
				}
			}
			for _, rel := range entry.Files {
				if opened[namefold.ModTree(rel)] || !p.needsMap(rel) {
					continue
				}
				b, err := p.read(rel)
				if err != nil {
					p.unread(rel, err)
					continue
				}
				bare, inside, err := splitTextMap(b)
				if err != nil {
					p.unread(rel, err)
					continue
				}
				m, err := s.inspector.openModel(bare)
				if err != nil {
					p.unread(rel, err)
					continue
				}
				tab := &mapInspectionEdits{inspector: s.inspector, model: m, workspace: &editorWorkspaceState{Pages: map[string][]byte{}}, textsInside: inside != nil}
				p.closedMap = &closedTextFile{mapPath: rel, name: rel}
				p.walkMap(tab, rel, languages[namefold.ModTree(rel)], false, inside)
				if next, ok := d.Files[rel]; ok && !bytes.Equal(b, next) {
					after, _ := alm.WithoutTextsRecord(next)
					if !bytes.Equal(bare, after) {
						p.closedMap.changes = append(p.closedMap.changes, closedTextChange{before: bare, after: after})
					}
					p.closedTexts = append(p.closedTexts, *p.closedMap)
				}
				p.closedMap = nil
			}
		}
		p.dialogues(s, "talks", mod.ModDialogs, nil)
		p.rows()
		p.notes()
		p.manifest()
		p.looseFiles()
	}
	for _, src := range q.Sources {
		if !p.seen[src] {
			p.fail(src, wordErr("editor.texts.unavailable"))
		}
	}
	if p.dirty && d != nil {
		if s.inspector.mod.packed {
			p.fail("mod", wordErr("editor.graph.readonly"))
		} else if err := s.modPageGate(); err != nil {
			p.fail("mod", err)
		}
	}
	if !p.dirty || p.failed || q.Dry {
		return nil, nil
	}
	doc, err := s.commitWorkspace(p.w, model)
	if err == nil && (len(linked) > 0 || len(p.closedTexts) > 0) {
		if len(s.undoWorkspace) == 0 || s.workspace != p.w {
			s.rememberWorkspace()
		}
		step := &s.undoWorkspace[len(s.undoWorkspace)-1]
		step.linked = s.swapTextMaps(linked, false)
		step.closedTexts = p.closedTexts
	}
	return doc, err
}

func (p *textPass) needsMap(rel string) bool {
	if !(p.wants("messages") || p.wants("pages") || p.wants("triggers") || p.wants("names") || p.wants("dialogues")) {
		return false
	}
	if p.selected(rel) {
		return true
	}
	place := mod.MissionPlace{Map: rel}
	for _, src := range p.Sources {
		if place.Companion(src) || strings.HasPrefix(src, rel+"#") {
			return true
		}
		for _, root := range p.pageRoots(place) {
			if strings.HasPrefix(src, root+"/") {
				return true
			}
		}
	}
	return false
}

func (p *textPass) walkMap(tab *mapInspectionEdits, rel, lang string, open bool, inside map[string][]byte) {
	place := mod.MissionPlace{Map: rel}
	before := tab.model.Mark()
	insideChanged := p.pages(tab, place, lang, open, inside)
	var dialogues map[string][]byte
	if open {
		dialogues = tab.workspace.Dialogues
	}
	if open && dialogues == nil {
		dialogues = map[string][]byte{}
	}
	p.dialogues(tab, "dialogues", place.Dialogs(), dialogues)
	p.labels(tab, place, lang, open)
	p.fields(tab, rel, lang)
	if tab.model.Mark() == before && !insideChanged {
		return
	}
	p.dirty = true
	if p.w.Project == nil || rel == "map" {
		return
	}
	b, err := tab.mapBytes(mapDraft, inside)
	if err != nil {
		p.fail(rel, err)
		return
	}
	p.w.Project.Files[rel] = b
}

func (p *textPass) fields(tab *mapInspectionEdits, rel, lang string) {
	m := tab.model
	var script alm.Script
	if p.wants("triggers") && p.selected(rel) {
		view, err := m.View()
		if err != nil {
			p.unread(rel, err)
			return
		}
		script, err = view.Script()
		if err != nil {
			p.unread(rel, err)
			return
		}
	}
	if p.source("names", rel, lang) {
		rows, err := m.MapSpeakers()
		if err != nil {
			p.unread(rel, err)
			return
		}
		changed := false
		for i, r := range rows {
			where := fmt.Sprintf("speaker %d", r.Number)
			text := p.Visit("names", rel, where, lang, r.Name)
			if text != r.Name {
				if err := tab.inspector.checkPageText(text, false); err != nil {
					p.fail(rel+" "+where, err)
					continue
				}
				rows[i].Name, changed = text, true
			}
		}
		if changed {
			if err := m.SetMapSpeakers(rows); err != nil {
				p.fail(rel, err)
			}
		}
		for _, f := range tab.metadataFields() {
			if !f.Text {
				continue
			}
			text := p.Visit("names", rel, f.Key, lang, f.TextValue)
			if text == f.TextValue {
				continue
			}
			var err error
			if f.Key == "name" {
				err = setMapName(m, text)
			} else {
				err = m.SetDescription(text)
			}
			if err != nil {
				p.fail(rel+" "+f.Key, err)
			}
		}
	}
	for _, r := range []struct {
		kind         mapedit.Kind
		scope, label string
	}{
		{mapedit.KindPlayer, "names", "player"}, {mapedit.KindTrigger, "triggers", "trigger"}, {mapedit.KindCondition, "triggers", "condition"}, {mapedit.KindAction, "triggers", "action"},
	} {
		if !p.source(r.scope, rel, lang) {
			continue
		}
		for i := range m.Count(r.kind) {
			fields, err := m.Fields(r.kind, i)
			if err != nil {
				p.fail(rel, err)
				break
			}
			for _, f := range fields {
				if f.Text == nil || f.ReadOnly {
					continue
				}
				if r.kind == mapedit.KindAction && f.Key == "name" && i < len(script.Actions) && script.Actions[i].InteractiveMessage() {
					continue
				}
				where := fmt.Sprintf("%s %d %s", r.label, i, f.Key)
				old, err := m.TextFieldValue(r.kind, i, f.Key)
				if err != nil {
					p.fail(rel+" "+where, err)
					continue
				}
				text := p.Visit(r.scope, rel, where, lang, old)
				if text != old {
					if _, err := setTextFieldOn(m, r.kind, i, f.Key, text); err != nil {
						p.fail(rel+" "+where, err)
					}
				}
			}
		}
	}
}

func (p *textPass) labels(tab *mapInspectionEdits, place mod.MissionPlace, lang string, open bool) {
	src := place.Labels()
	if !p.wants("names") || !p.selected(src) {
		return
	}
	vars := tab.workspace.Variables
	var original []byte
	if open {
		if tab.labelsUnread {
			p.unread(src, wordErr("editor.texts.unavailable"))
			return
		}
	} else {
		i := slices.IndexFunc(p.view.names, func(rel string) bool { return namesFile(src, rel) })
		if i < 0 {
			return
		}
		src = p.view.names[i]
		b, err := p.read(src)
		if err == nil {
			original = b
			vars, err = decodeMapLabels(src, b)
		}
		if err != nil {
			p.unread(src, err)
			return
		}
	}
	if len(vars) == 0 || !p.source("names", src, lang) {
		return
	}
	changed := false
	for _, n := range slices.Sorted(maps.Keys(vars)) {
		v := vars[n]
		if v.Label == "" {
			continue
		}
		where := fmt.Sprintf("variable %d", n)
		label := p.Visit("names", src, where, lang, v.Label)
		if label == v.Label {
			continue
		}
		if label != "" && !labelAllowed(label) {
			p.fail(src+" "+where, wordErr("editor.labels.bad", maxLabelRunes))
			continue
		}
		v.Label = label
		vars[n] = v
		changed = true
	}
	if changed {
		if p.w.Project != nil && place.Map != "map" {
			p.w.Project.Files[src] = encodeMapLabels(vars)
			p.keepClosed(src, original, p.w.Project.Files[src])
		}
		p.dirty = true
	}
}

func (p *textPass) notes() {
	src := mod.GlobalsFile
	if p.w.Project.Files[src] == nil || !p.source("pages", src, "") {
		return
	}
	rows, err := p.root.inspector.modGlobalData(p.w.Project)
	if err != nil {
		p.unread(src, err)
		return
	}
	changed := false
	for i, r := range rows {
		for _, lang := range slices.Sorted(maps.Keys(r.Notes)) {
			if next := p.Visit("pages", src, "global "+r.Name, lang, r.Notes[lang]); next != r.Notes[lang] {
				rows[i].Notes = withGlobalNote(rows[i].Notes, lang, next)
				changed = true
			}
		}
	}
	if !changed {
		return
	}
	if err := p.root.editGlobals(p.w, func(data *mod.GlobalData) error { data.Globals = rows; return nil }); err != nil {
		p.fail(src, err)
		return
	}
	p.dirty = true
}

func (p *textPass) manifest() {
	const src = "mod.toml"
	if !p.source("names", src, "") {
		return
	}
	spec := &p.w.Package
	changed := false
	for _, field := range []struct {
		key   string
		value *string
	}{
		{"title", &spec.Title}, {"description", &spec.Manifest.Description}, {"author", &spec.Manifest.Author},
	} {
		if *field.value == "" {
			continue
		}
		if text := p.Visit("names", src, field.key, "", *field.value); text != *field.value {
			*field.value = text
			changed = true
		}
	}
	if !changed {
		return
	}
	spec.Manifest.Title = spec.Title
	if _, err := spec.manifestBytes(p.w.Project.Manifest); err != nil {
		p.fail(src, err)
		return
	}
	p.dirty = true
}

func (p *textPass) rows() {
	d := p.w.Project
	k := kindFiles{s: p.root, w: p.w, before: p.root.workspace.Project.Files}
	var changes []ui.ModText
	keys := map[string]bool{}
	for _, l := range textLanguages() {
		src := mod.StringsFile(l)
		selected := p.source("strings", src, l)
		if !selected && !p.wants("names") {
			continue
		}
		texts, err := p.root.modTexts(d, src)
		if err != nil {
			p.unread(src, err)
			continue
		}
		for _, t := range texts {
			keys[t.Key] = true
			if !selected {
				continue
			}
			where := "strings " + t.Key
			if t.Cite != "" {
				where += " (" + t.Cite + ")"
			}
			text := p.Visit("strings", src, where, t.Lang, t.Text)
			if text == t.Text {
				continue
			}
			if err := p.root.inspector.checkPageText(text, false); err != nil {
				p.fail(src+" "+where, err)
				continue
			}
			t.Text = text
			changes = append(changes, t)
		}
	}
	if len(changes) > 0 {
		if err := p.root.writeModTexts(k, changes); err != nil {
			p.fail("strings "+changes[0].Key, err)
		} else {
			p.dirty = true
			p.checkCitations(changes)
		}
	}
	if !p.wants("names") {
		return
	}
	scratch := *p.root
	k.s = &scratch
	for _, page := range []*pageRows{&speakersRows, &objectsRows, &structuresRows, &creaturesRows, &terrainRows, &spellsRows, &settingsRows, &positionRows} {
		src := page.files(d)[0]
		if d.Files[src] == nil || !p.source("names", src, "") {
			continue
		}
		data, err := page.read(k.s, d, src)
		if err != nil {
			p.unread(src, err)
			continue
		}
		type namedStep struct {
			key string
			recordStep
		}
		var steps []namedStep
		name := func(key, old, lang string) {
			if old == "" || keys[old] && (page == &objectsRows || page == &structuresRows || page == &creaturesRows) {
				return
			}
			text := p.Visit("names", src, key, lang, old)
			if text == old {
				return
			}
			if err := k.s.inspector.checkPageText(text, false); err != nil {
				p.fail(src+" "+key, err)
				return
			}
			st, ok := page.step(key, text)
			if !ok || st.set == nil || strings.TrimSpace(text) != text {
				p.fail(src+" "+key, wordErr("editor.texts.unavailable"))
				return
			}
			steps = append(steps, namedStep{key, st})
		}
		for i, r := range data.Speakers.Speakers {
			name(fmt.Sprintf("speaker.%d.name", i), r.Name, "")
		}
		for i, r := range data.Objects.Objects {
			name(fmt.Sprintf("object.%d.name", i), r.Name, "")
		}
		for i, r := range data.Structures.Structures {
			name(fmt.Sprintf("structure.%d.name", i), r.Name, "")
		}
		for i, r := range data.Creatures.Creatures {
			name(fmt.Sprintf("creature.%d.name", i), r.Name, "")
		}
		for _, r := range data.Terrain.Groups {
			name(fmt.Sprintf("%s.%d.name", groundKind, r.Group), r.Name, "")
		}
		for _, r := range data.Spells.Rows {
			name(spellFieldPrefix+r.Target+".name", r.Name.Val, "")
		}
		for i, r := range data.Settings.Settings {
			for _, l := range textLanguages() {
				name(fmt.Sprintf("setting.%d.label.%s", i, l), r.Labels[l], l)
			}
		}
		for _, r := range data.Items.Positions {
			name("position."+r.Key+".name.en", r.English, locale.Fallback)
			name("position."+r.Key+".name.ru", r.Russian, locale.Other(locale.Fallback))
		}
		if len(steps) == 0 {
			continue
		}
		err = page.edits(k, nil, func(out *mod.Data) error {
			for _, step := range steps {
				if err := step.set(k, out); err != nil {
					return fmt.Errorf("%s: %w", step.key, k.s.inspector.inLanguage(err))
				}
			}
			return nil
		})
		if err != nil {
			p.fail(src, err)
		} else {
			p.dirty = true
		}
	}
}

func (p *textPass) checkCitations(changes []ui.ModText) {
	d := p.w.Project
	m := p.root.inspector.mod
	for _, lang := range textLanguages() {
		if !slices.ContainsFunc(changes, func(t ui.ModText) bool { return t.Lang == lang }) {
			continue
		}
		r, err := m.dataReader(lang, projectView(nil, d.Files).Draft)
		if err == nil {
			r.Text, err = d.textLookup(lang)
		}
		if err != nil {
			p.fail(mod.StringsFile(lang), err)
			continue
		}
		for _, k := range mod.DataKinds() {
			for _, rel := range k.Files {
				if rel == mod.MissionsFile || d.Files[rel] == nil {
					continue
				}
				keys, _ := k.Cites(r, rel, d.Files[rel])
				for _, t := range changes {
					if t.Lang != lang || !slices.Contains(keys, t.Key) {
						continue
					}
					if err := readHeldRows(r, &mod.Data{}, d.Files, rel); err != nil {
						p.fail(mod.StringsFile(lang)+" "+t.Key+" "+rel, err)
					}
					break
				}
			}
		}
	}
}

func (p *textPass) dialogues(tab *mapInspectionEdits, scope, folder string, held map[string][]byte) {
	if !p.wants(scope) {
		return
	}
	files := maps.Clone(held)
	if files == nil {
		files = map[string][]byte{}
	}
	if p.w.Project != nil {
		for _, rel := range p.view.names {
			if !namesFile(path.Dir(rel), folder) || !p.selected(rel) {
				continue
			}
			entry := path.Base(rel)
			loaded := mod.DialogueFiles([]string{entry}, 0, func(string) ([]byte, bool) {
				if _, ok := files[strings.TrimSuffix(entry, ".toml")]; ok {
					return nil, false
				}
				b, err := p.read(rel)
				if err != nil {
					p.unread(rel, err)
					return nil, false
				}
				return b, true
			})
			maps.Copy(files, loaded)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		src := path.Join(folder, name+".toml")
		if files[name] == nil || p.seen[src] || !p.source(scope, src, "") {
			continue
		}
		d, err := mod.ParseDialogue(name+".toml", files[name])
		if err != nil {
			p.unread(src, err)
			continue
		}
		changed := false
		visit := func(where string, texts mod.DialogueText) {
			for _, l := range slices.Sorted(maps.Keys(texts)) {
				if text := p.Visit(scope, src, where, l, texts[l]); text != texts[l] {
					if err := tab.inspector.checkPageText(text, false); err != nil {
						p.fail(src+" "+where+" "+l, err)
						continue
					}
					texts[l] = text
					changed = true
				}
			}
		}
		for _, node := range d.Nodes {
			where := fmt.Sprintf("dialogue %s node %d", name, node.ID)
			visit(where, node.Text)
			for _, v := range slices.Sorted(maps.Keys(node.Variants)) {
				visit(where+" variant "+v, node.Variants[v])
			}
			for i, r := range node.Replies {
				visit(fmt.Sprintf("%s reply %d", where, i), r.Text)
			}
		}
		if !changed {
			continue
		}
		b, err := mod.WriteDialogue(d, files[name])
		if err == nil {
			var next ui.DialogueData
			next, err = readDialogue(map[string][]byte{name: b}, name)
			if err == nil && tab.inspector.font != nil {
				for _, l := range textLanguages() {
					if err = tab.dialogueFitIn(files, name, next, l); err != nil {
						break
					}
				}
			}
		}
		if err != nil {
			p.fail(src, err)
			continue
		}
		if held != nil {
			held[name] = b
			tab.workspace.Dialogues = held
		}
		if p.w.Project != nil {
			p.keepClosed(src, files[name], b)
			tab.syncDialogueDrafts(p.w.Project, folder, map[string][]byte{name: b})
		}
		p.dirty = true
	}
}

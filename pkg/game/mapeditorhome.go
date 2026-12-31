package game

import (
	"bytes"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// homeKeep is the last answer whether the open map lies in the open mod.
type homeKeep struct {
	mod    *editorMod
	source string
	in     bool
}

// inModHome reports that the open map is a map of the open mod: a row names
// it, or its file lies in the mod's folder. With no map open the home is the
// mod.
func (s *mapInspectionEdits) inModHome() bool {
	m := s.inspector.mod
	if m == nil || s.modDir != "" && s.modDir != m.dir {
		return false
	}
	if s.model == nil || s.workspace != nil && s.workspace.Project != nil && !s.unplacedMap() {
		return true
	}
	if k := &s.homeKeep; k.mod != m || k.source != s.source {
		*k = homeKeep{mod: m, source: s.source, in: m.pathIn(s.source) != ""}
	}
	return s.homeKeep.in
}

// shownTitle is the name the editor shows a mod by.
func (m *editorMod) shownTitle() string {
	if t := strings.TrimSpace(m.title); t != "" {
		return t
	}
	return m.id
}

// HomeMod is the shown name of the mod the open map is a map of.
func (s *mapInspectionEdits) HomeMod() string {
	if s.inspector == nil || !s.inModHome() {
		return ""
	}
	return s.inspector.mod.shownTitle()
}

// BecomesMission is the number of the mod's mission a save makes of the open
// map of the game; 0 for a map with a home of its own.
func (s *mapInspectionEdits) BecomesMission() int {
	if s.inspector == nil || s.model == nil || ui.ParseMapSource(s.source).Kind != ui.SourceScenario || !s.inModHome() {
		return 0
	}
	m, ok := s.ownMission(s.project0())
	if !ok && s.project0() == nil {
		m, ok = s.inspector.mod.entryFor(s.source)
	}
	if !ok {
		return 0
	}
	return m.Number
}

// unsavedKeep is the last UnsavedParts answer, for the workspace, the saved
// state and the open maps it was made of.
type unsavedKeep struct {
	workspace *editorWorkspaceState
	saved     *byte
	maps      int
	parts     []ui.UnsavedPart
}

// UnsavedParts are the mod's pages, and its maps that are not open, whose
// drafts differ from what the last save wrote.
func (s *mapInspectionEdits) UnsavedParts() []ui.UnsavedPart {
	d := s.project0()
	if d == nil || len(s.savedWorkspace) == 0 || s.workspaceSame() {
		return nil
	}
	k := &s.unsavedKeep
	if k.workspace == s.workspace && k.saved == &s.savedWorkspace[0] && k.maps == len(s.openEdits()) {
		return k.parts
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	was := saved.Project
	if was == nil {
		was = &editorModDocument{}
	}
	var parts []ui.UnsavedPart
	add := func(p ui.UnsavedPart) {
		if !slices.Contains(parts, p) {
			parts = append(parts, p)
		}
	}
	same := func(a, b any) bool {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		return bytes.Equal(x, y)
	}
	now, then := s.workspace.Package, saved.Package
	if now.ID != then.ID || now.Title != then.Title || !same(now.Manifest, then.Manifest) {
		add(ui.UnsavedPart{Page: ui.ModAboutPage})
	}
	if !same(d.Missions, was.Missions) {
		add(ui.UnsavedPart{Page: ui.ModMissionsPage})
	}
	if !same(d.Points, was.Points) {
		add(ui.UnsavedPart{Page: ui.ModPageName(ui.ModWorldMapScope)})
	}
	if !same(d.Towns, was.Towns) || !same(d.TownRecords, was.TownRecords) {
		add(ui.UnsavedPart{Page: ui.ModPageName(ui.ModTownsScope)})
	}
	var own []string
	for _, t := range s.openEdits() {
		own = append(own, t.ownDraftNames(d)...)
		own = append(own, t.ownDraftNames(was)...)
	}
	names := map[string]bool{}
	for name := range d.Files {
		names[name] = true
	}
	for name := range was.Files {
		names[name] = true
	}
	var changed []string
	for name := range names {
		a, held := d.Files[name]
		b, before := was.Files[name]
		if (held != before || !bytes.Equal(a, b)) && !slices.Contains(own, name) {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	var quiet []string
	for _, name := range changed {
		if slices.Contains(textFiles(), namefold.ModTree(name)) {
			of, keyed := s.textParts(d, was, name)
			for _, p := range of {
				add(p)
			}
			if !keyed {
				quiet = append(quiet, name)
			}
			continue
		}
		add(s.partOf(d, name))
	}
	// A rewrite that changes no text is named only when nothing else is.
	if len(parts) == 0 {
		for _, name := range quiet {
			add(s.partOf(d, name))
		}
	}
	*k = unsavedKeep{workspace: s.workspace, saved: &s.savedWorkspace[0], maps: len(s.openEdits()), parts: parts}
	return parts
}

// textParts are the pages of the records citing a key whose text the draft d
// changed in the strings file name, the file's own page for a key no record
// cites; false when no key changed. A draft without the file stands for the
// file of the mod's folder.
func (s *mapInspectionEdits) textParts(d, was *editorModDocument, name string) ([]ui.UnsavedPart, bool) {
	own := []ui.UnsavedPart{s.partOf(d, name)}
	if s.inspector.mod == nil {
		return own, true
	}
	read := func(doc *editorModDocument) (mod.Strings, error) {
		src, held := doc.Files[name]
		if !held {
			var err error
			if src, err = modDataFile(s.inspector.mod.dir, name); err != nil {
				return nil, err
			}
		}
		one := &editorModDocument{Files: map[string][]byte{name: src}}
		rows, err := s.heldRows(one, nil, name)
		return rows.Strings[path.Base(path.Dir(namefold.ModTree(name)))], err
	}
	before, errBefore := read(was)
	now, errNow := read(d)
	if errBefore != nil || errNow != nil {
		return own, true
	}
	keys := map[string]bool{}
	for k, v := range now {
		if old, held := before[k]; !held || old != v {
			keys[k] = true
		}
	}
	for k := range before {
		if _, held := now[k]; !held {
			keys[k] = true
		}
	}
	if len(keys) == 0 {
		return nil, false
	}
	var out []ui.UnsavedPart
	citedNow, citedBefore := s.textCiters(d, d), s.textCiters(was, was)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		cited := slices.Concat(citedNow[key], citedBefore[key])
		if len(cited) == 0 {
			out = append(out, own...)
		}
		for _, rel := range cited {
			out = append(out, s.partOf(d, rel))
		}
	}
	return out, true
}

// partOf is the part of the mod that holds the file name: the page whose
// rows it is, else the map it belongs to, else the page of the mod's files.
func (s *mapInspectionEdits) partOf(d *editorModDocument, name string) ui.UnsavedPart {
	key := namefold.ModTree(name)
	if mod.ScriptPath(name) || name == d.ScriptEntry {
		return ui.UnsavedPart{Page: ui.ModScriptsScope}
	}
	switch key {
	case mod.ManifestName:
		return ui.UnsavedPart{Page: ui.ModAboutPage}
	case mod.MissionsFile:
		return ui.UnsavedPart{Page: ui.ModMissionsPage}
	case mod.TownsFile:
		return ui.UnsavedPart{Page: ui.ModPageName(ui.ModTownsScope)}
	}
	page := ""
	for _, r := range workspaceScopes {
		if r.rows == nil || r.rows.files == nil {
			continue
		}
		// A file two pages write is the page's that names it first.
		if at := slices.Index(r.rows.files(d), key); at == 0 || at > 0 && page == "" {
			if page = ui.ModPageName(r.scope); at == 0 {
				break
			}
		}
	}
	if page != "" {
		return ui.UnsavedPart{Page: page}
	}
	maps := []string{name}
	for _, m := range d.Missions {
		maps = append(maps, m.Map)
	}
	for other := range d.Files {
		maps = append(maps, other)
	}
	slices.Sort(maps[1:])
	for _, m := range maps {
		if isMapExt(path.Ext(m), namefold.HostEqual) && (m == name || (mod.MissionPlace{Map: m}).Companion(name)) {
			return ui.UnsavedPart{Name: path.Base(m)}
		}
	}
	if path.Ext(key) == ".toml" && !strings.HasPrefix(key, "data/") {
		return ui.UnsavedPart{Page: ui.ModPageName(ui.ModDialoguesScope)}
	}
	return ui.UnsavedPart{Page: ui.ModPageName(ui.ModFilesScope)}
}

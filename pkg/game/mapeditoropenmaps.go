package game

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// The open maps of one mod. Each open map has its own edits: its model, its
// pages and labels and its undo history. The mod's project is one: the edits
// of the map shown hold it, with every open map's draft in its files, and
// Shown carries it from the map left to the map shown.

// InMod reports that the mod these edits belong to is open, so another map
// opens beside this one. A map of a mod since left has no map beside it.
func (s *mapInspectionEdits) InMod() bool {
	return s.inspector != nil && s.inspector.mod != nil && s.modDir == s.inspector.mod.dir
}

// modFolder is the open mod's folder, empty for none.
func (x *MapInspector) modFolder() string {
	if x.mod == nil {
		return ""
	}
	return x.mod.dir
}

// joinMod makes these edits and every open map's the open mod's: a save
// into a mod's folder opens that mod.
func (s *mapInspectionEdits) joinMod() {
	s.modDir = s.inspector.modFolder()
	for _, t := range s.inspector.openMaps {
		t.modDir = s.modDir
	}
}

// MissionNumber is the number of the mod's mission this map is; 0: none.
func (s *mapInspectionEdits) MissionNumber() int {
	if m, ok := s.ownMission(s.project0()); ok {
		return m.Number
	}
	return 0
}

// project0 is the project these edits hold, nil with none.
func (s *mapInspectionEdits) project0() *editorModDocument {
	if s.workspace == nil {
		return nil
	}
	return s.workspace.Project
}

// ownMission is the row of project d that declares this map: the row of the
// key these edits have selected. A map of the mod no row names answers a
// mission of its path alone, with no key and no number, so its drafts are
// found as a row's are.
func (s *mapInspectionEdits) ownMission(d *editorModDocument) (mod.Mission, bool) {
	own := s.project0()
	if own == nil || d == nil {
		return mod.Mission{}, false
	}
	if own.Selected < 0 || own.Selected >= len(own.Missions) {
		return mod.Mission{Map: own.Loose}, own.Loose != ""
	}
	key := own.Missions[own.Selected].RowID()
	for _, m := range d.Missions {
		if m.RowID() == key {
			return m, true
		}
	}
	return mod.Mission{}, false
}

// Until a row has a map file, its key gives its drafts a private stem.
func draftPlace(m mod.Mission) mod.MissionPlace {
	if m.Map == "" {
		return mod.MissionPlace{Map: ".draft-" + m.RowID() + ".pending"}
	}
	return mod.MissionPlace{Map: m.Map}
}

// mapDraftNames is the drafts of project d that belong to the map of row m:
// the map, its companions and the pages of its Texts folder.
func (x *MapInspector) mapDraftNames(d *editorModDocument, m mod.Mission) []string {
	place := draftPlace(m)
	texts := ""
	if t := strings.ReplaceAll(m.Texts, "{lang}", x.pageLanguage()); t != "" {
		texts = namefold.ModTree(path.Clean(t))
	}
	var names []string
	for name := range d.Files {
		if name == place.Map || place.Companion(name) || texts != "" && namefold.ModTree(path.Dir(name)) == texts {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// ownDraftNames is the drafts of project d that belong to this map.
func (s *mapInspectionEdits) ownDraftNames(d *editorModDocument) []string {
	if m, ok := s.ownMission(d); ok {
		return s.ownDrafts(d, m)
	}
	return nil
}

// ownDrafts is mapDraftNames of row m with the install text file this map's
// sections are written into, when the project drafts it.
func (s *mapInspectionEdits) ownDrafts(d *editorModDocument, m mod.Mission) []string {
	names := s.inspector.mapDraftNames(d, m)
	if f := s.sectionDraft(); f != "" && !slices.Contains(names, f) {
		if _, drafted := d.Files[f]; drafted {
			names = append(names, f)
			slices.Sort(names)
		}
	}
	return names
}

// openEdits is the edits of the open maps: the ones the window last named,
// while these are among them, else these alone.
func (s *mapInspectionEdits) openEdits() []*mapInspectionEdits {
	if slices.Contains(s.inspector.openMaps, s) {
		return s.inspector.openMaps
	}
	return []*mapInspectionEdits{s}
}

// mapDirtyKeep is the last MapDirty answer of the pages and labels, for the
// workspace and the saved state it was made of.
type mapDirtyKeep struct {
	workspace *editorWorkspaceState
	saved     *byte
	dirty     bool
}

// MapDirty reports this map's own unsaved changes: its cells and records,
// its pages and its labels. A change to the mod, or to another open map, is
// not one.
func (s *mapInspectionEdits) MapDirty() bool {
	if s.mapFileChanged() {
		return true
	}
	d := s.project0()
	if d == nil {
		return s.Dirty()
	}
	m, ok := s.ownMission(d)
	if !ok && !s.unplacedMap() || len(s.savedWorkspace) == 0 {
		return false
	}
	if k := &s.dirtyKeep; k.workspace == s.workspace && k.saved == &s.savedWorkspace[0] {
		return k.dirty
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	var base map[string][]byte
	if saved.Project != nil {
		base = saved.Project.Files
	}
	// The texts of a map the mod does not hold are no drafts of the project.
	dirty := !ok && !sameTexts(s.workspace, &saved)
	if ok {
		drafts := s.ownDrafts(d, m)
		if saved.Project != nil {
			drafts = append(drafts, s.ownDrafts(saved.Project, m)...)
		}
		file := draftPlace(m).Map
		for _, name := range drafts {
			was, held := base[name]
			now, holds := d.Files[name]
			if (name != file || s.inheritedTexts[name] != nil) && (held != holds || !bytes.Equal(was, now)) {
				dirty = true
			}
		}
	}
	s.dirtyKeep = mapDirtyKeep{workspace: s.workspace, saved: &s.savedWorkspace[0], dirty: dirty}
	return dirty
}

// openModMap is the one switch to a map of the mod: it opens the map of the
// project's mission index, or with loose the map at that path no row names,
// beside the open maps: a new edits of the one opener, holding the project
// as it stands. A map already open answers ui.MapOpen with its edits; this
// map's own other declaration is selected in place.
func (s *mapInspectionEdits) openModMap(index int, loose string) (*ui.InspectionDocument, error) {
	x := s.inspector
	d := s.project0()
	if d == nil || loose == "" && (index < 1 || index > len(d.Missions)) {
		return nil, wordErr("editor.mod.err.outside")
	}
	rel := loose
	if rel == "" {
		rel = d.Missions[index-1].Map
	}
	if t := s.openMapAt(rel); t != nil {
		s.pageShown = ""
		if t != s {
			if t.pageShown = loose; loose == "" {
				t.pageShown = d.Missions[index-1].RowID()
			}
			return nil, &ui.MapOpen{Edits: t}
		}
		if loose != "" || index-1 == d.Selected {
			return nil, nil
		}
		return s.activateWorkspaceMission(index, true)
	}
	if file, other := x.otherGameMap(rel); other {
		return nil, &ui.OtherGameMap{File: file}
	}
	next := &mapInspectionEdits{inspector: x, model: s.model, source: s.source, saved: s.saved, clock: s.clock, modDir: s.modDir,
		textsInside: s.textsInside, savedInside: s.savedInside,
		workspace: s.workspace, savedWorkspace: s.savedWorkspace, workspaceImage: s.workspaceImage}
	doc, err := next.activateWorkspaceMission(index, true, loose)
	if err != nil {
		s.refreshModSelection(false)
		return nil, err
	}
	s.pageShown = ""
	return doc, nil
}

// openMapAt is the edits of the open map that holds the open mod's map at
// rel, nil for none.
func (s *mapInspectionEdits) openMapAt(rel string) *mapInspectionEdits {
	x := s.inspector
	if x.mod == nil {
		return nil
	}
	source := filepath.Join(x.mod.dir, filepath.FromSlash(rel))
	for _, t := range s.openEdits() {
		if t.model != nil && sameSaveName(t.source, source) {
			return t
		}
	}
	return nil
}

// Shown makes these edits the ones the window shows. open is the edits of
// every open map, these among them; left is the edits shown before, nil for
// none. The mod's project comes with the map left: its rows, its manifest
// and every open map's draft, the left map's cells flushed into it, and the
// drafts of a left map that is no longer open dropped.
func (s *mapInspectionEdits) Shown(left ui.InspectionEdits, open []ui.InspectionEdits) (said error) {
	defer s.worded(&said)
	x := s.inspector
	opening := !slices.Contains(x.openMaps, s)
	clear(x.openMaps)
	x.openMaps = x.openMaps[:0]
	for _, o := range open {
		if t, ok := o.(*mapInspectionEdits); ok {
			x.openMaps = append(x.openMaps, t)
		}
	}
	from, _ := left.(*mapInspectionEdits)
	if from != s {
		s.clearReferenceNote()
	}
	if from == nil || from == s || from.project0() == nil || x.mod == nil {
		if m, ok := s.ownMission(s.project0()); ok && x.mod != nil {
			x.mod.selected = m.RowID()
		}
		return nil
	}
	if err := s.prepareWorkspace(); err != nil {
		return err
	}
	if s.project0() == nil {
		return nil
	}
	p := from.workspace.Project.clone()
	if m, ok := from.ownMission(p); ok && from.model != nil && len(open) != 0 {
		name := draftPlace(m).Map
		if b := from.inheritedTexts[name]; b != nil && !from.CanUndo() && from.TextsInside() == from.savedInside {
			p.Files[name] = b
		} else if !from.mapFileChanged() && !(from.TextsInside() && from.MapDirty()) {
			delete(p.Files, name)
		} else {
			if b, err := from.mapBytes(mapDraft); err == nil {
				p.Files[name] = b
			} else {
				said = err
			}
		}
	}
	if !slices.Contains(x.openMaps, from) {
		for _, name := range from.ownDraftNames(p) {
			if !slices.Contains(s.ownDraftNames(p), name) {
				delete(p.Files, name)
			}
		}
		for name, b := range from.inheritedTexts {
			p.Files[name] = b
		}
	}
	for _, steps := range [][]editorWorkspaceSnapshot{s.undoWorkspace, s.redoWorkspace} {
		departed := s.workspace
		for i := len(steps) - 1; i >= 0 && steps[i].carried == s.carried; i-- {
			steps[i].departed, departed = departed, steps[i].workspace
		}
	}
	if s.model == nil {
		s.showMission("")
	}
	reopen := opening && s.model != nil && s.inheritTexts(p)
	s.carry(p, from.workspace.Package)
	if reopen {
		if _, err := s.activateWorkspaceMission(p.Selected+1, false, p.Loose); err != nil {
			return err
		}
		s.textRefresh = true
	}
	var saved, base editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	decodeWorkspace(from.savedWorkspace, &base)
	if base.Project != nil {
		saved.Project = base.Project
		saved.Project.Selected = s.workspace.Project.Selected
		saved.Package.ID, saved.Package.Title, saved.Package.Manifest = base.Package.ID, base.Package.Title, base.Package.Manifest
		s.savedWorkspace = workspaceBytes(&saved)
	}
	s.refreshModSelection(false)
	return said
}

// AddressView reads the other map with the live project without showing it.
func (s *mapInspectionEdits) AddressView(shown ui.InspectionEdits) ui.InspectionEdits {
	from, ok := shown.(*mapInspectionEdits)
	if !ok || from.project0() == nil || s.project0() == nil {
		return s
	}
	view := s.editsOver(s.workspace)
	view.carry(from.project0().clone(), from.workspace.Package)
	return view
}

// carry makes project p, with the mod's fields of pack, the project these
// edits hold: this map's row selected in it and its mission fields read
// from that row. Undo and redo steps recorded before it keep the project.
func (s *mapInspectionEdits) carry(p *editorModDocument, pack editorPackageSpec) {
	w := cloneWorkspace(s.workspace)
	key, keyed, loose := "", false, ""
	if m, ok := s.ownMission(p); s.model != nil && ok {
		key, keyed = m.RowID(), m.RowID() != ""
		if !keyed {
			loose = m.Map
		}
	} else if own := s.project0(); s.model != nil && own != nil {
		// Another tab removed this map's row; the map keeps its path.
		loose = own.ownMap()
	}
	p.Selected, p.Loose = -1, loose
	w.Package.ID, w.Package.Title, w.Package.Manifest = pack.ID, pack.Title, mod.CloneManifest(pack.Manifest)
	for i, m := range p.Missions {
		if keyed && m.RowID() == key {
			p.Selected = i
			w.Package = modPackageSpec(m, w.Package)
			break
		}
	}
	w.Project = p
	s.workspace, s.workspaceImage = w, workspaceBytes(w)
	s.carried++
}

// A step's fields return to rows by ID, a changed row list whole if no
// other tab wrote it.
func (p *editorModDocument) restoreMissions(step, left *editorModDocument) error {
	if !slices.EqualFunc(step.Missions, left.Missions, func(a, b mod.Mission) bool { return shownID(a) == shownID(b) }) {
		if !reflect.DeepEqual(p.Missions, left.Missions) {
			return wordErr("editor.mod.err.history")
		}
		p.Missions, p.Selected, p.Loose = step.Missions, step.Selected, step.Loose
		return nil
	}
	for i, row := range step.Missions {
		was := left.Missions[i]
		if reflect.DeepEqual(row, was) {
			continue
		}
		id := shownID(row)
		at := slices.IndexFunc(p.Missions, func(m mod.Mission) bool { return shownID(m) == id })
		if at < 0 {
			return wordErr("editor.mod.err.history")
		}
		now := reflect.ValueOf(&p.Missions[at]).Elem()
		want, old := reflect.ValueOf(row), reflect.ValueOf(was)
		for j := 0; j < now.NumField(); j++ {
			field := now.Field(j)
			if !field.CanSet() || reflect.DeepEqual(want.Field(j).Interface(), old.Field(j).Interface()) {
				continue
			}
			if !reflect.DeepEqual(field.Interface(), old.Field(j).Interface()) {
				return wordErr("editor.mod.err.history")
			}
			field.Set(want.Field(j))
		}
	}
	return nil
}

func sameFile(a, b map[string][]byte, name string) bool {
	x, in := a[name]
	y, held := b[name]
	return in == held && (x == nil) == (y == nil) && bytes.Equal(x, y)
}

// restoreCited deletes no key: another tab may cite it.
func (s *mapInspectionEdits) restoreCited(w *editorWorkspaceState, step, left *editorModDocument) error {
	if !slices.ContainsFunc(textFiles(), func(rel string) bool {
		return !sameFile(step.Files, left.Files, rel) && !sameFile(step.Files, w.Project.Files, rel)
	}) {
		return nil
	}
	var held [3]mod.Data
	for i, d := range []*editorModDocument{step, left, w.Project} {
		var err error
		if held[i], err = s.heldRows(d, nil, textFiles()...); err != nil {
			return err
		}
	}
	want, was, now := held[0].Strings, held[1].Strings, held[2].Strings
	type text struct{ lang, key, value string }
	var texts []text
	for _, key := range textKeys(want) {
		for _, l := range textLanguages() {
			v, old := want[l][key], was[l][key]
			if v != old && now[l][key] == old {
				texts = append(texts, text{l, key, v})
			}
		}
	}
	if len(texts) == 0 {
		return nil
	}
	err := kindFiles{s: s, w: w}.editRows(nil, textFiles(), func(t *mod.Data) error {
		for _, v := range texts {
			if err := (keyText{sets: t.Strings, key: &v.key}).set(v.lang, v.value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return w.Project.citedTexts(s.inspector.pageLanguage())
}

// carriedOver restores the step's map, pages and labels in the current project.
func (s *mapInspectionEdits) carriedOver(step, departed *editorWorkspaceState) (*editorWorkspaceState, error) {
	now := s.project0()
	if step == nil || step.Project == nil || now == nil {
		return step, nil
	}
	w := cloneWorkspace(step)
	p := now.clone()
	pack := s.workspace.Package
	if departed != nil && departed.Project != nil {
		if err := p.restoreMissions(w.Project, departed.Project); err != nil {
			return nil, err
		}
		for _, k := range mod.ManifestKeys {
			if k.Edit != mod.EditNone && k.Name != "id" && reflect.DeepEqual(k.Get(pack.Manifest), k.Get(departed.Package.Manifest)) {
				k.Set(&pack.Manifest, k.Get(w.Package.Manifest))
			}
		}
		if pack.Title == departed.Package.Title {
			pack.Title = w.Package.Title
		}
		left := departed.Project
		names := slices.AppendSeq(slices.Collect(maps.Keys(left.Files)), maps.Keys(step.Project.Files))
		for _, name := range names {
			prior, ok := step.Project.Files[name]
			switch {
			case sameFile(now.Files, left.Files, name):
				if p.Files[name] = prior; !ok {
					delete(p.Files, name)
				}
			case mod.HeldDraft(name) && !slices.Contains(textFiles(), name) && !sameFile(step.Project.Files, left.Files, name) && !sameFile(step.Project.Files, now.Files, name):
				return nil, wordErr("editor.mod.err.history")
			}
		}
		if reflect.DeepEqual(now.Points, left.Points) {
			p.Points = w.Project.Points
		}
		if reflect.DeepEqual(now.Towns, left.Towns) {
			p.Towns = w.Project.Towns
		}
		if reflect.DeepEqual(now.TownRecords, left.TownRecords) {
			p.TownRecords = w.Project.TownRecords
		} else if !reflect.DeepEqual(w.Project.TownRecords, left.TownRecords) && !reflect.DeepEqual(w.Project.TownRecords, now.TownRecords) {
			return nil, wordErr("editor.mod.err.history")
		}
	}
	for _, name := range s.ownDraftNames(p) {
		delete(p.Files, name)
	}
	for _, name := range s.ownDraftNames(step.Project) {
		p.Files[name] = bytes.Clone(step.Project.Files[name])
	}
	s.keepOtherDrafts(p, now)
	w.Project = p
	if departed != nil && departed.Project != nil {
		if err := s.restoreCited(w, step.Project, departed.Project); err != nil {
			return nil, err
		}
	}
	w.Package.ID, w.Package.Title, w.Package.Manifest = pack.ID, pack.Title, mod.CloneManifest(pack.Manifest)
	if p.Selected >= 0 && p.Selected < len(p.Missions) {
		w.Package = modPackageSpec(p.Missions[p.Selected], w.Package)
	}
	return w, nil
}

// undoes reports that workspace w differs from the one held. Each open map's
// draft file is left out: it follows the map, which changes with the model.
func (s *mapInspectionEdits) undoes(w *editorWorkspaceState) bool {
	a, b := cloneWorkspace(w), cloneWorkspace(s.workspace)
	if a == nil || b == nil || a.Project == nil || b.Project == nil {
		return true
	}
	for _, v := range []*editorWorkspaceState{a, b} {
		for _, t := range s.openEdits() {
			if m, ok := t.ownMission(v.Project); ok {
				delete(v.Project.Files, draftPlace(m).Map)
			}
		}
	}
	return !sameTexts(a, b) || !sameWorkspace(workspaceBytes(a), workspaceBytes(b))
}

// wholeStep is the workspace an undo or redo step that changes which map
// these edits hold restores: the step's project, rows and selection as it
// held them, with the drafts the other open maps have now.
func (s *mapInspectionEdits) wholeStep(step *editorWorkspaceState) *editorWorkspaceState {
	now := s.project0()
	if step == nil || step.Project == nil || now == nil {
		return step
	}
	w := cloneWorkspace(step)
	s.keepOtherDrafts(w.Project, now)
	return w
}

func (s *mapInspectionEdits) keepOtherDrafts(p, now *editorModDocument) {
	for _, t := range s.openEdits() {
		if t == s {
			continue
		}
		for _, name := range t.ownDraftNames(p) {
			delete(p.Files, name)
		}
		for _, name := range t.ownDraftNames(now) {
			p.Files[name] = bytes.Clone(now.Files[name])
		}
	}
}

// heldDrafts takes the other open maps' drafts out of the project these
// edits hold, so a save writes this map and the mod and leaves the other
// maps' files as they are. It answers the drafts taken and the workspace as
// it was.
func (s *mapInspectionEdits) heldDrafts() (map[string][]byte, *editorWorkspaceState) {
	was := s.workspace
	d := s.project0()
	if d == nil {
		return nil, was
	}
	own := s.ownDraftNames(d)
	held := map[string][]byte{}
	for _, t := range s.openEdits() {
		if t == s {
			continue
		}
		for _, name := range t.ownDraftNames(d) {
			if !slices.Contains(own, name) {
				held[name] = d.Files[name]
			}
		}
	}
	if len(held) == 0 {
		return nil, was
	}
	w := cloneWorkspace(was)
	for name := range held {
		delete(w.Project.Files, name)
	}
	s.workspace = w
	return held, was
}

// MapSource is the path the map is saved at.
func (s *mapInspectionEdits) MapSource() string { return s.source }

// returnDrafts puts the held drafts back into the project a save left, at
// the paths the save's move c gave their files. The save of the mod at from
// went into to: every other open map, and each step of every open map's
// history, that names a file of from names that file's place in to.
func (s *mapInspectionEdits) returnDrafts(held map[string][]byte, c mod.LayoutChange, from, to string, prior *editorMod) {
	moved := func(name string) string {
		for _, mv := range c.Moves {
			if namefold.ModTree(name) == namefold.ModTree(mv.From) {
				return mv.To
			}
		}
		return name
	}
	retain := func(name string) {
		if prior == nil || name == "" {
			return
		}
		key := namefold.ModTree(moved(name))
		if sum, seen := prior.snapshot[namefold.ModTree(name)]; seen {
			s.inspector.mod.snapshot[key] = sum
		} else {
			delete(s.inspector.mod.snapshot, key)
		}
	}
	follow := func(path string) string {
		rel, err := filepath.Rel(from, path)
		if err != nil || !filepath.IsLocal(rel) || sameSaveName(from, to) && moved(filepath.ToSlash(rel)) == filepath.ToSlash(rel) {
			return path
		}
		return filepath.Join(to, filepath.FromSlash(moved(filepath.ToSlash(rel))))
	}
	for _, t := range s.openEdits() {
		if t != s {
			retain(prior.pathIn(t.source))
			t.source = follow(t.source)
		}
		for _, history := range [][]editorWorkspaceSnapshot{t.undoWorkspace, t.redoWorkspace} {
			for i := range history {
				history[i].source = follow(history[i].source)
			}
		}
	}
	if len(held) == 0 {
		return
	}
	for name, b := range held {
		retain(name)
		s.workspace.Project.Files[moved(name)] = b
	}
	s.workspaceImage = workspaceBytes(s.workspace)
}

// modOfMap is the folder of the mod a map file lies in: the nearest ancestor
// folder holding the manifest; empty for a map in none.
func modOfMap(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return ""
	}
	for d := filepath.Dir(abs); ; {
		if fi, err := os.Lstat(filepath.Join(d, mod.ManifestName)); err == nil && hostfile.IsFile(fi) {
			return d
		}
		up := filepath.Dir(d)
		if up == d {
			return ""
		}
		d = up
	}
}

// OtherMod reports that the map file source lies in a mod other than the open
// one, so opening it leaves the open mod.
func (s *mapInspectionEdits) OtherMod(source string) bool {
	x := s.inspector
	dir := modOfMap(source)
	if dir == "" || x.mod != nil && sameSaveName(x.mod.dir, dir) {
		return false
	}
	barred, _ := x.barredInInstall(dir)
	return !barred
}

// joinMapMod makes the mod the host map file lies in the editor's mod, by the
// one open route SetMod, as the mod window does; nothing is reopened when it
// is open already. A map in no mod or in the install opens as it is. It
// returns the note for a mod that did not open.
func (x *MapInspector) joinMapMod(file string) string {
	dir := modOfMap(file)
	if dir == "" || x.mod != nil && sameSaveName(x.mod.dir, dir) {
		return ""
	}
	if barred, _ := x.barredInInstall(dir); barred {
		return ""
	}
	old := x.mod
	if err := x.SetMod(dir); err != nil {
		x.setEditorMod(old)
		if strings.Contains(err.Error(), dir) {
			return err.Error()
		}
		return fmt.Sprintf(x.word("editor.mod.err.folder"), dir, err)
	}
	if rel, err := filepath.Rel(dir, file); err == nil {
		rel = namefold.ModTree(filepath.ToSlash(rel))
		for _, m := range x.mod.missions.Missions {
			if m.Map != "" && namefold.ModTree(m.Map) == rel {
				x.mod.selected = m.RowID()
				break
			}
		}
	}
	return ""
}

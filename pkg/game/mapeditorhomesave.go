package game

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// The save routes of a map's two homes. A map of no mod is written to its own
// file (save). A map of a mod is written by the mod's one writer
// (saveWorkspacePackage), alone with its texts or with all of the mod. A map
// changes its home only by AddToMod, MakeMod and New mod (changeHome).

// SaveMapInMod saves the open map and its texts in the mod; the mod's other
// unsaved work stays unsaved.
func (s *mapInspectionEdits) SaveMapInMod() (_ string, said error) {
	defer s.worded(&said)
	return s.settleSave(s.saveOverMission(true, true))
}

// SaveIntoMod saves the whole mod: its pages, the open map and every other
// open map with unsaved changes.
func (s *mapInspectionEdits) SaveIntoMod() (_ string, said error) {
	defer s.worded(&said)
	return s.saveWholeMod(nil)
}

// SaveIntoModWithout is SaveIntoMod but for the open maps of left, whose
// changes the author chose not to save.
func (s *mapInspectionEdits) SaveIntoModWithout(left []ui.InspectionEdits) (_ string, said error) {
	defer s.worded(&said)
	return s.saveWholeMod(left)
}

// saveWholeMod is SaveIntoModWithout before its refusal is worded.
func (s *mapInspectionEdits) saveWholeMod(left []ui.InspectionEdits) (string, error) {
	if err := s.rowsHaveMaps(left); err != nil {
		s.startSave()
		s.savedWhole = true
		return s.settleSave("", err)
	}
	target, err := s.saveOverMission(false, true)
	if err == nil {
		s.saveOtherMaps(left)
	}
	return s.settleSave(target, err)
}

func (s *mapInspectionEdits) rowsHaveMaps(left []ui.InspectionEdits) error {
	d := s.project0()
	if m := s.inspector.mod; d == nil || m == nil || m.packed {
		return nil
	}
	for _, row := range d.Missions {
		if row.Off || row.Map == "" || strings.Contains(row.DeclaredMap(), "{") {
			continue
		}
		name, drafted := s.draftName(d, row.Map)
		tab := s.openMapAt(row.Map)
		if slices.ContainsFunc(d.Original, func(h mod.Mission) bool { return h.RowID() == row.RowID() && h.Map == row.Map }) {
			continue
		}
		if tab == s || tab != nil && tab.MapDirty() && !slices.Contains(left, ui.InspectionEdits(tab)) {
			continue
		}
		if tab == nil && drafted && d.Files[name] != nil {
			continue
		}
		if !(tab == nil && drafted) && s.modDiskBytes(row.Map) != nil {
			continue
		}
		return wordErr("editor.mod.err.rowmap", row.RowID(), row.Map)
	}
	return nil
}

func (s *mapInspectionEdits) draftName(d *editorModDocument, rel string) (string, bool) {
	for name := range d.Files {
		if namefold.ModTree(name) == namefold.ModTree(rel) {
			return name, true
		}
	}
	return rel, false
}

// saveOtherMaps saves each other open map with unsaved changes, but those of
// left, as a save of that map alone does, the project carried to it and back. A
// map that does not write is a part the save left out.
func (s *mapInspectionEdits) saveOtherMaps(left []ui.InspectionEdits) {
	var open []ui.InspectionEdits
	for _, t := range s.openEdits() {
		open = append(open, t)
	}
	last := s
	for _, o := range open {
		t := o.(*mapInspectionEdits)
		if t == s || t.model == nil || !t.MapDirty() || slices.Contains(left, o) {
			continue
		}
		err := t.Shown(last, open)
		if err == nil {
			last = t
			_, err = t.saveOverMission(true, false)
			s.addSaveNote(t.saveNote)
			s.saveProblems = append(s.saveProblems, t.saveProblems...)
			s.left = append(s.left, t.left...)
			if t.replaced != "" {
				s.replaced = t.replaced
			}
			if t.unwritten != nil {
				s.unwritten, t.unwritten = t.unwritten, nil
			}
		}
		if err != nil {
			s.unwritten = err
			s.leaveOut(ui.LeftPart{Map: t.source}, err)
			continue
		}
		s.others = append(s.others, t.source)
	}
	if last != s {
		if err := s.Shown(last, open); err != nil {
			s.unwritten = err
		}
	}
}

// leaveOut notes a part the running save could not write, and why.
func (s *mapInspectionEdits) leaveOut(p ui.LeftPart, why error) {
	p.Why = s.inspector.inLanguage(why).Error()
	s.left = append(s.left, p)
}

// LeftParts are the parts the last save did not write, and the folder of the
// recovery copy that holds them.
func (s *mapInspectionEdits) LeftParts() ([]ui.LeftPart, string) { return s.left, s.leftCopy }

// leftAll is every part a refused save was to write.
func (s *mapInspectionEdits) leftAll(why error) {
	s.left = nil
	if !s.savedWhole {
		s.leaveOut(ui.LeftPart{Map: s.source}, why)
		return
	}
	for _, t := range s.openEdits() {
		if t.model != nil && t.MapDirty() {
			s.leaveOut(ui.LeftPart{Map: t.source}, why)
		}
	}
	for _, p := range s.UnsavedParts() {
		s.leaveOut(ui.LeftPart{UnsavedPart: p}, why)
	}
}

// modRest is the unsaved work of a mod that a save of one map leaves alone.
type modRest struct {
	was   *editorWorkspaceState
	image []byte
	own   []string // the drafts that are the map's
	row   string   // the map's row
	loose string   // the map's path when the mod's rows on the disk do not name it
}

// takeMapAlone makes the workspace hold the mod as the last save left it with
// the open map and its texts as they are now, and answers what it took out;
// nil when nothing else is unsaved. A row whose map gets its file only now
// goes with the map.
func (s *mapInspectionEdits) takeMapAlone() *modRest {
	d := s.project0()
	if d == nil || len(s.UnsavedParts()) == 0 {
		return nil
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	p := saved.Project
	m, ok := s.ownMission(d)
	if p == nil || !ok {
		return nil
	}
	rest := &modRest{was: s.workspace, image: s.workspaceImage, own: s.ownDraftNames(d), row: m.RowID()}
	rest.own = append(rest.own, s.ownDraftNames(p)...)
	if p.Files == nil {
		p.Files = map[string][]byte{}
	}
	maps.DeleteFunc(p.Files, func(name string, _ []byte) bool { return slices.Contains(rest.own, name) })
	for _, name := range rest.own {
		if b, held := d.Files[name]; held {
			p.Files[name] = b
		}
	}
	p.Selected, p.Loose = -1, m.Map
	for i, row := range p.Missions {
		if rest.row != "" && row.RowID() == rest.row && row.Map == m.Map {
			p.Selected, p.Loose = i, ""
		}
	}
	pack := saved.Package
	switch {
	case p.Selected >= 0:
		pack = modPackageSpec(p.Missions[p.Selected], pack)
	case m.Map == "":
		p.Missions, p.Points, p.Selected = d.clone().Missions, mod.CloneMissionPoints(d.Points), d.Selected
		row := modPackageSpec(d.Missions[d.Selected], s.workspace.Package)
		row.ID, row.Title, row.Manifest = pack.ID, pack.Title, pack.Manifest
		pack = row
	}
	rest.loose = p.Loose
	w := cloneWorkspace(s.workspace)
	w.Project, w.Package = p, pack
	s.workspace = w
	return rest
}

// giveBack puts the rest of the mod back over what the save of the map left;
// c is the move that save made of the mod's files.
func (r *modRest) giveBack(s *mapInspectionEdits, c mod.LayoutChange) {
	w := cloneWorkspace(s.workspace)
	p, kept := w.Project, r.was.Project.clone()
	maps.DeleteFunc(p.Files, func(name string, _ []byte) bool {
		_, held := kept.Files[name]
		return !held && !slices.Contains(r.own, name)
	})
	for name, b := range kept.Files {
		if slices.Contains(r.own, name) {
			continue
		}
		for _, mv := range c.Moves {
			if namefold.ModTree(name) == namefold.ModTree(mv.From) {
				name = mv.To
			}
		}
		p.Files[name] = b
	}
	now := p.ownMap()
	p.Missions = c.Rebase(kept.Missions)
	for i := range p.Missions {
		if row := &p.Missions[i]; r.row != "" && row.RowID() == r.row && (row.Map == "" || row.Map == r.loose) {
			row.Map = now
		}
	}
	p.Selected, p.Points, p.Towns, p.TownRecords = kept.Selected, kept.Points, kept.Towns, kept.TownRecords
	if p.Selected < 0 {
		p.Loose = now
	} else {
		p.Loose = ""
	}
	w.Package = r.was.Package
	s.workspace, s.workspaceImage = w, workspaceBytes(w)
}

// LeavesMod reports that source is no map of the open mod, so opening it
// closes the mod. A map file of another mod opens that mod in its place.
func (s *mapInspectionEdits) LeavesMod(source string) bool {
	return s.inspector != nil && s.inspector.leavesMod(source) && !s.OtherMod(source)
}

func (x *MapInspector) leavesMod(source string) bool {
	if x.mod == nil || x.mod.pathIn(source) != "" {
		return false
	}
	_, named := x.mod.entryFor(source)
	return !named
}

// openHome is the window's opener of a map: a map of no mod, or of another,
// closes the open mod, so the editor holds one home at a time. A map that
// does not open leaves the mod open. The recovery copy of the work left stays.
func (x *MapInspector) openHome(source string) (*ui.InspectionDocument, error) {
	old := x.mod
	leaves := x.leavesMod(source)
	if leaves {
		x.setEditorMod(nil)
	}
	d, err := x.Open(source)
	if err != nil && leaves {
		x.setEditorMod(old)
	} else if leaves {
		x.leaveRecovery()
	}
	return d, err
}

// SaveAs writes the map to path. In a mod's folder it makes the map that
// mod's; from a mod to any other place it writes a copy, and the map stays
// the mod's. Another map that lies at path is written over, and kept beside
// the recovery copies. The map file is the save: a part the editor cannot write beside
// it, the texts folder or its pages, is left out and named by SaveNote.
func (s *mapInspectionEdits) SaveAs(path string) (_ string, said error) {
	defer s.worded(&said)
	x := s.inspector
	if path != "" && !filepath.IsAbs(path) {
		if maps, _ := x.mapsFolder(); maps != "" {
			path = filepath.Join(maps, path)
		}
	}
	if own, ok := s.OwnFile(); ok && (sameSaveFile(path, own) || s.model != nil && sameSaveFile(s.savePath(path), own)) {
		return s.settleSave(s.saveInPlace())
	}
	s.startSave()
	in := s.inModHome()
	switch dir := s.modToHold(path); {
	case dir == "" && in:
		return s.settleSave(s.saveCopy(path))
	case dir == "":
		return s.settleSave(s.saveOver(path))
	case in:
		return s.settleSave(s.saveAsInMod(path))
	default:
		return s.settleSave(s.addToMod(dir, path))
	}
}

// modToHold is the folder of the mod a save of the map at path puts it in:
// the open mod of a map of a mod, any mod the editor may write for a map of
// none; empty for a plain file.
func (s *mapInspectionEdits) modToHold(path string) string {
	x := s.inspector
	dir := modOfMap(path)
	if dir == "" {
		return ""
	}
	if s.inModHome() {
		if sameSaveName(dir, x.mod.dir) {
			return x.mod.dir
		}
		return ""
	}
	if barred, _ := x.barredInInstall(dir); barred || mod.Load(dir).Err != nil {
		return ""
	}
	return dir
}

// saveCopy writes the map of a mod to path outside it; what is unsaved in the
// mod stays unsaved.
func (s *mapInspectionEdits) saveCopy(path string) (string, error) {
	was := *s
	target, err := s.saveOver(path)
	note, problems, unwritten, left, replaced := s.saveNote, s.saveProblems, s.unwritten, s.left, s.replaced
	*s = was
	s.saveNote, s.saveProblems, s.unwritten, s.left, s.replaced = note, problems, unwritten, left, replaced
	if err != nil {
		return "", err
	}
	s.copied = target
	return s.source, nil
}

// newInMod is the path in the open mod of path, where a save may make the
// open map's file, and what the save writes over there, nil for nothing.
func (s *mapInspectionEdits) newInMod(path string) (string, *replacedMap, error) {
	x, root := s.inspector, ""
	if x.archives != nil {
		root = x.archives.Root
	}
	if _, _, err := editedMapTarget(root, s.source, path, false, x.modWriteGrants()...); err != nil {
		return "", nil, err
	}
	rel := s.savePath(x.mod.pathIn(path))
	at := slices.IndexFunc(x.mod.files, func(name string) bool { return namefold.ModTree(name) == namefold.ModTree(rel) })
	if at >= 0 {
		rel = x.mod.files[at] // the rows name the file by its spelling there
	}
	over, err := s.keepReplaced(filepath.Join(x.mod.dir, filepath.FromSlash(rel)), x.modWriteGrants()...)
	return rel, over, err
}

// saveAsInMod makes path, a file in the open mod's folder, the open map's
// place, and saves it there. The file it was opened from keeps what the disk
// has.
func (s *mapInspectionEdits) saveAsInMod(path string) (_ string, said error) {
	rel, over, err := s.newInMod(path)
	if err != nil {
		return "", err
	}
	defer func() {
		if said != nil {
			over.forget()
		}
	}()
	was := *s
	w := cloneWorkspace(s.workspace)
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	for _, v := range []*editorWorkspaceState{w, &saved} {
		if v.Project == nil {
			return "", wordErr("editor.mod.err.nofoldername")
		}
		for _, name := range s.ownDraftNames(v.Project) {
			delete(v.Project.Files, name)
		}
		v.chooseHeldRow("", rel)
	}
	if _, err := s.draftOpenMap(w.Project, rel); err != nil {
		return "", err
	}
	s.syncModDocument(w, w.Pages, w.Variables, false)
	over.draftClear(w.Project, rel)
	s.workspace, s.workspaceImage, s.savedWorkspace = w, workspaceBytes(w), workspaceBytes(&saved)
	target, err := s.saveIntoMod(true)
	if err != nil {
		s.workspace, s.workspaceImage, s.savedWorkspace = was.workspace, was.workspaceImage, was.savedWorkspace
		return "", err
	}
	s.followHome(was.undoWorkspace, was.redoWorkspace, was.workspaceHistory)
	s.noteReplaced(over)
	return target, nil
}

// AddToMod copies the open map of no mod with its texts into the mod at dir
// and makes the copy the open map. The map's first file stays as it is. A
// refusal is no failed save: the map stays where it was, as it was.
func (s *mapInspectionEdits) AddToMod(dir string) (_ string, said error) {
	defer s.worded(&said)
	target, err := s.addToMod(dir, "")
	if err != nil {
		return "", err
	}
	return s.settleSave(target, nil)
}

// addToMod is AddToMod with the file the copy takes, or the next free one of
// the mod with path empty.
func (s *mapInspectionEdits) addToMod(dir, path string) (string, error) {
	s.startSave()
	x := s.inspector
	if s.model == nil || s.inModHome() {
		return "", wordErr("editor.mod.err.nomaptoadd")
	}
	return s.changeHome(func(*madeFolders) (_ string, said error) {
		if err := s.prepareWorkspace(); err != nil {
			return "", err
		}
		if err := x.SetMod(dir); err != nil {
			return "", err
		}
		s.joinMod()
		if err := s.writableMod(); err != nil {
			return "", err
		}
		if err := s.prepareWorkspace(); err != nil {
			return "", err
		}
		rel := ""
		var over *replacedMap
		if path != "" {
			var err error
			if rel, over, err = s.newInMod(path); err != nil {
				return "", err
			}
			defer func() {
				if said != nil {
					over.forget()
				}
			}()
		}
		w := cloneWorkspace(s.workspace)
		if err := s.addOpenMap(w, rel); err != nil {
			return "", err
		}
		if over != nil && w.Project.Loose == rel {
			w.chooseHeldRow("", rel) // the row that ran the old map runs this one
		}
		s.syncModDocument(w, w.Pages, w.Variables, false)
		over.draftClear(w.Project, rel)
		// The game's text file with the map's lines goes along. A mod that
		// holds another one takes no such map: one of the two would be lost.
		if text, b, edited := s.editedSection(w); edited {
			if held := s.modDiskBytes(text); !bytes.Equal(held, b) && (held != nil || slices.Contains(x.mod.files, text)) {
				return "", wordErr("editor.err.textheld", text)
			}
			w.Project.Files[text] = b
		}
		s.workspace, s.workspaceImage = w, workspaceBytes(w)
		target, err := s.saveIntoMod(true)
		if err == nil {
			s.noteReplaced(over)
		}
		return target, err
	})
}

// madeFolders are the folders one change of home made: the new mod's, and the
// mods folder when there was none.
type madeFolders struct{ mods, mod string }

// drop removes the folders again: the mod's with what the change wrote into
// it, the mods folder only while it is empty.
func (m madeFolders) drop() {
	if m.mod != "" {
		_ = os.RemoveAll(m.mod)
	}
	if m.mods != "" {
		_ = os.Remove(m.mods)
	}
}

// changeHome runs move, which makes the open map of no mod a map of a mod. It
// is no step of the history: the steps before it stay and undo the map's
// content at its new place. A refusal leaves the map as it was, of no mod, and
// takes away the folders move made.
func (s *mapInspectionEdits) changeHome(move func(*madeFolders) (string, error)) (string, error) {
	x := s.inspector
	mods, was, made := x.mod, *s, madeFolders{}
	was.undoWorkspace, was.redoWorkspace = slices.Clone(s.undoWorkspace), slices.Clone(s.redoWorkspace)
	if s.workspace != nil {
		s.workspace = cloneWorkspace(s.workspace) // the move writes in it; was keeps its own
	}
	target, err := move(&made)
	if err != nil {
		x.setEditorMod(mods)
		*s = was
		s.startSave()
		made.drop()
		return "", err
	}
	s.followHome(was.undoWorkspace, was.redoWorkspace, was.workspaceHistory)
	return target, nil
}

// ModPlaces are the mods the open map can be added to: those of the mods
// folder, and dir when it is given, each with the path the copy would take.
func (s *mapInspectionEdits) ModPlaces(dir string) (out []ui.ModPlace, said error) {
	defer s.worded(&said)
	x := s.inspector
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	var rows []openModRow
	if mods := x.modsFolder(); mods != "" {
		rows, _ = x.openableMods(mods)
	}
	if dir != "" {
		if filepath.Base(dir) == mod.ManifestName {
			dir = filepath.Dir(dir)
		}
		e := mod.Load(dir)
		if e.Err != nil {
			return nil, wordErr("editor.mod.err.folder", dir, e.Err)
		}
		rows = slices.DeleteFunc(rows, func(r openModRow) bool { return sameSaveName(r.entry.Dir, dir) })
		rows = slices.Insert(rows, 0, openModRow{entry: e, label: modLabel(e)})
	}
	own, _ := s.OwnFile()
	for _, r := range rows {
		tree, err := mod.OpenTree(r.entry.Dir)
		if err != nil || r.entry.Err != nil || tree.Packed() {
			continue
		}
		if barred, _ := x.barredInInstall(r.entry.Dir); barred {
			continue
		}
		files, err := tree.Draft().Files()
		if err != nil {
			continue
		}
		place := ui.ModPlace{Label: r.label, Path: r.entry.Dir, Own: own, Changed: changedAt(tree, files)}
		for _, name := range files {
			if isMapExt(filepath.Ext(name), namefold.HostEqual) {
				place.Maps++
			}
		}
		place.Copy = filepath.Join(r.entry.Dir, filepath.FromSlash(s.savePath(s.place().Free(files).Map)))
		out = append(out, place)
	}
	return out, nil
}

// changedAt is the time the newest of files was written.
func changedAt(tree mod.Tree, files []string) (at time.Time) {
	for _, name := range files {
		if st, err := tree.Stat(name); err == nil && st.ModTime().After(at) {
			at = st.ModTime()
		}
	}
	return at
}

// NewModPlace is the folder MakeMod makes for the open map; empty for none.
func (s *mapInspectionEdits) NewModPlace() string {
	_, dir := s.autoModName()
	return dir
}

// MakeMod makes a mod of the open map of no mod: a new mod folder holding a
// copy of the map with its texts and one mission that plays it.
func (s *mapInspectionEdits) MakeMod() (_ string, said error) {
	defer s.worded(&said)
	s.startSave()
	if s.inspector.mod != nil || s.model == nil {
		return "", wordErr("editor.mod.err.nomaptoadd")
	}
	target, err := s.changeHome(s.makeMod)
	if err != nil {
		return "", err
	}
	return s.settleSave(target, nil)
}

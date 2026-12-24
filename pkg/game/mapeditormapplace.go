package game

import (
	"bytes"
	"fmt"
	"maps"
	"path/filepath"

	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// pathIn is the path in the mod of the host file source, as the mod's file
// list spells it, whether source names the file by another case, by a link or
// by a short name; empty for a file outside the mod's folder.
func (m *editorMod) pathIn(source string) string {
	if m == nil || ui.ParseMapSource(source).Kind != ui.SourceHost {
		return ""
	}
	found := ""
	for _, resolve := range []func(string) (string, error){filepath.Abs, physicalFile} {
		dir, err := resolve(m.dir)
		if err != nil {
			continue
		}
		file, err := resolve(source)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			continue
		}
		rel = filepath.ToSlash(rel)
		for _, name := range m.files {
			if namefold.ModTree(name) == namefold.ModTree(rel) {
				return name
			}
		}
		if found == "" {
			found = rel
		}
	}
	return found
}

// physicalFile is path with its links and short names resolved; of a file
// that does not exist, the folder's are.
func physicalFile(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if p, err := editorPhysicalDirectory(abs); err == nil {
		return p, nil
	}
	dir, err := editorPhysicalDirectory(filepath.Dir(abs))
	return filepath.Join(dir, filepath.Base(abs)), err
}

// unplacedMap reports that the project names the open map neither by a row
// nor by a path in the mod.
func (s *mapInspectionEdits) unplacedMap() bool {
	return s.looseMap() && s.project0().Loose == ""
}

// openMapPlace is the one rule of where the open map belongs while a mod is
// open; Save, Publish and test play ask it. rel is its path in the mod: the
// row's, the one held for a map no row names, or the file's own when it lies
// in the mod's folder. file is the map's own file outside the mod, which a
// save writes where it is. With neither, the map has no file a save may write
// (a new map, an install's, a packed mod's) and takes the next free place in
// the mod (draftOpenMap).
func (s *mapInspectionEdits) openMapPlace() (rel, file string) {
	if !s.unplacedMap() {
		if d := s.project0(); d != nil {
			rel = d.ownMap()
		}
		return rel, ""
	}
	if rel = s.inspector.mod.pathIn(s.source); rel == "" {
		file, _ = s.OwnFile()
	}
	return rel, file
}

// holdOpenMap makes w hold the open map at rel, as the row that names rel or
// as a map no row names, or, with rel empty, at the next free place of the
// mod. The map's unsaved pages, labels and dialogues become drafts there.
func (s *mapInspectionEdits) holdOpenMap(w *editorWorkspaceState, rel string) error {
	if rel == "" {
		if err := s.addOpenMap(w); err != nil {
			return err
		}
		s.syncModDocument(w, w.Pages, w.Variables, false)
		return nil
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	w.chooseHeldRow("", rel)
	s.syncModDocument(w, saved.Pages, saved.Variables, false)
	return nil
}

// openMapUnsaved reports that the open map or its texts differ from its
// file. A new map has no file.
func (s *mapInspectionEdits) openMapUnsaved() bool {
	if ui.ParseMapSource(s.source).Kind == ui.SourceNew {
		return true
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	return !bytes.Equal(s.saved, s.model.Bytes()) || s.TextsInside() != s.savedInside || !sameTexts(s.workspace, &saved)
}

// sameTexts reports that a and b hold the same pages, labels and dialogues.
func sameTexts(a, b *editorWorkspaceState) bool {
	return maps.EqualFunc(a.Pages, b.Pages, bytes.Equal) && maps.Equal(a.Variables, b.Variables) &&
		maps.EqualFunc(a.Dialogues, b.Dialogues, bytes.Equal)
}

// textsOf is the workspace image with the pages, labels and dialogues of
// from: what is saved when the mod and the open map are saved apart.
func textsOf(image, from []byte) []byte {
	var w, texts editorWorkspaceState
	decodeWorkspace(image, &w)
	decodeWorkspace(from, &texts)
	w.Pages, w.Variables, w.Dialogues = texts.Pages, texts.Variables, texts.Dialogues
	return workspaceBytes(&w)
}

// openMapSave is the open map's part in one save of the mod.
type openMapSave struct {
	s     *mapInspectionEdits
	from  string                // the map's source before the save
	was   *editorWorkspaceState // the workspace before the map took its place; nil when it had one
	image []byte
	rel   string // the free place the map took in the mod
	file  string // the map's own file outside the mod, written
}

// placeOpenMap gives the open map its place before the mod is saved: a map
// outside the mod is written to its own file, any other map the project does
// not name yet is held at openMapPlace. An unchanged map outside the mod
// stays as it is.
func (s *mapInspectionEdits) placeOpenMap() (openMapSave, error) {
	p := openMapSave{s: s, from: s.source}
	if !s.unplacedMap() {
		return p, nil
	}
	rel, file := s.openMapPlace()
	if rel == "" && !s.openMapUnsaved() {
		return p, nil
	}
	if file != "" {
		saved, note := s.savedWorkspace, s.saveNote
		if _, err := s.saveInPlace(); err != nil {
			// The mod is still written; the map goes into the recovery copy.
			s.saveNote, s.unwritten = note, err
			s.addSaveNote(fmt.Sprintf(s.inspector.word("editor.save.mapleft"), file, s.inspector.inLanguage(err)))
			return p, nil
		}
		// The map's save leaves the mod's own changes unsaved.
		s.savedWorkspace = textsOf(saved, s.savedWorkspace)
		own := s.saveNote
		s.saveNote = note
		s.addSaveNote(own)
		p.file = s.source
		return p, nil
	}
	w := cloneWorkspace(s.workspace)
	if err := s.holdOpenMap(w, rel); err != nil {
		return p, err
	}
	if rel == "" {
		p.rel = w.Project.Loose
	}
	p.was, p.image = s.workspace, s.workspaceImage
	s.workspace, s.workspaceImage = w, workspaceBytes(w)
	return p, nil
}

// done ends the save of the mod with its answer err: a refused save gives
// back the place the map took, or says that the map alone is saved; a save
// that wrote the map outside its folder names the path.
func (p openMapSave) done(err error) error {
	s := p.s
	switch {
	case err != nil && p.file != "":
		return wordErr("editor.mod.err.mapsaved", p.file, err)
	case err != nil:
		if p.was != nil {
			s.workspace, s.workspaceImage = p.was, p.image
		}
		return err
	case p.file != "":
		s.addSaveNote(fmt.Sprintf(s.inspector.word("editor.save.mapown"), p.file, s.inspector.mod.dir))
	case p.rel != "":
		s.addSaveNote(fmt.Sprintf(s.inspector.word("editor.save.mapinmod"), p.rel))
	}
	s.followPlace(p.from)
	return nil
}

// followPlace makes the undo and redo steps that hold the open map at from,
// outside the mod, hold it at the place in the mod a save gave it: the next
// save past an undo writes that file and makes no second copy.
func (s *mapInspectionEdits) followPlace(from string) {
	own := s.project0()
	if own == nil || own.ownMap() == "" || sameSaveName(from, s.source) {
		return
	}
	for _, history := range [][]editorWorkspaceSnapshot{s.undoWorkspace, s.redoWorkspace} {
		for i := range history {
			h := &history[i]
			if h.workspace == nil || h.workspace.Project == nil || h.workspace.Project.Selected >= 0 || h.workspace.Project.Loose != "" || !sameSaveName(h.source, from) {
				continue
			}
			w := cloneWorkspace(h.workspace)
			if s.holdOpenMap(w, own.ownMap()) == nil {
				h.workspace, h.source = w, s.source
			}
		}
	}
}

// addSaveNote adds note to what the save says it did.
func (s *mapInspectionEdits) addSaveNote(note string) {
	if s.saveNote != "" && note != "" {
		s.saveNote += ". "
	}
	s.saveNote += note
}

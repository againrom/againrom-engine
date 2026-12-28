package game

import (
	"bytes"
	"maps"
	"path"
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
// nor by a path in the mod: the map is no map of the mod.
func (s *mapInspectionEdits) unplacedMap() bool {
	return s.looseMap() && s.project0().Loose == ""
}

// sameTexts reports that a and b hold the same pages, labels and dialogues.
func sameTexts(a, b *editorWorkspaceState) bool {
	return maps.EqualFunc(a.RecordPages, b.RecordPages, bytes.Equal) && maps.EqualFunc(a.Pages, b.Pages, bytes.Equal) && maps.Equal(a.Variables, b.Variables) &&
		maps.EqualFunc(a.Dialogues, b.Dialogues, bytes.Equal)
}

// textsOf is the workspace image with the pages, labels and dialogues of
// from: what is saved when the mod is saved and the open map is none of it.
func textsOf(image, from []byte) []byte {
	var w, texts editorWorkspaceState
	decodeWorkspace(image, &w)
	decodeWorkspace(from, &texts)
	w.Pages, w.Variables, w.Dialogues, w.RecordPages = texts.Pages, texts.Variables, texts.Dialogues, texts.RecordPages
	return workspaceBytes(&w)
}

func (s *mapInspectionEdits) followFile(target string) {
	if target == s.source {
		return
	}
	for _, steps := range [][]editorWorkspaceSnapshot{s.undoWorkspace, s.redoWorkspace} {
		for i := range steps {
			if steps[i].source == s.source {
				steps[i].source = target
			}
		}
	}
	s.source = target
}

// followHome makes undo and redo the history of the open map before it took
// its place in the mod. Each step holds its own cells and texts at that place,
// in the project as it stands now: it takes back what the map holds, never
// where the map lies.
func (s *mapInspectionEdits) followHome(undo, redo []editorWorkspaceSnapshot, history bool) {
	own := s.project0()
	if own == nil || own.ownMap() == "" {
		return
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	texts := path.Join(mapTextFolder(own.ownMap()), s.inspector.pageLanguage())
	s.undoWorkspace, s.redoWorkspace, s.workspaceHistory = undo, redo, history
	for _, steps := range [][]editorWorkspaceSnapshot{undo, redo} {
		for i := range steps {
			h := &steps[i]
			w := cloneWorkspace(s.workspace)
			if step := cloneWorkspace(h.workspace); step != nil {
				step.Project, step.Package = w.Project, w.Package
				w = step
			}
			for name := range saved.Dialogues {
				if _, held := w.Dialogues[name]; !held {
					if w.Dialogues == nil {
						w.Dialogues = map[string][]byte{}
					}
					w.Dialogues[name] = nil
				}
			}
			s.syncModDocument(w, saved.Pages, saved.Variables, false)
			for name := range saved.Pages {
				rel := path.Join(texts, name)
				if _, section := s.sectionPage(w, name); w.Pages[name] == nil && !section && s.modDiskBytes(rel) != nil {
					w.Project.Files[rel] = nil
				}
			}
			h.workspace, h.source, h.carried = w, s.source, s.carried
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

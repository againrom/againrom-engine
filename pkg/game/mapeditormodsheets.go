package game

import (
	"errors"
	"io/fs"
	"maps"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/render/terrain"
)

// leavesSheet reports a file of files/ the project does not read when the mod
// opens: a picture sheet, a frame of one or a ground strip of a mod that
// brings sharper pictures. A project without a draft of it means the file on
// the disk.
func (m *editorMod) leavesSheet(rel string) bool {
	if m == nil || !m.sheetsOnDisk || !strings.HasPrefix(namefold.ModTree(rel), mod.FilesDir+"/") {
		return false
	}
	return mod.InParts(rel) || terrain.IsTileStrip(sheetAddress(rel))
}

// sheetAddress is the folded install path that rel of files/ replaces in any
// language; a frame has its sheet's.
func sheetAddress(rel string) string {
	if folder := mod.FrameFolder(rel); folder != "" {
		rel = folder
	}
	_, address, _ := strings.Cut(rel[len(mod.FilesDir)+1:], "/")
	return mod.FoldAddress(mod.InstallAddress(address))
}

// sheetsLeft is the sheets the project d leaves on the disk.
func (m *editorMod) sheetsLeft(d *editorModDocument) []string {
	if m == nil || !m.sheetsOnDisk {
		return nil
	}
	view := projectView(nil, d.Files)
	var out []string
	for _, rel := range m.files {
		if _, drafted := view.Draft(rel); !drafted && m.leavesSheet(rel) {
			out = append(out, rel)
		}
	}
	return out
}

// takeSheets reads the sheets left on the disk that next changes, before it
// does, into next's draft and every state undo can restore. The same sheet of
// another language comes along, for a draft may uncover it.
func (s *mapInspectionEdits) takeSheets(next *editorWorkspaceState) error {
	m, was := s.inspector.mod, s.project0()
	if m == nil || was == nil || next.Project == nil {
		return nil
	}
	left, view := m.sheetsLeft(was), projectView(nil, next.Project.Files)
	changed := map[string]bool{}
	for _, rel := range left {
		if _, drafted := view.Draft(rel); drafted {
			changed[sheetAddress(rel)] = true
		}
	}
	if len(changed) == 0 {
		return nil
	}
	tree, err := mod.OpenTree(m.dir)
	if err != nil {
		return err
	}
	sheets := map[string][]byte{}
	for _, rel := range left {
		if !changed[sheetAddress(rel)] {
			continue
		}
		st, err := tree.Stat(rel)
		if errors.Is(err, fs.ErrNotExist) {
			continue // another program took it out
		}
		if err != nil {
			return err
		}
		if st.Size() > mod.MaxInstallFileBytes {
			return wordErr("editor.mod.why.tree.big", rel, mod.MaxInstallFileBytes)
		}
		if sheets[mod.FilesDir+rel[len(mod.FilesDir):]], err = tree.ReadFile(rel); err != nil {
			return err
		}
	}
	hold := func(w *editorWorkspaceState) *editorWorkspaceState {
		if w == nil || w.Project == nil {
			return w
		}
		view, files := projectView(nil, w.Project.Files), map[string][]byte{}
		for name, b := range sheets {
			if _, drafted := view.Draft(name); !drafted {
				files[name] = b
			}
		}
		if len(files) == 0 {
			return w
		}
		maps.Copy(files, w.Project.Files)
		held, project := *w, *w.Project
		project.Files = files
		held.Project = &project
		return &held
	}
	for _, t := range s.openEdits() {
		t.restate(hold)
	}
	*next = *hold(next)
	return nil
}

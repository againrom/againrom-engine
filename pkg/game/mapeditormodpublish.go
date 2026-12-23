package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) publishEditorMod(action, value string) (err error) {
	x, saved := s.inspector, false
	defer func() {
		var confirmation *ui.WorkspaceConfirmation
		if err != nil && !errors.As(err, &confirmation) && x.mod != nil && !x.mod.packed && (saved || !s.Dirty()) {
			err = fmt.Errorf("%s %s: %w", x.word("editor.mod.savecomplete"), x.word("editor.mod.publishfailed"), err)
		}
	}()
	if x.mod == nil || x.mod.packed {
		return wordErr("editor.mod.err.nocopy")
	}
	grants := x.modWriteGrants()
	out, grant, err := x.resolvedPublishFolder()
	if err != nil {
		return err
	}
	if grant != nil {
		grants = append(grants, grant)
	}
	if err := fenceEditorWrite(x.archives.Root, out, "Publish", grants...); err != nil {
		return err
	}
	if inside, err := sameOrDescendantPhysical(x.mod.dir, out); err != nil {
		return err
	} else if inside {
		return wordErr("editor.mod.err.outputinside")
	}
	if _, err := os.Lstat(filepath.Join(out, x.mod.id)); err == nil {
		return wordErr("editor.mod.err.outputtaken", out, x.mod.id)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := s.unchangedModSource(); err != nil {
		return err
	}
	// Only an open map that no row names is refused.
	if rel, _ := s.openMapPlace(); rel != "" && s.unplacedMap() {
		w := cloneWorkspace(s.workspace)
		if err := s.holdOpenMap(w, rel); err != nil {
			return err
		}
		s.workspace, s.workspaceImage = w, workspaceBytes(w)
	}
	if s.workspace.Project == nil || s.looseMap() {
		return wordErr("editor.mod.err.addmap")
	}
	if s.Dirty() {
		if action != "publish-save" || value != "confirmed" {
			return &ui.WorkspaceConfirmation{Action: "publish-save", Message: x.word("editor.mod.asksave"), Confirm: x.word("editor.mod.savepublish")}
		}
		if _, err := s.saveWorkspacePackage(x.mod.dir); err != nil {
			return err
		}
		saved = true
	}
	entries, err := mod.Resolve(filepath.Dir(x.mod.dir), []string{x.mod.id})
	if err != nil {
		return err
	}
	result, err := modrt.Load(entries, x.archives.BaseID(), nil, modrt.Options{})
	if err != nil {
		return err
	}
	if err := checkMissionProjection(x.word, s.workspace.Project.Missions, result.Missions); err != nil {
		return err
	}
	if err := x.admitMissionPackage(result); err != nil {
		return err
	}
	target := filepath.Join(out, mod.PackedName(x.mod.id))
	replace := action == "publish-replace" && value == "confirmed"
	if _, err := os.Lstat(target); err == nil && !replace {
		message := x.word("editor.mod.askreplace") + " " + target
		if saved {
			message = x.word("editor.mod.saved") + " " + message
		}
		return &ui.WorkspaceConfirmation{Action: "publish-replace", Message: message, Confirm: x.word("editor.mod.replacefile")}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := PackMod(x.mod.dir, out, replace, grants...)
	if err != nil {
		return err
	}
	s.saveNote = fmt.Sprintf("%s %s (%d)", x.word("editor.mod.published"), file, len(result.Missions.Missions))
	// Pictures copied from a game install warn and do not refuse.
	if imported := result.Spells.ImportedSpells(); len(imported) > 0 {
		s.saveNote += " " + fmt.Sprintf(x.word("editor.mod.publishedimported"), strings.Join(imported, ", "))
	}
	return nil
}

package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

// askedFile is the file a question to replace was about.
type askedFile struct {
	target string
	was    hostfile.State
}

func (s *mapInspectionEdits) publishEditorMod(action, value string) (err error) {
	x, saved := s.inspector, false
	defer func() {
		var confirmation *ui.WorkspaceConfirmation
		if err != nil && !errors.As(err, &confirmation) && x.mod != nil && !x.mod.packed && (saved || !s.anyDirty()) {
			err = fmt.Errorf("%s %s: %w", x.word("editor.mod.savecomplete"), x.word("editor.mod.publishfailed"), err)
		}
	}()
	if x.mod == nil {
		return wordErr("editor.mod.err.nofolder")
	}
	if x.mod.packed {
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
	if s.workspace.Project == nil || s.looseMap() {
		return wordErr("editor.mod.err.addmap")
	}
	if s.anyDirty() {
		if action != "publish-save" || value != "confirmed" {
			return &ui.WorkspaceConfirmation{Action: "publish-save", Message: x.word("editor.mod.asksave"), Confirm: x.word("editor.mod.savepublish")}
		}
		if _, err := s.saveWholeMod(nil); err != nil {
			return err
		}
		if len(s.left) != 0 || !s.savedWhole || s.anyDirty() {
			why := x.word("editor.mod.unsaved")
			if len(s.left) != 0 {
				why = s.left[0].Why
			}
			if s.leftCopy != "" {
				return &ui.RecoveredSave{Copy: s.leftCopy, Text: fmt.Sprintf(x.word("editor.save.recovered"), why, s.leftCopy)}
			}
			return errors.New(why)
		}
		saved = true
		if hasError(s.saveProblems) {
			return s.loaderRefusal(s.saveProblems)
		}
	}
	entries, err := mod.Resolve(filepath.Dir(x.mod.dir), []string{x.mod.id})
	if err != nil {
		return err
	}
	result, err := x.loadProject(entries[0], x.archives.BaseID(), false)
	if err != nil {
		return err
	}
	if err := checkMissionProjection(x.word, s.workspace.Project.Missions, result.Missions, x.mod.id); err != nil {
		return err
	}
	if err := x.admitMissionPackage(result); err != nil {
		return err
	}
	target := filepath.Join(out, mod.PackedName(x.mod.id))
	// The answer holds for the file the question was about: one that another
	// program wrote since is asked about again.
	now, err := hostfile.Look(target)
	if err != nil {
		return err
	}
	asked := x.publishAsked
	x.publishAsked = nil
	confirmed := action == "publish-replace" && value == "confirmed"
	changed := confirmed && asked != nil && (asked.target != target || asked.was != *now)
	if now.Present && (!confirmed || changed) {
		x.publishAsked = &askedFile{target: target, was: *now}
		message := x.word("editor.mod.askreplace") + " " + target
		if changed {
			message = x.word("editor.mod.askreplacechanged") + " " + target
		}
		if saved {
			message = x.word("editor.mod.saved") + " " + message
		}
		return &ui.WorkspaceConfirmation{Action: "publish-replace", Message: message, Confirm: x.word("editor.mod.replacefile")}
	}
	var skipped []string
	file, err := packMod(x.mod.dir, out, now.Present, now, &skipped, grants...)
	if errors.Is(err, hostfile.ErrChanged) {
		return wordCause(err, "editor.err.changedsince", target)
	}
	if err != nil {
		return err
	}
	s.saveNote = fmt.Sprintf("%s %s (%d)", x.word("editor.mod.published"), file, len(s.workspace.Project.Missions))
	for _, name := range skipped {
		s.addSaveNote(fmt.Sprintf(x.word("editor.mod.omitted"), name))
	}
	// Pictures copied from a game install warn and do not refuse.
	if imported := importedNames(result.Data, x.mod.id); len(imported) > 0 {
		s.saveNote += " " + fmt.Sprintf(x.word("editor.mod.publishedimported"), strings.Join(imported, ", "))
	}
	return nil
}

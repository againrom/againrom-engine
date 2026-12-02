package game

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// startScreenFields builds W's start screen when no mod is open, through the
// same field builder every mod page uses: New mod (ID, title, target path,
// Create button) on the left, and the mods in the resolved mods folder
// (folders and packed .res, with any load refusal beside each) on the right.
func (s *mapInspectionEdits) startScreenFields() []ui.InspectionField {
	x := s.inspector
	p := s.workspace.Package
	mods := x.modsFolder()
	newGroup := x.word("editor.mod.start.new")
	modsGroup := x.word("editor.mod.window")
	if mods != "" {
		modsGroup = fmt.Sprintf(x.word("editor.mod.start.mods"), mods)
	}

	idField := workspaceText("id", x.word("editor.mod.id"), p.ID)
	idField.Column, idField.Group = 0, newGroup
	idField.Meaning = x.modFieldHelp("id")

	titleField := workspaceText("title", x.word("editor.mod.title"), p.Title)
	titleField.Column, titleField.Group = 0, newGroup
	titleField.Meaning = x.modFieldHelp("title")

	targetText := x.word("editor.mod.err.nooutput")
	if mods != "" {
		if proposed := x.proposedModFolder(p.ID); proposed != "" {
			targetText = proposed
		} else {
			targetText = filepath.Join(mods, "<id>")
		}
	}
	pathLine := x.pageLine("newpath", newGroup, x.word("editor.mod.folder")+": "+targetText)
	pathLine.Column = 0

	createBtn := ui.InspectionField{
		Key:     "newmod",
		Label:   x.word("editor.mod.start.create"),
		Meaning: x.word("editor.mod.start.create.help"),
		Action:  true,
		Column:  0,
		Group:   newGroup,
	}

	out := []ui.InspectionField{idField, titleField, pathLine, createBtn}

	if mods == "" {
		line := x.pageLine("start.nomods", modsGroup, x.word("editor.mod.err.nooutput"))
		line.Column = 1
		return append(out, line)
	}
	entries, err := mod.Scan(mods)
	if err != nil {
		line := x.pageLine("start.err", modsGroup, err.Error())
		line.Column = 1
		return append(out, line)
	}
	if len(entries) == 0 {
		line := x.pageLine("start.empty", modsGroup, x.word("editor.mod.start.empty"))
		line.Column = 1
		return append(out, line)
	}
	for i, e := range entries {
		rowKey := "start.mod." + strconv.Itoa(i)
		label := e.Folder
		if e.Manifest.Title != "" && e.Manifest.Title != e.Folder {
			label = e.Manifest.Title + " (" + e.Folder + ")"
		}
		if strings.HasSuffix(namefold.Host(e.Dir), mod.PackedExt) {
			label += " (" + x.word("editor.mod.packedtarget") + ")"
		}
		lines := []ui.InspectionLine{{Text: x.inspectionUTF8(label)}}
		if issue := x.startEntryIssue(e); issue != "" {
			lines = append(lines, ui.InspectionLine{Text: x.inspectionUTF8(issue)})
		}
		out = append(out, ui.InspectionField{
			Key:       rowKey,
			Group:     modsGroup,
			Column:    1,
			ReadOnly:  true,
			Text:      true,
			TextValue: label,
			Lines:     lines,
		})
		out = append(out, ui.InspectionField{
			Key:       "folder",
			TextValue: e.Dir,
			Label:     x.word("editor.mod.open"),
			Action:    true,
			Of:        rowKey,
			Column:    1,
			Group:     modsGroup,
		})
	}
	return out
}

// startEntryIssue returns the one-line refusal when the game will not load
// entry on the open install, or empty when it loads cleanly.
func (x *MapInspector) startEntryIssue(e mod.Entry) string {
	if e.Err != nil {
		return e.Err.Error()
	}
	if x.archives == nil {
		return ""
	}
	base := BaseID(InspectInstall(x.archives.Root))
	if _, err := modrt.Load([]mod.Entry{e}, base, nil, modrt.Options{}); err != nil {
		return err.Error()
	}
	return ""
}

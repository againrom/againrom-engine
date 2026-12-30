package game

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func (s *mapInspectionEdits) newModDocument(w *editorWorkspaceState) error {
	if w.Project != nil {
		return nil
	}
	b, err := s.mapBytes(mapModFile)
	if err != nil {
		return err
	}
	m := w.Package.mission(b, w.ownPages(), s.place())
	m.DialogueFiles = w.dialogueFiles()
	pages, err := s.exportPageTree("", nil)
	if err != nil {
		return err
	}
	if _, err := w.Package.manifestBytes(nil); err != nil {
		return err
	}
	// A draft keeps a mission the reader refuses; the save reports it.
	files, _ := w.Package.missionPackageFiles(m, s.inspector.pageLanguage(), s.labelsForSave(), pages)
	delete(files, mod.Unfinished(mod.MissionsFile))
	w.Project = &editorModDocument{Source: bytes.Clone(files[mod.MissionsFile]), Manifest: bytes.Clone(files[mod.ManifestName]), Original: []mod.Mission{mod.CloneMission(m)}, Missions: []mod.Mission{m}, Files: files}
	return nil
}

// isModMapKey reports a key that makes a mission of an unused map or adds maps.
func isModMapKey(key string) bool {
	return key == "makemission" || key == "addmap" || key == "addmaps" || key == copyModMapsKey || key == copyModMapsReplaceKey
}

func (s *mapInspectionEdits) setModControl(key, value string) (*ui.InspectionDocument, bool, error) {
	if key == "newmod" {
		d, err := s.createNewMod()
		return d, true, err
	}
	if key == startPathKey {
		return nil, true, s.inspector.setModsFolder(value)
	}
	if key == "closemod" {
		d, err := s.closeMod(value == "confirmed")
		return d, true, err
	}
	if key == "unpack" || key == "unpack-replace" {
		d, err := s.unpackMod(key, value)
		return d, true, err
	}
	if key == "publish" || key == "publish-save" || key == "publish-replace" {
		return nil, true, s.publishEditorMod(key, value)
	}
	if isModAssetKey(key) {
		return s.setModAsset(key, value)
	}
	if key == "output" {
		return nil, true, s.inspector.setPublishFolder(value)
	}
	if key == modMoveOldKey {
		d, err := s.moveOldPaths()
		return d, true, err
	}
	if key == "save" {
		if s.inspector.mod == nil {
			// A mod with no folder is saved into the proposed working folder,
			// which Save makes; a folder already there is refused, not
			// written over.
			dir := s.inspector.proposedModFolder(s.workspace.Package.ID)
			if dir == "" {
				return nil, true, wordErr("editor.mod.err.nofolder")
			}
			if _, err := os.Lstat(dir); err == nil {
				return nil, true, wordErr("editor.mod.err.exists", dir)
			}
			s.startSave()
			d, err := s.openOrCreateWorkspace(dir)
			// The new mod is saved whole: with no map open its unsaved fields
			// are what a write that failed still owes.
			s.savedWhole = true
			if _, err = s.settleSave(dir, err); err == nil {
				s.saveNote = s.inspector.word("editor.mod.saved") + " " + dir
			}
			return d, true, err
		}
		_, err := s.SaveIntoMod()
		if err == nil {
			note := s.saveNote
			s.saveNote = s.inspector.word("editor.mod.saved") + " " + s.inspector.mod.dir
			s.addSaveNote(note)
		}
		return nil, true, err
	}
	known := isModMapKey(key) || key == "add" || key == "remove" || key == "up" || key == "down"
	if !known {
		return nil, false, nil
	}
	d, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
		if d := w.Project; key == "remove" && d != nil && d.ownMap() != "" && s.model != nil {
			// The next mission's map opens in place of this one, whose edits
			// stay as a draft at its path.
			if err := s.syncModDocument(w, w.Pages, w.Variables, s.mapFileChanged()); err != nil {
				return err
			}
		}
		return s.editModControl(w, key, value)
	})
	var ask *ui.WorkspaceConfirmation
	if key == copyModMapsKey && errors.As(err, &ask) {
		s.assetAsk = &modAssetRequest{again: func() (*ui.InspectionDocument, error) {
			d, _, err := s.setModControl(copyModMapsReplaceKey, value)
			return d, err
		}}
	}
	if err == nil && key == "remove" {
		project := s.workspace.Project
		d, err = s.activateWorkspaceMission(project.Selected+1, false, project.Loose)
	}
	return d, true, err
}

func (s *mapInspectionEdits) editModControl(w *editorWorkspaceState, key, value string) error {
	if err := s.fileMissionFixed(w); err != nil && key != "add" && !isModMapKey(key) {
		return err
	}
	p := &w.Package
	switch key {
	case "makemission":
		return s.makeMission(w, value)
	case "addmap":
		return s.addOpenMap(w, "")
	case "addmaps":
		return s.addFolderMaps(w, value)
	case copyModMapsKey, copyModMapsReplaceKey:
		return s.copyModMaps(w, value, key == copyModMapsReplaceKey)
	case "up", "down":
		if err := s.newModDocument(w); err != nil {
			return err
		}
		d := w.Project
		i := d.Selected
		j := i + 1
		if key == "up" {
			j = i - 1
		}
		if i < 0 || j < 0 || j >= len(d.Missions) {
			return nil
		}
		d.Missions[i], d.Missions[j] = d.Missions[j], d.Missions[i]
		d.Selected = j
	case "remove":
		if err := s.newModDocument(w); err != nil {
			return err
		}
		d := w.Project
		i := d.Selected
		if i < 0 || i >= len(d.Missions) {
			return wordErr("editor.mod.err.nomission")
		}
		m := d.Missions[i]
		remaining := slices.ContainsFunc(d.Missions[:i], func(m mod.Mission) bool { return !m.Off }) ||
			slices.ContainsFunc(d.Missions[i+1:], func(m mod.Mission) bool { return !m.Off })
		added := s.addedRow(w, m.Number) == i
		if !added && !remaining {
			return wordErr("editor.mod.err.lastmission")
		}
		if value != "confirmed" {
			// A removal is asked before it runs: the mission by its name, or
			// the arrows its removal leaves without a source.
			message := fmt.Sprintf(s.inspector.word("editor.mod.removeask"), s.missionLabel(d, m.Number))
			if added && slices.ContainsFunc(d.Missions, func(next mod.Mission) bool { return next.After == m.Number && next.After != m.After }) {
				message = s.inspector.word("editor.mod.reconnect")
			}
			return &ui.WorkspaceConfirmation{Action: "remove", Message: message}
		}
		if added {
			if err := s.placeMission(w, m.Number, missionPlacement{op: "remove"}); err != nil {
				return err
			}
			if !remaining {
				return nil
			}
		} else {
			refs := s.references(w)
			if m.Kind == mod.MissionGuest && s.inspector.installFlow() == nil {
				if err := refs.moveMission(m.Number, 0); err != nil {
					return err
				}
			} else if err := refs.missionKey(m); err != nil {
				return err
			}
			d.removeMissionRow(i)
		}
		d.Loose = ""
		d.Selected = min(i, len(d.Missions)-1)
		for d.Missions[d.Selected].Off {
			d.Selected = (d.Selected + 1) % len(d.Missions)
		}
		w.Package = modPackageSpec(d.Missions[d.Selected], *p)
	case "add":
		if w.Project == nil {
			return s.newModDocument(w)
		}
		d := w.Project
		if d.Selected >= 0 && d.Selected < len(d.Missions) && !d.Missions[d.Selected].Off {
			return nil
		}
		// The open map, drafted when the mod does not hold it yet, becomes a
		// guest mission as Make mission makes one: its key from its name.
		if d.Selected >= 0 || d.Loose == "" {
			d.Selected, d.Loose = -1, ""
			if e := s.addOpenMap(w, ""); e != nil {
				return e
			}
		}
		return s.makeMission(w, d.Loose)
	default:
		return s.editPackageField(w, key, value)
	}
	return nil
}

func (s *mapInspectionEdits) modCharacters() []mod.Character {
	var out []mod.Character
	if s.inspector.table != nil {
		out = installCharacters(s.inspector.table)
	}
	if m := s.inspector.mod; m != nil && m.catalog != nil {
		out = slices.Clone(m.catalog)
	}
	var named []string
	for _, g := range s.workspace.Package.Party {
		if !g.Hero {
			named = append(named, g.Character)
		}
	}
	for _, a := range s.workspace.Package.Adjust {
		if a.Character != mod.PartyHero {
			named = append(named, a.Character)
		}
	}
	for _, key := range named {
		if !slices.ContainsFunc(out, func(c mod.Character) bool { return c.Key == key }) {
			out = append(out, mod.Character{Key: key, Name: key})
		}
	}
	slices.SortFunc(out, func(a, b mod.Character) int { return strings.Compare(a.Key, b.Key) })
	return out
}

// rowTableKey reports that key is a field or button of one of the Missions
// page's row tables (ui.ModMissionRowTables).
func rowTableKey(key string) bool {
	return ui.ModMissionRowTable(key) != ""
}

func (s *mapInspectionEdits) partyItemName(kind string, code int64) (string, bool) {
	t := s.inspector.table
	if t == nil {
		return "", false
	}
	c := data.ItemCode(code)
	base, name := c, ""
	if x, ok := t.Mods.Things.Faced(c); ok {
		base, name = x.Code, x.Key
	} else {
		name = mapload.FullItemName(t, c)
	}
	switch kind {
	case "weapon":
		if base.Family() != data.ItemWeapon {
			return "", false
		}
	case "shield":
		if base.Family() != data.ItemShield {
			return "", false
		}
	case "armour":
		if base.Family() != data.ItemArmour {
			return "", false
		}
	}
	item, ok := mapload.ItemByModName(name, t)
	return name, ok && mapload.CodeOf(item) == base
}

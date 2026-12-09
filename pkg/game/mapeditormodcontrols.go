package game

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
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
	files := missionPackageFiles(w.Package.Title, w.Package.Manifest.Description, m, s.inspector.installGame(), s.inspector.pageLanguage(), s.labelsForSave(), pages)
	files[mod.ManifestName], err = w.Package.manifestBytes(nil)
	if err != nil {
		return err
	}
	w.Project = &editorModDocument{Source: bytes.Clone(files[mod.MissionsFile]), Manifest: bytes.Clone(files[mod.ManifestName]), Original: []mod.Mission{mod.CloneMission(m)}, Missions: []mod.Mission{m}, Files: files}
	return nil
}

// isModMapKey reports a key that makes a mission of an unused map or adds maps.
func isModMapKey(key string) bool {
	return key == "makemission" || key == "makerow" || key == "addmap" || key == "addmaps" || key == copyModMapsKey || key == copyModMapsReplaceKey
}

func (s *mapInspectionEdits) setModControl(key, value string) (*ui.InspectionDocument, bool, error) {
	if key == "newmod" {
		d, err := s.createNewMod()
		return d, true, err
	}
	if key == "closemod" {
		d, err := s.closeMod(false)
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
				return nil, true, errors.New(s.inspector.word("editor.mod.err.nofolder"))
			}
			if _, err := os.Lstat(dir); err == nil {
				return nil, true, fmt.Errorf(s.inspector.word("editor.mod.err.exists"), dir)
			}
			d, err := s.openOrCreateWorkspace(dir)
			if err == nil {
				s.saveNote = s.inspector.word("editor.mod.saved") + " " + dir
			}
			return d, true, err
		}
		_, err := s.SaveIntoMod()
		if err == nil {
			s.saveNote = s.inspector.word("editor.mod.saved") + " " + s.inspector.mod.dir
		}
		return nil, true, err
	}
	known := isModMapKey(key) || key == "landing" || key == "add" || key == "remove" || key == "up" || key == "down" || rowTableKey(key)
	if !known {
		return nil, false, nil
	}
	d, err := s.changeWorkspace(func(w *editorWorkspaceState) error {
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
	case "makerow":
		return s.makeRow(w, value)
	case "addmap":
		return s.addOpenMap(w)
	case "addmaps":
		return s.addFolderMaps(w, value)
	case copyModMapsKey, copyModMapsReplaceKey:
		return s.copyModMaps(w, value, key == copyModMapsReplaceKey)
	case "landing":
		p.MainParty = false
		if value == "2" {
			p.MainParty, p.Party, p.Guest, p.Chapter, p.Gold = true, nil, 0, 0, 0
			return nil
		}
		// A party array is no landing to choose: a row already written with
		// one keeps it, and another landing replaces it.
		if value == "1" && len(p.Party) > 0 {
			return nil
		}
		if value == "0" {
			n := p.mission(nil, nil, mod.MissionPlace{}).Companion()
			if n != 0 && len(p.Party) > 0 {
				return nil
			}
			if n == 0 {
				c, e := s.inspector.loadCampaign()
				if e != nil {
					return e
				}
				m, e := testPlayGuest(c, s.inspector.archives.Containers)
				if e != nil {
					return e
				}
				n = m.Guest
			}
			p.Party, p.Guest, p.Chapter = nil, n, 0
		} else {
			return errors.New(s.inspector.word("editor.mod.err.landing"))
		}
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
			return errors.New(s.inspector.word("editor.mod.err.nomission"))
		}
		m := d.Missions[i]
		remaining := slices.ContainsFunc(d.Missions[:i], func(m mod.Mission) bool { return !m.Off }) ||
			slices.ContainsFunc(d.Missions[i+1:], func(m mod.Mission) bool { return !m.Off })
		if s.addedRow(w, m.Number) == i {
			for _, next := range d.Missions {
				if next.After == m.Number && next.After != m.After && value != "confirmed" {
					return &ui.WorkspaceConfirmation{Action: "remove", Message: s.inspector.word("editor.mod.reconnect")}
				}
			}
			if err := s.placeMission(w, m.Number, missionPlacement{op: "remove"}); err != nil {
				return err
			}
			if !remaining {
				return nil
			}
		} else {
			if !remaining {
				return errors.New(s.inspector.word("editor.mod.err.lastmission"))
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
			if e := s.addOpenMap(w); e != nil {
				return e
			}
		}
		return s.makeMission(w, d.Loose)
	default:
		_, id, field, ok := modRowIDs(key, 1)
		if !ok || field == "" || strings.Contains(field, ".") {
			return errors.New(s.inspector.word("editor.mod.err.partyfield"))
		}
		if strings.HasPrefix(key, "adjust.") {
			return s.editAdjust(p, id, field, value)
		}
		at, e := strconv.Atoi(id)
		if e != nil {
			return e
		}
		if field == "add" {
			if len(p.Party) >= mod.MaxGuestParty {
				return fmt.Errorf(s.inspector.word("editor.mod.err.partyfull"), mod.MaxGuestParty)
			}
			key, err := s.firstFreeKey(false, func(key string) bool {
				return slices.ContainsFunc(p.Party, func(g mod.GuestMember) bool { return g.Character == key })
			})
			if err != nil {
				return err
			}
			p.Party = append(p.Party, mod.GuestMember{Character: key})
			return nil
		}
		if at < 0 || at >= len(p.Party) {
			return errors.New(s.inspector.word("editor.mod.err.nomember"))
		}
		g := &p.Party[at]
		switch field {
		case "character":
			key, err := s.catalogKey(value, false, func(key string) bool {
				for i, c := range p.Party {
					if i != at && c.Character == key {
						return true
					}
				}
				return false
			})
			if err != nil {
				return err
			}
			g.Character = key
		case "level":
			n, e := strconv.Atoi(value)
			if e != nil || n < 0 || n > mod.MaxGuestLevel {
				return errors.New(s.inspector.word("editor.mod.err.level"))
			}
			g.Level = n
		case "remove":
			if len(p.Party) == 1 {
				return errors.New(s.inspector.word("editor.mod.err.lastmember"))
			}
			p.Party = append(p.Party[:at], p.Party[at+1:]...)
		case "up", "down":
			j := at + 1
			if field == "up" {
				j = at - 1
			}
			if j >= 0 && j < len(p.Party) {
				p.Party[at], p.Party[j] = p.Party[j], p.Party[at]
			}
		case "armour":
			if value == "0" {
				g.Armour = nil
			} else if value == "1" {
				if g.Armour == nil {
					g.Armour = []string{}
				}
			} else {
				return errors.New(s.inspector.word("editor.mod.err.armour"))
			}
		default:
			kind := field
			if kind != "weapon" && kind != "shield" && !strings.HasPrefix(kind, "armour") {
				return fmt.Errorf(s.inspector.word("editor.mod.err.partykey"), kind)
			}
			cell := data.HumanCellWeapon
			if kind == "shield" {
				cell = data.HumanCellShield
			}
			if strings.HasPrefix(kind, "armour") {
				n, e := strconv.Atoi(strings.TrimPrefix(kind, "armour"))
				if e != nil || n < 0 || n >= 8 {
					return errors.New(s.inspector.word("editor.mod.err.armourcell"))
				}
				cell = data.HumanCellArmour + n
				kind = "armour"
			}
			if value == "-1" && kind != "armour" {
				if kind == "weapon" {
					g.Weapon = nil
				} else {
					g.Shield = nil
				}
				return nil
			}
			name := value
			if n, e := strconv.ParseInt(value, 10, 64); e == nil {
				if n == 0 {
					name = ""
				} else {
					var ok bool
					name, ok = s.partyItemName(kind, n)
					if !ok {
						return fmt.Errorf(s.inspector.word("editor.mod.err.item"), kind)
					}
				}
			}
			if s.inspector.table != nil {
				if e := mapload.CheckCharacterCells(s.inspector.table, map[int]string{cell: name}); e != nil {
					return e
				}
			}
			if kind == "weapon" {
				g.Weapon = &name
			} else if kind == "shield" {
				g.Shield = &name
			} else {
				for len(g.Armour) <= cell-data.HumanCellArmour {
					g.Armour = append(g.Armour, "")
				}
				g.Armour[cell-data.HumanCellArmour] = name
			}
		}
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
		named = append(named, g.Character)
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
// page's row tables, the party's party.N.* and the adjust's adjust.N.*,
// which the page's controls edit (editModControl).
func rowTableKey(key string) bool {
	return strings.HasPrefix(key, "party.") || strings.HasPrefix(key, "adjust.")
}

// editAdjust sets field of adjustment at of p's adjust to value as the
// Missions page's adjust rows do: add names the main hero, else the first
// catalog character no adjustment names; character takes a choice of
// adjustFields or a key; a number takes ParseAdjustValue's text; wear and
// pack take item names split by commas. The game's mod reader checks the row
// the edit leaves.
func (s *mapInspectionEdits) editAdjust(p *editorPackageSpec, id, field, value string) error {
	at, err := strconv.Atoi(id)
	if err != nil {
		return err
	}
	named := func(key string) bool {
		return slices.ContainsFunc(p.Adjust, func(a mod.Adjustment) bool { return a.Character == key })
	}
	if field == "add" {
		key, err := s.firstFreeKey(true, named)
		if err != nil {
			return err
		}
		p.Adjust = append(p.Adjust, mod.Adjustment{Character: key})
		return nil
	}
	if at < 0 || at >= len(p.Adjust) {
		return errors.New(s.inspector.word("editor.mod.err.noadjust"))
	}
	a := &p.Adjust[at]
	switch field {
	case "remove":
		p.Adjust = slices.Delete(p.Adjust, at, at+1)
		if len(p.Adjust) == 0 {
			p.Adjust = nil
		}
	case "up", "down":
		j := at + 1
		if field == "up" {
			j = at - 1
		}
		if j >= 0 && j < len(p.Adjust) {
			p.Adjust[at], p.Adjust[j] = p.Adjust[j], p.Adjust[at]
		}
	case "character":
		key, err := s.catalogKey(value, true, func(key string) bool { return key != a.Character && named(key) })
		if err != nil {
			return err
		}
		a.Character = key
	case "wear", "pack":
		var items []string
		for _, name := range strings.Split(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				items = append(items, name)
			}
		}
		if field == "wear" {
			a.Wear = items
		} else {
			a.Pack = items
		}
	default:
		v, _ := a.Number(field)
		if v == nil {
			return errors.New(s.inspector.word("editor.mod.err.adjustfield"))
		}
		n, err := mod.ParseAdjustValue(value)
		if err != nil {
			return fmt.Errorf("%s %v", field, err)
		}
		*v = n
	}
	return nil
}

func (s *mapInspectionEdits) partyItemName(kind string, code int64) (string, bool) {
	t := s.inspector.table
	if t == nil {
		return "", false
	}
	c := data.ItemCode(code)
	switch kind {
	case "weapon":
		v, e := data.WeaponFromCode(c, t.Shapes, t.Materials, t.Weapons)
		return v.Name, e == nil
	case "shield":
		v, e := data.ShieldFromCode(c, t.Shapes, t.Materials, t.Shields)
		return v.Name, e == nil
	default:
		v, e := data.ArmorFromCode(c, t.Shapes, t.Materials, t.Armors)
		return v.Name, e == nil
	}
}

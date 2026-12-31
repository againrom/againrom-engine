package game

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/namefold"
)

type editorModDocument struct {
	Source, Manifest   []byte
	ScriptEntry        string `json:",omitempty"`
	Original, Missions []mod.Mission
	// Points are the [[mission-point]] tables of the missions file and
	// PointsOriginal those it was opened or saved with.
	PointsOriginal, Points []mod.MissionPoint `json:",omitempty"`
	Files                  map[string][]byte
	Selected               int
	// TownsSource is the mod's towns file as opened or saved and
	// TownsOriginal its offer records; Towns are the draft's records, which
	// the one row writer writes over the source.
	TownsSource          []byte
	TownsOriginal, Towns []mod.OfferRecord
	// TownRecordsOriginal and TownRecords are the same for the [[town]]
	// records.
	TownRecordsOriginal, TownRecords []mod.TownRecord
	// Loose is the path in the mod of the map the edits hold when no row
	// names it; Selected is then -1.
	Loose string `json:",omitempty"`
}

// current is the mission whose map, pages and labels the edits hold: the
// selected row with the fields of p, or the map no row names as a mission
// of its path alone. row reports the first.
func (d *editorModDocument) current(p editorPackageSpec, word func(string) string) (m mod.Mission, row bool, err error) {
	if d.Selected < 0 && d.Loose != "" {
		return mod.Mission{Map: d.Loose}, false, nil
	}
	m, err = d.selected(p, word)
	return m, true, err
}

// ownMap is the path in the mod of the map the edits hold: the selected row's
// map, or the loose map when no row is selected. It is empty when neither
// names one. A row without a path keeps its edits at draftPlace.
func (d *editorModDocument) ownMap() string {
	if d.Selected < 0 {
		return d.Loose
	}
	if d.Selected < len(d.Missions) {
		return d.Missions[d.Selected].Map
	}
	return ""
}

// document is the project of the mod on disk. A file that does not parse is
// held as it is, so a mod saved with errors opens again; one that cannot be
// read from the disk refuses the project. The sheets of a mod with sharper
// pictures stay on the disk (leavesSheet).
func (m *editorMod) document() (*editorModDocument, error) {
	d := &editorModDocument{Selected: -1, Source: bytes.Clone(m.source), Manifest: bytes.Clone(m.manifest), Files: map[string][]byte{}}
	for i, mission := range m.missions.Missions {
		d.Original = append(d.Original, mod.CloneMission(mission))
		d.Missions = append(d.Missions, mod.CloneMission(mission))
		if m.selected != "" && mission.RowID() == m.selected {
			d.Selected = i
		}
	}
	d.PointsOriginal, d.Points = mod.CloneMissionPoints(m.missions.Points), mod.CloneMissionPoints(m.missions.Points)
	src, err := modDataFile(m.dir, mod.TownsFile)
	if err != nil {
		return nil, err
	}
	if src != nil {
		// A towns file that does not read is kept as it is with no record of
		// it shown; the mod's report names its line.
		records, offers, err := mod.ParseTowns(m.id, mod.TownsFile, src)
		if err != nil {
			records, offers = nil, nil
		}
		// A key of no mission row stays unnumbered; the mod's report names it.
		_ = mod.NumberOffers(m.id, mod.TownsFile, m.missions, offers)
		d.TownsSource, d.TownsOriginal, d.Towns = src, offers, cloneOffers(offers)
		d.TownRecordsOriginal, d.TownRecords = records, cloneTownRecords(records)
	}
	// Keep whole files for undo across saves. Run open hooks after reading
	// the named files so references such as speaker pictures resolve.
	type heldName struct {
		kind mod.DataKind
		rel  string
		src  []byte
	}
	var names []heldName
	d.ScriptEntry = m.scriptEntry
	for _, k := range mod.DraftKinds() {
		if !k.Draft.Held {
			continue
		}
		for _, rel := range k.DraftNames() {
			src, err := modDataFile(m.dir, rel)
			if err != nil {
				return nil, err
			}
			names = append(names, heldName{kind: k, rel: rel, src: src})
		}
		for _, rel := range m.files {
			if m.leavesSheet(rel) {
				continue
			}
			if k.DraftFolderFile(rel) || rel == d.ScriptEntry && k.DraftFile(mod.EntryName) {
				data, err := modDataFile(m.dir, rel)
				if err != nil {
					return nil, err
				}
				if data != nil {
					d.Files[k.DraftFolderName(rel)] = data
				}
			}
		}
	}
	hold := func(rel string, b []byte) { d.Files[rel] = b }
	for _, n := range names {
		if err := n.kind.OpenHeld(m.id, m.dir, n.rel, n.src, hold); err != nil && n.src != nil {
			// The page of the file names its error; the file opens as it is.
			hold(n.rel, n.src)
		}
	}
	return d, nil
}

// openProject gives w the project of m when w holds none.
func (w *editorWorkspaceState) openProject(m *editorMod) error {
	if w.Project != nil {
		return nil
	}
	d, err := m.document()
	if err != nil {
		return err
	}
	w.Project = d
	return nil
}

// projectOrOpen is the project held, or the open mod's when none is.
func (s *mapInspectionEdits) projectOrOpen() (*editorModDocument, error) {
	if d := s.project0(); d != nil {
		return d, nil
	}
	return s.inspector.mod.document()
}

func (d *editorModDocument) clone() *editorModDocument {
	if d == nil {
		return nil
	}
	n := *d
	n.Source, n.Manifest = bytes.Clone(d.Source), bytes.Clone(d.Manifest)
	n.Original, n.Missions = nil, nil
	for _, m := range d.Original {
		n.Original = append(n.Original, mod.CloneMission(m))
	}
	for _, m := range d.Missions {
		n.Missions = append(n.Missions, mod.CloneMission(m))
	}
	n.PointsOriginal, n.Points = mod.CloneMissionPoints(d.PointsOriginal), mod.CloneMissionPoints(d.Points)
	n.Files = sharedFiles(d.Files)
	n.TownsSource, n.TownsOriginal, n.Towns = bytes.Clone(d.TownsSource), cloneOffers(d.TownsOriginal), cloneOffers(d.Towns)
	n.TownRecordsOriginal, n.TownRecords = cloneTownRecords(d.TownRecordsOriginal), cloneTownRecords(d.TownRecords)
	return &n
}

// shareWith takes the bytes of old for each file that holds the same: a save
// reads the project from the disk again, and the undo steps hold the old ones.
func (d *editorModDocument) shareWith(old *editorModDocument) {
	if old == nil {
		return
	}
	for name, b := range d.Files {
		if o := old.Files[name]; len(b) > 0 && bytes.Equal(o, b) {
			d.Files[name] = slices.Clip(o)
		}
	}
}

// data is the draft's records and the ones it was opened with, as the
// writers of missions and towns take them.
func (d *editorModDocument) data() mod.Data {
	return mod.Data{
		Missions: mod.MissionData{Missions: d.Missions, Points: d.Points},
		Towns:    mod.TownData{Records: d.TownRecords, Offers: d.Towns},
		Before:   mod.DataBefore{Missions: d.Original, Points: d.PointsOriginal, Offers: d.TownsOriginal, Towns: d.TownRecordsOriginal},
	}
}

// townsDraft is the towns file the draft's offer records make of the
// source, and whether it differs from the source.
func (d *editorModDocument) townsDraft() ([]byte, bool, error) {
	if len(d.Towns)+len(d.TownsOriginal)+len(d.TownRecords)+len(d.TownRecordsOriginal) == 0 {
		return d.TownsSource, false, nil
	}
	src, err := writeHeld(mod.TownsFile, d.TownsSource, d.data())
	return src, err == nil && !bytes.Equal(src, d.TownsSource), err
}

func (d *editorModDocument) selected(p editorPackageSpec, word func(string) string) (mod.Mission, error) {
	if d.Selected < 0 || d.Selected >= len(d.Missions) {
		return mod.Mission{}, wordErr("editor.mod.err.nomission")
	}
	m := mod.CloneMission(d.Missions[d.Selected])
	// A mission its map file declares takes its route from the file's name.
	if m.Off || m.ByFileName() {
		return m, nil
	}
	return p.applyMission(m), nil
}

func (p editorPackageSpec) applyMission(m mod.Mission) mod.Mission {
	m.Kind, m.Number = p.Kind, p.Number
	m.After, m.Guest, m.Chapter, m.Gold = p.After, p.Guest, p.Chapter, p.Gold
	m.Class, m.Sex = p.Class, p.Sex
	m.AutoGetMission, m.Links, m.MainParty = p.AutoGetMission, slices.Clone(p.Links), p.MainParty
	m.Report, m.ReportPlace, m.RouteColor = p.Report, p.ReportPlace, p.RouteColor
	m.Party = mod.CloneMission(mod.Mission{Party: p.Party}).Party
	m.Adjust = mod.CloneAdjust(p.Adjust)
	if m.Campaign() {
		m.After = 0
	}
	if len(m.Party) != 0 {
		m.Guest, m.Chapter, m.Carry = 0, 0, ""
	}
	return m
}

// fileMissionFixed refuses a change of the selected mission's route or place
// in the list when its map file declares it: the file's name is the route.
func (s *mapInspectionEdits) fileMissionFixed(w *editorWorkspaceState) error {
	if m := w.Project.chosen(); m != nil && m.ByFileName() {
		return wordErr("editor.mod.err.filemission", m.Map)
	}
	return nil
}

// removedImports hides files the last save wrote but the project no longer holds.
func (d *editorModDocument) removedImports(saved *editorModDocument) map[string][]byte {
	if saved == nil {
		return nil
	}
	removed := map[string][]byte{}
	for name := range saved.Files {
		if _, ok := d.Files[name]; !ok && importedModFile(name) {
			removed[name] = nil
		}
	}
	return removed
}

// retainedPackageFiles is the project's files and rows as the save of map b
// writes them, the selected row, and the move into the tree that save makes.
// With left given, a row file whose rows do not write is left as the disk
// has it and left is told of it; without, it refuses the whole.
func (s *mapInspectionEdits) retainedPackageFiles(b []byte, left ...func(d *editorModDocument, rel string, err error)) (map[string][]byte, []mod.Mission, mod.Mission, mod.LayoutChange, error) {
	var none mod.LayoutChange
	d := s.workspace.Project.clone()
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	if saved.Project != nil {
		if src, ok := saved.Project.Files[mod.SpeakersFile]; ok {
			names := []string{mod.SpeakersFile}
			if data, err := mod.ParseSpeakers(saved.Package.ID, mod.SpeakersFile, src); err == nil {
				for _, row := range data.Speakers {
					if row.Picture != "" {
						names = append(names, row.Picture)
					}
				}
			}
			for _, name := range names {
				if _, ok := d.Files[name]; !ok {
					d.Files[name] = nil
				}
			}
		}
	}
	maps.Copy(d.Files, d.removedImports(saved.Project))
	s.takeBackPages(d, &saved)
	s.unfoldProjectTexts(d, b)
	finish := func(m mod.Mission, layout mod.LayoutChange) (map[string][]byte, []mod.Mission, mod.Mission, mod.LayoutChange, error) {
		data, err := writeHeld(mod.MissionsFile, d.Source, d.data())
		if err != nil && len(left) != 0 {
			left[0](d, mod.MissionsFile, err)
		} else if err != nil {
			return nil, nil, m, none, err
		} else if len(data) != 0 || len(d.Source) != 0 {
			// A mod with no missions file and no row to write keeps none.
			d.Files[mod.MissionsFile] = data
		} else if saved.Project != nil && len(saved.Project.Source) != 0 {
			d.Files[mod.MissionsFile] = nil // an undo took out all the last save wrote
		}
		towns, changed, err := d.townsDraft()
		if err != nil && len(left) != 0 {
			left[0](d, mod.TownsFile, err)
		} else if err != nil {
			return nil, nil, m, none, err
		}
		// After an undo past a save the file on the disk is the saved one, not
		// the one the draft was opened from.
		if disk := saved.Project; err == nil && disk != nil && !bytes.Equal(towns, disk.TownsSource) {
			changed = true
			if len(towns) == 0 {
				towns = nil // the last save made the file
			}
		}
		if changed {
			d.Files[mod.TownsFile] = towns
		}
		d.Files[mod.ManifestName], err = s.workspace.Package.manifestBytes(d.Manifest)
		if err != nil {
			return nil, nil, m, none, err
		}
		return d.Files, d.Missions, m, layout, nil
	}
	if d.Selected < 0 && d.Loose != "" && s.model != nil {
		// A map no row names is written at its own path.
		if err := extendedName(b, d.Loose); err != nil {
			return nil, nil, mod.Mission{}, none, err
		}
		d.Files[d.Loose] = bytes.Clone(b)
		return finish(mod.Mission{}, none)
	}
	if d.Selected < 0 {
		// The open map is no map of the mod.
		return finish(mod.Mission{}, none)
	}
	m, err := d.selected(s.workspace.Package, s.inspector.word)
	if err != nil {
		return nil, nil, m, none, err
	}
	if m.Off {
		return nil, nil, m, none, wordErr("editor.mod.err.disabledmap")
	}
	if m.Map == "" && s.model != nil {
		to := s.place().Free(s.projectFiles(d)).Map
		if d.placeDrafts(m, to) || !bytes.Equal(b, s.saved) {
			m.Map = to
		}
	}
	if m.Map == "" {
		d.Missions[d.Selected] = m
		return finish(m, none)
	}
	if m.ByFileName() {
		// The layout does not rename a map file that is its own declaration:
		// one that became extended is declared by its .almx.
		if err := extendedName(b, m.Map); err != nil {
			d.Files[m.Map] = nil
			m.Map = strings.TrimSuffix(m.Map, filepath.Ext(m.Map)) + extendedMapExt
		}
	}
	d.Files[m.Map] = bytes.Clone(b)
	d.Missions[d.Selected] = m
	extended := map[string]bool{m.Key: s.model != nil && s.model.Profile().Extended}
	if len(left) != 0 {
		if _, err := writeHeld(mod.MissionsFile, d.Source, d.data()); err != nil {
			m.MapBytes, m.TextFiles, m.DialogueFiles = bytes.Clone(b), s.workspace.ownPages(), s.workspace.dialogueFiles()
			return finish(m, none) // the rows on the disk keep naming their files
		}
	}
	layout, err := s.treeLayout(d, extended)
	if err != nil {
		return nil, nil, m, none, err
	}
	m = d.Missions[d.Selected]
	m.MapBytes = bytes.Clone(b)
	m.TextFiles = s.workspace.ownPages()
	m.DialogueFiles = s.workspace.dialogueFiles()
	d.Missions[d.Selected] = m
	return finish(m, layout)
}

// placeDrafts moves one row's companions beside the map at rel.
// The save supplies fresh bytes for the map itself.
func (d *editorModDocument) placeDrafts(m mod.Mission, rel string) bool {
	from, to := draftPlace(m), mod.MissionPlace{Map: rel}
	_, moved := d.Files[from.Map]
	delete(d.Files, from.Map)
	for _, name := range slices.Collect(maps.Keys(d.Files)) {
		at := ""
		if rest, ok := strings.CutPrefix(name, from.Pages("")+"/"); ok {
			at = to.Pages("") + "/" + rest
		} else if rest, ok := strings.CutPrefix(name, from.Dialogs()+"/"); ok {
			at = to.Dialogs() + "/" + rest
		} else if name == from.Labels() {
			at = to.Labels()
		} else {
			continue
		}
		d.Files[at], moved = d.Files[name], true
		delete(d.Files, name)
	}
	return moved
}

// takeBackPages puts into d what an Undo since the last save, saved, changed
// in the open map's texts: a page or dialogue it took away leaves the folder,
// and one it changed back is written again.
func (s *mapInspectionEdits) takeBackPages(d *editorModDocument, saved *editorWorkspaceState) {
	if s.inspector.mod == nil || saved.Pages == nil || s.model == nil {
		return
	}
	m, _, err := d.current(s.workspace.Package, s.inspector.word)
	if err != nil || m.Off || m.Map == "" {
		return
	}
	if labels := mod.MapLabelFile(m.Map); d.Files[labels] == nil && !maps.Equal(s.workspace.Variables, saved.Variables) {
		d.Files[labels] = encodeMapLabels(s.workspace.Variables)
	}
	s.syncDialogueDrafts(d, mod.MissionPlace{Map: m.Map}.Dialogs(), changedDialogues(saved.Dialogues, s.workspace.Dialogues))
	lang := s.inspector.pageLanguage()
	for name, was := range saved.Pages {
		b, ok := s.workspace.Pages[name]
		if _, section := s.sectionPage(s.workspace, name); section || ok && bytes.Equal(b, was) {
			continue
		}
		for _, folder := range []string{strings.ReplaceAll(m.Texts, "{lang}", lang), path.Join(mapTextFolder(m.Map), lang)} {
			rel := path.Join(folder, name)
			if _, drafted := d.Files[rel]; folder == "" || drafted {
				continue
			}
			if _, held := s.inspector.mod.snapshot[namefold.ModTree(rel)]; held {
				d.Files[rel] = bytes.Clone(b) // nil removes it
			}
		}
	}
}

// treeLayout moves the project's mission rows that lie outside the tree
// into it, and the map of a row extended names to .almx (mod.TreeLayout):
// each moved file becomes a draft at its new path, read from its draft or
// the mod folder, and each old file no row reads a removal. A speaker
// record bound to a moved map names the map's new path.
func (s *mapInspectionEdits) treeLayout(d *editorModDocument, extended map[string]bool) (mod.LayoutChange, error) {
	c := mod.TreeLayout(d.Missions, s.projectFiles(d), extended)
	data := map[string][]byte{}
	for _, mv := range c.Moves {
		b := d.Files[mv.From]
		if b == nil {
			if s.inspector.mod == nil {
				return c, wordErr("editor.err.projectnofile", mv.From)
			}
			var err error
			if b, _, err = mod.ReadInside(s.inspector.mod.dir, mv.From); err != nil {
				return c, err
			}
		}
		data[mv.To] = b
	}
	for _, name := range c.Removed {
		d.Files[name] = nil
	}
	maps.Copy(d.Files, data)
	if len(c.Moves) != 0 && s.inspector.mod != nil {
		src, drafted := d.Files[mod.SpeakersFile]
		var err error
		if !drafted {
			if src, err = s.inspector.mod.speakersFile(); err != nil {
				return c, err
			}
		}
		if err := moveSpeakerDraft(d.Files, src, c.Moves); err != nil {
			return c, err
		}
	}
	for i, m := range c.Missions {
		if b, moved := data[m.Map]; moved && m.Map != d.Missions[i].Map {
			m.MapBytes = bytes.Clone(b)
		}
		d.Missions[i] = m
	}
	return c, nil
}

// moveSpeakerDraft drafts the speakers file src with its records bound to a
// moved map naming the map's new path, when one is.
func moveSpeakerDraft(files map[string][]byte, src []byte, moves []mod.FileMove) error {
	if src == nil {
		return nil
	}
	b, moved, err := mod.MoveSpeakerMaps(src, moves)
	if moved {
		files[mod.SpeakersFile] = b
	}
	return err
}

// rebaseHistory follows moved maps, rows and drafts across a save. Scripts
// refreshed from disk replace only the old text in undo and redo steps.
// A speakers draft that does not read stays for the next save's admission.
func (s *mapInspectionEdits) rebaseHistory(c mod.LayoutChange, from, to string, refreshed map[string][]byte) {
	saved := s.workspace.Project
	if len(c.Moves) == 0 && len(refreshed) == 0 || saved == nil {
		return
	}
	for _, history := range [][]editorWorkspaceSnapshot{s.undoWorkspace, s.redoWorkspace} {
		for i := range history {
			h := &history[i]
			if h.workspace == nil || h.workspace.Project == nil {
				continue
			}
			w := cloneWorkspace(h.workspace)
			d := w.Project
			for name, old := range refreshed {
				if sameScriptText(d.Files[name], old) {
					if b := saved.Files[name]; b != nil {
						d.Files[name] = b
					} else {
						delete(d.Files, name)
					}
				}
			}
			h.workspace = w
			if len(c.Moves) == 0 {
				continue
			}
			d.Missions, d.Source, d.Original = c.Rebase(d.Missions), bytes.Clone(saved.Source), saved.clone().Original
			d.PointsOriginal = mod.CloneMissionPoints(saved.PointsOriginal)
			for _, mv := range c.Moves {
				if b, ok := d.Files[mv.From]; ok {
					delete(d.Files, mv.From)
					d.Files[mv.To] = b
				}
			}
			_ = moveSpeakerDraft(d.Files, d.Files[mod.SpeakersFile], c.Moves)
			if rel, err := filepath.Rel(from, h.source); err == nil {
				for _, mv := range c.Moves {
					if namefold.ModTree(filepath.ToSlash(rel)) == namefold.ModTree(mv.From) {
						h.source = filepath.Join(to, filepath.FromSlash(mv.To))
					}
				}
			}
		}
	}
}

// draftView is the open project over the mod's files: the names it holds and
// the drafts as written, where a nil draft is a deletion, folded as the mod
// tree matches names.
type draftView struct {
	names  []string
	drafts map[string][]byte
	folded map[string]string
}

// Towns is the drafted towns file and whether the project drafts it.
func (v draftView) Towns() ([]byte, bool) { return v.Draft(mod.TownsFile) }

// Draft is the draft of the file rel names, matched as the mod tree matches
// names, and whether the project drafts it; nil bytes take the file out.
func (v draftView) Draft(rel string) ([]byte, bool) {
	name, ok := v.folded[namefold.ModTree(rel)]
	return v.drafts[name], ok
}

// Drafted is every drafted name, sorted, one spelling per folded name.
func (v draftView) Drafted() []string { return slices.Sorted(maps.Values(v.folded)) }

// projectView applies drafts over base, the mod's files. A nil draft deletes
// every base file whose namefold.ModTree equals its name's; the deletions come
// first, then each other draft is added under its own spelling, replacing a
// base file that folds equal to it. The folded drafts follow the same order:
// of names that fold equal, the last added is the one the view reads.
func projectView(base []string, drafts map[string][]byte) draftView {
	names := slices.Sorted(maps.Keys(drafts))
	folded := make(map[string]string, len(names))
	// again are the folded names more than one draft takes: none of the base's
	// files of that name stays in its place.
	again := map[string]bool{}
	for _, deletes := range []bool{true, false} {
		for _, name := range names {
			if (drafts[name] == nil) == deletes {
				fold := namefold.ModTree(name)
				_, taken := folded[fold]
				folded[fold], again[fold] = name, taken || deletes
			}
		}
	}
	held, stays := make([]string, 0, len(base)+len(names)), map[string]bool{}
	for _, f := range base {
		fold := namefold.ModTree(f)
		if name, drafted := folded[fold]; !drafted {
			held = append(held, f)
		} else if name == f && !again[fold] {
			held = append(held, f)
			stays[f] = true
		}
	}
	for _, name := range names {
		if drafts[name] != nil && !stays[name] && folded[namefold.ModTree(name)] == name {
			held = append(held, name)
		}
	}
	return draftView{names: held, drafts: drafts, folded: folded}
}

// projectFiles is the files of the open project: the mod's files with the
// drafts over them.
func (s *mapInspectionEdits) projectFiles(d *editorModDocument) []string {
	var base []string
	if m := s.inspector.mod; m != nil {
		base = m.files
	}
	return projectView(base, d.Files).names
}

func (x *MapInspector) rowFiles(m *mod.Mission, view draftView, stamps *mod.MissionStamps) error {
	if view.drafts == nil || m.Map == "" {
		return x.mod.checks.readFiles(m, x.mod.dir, stamps)
	}
	b, drafted := view.Draft(m.Map)
	missing := fmt.Errorf("%s: %s", m.Key, x.word("editor.mod.err.mapmissing"))
	if drafted && len(b) == 0 {
		return missing
	}
	err := x.mod.checks.readFiles(m, x.mod.dir, stamps)
	if err != nil {
		if _, _, e := mod.MissionMap.ReadIn(x.mod.dir, m.Map); e != nil {
			if !drafted {
				return missing
			}
			err = nil
		}
	}
	if drafted {
		m.MapBytes = bytes.Clone(b)
	}
	return err
}

func (x *MapInspector) missionFiles(rows []mod.Mission, view draftView) error {
	stamps := mod.StampMissions(x.mod.dir)
	for i := range rows {
		m := &rows[i]
		if m.Off || m.Map == "" {
			continue
		}
		if view.drafts != nil || len(m.MapBytes) == 0 {
			if err := x.rowFiles(m, view, stamps); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkMissionSet refuses a mission set the game would refuse. A towns file
// the view drafts stands in for the mod's own, so a mission its rows hand
// out is reached.
func (x *MapInspector) checkMissionSet(missions []mod.Mission, view draftView) error {
	if x.mod != nil && x.mod.loaded != nil && (len(x.mod.loaded.Ordered) > 1 && x.contextBase().table != nil ||
		slices.ContainsFunc(missions, func(m mod.Mission) bool { return m.Kind == mod.MissionCampaign || m.Campaign() && m.GuestParty() })) {
		rows := make([]mod.Mission, len(missions))
		for i, m := range missions {
			rows[i] = mod.CloneMission(m)
		}
		if err := x.missionFiles(rows, view); err != nil {
			return err
		}
		result := *x.mod.loaded
		result.Missions = result.Missions.WithProjectRows(x.mod.id, rows, result.Missions.PointsOf(x.mod.id))
		result.Missions.Requires = mod.RequiresOf(result.Ordered)
		if src, drafted := view.Towns(); drafted {
			look, err := mod.DraftText(x.pageLanguage(), view.Draft)
			if err != nil {
				return err
			}
			if err := withTownRows(x.mod.id, x.mod.dir, &result, src, view, look); err != nil {
				return err
			}
		} else if err := numberTownRows(x.mod.id, &result); err != nil {
			return err
		}
		_, _, err := x.admittedFork(result, x.mod.checks)
		return err
	}
	if len(missions) == 1 {
		m := missions[0]
		if len(m.MapBytes) == 0 && m.Map != "" && x.mod != nil {
			// The open map is another one: the row's map is read.
			if err := x.rowFiles(&m, view, mod.StampMissions(x.mod.dir)); err != nil {
				return err
			}
		}
		return x.checkMissionRoute(m)
	}
	c, err := x.installCampaign()
	if err != nil {
		return err
	}
	d, _, err := mod.MergeMissions(mod.MissionData{Missions: missions})
	if err != nil {
		return err
	}
	for _, m := range d.Missions {
		if len(m.MapBytes) == 0 && x.mod != nil {
			if e := x.rowFiles(&m, view, mod.StampMissions(x.mod.dir)); e != nil {
				return e
			}
		}
		if m.Kind == mod.MissionReplace {
			err = x.checkMissionRoute(m)
		} else {
			err = checkGuest(c, x.archives.Containers, d, m)
		}
		if err != nil {
			return wordErr("editor.err.pathwhy", m.Key, err)
		}
	}
	return nil
}

func (s *mapInspectionEdits) retainedSource(folder string) string {
	if s.workspace.Project != nil && s.inspector.mod != nil {
		return s.inspector.mod.dir
	}
	return folder
}

func (s *mapInspectionEdits) unchangedModSource() error {
	if m := s.inspector.mod; m != nil && s.workspace.Project != nil {
		tree, err := mod.OpenTree(m.dir)
		if err != nil {
			return err
		}
		stamp, err := tree.Draft().Digest()
		if err != nil {
			return err
		}
		if stamp != m.digest {
			return wordErr("editor.mod.err.changed")
		}
	}
	return nil
}

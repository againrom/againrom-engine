package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

type editorPackageSpec struct {
	ID, Title, Kind                     string
	Manifest                            mod.Manifest
	Number, After, Guest, Chapter, Gold int
	Party                               []mod.GuestMember
	AutoGetMission                      *int `json:",omitempty"`
	// Links is the row's AutoGetMission list; AutoGetMission is nil with it.
	Links     []mod.AutoLink `json:",omitempty"`
	MainParty bool           `json:",omitempty"`
	// Adjust is the row's adjust: the characters its fresh start changes.
	Adjust []mod.Adjustment `json:",omitempty"`
	// Class and Sex are the guest row's hero words, empty when the row
	// names none.
	Class, Sex string `json:",omitempty"`
	// Report is the row's report dialogue and ReportPlace its room page,
	// both empty when the row names none.
	Report, ReportPlace string `json:",omitempty"`
	// RouteColor is the row's route_color, empty for the automatic colour.
	RouteColor string `json:",omitempty"`
	// Kept is the route held under the other kind of the kind choice.
	Kept *editorRouteSpec `json:",omitempty"`
}

type editorRouteSpec struct {
	After, Guest, Chapter, Gold int
	// Number is the mission number the kind had; 0 keeps the current one.
	Number         int
	Party          []mod.GuestMember
	AutoGetMission *int
	Links          []mod.AutoLink
	MainParty      bool
	Class, Sex     string
}

func (p *editorPackageSpec) swapRoute() {
	party := func(g []mod.GuestMember) []mod.GuestMember { return mod.CloneMission(mod.Mission{Party: g}).Party }
	auto := func(v *int) *int {
		if v == nil {
			return nil
		}
		n := *v
		return &n
	}
	kept := &editorRouteSpec{Number: p.Number, After: p.After, Guest: p.Guest, Chapter: p.Chapter, Gold: p.Gold, Party: party(p.Party),
		AutoGetMission: auto(p.AutoGetMission), Links: slices.Clone(p.Links), MainParty: p.MainParty, Class: p.Class, Sex: p.Sex}
	next := editorRouteSpec{}
	if p.Kept != nil {
		next = *p.Kept
	}
	p.After, p.Guest, p.Chapter, p.Gold = next.After, next.Guest, next.Chapter, next.Gold
	if next.Number != 0 {
		p.Number = next.Number
	}
	p.Party, p.AutoGetMission, p.Links, p.MainParty = party(next.Party), auto(next.AutoGetMission), slices.Clone(next.Links), next.MainParty
	p.Class, p.Sex, p.Kept = next.Class, next.Sex, kept
}

// defaultGuestRoute gives a package that has no guest route the installed
// campaign's own guest mission: its number and the won mission it follows,
// played by the main party. A guest row needs After of 1 or more to be
// written.
func (s *mapInspectionEdits) defaultGuestRoute(p *editorPackageSpec) {
	x := s.inspector
	if x.archives == nil || x.archives.Containers == nil {
		return
	}
	if c, err := x.loadCampaign(); err == nil {
		if m, err := testPlayGuest(c, x.archives.Containers); err == nil {
			p.Number, p.After = m.Number, m.After
			p.MainParty, p.Guest, p.Chapter, p.Party = true, 0, 0, nil
		}
	}
}

type editorWorkspaceState struct {
	RecordPages map[string][]byte `json:",omitempty"`
	Pages       map[string][]byte
	Package     editorPackageSpec
	Project     *editorModDocument
	// Sections is the install path of the one text file in Pages whose #key
	// sections are the map's pages; "": Pages are the map's own page files.
	Sections string `json:",omitempty"`
	// Variables are the mapmaker's numbers and UTF-8 names of variables; the
	// labels file beside the map holds them.
	Variables mapVariables `json:",omitempty"`
	// Dialogues are the map's interactive dialogue files by name; a name held
	// with no bytes is a dialogue removed since the last save.
	Dialogues map[string][]byte `json:",omitempty"`
}

type editorWorkspaceSnapshot struct {
	textOwner   *mapInspectionEdits
	linked      []linkedTextMap
	closedTexts []closedTextFile
	workspace   *editorWorkspaceState
	departed    *editorWorkspaceState
	model       *mapedit.Editor
	source      string
	// carried is the edits' carry count the step was recorded under.
	carried int
	// own is about how many bytes the step holds that the state after it does
	// not share; 0 for the newest step, whose next state may still change.
	own int
}

// undoMemory is how many bytes of its own the undo history of an open map
// holds at most: past it the oldest steps go first, and the newest stays.
const undoMemory = 256 << 20

// apart counts own for the step before the state of workspace w and model m.
func (h editorWorkspaceSnapshot) apart(w *editorWorkspaceState, m *mapedit.Editor) (n int) {
	for _, file := range h.closedTexts {
		for _, change := range file.changes {
			n += len(change.before) + len(change.after)
		}
	}
	for _, link := range h.linked {
		n += (editorWorkspaceSnapshot{model: link.model, workspace: link.workspace}).apart(link.texts, link.expected)
	}
	if h.model != nil && h.model != m {
		h.model.Rest()
		n += h.model.Held()
	}
	if h.workspace == nil || h.workspace == w {
		return n
	}
	if w == nil {
		w = &editorWorkspaceState{}
	}
	n += 1024 + 64*(len(h.workspace.Pages)+len(h.workspace.Dialogues)+len(h.workspace.Variables))
	count := func(files, next map[string][]byte) {
		for name, b := range files {
			if o := next[name]; len(b) > 0 && (len(o) != len(b) || &o[0] != &b[0]) {
				n += len(b)
			}
		}
	}
	count(h.workspace.RecordPages, w.RecordPages)
	count(h.workspace.Pages, w.Pages)
	count(h.workspace.Dialogues, w.Dialogues)
	if p := h.workspace.Project; p != nil {
		n += len(p.Source) + len(p.Manifest) + len(p.TownsSource) + 64*len(p.Files)
		n += 512*(len(p.Original)+len(p.Missions)) + 256*(len(p.PointsOriginal)+len(p.Points)+len(p.TownsOriginal)+len(p.Towns)+len(p.TownRecordsOriginal)+len(p.TownRecords))
		next := w.Project
		if next == nil {
			next = &editorModDocument{}
		}
		count(p.Files, next.Files)
	}
	return n
}

// sharedFiles is a map of its own over the same bytes. A draft is replaced
// whole and never written into; an append to one makes its own copy.
func sharedFiles(files map[string][]byte) map[string][]byte {
	out := make(map[string][]byte, len(files))
	for name, b := range files {
		out[name] = slices.Clip(b)
	}
	return out
}

func cloneWorkspace(w *editorWorkspaceState) *editorWorkspaceState {
	if w == nil {
		return nil
	}
	next := *w
	next.Project = w.Project.clone()
	party := mod.CloneMission(mod.Mission{Party: w.Package.Party})
	next.Package.Party = party.Party
	next.Package.Adjust = mod.CloneAdjust(w.Package.Adjust)
	next.Package.Links = slices.Clone(w.Package.Links)
	if w.Package.AutoGetMission != nil {
		v := *w.Package.AutoGetMission
		next.Package.AutoGetMission = &v
	}
	next.Package.Manifest = mod.CloneManifest(w.Package.Manifest)
	next.Pages = sharedFiles(w.Pages)
	next.RecordPages = maps.Clone(w.RecordPages)
	next.Variables = maps.Clone(w.Variables)
	if w.Dialogues != nil {
		next.Dialogues = sharedFiles(w.Dialogues)
	}
	return &next
}

func workspaceBytes(w *editorWorkspaceState) []byte {
	if w == nil {
		return nil
	}
	b, _ := json.Marshal(w)
	return b
}

func decodeWorkspace(b []byte, w *editorWorkspaceState) { _ = json.Unmarshal(b, w) }

func (s *mapInspectionEdits) checkpointPages() {
	var saved editorWorkspaceState
	_ = json.Unmarshal(s.savedWorkspace, &saved)
	w := *s.workspace
	w.Package = saved.Package
	s.savedWorkspace = workspaceBytes(&w)
}

// checkpointForm takes the New mod form as saved.
func (s *mapInspectionEdits) checkpointForm() {
	if s.workspace == nil {
		return
	}
	var saved editorWorkspaceState
	_ = json.Unmarshal(s.savedWorkspace, &saved)
	p := s.workspace.Package
	saved.Package.ID, saved.Package.Title = p.ID, p.Title
	saved.Package.Manifest.ID, saved.Package.Manifest.Title = p.Manifest.ID, p.Manifest.Title
	s.savedWorkspace = workspaceBytes(&saved)
}

func (s *mapInspectionEdits) prepareWorkspace() error {
	x := s.inspector
	if s.workspace != nil {
		if s.workspace.Project == nil && x.mod != nil {
			bound := cloneWorkspace(s.workspace)
			if err := s.bindWorkspaceMod(bound, s.source); err != nil {
				return err
			}
			var saved editorWorkspaceState
			decodeWorkspace(s.savedWorkspace, &saved)
			if err := s.bindWorkspaceMod(&saved, s.source); err != nil {
				return err
			}
			s.workspace = bound
			s.savedWorkspace = workspaceBytes(&saved)
			s.syncModDocument(s.workspace, saved.Pages, saved.Variables, false)
			s.workspaceImage = workspaceBytes(s.workspace)
			for _, history := range [][]editorWorkspaceSnapshot{s.undoWorkspace, s.redoWorkspace} {
				for i := range history {
					if history[i].workspace != nil && history[i].workspace.Project == nil {
						history[i].workspace = cloneWorkspace(history[i].workspace)
						if err := s.bindWorkspaceMod(history[i].workspace, history[i].source); err != nil {
							return err
						}
						s.syncModDocument(history[i].workspace, saved.Pages, saved.Variables, false)
					}
				}
			}
		}
		return nil
	}
	w := &editorWorkspaceState{Pages: map[string][]byte{}, Package: editorPackageSpec{ID: "authored-map", Title: s.inspector.word("editor.newmod.title"), Kind: mod.MissionGuest, Manifest: defaultPackageManifest(s.inspector.installGame())}}
	if s.model == nil {
		// No map is open: the workspace is the opened mod's alone, or empty
		// draft fields for the New mod form on the start screen.
		if s.inspector.mod == nil {
			w.Package.ID, w.Package.Title = "", ""
		}
		if err := s.bindWorkspaceMod(w, ""); err != nil {
			return err
		}
		w.Package.Manifest.ID, w.Package.Manifest.Title = w.Package.ID, w.Package.Title
		s.workspace, s.workspaceImage = w, workspaceBytes(w)
		s.savedWorkspace = s.workspaceImage
		return nil
	}
	// A row that keeps page files reads them; a row whose pages are sections
	// of a text file reads that file, and its names pages. Any other file of
	// its texts folder is nothing to it, and a folder it cannot read is told
	// in the open's note.
	keeps, only := missionPageName, []func(string) bool(nil)
	sections := !s.row().pageFiles()
	if sections {
		s.openSectionFile(w)
		keeps, only = placedNamePage, []func(string) bool{placedNamePage}
	}
	if p := s.editorPages(only...); p != nil {
		if p.Err != nil && !sections {
			return p.Err
		}
		if p.Err != nil {
			s.openNote = x.inLanguage(p.Err).Error()
		}
		for name, b := range p.Files() {
			if keeps(name) {
				w.Pages[name] = bytes.Clone(b)
			}
		}
	}
	// Undo needs the other languages even after a save replaces the source record.
	if s.TextsInside() {
		pages, _, _, err := s.sourceTexts()
		if err == nil {
			for name := range w.ownPages() {
				delete(pages, x.pageLanguage()+"/"+name)
			}
			w.RecordPages = pages
		}
	}
	if err := s.bindWorkspaceMod(w, s.source); err != nil {
		return err
	}
	if w.Package.Number == 0 {
		s.defaultGuestRoute(&w.Package)
	}
	var kept mapVariables
	if labels, err := x.mapLabels(s.source); err != nil {
		s.labelsUnread = true
		s.openNote = fmt.Sprintf(words.For(x.menuLanguage()).Text("editor.labels.unread"), x.inLanguage(err))
	} else {
		kept = labels
	}
	s.openDialogues(w, s.source)
	s.noteVariables(openVariables(w, s.model, kept))
	w.Package.Manifest.ID, w.Package.Manifest.Title = w.Package.ID, w.Package.Title
	s.workspace, s.workspaceImage = w, workspaceBytes(w)
	s.savedWorkspace = s.workspaceImage
	return nil
}

func (s *mapInspectionEdits) bindWorkspaceMod(w *editorWorkspaceState, source string) error {
	m := s.inspector.mod
	if m == nil || w.Project != nil {
		return nil
	}
	if err := w.openProject(m); err != nil {
		return err
	}
	w.Project.Selected = -1
	w.Package.ID, w.Package.Title = m.id, m.title
	w.Package.Manifest, _ = mod.ParseManifest(m.manifest)
	if s.model != nil {
		if entry, ok := m.entryFor(source); ok {
			w.Package = modPackageSpec(entry, w.Package)
			for i, mission := range w.Project.Missions {
				if mission.RowID() == entry.RowID() {
					w.Project.Selected = i
					break
				}
			}
		} else {
			// A map of the mod no row names is held by its path.
			w.Project.Loose = m.pathIn(source)
		}
	}
	return nil
}

// labelsForSave is what the save writes for the labels file: the kept
// variables, or, with none, the file the open could not read left as it is.
func (s *mapInspectionEdits) labelsForSave() []byte {
	var kept mapVariables
	if s.model != nil && s.workspace != nil {
		kept = s.workspace.Variables
	}
	if len(kept) == 0 && s.labelsUnread {
		return []byte{}
	}
	return encodeMapLabels(kept)
}

func (s *mapInspectionEdits) rememberWorkspace() {
	s.pushStep(&s.undoWorkspace)
	s.redoWorkspace = nil
	s.workspaceHistory = true
	held := 0
	for i := len(s.undoWorkspace) - 1; i >= 0; i-- {
		if held += s.undoWorkspace[i].own; held > undoMemory {
			s.undoDropped += i + 1
			s.undoWorkspace = slices.Clone(s.undoWorkspace[i+1:])
			break
		}
	}
}

// pushStep adds the state these edits hold to the history steps.
func (s *mapInspectionEdits) pushStep(steps *[]editorWorkspaceSnapshot) {
	if n := len(*steps); n > 0 {
		last := &(*steps)[n-1]
		last.own = last.apart(s.workspace, s.model)
	}
	*steps = append(*steps, editorWorkspaceSnapshot{workspace: s.workspace, model: s.model, source: s.source, carried: s.carried})
}

// undoMark is the place in the undo history a later joinUndo joins to. It
// counts the steps that went for their memory, so it holds while they go.
func (s *mapInspectionEdits) undoMark() int { return s.undoDropped + len(s.undoWorkspace) }

// StepOnMap reports that the next undo, or redo, changes the open map: its
// cells and records, or its texts with nothing of the mod beside them.
func (s *mapInspectionEdits) StepOnMap(redo bool) bool {
	steps := s.undoWorkspace
	if redo {
		steps = s.redoWorkspace
	}
	if s.model == nil {
		return false
	}
	if len(steps) == 0 {
		return !s.workspaceHistory
	}
	last := steps[len(steps)-1]
	if last.textOwner != nil {
		return false
	}
	if last.model != s.model || last.workspace == nil || s.workspace == nil {
		return last.model != s.model
	}
	texts, rest := s.mapTexts(last.workspace)
	now, restNow := s.mapTexts(s.workspace)
	return !bytes.Equal(texts, now) && bytes.Equal(rest, restNow)
}

// joinUndo is the one joiner of a map edit and a workspace edit: the steps
// taken after mark are kept as steps up to keep in all. A step holds the map
// and the workspace both, so the step that stays takes both back and forward.
func (s *mapInspectionEdits) joinUndo(mark, keep int) {
	keep = max(keep-s.undoDropped, mark-s.undoDropped, 0)
	if len(s.undoWorkspace) > keep {
		s.undoWorkspace = slices.Delete(s.undoWorkspace, keep, len(s.undoWorkspace))
	}
}

func (s *mapInspectionEdits) travelWorkspace(undo bool) (*ui.InspectionDocument, error) {
	from, to := &s.redoWorkspace, &s.undoWorkspace
	if undo {
		from, to = to, from
	}
	last := (*from)[len(*from)-1]
	if owner := last.textOwner; owner != nil {
		return nil, wordErr("editor.texts.tabowner", owner.ownMap())
	}
	for _, file := range last.closedTexts {
		if tab := s.openMapAt(file.mapPath); tab != nil && tab != s {
			return nil, wordErr("editor.texts.tabclose", file.mapPath)
		}
	}
	for _, link := range last.linked {
		t := link.tab
		if !slices.Contains(s.openEdits(), t) {
			continue
		}
		n := len(t.undoWorkspace)
		if undo && (n == 0 || t.undoWorkspace[n-1].textOwner != s) || t.model != link.expected || !sameTexts(t.workspace, link.texts) {
			return nil, wordErr("editor.texts.tabchanged", t.ownMap())
		}
	}
	if last.carried != s.carried {
		// A step that changes which map these edits hold comes back whole:
		// its own map's part is no part of the map held now.
		if sameSaveName(last.source, s.source) {
			before := last.workspace
			var err error
			last.workspace, err = s.carriedOver(last.workspace, last.departed)
			if err != nil {
				return nil, err
			}
			for _, link := range last.linked {
				t := link.tab
				if !slices.Contains(s.openEdits(), t) || last.workspace.Project == nil || before.Project == nil {
					continue
				}
				for _, rel := range t.ownDraftNames(last.workspace.Project) {
					delete(last.workspace.Project.Files, rel)
				}
				for _, rel := range t.ownDraftNames(before.Project) {
					last.workspace.Project.Files[rel] = before.Project.Files[rel]
				}
			}
		} else {
			last.workspace = s.wholeStep(last.workspace)
		}
	}
	if len(last.closedTexts) != 0 {
		if last.workspace == nil || last.workspace.Project == nil || s.project0() == nil {
			return nil, wordErr("editor.mod.err.nofolder")
		}
		last.workspace = cloneWorkspace(last.workspace)
		for _, file := range last.closedTexts {
			disk := s.modDiskBytes(file.name)
			current, ok := s.project0().Files[file.name]
			if !ok {
				current = disk
			}
			target, err := file.restore(s.inspector, current, undo)
			if err != nil {
				return nil, err
			}
			if bytes.Equal(target, disk) {
				delete(last.workspace.Project.Files, file.name)
			} else {
				last.workspace.Project.Files[file.name] = target
			}
		}
	}
	trial := *s
	trial.workspace, trial.model, trial.source = last.workspace, last.model, last.source
	if trial.project0() != nil && sameSaveName(last.source, s.source) {
		var saved editorWorkspaceState
		decodeWorkspace(s.savedWorkspace, &saved)
		removed := trial.project0().removedImports(saved.Project)
		textsChanged := !sameTexts(trial.workspace, &saved)
		if len(removed) != 0 || textsChanged {
			last.workspace = cloneWorkspace(last.workspace)
			trial.workspace = last.workspace
			maps.Copy(last.workspace.Project.Files, removed)
			if textsChanged {
				trial.takeBackPages(last.workspace.Project, &saved)
			}
		}
	}
	// A step kept across a tab switch leaves out what another tab has changed
	// since. With nothing else to restore it is refused and stays.
	if last.carried != s.carried && sameSaveName(last.source, s.source) && last.model == s.model &&
		len(last.closedTexts) == 0 && len(last.linked) == 0 && !s.undoes(last.workspace) {
		return nil, wordErr("editor.mod.err.history")
	}
	oldMod := s.inspector.mod
	if !bytes.Equal(s.workspace.contextDraft(), last.workspace.contextDraft()) {
		if err := s.draftModContext(last.workspace); err != nil {
			return nil, err
		}
	}
	d, err := trial.project(last.model)
	if err != nil {
		s.inspector.setEditorMod(oldMod)
		return nil, err
	}
	s.pushStep(to)
	(*to)[len(*to)-1].closedTexts = last.closedTexts
	if len(last.linked) > 0 {
		(*to)[len(*to)-1].linked = s.swapTextMaps(last.linked, undo)
	}
	*from = slices.Delete(*from, len(*from)-1, len(*from))
	switched := !sameSaveName(s.source, last.source)
	s.model, s.workspace, s.source, s.built = last.model, last.workspace, last.source, trial.built
	if d != nil {
		d.Edits = s
	}
	s.refreshModSelection(switched)
	s.workspaceImage = workspaceBytes(s.workspace)
	if d != nil && d.Script != nil {
		s.inspector.messageTargets(d.Script.Targets, s.workspace, s.row().messages)
	}
	return d, nil
}

func (s *mapInspectionEdits) modelHistory(undo bool) (*ui.InspectionDocument, error) {
	next := s.model.Clone()
	changed := false
	if undo {
		changed = next.Undo()
	} else {
		changed = next.Redo()
	}
	if !changed {
		return nil, nil
	}
	d, err := s.project(next)
	if err == nil {
		s.model = next
	}
	return d, err
}

func (s *mapInspectionEdits) changeWorkspace(apply func(*editorWorkspaceState) error) (_ *ui.InspectionDocument, said error) {
	defer s.referenceEdit(&said)()
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	next := cloneWorkspace(s.workspace)
	if err := apply(next); err != nil {
		return nil, err
	}
	s.syncModDocument(next, s.workspace.Pages, s.workspace.Variables, false)
	return s.commitWorkspace(next, s.model)
}

func (s *mapInspectionEdits) commitWorkspace(next *editorWorkspaceState, model *mapedit.Editor) (*ui.InspectionDocument, error) {
	if err := s.takeSheets(next); err != nil {
		return nil, err
	}
	image := workspaceBytes(next)
	if model == s.model && bytes.Equal(image, s.workspaceImage) {
		return nil, nil
	}
	oldMod := s.inspector.mod
	var packs *mapNumberSources
	if !slices.Equal(s.workspace.Package.Manifest.Requires, next.Package.Manifest.Requires) {
		packs = s.mapPacks()
	}
	if !bytes.Equal(s.workspace.contextDraft(), next.contextDraft()) {
		if err := s.draftModContext(next); err != nil {
			return nil, err
		}
	}
	if packs != nil && s.inspector.mod != oldMod {
		moves := packs.moves(oldMod.report.numbers, s.inspector.mod.report.numbers)
		if !moves.Empty() {
			model = model.Clone()
			if err := model.MoveNumbers(moves); err != nil {
				s.inspector.setEditorMod(oldMod)
				return nil, err
			}
			model.ForgetHistory()
		}
	}
	old := s.workspace
	s.workspace = next
	d, err := s.project(model)
	s.workspace = old
	if err != nil {
		s.inspector.setEditorMod(oldMod)
		return nil, err
	}
	s.rememberWorkspace()
	s.model, s.workspace = model, next
	s.workspaceImage = image
	if d != nil && d.Script != nil {
		s.inspector.messageTargets(d.Script.Targets, s.workspace, s.row().messages)
	}
	return d, nil
}

func workspaceText(key, label, value string) ui.InspectionField {
	return ui.InspectionField{Key: key, Label: label, Text: true, TextValue: value}
}

// pageLine is a read-only line of text on one of W's pages, in group. A note
// kind other than ui.NoteNone makes it a note: the page shows it in its notes
// block, marked by its kind, and not as a row.
func (x *MapInspector) pageLine(note ui.NoteKind, key, group, text string) ui.InspectionField {
	return ui.InspectionField{Key: key, Group: group, ReadOnly: true, Text: true, TextValue: text, Note: note, Lines: []ui.InspectionLine{{Text: text}}}
}

// dataLine is a line showing text whose value is v, data an import copies.
func (x *MapInspector) dataLine(key, v, text string) ui.InspectionField {
	f := x.pageLine(ui.NoteNone, key, "", text)
	f.TextValue = v
	return f
}

// keptLines are the line naming keys of row prefix no page writes.
func (x *MapInspector) keptLines(prefix string, keys ...string) []ui.InspectionField {
	if len(keys) == 0 {
		return nil
	}
	named := make([]string, len(keys))
	for i, k := range keys {
		named[i] = x.keyName(k)
	}
	v := strings.Join(named, ", ")
	kept := x.dataLine(prefix+"kept", v, fmt.Sprintf(x.word("editor.page.kept"), v))
	kept.Note = ui.NoteInfo
	return []ui.InspectionField{kept}
}

// keyName is a mod file key as the window names the setting it holds, the
// key itself where the words name none.
func (x *MapInspector) keyName(key string) string {
	if id, ok := keyWords[key]; ok {
		return x.word(id)
	}
	return key
}

// keyWords are the word ids of the mod file keys W names.
var keyWords = map[string]string{
	"layer": "editor.key.layer", "figure": "editor.key.figure", "selection": "editor.key.selection",
	"off_false": "editor.key.off_false", "missions": "editor.key.missions", "cite": "editor.key.cite",
	"rays": "editor.key.rays", "effect": "editor.key.effect", "heal_hostile": "editor.key.heal_hostile",
	"self_cast": "editor.key.self_cast", "area_hits": "editor.key.area_hits",
	"table": "editor.key.table", "effects": "editor.key.effects",
	"cast_sound": "editor.key.cast_sound", "burst_sound": "editor.key.burst_sound",
	"building.tavern": "editor.key.building.tavern",
}

// workspaceScope is a page of the mod window with a scope of its own: its
// fields and their setter, asked before the map's and the package's scopes.
// A scope ending in a dot takes every scope it starts.
type workspaceScope struct {
	scope  string
	fields func(s *mapInspectionEdits, scope string) []ui.InspectionField
	set    func(s *mapInspectionEdits, scope, key, value string) (*ui.InspectionDocument, error)
	// holds is whether the page has fields, answered without building them;
	// nil asks the fields.
	holds func(s *mapInspectionEdits) bool
	// rows, on a page of rows, is its write as a whole page and its save
	// gate; nil for a page of neither.
	rows *pageRows
}

// modPageHolds is whether a mod's own page shows: a mod folder is open, not
// packed, and the workspace is ready. Each such page's fields give at least
// one field then, and none otherwise.
func (s *mapInspectionEdits) modPageHolds() bool {
	x := s.inspector
	return x.mod != nil && !x.mod.packed && s.prepareWorkspace() == nil
}

// WorkspaceHolds is whether WorkspaceFields(scope) gives a field.
func (s *mapInspectionEdits) WorkspaceHolds(scope string) bool {
	if r, ok := pageScope(scope); ok && r.holds != nil {
		return r.holds(s)
	}
	return len(s.WorkspaceFields(scope)) > 0
}

// workspaceScopes is the pages of a scope of their own; a page is one row of
// workspaceScopeRows.
var workspaceScopes []workspaceScope

// The rows are set at init: a page's fields ask WorkspaceFields again.
func init() { workspaceScopes = workspaceScopeRows() }

func workspaceScopeRows() []workspaceScope {
	type edits = mapInspectionEdits
	page := func(scope string, fields func(*edits) []ui.InspectionField, set func(*edits, string, string) (*ui.InspectionDocument, error)) workspaceScope {
		return workspaceScope{scope, func(s *edits, _ string) []ui.InspectionField { return fields(s) },
			func(s *edits, _, key, value string) (*ui.InspectionDocument, error) { return set(s, key, value) }, nil, nil}
	}
	modPage := func(scope string, p *pageRows) workspaceScope {
		return workspaceScope{scope, func(s *edits, _ string) []ui.InspectionField { return s.modPageFields(p, false) },
			func(s *edits, _, key, value string) (*ui.InspectionDocument, error) {
				return s.modPageEdit(p, key, value)
			}, (*edits).modPageHolds, p}
	}
	// A page of the open map shows no field and takes no write with no map
	// open, and reads and writes once the workspace is ready.
	mapPage := func(scope string, fields func(*edits) []ui.InspectionField, set func(*edits, string, string) (*ui.InspectionDocument, error)) workspaceScope {
		return page(scope, func(s *edits) []ui.InspectionField {
			if s.model == nil || s.prepareWorkspace() != nil {
				return nil
			}
			return fields(s)
		}, func(s *edits, key, value string) (*ui.InspectionDocument, error) {
			if s.model == nil {
				return nil, wordErr("editor.mod.nomap")
			}
			if err := s.prepareWorkspace(); err != nil {
				return nil, err
			}
			return set(s, key, value)
		})
	}
	return []workspaceScope{
		mapPage("metadata", (*edits).metadataFields, (*edits).setMapMetadata),
		mapPage("pages", (*edits).pageFields, (*edits).setPageField),
		page("package", (*edits).packageFields, (*edits).setPackageField),
		{"campaign.", (*edits).campaignFields, (*edits).setCampaignField, nil, nil},
		page("handout", (*edits).handoutFields, (*edits).setHandoutField),
		page(ui.GraphAddScope, (*edits).addMapFields, (*edits).setAddMapField),
		{ui.ModWorldMapScope, func(s *edits, _ string) []ui.InspectionField { return s.worldMapFields() },
			func(s *edits, _, key, value string) (*ui.InspectionDocument, error) {
				return s.setWorldMapField(key, value)
			}, (*edits).worldMapHolds, nil},
		modPage(ui.ModTerrainScope, &terrainRows),
		modPage(ui.ModCharactersScope, &charactersRows),
		modPage(ui.ModAdjustmentsScope, &adjustmentsRows),
		modPage(ui.ModItemsScope, &itemsRows),
		modPage(ui.ModPositionsScope, &positionRows),
		modPage(ui.ModSpellsScope, &spellsRows),
		modPage(ui.ModTownsScope, &townsRows),
		modPage(ui.ModBodiesScope, &bodiesRows),
		modPage(ui.ModCompanionsScope, &companionsRows),
		modPage(ui.ModScreensScope, &screensRows),
		modPage(ui.ModSettingsScope, &settingsRows),
		modPage(ui.ModSpeakersScope, &speakersRows),
		modPage(ui.ModCreaturesScope, &creaturesRows),
		modPage(ui.ModStructuresScope, &structuresRows),
		modPage(ui.ModObjectsScope, &objectsRows),
		modPage(ui.ModGlobalsScope, &globalsRows),
		modPage(ui.ModDocumentsScope, &documentsRows),
		modPage(ui.ModDollsScope, &dollsRows),
		modPage(ui.ModFilesScope, filesRows()),
		page(ui.ModScriptsScope, (*edits).scriptFields, (*edits).setScriptField),
		dialoguesPage(page(ui.ModDialoguesScope, (*edits).dialoguesFields, (*edits).setDialoguesField)),
	}
}

// pageScope is the row of workspaceScopes that takes scope.
func pageScope(scope string) (workspaceScope, bool) {
	for _, r := range workspaceScopes {
		if r.scope == scope || strings.HasSuffix(r.scope, ".") && strings.HasPrefix(scope, r.scope) {
			return r, true
		}
	}
	return workspaceScope{}, false
}

func (s *mapInspectionEdits) WorkspaceFields(scope string) []ui.InspectionField {
	if !s.row().offersScope(scope) {
		return nil
	}
	if r, ok := pageScope(scope); ok {
		return r.fields(s, scope)
	}
	if s.model != nil {
		// A scope no row takes readies the workspace as a page's read does.
		_ = s.prepareWorkspace()
	}
	return nil
}

// metadataFields are the open map's name, description and meta words.
func (s *mapInspectionEdits) metadataFields() []ui.InspectionField {
	m, err := s.model.View()
	if err != nil {
		return nil
	}
	name, desc := s.metaTexts()
	out := []ui.InspectionField{workspaceText("name", fmt.Sprintf(s.inspector.word("editor.meta.name"), name.Field.Width-1), s.model.TextField(alm.MapNameText).Decode([]byte(m.Name))), workspaceText("description", fmt.Sprintf(s.inspector.word("editor.meta.text"), desc.Field.Width-1), mapDescription(m, s.row()))}
	for _, row := range []struct {
		key   string
		value uint32
	}{{"angle", math.Float32bits(m.Angle)}, {"0c", m.Meta.Word0C}, {"10", m.Meta.Word10}, {"14", m.Meta.Word14}, {"18", m.Meta.Bitmask}, {ui.ModeFieldKey, m.Meta.Word70}, {"74", m.Meta.Word74}} {
		if r, ok := s.row().metaRanges[row.key]; ok {
			out = append(out, s.inspector.metaRangeField(row.key, r, row.value))
			continue
		}
		if row.key == ui.ModeFieldKey {
			out = append(out, s.inspector.modeField(row.value))
			continue
		}
		if row.key == "0c" {
			out = append(out, s.inspector.startTimeField(row.value))
			continue
		}
		out = append(out, ui.InspectionField{Key: row.key, Label: fmt.Sprintf(s.inspector.word("editor.meta.raw"), row.key), Value: int64(row.value)})
	}
	return out
}

// needsMapChoice leaves the mission settings hidden until a map or mission is shown.
func (s *mapInspectionEdits) needsMapChoice(row *mod.Mission, rel string) bool {
	return s.model == nil && row == nil && rel == ""
}

// packageFields are the mod's package fields, or the start screen's with no
// mod open.
func (s *mapInspectionEdits) packageFields() []ui.InspectionField {
	if s.prepareWorkspace() != nil {
		return nil
	}
	if s.inspector.mod == nil {
		return s.startScreenFields()
	}
	s = s.overShown()
	p := s.workspace.Package
	dir := s.inspector.mod.dir
	out := []ui.InspectionField{workspaceText("folder", "Mod folder: Enter creates or opens", dir), workspaceText("id", "Mod ID (new folder's name)", p.ID), workspaceText("title", "Mod title", p.Title)}
	out = append(out, s.manifestFields()...)
	if m := s.workspace.Project; m != nil {
		field := ui.InspectionField{Key: "source", Label: "Source mission / Up, Down"}
		for n, entry := range m.Missions {
			name := entry.RowID()
			if entry.Title != "" {
				name = entry.Title + " (" + entry.RowID() + ")"
			}
			if entry.Off {
				name = s.inspector.word("editor.mod.disabled")
			}
			if entry.Kind == mod.MissionReplace {
				name += " / " + s.inspector.word("editor.mod.replace")
			}
			field.Choices = append(field.Choices, s.inspector.textChoice(int64(n+1), fmt.Sprintf("%s: %d", name, entry.Number)))
			if n == m.Selected {
				field.Value = int64(n + 1)
			}
		}
		out = append(out, field)
	}
	out = s.modFields(out)
	if d := s.workspace.Project; d != nil {
		head := s.inspector.word(missionGroupWords[groupHead])
		switch {
		case s.needsMapChoice(d.chosen(), d.ownMap()):
			out = slices.DeleteFunc(out, func(f ui.InspectionField) bool { return f.Column == 1 && f.Key != "source" })
			hint := s.inspector.pageLine(ui.NoteNone, "choosemap", head, s.inspector.word("editor.why.list"))
			hint.Column = 1
			out = append(out, hint)
		case d.chosen() == nil && s.namedMission(d.Loose) != 0:
			// A map only its file's name makes a mission has its head alone.
			out = slices.DeleteFunc(out, func(f ui.InspectionField) bool { return f.Column == 1 && f.Group != head })
		}
	}
	return out
}

// opensMod reports whether a W field change opens, unpacks or closes a mod
// rather than writing into a packed archive.
func opensMod(scope, key, value string) bool {
	if scope != "package" {
		return false
	}
	if key == "folder-open" || key == "closemod" || key == "unpack" || key == "unpack-replace" {
		return true
	}
	_, err := os.Lstat(strings.TrimSpace(value))
	return key == "folder" && strings.TrimSpace(value) != "" && err == nil
}

func (s *mapInspectionEdits) SetWorkspaceField(scope, key, value string) (_ *ui.InspectionDocument, said error) {
	defer s.referenceEdit(&said)()
	defer s.worded(&said)
	if !s.row().offersScope(scope) {
		return nil, fmt.Errorf("unknown workspace %q", scope)
	}
	if r, ok := pageScope(scope); ok {
		return r.set(s, scope, key, value)
	}
	if s.model == nil {
		return nil, wordErr("editor.mod.nomap")
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("unknown workspace %q", scope)
}

// setPackageField writes a package field, or opens, unpacks or closes a mod
// with no map open. A mod of the other game opens on the inspector of that game.
func (s *mapInspectionEdits) setPackageField(key, value string) (*ui.InspectionDocument, error) {
	if s.inspector.games != nil && (key == "folder-open" || key == "folder" && opensMod("package", key, value)) {
		if key == "folder" && s.Dirty() {
			return nil, &ui.WorkspaceLeave{Folder: manifestFolder(absolutePath(strings.TrimSpace(value)))}
		}
		if taken, err := s.inspector.games.openMod(strings.TrimSpace(value)); taken {
			return nil, err
		}
	}
	if s.inspector.mod != nil {
		if err := s.prepareWorkspace(); err != nil {
			return nil, err
		}
		if d, taken, err := s.setShownMap(key, value); taken {
			return d, err
		}
	}
	if s.model == nil && (!isManifestField(key) && !campaignFieldKey(key) && key != secondGamePickKey && key != "source" && key != "map" && key != "makemission" && key != "addmaps" && key != copyModMapsKey && key != copyModMapsReplaceKey && key != "save" && key != modMoveOldKey && key != "output" && key != "folder" && key != startPathKey && key != "newmod" && key != "closemod" && key != "unpack" && key != "unpack-replace" && key != "publish" && key != "publish-save" && key != "publish-replace" && !isMissionTextKey(key) && !isModAssetKey(key)) {
		if !opensMod("package", key, value) {
			return nil, wordErr("editor.mod.nomap")
		}
		if strings.TrimSpace(value) == "" {
			return s.closeMod(true)
		}
		return s.openWorkspace(strings.TrimSpace(value))
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	if key == "folder" {
		return s.openOrCreateWorkspace(strings.TrimSpace(value))
	}
	if key == "folder-open" {
		if strings.TrimSpace(value) == "" {
			return s.closeMod(true)
		}
		return s.openWorkspace(strings.TrimSpace(value))
	}
	if key == "source" {
		index, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		return s.openModMap(index, "")
	}
	if key == "map" {
		index, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		return s.openMapEntry(index)
	}
	if key == addMapPacksKey {
		if packs := s.mapPacks(); packs != nil && len(packs.missing) != 0 {
			ids := slices.Concat(s.workspace.Package.Manifest.Requires, packs.missing)
			return s.setManifestField("requires", strings.Join(ids, ", "))
		}
		return nil, nil
	}
	if key == secondGamePickKey {
		return s.pickSecondGame()
	}
	if isManifestField(key) {
		d, err := s.setManifestField(key, value)
		if s.inspector.mod == nil && (key == "id" || key == "title") {
			s.checkpointForm()
		}
		return d, err
	}
	if s.workspace.Package.inCampaign() && campaignFieldKey(key) {
		return s.setCampaignField("campaign."+strconv.Itoa(s.workspace.Package.Number), key, value)
	}
	if next, handled, err := s.setModControl(key, value); handled {
		return next, err
	}
	return s.changeWorkspace(func(w *editorWorkspaceState) error {
		return s.editPackageField(w, key, value)
	})
}

// editPackageField sets the field key of the chosen mission's row in w.
func (s *mapInspectionEdits) editPackageField(w *editorWorkspaceState, key, value string) error {
	if err := s.fileMissionFixed(w); err != nil && !isMissionTextKey(key) {
		return err
	}
	at := s.missionSpec(w, &w.Package, value)
	if at.gone = wordErr("editor.mod.err.packagefield", key); rowTableKey(key) {
		at.gone = wordErr("editor.mod.err.partyfield")
	}
	return at.sets(key)
}

// editMissionKey renames the chosen mission row's key. The key, not the
// number, names the mission to a save that waits on it, so a number change
// keeps it; the mod's reader takes 1 to 32 of a-z, 0-9 and _, led by a
// letter, and one row of a key in the mod.
func (s *mapInspectionEdits) editMissionKey(w *editorWorkspaceState, value string) error {
	d := w.Project
	row := d.chosen()
	if row == nil {
		return wordErr("editor.mod.err.nomission")
	}
	if !mod.ValidRecordKey(value) {
		return wordErr("editor.mod.err.key")
	}
	for i, m := range d.Missions {
		if i != d.Selected && m.Key == value {
			return wordErr("editor.mod.err.keytaken", value, m.Number)
		}
	}
	before := *row
	row.Key = value
	if before.Map == "" && before.Key != value {
		b, held := d.Files[draftPlace(before).Map]
		to := draftPlace(*row)
		d.placeDrafts(before, to.Map)
		if held {
			d.Files[to.Map] = b
		}
	}
	return nil
}

func setMapName(m *mapedit.Editor, value string) error {
	encoded, err := m.TextField(alm.MapNameText).Encode(value)
	if err != nil {
		return err
	}
	return m.SetEncodedName(encoded)
}

func (s *mapInspectionEdits) setMapMetadata(key, value string) (*ui.InspectionDocument, error) {
	return s.change(func(m *mapedit.Editor) (bool, error) {
		before := m.Bytes()
		var err error
		switch key {
		case "name":
			err = setMapName(m, value)
		case "description":
			err = m.SetDescription(value)
		default:
			if key == "0c" {
				value = startTimeMinutes(value)
			}
			v, parseErr := strconv.ParseUint(strings.TrimSpace(value), 0, 32)
			if parseErr != nil {
				return false, wordCause(parseErr, "editor.err.rawmeta")
			}
			if r, ok := s.row().metaRanges[key]; ok {
				view, err := m.View()
				if err != nil {
					return false, err
				}
				held := map[string]uint32{ui.ModeFieldKey: view.Meta.Word70, "74": view.Meta.Word74}
				if err := r.admits(v, held[key]); err != nil {
					return false, err
				}
			}
			switch key {
			case "angle":
				err = m.SetAngle(math.Float32frombits(uint32(v)))
			case "0c":
				err = m.SetWord0C(uint32(v))
			case "10":
				err = m.SetWord10(uint32(v))
			case "14":
				err = m.SetWord14(uint32(v))
			case "18":
				err = m.SetBitmask(uint32(v))
			case ui.ModeFieldKey:
				err = m.SetWord70(uint32(v))
			case "74":
				err = m.SetWord74(uint32(v))
			default:
				return false, fmt.Errorf("unknown map metadata %q", key)
			}
		}
		return err == nil && !bytes.Equal(before, m.Bytes()), err
	})
}

func (s *mapInspectionEdits) currentPages() *mod.MissionPages {
	p := s.editorPages()
	if s.workspace == nil || p.Err != nil {
		return p
	}
	var saved editorWorkspaceState
	_ = json.Unmarshal(s.savedWorkspace, &saved)
	for name, b := range s.workspace.Pages {
		if before, exists := saved.Pages[name]; !exists || !bytes.Equal(before, b) {
			p.Put(name, b, s.inspector.pageLanguage())
		}
	}
	m := s.workspace.Package.mission(s.model.Bytes(), p.Files(), s.place())
	m.Mod, m.DialogueFiles = p.Entry.Mod, s.workspace.dialogueFiles()
	p.Entry = m
	return p
}

// mission is the package's mission row for map b and its pages, the map at
// place; the pages lie beside it, so the row names no texts folder.
func (p editorPackageSpec) mission(b []byte, pages map[string][]byte, place mod.MissionPlace) mod.Mission {
	m := mod.Mission{Mod: p.ID, File: mod.MissionsFile, Key: "map", Map: place.Map, MapBytes: bytes.Clone(b), TextFiles: pages}
	if !p.inCampaign() || p.Guest != 0 {
		m.Carry = mod.CarryJoin
	}
	return p.applyMission(m)
}

// missionPlace is where the map from source goes in a mod: the place rule
// under the stem of the source map's file name, a new map's stem "map", with
// .almx when the map holds the extended record.
func missionPlace(source string, extended bool) mod.MissionPlace {
	if ui.ParseMapSource(source).Kind == ui.SourceNew {
		source = ""
	}
	return mod.PlaceMission(mod.MissionStem(source), extended)
}

// place is missionPlace of the open map.
func (s *mapInspectionEdits) place() mod.MissionPlace {
	return missionPlace(s.source, s.model != nil && s.model.Profile().Extended)
}

// packageProtected is what test play and Save mod package must not overlap.
// The digest, pack and package save walk the selected mod folder.
func (s *mapInspectionEdits) packageProtected() []packageGuard {
	var out []packageGuard
	if input, ok := mapHostPath(ui.ParseMapSource(s.source), s.inspector.archives); ok && s.source != "" {
		out = append(out, packageGuard{dir: filepath.Dir(input), name: wordRef("editor.err.tp.guard.map")})
	}
	if s.inspector.mod != nil {
		out = append(out, packageGuard{dir: s.inspector.mod.dir, name: wordRef("editor.err.tp.guard.mod"), walked: true})
	}
	return out
}

// contextDraft is the part of the project the mod's context reads from its
// drafts, each file named with its bytes: the files mod.RebuildsContext
// names. A change of it builds the context again.
func (w *editorWorkspaceState) contextDraft() []byte {
	if w == nil || w.Project == nil {
		return nil
	}
	holds := func(rel string) bool { _, ok := w.Project.Files[rel]; return ok }
	var b bytes.Buffer
	for _, dep := range w.Package.Manifest.Requires {
		fmt.Fprintf(&b, "requires\x00%s\x00", dep)
	}
	for _, name := range slices.Sorted(maps.Keys(w.Project.Files)) {
		if !mod.RebuildsContext(name, holds) {
			continue
		}
		v := w.Project.Files[name]
		fmt.Fprintf(&b, "%s\x00%d\x00%t\x00", name, len(v), v == nil)
		b.Write(v)
	}
	return b.Bytes()
}

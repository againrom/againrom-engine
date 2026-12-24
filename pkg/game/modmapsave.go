package game

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"againrom/pkg/locale"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

// editorMod is the mod folder the map editor's Save writes into, with the
// missions its data/missions.toml declares in the install's language, and
// the context its admitted fork gives the editor: the table and tileset, the
// character catalog, and what applying the mod's data reported. Its files,
// the kinds whose files it holds and its check report make its overview.
type modWarned struct {
	key   string
	lines mod.Warnings
}

type editorMod struct {
	source, manifest []byte
	digest           string
	snapshot         map[string][32]byte
	ownershipRecord  []byte
	catalog          []mod.Character
	context          *editorContext
	report           ModDataReport
	fileOverrides    []string
	files, kinds     []string
	refusal          string // why the game refuses the mod's missions; empty when it admits them
	contextIssue     string
	contextCause     error
	refusalCause     error
	dir              string
	id               string
	// described is the mod's missions as read at open; missions is the list
	// modMissions joins of it.
	described mod.MissionData
	missions  mod.MissionData
	owned     bool
	packed    bool
	selected  string
	title     string
	// flow is the campaign and the missions of the mod's admitted fork, for
	// W's graph; nil when no fork was built.
	flow   *campaignFlow
	loaded *modrt.Result
	// checks are the answers the mission checks gave the rows over loaded.
	checks *modMapChecks
	// strips is the frame count of each strip the mod's files and drafts
	// hold for a tile group past the install's, by column; 0 for none.
	strips map[int][4]int
	// base is the base the mod was run for at open.
	base string
	// warned is the check's warnings for the project's mission rows, kept
	// for the rows and the towns draft they were made from.
	warned modWarned
	// filesCheck is the files page's report of the install files the mod
	// and the mods the starter enables carry, made when first shown.
	filesCheck *[]string
}

// SetMod is the editor's one open route: it opens the mod at dir, a folder or
// a packed file holding any kinds, runs it and makes it the mod the editor
// works in. Save writes the edited map to the path the mod's mission entry
// for that map names. A folder must lie outside the install or in a folder
// the editor's mod grants admit; a packed mod opens read-only.
func (x *MapInspector) SetMod(dir string) error {
	e := mod.Load(dir)
	if e.Err != nil {
		return fmt.Errorf(x.word("editor.mod.err.folder"), dir, e.Err)
	}
	tree, err := mod.OpenTree(dir)
	if err != nil {
		return fmt.Errorf(x.word("editor.mod.err.folder"), dir, err)
	}
	root := ""
	if x.archives != nil {
		root = x.archives.Root
	}
	if !tree.Packed() {
		barred, err := x.barredInInstall(dir)
		if err != nil {
			return err
		}
		if barred {
			return fmt.Errorf(x.word("editor.mod.err.ininstall"), dir, root)
		}
	}
	lang := locale.Fallback
	if root != "" {
		if l, ok := locale.ByBaseSuffix(x.archives.BaseID()); ok {
			lang = l.Code
		}
	}
	m, err := x.describedMod(dir, e, tree, lang)
	if err != nil {
		return err
	}
	owned := false
	if _, err := os.Lstat(filepath.Join(dir, editorPackageRecord)); err == nil && !tree.Packed() {
		if _, err := missionPackageOwnership(dir, editorPackageRecord, nil); err != nil {
			return err
		}
		owned = true
	}
	m.owned = owned
	m.manifest, _, err = mod.ReadInside(dir, mod.ManifestName)
	if err != nil {
		x.setEditorMod(nil)
		return err
	}
	m.digest, err = tree.Draft().Digest()
	if err != nil {
		x.setEditorMod(nil)
		return err
	}
	m.snapshot = map[string][32]byte{}
	for _, name := range m.files {
		data, err := tree.ReadFile(name)
		if err != nil {
			return err
		}
		m.snapshot[namefold.ModTree(name)] = sha256.Sum256(data)
	}
	if owned {
		m.ownershipRecord, err = os.ReadFile(filepath.Join(dir, editorPackageRecord))
		if err != nil {
			return err
		}
		m.snapshot[editorPackageRecord] = sha256.Sum256(m.ownershipRecord)
	}
	if issue := x.openModContext(m, e, root, draftView{}, nil); issue != nil {
		m.contextIssue, m.contextCause = issue.Error(), issue
	}
	x.setEditorMod(m)
	return nil
}

// barredInInstall reports that the unpacked mod folder dir lies in the
// install and in no folder the editor's mod grants admit.
func (x *MapInspector) barredInInstall(dir string) (bool, error) {
	if x.archives == nil || x.archives.Root == "" {
		return false, nil
	}
	inside, err := pathWithin(x.archives.Root, dir)
	if err != nil {
		return false, err
	}
	return inside && !admittedByGrant(dir, x.modWriteGrants()), nil
}

// describedMod is the mod of entry e at dir as the editor reads it: its
// missions in lang, listed as the Missions page lists them, its tree's
// files and the source of its missions file. SetMod opens it; diff_mods
// reads another mod through it.
func (x *MapInspector) describedMod(dir string, e mod.Entry, tree mod.Tree, lang string) (*editorMod, error) {
	d, src, err := mod.DescribeMissions(dir, e.Manifest.ID, lang, true)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", fmt.Sprintf(x.word("editor.mod.err.mod"), e.Manifest.ID), err)
	}
	listed, _ := x.modMissions(d, d.Missions)
	m := &editorMod{dir: dir, id: e.Manifest.ID, described: d, missions: listed, packed: tree.Packed(), title: e.Manifest.Title, source: bytes.Clone(src)}
	if err := m.readInventory(tree, nil); err != nil {
		return nil, fmt.Errorf("%s: %v", fmt.Sprintf(x.word("editor.mod.err.mod"), e.Manifest.ID), err)
	}
	return m, nil
}

// readInventory lists the files of the mod's tree, with the drafts applied, and
// the data kinds whose files it holds: what the overview shows.
func (m *editorMod) readInventory(tree mod.Tree, drafts map[string][]byte) error {
	files, err := tree.Draft().Files()
	if err != nil {
		return err
	}
	files = projectView(files, drafts).names
	slices.Sort(files)
	m.files, m.kinds = files, nil
	for _, k := range mod.DataKinds() {
		for _, name := range k.Files {
			if slices.Contains(files, name) {
				m.kinds = append(m.kinds, k.Name+": "+name)
			}
		}
	}
	return nil
}

// entryFor is the mission of the mod that names the map opened from source:
// the mission whose number an installed scenario map has, or the mission
// whose map path is the opened host file.
func (m *editorMod) entryFor(source string) (mod.Mission, bool) {
	switch src := ui.ParseMapSource(source); src.Kind {
	case ui.SourceNew:
		return m.unwrittenEntry()
	case ui.SourceScenario:
		for _, e := range m.missions.Missions {
			if src.HasNumber && e.Number == src.Number {
				return e, true
			}
		}
		return mod.Mission{}, false
	case ui.SourceLoose:
		return mod.Mission{}, false
	}
	opened, err := os.Stat(source)
	if err != nil {
		return mod.Mission{}, false
	}
	entries := m.missions.Missions
	if m.selected != "" {
		entries = append([]mod.Mission(nil), entries...)
		for n, e := range entries {
			if e.RowID() == m.selected {
				entries[0], entries[n] = entries[n], entries[0]
				break
			}
		}
	}
	for _, e := range entries {
		if st, err := os.Stat(filepath.Join(m.dir, filepath.FromSlash(e.Map))); err == nil && os.SameFile(opened, st) {
			return e, true
		}
	}
	return mod.Mission{}, false
}

// SaveIntoMod saves the current project through the staged package writer,
// the open map at the place openMapPlace names.
func (s *mapInspectionEdits) SaveIntoMod() (_ string, said error) {
	defer s.worded(&said)
	target, err := s.saveIntoMod()
	if err != nil {
		target, err = s.saveMapAlone(err)
	}
	return s.settleSave(target, err)
}

// saveMapAlone ends a save of the open mod that cause stopped: the open map and
// its texts go into their place by themselves, whatever another part of the mod
// lacks. What else the editor holds stays unsaved, and cause is its reason. The
// answer is cause when the map has no place in the mod, and the file's own
// refusal when the place does not take it.
func (s *mapInspectionEdits) saveMapAlone(cause error) (_ string, said error) {
	x, m := s.inspector, s.inspector.mod
	if s.model == nil || s.workspace == nil || m == nil || m.packed {
		return "", cause
	}
	var problems []ui.InspectionFinding
	s.saveNote, s.unwritten = "", nil
	if rel, _ := s.openMapPlace(); rel == "" {
		if _, own := s.OwnFile(); own {
			return "", cause // placeOpenMap wrote it to its own file
		}
		place, err := s.placeOpenMap()
		if err != nil {
			return "", cause
		}
		defer func() { said = place.done(said) }()
	}
	rel, _ := s.openMapPlace()
	b, err := s.encodeForSave()
	if err != nil {
		return "", err
	}
	if rel == "" || len(b) > mod.MaxFileBytes || extendedName(b, rel) != nil {
		return "", cause
	}
	var saved editorWorkspaceState
	decodeWorkspace(s.savedWorkspace, &saved)
	files := map[string][]byte{}
	d := s.project0()
	if d != nil {
		d = d.clone()
		s.takeBackPages(d, &saved)
		for _, name := range s.ownDraftNames(d) {
			files[name] = d.Files[name]
		}
	} else if !s.TextsInside() {
		files = s.recoveryCompanions(rel)
	}
	files[rel] = b
	root := ""
	if x.archives != nil {
		root = x.archives.Root
	}
	grants := x.modWriteGrants()
	for name := range files {
		if err := checkModMapDirectory(root, m.dir, filepath.Dir(filepath.Join(m.dir, filepath.FromSlash(name))), name, grants...); err != nil {
			return "", err
		}
	}
	copies, drop, err := m.keepDiskFiles(files)
	if err == nil {
		err = writeProjectCopy(m.dir, files, grants...)
	}
	if err == nil {
		err = checkWritten(filepath.Join(m.dir, filepath.FromSlash(rel)), b)
	}
	if err != nil {
		drop()
		return "", err
	}
	for _, name := range slices.Sorted(maps.Keys(copies)) {
		problems = append(problems, s.noteDiskCopy(name, copies[name]))
	}
	x.noteWrote(m.dir, files)
	s.source = filepath.Join(m.dir, filepath.FromSlash(rel))
	s.saved, s.savedInside = s.model.Bytes(), s.TextsInside()
	saved.Pages, saved.Variables, saved.Dialogues = s.workspace.Pages, s.workspace.Variables, s.workspace.Dialogues
	if own := s.project0(); own != nil && saved.Project != nil {
		for name := range files {
			if draft, held := own.Files[name]; held {
				saved.Project.Files[name] = draft
			} else {
				delete(saved.Project.Files, name)
			}
		}
	}
	s.savedWorkspace, s.saveProblems = workspaceBytes(&saved), problems
	if s.Dirty() {
		s.unwritten = cause
		s.addSaveNote(x.inLanguage(wordErr("editor.mod.err.mapsaved", s.source, cause)).Error())
	}
	return s.source, nil
}

// noteDiskCopy says that the version another program left of the file rel is
// kept as copy.
func (s *mapInspectionEdits) noteDiskCopy(rel, copy string) ui.InspectionFinding {
	note := fmt.Sprintf(s.inspector.word("editor.save.diskcopy"), rel, copy)
	s.addSaveNote(note)
	return ui.InspectionFinding{Rule: "disk-copy", Text: note}
}

func (s *mapInspectionEdits) saveIntoMod() (_ string, said error) {
	s.saveNote, s.saveProblems, s.unwritten = "", nil, nil
	x := s.inspector
	if x.mod == nil || x.mod.packed {
		was := x.mod == nil
		if was && s.model == nil {
			return "", errors.New(x.word("editor.mod.err.nofoldername"))
		}
		if err := s.ensureMod(); err != nil {
			return "", err
		}
		if was {
			return s.source, nil
		}
	}
	m := x.mod
	if s.model == nil {
		return s.saveWorkspacePackage(m.dir, packageSaveOptions{save: true})
	}
	if err := s.prepareWorkspace(); err != nil {
		return "", err
	}
	place, err := s.placeOpenMap()
	if err != nil {
		return "", err
	}
	defer func() { said = place.done(said) }()
	placed := packageSaveOptions{placed: true, save: true}
	if x.archives != nil && x.archives.Containers != nil ||
		s.workspace.Project != nil && s.workspace.Project.Selected < 0 && bytes.Equal(s.saved, s.model.Bytes()) {
		return s.saveWorkspacePackage(m.dir, placed)
	}
	// With no install open the map file alone is written; the mod's other
	// edits stay unsaved.
	problems := s.noteProblem(s.noteProblem(nil, s.dialoguesGate()), s.gate())
	e, ok := m.entryFor(s.source)
	if d := s.workspace.Project; d != nil && d.Selected >= 0 {
		var err error
		e, err = d.selected(s.workspace.Package, x.word)
		if err != nil {
			return "", err
		}
		ok = !e.Off
	} else if d != nil && d.Loose != "" {
		// A map of the mod no row names is saved at its own path.
		e, ok = mod.Mission{Map: d.Loose}, true
	}
	if !ok {
		return "", fmt.Errorf(x.word("editor.mod.err.noentry"), m.id, s.source, mod.MissionsFile)
	}
	b, err := s.encodeForSave()
	if err != nil {
		return "", fmt.Errorf("%s: %w", fmt.Sprintf(x.word("editor.mod.err.mod"), m.id), err)
	}
	if len(b) > mod.MaxFileBytes {
		return "", fmt.Errorf(x.word("editor.mod.err.mapsize"), len(b), mod.MaxFileBytes)
	}
	if err := extendedName(b, e.Map); err != nil {
		return "", err
	}
	old := []string(nil)
	if m.owned {
		old, err = missionPackageOwnership(m.dir, editorPackageRecord, nil)
		if err != nil {
			return "", err
		}
	}
	plan := missionPackagePlan{Source: m.dir, Owned: true, Unchecked: true}
	if err := x.writeEditorProject(m.dir, m.id, old, map[string][]byte{e.Map: b}, plan, true); err != nil {
		return "", fmt.Errorf("%s: %w", fmt.Sprintf(x.word("editor.mod.err.mod"), m.id), err)
	}
	if err := x.SetMod(m.dir); err != nil {
		return "", err
	}
	s.joinMod()
	s.saved, s.source, s.savedInside = s.model.Bytes(), filepath.Join(m.dir, filepath.FromSlash(e.Map)), s.TextsInside()
	if !s.workspaceSame() {
		s.addSaveNote(x.word("editor.save.package"))
	}
	s.saveProblems = problems
	return s.source, nil
}

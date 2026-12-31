package game

import (
	"bytes"
	"crypto/sha256"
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
	flow  *campaignFlow
	err   error
}

type editorMod struct {
	kept             []string
	refs             *referenceCache
	source, manifest []byte
	scriptEntry      string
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
	// sheetsOnDisk: the mod stated a density above 1 since it was opened, so
	// the project leaves its sheets on the disk (leavesSheet).
	sheetsOnDisk bool
	unpackAsked  *askedFile
	selected     string
	title        string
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
	numbers    *mapNumberSources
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
	if was := x.mod; was != nil && sameSaveName(was.dir, dir) {
		m.sheetsOnDisk = m.sheetsOnDisk || was.sheetsOnDisk
	}
	owned := false
	if _, err := os.Lstat(filepath.Join(dir, editorPackageRecord)); err == nil && !tree.Packed() {
		if _, err := missionPackageOwnership(dir, editorPackageRecord, nil); err != nil {
			return err
		}
		owned = true
	}
	m.owned = owned
	m.kept = tree.KeptFiles()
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

// barredInInstall reports that the unpacked mod folder dir lies in an
// install the editor knows and in no folder its mod grants admit.
func (x *MapInspector) barredInInstall(dir string) (bool, error) {
	for _, root := range x.installRoots() {
		inside, err := pathWithin(root, dir)
		if err != nil {
			return false, err
		}
		if inside {
			return !admittedByGrant(dir, x.modWriteGrants()), nil
		}
	}
	return false, nil
}

// describedMod is the mod of entry e at dir as the editor reads it: its
// missions in lang, listed as the Maps page lists them, its tree's
// files and the source of its missions file. SetMod opens it; a diff of mods
// reads another mod through it.
func (x *MapInspector) describedMod(dir string, e mod.Entry, tree mod.Tree, lang string) (*editorMod, error) {
	d, src, err := mod.DescribeMissions(dir, e.Manifest.ID, lang, true)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", fmt.Sprintf(x.word("editor.mod.err.mod"), e.Manifest.ID), err)
	}
	listed, _ := x.modMissions(d, d.Missions)
	m := &editorMod{dir: dir, id: e.Manifest.ID, described: d, missions: listed, packed: tree.Packed(), title: e.Manifest.Title, source: bytes.Clone(src),
		sheetsOnDisk: e.Manifest.Density() > 1}
	if entry := e.Manifest.Entry; entry != "" && !mod.ScriptPath(entry) {
		description, err := tree.Draft().Describe()
		if err != nil {
			return nil, err
		}
		for _, file := range description.Files {
			if (file.Kind == "entry script" || file.Kind == "read-me") && namefold.ModTree(file.Path) == namefold.ModTree(entry) {
				m.scriptEntry = file.Path
				break
			}
		}
	}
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
	if m.scriptEntry != "" && !slices.Contains(files, m.scriptEntry) {
		files = append(files, m.scriptEntry)
	}
	files = projectView(files, drafts).names
	slices.Sort(files)
	m.files, m.kinds = files, nil
	for _, k := range mod.TreeKinds() {
		if !k.Validates() && !k.Draft.Held {
			continue
		}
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
	src := ui.ParseMapSource(source)
	if src.Game != "" {
		return mod.Mission{}, false // a map of the other game's install
	}
	switch src.Kind {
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

// saveIntoMod saves the open project through the staged package writer: all
// of it, or with alone the open map and its texts. What stops that writer is
// about the mod, so the map is then written by itself.
func (s *mapInspectionEdits) saveIntoMod(alone bool) (string, error) {
	s.startSave()
	s.savedWhole = !alone
	target, err := s.saveProject(alone)
	if err != nil {
		target, err = s.saveMapAlone(err)
	}
	if err == nil && s.folderNote != "" {
		s.replaced = s.folderKept
		s.addSaveNote(s.folderNote)
		s.folderKept, s.folderNote = "", ""
	}
	return target, err
}

// saveOverMission is saveIntoMod that keeps the file a map of the game is
// written over (DIV-7331). shown is the map the window shows.
func (s *mapInspectionEdits) saveOverMission(alone, shown bool) (string, error) {
	if at := s.freeFormInMod(); at != "" {
		target, err := s.saveAsInMod(at)
		if err == nil && !alone {
			target, err = s.saveOverMission(false, shown)
		}
		if err == nil {
			s.addSaveNote(fmt.Sprintf(s.inspector.word("editor.save.almx"), filepath.Base(at)))
		}
		return target, err
	}
	s.startSave()
	s.savedWhole = !alone
	over, err := s.keepModMission(shown)
	if err != nil {
		return "", err
	}
	s.over = over
	defer func() { s.over = nil }()
	target, err := s.saveIntoMod(alone)
	if over != nil && err != nil {
		if failed := over.putBack(); failed != "" && over.at != "" {
			return "", wordErr("editor.save.notputback", err, failed, over.at)
		}
	} else {
		s.noteReplaced(over)
	}
	return target, err
}

// formFile is the file of the open mod a save takes the open map into because
// its form needs another extension. It is empty when the map keeps its file,
// and for a row of the table: the layout that moves its map takes no name in use.
func (s *mapInspectionEdits) formFile() string {
	d, own := s.project0(), s.inspector.mod.pathIn(s.source)
	if d == nil || own == "" || d.Selected >= len(d.Missions) || d.chosen() != nil && s.fileMissionFixed(s.workspace) == nil {
		return ""
	}
	if to := s.savePath(own); to != own {
		return to
	}
	return ""
}

// freeFormInMod is freeForm for a map of the open mod.
func (s *mapInspectionEdits) freeFormInMod() string {
	if m := s.inspector.mod; s.model == nil || m == nil || m.packed {
		return ""
	}
	at := s.freeForm(s.source)
	if at == "" || s.prepareWorkspace() != nil || s.formFile() == "" {
		return ""
	}
	return at
}

// keepModMission is the copy of the mod's file the save writes over that is not
// the map's own: the mod's map of the mission this map of the game becomes, or
// the .almx an extended .alm goes into. It is nil when the save writes over
// none. A tab of the mission's map with nothing unsaved does not stop the map
// shown: the window closes it after.
func (s *mapInspectionEdits) keepModMission(shown bool) (*replacedMap, error) {
	x := s.inspector
	if s.model == nil || x.mod == nil || x.mod.packed {
		return nil, nil
	}
	mission := ui.ParseMapSource(s.source).Kind == ui.SourceScenario
	if !mission && s.savePath(s.source) == s.source {
		return nil, nil
	}
	if err := s.prepareWorkspace(); err != nil {
		return nil, err
	}
	rel := ""
	if mission {
		rel = s.placeInMod()
	} else {
		rel = s.formFile()
	}
	if rel == "" {
		return nil, nil
	}
	if open := x.openMaps; shown {
		defer func() { x.openMaps = open }()
		x.openMaps = slices.DeleteFunc(slices.Clone(open), func(t *mapInspectionEdits) bool { return t != s && !t.MapDirty() })
	}
	over, err := s.keepReplaced(filepath.Join(x.mod.dir, filepath.FromSlash(rel)), x.modWriteGrants()...)
	if over != nil {
		over.modPath = rel
	}
	return over, err
}

// saveMapAlone ends a save into the open mod that cause stopped: the open map
// and its texts go into their place by themselves, whatever another part of the
// mod lacks. A save of the whole mod names every other unsaved part as left out
// for cause; a save of the map says nothing of them. The answer is cause when
// the map has no place in the mod, and the file's own refusal when the place
// does not take it.
func (s *mapInspectionEdits) saveMapAlone(cause error) (string, error) {
	x, m := s.inspector, s.inspector.mod
	if s.model == nil || s.workspace == nil || m == nil || m.packed {
		return "", cause
	}
	whole := s.savedWhole
	s.startSave()
	s.savedWhole = whole
	rel := s.placeInMod()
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
	if d := s.project0(); d != nil {
		d = d.clone()
		s.takeBackPages(d, &saved)
		for _, name := range s.ownDraftNames(d) {
			files[name] = d.Files[name]
		}
	} else if !s.TextsInside() {
		files = s.recoveryCompanions(rel)
	}
	files[rel] = b
	if err := s.unfoldTexts(files, rel, b); err != nil {
		s.noteUnwritten(err)
	}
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
	copies, drop, err := m.keepDiskFiles(files, false, "")
	if err == nil {
		err = writeProjectOver(m.dir, files, m.snapshot, grants...)
	}
	if err != nil {
		drop()
		return "", err
	}
	s.over.recordWrite(files)
	for _, name := range slices.Sorted(maps.Keys(copies)) {
		s.saveProblems = append(s.saveProblems, s.noteDiskCopy(name, copies[name]))
	}
	if err := checkWritten(filepath.Join(m.dir, filepath.FromSlash(rel)), b); err != nil {
		return "", err
	}
	m.noteWrote(files)
	s.followFile(filepath.Join(m.dir, filepath.FromSlash(rel)))
	s.saved, s.savedInside = s.model.Bytes(), s.TextsInside()
	saved.Pages, saved.Variables, saved.Dialogues = s.workspace.Pages, s.workspace.Variables, s.workspace.Dialogues
	if own, p := s.project0(), saved.Project; own != nil && p != nil {
		if p.Files == nil {
			p.Files = map[string][]byte{}
		}
		for name := range files {
			if draft, held := own.Files[name]; held {
				p.Files[name] = draft
			} else {
				delete(p.Files, name)
			}
		}
		if own.Selected < 0 {
			p.Selected, p.Loose = -1, own.Loose
		}
	}
	s.savedWorkspace = workspaceBytes(&saved)
	if parts := s.UnsavedParts(); whole && len(parts) > 0 {
		s.unwritten = cause
		s.addSaveNote(x.inLanguage(wordErr("editor.mod.err.mapsaved", s.source, cause)).Error())
		for _, p := range parts {
			s.leaveOut(ui.LeftPart{UnsavedPart: p}, cause)
		}
	}
	s.savedWhole = false // the mod itself is not written
	return s.source, nil
}

// placeInMod is the path in the open mod the open map is saved at. A row with
// no map yet takes the next free one, and a map no row names the extension its
// form needs; empty for a map of no mod.
func (s *mapInspectionEdits) placeInMod() string {
	d := s.project0()
	if d == nil {
		return s.inspector.mod.pathIn(s.source)
	}
	was := d.ownMap()
	rel := was
	if d.Selected >= 0 && was == "" {
		rel = s.place().Free(s.projectFiles(d)).Map
	} else if d.Selected < 0 && was != "" {
		rel = s.savePath(was)
	}
	if rel != was {
		w := cloneWorkspace(s.workspace)
		if d.Selected < 0 {
			w.Project.Loose = rel
		} else {
			w.Project.placeDrafts(d.Missions[d.Selected], rel)
			w.Project.Missions[d.Selected].Map = rel
		}
		s.workspace, s.workspaceImage = w, workspaceBytes(w)
	}
	return rel
}

// noteDiskCopy says that the earlier version of the file rel is kept as copy.
func (s *mapInspectionEdits) noteDiskCopy(rel, copy string) ui.InspectionFinding {
	note := s.inspector.diskCopyNote(rel, copy)
	s.addSaveNote(note)
	return ui.InspectionFinding{Rule: "disk-copy", Text: note}
}

// saveProject is saveIntoMod's write of the project.
func (s *mapInspectionEdits) saveProject(alone bool) (string, error) {
	x := s.inspector
	if x.mod == nil {
		return "", wordErr("editor.mod.err.nofoldername")
	}
	if err := s.writableMod(); err != nil {
		return "", err
	}
	m := x.mod
	if s.model == nil {
		return s.saveWorkspacePackage(m.dir, packageSaveOptions{save: true})
	}
	if err := s.prepareWorkspace(); err != nil {
		return "", err
	}
	if x.archives != nil && x.archives.Containers != nil ||
		s.workspace.Project != nil && s.workspace.Project.Selected < 0 && bytes.Equal(s.saved, s.model.Bytes()) {
		var moved mod.LayoutChange
		opts := packageSaveOptions{save: true, moved: &moved, alone: alone}
		var rest *modRest
		if alone {
			rest = s.takeMapAlone()
		}
		target, err := s.saveWorkspacePackage(m.dir, opts)
		if rest != nil && err != nil {
			s.workspace, s.workspaceImage = rest.was, rest.image
		} else if rest != nil {
			saved := s.workspace.Package.Manifest.Requires
			rest.giveBack(s, moved)
			if !slices.Equal(saved, s.workspace.Package.Manifest.Requires) {
				s.addSaveNote(x.word("editor.mod.pack.draft"))
				if issue := s.draftModContext(s.workspace); issue != nil {
					s.addSaveNote(issue.Error())
				}
			}
		}
		return target, err
	}
	// With no install open the map and its texts alone are written; the mod's
	// other edits stay unsaved.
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
	plan := missionPackagePlan{Source: m.dir, SavedMap: e.Map, Owned: true, Unchecked: true}
	plan.Wrote = s.over.recordWrite
	plan.Kept = func(rel, copy string) {
		problems = append(problems, s.noteDiskCopy(rel, copy))
	}
	files := map[string][]byte{e.Map: b}
	if err := s.unfoldTexts(files, e.Map, b); err != nil {
		s.noteUnwritten(err)
	}
	if err := x.writeEditorProject(m.dir, m.id, old, files, plan, true); err != nil {
		return "", fmt.Errorf("%s: %w", fmt.Sprintf(x.word("editor.mod.err.mod"), m.id), err)
	}
	if err := x.SetMod(m.dir); err != nil {
		return "", err
	}
	s.joinMod()
	s.returnDrafts(nil, mod.LayoutChange{}, m.dir, m.dir, m)
	s.followFile(filepath.Join(m.dir, filepath.FromSlash(e.Map)))
	s.saved, s.savedInside = s.model.Bytes(), s.TextsInside()
	if s.MapDirty() {
		whole := s.savedWhole
		s.savedWhole = false
		if _, err := s.saveMapAlone(wordErr("editor.save.package")); err != nil {
			return "", err
		}
		s.savedWhole = whole
	}
	if !s.workspaceSame() {
		s.addSaveNote(x.word("editor.save.package"))
	}
	s.saveProblems = append(problems, s.saveProblems...)
	return s.source, nil
}

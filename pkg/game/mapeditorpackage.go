package game

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
)

const editorPackageRecord = ".editor-files.json"

// missionPackageFiles is the files of a package of mission m, whose map
// path is its place: the manifest, the mission table, the map, the pages
// beside it in lang's folder (or the page tree, keyed below the pages
// folder), the labels when there are any, and the files m carries.
func (p editorPackageSpec) missionPackageFiles(m mod.Mission, lang string, labels []byte, trees ...map[string][]byte) (map[string][]byte, error) {
	place := mod.MissionPlace{Map: m.Map}
	m.Texts = ""
	manifest, manifestErr := p.manifestBytes(nil)
	files := map[string][]byte{mod.ManifestName: manifest, m.Map: bytes.Clone(m.MapBytes)}
	d := editorModDocument{Missions: []mod.Mission{m}}
	rows, rowErr := writeHeld(mod.MissionsFile, nil, d.data())
	if rowErr != nil {
		name, data := d.unfinishedRows(mod.MissionsFile, rowErr)
		files[name] = data
	} else {
		files[mod.MissionsFile] = rows
	}
	for name, b := range m.DialogueFiles {
		files[place.Dialogs()+"/"+name+".toml"] = bytes.Clone(b)
	}
	for name, b := range m.TextFiles {
		files[place.Pages(lang)+"/"+name] = bytes.Clone(b)
	}
	if len(trees) != 0 {
		for name := range files {
			if strings.HasPrefix(name, place.Pages("")+"/") {
				delete(files, name)
			}
		}
		for name, b := range trees[0] {
			files[place.Pages("")+"/"+name] = bytes.Clone(b)
		}
	}
	if len(labels) > 0 {
		files[place.Labels()] = bytes.Clone(labels)
	}
	for name, b := range m.Carried {
		files[name] = bytes.Clone(b)
	}
	return files, errors.Join(manifestErr, rowErr)
}

// checkMissionRoute refuses the route of mission m, a guest or a replacing
// one, that the open install does not bear out. Save mod package and test play
// both stop on it before they write a file.
func (x *MapInspector) checkMissionRoute(m mod.Mission) error {
	c, err := x.installCampaign()
	if err != nil {
		return err
	}
	switch m.Kind {
	case mod.MissionReplace:
		f := &FrontEnd{InstallResources: InstallResources{Campaign: resolved(c, nil), Archives: x.archives}}
		address, _ := MissionMap(m.Number)
		return f.checkReplacing(m, address)
	case mod.MissionGuest:
		return checkGuest(c, x.archives.Containers, mod.MissionData{Missions: []mod.Mission{m}}, m)
	}
	return wordErr("editor.mod.err.route", m.Kind)
}

func (s *mapInspectionEdits) openOrCreateWorkspace(dir string) (*ui.InspectionDocument, error) {
	if dir == "" {
		return nil, wordErr("editor.mod.err.nonew")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	abs = manifestFolder(abs)
	if _, err := os.Lstat(abs); err == nil {
		if s.Dirty() {
			return nil, &ui.WorkspaceLeave{Folder: abs}
		}
		return s.openWorkspace(abs)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := s.inspector.ensureProposedParent(abs); err != nil {
		return nil, err
	}
	if _, err := s.changeHome(func(made *madeFolders) (string, error) {
		// A game with no guest mission has no route for a map no row names.
		if err := s.prepareWorkspace(); err != nil {
			return "", err
		}
		if p := s.workspace.Package; p.Kind == mod.MissionGuest && p.Number == 0 && !guestKind(s.row().testMission) {
			return s.newModAt(abs, made)
		}
		return s.saveWorkspacePackage(abs, packageSaveOptions{save: true})
	}); err != nil {
		return nil, err
	}
	return s.project(s.model)
}

// manifestFolder is the mod folder a chosen mod.toml lies in; any other path
// is answered as it is.
func manifestFolder(path string) string {
	if fi, err := os.Lstat(path); err == nil && hostfile.IsFile(fi) && namefold.HostEqual(filepath.Base(path), mod.ManifestName) {
		return filepath.Dir(path)
	}
	return path
}

func (s *mapInspectionEdits) openWorkspace(dir string) (*ui.InspectionDocument, error) {
	dir = manifestFolder(dir)
	x := s.inspector
	old := x.mod
	if err := x.SetMod(dir); err != nil {
		return nil, err
	}
	s.modDir = x.mod.dir
	var d *ui.InspectionDocument
	var err error
	if s.model != nil {
		// The saved bytes hold no texts record; the switch stays as it is.
		saved := s.saved
		if saved == nil {
			saved = s.model.Bytes()
		}
		if d, err = x.inspect(bytes.Clone(saved), s.source); err == nil {
			if next, ok := d.Edits.(*mapInspectionEdits); ok {
				next.textsInside, next.savedInside = s.textsInside, s.savedInside
			}
		}
	}
	if err != nil {
		x.setEditorMod(old)
		s.modDir = x.modFolder()
		return nil, err
	}
	s.showMission("")
	if s.model == nil {
		s.workspace, s.draftFlow = nil, nil
		s.undoWorkspace, s.redoWorkspace, s.workspaceHistory = nil, nil, false
	}
	// A packed mod stays read-only until the author agrees to unpack it.
	if x.mod.packed {
		target := filepath.Join(filepath.Dir(x.mod.dir), x.mod.id)
		return d, x.unpackQuestion(target, nil, "")
	}
	return d, nil
}

// closeMod closes the open mod and returns W to the start screen.
func (s *mapInspectionEdits) closeMod(force bool) (*ui.InspectionDocument, error) {
	x := s.inspector
	if x.mod == nil {
		return nil, nil
	}
	if !force && s.Dirty() {
		return nil, &ui.WorkspaceConfirmation{Action: "closemod", Message: x.word("editor.mod.askclose"), Confirm: x.word("editor.mod.closediscard")}
	}
	x.setEditorMod(nil)
	s.modDir = ""
	s.workspace, s.draftFlow, s.saveNote = nil, nil, ""
	s.undoWorkspace, s.redoWorkspace, s.workspaceHistory = nil, nil, false
	if s.model != nil {
		return s.project(s.model)
	}
	return nil, nil
}

// createNewMod makes a new mod of the New mod form, needing no open map. An
// open map goes in as a map no row names; the Maps page then offers its
// make buttons, and the author picks the kind and the number.
func (s *mapInspectionEdits) createNewMod() (*ui.InspectionDocument, error) {
	target, err := s.changeHome(s.newModFolder)
	if err != nil {
		return nil, err
	}
	note := s.inspector.word("editor.mod.created") + " " + s.inspector.mod.dir
	if s.model == nil {
		s.saveNote = note
		return nil, nil
	}
	if _, err := s.settleSave(target, nil); err != nil {
		return nil, err
	}
	left := s.saveNote
	s.saveNote = note
	s.addSaveNote(left)
	return s.project(s.model)
}

// newModFolder makes the folder <mods folder>/<id> with mod.toml through the
// mod folder writer (saveWorkspacePackage) and saves the open map, if any, into
// it as a map no row names. made takes the folders it made.
func (s *mapInspectionEdits) newModFolder(made *madeFolders) (string, error) {
	if err := s.prepareWorkspace(); err != nil {
		return "", err
	}
	x := s.inspector
	id := strings.TrimSpace(s.workspace.Package.ID)
	title := strings.TrimSpace(s.workspace.Package.Title)
	if err := x.checkModID(id); err != nil {
		return "", err
	}
	if title == "" {
		return "", wordErr("editor.mod.err.notitle")
	}
	dir := x.proposedModFolder(id)
	if dir == "" {
		return "", wordErr("editor.mod.err.nooutput")
	}
	_, missing := os.Lstat(filepath.Dir(dir))
	if err := x.ensureProposedParent(dir); err != nil {
		return "", err
	}
	if errors.Is(missing, os.ErrNotExist) {
		made.mods = filepath.Dir(dir)
	}
	s.workspace.Package.ID, s.workspace.Package.Title = id, title
	s.workspace.Package.Manifest.ID, s.workspace.Package.Manifest.Title = id, title
	return s.newModAt(dir, made)
}

// newModAt makes the mod folder dir with mod.toml and saves the open map, if
// any, into it as a map no row names. made takes the folder.
func (s *mapInspectionEdits) newModAt(dir string, made *madeFolders) (string, error) {
	if _, err := s.saveWorkspacePackage(dir, packageSaveOptions{manifestOnly: true}); err != nil {
		return "", err
	}
	made.mod = dir
	if s.model == nil {
		return "", nil
	}
	if _, err := s.changeWorkspace(func(w *editorWorkspaceState) error { return s.editModControl(w, "addmap", "") }); err != nil {
		return "", err
	}
	return s.saveIntoMod(false)
}

func (x *MapInspector) unpackQuestion(target string, was *hostfile.State, changed string) error {
	ask := &ui.WorkspaceConfirmation{
		Action:  "unpack",
		Message: fmt.Sprintf(x.word("editor.mod.askunpack"), target),
		Confirm: x.word("editor.mod.unpack"),
	}
	x.mod.unpackAsked = nil
	if was != nil && was.Present {
		x.mod.unpackAsked = &askedFile{target: target, was: *was}
		ask.Action = "unpack-replace"
		ask.Message = fmt.Sprintf(x.word("editor.mod.askunpackreplace"), target)
		ask.Confirm = x.word("editor.mod.replacefolder")
	}
	if changed != "" {
		ask.Message = fmt.Sprintf(x.word("editor.mod.unpackchanged"), changed) + " " + ask.Message
	}
	return ask
}

func unpackCheckError(target string, err error) error {
	var file *os.PathError
	if errors.As(err, &file) {
		target = file.Path
	}
	return wordCause(err, "editor.mod.unpackcheck", target)
}

func (s *mapInspectionEdits) unpackMod(action, value string) (*ui.InspectionDocument, error) {
	x := s.inspector
	if x.mod == nil || !x.mod.packed {
		return nil, nil
	}
	target := filepath.Join(filepath.Dir(x.mod.dir), x.mod.id)
	asked := x.mod.unpackAsked
	x.mod.unpackAsked = nil
	if value != "confirmed" {
		return nil, x.unpackQuestion(target, nil, "")
	}
	folder, _, err := x.admitModFolder(modFolderTarget{Dir: target, ID: x.mod.id, Replace: true})
	if err != nil {
		return nil, err
	}
	var was *hostfile.State
	if action == "unpack-replace" && asked != nil && asked.target == folder {
		was = &asked.was
	} else {
		was, err = hostfile.LookFolder(folder)
		if err != nil {
			return nil, unpackCheckError(folder, err)
		}
		if was.Present || action == "unpack-replace" {
			return nil, x.unpackQuestion(folder, was, "")
		}
	}
	if err := s.copyPacked(folder, was.Present, nil, was); err != nil {
		var changed *hostfile.ChangedError
		if errors.As(err, &changed) {
			now, err := hostfile.LookFolder(folder)
			if err != nil {
				return nil, unpackCheckError(folder, err)
			}
			return nil, x.unpackQuestion(folder, now, changed.Path)
		}
		return nil, err
	}
	d, err := s.openWorkspace(target)
	if err != nil {
		return nil, err
	}
	note := x.word("editor.mod.unpacked") + " " + target
	s.saveNote = note
	if d != nil {
		if next, ok := d.Edits.(*mapInspectionEdits); ok {
			next.saveNote = note
		}
	}
	return d, nil
}

// activateWorkspaceMission makes these edits hold the map of the project's
// mission index, or with loose the map at that path no row names: the map
// left is flushed into the project's drafts, the target is read from its
// draft or the mod folder, and W's fields take the target's row, or none.
func (s *mapInspectionEdits) activateWorkspaceMission(index int, flush bool, unnamed ...string) (*ui.InspectionDocument, error) {
	x := s.inspector
	loose := strings.Join(unnamed, "")
	if s.workspace.Project == nil || loose == "" && (index < 1 || index > len(s.workspace.Project.Missions)) {
		return nil, wordErr("editor.mod.err.outside")
	}
	w := cloneWorkspace(s.workspace)
	if flush && s.model != nil {
		if err := s.syncModDocument(w, w.Pages, w.Variables, s.mapFileChanged()); err != nil {
			return nil, err
		}
	}
	entry := mod.Mission{Map: loose}
	if loose == "" {
		entry = w.Project.Missions[index-1]
	} else {
		index = 0
	}
	if entry.Off {
		return nil, wordErr("editor.mod.err.disabledopen")
	}
	source := entry.Map
	if entry.Map == "" {
		if address, ok := MissionMap(entry.Number); ok {
			source = strings.TrimPrefix(address, scenarioPrefix)
		}
		source = ui.MapSourceKey(ui.SourceScenario, source)
	} else if x.mod != nil {
		source = filepath.Join(x.mod.dir, filepath.FromSlash(entry.Map))
	}
	previous := ""
	if x.mod != nil {
		previous = x.mod.selected
		x.mod.selected = entry.RowID()
	}
	var candidate *ui.InspectionDocument
	var err error
	place := draftPlace(entry)
	fromDraft := false
	if b, ok := w.Project.Files[place.Map]; ok {
		candidate, err = x.inspect(b, source)
		fromDraft = true
	} else {
		candidate, err = x.Open(source)
	}
	if err != nil {
		if x.mod != nil {
			x.mod.selected = previous
		}
		return nil, err
	}
	next, ok := candidate.Edits.(*mapInspectionEdits)
	if !ok {
		if x.mod != nil {
			x.mod.selected = previous
		}
		return nil, x.inLanguage(wordErr("editor.err.noedit", source))
	}
	w.Project.Selected, w.Project.Loose = index-1, loose
	w.Package = modPackageSpec(entry, s.workspace.Package)
	w.takePages(next.workspace)
	kept := next.workspace.Variables
	s.openDialogues(w, source)
	if b, drafted := w.Project.Files[place.Labels()]; drafted {
		kept = nil
		if len(b) > 0 {
			kept, _ = decodeMapLabels(place.Labels(), b)
		}
	}
	next.noteVariables(openVariables(w, next.model, kept))
	for _, folder := range []string{strings.ReplaceAll(entry.Texts, "{lang}", x.pageLanguage()), place.Pages(x.pageLanguage())} {
		for name, b := range w.Project.Files {
			if folder != "" && filepath.ToSlash(filepath.Dir(name)) == folder {
				w.Pages[filepath.Base(name)] = bytes.Clone(b)
			}
		}
	}
	s.restoreSection(w)
	s.model, s.source, s.workspace, s.textsInside, s.savedInside = next.model, source, w, next.textsInside, next.savedInside
	s.saved = next.saved
	if fromDraft && s.modDiskBytes(place.Map) == nil {
		s.saved = nil
	}
	s.savedWorkspace = textsOf(s.savedWorkspace, next.savedWorkspace)
	s.eventBase, s.eventNote = next.eventBase, next.eventNote
	s.workspaceImage = workspaceBytes(w)
	s.refreshModSelection(true)
	candidate.Edits = s
	return candidate, nil
}

type packageSaveOptions struct {
	manifestOnly bool
	moved        *mod.LayoutChange // takes the move the save made of the mod's files
	alone        bool              // the save is of the open map: what the mod's rows lack is not said
	// save is a Save of the user's: no check of the mod is asked, and what the
	// game would refuse of the open map is written and reported
	// (SaveProblems). Without it the package is refused.
	save bool
}

// modFolderTarget is what every route to a mod folder fills before it writes:
// the folder, the id the folder is named for, whether an existing folder is to
// be replaced, whether the folder's earlier files are owned by an earlier
// write (the save and New mod claim them, an unpack does not) and the folders
// the write must keep clear of.
type modFolderTarget struct {
	Dir       string
	ID        string
	Replace   bool
	Owned     bool
	Protected []packageGuard
}

// admitModFolder is the one set of checks before a mod folder is written, in
// one order: the install, the id, the folder name, the parent folder, the
// write fence, an existing folder, and the files an earlier write owns.
// It answers the folder to write and those files.
func (x *MapInspector) admitModFolder(t modFolderTarget) (string, []string, error) {
	if x.archives == nil || x.archives.Containers == nil {
		return "", nil, wordErr("editor.mod.err.noinstall")
	}
	if err := x.checkModID(t.ID); err != nil {
		return "", nil, err
	}
	abs, err := filepath.Abs(t.Dir)
	if err != nil {
		return "", nil, err
	}
	if !namefold.HostEqual(filepath.Base(abs), t.ID) {
		if err := checkMissionPackageOverlap(abs, editorPackageRecord, t.Protected); err != nil {
			return "", nil, err
		}
		return "", nil, wordErr("editor.mod.err.foldername", t.ID)
	}
	parent, err := editorPhysicalDirectory(filepath.Dir(abs))
	if err != nil {
		return "", nil, err
	}
	folder := filepath.Join(parent, filepath.Base(abs))
	grants := x.modWriteGrants()
	guard, _ := admittedOnce(func(path string) error {
		return fenceEditorWrite(x.archives.Root, path, "Save mod package", grants...)
	})
	if err := guard(parent); err != nil {
		return "", nil, err
	}
	if t.Replace {
		if err := guard(folder); err != nil {
			return "", nil, err
		}
	}
	protected := t.Protected
	same := x.mod != nil && sameSaveName(x.mod.dir, folder)
	if same {
		protected = nil
	} else if _, err := os.Lstat(folder); err == nil && !t.Replace {
		return "", nil, wordErr("editor.mod.err.exists", folder)
	}
	var old []string
	if t.Owned && (x.mod == nil || x.mod.owned || !same) {
		old, err = missionPackageOwnership(folder, editorPackageRecord, protected)
		if err != nil {
			return "", nil, err
		}
	}
	return folder, old, nil
}

func (s *mapInspectionEdits) saveWorkspacePackage(dir string, extra ...packageSaveOptions) (target string, said error) {
	var opts packageSaveOptions
	if len(extra) > 0 {
		opts = extra[0]
	}
	x := s.inspector
	if err := s.prepareWorkspace(); err != nil {
		return "", err
	}
	var problems []ui.InspectionFinding
	refuse := func(err error) error {
		if !opts.save {
			return err
		}
		problems = s.noteProblem(problems, err)
		return nil
	}
	if opts.save && s.model != nil {
		_ = refuse(s.dialoguesGate())
	}
	// The texts of a map outside the mod are saved with its own file alone.
	outside, texts := !opts.manifestOnly && s.unplacedMap(), s.savedWorkspace
	for _, page := range workspaceScopes {
		if page.rows == nil || opts.save {
			continue
		}
		if err := s.modRowsGate(*page.rows); err != nil {
			return "", err
		}
	}
	var b []byte
	var err error
	mapLeft, loose := false, ""
	if d := s.workspace.Project; d != nil && d.Selected < 0 {
		loose = d.Loose
		// A map no row names takes the extension its form needs.
		if s.model != nil && loose != "" && s.savePath(loose) != loose {
			loose = s.savePath(loose)
			w := cloneWorkspace(s.workspace)
			w.Project.Loose = loose
			s.workspace = w
		}
	}
	if !opts.manifestOnly && s.model != nil && (s.workspace.Project == nil || s.workspace.Project.Selected >= 0 || loose != "") {
		if err := refuse(s.gate()); err != nil {
			return "", err
		}
		b, err = s.mapBytes(mapSave)
		if err != nil {
			if !opts.save {
				return "", err
			}
			// The rest of the mod is written with the map file as it is on the
			// disk; the map goes into the recovery copy.
			s.unwritten, mapLeft = err, true
			s.leaveOut(ui.LeftPart{Map: s.source}, err)
			s.addSaveNote(fmt.Sprintf(x.word("editor.save.mapleft"), s.source, x.inLanguage(err)))
			if b = nil; ui.ParseMapSource(s.source).Kind == ui.SourceHost {
				b, _ = os.ReadFile(s.source)
			}
			if b == nil {
				b = s.model.Bytes()
			}
		}
	}
	// A save with a map writes the guest mission test play makes of it; a
	// mod with no map open writes its pages alone.
	if len(b) > 0 && !opts.save {
		if err := s.TestPlayRefusal(); err != nil {
			return "", err
		}
	}
	p := s.workspace.Package
	folder, old, err := x.admitModFolder(modFolderTarget{Dir: dir, ID: p.ID, Owned: true, Protected: s.packageProtected()})
	if err != nil {
		return "", err
	}
	var m mod.Mission
	var missions []mod.Mission
	files := map[string][]byte{}
	var layout mod.LayoutChange
	var held map[string][]byte
	var whole, rowsLeft *editorWorkspaceState
	defer func() {
		if whole != nil {
			s.workspace = whole
		}
	}()
	switch {
	case opts.manifestOnly || s.workspace.Project == nil && s.model == nil:
		files[mod.ManifestName], err = p.manifestBytes(nil)
		if err != nil {
			return "", err
		}
	case s.workspace.Project != nil:
		// The other open maps' drafts stay out of this save and in the project.
		held, whole = s.heldDrafts()
		if opts.save {
			files, missions, m, layout, err = s.retainedPackageFiles(b, func(d *editorModDocument, rel string, err error) {
				rowsLeft = cloneWorkspace(s.workspace)
				if opts.alone {
					return
				}
				s.unwritten = err
				s.leaveOut(ui.LeftPart{UnsavedPart: s.partOf(d, rel)}, err)
				s.addSaveNote(fmt.Sprintf(x.word("editor.save.rowsleft"), rel, x.inLanguage(err), mod.Unfinished(rel)))
			})
		} else {
			files, missions, m, layout, err = s.retainedPackageFiles(b)
		}
		if err != nil {
			return "", err
		}
	default:
		m = p.mission(b, s.workspace.ownPages(), s.place())
		m.DialogueFiles = s.workspace.dialogueFiles()
		missions = []mod.Mission{m}
		files, err = p.missionPackageFiles(m, x.pageLanguage(), s.labelsForSave())
		if err != nil {
			// The route is refused in test play's words before its row is.
			if !opts.save {
				if route := x.checkMissionSet(missions, projectView(nil, files)); route != nil {
					return "", route
				}
			}
			return "", err
		}
		if rel, text, edited := s.editedSection(s.workspace); edited {
			files[rel] = text
		}
	}
	if len(missions) > 0 && !opts.save {
		if err := x.checkMissionSet(missions, projectView(nil, files)); err != nil {
			return "", err
		}
	}
	address, _ := MissionMap(m.Number)
	if m.Map != "" {
		if rows := x.checkModMap(m, address, s.workspace); hasError(rows) {
			if err := refuse(s.loaderRefusal(rows)); err != nil {
				return "", err
			}
		}
	}
	pagesRoot := mod.MissionPlace{Map: m.Map}.Pages("") + "/"
	if !opts.manifestOnly && s.workspace.Project == nil && m.Map != "" {
		pages, err := s.exportPageTree(folder, old)
		if err != nil && !opts.save {
			return "", err
		} else if err != nil {
			pages, _ = s.pagesForSave()
		}
		for name := range files {
			if strings.HasPrefix(name, pagesRoot) {
				delete(files, name)
			}
		}
		for name, b := range pages {
			files[pagesRoot+name] = b
		}
	}
	if m.Map != "" {
		for name, b := range files {
			if !strings.HasPrefix(name, pagesRoot) || slices.Contains(old, name) {
				continue
			}
			original, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
			if err == nil && bytes.Equal(original, b) {
				delete(files, name)
			}
		}
	}
	if err := testPlayTargets(folder, old, files); err != nil && !(x.mod != nil && sameSaveName(x.mod.dir, folder)) {
		return "", err
	}
	wrote := map[string][]byte{}
	plan := missionPackagePlan{Check: x.admitMissionPackage, Expected: missions, Word: x.word, Owned: true, Wrote: func(files map[string][]byte) { wrote = files }}
	plan.Unchecked = opts.save
	if opts.save {
		if len(b) > 0 && !mapLeft {
			// A map no row names is in loose: m is empty for it.
			plan.SavedMap = cmp.Or(m.Map, loose)
		}
		plan.Kept = func(rel, copy string) {
			problems = append(problems, s.noteDiskCopy(rel, copy))
		}
	}
	if s.workspace.Project != nil {
		plan.Source = s.retainedSource(folder)
	}
	from, prior := folder, x.mod
	before := s.project0()
	if x.mod != nil {
		from = x.mod.dir
	}
	inPlace := before != nil && prior != nil && sameSaveName(from, folder)
	if inPlace {
		for _, name := range scriptNames(before) {
			sum, known := prior.snapshot[namefold.ModTree(name)]
			if sameProjectFile(sum, known, files[name]) {
				delete(files, name)
			}
		}
	}
	if err := x.writeEditorProject(folder, p.ID, old, files, plan, plan.Source == folder || len(old) > 0); err != nil {
		return "", err
	}
	s.over.recordWrite(wrote)
	if err := x.SetMod(folder); err != nil {
		return "", err
	}
	// The undo steps still leave the sheets on the disk.
	x.mod.sheetsOnDisk = x.mod.sheetsOnDisk || prior != nil && prior.sheetsOnDisk
	s.joinMod()
	if err := x.mod.checkWritten(wrote); err != nil {
		return "", err
	}
	x.mod.selected = m.RowID()
	project, err := x.mod.document()
	if err != nil {
		return "", err
	}
	whole = nil
	project.shareWith(before)
	refreshed := map[string][]byte{}
	if inPlace {
		for _, name := range slices.Concat(scriptNames(before), scriptNames(project)) {
			if sameScriptText(before.Files[name], project.Files[name]) {
				continue
			}
			if opts.alone {
				// A map save leaves the mod drafts and their disk baseline together.
				key := namefold.ModTree(name)
				if b := before.Files[name]; b != nil {
					project.Files[name] = b
					x.mod.snapshot[key] = prior.snapshot[key]
				} else {
					delete(project.Files, name)
					delete(x.mod.snapshot, key)
				}
			} else {
				refreshed[name] = before.Files[name]
			}
		}
	}
	current := *s.workspace
	s.workspace = &current
	s.workspace.Project = project
	// The files imported under assets and files stay in the project, so an
	// undo past this save takes them out of the folder at the next one.
	for name, b := range files {
		if _, ok := s.workspace.Project.Files[name]; !ok && b != nil && importedModFile(name) {
			s.workspace.Project.Files[name] = b
		}
	}
	s.workspace.Package.ID, s.workspace.Package.Title = x.mod.id, x.mod.title
	s.workspace.Package.Manifest, _ = mod.ParseManifest(x.mod.manifest)
	s.workspace.Project.Selected, s.workspace.Project.Loose = -1, loose
	for i, entry := range x.mod.missions.Missions {
		if (m.Map != "" || m.RowID() != "") && entry.RowID() == m.RowID() {
			s.workspace.Project.Selected = i
			s.workspace.Package = modPackageSpec(entry, s.workspace.Package)
			break
		}
	}
	// The tab holds the file the save wrote: its row's map, or the map no
	// row names at its own path in the folder.
	if m.Map != "" {
		s.followFile(filepath.Join(folder, filepath.FromSlash(m.Map)))
	} else if loose != "" {
		s.followFile(filepath.Join(folder, filepath.FromSlash(loose)))
	}
	s.rebaseHistory(layout, from, folder, refreshed)
	s.workspaceImage = workspaceBytes(s.workspace)
	if len(b) > 0 && !mapLeft {
		s.saved, s.savedInside = s.model.Bytes(), s.TextsInside()
		s.inheritedTexts = nil
	}
	s.savedWorkspace = s.workspaceImage
	if rowsLeft != nil {
		// The rows that did not write stay in the window as unsaved changes.
		w := cloneWorkspace(s.workspace)
		kept := rowsLeft.Project.clone()
		w.Package = rowsLeft.Package
		w.Project.Selected, w.Project.Missions, w.Project.Points = kept.Selected, kept.Missions, kept.Points
		w.Project.Towns, w.Project.TownRecords = kept.Towns, kept.TownRecords
		s.workspace, s.workspaceImage = w, workspaceBytes(w)
	}
	if outside {
		s.savedWorkspace = textsOf(s.workspaceImage, texts)
	}
	s.returnDrafts(held, layout, from, folder, prior)
	if opts.moved != nil {
		*opts.moved = layout
	}
	s.saveProblems = problems
	return s.source, nil
}

package game

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/namefold"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// The files page's keys: "filter" narrows the install's paths; a row
// "install.<install path>" imports its replacement in a language folder by
// its field "<language>", and a row "held.<file in the mod>" is a file the
// mod holds under files/, which its field "drop" removes.
const (
	filesFilterKey  = ui.FilesFilterKey
	filesInstallRow = "install"
	filesHeldRow    = "held"
	filesDropKey    = "drop"
)

// filesShown is the most install paths the files page lists at once.
const filesShown = 40

// installListing is the install's paths a mod may replace, listed once for
// the archives from.
type installListing struct {
	from  *vfs.FS
	paths []string
}

// editorSounds is the install's sound archive at root, opened once.
type editorSounds struct {
	root   string
	opened bool
	fs     *vfs.FS
}

// installSounds is the sound archive of the editor's install, nil when it
// has none.
func (x *MapInspector) installSounds() *vfs.FS {
	if x.archives == nil {
		return nil
	}
	if !x.sounds.opened || x.sounds.root != x.archives.Root {
		x.sounds = editorSounds{root: x.archives.Root, opened: true}
		if fs, err := openSoundArchive(x.archives.Root); err == nil {
			x.sounds.fs = fs
		}
	}
	return x.sounds.fs
}

// installPaths is the files of the install's archives and sound archive of
// a kind a mod replaces, in address order.
func (x *MapInspector) installPaths() []string {
	if x.archives == nil || x.archives.Containers == nil {
		return nil
	}
	if x.listing != nil && x.listing.from == x.archives.Containers {
		return x.listing.paths
	}
	entries := x.archives.Containers.Entries()
	if s := x.installSounds(); s != nil {
		entries = append(entries, s.Entries()...)
	}
	var paths []string
	for _, e := range entries {
		if _, ok := mod.InstallFileKind(e.Address); ok {
			paths = append(paths, e.Address)
		}
	}
	slices.Sort(paths)
	x.listing = &installListing{from: x.archives.Containers, paths: paths}
	return paths
}

// forkedInstallSounds is a fork of the install's sound archive, nil with none.
func (x *MapInspector) forkedInstallSounds() *vfs.FS {
	if s := x.installSounds(); s != nil {
		return s.Fork()
	}
	return nil
}

// serveModFiles serves files on a's own file layer, a sound on sounds, as the
// game's launch serves them; the archives that carry the layer are returned.
func serveModFiles(a *Archives, files mod.FileData, sounds *vfs.FS) (*Archives, error) {
	own := layeredArchives(a, files.Order, sounds)
	return own, own.mods.serveInstallFiles(own, files.Files)
}

// heldInstallFiles is the files of files/ the project d holds, by
// "<language>:<install path>" folded. The project holds each such file of
// the folder with its bytes, so a file an undo took out is not held.
func (s *mapInspectionEdits) heldInstallFiles(d *editorModDocument) map[string]string {
	held := map[string]string{}
	for name, b := range d.Files {
		rest, ok := strings.CutPrefix(name, mod.FilesDir+"/")
		lang, address, two := strings.Cut(rest, "/")
		if ok && two && b != nil {
			held[namefold.Host(lang)+":"+mod.FoldAddress(address)] = name
		}
	}
	return held
}

// filesFields is W's files page: the filter, the files the mod replaces,
// the install's paths the filter matches with an import per language
// folder, and the override lines; none with no mod folder open.
func (s *mapInspectionEdits) filesFields() []ui.InspectionField {
	x := s.inspector
	if !s.modPageHolds() {
		return nil
	}
	line := x.pageLine
	d, err := s.projectOrOpen()
	if err != nil {
		return []ui.InspectionField{line(ui.NoteWarning, "error", "", err.Error())}
	}
	held := s.heldInstallFiles(d)
	filter := workspaceText(filesFilterKey, x.word("editor.files.filter"), x.filesFilter)
	filter.Meaning = x.word("editor.files.filter.hint")
	match, paths := x.filesMatch()
	out := []ui.InspectionField{filter, line(ui.NoteInfo, "summary", "", fmt.Sprintf(x.word("editor.files.summary"), len(held), len(match), len(paths)))}
	group := x.word("editor.files.held")
	for _, name := range slices.Sorted(maps.Values(held)) {
		out = append(out, ui.InspectionField{Key: filesHeldRow + "." + name + "." + filesDropKey, Group: group, Label: fmt.Sprintf(x.word("editor.files.drop"), name), Action: true})
	}
	play := []string{mod.CommonFiles, modrt.LanguageFor(x.mod.base)}
	for _, p := range match[:min(len(match), filesShown)] {
		for _, lang := range mod.InstallLanguages() {
			f := workspaceText(filesInstallRow+"."+p+"."+lang, fmt.Sprintf(x.word("editor.files.import"), languageLabel(lang)), "")
			f.Group, f.Pick = p, []string{strings.TrimPrefix(path.Ext(p), ".")}
			f.Meaning = x.word("editor.files.install")
			if name, ok := held[lang+":"+p]; ok {
				f.Meaning = fmt.Sprintf(x.word("editor.files.replaced"), name)
			}
			if !slices.Contains(play, lang) {
				f.Meaning += "; " + fmt.Sprintf(x.word("editor.files.otherlang"), languageLabel(lang))
			}
			out = append(out, f)
		}
	}
	if len(match) > filesShown {
		out = append(out, line(ui.NoteInfo, "shown", "", fmt.Sprintf(x.word("editor.files.shown"), filesShown, len(match))))
	}
	group = x.word("editor.files.overrides")
	lines := s.filesOverrides(d)
	if len(lines) == 0 {
		lines = []string{x.word("editor.files.nooverrides")}
	}
	for i, l := range lines {
		out = append(out, line(ui.NoteNone, fmt.Sprintf("override.%d", i), group, l))
	}
	if x.modNotEnabled(x.mod) {
		out = append(out, line(ui.NoteInfo, fmt.Sprintf("override.%d", len(lines)), group, x.word("editor.files.notenabled")))
	}
	return out
}

// setFilesField makes one edit of the files page: the filter narrows the
// list, an import or a removal is a draft step.
func (s *mapInspectionEdits) setFilesField(key, value string) (*ui.InspectionDocument, error) {
	return s.modPageEdit(key, value, s.filesEdit, filesFilterKey)
}

func (s *mapInspectionEdits) filesEdit(key, value string) (*ui.InspectionDocument, error) {
	x := s.inspector
	if key == filesFilterKey {
		x.filesFilter = value
		return nil, nil
	}
	if at := filesRow(key); at.Kind == filesInstallRow && at.Field != "" {
		_, d, err := s.ImportInstallFile(at.Field, at.ID, value, false)
		return d, err
	}
	return s.editKind(func(k kindFiles) error { return s.filesDraft(k, key, value) })
}

// filesDraft is the files page's edit of key to value in the draft step k:
// a held row's drop takes its file out of the project, and an install
// row's language field imports the host file value as the replacement of
// that path in that folder, in the same step.
func (s *mapInspectionEdits) filesDraft(k kindFiles, key, value string) error {
	x := s.inspector
	switch at := filesRow(key); {
	case at.Kind == filesHeldRow && at.Field == filesDropKey:
		held, ok := s.heldModFile(at.ID)
		if !ok || !strings.HasPrefix(held, mod.FilesDir+"/") {
			return x.modGone("editor.files.err.gone", key)
		}
		return k.drop(held)
	case at.Kind == filesInstallRow && at.Field != "":
		im, err := s.filesImport(at.Field, at.ID, value)
		if err != nil {
			return err
		}
		return k.importFiles(im)
	}
	return x.modGone("editor.files.err.gone", key)
}

// ImportInstallFile copies the host file source into the open mod as its
// replacement of the install file at address in language folder lang,
// held to the folder's rules and, through the draft's context, to the rule
// the game serves it by. It is one undo step, through the one file import.
func (s *mapInspectionEdits) ImportInstallFile(lang, address, source string, replace bool) (string, *ui.InspectionDocument, error) {
	if err := s.prepareWorkspace(); err != nil {
		return "", nil, err
	}
	if err := s.modPageGate(); err != nil {
		return "", nil, err
	}
	im, err := s.filesImport(lang, address, source)
	if err != nil {
		return "", nil, err
	}
	rels, d, err := s.importModFiles(nil, im, replace, func() (*ui.InspectionDocument, error) {
		_, d, err := s.ImportInstallFile(lang, address, source, true)
		return d, err
	})
	if err != nil {
		return "", nil, err
	}
	return rels[0], d, nil
}

// filesImport is the host file source on its way into the mod as the
// replacement of the install file at address in language folder lang,
// checked by the rule of that folder.
func (s *mapInspectionEdits) filesImport(lang, address, source string) (pageImport, error) {
	x := s.inspector
	if source == "" {
		return pageImport{}, errors.New(x.word("editor.files.err.nofile"))
	}
	if !slices.Contains(mod.InstallLanguages(), lang) {
		return pageImport{}, x.modGone("editor.files.err.gone", filesInstallRow+"."+address+"."+lang)
	}
	rel := mod.FilesDir + "/" + lang + "/" + address
	check := func(data []byte) error {
		_, err := mod.DraftInstallFile(x.mod.id, rel, data)
		return err
	}
	data, err := x.hostFileBytes(source, mod.MaxInstallFileBytes, check, fmt.Errorf(x.word("editor.files.err.file"), source))
	if err != nil {
		return pageImport{}, err
	}
	return pageImport{files: []modDraftFile{{rel, data}}, edit: func(*editorWorkspaceState, []string) error { return nil }}, nil
}

// filesMatch is the install's paths the files page's filter matches and
// all its paths, in address order.
func (x *MapInspector) filesMatch() (match, paths []string) {
	paths = x.installPaths()
	want := mod.FoldAddress(x.filesFilter)
	for _, p := range paths {
		if strings.Contains(p, want) {
			match = append(match, p)
		}
	}
	return match, paths
}

// filesRow is key split by the files page's kinds of row.
func filesRow(key string) ui.ModRowAt {
	rows := filesRows()
	at, _ := ui.ModRowOf(key, rows.shape())
	return at
}

// filesRows is the files page as rows: each install path it lists, by the
// path, with a field a language folder, and each file the mod holds under
// files/, by its path in the mod, whose removal is its drop. The held rows
// stand after the install rows, so a write drops before it imports a file
// that adds a held row.
func filesRows() pageRows {
	return pageRows{files: heldFiles(), draft: (*mapInspectionEdits).filesDraft, kinds: []pageKind{
		{name: filesInstallRow, fields: mod.InstallLanguages(), ids: func(s *mapInspectionEdits, _ mod.Data) []string {
			match, _ := s.inspector.filesMatch()
			return match[:min(len(match), filesShown)]
		}},
		{name: filesHeldRow, fields: []string{filesDropKey}, remove: filesDropKey, ids: func(s *mapInspectionEdits, _ mod.Data) []string {
			if s.workspace.Project == nil {
				return nil
			}
			return slices.Sorted(maps.Values(s.heldInstallFiles(s.workspace.Project)))
		}},
	}}
}

// filesOverrides is the override lines the mod check prints for the open
// mod with the mods the starter enables, the project d's files/ in place of
// the folder's; made once per context.
func (s *mapInspectionEdits) filesOverrides(d *editorModDocument) []string {
	m := s.inspector.mod
	if m.filesCheck == nil {
		lines := s.inspector.modFileOverrides(m, projectView(m.files, d.Files))
		m.filesCheck = &lines
	}
	return *m.filesCheck
}

// modNotEnabled is whether the starter's list is known and m is not in it.
func (x *MapInspector) modNotEnabled(m *editorMod) bool {
	h := x.testPlay
	return h != nil && h.EnabledMods != nil && !slices.Contains(h.EnabledMods(), m.id)
}

// modFileOverrides serves the install files of the enabled mods, with drafts
// over m's when m is enabled, as the game's launch serves them, and answers
// its override lines, or the refusal as the one line.
func (x *MapInspector) modFileOverrides(m *editorMod, view draftView) []string {
	h := x.testPlay
	modsDir := x.modsFolder()
	if h == nil || h.EnabledMods == nil || modsDir == "" || x.archives == nil || x.archives.Containers == nil {
		return nil
	}
	var entries []mod.Entry
	for _, id := range h.EnabledMods() {
		if id == m.id {
			entries = append(entries, mod.Load(m.dir))
			continue
		}
		e, err := mod.Resolve(modsDir, []string{id})
		if err != nil {
			return []string{err.Error()}
		}
		entries = append(entries, e...)
	}
	if len(entries) < 2 {
		return nil
	}
	result, err := modrt.Load(entries, m.base, nil, modrt.Options{})
	if err != nil {
		return []string{err.Error()}
	}
	lang := modrt.LanguageFor(m.base)
	files := mod.FileData{Order: mod.PrecedenceOf(result.Ordered)}
	for _, e := range result.Ordered {
		var of []mod.InstallFile
		for _, f := range result.Files.Files {
			if f.Mod == e.Manifest.ID {
				of = append(of, f)
			}
		}
		if e.Manifest.ID == m.id {
			if of, err = mod.OverlayInstallFiles(m.id, lang, of, view); err != nil {
				return []string{err.Error()}
			}
		}
		files.Files = append(files.Files, of...)
	}
	archives := *x.archives
	archives.mods = nil
	served, err := serveModFiles(&archives, files, x.forkedInstallSounds())
	if err != nil {
		return []string{err.Error()}
	}
	f := &FrontEnd{InstallResources: InstallResources{Archives: served}}
	var out []string
	for _, o := range f.ModFileOverrides() {
		out = append(out, "override: "+o)
	}
	return out
}

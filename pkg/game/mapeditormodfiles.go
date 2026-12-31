package game

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/launch"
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
	own.mods.whole = files.Whole
	return own, own.mods.serveInstallFiles(own, files.Files)
}

// heldInstallFiles is the files of files/ the project d holds, by
// "<language>:<install path>" folded. The project holds each such file of
// the folder with its bytes, so a file an undo took out is not held; a sheet
// it leaves on the disk (leavesSheet) is.
func (s *mapInspectionEdits) heldInstallFiles(d *editorModDocument) map[string]string {
	held := map[string]string{}
	take := func(name string) {
		if key := installFileKey(name); key != "" {
			if folder := mod.FrameFolder(name); folder != "" {
				held[installFileKey(folder)] = folder + "/"
			} else {
				held[key] = name
			}
		}
	}
	for _, rel := range s.inspector.mod.sheetsLeft(d) {
		take(mod.FilesDir + rel[len(mod.FilesDir):])
	}
	for name, b := range d.Files {
		if b != nil {
			take(name)
		}
	}
	return held
}

// pictureDensity is the density the manifest of the mod in work states.
func (s *mapInspectionEdits) pictureDensity() int {
	if s.workspace == nil {
		return 1
	}
	return s.workspace.Package.Manifest.Density()
}

func installFileKey(name string) string {
	rest, ok := strings.CutPrefix(name, mod.FilesDir+"/")
	lang, address, two := strings.Cut(rest, "/")
	if !ok || !two {
		return ""
	}
	return namefold.Host(lang) + ":" + mod.FoldAddress(mod.InstallAddress(address))
}

func installExtensions(address string) []string {
	ext := namefold.Host(strings.TrimPrefix(path.Ext(address), "."))
	if ext == "bmp" {
		return []string{ext, "png"}
	}
	return []string{ext}
}

// importInstallFile is the host file the value names on its way into the mod
// as the replacement of the install file at the row's path in language folder
// lang, held to the rules the game serves it by.
func importInstallFile(at *recordAt[string], lang string) (pageImport, error) {
	x := at.x
	if mod.InstallAddress(at.id) != at.id {
		return pageImport{}, at.gone
	}
	rel := mod.FilesDir + "/" + lang + "/" + at.id
	if kind, _ := mod.InstallFileKind(at.id); kind == mod.FilePicture {
		ext := namefold.Host(strings.TrimPrefix(path.Ext(at.value), "."))
		pick := installExtensions(at.id)
		if !slices.Contains(pick, ext) {
			return pageImport{}, wordErr("editor.files.err.extension", at.id, strings.Join(pick, ", "), at.value)
		}
		if ext == "png" {
			rel = strings.TrimSuffix(rel, path.Ext(rel)) + ".png"
		}
	}
	held := at.s.heldInstallFiles(at.project)
	if folder := held[installFileKey(rel)]; strings.HasSuffix(folder, "/") {
		return pageImport{}, mod.DuplicateInstallFile(x.mod.id, rel, folder)
	}
	check := func(data []byte) error {
		f, err := mod.DraftInstallFile(x.mod.id, at.s.pictureDensity(), rel, data)
		if err != nil || f.Parts == nil || x.archives == nil || x.archives.Containers == nil {
			return err
		}
		archives := *x.archives
		archives.mods = nil
		_, err = serveModFiles(&archives, mod.FileData{Files: []mod.InstallFile{f}, Whole: true}, nil)
		return err
	}
	data, err := x.hostFileBytes(at.value, mod.MaxInstallFileBytes, check, wordErr("editor.files.err.file", at.value))
	if err != nil {
		return pageImport{}, err
	}
	files := appendInstallDraft(nil, held, rel, data)
	return at.brings(files, false, func(*recordAt[string], []string) error { return nil }), nil
}

func appendInstallDraft(files []modDraftFile, held map[string]string, rel string, data []byte) []modDraftFile {
	files = append(files, modDraftFile{rel, data})
	if old := held[installFileKey(rel)]; old != "" && !namesFile(old, rel) {
		files = append(files, modDraftFile{old, nil})
	}
	return files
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

// filesRows is the files page. The held rows stand after the install rows, so
// a write drops before it imports a file that adds a held row; the page shows
// them first.
func filesRows() *pageRows {
	heldRows := func(s *mapInspectionEdits, d *editorModDocument) []string {
		return slices.Sorted(maps.Values(s.heldInstallFiles(d)))
	}
	rank := func(f ui.InspectionField) int {
		switch {
		case f.Key == filesFilterKey || f.Key == "summary":
			return 0
		case strings.HasPrefix(f.Key, filesHeldRow+"."):
			return 1
		}
		return 2
	}
	named := func(at *fieldAt) *string { return &at.id }
	return &pageRows{files: heldFiles(), noted: true, arrange: func(_ *fieldAt, out shown) shown {
		slices.SortStableFunc(out, func(a, b ui.InspectionField) int { return rank(a) - rank(b) })
		return out
	}, records: []pageRecords{
		pageOwn("editor.files.",
			fieldRow[mod.Data]{key: filesFilterKey, show: func(at *pageAt) shown { return at.typed(at.x.filesFilter) }, press: func(at *fieldAt) (*ui.InspectionDocument, error) {
				at.x.filesFilter = at.value
				return nil, nil
			}},
			fieldRow[mod.Data]{key: "summary", show: func(at *pageAt) shown {
				match, paths := at.x.filesMatch()
				return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), len(at.s.heldInstallFiles(at.project)), len(match), len(paths)))
			}}),
		&recordKind[string]{words: "editor.files.", find: named, pageKind: pageKind{name: filesInstallRow, fields: mod.InstallLanguages(), ids: func(s *mapInspectionEdits, _ mod.Data) []string {
			match, _ := s.inspector.filesMatch()
			return match[:min(len(match), filesShown)]
		}}, head: func(at *recordAt[string]) string { return at.id }, rows: installFileRows()},
		&recordKind[string]{words: "editor.files.", find: named, pageKind: pageKind{name: filesHeldRow, fields: []string{filesDropKey}, remove: filesDropKey, ids: func(s *mapInspectionEdits, _ mod.Data) []string {
			d, err := s.projectOrOpen()
			if err != nil {
				return nil
			}
			return heldRows(s, d)
		}}, head: func(at *recordAt[string]) string { return at.x.word("editor.files.held") }, rows: []fieldRow[string]{
			{key: filesDropKey, show: func(at *recordAt[string]) shown {
				if strings.HasSuffix(at.id, "/") {
					return at.line(ui.NoteInfo, at.id)
				}
				f := at.button()
				f[0].Label = fmt.Sprintf(at.label(), at.id)
				return f
			}, set: func(at *recordAt[string]) error {
				held, ok := at.s.heldModFile(at.id)
				if !ok || !strings.HasPrefix(namefold.ModTree(held), mod.FilesDir+"/") {
					return at.gone
				}
				return at.k.drop(held)
			}},
		}},
		pageOwn("editor.files.",
			fieldRow[mod.Data]{key: "shown", show: func(at *pageAt) shown {
				match, _ := at.x.filesMatch()
				return at.only(len(match) > filesShown, func() shown { return at.line(ui.NoteInfo, fmt.Sprintf(at.label(), filesShown, len(match))) })
			}},
			fieldRow[mod.Data]{key: "override.", word: "overrides", show: showFileOverrides}),
	}}
}

// installFileRows are the imports of an install path, one a language folder.
func installFileRows() []fieldRow[string] {
	var rows []fieldRow[string]
	for _, lang := range mod.InstallLanguages() {
		rows = append(rows, fieldRow[string]{key: lang, word: "import", help: "install", refusal: "editor.files.err.nofile", show: func(at *recordAt[string]) shown {
			held := once(&at.fieldAt, "held", func() map[string]string { return at.s.heldInstallFiles(at.project) })
			f := at.typed("", installExtensions(at.id)...)
			f[0].Label = fmt.Sprintf(at.label(), languageLabel(lang))
			if name, ok := held[lang+":"+mod.FoldAddress(at.id)]; ok {
				f[0].Meaning = fmt.Sprintf(at.x.word("editor.files.replaced"), name)
			}
			if lang != mod.CommonFiles && lang != modrt.LanguageFor(at.x.mod.base) {
				f[0].Meaning += "; " + fmt.Sprintf(at.x.word("editor.files.otherlang"), languageLabel(lang))
			}
			return f
		}, file: func(at *recordAt[string]) (pageImport, error) { return importInstallFile(at, lang) }})
	}
	return rows
}

// showFileOverrides are the override lines, and a note for a mod the starter
// does not enable.
func showFileOverrides(at *pageAt) shown {
	x := at.x
	lines := at.s.filesOverrides(at.project)
	if len(lines) == 0 {
		lines = []string{x.word("editor.files.nooverrides")}
	}
	var out shown
	for i, l := range lines {
		out = append(out, x.pageLine(ui.NoteNone, at.key+strconv.Itoa(i), at.label(), l))
	}
	if x.modNotEnabled(x.mod) {
		out = append(out, x.pageLine(ui.NoteInfo, at.key+strconv.Itoa(len(lines)), at.label(), x.word("editor.files.notenabled")))
	}
	return out
}

// filesOverrides is the override lines the mod check prints for the open
// mod with the mods the starter enables, the project d's files/ in place of
// the folder's; made once per context.
func (s *mapInspectionEdits) filesOverrides(d *editorModDocument) []string {
	m := s.inspector.mod
	if m.filesCheck == nil {
		lines := s.inspector.modFileOverrides(m, s.pictureDensity(), projectView(m.files, d.Files))
		m.filesCheck = &lines
	}
	return *m.filesCheck
}

// starterMods is what the starter holds for the game of the open install, which
// every open map and the mod in work belong to; false when it cannot be asked.
func (x *MapInspector) starterMods() (launch.StarterMods, bool) {
	h := x.testPlay
	if h == nil || h.StarterMods == nil {
		return launch.StarterMods{Folder: x.modsFolder()}, false
	}
	g := x.installGame()
	gm := h.StarterMods(base.ModFamilyOf(g))
	if gm.Err != nil {
		return gm, false
	}
	if gm.Folder == "" {
		gm.Folder = h.ModsFolder
	}
	gm.Folder, _ = x.modsFolderFrom(gm.Folder)
	if gm.Shared && gm.Folder != "" {
		scan, _ := mod.Scan(gm.Folder)
		own := base.ModNamesOf(g)
		gm.GameMods = gm.Split(func(id string) bool { return mod.ForeignIn(scan, id, own) })
	}
	return gm, true
}

// modNotEnabled is whether the starter's list is known and m is not in it.
func (x *MapInspector) modNotEnabled(m *editorMod) bool {
	gm, ok := x.starterMods()
	return ok && !slices.Contains(gm.Active(), m.id)
}

func (x *MapInspector) enabledEntries(project mod.Entry) ([]mod.Entry, []launch.ModSettingValue, error) {
	gm, ok := x.starterMods()
	if !ok || gm.Folder == "" {
		return nil, nil, gm.Err
	}
	entries, err := gm.Entries(gm.Folder, project)
	return entries, gm.Settings, err
}

// loadProject runs project over base: with all, as the player runs it, else
// with its requirements and the declared defaults.
func (x *MapInspector) loadProject(project mod.Entry, base string, all bool, draft ...*mod.FolderDraft) (modrt.Result, error) {
	if !all {
		// An author edits a mod whatever the player has ticked.
		entries, err := mod.WithRequired(project, x.modsFolder(), nil)
		if err != nil {
			return modrt.Result{}, err
		}
		var opt modrt.Options
		if len(draft) > 0 {
			opt.Draft = draft[0]
		}
		return modrt.Load(entries, base, nil, opt)
	}
	entries, settings, err := x.enabledEntries(project)
	if err != nil {
		return modrt.Result{}, err
	}
	id := project.Manifest.ID
	if !slices.ContainsFunc(entries, func(e mod.Entry) bool { return e.Manifest.ID == id }) {
		entries = append(entries, project)
	}
	flags, err := launch.EntrySettings(entries, settings)
	if err != nil {
		return modrt.Result{}, err
	}
	return modrt.Load(entries, base, flags, modrt.Options{})
}

// modFileOverrides serves the install files of the enabled mods, with drafts
// over m's, at its draft's picture density, when m is enabled, as the game's
// launch serves them, and answers
// its override lines, or the refusal as the one line.
func (x *MapInspector) modFileOverrides(m *editorMod, density int, view draftView) []string {
	h := x.testPlay
	if h == nil || h.StarterMods == nil || x.archives == nil || x.archives.Containers == nil {
		return nil
	}
	entries, settings, err := x.enabledEntries(mod.Load(m.dir))
	if err != nil {
		return []string{err.Error()}
	}
	if len(entries) < 2 {
		return nil
	}
	flags, err := launch.EntrySettings(entries, settings)
	if err != nil {
		return []string{err.Error()}
	}
	result, err := modrt.Load(entries, m.base, flags, modrt.Options{})
	if err != nil {
		return []string{err.Error()}
	}
	lang := modrt.LanguageFor(m.base)
	files := mod.FileData{Order: mod.PrecedenceOf(result.Ordered), Whole: true}
	for _, e := range result.Ordered {
		var of []mod.InstallFile
		for _, f := range result.Files.Files {
			if f.Mod == e.Manifest.ID {
				of = append(of, f)
			}
		}
		if e.Manifest.ID == m.id {
			if of, err = mod.OverlayInstallFiles(m.id, density, lang, of, view); err != nil {
				return []string{err.Error()}
			}
		}
		files.Files = append(files.Files, of...)
	}
	archives := *x.archives
	archives.mods = nil
	served, err := serveModFiles(&archives, files, x.forkedInstallSounds())
	if err != nil {
		return []string{x.contextError(err)}
	}
	f := &FrontEnd{InstallResources: InstallResources{Archives: served}}
	var out []string
	for _, o := range f.ModFileOverrides() {
		out = append(out, "override: "+o)
	}
	return out
}

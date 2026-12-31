package mod

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"againrom/pkg/formats/sprpack"
	"againrom/pkg/hostfile"
	"againrom/pkg/locale"
	"againrom/pkg/namefold"
)

// MaxInstallFileBytes bounds one install file a mod carries.
const MaxInstallFileBytes = 16 << 20

// FileKind is what an install file is to the game, by its extension.
type FileKind string

const (
	FilePicture  FileKind = "picture"
	FileSound    FileKind = "sound"
	FileText     FileKind = "text"
	FileRegistry FileKind = "registry"
)

const registryFile = "map.reg"

// campaignRegistryFiles are the scenario archive's three registries a mod
// may replace as install files: the campaign spine, the world map and the
// NPC table beside it.
var campaignRegistryFiles = []string{"scenario.reg", "globalmap.reg", "npc.reg"}

// installFileKind reads extension admission from the tree table.
func installFileKind(ext string) (FileKind, bool) {
	for _, k := range dataKinds {
		if k.install != "" {
			for _, p := range k.Paths {
				if path.Ext(p) == ext {
					return k.install, true
				}
			}
		}
	}
	return "", false
}

// registryFileName reports whether name is a registry file's name: map.reg or
// one of the campaign registries.
func registryFileName(name string) bool {
	name = namefold.Host(name)
	return name == registryFile || slices.Contains(campaignRegistryFiles, name)
}

// InstallAddress maps a mod path below its language folder to the archive path.
func InstallAddress(name string) string {
	if ext := path.Ext(name); namefold.Host(ext) == ".png" {
		return strings.TrimSuffix(name, ext) + ".bmp"
	}
	return name
}

// InstallFileKind classifies an entry of the install itself.
func InstallFileKind(address string) (FileKind, bool) {
	if InstallAddress(address) != address {
		return "", false
	}
	kind, ok := installFileKind(namefold.Host(path.Ext(address)))
	if ok && kind == FileRegistry && !registryFileName(path.Base(address)) {
		return "", false
	}
	return kind, ok
}

// drawnOrPlayed reports a tree file that is only drawn or played by its
// extension: a mod's own PNG, or an install file of a kind that changes no
// state.
func drawnOrPlayed(name string) bool {
	ext := namefold.Host(path.Ext(name))
	kind, ok := installFileKind(ext)
	return ok && !kind.ChangesState()
}

// ChangesState reports whether a file of this kind can change game state.
// A text feeds the definitions the game builds its World from (the body list,
// item names, class and spell tables), and so does the map registry. A
// picture and a sound are only drawn and played: no reader on the World-hash or SAV path reads one.
func (k FileKind) ChangesState() bool { return k == FileText || k == FileRegistry }

// FilesChangeState reports whether any of the files can change game state.
func FilesChangeState(files []InstallFile) bool {
	for _, f := range files {
		if f.Kind.ChangesState() {
			return true
		}
	}
	return false
}

// InstallFile is one file a mod carries for an install path.
type InstallFile struct {
	Mod string
	// File is the file's path in the mod folder, slash-separated.
	File string
	// Lang is the language folder the file stands in: CommonFiles or a
	// language code.
	Lang string
	// Address is the install path the file shadows:
	// the archive's name, a slash and the path inside the archive.
	Address string
	Kind    FileKind
	Bytes   []byte
	// Parts reads the .256 or .16a sheet of a mod whose Density is above 1,
	// whose Bytes is nil; it is nil for every other file.
	Parts FileParts
	// Frames is a sheet given as a folder: its PNG files by number. A mod
	// whose Density is above 1 has them in FrameParts instead, unread.
	Frames     map[int][]byte
	FrameParts map[int]FileParts
	// Density is the picture density of the mod's manifest, 1 or more.
	Density int
	// Read reads the file again through the mod's tree.
	Read func() ([]byte, error)
}

// Errorf is a refusal of the file, naming the mod and the file.
func (f InstallFile) Errorf(format string, args ...any) error {
	return Source{Mod: f.Mod, File: f.File}.Errorf(format, args...)
}

func (f InstallFile) Refusal(err error) error {
	return atSource(Source{Mod: f.Mod, File: f.File}, err)
}

// FileData is the install files the mods carry for one install's language,
// in load order, with the order the mods state.
type FileData struct {
	Files []InstallFile
	Order Precedence
	// Whole has every frame of a dense sheet decoded where the files are
	// checked, not its headers alone.
	Whole bool
}

// Empty reports whether no mod carries an install file.
func (d FileData) Empty() bool { return len(d.Files) == 0 }

// FoldAddress is an install path as the archives compare it: ASCII letters
// folded, backslashes read as slashes.
func FoldAddress(a string) string {
	return namefold.Archive(strings.ReplaceAll(a, `\`, "/"))
}

// ReadInstallFiles reads the files/ folder of mod id at dir, whose manifest
// states density, and answers the
// files that apply on an install of language lang: per install path the
// language folder's file, else the common folder's. Every file of every
// language folder is held to the folder's rules, so a mod refused on one
// install is refused on each: a file outside a language folder, a language
// folder no language names, a file with no archive folder, an extension the
// game takes no file of, a file larger than MaxInstallFileBytes, a text that
// is not UTF-8, two files one install path names, and anything that is not a
// regular file. A mod with no files/ folder carries none.
func ReadInstallFiles(id string, density int, dir, lang string) ([]InstallFile, error) {
	t, err := OpenTree(dir)
	if err != nil {
		return nil, refuseSource(Source{Mod: id, File: FilesDir}, "file.os", "%v", err)
	}
	st, err := t.Lstat(FilesDir)
	switch {
	case os.IsNotExist(err):
		return nil, nil
	case err != nil:
		return nil, refuseSource(Source{Mod: id, File: FilesDir}, "file.os", "%v", err)
	case !st.IsDir():
		return nil, refuseSource(Source{Mod: id, File: FilesDir}, "file.notfolder", "is not a folder; install files stand in %s/%s/ or %s/<language>/", FilesDir, CommonFiles, FilesDir)
	}
	return readInstallFiles(id, density, t.FS(), t.parts, InstallLanguages(), lang)
}

// InstallLanguages is the language folders of files/: common, then each locale.
func InstallLanguages() []string {
	langs := []string{CommonFiles}
	for _, l := range locale.All() {
		langs = append(langs, l.Code)
	}
	return langs
}

// installFileAt is the file at rel in files/, held to the rules of one
// file; the folder walk and the editor's drafts both ask it. inParts gives the
// file of a dense mod in parts, nil for a folder of frames.
func installFileAt(id string, density int, rel string, size int64, read func() ([]byte, error), inParts func() (FileParts, error)) (InstallFile, error) {
	bad := func(why, format string, args ...any) (InstallFile, error) {
		return InstallFile{}, refuseSource(Source{Mod: id, File: rel}, why, format, args...)
	}
	parts := strings.Split(strings.TrimPrefix(rel, FilesDir+"/"), "/")
	switch {
	case len(parts) == 1:
		return bad("file.outside", "stands outside a language folder; install files stand in %s/%s/ or %s/<language>/", FilesDir, CommonFiles, FilesDir)
	case len(parts) == 2:
		return bad("file.noarchive", "names no archive: a file stands at its install path, the archive's name and the path inside it")
	}
	address := InstallAddress(strings.Join(parts[1:], "/"))
	kind, ok := InstallFileKind(address)
	if !ok {
		return bad("file.kind", "the game takes no install file of this kind; a mod carries .bmp or .png pictures, .256, .16a or .16 sheets, .pal palettes, .wav sounds, .txt texts and the map.reg, scenario.reg, globalmap.reg and npc.reg registries")
	}
	if size > MaxInstallFileBytes {
		return bad("file.large", "is larger than %d bytes", MaxInstallFileBytes)
	}
	f := InstallFile{Mod: id, File: rel, Lang: namefold.Host(parts[0]), Address: address, Kind: kind, Density: max(density, 1), Read: read}
	if f.Density > 1 && inParts != nil {
		p, err := inParts()
		if err != nil {
			return bad("file.os", "%v", err)
		}
		f.Read = func() ([]byte, error) { return io.ReadAll(io.NewSectionReader(p, 0, p.Size())) }
		if f.parted() {
			f.Parts = p
			return f, nil
		}
	}
	var err error
	if f.Bytes, err = read(); err != nil {
		return bad("file.os", "%v", err)
	}
	if kind == FileText && !utf8.Valid(f.Bytes) {
		return bad("file.notutf8", "is not UTF-8 text")
	}
	return f, nil
}

// DraftInstallFile is the editor's draft b of the file at rel in files/ of
// mod id, whose manifest states density, held to the rules of one file and of
// the language folders.
func DraftInstallFile(id string, density int, rel string, b []byte) (InstallFile, error) {
	var inParts func() (FileParts, error)
	if b != nil {
		inParts = func() (FileParts, error) { return bytes.NewReader(b), nil }
	}
	f, err := installFileAt(id, density, rel, int64(len(b)), func() ([]byte, error) { return b, nil }, inParts)
	if err != nil {
		return InstallFile{}, err
	}
	if langs := InstallLanguages(); !slices.Contains(langs, f.Lang) {
		return InstallFile{}, refuseSource(Source{Mod: f.Mod, File: f.File}, "file.lang", "%q is not a language folder: the folders are %s", f.Lang, strings.Join(langs, ", "))
	}
	return f, nil
}

// DraftView is the map editor's drafts over a mod's files, matched as the
// mod tree matches names; a nil draft takes its file out.
type DraftView interface {
	// Draft is the draft of the file rel names and whether one is held.
	Draft(rel string) ([]byte, bool)
	// Drafted is every drafted name, sorted, one spelling per folded name.
	Drafted() []string
}

// OverlayInstallFiles is the install files of mod id on language lang with
// view's drafts of files/ put over them, held to the language layers: a
// file view drafts is replaced by its draft or taken out. density is the
// draft manifest's, which the folder's files take too.
func OverlayInstallFiles(id string, density int, lang string, files []InstallFile, view DraftView) ([]InstallFile, error) {
	out := slices.DeleteFunc(slices.Clone(files), func(f InstallFile) bool { _, drafted := view.Draft(f.File); return drafted && !f.Folder() })
	folders := make(map[string]InstallFile)
	for i, f := range out {
		var err error
		if out[i], err = f.atDensity(density); err != nil {
			return nil, err
		}
		if f.Folder() {
			folders[namefold.ModTree(f.File)] = out[i]
		}
	}
	for _, rel := range view.Drafted() {
		if !strings.HasPrefix(namefold.ModTree(rel), FilesDir+"/") || keptPath(rel, false) {
			continue
		}
		b, _ := view.Draft(rel)
		var drawing []byte
		index, key := 0, ""
		if dir := FrameFolder(rel); dir != "" {
			if err := checkFrameFolder(id, dir); err != nil {
				return nil, err
			}
			key = namefold.ModTree(dir)
			var err error
			if index, err = frameIndex(Source{Mod: id, File: rel}, int64(len(b))); err != nil {
				return nil, err
			}
			if known, ok := folders[key]; ok || b == nil {
				known.putFrame(index, b)
				continue
			}
			rel, drawing, b = dir, b, nil
		} else if b == nil {
			continue
		}
		f, err := DraftInstallFile(id, density, FilesDir+rel[len(FilesDir):], b)
		if err != nil {
			return nil, err
		}
		if key != "" {
			f.emptyFolder()
			f.putFrame(index, drawing)
			folders[key] = f
		}
		if f.Lang != CommonFiles && f.Lang != lang {
			continue
		}
		at := slices.IndexFunc(out, func(o InstallFile) bool { return FoldAddress(o.Address) == FoldAddress(f.Address) })
		switch {
		case at < 0:
			out = append(out, f)
		case out[at].Lang == f.Lang:
			return nil, DuplicateInstallFile(f.Mod, f.File, out[at].File)
		case f.Lang != CommonFiles:
			out[at] = f
		}
	}
	sort.Slice(out, func(i, j int) bool { return FoldAddress(out[i].Address) < FoldAddress(out[j].Address) })
	return out, nil
}

// readInstallFiles is ReadInstallFiles over the mod folder fsys, whose files/
// folder exists; partsOf gives a file of it in parts.
func readInstallFiles(id string, density int, fsys fs.FS, partsOf func(rel string) (FileParts, error), langs []string, lang string) ([]InstallFile, error) {
	byLang := map[string][]InstallFile{}
	spelled := map[string]string{}
	err := fs.WalkDir(fsys, FilesDir, func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel == FilesDir {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || Kept(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		bad := func(why, format string, args ...any) error {
			return refuseSource(Source{Mod: id, File: rel}, why, format, args...)
		}
		parts := strings.Split(strings.TrimPrefix(rel, FilesDir+"/"), "/")
		if d.Type()&fs.ModeSymlink != 0 || !d.IsDir() && !hostfile.IsFileEntry(d) {
			return bad("file.notregular", "is not a regular file or folder")
		}
		if len(parts) == 1 && d.IsDir() {
			low := namefold.Host(parts[0])
			if !slices.Contains(langs, low) {
				return bad("file.lang", "%q is not a language folder: the folders are %s", parts[0], strings.Join(langs, ", "))
			}
			if first, dup := spelled[low]; dup {
				return bad("file.langtwice", "is the language folder %q, which %s/%s also spells; a mod has one folder per language", low, FilesDir, first)
			}
			spelled[low] = parts[0]
			return nil
		}
		folder := d.IsDir()
		if folder && !sheetFolder(rel) {
			return nil
		}
		if folder {
			if err := checkFrameFolder(id, rel); err != nil {
				return err
			}
		}
		info, err := d.Info()
		if err != nil {
			return bad("file.os", "%v", err)
		}
		size := info.Size()
		inParts := func() (FileParts, error) { return partsOf(rel) }
		if folder {
			size, inParts = 0, nil
		}
		f, err := installFileAt(id, density, rel, size, func() ([]byte, error) {
			if folder {
				return nil, nil
			}
			return fs.ReadFile(fsys, rel)
		}, inParts)
		if err != nil {
			return err
		}
		for _, other := range byLang[f.Lang] {
			if FoldAddress(other.Address) == FoldAddress(f.Address) {
				return DuplicateInstallFile(id, rel, other.File)
			}
		}
		if folder {
			if f.Density > 1 {
				f.FrameParts, err = readSheetFolder(fsys, id, rel, partsOf)
			} else {
				f.Frames, err = readSheetFolder(fsys, id, rel, func(rel string) ([]byte, error) { return fs.ReadFile(fsys, rel) })
			}
			if err != nil {
				return err
			}
		}
		byLang[f.Lang] = append(byLang[f.Lang], f)
		if folder {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var out []InstallFile
	own := map[string]bool{}
	if lang != CommonFiles {
		for _, f := range byLang[lang] {
			own[FoldAddress(f.Address)] = true
			out = append(out, f)
		}
	}
	for _, f := range byLang[CommonFiles] {
		if !own[FoldAddress(f.Address)] {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return FoldAddress(out[i].Address) < FoldAddress(out[j].Address) })
	return out, nil
}

func DuplicateInstallFile(id, rel, other string) error {
	return refuseSource(Source{Mod: id, File: rel}, "file.addresstwice", "names the install path of %s; one language folder holds one file per install path", other)
}

func sheetFolder(rel string) bool {
	switch namefold.Host(path.Ext(rel)) {
	case ".256", ".16a", ".16":
		return true
	}
	return false
}

// FrameFolder groups the held drawings under their sheet on the Files page.
func FrameFolder(rel string) string {
	if dir := path.Dir(rel); sheetFolder(dir) && strings.HasPrefix(namefold.ModTree(rel), FilesDir+"/") {
		return dir
	}
	return ""
}

func checkFrameFolder(id, rel string) error {
	if namefold.Host(path.Ext(rel)) == ".16" {
		return refuseSource(Source{Mod: id, File: rel}, "file.fontfolder", "a .16 font uses glyph values and separate widths. Keep the native .16 file")
	}
	return nil
}

// readSheetFolder is the frames of the folder dir by number, each as read
// gives it.
func readSheetFolder[T any](fsys fs.FS, id, dir string, read func(rel string) (T, error)) (map[int]T, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, refuseSource(Source{Mod: id, File: dir}, "file.os", "%v", err)
	}
	frames := make(map[int]T, len(entries))
	for _, d := range entries {
		name := d.Name()
		rel := dir + "/" + name
		if strings.HasPrefix(name, ".") || Kept(rel, d.IsDir()) {
			continue
		}
		src := Source{Mod: id, File: rel}
		if d.IsDir() {
			return nil, refuseSource(src, "file.subfolder", "a frame folder cannot contain another folder")
		}
		if d.Type()&fs.ModeSymlink != 0 || !hostfile.IsFileEntry(d) {
			return nil, refuseSource(src, "file.notregular", "is not a regular file or folder")
		}
		info, err := d.Info()
		if err != nil {
			return nil, refuseSource(src, "file.os", "%v", err)
		}
		index, err := frameIndex(src, info.Size())
		if err != nil {
			return nil, err
		}
		frames[index], err = read(rel)
		if err != nil {
			return nil, refuseSource(src, "file.os", "%v", err)
		}
	}
	return frames, nil
}

func frameIndex(src Source, size int64) (int, error) {
	name := path.Base(src.File)
	index, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "frame_"), ".png"))
	if err != nil || index < 0 || name != sprpack.FrameName(index) {
		return 0, refuseSource(src, "file.framename", "name each PNG frame_000.png, frame_001.png and so on")
	}
	if size > MaxInstallFileBytes {
		return 0, refuseSource(src, "file.framelarge", "frame holds %d bytes, limit %d", size, MaxInstallFileBytes)
	}
	return index, nil
}

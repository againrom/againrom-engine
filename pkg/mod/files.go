package mod

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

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
	return readInstallFiles(id, density, t.FS(), InstallLanguages(), lang)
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
// file; the folder walk and the editor's drafts both ask it.
func installFileAt(id string, density int, rel string, size int64, read func() ([]byte, error)) (InstallFile, error) {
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
	b, err := read()
	if err != nil {
		return bad("file.os", "%v", err)
	}
	if kind == FileText && !utf8.Valid(b) {
		return bad("file.notutf8", "is not UTF-8 text")
	}
	return InstallFile{Mod: id, File: rel, Lang: namefold.Host(parts[0]), Address: address, Kind: kind, Bytes: b, Density: max(density, 1), Read: read}, nil
}

// DraftInstallFile is the editor's draft b of the file at rel in files/ of
// mod id, whose manifest states density, held to the rules of one file and of
// the language folders.
func DraftInstallFile(id string, density int, rel string, b []byte) (InstallFile, error) {
	f, err := installFileAt(id, density, rel, int64(len(b)), func() ([]byte, error) { return b, nil })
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
	out := slices.DeleteFunc(slices.Clone(files), func(f InstallFile) bool { _, drafted := view.Draft(f.File); return drafted })
	for i := range out {
		out[i].Density = max(density, 1)
	}
	for _, rel := range view.Drafted() {
		if !strings.HasPrefix(namefold.ModTree(rel), FilesDir+"/") || keptPath(rel, false) {
			continue
		}
		b, _ := view.Draft(rel)
		if b == nil {
			continue
		}
		f, err := DraftInstallFile(id, density, FilesDir+rel[len(FilesDir):], b)
		if err != nil {
			return nil, err
		}
		if f.Lang != CommonFiles && f.Lang != lang {
			continue
		}
		at := slices.IndexFunc(out, func(o InstallFile) bool { return FoldAddress(o.Address) == FoldAddress(f.Address) })
		switch {
		case at < 0:
			out = append(out, f)
		case out[at].Lang == f.Lang:
			return nil, refuseSource(Source{Mod: f.Mod, File: f.File}, "file.addresstwice", "names the install path of %s; one language folder holds one file per install path", out[at].File)
		case f.Lang != CommonFiles:
			out[at] = f
		}
	}
	sort.Slice(out, func(i, j int) bool { return FoldAddress(out[i].Address) < FoldAddress(out[j].Address) })
	return out, nil
}

// readInstallFiles is ReadInstallFiles over the mod folder fsys, whose files/
// folder exists.
func readInstallFiles(id string, density int, fsys fs.FS, langs []string, lang string) ([]InstallFile, error) {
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
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return bad("file.os", "%v", err)
		}
		f, err := installFileAt(id, density, rel, info.Size(), func() ([]byte, error) { return fs.ReadFile(fsys, rel) })
		if err != nil {
			return err
		}
		for _, other := range byLang[f.Lang] {
			if FoldAddress(other.Address) == FoldAddress(f.Address) {
				return bad("file.addresstwice", "names the install path of %s; one language folder holds one file per install path", other.File)
			}
		}
		byLang[f.Lang] = append(byLang[f.Lang], f)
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

package mod

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"againrom/pkg/namefold"
)

// foldedDrafts is a DraftView over drafts whose names fold apart.
type foldedDrafts map[string][]byte

func (d foldedDrafts) Draft(rel string) ([]byte, bool) {
	for name, b := range d {
		if namefold.ModTree(name) == namefold.ModTree(rel) {
			return b, true
		}
	}
	return nil, false
}

func (d foldedDrafts) Drafted() []string { return slices.Sorted(maps.Keys(d)) }

// writeFiles lays files, by slash path under the mod folder, into a new mod
// folder and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func addresses(files []InstallFile) string {
	var out []string
	for _, f := range files {
		out = append(out, f.Lang+":"+f.Address)
	}
	return strings.Join(out, " ")
}

// On each install the language folder's file wins over the common folder's
// for one install path; the common folder's other files apply on every
// install, and another language's files on none.
func TestInstallFilesTakeTheInstallLanguageOverCommon(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"files/common/main/text/sites.txt":           "Home\r\n",
		"files/common/graphics/interface/a.bmp":      "BM",
		"files/en/main/text/sites.txt":               "East\r\n",
		"files/en/graphics/interface/a.PNG":          "PNG",
		"files/ru/main/text/sites.txt":               "Восток\r\n",
		"files/ru/sfx/ui/click.wav":                  "RIFF",
		"files/.hidden/x.256":                        "skipped",
		"files/common/graphics/interface/.notes.txt": "skipped",
	})
	for lang, want := range map[string]string{
		"en":        "en:graphics/interface/a.bmp en:main/text/sites.txt",
		"ru":        "common:graphics/interface/a.bmp ru:main/text/sites.txt ru:sfx/ui/click.wav",
		CommonFiles: "common:graphics/interface/a.bmp common:main/text/sites.txt",
	} {
		files, err := ReadInstallFiles("m", 1, dir, lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if got := addresses(files); got != want {
			t.Errorf("%s: %s, want %s", lang, got, want)
		}
		if lang == "en" && (len(files) == 0 || files[0].File != "files/en/graphics/interface/a.PNG" || files[0].Kind != FilePicture || files[0].Kind.ChangesState()) {
			t.Errorf("English picture: %+v", files)
		}
	}
	if _, ok := InstallFileKind("graphics/interface/a.PNG"); ok {
		t.Fatal("an archive PNG was listed as replaceable")
	}
	files, _ := ReadInstallFiles("m", 1, dir, "ru")
	for _, f := range files {
		if f.Address == "main/text/sites.txt" && (string(f.Bytes) != "Восток\r\n" || f.Kind != FileText || f.File != "files/ru/main/text/sites.txt" || f.Mod != "m") {
			t.Errorf("the Russian file reads %+v", f)
		}
	}
	none, err := ReadInstallFiles("m", 1, t.TempDir(), "en")
	if err != nil || len(none) != 0 {
		t.Fatalf("a mod with no files folder: %v %v", none, err)
	}
}

// The editor's drafts of files/ go over the files read from the folder: a
// draft adds or replaces its path, a nil draft takes its file out, the
// language folder still wins, and a draft is held to the folder's rules.
func TestInstallFileDraftsGoOverTheFolder(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"files/common/graphics/interface/a.bmp": "BM",
		"files/common/graphics/interface/b.bmp": "BM",
		"files/ru/main/text/sites.txt":          "Восток\r\n",
	})
	files, err := ReadInstallFiles("m", 1, dir, "ru")
	if err != nil {
		t.Fatal(err)
	}
	got, err := OverlayInstallFiles("m", 1, "ru", files, foldedDrafts{
		"files/common/graphics/interface/a.bmp": []byte("BMnew"),
		"files/common/graphics/interface/b.bmp": nil,
		"files/common/graphics/terrain/c.png":   []byte("PNG"),
		"files/common/main/text/sites.txt":      []byte("Home\r\n"),
		"files/en/main/text/sites.txt":          []byte("East\r\n"),
		"data/terrain.toml":                     []byte("not a file of files/"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "common:graphics/interface/a.bmp common:graphics/terrain/c.bmp ru:main/text/sites.txt"; addresses(got) != want || string(got[0].Bytes) != "BMnew" {
		t.Fatalf("%s, want %s", addresses(got), want)
	}
	const folder = "files/common/graphics/icon.256"
	const frame = folder + "/frame_000.png"
	held, err := ReadInstallFiles("m", 1, writeFiles(t, map[string]string{frame: "before"}), "ru")
	if err != nil {
		t.Fatal(err)
	}
	edit, err := OverlayInstallFiles("m", 1, "ru", held, foldedDrafts{frame: []byte("after")})
	if err != nil || len(edit) != 1 || edit[0].File != folder || string(edit[0].Frames[0]) != "after" || string(held[0].Frames[0]) != "before" {
		t.Fatalf("frame draft: %+v %v", edit, err)
	}
	if _, err := OverlayInstallFiles("m", 1, "ru", held, foldedDrafts{folder: []byte("native")}); err == nil || !strings.Contains(err.Error(), "one file per install path") {
		t.Fatalf("sheet draft: %v", err)
	}
	sharp, err := ReadInstallFiles("m", 2, writeFiles(t, map[string]string{frame: "before"}), "ru")
	if err != nil || len(sharp) != 1 || sharp[0].Frames != nil {
		t.Fatalf("a dense mod's folder: %+v %v", sharp, err)
	}
	for _, density := range []int{2, 1} {
		edit, err := OverlayInstallFiles("m", density, "ru", sharp, foldedDrafts{folder + "/frame_001.png": []byte("after")})
		if err != nil || len(edit) != 1 || !slices.Equal(edit[0].FrameNumbers(), []int{0, 1}) || len(sharp[0].FrameParts) != 1 {
			t.Fatalf("a frame draft at density %d: %+v %v", density, edit, err)
		}
		for i, want := range []string{"before", "after"} {
			b := edit[0].Frames[i]
			if density > 1 {
				if b, err = ReadParts(edit[0].FrameParts[i]); err != nil {
					t.Fatal(err)
				}
			}
			if string(b) != want {
				t.Errorf("density %d: frame %d holds %q, want %q", density, i, b, want)
			}
		}
	}
	const local = "files/ru/graphics/icon.256"
	masked, err := ReadInstallFiles("m", 1, writeFiles(t, map[string]string{frame: "common", local: "native"}), "ru")
	if err != nil {
		t.Fatal(err)
	}
	restored, err := OverlayInstallFiles("m", 1, "ru", masked, foldedDrafts{local: nil, frame: []byte("common")})
	if err != nil || len(restored) != 1 || restored[0].File != folder || string(restored[0].Frames[0]) != "common" {
		t.Fatalf("common folder after removal: %+v %v", restored, err)
	}
	for rel, want := range map[string]string{
		"files/common/graphics/terrain/c.jpg":   "no install file of this kind",
		"files/common/graphics/interface/a.png": "one language folder holds one file per install path",
		"files/common/c.bmp":                    "names no archive",
		"files/xx/graphics/c.bmp":               "not a language folder",
	} {
		if _, err := OverlayInstallFiles("m", 1, "ru", files, foldedDrafts{rel: []byte("BM")}); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), rel) {
			t.Errorf("%s: %v, want %q", rel, err, want)
		}
	}
}

// Every file of every language folder is held to the folder's rules, and
// a refusal names the mod and the file.
func TestInstallFilesRefuseWhatTheGameCannotUse(t *testing.T) {
	for _, c := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"files/readme.txt": "x"}, `mod "m": files/readme.txt: stands outside a language folder`},
		{map[string]string{"files/de/main/text/a.txt": "x"}, `mod "m": files/de: "de" is not a language folder: the folders are common, en, ru`},
		{map[string]string{"files/en/a.txt": "x"}, `mod "m": files/en/a.txt: names no archive`},
		{map[string]string{"files/en/main/a.png": "PNG", "files/en/main/a.bmp": "BM"}, "one language folder holds one file per install path"},
		{map[string]string{"files/ru/graphics/units/a.gif": "x"}, `mod "m": files/ru/graphics/units/a.gif: the game takes no install file of this kind`},
		{map[string]string{"files/ru/main/text/a.txt": "\xff\xfe"}, `mod "m": files/ru/main/text/a.txt: is not UTF-8 text`},
	} {
		_, err := ReadInstallFiles("m", 1, writeFiles(t, c.files), "en")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.files, err, c.want)
		}
	}
	native := writeFiles(t, map[string]string{"files/ru/graphics/units/a.256": "x"})
	files, err := ReadInstallFiles("m", 1, native, "ru")
	if err != nil || len(files) != 1 || files[0].Kind != FilePicture || FilesChangeState(files) {
		t.Fatalf("native sheet: %+v, %v", files, err)
	}
	dir := writeFiles(t, map[string]string{"files": "not a folder"})
	if _, err := ReadInstallFiles("m", 1, dir, "en"); err == nil || !strings.Contains(err.Error(), `mod "m": files: is not a folder`) {
		t.Errorf("a files file: %v", err)
	}
	big := writeFiles(t, map[string]string{"files/en/main/text/a.txt": ""})
	if err := os.Truncate(filepath.Join(big, "files", "en", "main", "text", "a.txt"), MaxInstallFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadInstallFiles("m", 1, big, "en"); err == nil || !strings.Contains(err.Error(), "is larger than") {
		t.Errorf("a large file: %v", err)
	}
	for _, ext := range []string{".256", ".16a"} {
		dir := "files/common/graphics/a" + ext
		fsys := fstest.MapFS{dir + "/frame_000.png": {Data: []byte("PNG")}, "files/common/graphics/A" + ext: {Data: []byte("native")}}
		_, err = readInstallFiles("paint", 1, fsys, nil, InstallLanguages(), "en")
		if err == nil || !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "one file per install path") {
			t.Fatalf("native beside folder: %v", err)
		}
	}
}

// The mark set is the set without its state-free mods, in load order; the
// flag is not part of the canonical form, so a set's digest does not depend
// on it.
func TestMarkedSetLeavesOutStateFreeMods(t *testing.T) {
	s := Set{Base: "rom1-en", Mods: []SetEntry{{ID: "a", Version: "1"}, {ID: "pic", Version: "1", StateFree: true}, {ID: "b", Version: "2"}}}
	m := s.Marked()
	if m.Base != "rom1-en" || len(m.Mods) != 2 || m.Mods[0].ID != "a" || m.Mods[1].ID != "b" {
		t.Fatalf("marked %+v", m)
	}
	plain := Set{Base: s.Base, Mods: []SetEntry{{ID: "a", Version: "1"}, {ID: "pic", Version: "1"}, {ID: "b", Version: "2"}}}
	if s.Digest() != plain.Digest() {
		t.Fatal("the state-free flag changes the digest")
	}
	if !(Set{Base: "rom1-en", Mods: []SetEntry{{ID: "pic", StateFree: true}}}).Marked().Empty() {
		t.Fatal("a set of state-free mods marks a mod")
	}
}

// A language folder is named in any case, as the install path is; a file in
// files/EN applies on an English install.
func TestInstallFilesTakeALanguageFolderInAnyCase(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"files/Common/graphics/interface/a.bmp": "BM",
		"files/EN/main/text/sites.txt":          "East\r\n",
		"files/Ru/main/text/sites.txt":          "x\r\n",
	})
	files, err := ReadInstallFiles("m", 1, dir, "en")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := addresses(files), "common:graphics/interface/a.bmp en:main/text/sites.txt"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// A text and the map registry change game state; a picture and a sound do not.
func TestOnlyATextAndTheRegistryChangeState(t *testing.T) {
	art := []InstallFile{{Kind: FilePicture}, {Kind: FileSound}}
	if FilesChangeState(art) || FilesChangeState(nil) {
		t.Fatal("a picture or a sound changes state")
	}
	stated := map[FileKind]bool{FilePicture: false, FileSound: false, FileText: true, FileRegistry: true}
	for _, k := range dataKinds {
		if k.install == "" {
			continue
		}
		changes, ok := stated[k.install]
		if !ok {
			t.Errorf("%s: the kind %q has no stated answer whether it changes play", k.Name, k.install)
		} else if got := FilesChangeState(append(slices.Clone(art), InstallFile{Kind: k.install})); got != changes {
			t.Errorf("%s: a %s changes state = %v, want %v", k.Name, k.install, got, changes)
		}
	}
}

func TestInstallFilesAdmitTheInstallsRegistries(t *testing.T) {
	dir := writeFiles(t, map[string]string{"files/common/world/data/Map.REG": "\xff\x00\xfe"})
	files, err := ReadInstallFiles("m", 1, dir, "en")
	if err != nil || len(files) != 1 || files[0].Kind != FileRegistry || files[0].Address != "world/data/Map.REG" {
		t.Fatalf("the registry: %+v %v", files, err)
	}
	for _, rel := range []string{"files/common/scenario/npc.reg", "files/common/scenario/scenario.reg", "files/common/scenario/globalmap.reg"} {
		files, err = ReadInstallFiles("m", 1, writeFiles(t, map[string]string{rel: "x"}), "en")
		if err != nil || len(files) != 1 || files[0].Kind != FileRegistry || files[0].Address != strings.TrimPrefix(rel, "files/common/") {
			t.Fatalf("%s: %+v %v", rel, files, err)
		}
	}
	_, err = ReadInstallFiles("m", 1, writeFiles(t, map[string]string{"files/common/scenario/units.reg": "x"}), "en")
	if err == nil || !strings.Contains(err.Error(), "the game takes no install file of this kind") {
		t.Fatalf("units.reg: %v", err)
	}
}

// Two spellings of one language folder in one mod are refused, naming both.
// The mod folder is a map file system, since a case-insensitive disk cannot
// hold both.
func TestInstallFilesRefuseTwoSpellingsOfALanguageFolder(t *testing.T) {
	fsys := fstest.MapFS{
		"files/EN/main/text/a.txt": {Data: []byte("x")},
		"files/en/main/text/b.txt": {Data: []byte("y")},
	}
	_, err := readInstallFiles("m", 1, fsys, nil, []string{CommonFiles, "en", "ru"}, "en")
	if err == nil || !strings.Contains(err.Error(), `is the language folder "en"`) || !strings.Contains(err.Error(), "files/EN") || !strings.Contains(err.Error(), "files/en") {
		t.Fatalf("two spellings: %v", err)
	}

}

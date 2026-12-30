package modrt

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/formats/res"
	"againrom/pkg/mod"
)

// packedFixture is a mod with a setting, a rule set from it, two data files,
// texts in both languages and install files.
var packedFixture = map[string]string{
	"mod.toml":                              "id = \"fix\"\ntitle = \"Fix\"\nversion = \"1.0\"\n",
	"settings.toml":                         "[cap]\nlabel = \"Cap\"\ntype = \"int\"\ndefault = 110\nmin = 100\nmax = 150\n",
	"main.star":                             "def init(game, settings):\n    game.rules.skill_cap = settings.cap\n    game.data.add(\"data/items.toml\")\n    game.data.add(\"data/towns.toml\")\n",
	"data/items.toml":                       itemRowSrc,
	"data/towns.toml":                       "[[town]]\nid = 1\nname = \"Home\"\n",
	"text/en/strings.toml":                  "\"item.a\" = \"A\"\n",
	"text/ru/strings.toml":                  "\"item.a\" = \"Б\"\n",
	"files/common/graphics/interface/a.bmp": "BM",
	"files/en/main/text/sites.txt":          "East\n",
	"files/ru/main/text/sites.txt":          "Восток\n",
}

// withoutDirs is r with every field that names where the mod lies cleared:
// the rest is what the mod gave. An install file's Read must give its bytes
// and is cleared too, since functions do not compare.
func withoutDirs(t *testing.T, r Result) Result {
	t.Helper()
	r.Ordered = nil
	r.Files.Files = slices.Clone(r.Files.Files)
	for i := range r.Files.Files {
		f := &r.Files.Files[i]
		if b, err := f.Read(); err != nil || !bytes.Equal(b, f.Bytes) {
			t.Errorf("%s reads again as %q %v, want %q", f.File, b, err, f.Bytes)
		}
		f.Read = nil
	}
	for i := range r.Items.Rows {
		r.Items.Rows[i].Dir = ""
	}
	for i := range r.Towns.Records {
		r.Towns.Records[i].Dir = ""
		if d := r.Towns.Records[i].Description; d != nil {
			d.Dir = ""
		}
	}
	for i := range r.Bodies.Bodies {
		r.Bodies.Bodies[i].Dir = ""
	}
	for i := range r.Bodies.Weapons {
		r.Bodies.Weapons[i].Dir = ""
	}
	for i := range r.Dolls.Dolls {
		r.Dolls.Dolls[i].Dir = ""
	}
	for i := range r.Globals.Globals {
		r.Globals.Globals[i].Dir = ""
	}
	for i := range r.Companions.Joins {
		r.Companions.Joins[i].Dir = ""
	}
	for i := range r.Terrain.Groups {
		r.Terrain.Groups[i].Dir = ""
	}
	return r
}

// A mod run from its packed RES gives what it gives from its folder on both
// languages: rules from a setting, the set and its digest, items, towns and
// install files. Without the setting flag the rule differs, so the
// comparison can fail.
func TestPackedModRunsAsItsFolder(t *testing.T) {
	folder := makeMods(t, map[string]map[string]string{"fix": packedFixture})
	m, b, err := mod.Pack(folder[0].Dir)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, mod.PackedName(m.ID)), b, 0o644); err != nil {
		t.Fatal(err)
	}
	packed, err := mod.Resolve(dir, []string{"fix"})
	if err != nil {
		t.Fatal(err)
	}
	given := []mod.SettingFlag{{Mod: "fix", Key: "cap", Value: "130"}}
	for _, base := range []string{"rom1-en", "rom1-ru"} {
		want, err := Load(folder, base, given, Options{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := Load(packed, base, given, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ordered[0].Dir != packed[0].Dir || want.Ordered[0].Dir != folder[0].Dir {
			t.Fatalf("%s: dirs %s %s", base, got.Ordered[0].Dir, want.Ordered[0].Dir)
		}
		if got.Rules.SkillCap() != 130 || len(got.Items.Rows) != 1 || len(got.Towns.Records) != 1 || len(got.Files.Files) != 2 {
			t.Fatalf("%s: the packed mod gave too little: %+v", base, got)
		}
		if !reflect.DeepEqual(withoutDirs(t, want), withoutDirs(t, got)) || want.Set.Digest() != got.Set.Digest() {
			t.Fatalf("%s: the packed mod runs otherwise than its folder:\nfolder %+v\npacked %+v", base, want, got)
		}
		plain, err := Load(packed, base, nil, Options{})
		if err != nil || plain.Rules.SkillCap() == got.Rules.SkillCap() || plain.Set.Digest() == got.Set.Digest() {
			t.Fatalf("%s: the setting changes nothing: %v", base, err)
		}
	}
}

// keptLineRes is the mod folder dir packed with its mod.toml stored as it is:
// the RES an older packing wrote.
func keptLineRes(t *testing.T, dir string) []byte {
	t.Helper()
	tree, err := mod.OpenTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	var entries []res.WriteEntry
	err = tree.WalkVisible(func(rel string, d fs.DirEntry) error {
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		entries = append(entries, res.WriteEntry{Path: rel, Data: b})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := res.Write(entries)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A packed mod's mod.toml carries neither the second-game key nor the path of
// the author's machine, while the folder's mod.toml keeps it, and the folder
// and the packed file give one ContentDigest. A save whose entry holds the
// digest that covered the line names no difference from the set Load answers
// for the folder and for a packed mod that still holds the line: their entries
// carry that digest in DigestWithPath. The newly packed mod holds no line, so
// its entry carries the shared digest alone.
func TestPackedModLeavesSecondGameOut(t *testing.T) {
	const (
		id      = "second-fix"
		install = "C:/Users/author/rom2"
		base    = "rom1-en"
	)
	files := maps.Clone(packedFixture)
	files[mod.ManifestName] = "id = \"" + id + "\"\ntitle = \"Second\"\nversion = \"1.0\"\n" + mod.SecondGameKey + " = \"" + install + "\"\n"
	entry := makeMods(t, map[string]map[string]string{id: files})
	dir := entry[0].Dir
	before, err := os.ReadFile(filepath.Join(dir, mod.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	m, b, err := mod.Pack(dir)
	if err != nil {
		t.Fatal(err)
	}
	modsDir := t.TempDir()
	packedFile := filepath.Join(modsDir, mod.PackedName(m.ID))
	if err := os.WriteFile(packedFile, b, 0o644); err != nil {
		t.Fatal(err)
	}
	packedTree, err := mod.OpenTree(packedFile)
	if err != nil {
		t.Fatal(err)
	}
	packedManifest, err := packedTree.ReadFile(mod.ManifestName)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(packedManifest), mod.SecondGameKey) || strings.Contains(string(packedManifest), install) {
		t.Fatalf("the packed mod.toml keeps the install path:\n%s", packedManifest)
	}
	after, err := os.ReadFile(filepath.Join(dir, mod.ManifestName))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the folder's mod.toml changed: %q %v", after, err)
	}
	want, err := mod.ContentDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if have, err := mod.ContentDigest(packedFile); err != nil || have != want {
		t.Fatalf("packed digest %q (%v), folder %q", have, err, want)
	}
	folderTree, err := mod.OpenTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	oldDigest, err := folderTree.Draft().Digest()
	if err != nil {
		t.Fatal(err)
	}
	if oldDigest == want {
		t.Fatal("the digest that covered second-game equals the shared digest")
	}
	oldDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(oldDir, mod.PackedName(id)), keptLineRes(t, dir), 0o644); err != nil {
		t.Fatal(err)
	}
	oldPacked, err := mod.Resolve(oldDir, []string{id})
	if err != nil {
		t.Fatal(err)
	}
	packed, err := mod.Resolve(modsDir, []string{id})
	if err != nil {
		t.Fatal(err)
	}
	sets := map[string]mod.Set{}
	for name, mods := range map[string][]mod.Entry{"folder": entry, "packed": packed, "old packed": oldPacked} {
		r, err := Load(mods, base, nil, Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// The mod changes state, so the set holds it in the comparison.
		if len(r.Set.Marked().Mods) != 1 || r.Set.Mods[0].Digest != want {
			t.Fatalf("%s: the set holds %+v", name, r.Set.Mods)
		}
		sets[name] = r.Set
	}
	// saved is active's set as an older save records it, with digest in place
	// of the entry's Digest.
	saved := func(active mod.Set, digest string) mod.Set {
		e := active.Mods[0]
		return mod.Set{Base: active.Base, Mods: []mod.SetEntry{{ID: e.ID, Version: e.Version, Digest: digest, Settings: e.Settings}}}
	}
	for _, name := range []string{"folder", "old packed"} {
		if d := mod.Compare(saved(sets[name], oldDigest), sets[name]); len(d) != 0 {
			t.Fatalf("%s: a save with the digest that covered second-game differs: %v", name, d)
		}
	}
	// The newly packed mod's manifest holds no line, so its entry carries the
	// shared digest alone and a save of it records that digest.
	if sets["packed"].Mods[0].DigestWithPath != "" {
		t.Fatalf("packed: the entry keeps a digest with the line: %q", sets["packed"].Mods[0].DigestWithPath)
	}
	if d := mod.Compare(saved(sets["packed"], want), sets["packed"]); len(d) != 0 {
		t.Fatalf("packed: a save with the shared digest differs: %v", d)
	}
	if d := mod.Compare(saved(sets["packed"], oldDigest), sets["packed"]); len(d) != 1 || d[0].Kind != mod.DifferenceFiles {
		t.Fatalf("packed: a save with the digest that covered second-game should differ in files alone: %v", d)
	}
}

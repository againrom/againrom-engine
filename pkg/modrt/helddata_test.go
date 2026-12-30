package modrt

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

func TestDocumentRegisterSources(t *testing.T) {
	const folder = "[[register]]\nid = 1\nname = \"folder\"\n"
	const target = "[[register]]\nid = 2\nname = \"folder\"\n"
	const local = "source = \"2\"\n"
	const foreign = "source = \"base-art:2\"\n"
	const game = "source = \"game\"\n"
	const entry = "[[entry]]\nregister = 1\nid = 1\ntext = \"folder\"\n"
	const direct = "requires = [\"base-art\"]\n"
	const look = "sheet = \"assets/documents/a.png\"\nok = \"assets/documents/a.png\"\nok_press = \"assets/documents/a.png\"\ntext_color = \"#E0c080\"\n"
	for _, tc := range []struct {
		name, rows, dependencies, other, refusal string
	}{
		{"own", folder + entry, "", target, ""},
		{"game", folder + game, "", target, ""},
		{"look", folder + look + entry, "", target, ""},
		{"look of a copy", folder + local + look + target, "", target, ""},
		{"look key", folder + "sheets = \"a.png\"\n", "", target, ":4: unknown key \"sheets\" (keys: id, name, icon, source, sheet"},
		{"look of an entry", folder + entry + "sheet = \"assets/documents/a.png\"\n", "", target, ":8: sheet is a key of [[register]]"},
		{"look file", folder + "left = \"assets/documents/none.png\"\n", "", target, ":4: picture \"assets/documents/none.png\""},
		{"look format", folder + "left = \"assets/documents/a.bmp\"\n", "", target, ":4: \"assets/documents/a.bmp\" is not a .png file"},
		{"hover alone", folder + "right_hover = \"assets/documents/a.png\"\n", "", target, ":4: right_hover needs right"},
		{"press alone", folder + "ok_press = \"assets/documents/a.png\"\n", "", target, ":4: ok_press needs ok"},
		{"colour", folder + "text_color = \"#12345g\"\n", "", target, ":4: text_color is \"#12345g\""},
		{"forward", folder + local + target, "", target, ""},
		{"direct", folder + foreign, direct, target, ""},
		{"indirect", folder + foreign, "requires = [\"bridge\"]\n", target, ""},
		{"empty", folder + "source = \"\"\n", "", target, ":4: source must be"},
		{"integer", folder + "source = 2\n", "", target, ":4: source must be"},
		{"bad id", folder + "source = \"other mod:2\"\n", "", target, ":4: invalid source"},
		{"qualified own", folder + "source = \"copies:2\"\n" + target, "", target, ":4: invalid source"},
		{"gift", folder + "source = \"2.1\"\n", "", target, ":4: invalid source"},
		{"range", folder + "source = \"65\"\n", "", target, ":4: invalid source"},
		{"missing", folder + local, "", target, ":4: source register"},
		{"self", folder + "source = \"1\"\n", "", target, ":4: register 1 names itself"},
		{"circle", folder + local + target + "source = \"1\"\n", "", target, ":4: source register \"2\" is itself a copy"},
		{"chain", folder + local + target + game, "", target, ":4: source register \"2\" is itself a copy"},
		{"foreign missing", folder + foreign, direct, folder, ":4: source register \"base-art:2\" is not declared"},
		{"foreign chain", folder + foreign, direct, target + game, ":4: source register \"base-art:2\" is itself a copy"},
		{"load order only", folder + foreign, "load-after = [\"base-art\"]\n", target, ":4: mod \"copies\" does not require"},
		{"entry", folder + game + entry, "", target, ":5: register 1 has a source"},
		{"disabled", folder + foreign, direct, "", `requires "base-art", which is not enabled`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := makeMods(t, map[string]map[string]string{
				"base-art": {mod.DocumentsFile: tc.other, mod.StringsFile("en"): "\"folder\" = \"Art\"\n"},
				"bridge":   {mod.ManifestName: "id = \"bridge\"\ntitle = \"Bridge\"\nversion = \"1.0\"\n" + direct},
				"copies": {mod.ManifestName: "id = \"copies\"\ntitle = \"Copies\"\nversion = \"1.0\"\n" + tc.dependencies,
					mod.DocumentsFile: tc.rows, mod.StringsFile("en"): "\"folder\" = \"Folder\"\n", "assets/documents/a.png": "bytes"},
			})
			if tc.other == "" {
				entries = slices.DeleteFunc(entries, func(e mod.Entry) bool { return e.Manifest.ID != "copies" })
			}
			got, err := Load(entries, "rom1-en", nil, Options{})
			if tc.refusal != "" {
				want := tc.refusal
				if strings.HasPrefix(want, ":") {
					want = mod.DocumentsFile + want
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("got %v, want %s", err, tc.refusal)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			d := mod.Data{Documents: mod.DocumentData{Registers: got.Documents.Of("copies")}}
			kind, _ := mod.WrittenKind(mod.DocumentsFile)
			for _, before := range []string{"", tc.rows} {
				written, err := kind.Write(mod.DocumentsFile, []byte(before), d)
				if err != nil || string(written) != tc.rows {
					t.Fatalf("wrote %q (%v), want %q", written, err, tc.rows)
				}
			}
		})
	}
}

func TestHeldDataLoadsWithoutScriptAndMarksState(t *testing.T) {
	entries := makeMods(t, map[string]map[string]string{"held": {
		mod.ItemsFile: "[[change]]\nitem = \"Iron Pike\"\nprice = 17\n",
	}})
	res, err := Load(entries, "rom1-en", nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items.Changes) != 1 || res.Set.Mods[0].StateFree {
		t.Fatalf("held item data was not loaded or marked: %+v", res)
	}
}

func TestHeldKindsDetermineStateWithoutScriptCalls(t *testing.T) {
	for _, k := range mod.DataKinds() {
		t.Run(k.Name, func(t *testing.T) {
			res, err := Load(makeMods(t, map[string]map[string]string{"held": {k.Files[0]: "# empty\n"}}), "rom1-en", nil, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if res.Set.Mods[0].StateFree == k.State {
				t.Fatalf("kind %s: state-free %t", k.Name, res.Set.Mods[0].StateFree)
			}
		})
	}
}

func TestHeldDataIsValidatedBeforeAnOptionalScript(t *testing.T) {
	res, err := Load(makeMods(t, map[string]map[string]string{"held": {
		mod.ItemsFile: "[[change]]\nitem = \"Iron Pike\"\nprice = 17\n",
		mod.EntryName: "def init(game, settings):\n    if False:\n        game.data.add(\"data/items.toml\")\n",
	}}), "rom1-en", nil, Options{})
	if err != nil || len(res.Items.Changes) != 1 {
		t.Fatalf("conditional script suppressed held data: %v", err)
	}
	_, err = Load(makeMods(t, map[string]map[string]string{"held": {mod.ItemsFile: "not TOML"}}), "rom1-en", nil, Options{})
	if err == nil || !strings.Contains(err.Error(), mod.ItemsFile) {
		t.Fatalf("held malformed data: %v", err)
	}
}

func TestExplicitAddConfirmsHeldFileOnce(t *testing.T) {
	for _, entry := range []string{mod.EntryName, "logic/custom.rule"} {
		for _, second := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", entry, second), func(t *testing.T) {
				script := "def init(game, settings):\n    game.data.add(\"./data/items.toml\")\n"
				if second {
					script += "    game.data.add(\"DATA/ITEMS.TOML\")\n"
				}
				files := map[string]string{mod.ManifestName: "id = \"held\"\ntitle = \"Held\"\nversion = \"1\"\nentry = " + fmt.Sprintf("%q", entry) + "\n", mod.ItemsFile: "[[change]]\nitem = \"Iron Pike\"\nprice = 17\n", entry: script}
				res, err := Load(makeMods(t, map[string]map[string]string{"held": files}), "rom1-en", nil, Options{})
				if second {
					if err == nil || !strings.Contains(err.Error(), "the file is already loaded") {
						t.Fatalf("second add: %v", err)
					}
					return
				}
				if err != nil || len(res.Items.Changes) != 1 {
					t.Fatalf("first add: changes=%d, %v", len(res.Items.Changes), err)
				}
			})
		}
	}
}

func TestFixtureDataWithoutScriptsAndOriginalDigests(t *testing.T) {
	ids := fixtureMods(t)
	if len(ids) != 29 {
		t.Fatalf("%d fixtures, want 29", len(ids))
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), id)
			if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "mods", id))); err != nil {
				t.Fatal(err)
			}
			for p, b := range fixtureCompletions[id] {
				full := filepath.Join(dir, filepath.FromSlash(p))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(b), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			tree, _ := mod.OpenTree(dir)
			var paths []string
			if err := tree.WalkDir(func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if p != "." && strings.HasPrefix(d.Name(), ".") {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if !d.IsDir() && p != mod.ReadmeName {
					paths = append(paths, p)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			slices.Sort(paths)
			h := sha256.New()
			for _, p := range paths {
				b, err := tree.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				switch path.Ext(p) {
				case ".toml", ".star", ".txt", ".md":
					b = []byte(strings.ReplaceAll(string(b), "\r\n", "\n"))
				}
				fmt.Fprintf(h, "%s\x00%d\x00", p, len(b))
				h.Write(b)
			}
			want := hex.EncodeToString(h.Sum(nil))
			got, err := tree.Digest()
			if err != nil || got != want {
				t.Fatalf("fixture digest moved from %s to %s: %v", want, got, err)
			}
			t.Logf("digest %s %s unchanged", id, got)
			entry := mod.Load(dir)
			if entry.Err != nil {
				t.Fatal(entry.Err)
			}
			if _, err := os.Stat(filepath.Join(dir, mod.EntryName)); err != nil {
				game := func(g string) func(string) bool { return func(s string) bool { return strings.HasPrefix(s, g) } }
				bases := []string{"rom1-en", "rom1-ru"}
				if a := entry.Manifest.AppliesTo; !slices.ContainsFunc(a, game("rom1")) && slices.ContainsFunc(a, game("rom2")) {
					bases = []string{"rom2-en", "rom2-ru"}
				}
				for _, base := range bases {
					if _, err := Load([]mod.Entry{entry}, base, nil, Options{}); err != nil {
						t.Fatalf("%s: a mod without a script: %v", base, err)
					}
				}
				return
			}
			manifestPath := filepath.Join(dir, mod.ManifestName)
			manifest, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			var dataOnly []string
			for _, line := range strings.Split(string(manifest), "\n") {
				if key, _, ok := strings.Cut(line, "="); ok && strings.TrimSpace(key) == "entry" {
					continue
				}
				dataOnly = append(dataOnly, line)
			}
			for _, base := range []string{"rom1-en", "rom1-ru"} {
				with, err := Load([]mod.Entry{entry}, base, nil, Options{})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(dir, mod.EntryName), filepath.Join(dir, ".disabled-entry")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(manifestPath, []byte(strings.Join(dataOnly, "\n")), 0o644); err != nil {
					t.Fatal(err)
				}
				without, err := Load([]mod.Entry{mod.Load(dir)}, base, nil, Options{})
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(with.Data, without.Data) {
					t.Errorf("%s: Data moved without script", base)
				}
				if err := os.Rename(filepath.Join(dir, ".disabled-entry"), filepath.Join(dir, mod.EntryName)); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(manifestPath, manifest, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

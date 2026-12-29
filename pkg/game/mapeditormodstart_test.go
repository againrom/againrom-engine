package game

import (
	"bytes"
	"errors"
	"image"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"againrom/pkg/hostfile"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/pathdialog"
	"againrom/pkg/ui"
)

// Creating a new mod from W's start screen with no map open creates
// <mods folder>/<id> with mod.toml and .editor-files.json and opens it
// writable; Close mod returns W to the start screen.
func TestStartScreenNewModCreatesInModsFolderWithNoMapOpen(t *testing.T) {
	x, e := noMapEditor(t)
	mods := filepath.Join(t.TempDir(), "mods")
	x.testPlay.ModsFolder = mods
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	host := x.modHost().(*mapInspectionEdits)
	if host.ModStatus().Open {
		t.Fatal("start screen reports a mod open")
	}
	fields := host.WorkspaceFields("package")
	if !slices.ContainsFunc(fields, func(f ui.InspectionField) bool { return f.Key == "newmod" && f.Action }) {
		t.Fatalf("start screen lacks Create mod action: %+v", fields)
	}
	if _, err := host.SetWorkspaceField("package", "id", "fresh-mod"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("package", "title", "Fresh Mod"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("package", "newmod", ""); err != nil {
		t.Fatalf("Create mod with no map open: %v", err)
	}
	dir := filepath.Join(mods, "fresh-mod")
	if e.Document() != nil || x.mod == nil || !sameSaveName(x.mod.dir, dir) || !x.mod.owned || x.mod.packed {
		t.Fatalf("after Create mod: doc=%v mod=%+v", e.Document() != nil, x.mod)
	}
	if !host.ModStatus().Open {
		t.Fatal("ModStatus().Open is false after Create mod")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, mod.ManifestName))
	if err != nil || !strings.Contains(string(manifest), `id = "fresh-mod"`) || !strings.Contains(string(manifest), `title = "Fresh Mod"`) {
		t.Fatalf("mod.toml: %q %v", manifest, err)
	}
	if _, err := os.Stat(filepath.Join(dir, editorPackageRecord)); err != nil {
		t.Fatalf("Create mod wrote no %s: %v", editorPackageRecord, err)
	}
	// Close mod returns W to the start screen listing the newly created mod.
	if _, err := host.SetWorkspaceField("package", "closemod", ""); err != nil {
		t.Fatal(err)
	}
	if x.mod != nil || host.ModStatus().Open {
		t.Fatalf("Close mod left mod open: %+v", x.mod)
	}
	listed := host.WorkspaceFields("package")
	if !slices.ContainsFunc(listed, func(f ui.InspectionField) bool {
		return f.Key == "folder" && f.Action && sameSaveName(f.TextValue, dir)
	}) {
		t.Fatalf("start screen does not list created mod %s: %+v", dir, listed)
	}
	if !slices.ContainsFunc(listed, func(f ui.InspectionField) bool {
		return f.Key == "start.path" && f.Path == mods
	}) {
		t.Fatalf("start screen mods group does not name %s: %+v", mods, listed)
	}
}

// The start screen lists folder mods, packed .res mods, and load refusal lines
// beside any broken mod in the mods folder.
func TestStartScreenListsModsAndLoadRefusalLines(t *testing.T) {
	x, _ := noMapEditor(t)
	mods := filepath.Join(t.TempDir(), "mods")
	x.testPlay.ModsFolder = mods
	// One valid folder mod.
	valid := writeNamedEditorMod(t, mods, "valid-mod", "")
	// One packed .res mod.
	_, raw, err := mod.Pack(snowFieldMod(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	packed := filepath.Join(mods, mod.PackedName("snow-field"))
	if err := os.WriteFile(packed, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	// One broken folder mod whose manifest is invalid.
	broken := filepath.Join(mods, "broken-mod")
	writeModText(t, broken, mod.ManifestName, "id = \"wrong-id\"\n")

	host := x.modHost().(*mapInspectionEdits)
	fields := host.WorkspaceFields("package")
	rows := map[string]ui.InspectionField{}
	for _, f := range fields {
		if strings.HasPrefix(f.Key, "start.mod.") {
			rows[f.Key] = f
		}
	}
	var hasValid, hasPacked, hasBrokenIssue bool
	for _, f := range fields {
		if f.Key != "folder" || !f.Action {
			continue
		}
		row := rows[f.Of]
		if sameSaveName(f.TextValue, valid) {
			hasValid = true
		}
		if sameSaveName(f.TextValue, packed) && strings.Contains(row.TextValue, x.word("editor.mod.packedtarget")) {
			hasPacked = true
		}
		if sameSaveName(f.TextValue, broken) && len(row.Lines) >= 2 {
			hasBrokenIssue = true
		}
	}
	if !hasValid || !hasPacked || !hasBrokenIssue {
		t.Fatalf("start screen list: valid=%v packed=%v brokenIssue=%v fields=%+v", hasValid, hasPacked, hasBrokenIssue, fields)
	}
}

// Opening a packed mod-<id>.res asks to unpack into <its folder>/<id>;
// confirming writes the files, opens the folder writable, leaves the .res
// intact, and asks before replacing an existing target folder.
func TestPackedModUnpacksAndAsksBeforeReplacingExistingFolder(t *testing.T) {
	x, s := contextEditor(t)
	_, raw, err := mod.Pack(snowFieldMod(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	packed := filepath.Join(parent, mod.PackedName("snow-field"))
	if err := os.WriteFile(packed, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "snow-field")

	d, err := s.SetWorkspaceField("package", "folder-open", packed)
	var ask *ui.WorkspaceConfirmation
	if d == nil || !errors.As(err, &ask) || ask.Action != "unpack" {
		t.Fatalf("open packed: doc=%v err=%v", d != nil, err)
	}
	n := d.Edits.(*mapInspectionEdits)
	if !x.mod.packed {
		t.Fatal("packed mod not marked packed")
	}
	// Confirm unpack: writes target folder, opens it writable, keeps .res intact.
	d2, err := n.SetWorkspaceField("package", "unpack", "confirmed")
	if err != nil || d2 == nil {
		t.Fatalf("unpack: doc=%v err=%v", d2 != nil, err)
	}
	if x.mod == nil || x.mod.packed || !x.mod.owned || !sameSaveName(x.mod.dir, target) {
		t.Fatalf("after unpack: mod=%+v", x.mod)
	}
	if _, err := os.Stat(filepath.Join(target, editorPackageRecord)); err != nil {
		t.Fatalf("unpacked folder lacks %s: %v", editorPackageRecord, err)
	}
	if b, err := os.ReadFile(packed); err != nil || !bytes.Equal(b, raw) {
		t.Fatal("unpack changed or removed the .res file")
	}
	// Verify the unpacked folder is writable and saves edits in place.
	n2 := d2.Edits.(*mapInspectionEdits)
	if _, err := n2.SetWorkspaceField("package", "title", "Snow Field Unpacked"); err != nil {
		t.Fatalf("edit unpacked mod: %v", err)
	}
	if _, err := n2.SetWorkspaceField("package", "save", ""); err != nil {
		t.Fatalf("save unpacked mod: %v", err)
	}

	// Reopening the .res when target already exists asks before replacing it.
	sentinel := filepath.Join(target, "keep-until-confirmed.txt")
	writeTestPlayInput(t, sentinel, []byte("keep"))
	d3, err := n2.SetWorkspaceField("package", "folder-open", packed)
	if d3 == nil || !errors.As(err, &ask) || ask.Action != "unpack" {
		t.Fatalf("reopen packed: doc=%v err=%v", d3 != nil, err)
	}
	n3 := d3.Edits.(*mapInspectionEdits)
	_, err = n3.SetWorkspaceField("package", "unpack", "confirmed")
	if !errors.As(err, &ask) || ask.Action != "unpack-replace" {
		t.Fatalf("unpack over existing folder did not ask replace: %v", err)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal("unpack replaced existing folder before confirmation")
	}
	file := filepath.Join(target, ".drafts", "notes.txt")
	confirmChange := func(want string) {
		t.Helper()
		doc, err := n3.SetWorkspaceField("package", "unpack-replace", "confirmed")
		if doc != nil || !errors.As(err, &ask) || ask.Action != "unpack-replace" || !strings.Contains(ask.Message, filepath.Base(file)) || !x.mod.packed {
			t.Fatalf("changed file %q: doc=%v err=%v", want, doc != nil, err)
		}
		if b, err := os.ReadFile(sentinel); err != nil || string(b) != "keep" {
			t.Fatalf("other file: %q, %v", b, err)
		}
		b, err := os.ReadFile(file)
		if want == "" && !os.IsNotExist(err) || want != "" && (err != nil || string(b) != want) {
			t.Fatalf("disk file: %q, %v, want %q", b, err, want)
		}
	}
	writeTestPlayInput(t, file, []byte("east"))
	confirmChange("east")
	writeTestPlayInput(t, file, []byte("west"))
	confirmChange("west")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	confirmChange("")
	held, err := hostfile.Hold(sentinel)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := n3.SetWorkspaceField("package", "unpack-replace", "confirmed")
	if closeErr := held.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if doc != nil || !errors.Is(err, hostfile.ErrHeld) || !strings.Contains(err.Error(), filepath.Base(sentinel)) || !x.mod.packed {
		t.Fatalf("held file: doc=%v err=%v", doc != nil, err)
	}
	if b, err := os.ReadFile(sentinel); err != nil || string(b) != "keep" {
		t.Fatalf("held file on disk: %q, %v", b, err)
	}
	_, err = n3.SetWorkspaceField("package", "unpack-replace", "confirmed")
	if !errors.As(err, &ask) || ask.Action != "unpack-replace" {
		t.Fatalf("confirmation without a pending question: %v", err)
	}
	d4, err := n3.SetWorkspaceField("package", "unpack-replace", "confirmed")
	if err != nil || d4 == nil {
		t.Fatalf("unpack-replace: doc=%v err=%v", d4 != nil, err)
	}
	if x.mod == nil || x.mod.packed || !sameSaveName(x.mod.dir, target) {
		t.Fatalf("after unpack-replace: mod=%+v", x.mod)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("unpack-replace did not replace old folder contents: %v", err)
	}
	for _, root := range []bool{false, true} {
		name := "link inside folder"
		if root {
			name = "folder is a link"
		}
		t.Run(name, func(t *testing.T) {
			_, start := contextEditor(t)
			parent := t.TempDir()
			packed := filepath.Join(parent, mod.PackedName("snow-field"))
			writeTestPlayInput(t, packed, raw)
			target := filepath.Join(parent, "snow-field")
			link := target
			first, second := t.TempDir(), t.TempDir()
			point := func(dir string) {
				t.Helper()
				if err := os.Symlink(dir, link); err != nil {
					t.Skipf("cannot create a directory link: %v", err)
				}
			}
			if root {
				point(first)
			} else {
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatal(err)
				}
				link = filepath.Join(target, "outside")
			}
			d, err := start.SetWorkspaceField("package", "folder-open", packed)
			var ask *ui.WorkspaceConfirmation
			if d == nil || !errors.As(err, &ask) || ask.Action != "unpack" {
				t.Fatalf("open packed: %v", err)
			}
			edit := d.Edits.(*mapInspectionEdits)
			question := func(action string) {
				t.Helper()
				doc, err := edit.SetWorkspaceField("package", action, "confirmed")
				if doc != nil || !errors.As(err, &ask) || ask.Action != "unpack-replace" {
					t.Fatalf("%s: expected a replacement question, got %v", action, err)
				}
				if action == "unpack-replace" && !strings.Contains(ask.Message, filepath.Base(link)) {
					t.Fatalf("question omits the changed link: %s", ask.Message)
				}
			}
			question("unpack")
			if !root {
				point(first)
				question("unpack-replace")
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				question("unpack-replace")
				point(first)
				question("unpack-replace")
			}
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			point(second)
			question("unpack-replace")
			if _, err := os.Readlink(link); err != nil {
				t.Fatalf("changed link was not kept: %v", err)
			}
			keep := filepath.Join(second, "keep.txt")
			writeTestPlayInput(t, keep, []byte("outside"))
			if doc, err := edit.SetWorkspaceField("package", "unpack-replace", "confirmed"); err != nil || doc == nil {
				t.Fatalf("unchanged link: %v", err)
			}
			if st, err := os.Lstat(target); err != nil || !st.IsDir() {
				t.Fatalf("missing unpacked directory: %v", err)
			}
			if !root {
				if _, err := os.Lstat(link); !os.IsNotExist(err) {
					t.Fatalf("old link remains: %v", err)
				}
			}
			if b, err := os.ReadFile(keep); err != nil || string(b) != "outside" {
				t.Fatalf("link target: %q, %v", b, err)
			}
			if entries, err := os.ReadDir(second); err != nil || len(entries) != 1 {
				t.Fatalf("unpacked through the link: %v, %v", entries, err)
			}
		})
	}
}

func TestUnpackRestoresWholeFolderWhenStagedRenameFails(t *testing.T) {
	parent := t.TempDir()
	target := filepath.Join(parent, "snow-field")
	for _, name := range []string{"first", "sub/second"} {
		writeTestPlayInput(t, filepath.Join(target, name), []byte(name))
	}
	was, err := hostfile.LookFolder(target)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := hostfile.NewStage(parent, "stage-*")
	if err != nil {
		t.Fatal(err)
	}
	id := filepath.Base(target)
	err = installMissionPackage(stage, target, id, true, missionPackagePlan{FolderWas: was})
	var failed *os.LinkError
	if !errors.As(err, &failed) || failed.Old != filepath.Join(stage, id) || failed.New != target {
		t.Fatalf("expected failure moving the staged folder into place, got %v", err)
	}
	for _, name := range []string{"first", "sub/second"} {
		if b, err := os.ReadFile(filepath.Join(target, name)); err != nil || string(b) != name {
			t.Fatalf("restored %s: %q, %v", name, b, err)
		}
	}
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatalf("stage remains: %v", err)
	}
}

// A packed mod whose unpacking was declined is saved into the folder of that mod
// beside it with the folder's earlier files kept apart and named.
func TestSavingAPackedModKeepsTheFolderBesideIt(t *testing.T) {
	x, s := contextEditor(t)
	from := snowFieldMod(t, nil)
	_, raw, err := mod.Pack(from)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	packed, target := filepath.Join(parent, mod.PackedName("snow-field")), filepath.Join(parent, "snow-field")
	writeTestPlayInput(t, packed, raw)
	if err := os.CopyFS(target, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	writeTestPlayInput(t, filepath.Join(target, "main.star"), []byte("# a week of work\ndef init(game, settings):\n    pass\n"))
	writeTestPlayInput(t, filepath.Join(target, "settings.toml"), []byte("# folder only\n"))
	before := tree(t, target)
	d, err := s.SetWorkspaceField("package", "folder-open", packed)
	if d == nil || !errors.As(err, new(*ui.WorkspaceConfirmation)) {
		t.Fatalf("open packed: %v", err)
	}
	n := d.Edits.(*mapInspectionEdits)
	if _, err := n.SaveIntoMod(); err != nil || x.mod.packed || !sameSaveName(x.mod.dir, target) {
		t.Fatalf("the save into %s: %v", x.mod.dir, err)
	}
	kept := n.ReplacedCopy()
	if kept == "" || !strings.Contains(n.SaveNote(), kept) || !reflect.DeepEqual(tree(t, filepath.Join(kept, "snow-field")), before) {
		t.Fatalf("the copy at %q, note %q", kept, n.SaveNote())
	}
	if _, err := os.Stat(filepath.Join(target, "settings.toml")); !os.IsNotExist(err) {
		t.Fatalf("folder settings reached the saved mod: %v", err)
	}
	if got := tree(t, target)["main.star"]; got != tree(t, from)["main.star"] {
		t.Fatalf("saved script differs from the packed script: %q", got)
	}
}

func TestStartScreenFormTypingIsNotUnsavedAndOpeningAModAsksNothing(t *testing.T) {
	x, e := noMapEditor(t)
	dir := snowFieldMod(t, nil)
	x.testPlay.ModsFolder = filepath.Dir(dir)
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	host := x.modHost()
	for key, value := range map[string]string{"id": "typed-id", "title": "Typed"} {
		if _, err := host.SetWorkspaceField("package", key, value); err != nil {
			t.Fatal(err)
		}
	}
	if e.Dirty() {
		t.Fatal("typing in the New mod form marked the editor unsaved")
	}
	if _, err := host.SetWorkspaceField("package", "folder", dir); err != nil || x.mod == nil {
		t.Fatalf("opening a listed mod after typing: %v, open %v", err, x.mod != nil)
	}
}

// Create with a map open puts the map into the new mod as a draft no row
// names and shows the Maps page; played after a mission it is a mission
// keyed by the map's name, with no second copy of the map.
func TestNewModWithAMapOpenAddsTheMapAsADraft(t *testing.T) {
	mods := filepath.Join(t.TempDir(), "mods")
	f, e, _ := workbenchFixture(t, "en", mods)
	_, must := editorMCP(t, e)
	report := commandReport(t, must("add", map[string]any{"at": "mod", "id": "from-map", "title": "From map", "verbose": true}))
	if f.x.mod == nil {
		t.Fatal("New mod opened no mod")
	}
	got := tree(t, filepath.Join(mods, "from-map"))
	maps := slices.DeleteFunc(keysOf(got), func(name string) bool {
		return strings.Count(name, "/") != 1 || !strings.HasPrefix(name, mod.MapsFolder+"/") || path.Ext(name) != mod.MapExt && path.Ext(name) != mod.ExtendedMapExt
	})
	if strings.Contains(got[mod.MissionsFile], "[[mission]]") || len(maps) != 1 {
		t.Fatalf("the new mod holds %v, missions: %s", keysOf(got), got[mod.MissionsFile])
	}
	missions, _ := report["missions"].([]any)
	if report["mod_page"] != "missions" || len(missions) != 1 || !reflect.DeepEqual(missions[0], map[string]any{"map": maps[0], "kind": "draft"}) {
		t.Fatalf("add at mod shows page %v, missions %v; the map is %s", report["mod_page"], report["missions"], maps[0])
	}
	if e.Dirty() {
		t.Fatal("the new mod is unsaved after New mod")
	}
	report = commandReport(t, must("set", map[string]any{"at": "popup", "fields": map[string]any{ui.ModMapPlayKey: "1"}, "verbose": true}))
	stem := strings.TrimSuffix(path.Base(maps[0]), path.Ext(maps[0]))
	want := map[string]any{"map": maps[0], "kind": "guest", "key": mod.RecordKey(stem, func(string) bool { return false })}
	if missions, _ = report["missions"].([]any); len(missions) != 1 {
		t.Fatalf("the answer leaves the missions %v", missions)
	}
	row, _ := missions[0].(map[string]any)
	if row["map"] != want["map"] || row["kind"] != want["kind"] || row["key"] != want["key"] {
		t.Fatalf("the answer made %v, want %v", row, want)
	}
}

func TestTextFieldsOnScreensAndItemMaterialsShowTheEditorLanguageOnly(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		other := map[string]string{"en": "ru", "ru": "en"}[lang]
		t.Run(lang, func(t *testing.T) {
			x, s, dir := charactersPage(t, lang)
			if _, err := s.SetWorkspaceField(ui.ModScreensScope, screensAddKey, ""); err != nil {
				t.Fatal(err)
			}
			has := func(key string) (ui.InspectionField, bool) {
				for _, f := range s.WorkspaceFields(ui.ModScreensScope) {
					if f.Key == key {
						return f, true
					}
				}
				return ui.InspectionField{}, false
			}
			own, ok := has("screen.0.title." + lang)
			if _, shown := has("screen.0.title." + other); !ok || shown || own.Pair != "" || own.Tag != strings.ToUpper(lang) {
				t.Fatalf("screen title fields: own %+v shown %v, other shown %v", own, ok, shown)
			}
			if _, err := s.SetWorkspaceField(ui.ModScreensScope, "screen.0.title."+lang, "Chronicle "+lang); err != nil {
				t.Fatal(err)
			}
			seedItem(t, s, itemsNewMaterial, installValue(t, x, "Soft Mail"))
			if _, err := s.SetWorkspaceField(ui.ModItemsScope, "material.0.sprite", facePNGSized(t, 16, 16)); err != nil {
				t.Fatal(err)
			}
			if _, err := s.SetWorkspaceField(ui.ModItemsScope, "material.0.name."+lang, "Star Mail "+lang); err != nil {
				t.Fatal(err)
			}
			if _, err := s.SaveIntoMod(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.StringsFile(lang))))
			if err != nil || !strings.Contains(string(got), "Chronicle "+lang) || !strings.Contains(string(got), "Star Mail "+lang) {
				t.Fatalf("%s strings: %v: %s", lang, err, got)
			}
			if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mod.StringsFile(other)))); err == nil && strings.Contains(string(b), "Chronicle") {
				t.Fatalf("the %s strings hold the %s text: %s", other, lang, b)
			}
		})
	}
}

func TestRussianOnlyMaterialNameLoadsOnBothBases(t *testing.T) {
	x, s, dir := charactersPage(t, "ru")
	seedItem(t, s, itemsNewMaterial, installValue(t, x, "Soft Mail"))
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, "material.0.sprite", facePNGSized(t, 16, 16)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField(ui.ModItemsScope, "material.0.name.ru", "Мягкая кольчуга"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveIntoMod(); err != nil {
		t.Fatal(err)
	}
	entries, err := mod.Resolve(filepath.Dir(dir), []string{filepath.Base(dir)})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"rom1-en", "rom1-ru"} {
		res, err := modrt.Load(entries, base, nil, modrt.Options{})
		if err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		if m := res.Items.Of(mod.ItemMaterial); len(m) != 1 || m[0].Name != "Мягкая кольчуга" {
			t.Fatalf("%s materials %+v", base, m)
		}
	}
}

// Creating a new mod or unpacking a packed .res into a forbidden install
// subdirectory is still refused by the install guard.
func TestInstallGuardRefusesNewModAndUnpackInsideInstall(t *testing.T) {
	install, _, s := modInstallFixture(t, "")
	sub := filepath.Join(install, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	// Refuses New mod when mods folder points to a non-admitted install folder.
	s.inspector.testPlay.ModsFolder = sub
	if _, err := s.SetWorkspaceField("package", "id", "blocked-mod"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "title", "Blocked"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWorkspaceField("package", "newmod", ""); !errors.Is(err, errWriteUnderInstall) {
		t.Fatalf("New mod inside install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, "blocked-mod")); !os.IsNotExist(err) {
		t.Fatalf("refused New mod created %v", err)
	}
	// Refuses unpacking a packed .res sitting inside a non-admitted install folder.
	_, raw, err := mod.Pack(snowFieldMod(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	packed := filepath.Join(sub, mod.PackedName("snow-field"))
	if err := os.WriteFile(packed, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := s.SetWorkspaceField("package", "folder-open", packed)
	var ask *ui.WorkspaceConfirmation
	if d == nil || !errors.As(err, &ask) || ask.Action != "unpack" {
		t.Fatalf("open packed in install: doc=%v err=%v", d != nil, err)
	}
	n := d.Edits.(*mapInspectionEdits)
	if _, err := n.SetWorkspaceField("package", "unpack", "confirmed"); !errors.Is(err, errWriteUnderInstall) {
		t.Fatalf("unpack inside install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, "snow-field")); !os.IsNotExist(err) {
		t.Fatalf("refused unpack created %v", err)
	}
}

// The Start page's Choose folder button asks the system folder window; the
// chosen folder becomes the mods folder at once and a later session reads it
// back from the profile. A remembered folder that is gone falls back to the
// default and the page says so; a cancel changes nothing.
func TestStartScreenChooseFolderIsRememberedInTheProfile(t *testing.T) {
	x, e := noMapEditor(t)
	def := filepath.Join(t.TempDir(), "default-mods")
	x.testPlay.ModsFolder = def
	chosen := filepath.Join(t.TempDir(), "chosen-mods")
	writeNamedEditorMod(t, chosen, "picked-mod", "")
	if err := e.NextModPage(); err != nil {
		t.Fatal(err)
	}
	var called <-chan pathdialog.Request
	cancelled := installInspectionDialog(e, t.TempDir(), pathdialog.Result{Cancelled: true})
	called = cancelled
	clickChoose := func() {
		m := &mapProbe{t: t, e: e, now: time.Unix(100, 0)}
		label := plainText(x.word("editor.mod.start.choose"))
		for n := range e.PopupLines() {
			if b := e.PopupRowButtons(n); len(b) == 1 && b[0] == label {
				r, ok := e.FindControl(ui.ControlQuery{Role: ui.ControlPopupRow, N: n})
				if !ok {
					break
				}
				for px := r.Max.X - 3; px > r.Max.X-120; px -= 4 {
					m.click(image.Pt(px, r.Min.Y+r.Dy()/2))
					time.Sleep(20 * time.Millisecond)
					if len(called) > 0 {
						return
					}
				}
			}
		}
		t.Fatal("start page has no Choose folder button")
	}
	clickChoose()
	finishInspectionDialog(t, e, cancelled, pathdialog.ChooseFolder)
	if x.modsFolder() != def {
		t.Fatalf("a cancel changed the mods folder to %q", x.modsFolder())
	}
	called = installInspectionDialog(e, t.TempDir(), pathdialog.Result{Path: chosen})
	clickChoose()
	finishInspectionDialog(t, e, called, pathdialog.ChooseFolder)
	if !sameSaveName(x.modsFolder(), chosen) || !strings.Contains(strings.Join(e.PopupLines(), "\n"), "picked-mod") {
		t.Fatalf("mods folder %q, page %q", x.modsFolder(), e.PopupLines())
	}
	next := &MapInspector{archives: x.archives}
	next.SetTestPlay(*x.testPlay)
	if !sameSaveName(next.modsFolder(), chosen) {
		t.Fatalf("a new session reads %q, want %q", next.modsFolder(), chosen)
	}
	if err := os.RemoveAll(chosen); err != nil {
		t.Fatal(err)
	}
	dir, gone := next.modsFolderChoice()
	if dir != def || !sameSaveName(gone, chosen) {
		t.Fatalf("missing folder: dir %q gone %q", dir, gone)
	}
}

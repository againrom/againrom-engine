package game

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"againrom/pkg/formats/fame"
	"againrom/pkg/hostfile"
	"againrom/pkg/ui"
)

func profileInstall(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{MainArchive, GraphicsArchive, ScenarioArchive, WorldArchive, MoviesArchive} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRuntimeProfilePreparesOnlyItsSelectedDirectory(t *testing.T) {
	install := profileInstall(t)
	t.Setenv("AGAINROM_PROFILE", "")
	profile, err := ResolveRuntimeProfile("", filepath.Join(install, "mapedit.exe"), t.TempDir(), install)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := profile.PrepareDirectory(install)
	if err != nil || dir != profile.Directory {
		t.Fatalf("private directory %q: %v", dir, err)
	}
	t.Setenv("AGAINROM_PROFILE", filepath.Join(install, "explicit"))
	profile, err = ResolveRuntimeProfile("", filepath.Join(t.TempDir(), "mapedit.exe"), t.TempDir(), install)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := profile.PrepareDirectory(install); err == nil {
		t.Fatal("explicit profile bypassed the install fence")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "selected")
	t.Setenv("AGAINROM_PROFILE", outside)
	profile, err = ResolveRuntimeProfile("", filepath.Join(t.TempDir(), "mapedit.exe"), t.TempDir(), install)
	if err != nil {
		t.Fatal(err)
	}
	dir, err = profile.PrepareDirectory(install)
	if err != nil || dir != outside {
		t.Fatalf("external directory %q: %v", dir, err)
	}
}

func TestRuntimeProfileEnvironmentDefaults(t *testing.T) {
	install, mount, config := profileInstall(t), t.TempDir(), filepath.Join(t.TempDir(), "profile ü")
	t.Setenv("AGAINROM_PROFILE", config)
	for _, program := range []string{"againrom", "mapedit"} {
		profile, err := ResolveRuntimeProfile("", filepath.Join(mount, program), "", install)
		if err != nil || profile.Directory != config || profile.Saves.Dir != filepath.Join(config, "saves") || profile.Options.Path != filepath.Join(config, optionsFileName) {
			t.Fatalf("%s profile %+v, %v", program, profile, err)
		}
		if _, err := profile.Saves.WriteOriginal(install, []byte("profile save")); err != nil {
			t.Fatal(err)
		}
		if err := profile.Options.SetTipsMode(false); err != nil {
			t.Fatal(err)
		}
		physical, err := editorPhysicalDirectory(config)
		if err != nil {
			t.Fatal(err)
		}
		folder, grant, err := profile.folder("testplay", install)
		if err != nil || folder != filepath.Join(physical, "testplay") || grant != nil {
			t.Fatalf("editor testplay folder %s, %v, %v", folder, grant, err)
		}
	}
	if files, err := os.ReadDir(mount); err != nil || len(files) != 0 {
		t.Fatalf("profile wrote inside the program directory: %v, %v", files, err)
	}
	explicit := filepath.Join(t.TempDir(), "chosen", "saves")
	profile, err := ResolveRuntimeProfile(explicit, "", "", install)
	if err != nil || profile.Saves.Dir != explicit {
		t.Fatalf("explicit override %+v, %v", profile, err)
	}
	t.Setenv("AGAINROM_PROFILE", "relative")
	if _, err := ResolveRuntimeProfile("", filepath.Join(mount, "againrom"), "", install); err == nil {
		t.Fatal("relative profile admitted")
	}
	t.Setenv("AGAINROM_PROFILE", filepath.Join(install, "Againrom"))
	profile, err = ResolveRuntimeProfile("", filepath.Join(mount, "againrom"), "", install)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := profile.Saves.WriteOriginal(install, []byte("refused")); err == nil {
		t.Fatal("environment profile bypassed the install fence")
	}
}

func TestRuntimeProfileInstallLaunchWritesOnlyPrivateFiles(t *testing.T) {
	for _, subdir := range []string{"", "bin"} {
		t.Run("executable_"+subdir, func(t *testing.T) {
			install := profileInstall(t)
			exeDir := filepath.Join(install, subdir)
			if err := os.MkdirAll(exeDir, 0755); err != nil {
				t.Fatal(err)
			}
			seed, err := fame.Marshal([]fame.Record{{Name: "original", Score: 5}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(install, fameFileName), seed, 0600); err != nil {
				t.Fatal(err)
			}
			profile, err := ResolveRuntimeProfile("", filepath.Join(exeDir, "againrom.exe"), t.TempDir(), install)
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(exeDir, "Againrom")
			want, err = filepath.EvalSymlinks(want)
			if err != nil {
				t.Fatal(err)
			}
			if profile.Directory != want || profile.Saves.Dir != filepath.Join(want, "saves") || profile.Options.Path != filepath.Join(want, optionsFileName) {
				t.Fatalf("launch profile = %+v, want private profile %s", profile, want)
			}
			raw := originalWriterLabeled(t, "profile checkpoint")
			name, err := profile.Saves.WriteOriginal(install, raw)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := profile.Saves.Read(name); err != nil || !bytes.Equal(got, raw) {
				t.Fatal("cold save read", err)
			}
			f := &FrontEnd{InstallResources: InstallResources{Archives: &Archives{Root: install}}}
			f.ConfigureSaveSeams(ui.NewApp("profile", nil, nil, nil), profile.Saves, OriginalStore{Dir: install}, nil)
			if _, err := f.hallStore.add(fame.Record{Name: "player", Score: 10}); err != nil {
				t.Fatal(err)
			}
			if rows, err := f.hallStore.read(); err != nil || len(rows) != 2 || rows[1].Name != "original" {
				t.Fatal("profile hall seed", rows, err)
			}
			if err := profile.Options.SetTipsMode(false); err != nil {
				t.Fatal(err)
			}
			if on, err := (OptionsStore{Path: profile.Options.Path}).TipsMode(); err != nil || on {
				t.Fatal("cold profile options", on, err)
			}
			seams := f.SaveDialogSeams(profile.Saves, OriginalStore{Dir: install})
			if listed, err := seams.List(profile.Saves.Dir); err != nil || len(listed.Entries) != 1 {
				t.Fatal("profile dialog list", listed, err)
			}
			remove, err := seams.PrepareDelete(profile.Saves.Dir, name)
			if err != nil {
				t.Fatal(err)
			}
			if err := remove(); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(install, fameFileName)); err != nil || !bytes.Equal(got, seed) {
				t.Fatal("installed hall changed", err)
			}
			if _, err := os.Stat(filepath.Join(install, optionsFileName)); !os.IsNotExist(err) {
				t.Fatal("installed options were created", err)
			}
		})
	}
}

func TestRuntimeProfileFallsBackWhenPrivateDirectoryCannotBeCreated(t *testing.T) {
	install, config := profileInstall(t), t.TempDir()
	if err := os.WriteFile(filepath.Join(install, "Againrom"), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	profile, err := ResolveRuntimeProfile("", filepath.Join(install, "againrom.exe"), config, install)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Directory != filepath.Join(config, "Againrom") {
		t.Fatalf("fallback profile = %s", profile.Directory)
	}
	if _, err := profile.Saves.WriteOriginal(install, []byte("fallback")); err != nil {
		t.Fatal(err)
	}
	if err := profile.Options.SetTipsMode(false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(install, "Againrom")); string(got) != "occupied" {
		t.Fatal("replaced blocker")
	}
}

// The player's files follow the profile to the folder that takes writes and
// back once: the list stays whole, the folder they come from keeps its files,
// and what another install writes into the shared folder later stays there.
func TestRuntimeProfileKeepsTheFolderWithTheNewestSaves(t *testing.T) {
	t.Run("replacement before transfer", func(t *testing.T) {
		dir, err := resolveSaveDirectory(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		row := bringRow{name: "game0000.sav", data: []byte("incoming"), was: hostfile.StateOf([]byte("original"))}
		path := filepath.Join(dir.path, row.name)
		if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := (bringTarget{dir: dir}).put(row); !errors.Is(err, hostfile.ErrChanged) {
			t.Fatal("missing change refusal", err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "replacement" {
			t.Fatal("replacement lost", err)
		}
	})
	install, config := profileInstall(t), t.TempDir()
	t.Setenv("AGAINROM_PROFILE", "")
	resolve := func(root string) RuntimeProfile {
		t.Helper()
		p, err := ResolveRuntimeProfile("", filepath.Join(root, "againrom.exe"), config, root)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	bring := func(p RuntimeProfile, root string, want int) {
		t.Helper()
		if n, err := p.BringPlayerFiles(root); err != nil || n != want {
			t.Fatalf("brought %d, %v; want %d", n, err, want)
		}
	}
	day := time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)
	put := func(text string, age int, path ...string) {
		t.Helper()
		file := filepath.Join(path...)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		mod := day.AddDate(0, 0, age)
		if err := os.Chtimes(file, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	// saves is the text and the age in days of every save in p.
	saves := func(p RuntimeProfile) map[string]int {
		t.Helper()
		entries, err := os.ReadDir(p.Saves.Dir)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, e := range entries {
			b, err := p.Saves.Read(e.Name())
			info, infoErr := e.Info()
			if err != nil || infoErr != nil {
				t.Fatal(err, infoErr)
			}
			out[string(b)] = int(info.ModTime().Sub(day) / (24 * time.Hour))
		}
		return out
	}

	private := resolve(install)
	put("alone", 1, private.Saves.Dir, "game0000.sav")
	put("newer here", 5, private.Saves.Dir, "game0001.sav")
	put("older here", 2, private.Saves.Dir, "game0002.sav")
	put("hero", 1, private.Directory, "characters", "rom1", "hero.chr")
	put("TipsMode=0\n", 3, private.Directory, optionsFileName)
	away := filepath.Join(config, "Againrom", "saves")
	put("older there", 4, away, "game0001.sav")
	put("newer there", 6, away, "game0002.sav")
	before := treeState(t, private.Directory)

	probe := probeProfileWrite
	defer func() { probeProfileWrite = probe }()
	probeProfileWrite = func(dir string) error {
		if insideDir(private.Directory, dir) {
			return os.ErrPermission
		}
		return probe(dir)
	}
	held := resolve(install)
	if held.Saves.Dir != away || held.WriteFault == nil {
		t.Fatalf("saves in %s, fault %v", held.Saves.Dir, held.WriteFault)
	}
	bring(held, install, 4)
	want := map[string]int{"alone": 1, "newer here": 5, "older here": 2, "older there": 4, "newer there": 6}
	if got := saves(held); !reflect.DeepEqual(got, want) {
		t.Fatalf("saves %v, want %v", got, want)
	}
	for file, text := range map[string]string{"game0001.sav": "newer here", "game0002.sav": "newer there"} {
		if got, err := held.Saves.Read(file); err != nil || string(got) != text {
			t.Fatalf("%s = %q, %v", file, got, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(held.Directory, "characters", "rom1", "hero.chr")); err != nil || string(got) != "hero" {
		t.Fatalf("character %q, %v", got, err)
	}
	if on, err := held.Options.TipsMode(); err != nil || on {
		t.Fatal("settings stayed behind", on, err)
	}
	if after := treeState(t, private.Directory); !reflect.DeepEqual(after, before) {
		t.Fatalf("the old folder changed: %v, was %v", after, before)
	}
	// A deleted save stays deleted, and a new one is written.
	if err := os.Remove(filepath.Join(away, "game0000.sav")); err != nil {
		t.Fatal(err)
	}
	bring(resolve(install), install, 0)
	if _, err := held.Saves.WriteOriginal(install, []byte("new")); err != nil {
		t.Fatal(err)
	}

	// The settings of another install, newer than those of this one.
	put("TipsMode=1\n", 9, held.Directory, optionsFileName)

	probeProfileWrite = probe
	back := resolve(install)
	if back.Directory != private.Directory || back.WriteFault != nil {
		t.Fatalf("profile %s, fault %v", back.Directory, back.WriteFault)
	}
	bring(back, install, 4)
	got := saves(back)
	for _, text := range []string{"alone", "newer here", "older here", "older there", "newer there", "new"} {
		if _, ok := got[text]; !ok {
			t.Errorf("%q is not in the list %v", text, got)
		}
	}
	if on, err := back.Options.TipsMode(); err != nil || on {
		t.Fatal("the settings of another install replaced the own ones", on, err)
	}
	put("another install", 10, away, "game0009.sav")
	bring(resolve(install), install, 0)
	where, names, seen := resolve(install).UnmarkedSaves(install)
	if where != away || !reflect.DeepEqual(names, []string{"game0009.sav"}) || seen == nil {
		t.Fatalf("unreported saves in %q: %v", where, names)
	}
	if err := seen(); err != nil {
		t.Fatal(err)
	}
	if _, names, _ := resolve(install).UnmarkedSaves(install); len(names) != 0 {
		t.Fatalf("reported twice: %v", names)
	}
	if _, ok := saves(back)["another install"]; ok {
		t.Fatal("a later start took the save of another install")
	}
	// An install that never left its folder takes nothing from the shared one.
	other := profileInstall(t)
	bring(resolve(other), other, 0)
	if where, names, _ := resolve(other).UnmarkedSaves(other); where != away || len(names) == 0 {
		t.Fatalf("the other install missed the shared folder: %q %v", where, names)
	}
}

func TestRuntimeProfileExplicitInstallTargetsKeepAllWriteFences(t *testing.T) {
	install := profileInstall(t)
	for _, dir := range []string{install, filepath.Join(install, "new-saves"), filepath.Join(install, "Againrom", "saves")} {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			profile, err := ResolveRuntimeProfile(dir, filepath.Join(install, "againrom.exe"), t.TempDir(), install)
			if err != nil {
				t.Fatal(err)
			}
			if profile.Saves.Dir != dir {
				t.Fatal("explicit override moved", profile.Saves.Dir)
			}
			if _, err := profile.Saves.WriteOriginal(install, []byte("no")); err == nil {
				t.Fatal("explicit SAV escaped install fence")
			}
			if dir != install {
				if err := profile.Options.SetTipsMode(false); err == nil {
					t.Fatal("explicit options escaped install fence")
				}
			}
		})
	}
}

func TestRuntimeProfileFallbackCannotAuthorizeAnotherInstall(t *testing.T) {
	install, other := profileInstall(t), profileInstall(t)
	if err := os.WriteFile(filepath.Join(install, "Againrom"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveRuntimeProfile("", filepath.Join(install, "againrom.exe"), other, install); err == nil {
		t.Fatal("configuration path authorized another install")
	}
	if _, err := os.Stat(filepath.Join(other, "Againrom")); !os.IsNotExist(err) {
		t.Fatal("created fallback inside another install", err)
	}
}

func TestRuntimeProfileNamedSaveAndLoadKeepTheLaunchGrant(t *testing.T) {
	install := profileInstall(t)
	profile, err := ResolveRuntimeProfile("", filepath.Join(install, "againrom.exe"), t.TempDir(), install)
	if err != nil {
		t.Fatal(err)
	}
	f := currentPoolFixtureFront(t, 91, 92)
	app := f.App("profile save")
	if err := app.OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	f.ConfigureSaveSeams(app, profile.Saves, OriginalStore{Dir: install}, nil)
	seams := f.SaveDialogSeams(profile.Saves, OriginalStore{Dir: install})
	request := ui.SaveRequest{Directory: profile.Saves.Dir, Name: "checkpoint", Format: ui.SaveSAV, OnMap: true}
	for cycle := 0; cycle < 2; cycle++ {
		prepared, err := seams.Prepare(request)
		if err != nil {
			t.Fatal(err)
		}
		if len(prepared.Existing) != cycle {
			t.Fatal("replacement confirmation", prepared.Existing)
		}
		if _, err := prepared.Commit(cycle != 0); err != nil {
			t.Fatal(err)
		}
	}
	_, list, load := f.SaveSeams(profile.Saves, OriginalStore{Dir: install}, nil)
	if rows := list(); len(rows) != 1 || rows[0].Name != localOriginalSaveToken("checkpoint.sav") {
		t.Fatal("LOAD profile rows", rows)
	}
	if open, town, err := load(localOriginalSaveToken("checkpoint.sav")); err != nil || town || open == nil {
		t.Fatal("LOAD profile mission", town, err)
	}
	remove, err := prepareLoadDelete(profile.Saves.Dir, localOriginalSaveToken("checkpoint.sav"), []string{install}, profile.Saves.profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{install, filepath.Join(install, "new-saves"), filepath.Join(profile.Directory, "elsewhere"), profileInstall(t)} {
		if _, err := seams.List(dir); err == nil {
			t.Fatalf("browser granted another install directory: %s", dir)
		}
		moved := profile.Saves
		moved.Dir = dir
		if _, err := moved.WriteOriginal(install, []byte("no")); err == nil {
			t.Fatalf("copied store widened grant: %s", dir)
		}
	}
	if _, err := (SaveStore{Dir: profile.Saves.Dir}).WriteOriginal(install, []byte("no")); err == nil {
		t.Fatal("directory name granted private access")
	}
}

func TestRuntimeProfileGrantRejectsReplacementAndNestedInstall(t *testing.T) {
	for _, change := range []string{"replace saves", "replace root", "nested install", "profile becomes install"} {
		t.Run(change, func(t *testing.T) {
			install := profileInstall(t)
			profile, err := ResolveRuntimeProfile("", filepath.Join(install, "againrom.exe"), t.TempDir(), install)
			if err != nil {
				t.Fatal(err)
			}
			name, err := profile.Saves.WriteOriginal(install, []byte("keep"))
			if err != nil {
				t.Fatal(err)
			}
			seams := (&FrontEnd{}).SaveDialogSeams(profile.Saves, OriginalStore{Dir: install})
			remove, err := seams.PrepareDelete(profile.Saves.Dir, name)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := prepareNamedSave(profile.Saves.Dir, "new", []namedSavePayload{{".sav", []byte("new")}}, []string{install}, nil, profile.Saves.profile)
			if err != nil {
				t.Fatal(err)
			}
			target := profile.Saves.Dir
			switch change {
			case "replace saves", "replace root":
				changed := profile.Saves.Dir
				if change == "replace root" {
					changed = profile.Directory
				}
				if err := os.Rename(changed, changed+"-held"); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(profile.Saves.Dir, 0700); err != nil {
					t.Fatal(err)
				}
			case "nested install", "profile becomes install":
				if change == "profile becomes install" {
					target = profile.Directory
				}
				for _, archive := range []string{MainArchive, GraphicsArchive, ScenarioArchive, WorldArchive, MoviesArchive} {
					if err := os.WriteFile(filepath.Join(target, archive), nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := profile.Saves.WriteOriginal(install, []byte("no")); err == nil {
				t.Fatal("changed profile accepted quick SAVE")
			}
			if _, err := prepared.Commit(false); err == nil {
				t.Fatal("changed profile accepted confirmed SAVE")
			}
			if err := remove(); err == nil {
				t.Fatal("changed profile accepted confirmed delete")
			}
		})
	}
}

func TestRuntimeProfileOptionsAtomicReplacementPreservesLinkedOriginal(t *testing.T) {
	for _, link := range []string{"hardlink", "symlink"} {
		t.Run(link, func(t *testing.T) {
			install := profileInstall(t)
			profile, err := ResolveRuntimeProfile("", filepath.Join(install, "againrom.exe"), t.TempDir(), install)
			if err != nil {
				t.Fatal(err)
			}
			original := filepath.Join(install, optionsFileName)
			seed := []byte("TipsMode=1\nUnrelated=keep\n")
			if err := os.WriteFile(original, seed, 0600); err != nil {
				t.Fatal(err)
			}
			if link == "hardlink" {
				err = os.Link(original, profile.Options.Path)
			} else {
				err = os.Symlink(original, profile.Options.Path)
			}
			if err != nil {
				t.Skipf("fixture %s unavailable: %v", link, err)
			}
			err = profile.Options.SetTipsMode(false)
			if link == "symlink" && err == nil {
				t.Fatal("options followed symbolic link")
			}
			if link == "hardlink" && err != nil {
				t.Fatal("atomic options replacement", err)
			}
			if got, err := os.ReadFile(original); err != nil || !bytes.Equal(got, seed) {
				t.Fatal("options changed original through link", err)
			}
		})
	}
}

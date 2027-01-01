package launch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/ini"
)

// The selected base is the one named last, else the first, and last stays as
// it was when there is no base.
func TestSelectedKeyAndBase(t *testing.T) {
	bases := []NamedBase{{Key: "en", Path: "/g/en"}, {Key: "ru", Path: "/g/ru"}}
	for _, c := range []struct {
		name      string
		bases     []NamedBase
		last      string
		wantKey   string
		wantPath  string
		wantFound bool
	}{
		{"named base", bases, "ru", "ru", "/g/ru", true},
		{"named base in another case", bases, "RU", "RU", "/g/ru", true},
		{"unknown name falls to the first", bases, "de", "en", "/g/en", true},
		{"empty name falls to the first", bases, "", "en", "/g/en", true},
		{"no base keeps last", nil, "ru", "ru", "", false},
		{"no base and no name", nil, "", "", "", false},
	} {
		if got := SelectedKey(c.bases, c.last); got != c.wantKey {
			t.Errorf("%s: SelectedKey = %q, want %q", c.name, got, c.wantKey)
		}
		path, ok := SelectedBase(c.bases, c.last)
		if path != c.wantPath || ok != c.wantFound {
			t.Errorf("%s: SelectedBase = %q, %v, want %q, %v", c.name, path, ok, c.wantPath, c.wantFound)
		}
	}
}

// The mods folder has one resolver: the folder named, else mods beside the
// programs; a program the starter did not start reads the name from the
// starter.ini beside it.
func TestModsFolderHasOneResolver(t *testing.T) {
	t.Setenv(ProfileEnv, "")
	t.Setenv(StarterINIEnv, "")
	dir := t.TempDir()
	beside := filepath.Join(dir, "mods")
	if got := ModsFolder("", dir); got != beside {
		t.Errorf("ModsFolder with no name = %q, want %q", got, beside)
	}
	if got := ModsFolder("  /shared/mods  ", dir); got != "/shared/mods" {
		t.Errorf("ModsFolder with a name = %q", got)
	}
	if got := StarterModsDir(dir); got != "" {
		t.Errorf("StarterModsDir with no starter.ini = %q", got)
	}
	if got := StarterGameMods(dir, "rom1").Active(); got != nil {
		t.Errorf("StarterGameMods with no starter.ini = %q", got)
	}
	if got := ProgramModsFolder("", dir); got != beside {
		t.Errorf("ProgramModsFolder with no starter.ini = %q, want %q", got, beside)
	}
	named := filepath.Join(t.TempDir(), "named")
	text := "[" + ModsSection + "]\n" + ModsDirKey + " = " + named + "\n" + ModsEnabledKey + " = a, ,b\n"
	if err := os.WriteFile(StarterINI(dir), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := StarterGameMods(dir, "rom1").Active(); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("StarterGameMods = %q, want the starter's a, b", got)
	}
	if got := StarterModsDir(dir); got != named {
		t.Errorf("StarterModsDir = %q, want %q", got, named)
	}
	if got := ProgramModsFolder("", dir); got != named {
		t.Errorf("ProgramModsFolder = %q, want the starter's %q", got, named)
	}
	flag := filepath.Join(t.TempDir(), "flag")
	if got := ProgramModsFolder(flag, dir); got != flag {
		t.Errorf("ProgramModsFolder with a flag = %q, want %q", got, flag)
	}
	// A starter that keeps its settings in the profile, or in a file named at
	// its start, is read there by the programs beside it: the mods folder, the
	// enabled mods, their values and the game folders alike.
	settingsOf := func(file, name string) {
		t.Helper()
		text := "[" + BasesSection + "]\n" + name + " = /g/" + name + "\n[" + ModsSection + "]\n" + ModsDirKey + " = /mods/" + name + "\n" +
			ModsEnabledKeyOf("rom2") + " = " + name + "\n[" + ModSectionPrefix + name + "]\nknob = 4\n"
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	profile, chosen := t.TempDir(), filepath.Join(t.TempDir(), "mine.ini")
	settingsOf(StarterINI(profile), "profile")
	settingsOf(chosen, "chosen")
	for _, c := range []struct{ env, value, name string }{{ProfileEnv, profile, "profile"}, {StarterINIEnv, chosen, "chosen"}} {
		t.Setenv(c.env, c.value)
		mods, root := StarterGameMods(dir, "rom2"), ""
		if base, ok := StarterBase(dir); ok {
			root = base
		}
		if mods.Err != nil || mods.Folder != "/mods/"+c.name || !slices.Equal(mods.Active(), []string{c.name}) ||
			!slices.Equal(mods.Settings, []ModSettingValue{{Mod: c.name, Key: "knob", Value: "4"}}) ||
			ProgramModsFolder("", dir) != "/mods/"+c.name || root != "/g/"+c.name {
			t.Errorf("%s: mods %+v in %q, base %q", c.env, mods, ProgramModsFolder("", dir), root)
		}
	}
	// A blank mods folder adds no argument to the editor's start.
	args, err := Editor.Build(One(func(st Setting) string { return st.Load("") }))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range args {
		if a == "-"+EditorModsDir.Flag {
			t.Errorf("a blank mods folder built %q", args)
		}
	}
}

// A folder chosen outside the starter joins its list as one the starter adds:
// nothing else in the file changes, and a second choice writes nothing.
func TestKeepStarterBaseAddsOneFolderToTheStartersList(t *testing.T) {
	t.Setenv(ProfileEnv, "")
	t.Setenv(StarterINIEnv, "")
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	rows := []string{"; the player's note", "[starter]", "last-base = en", "last-rom1 = en", "[bases]", "en = " + first,
		"[base-games]", "en = rom1", "[mods]", "enabled = a", ""}
	if err := os.WriteFile(StarterINI(dir), []byte(strings.Join(rows, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := KeepStarterBase(dir, "rom2", second); err != nil {
			t.Fatal(err)
		}
	}
	want := slices.Concat(rows[:6], []string{"second = " + second}, rows[6:8], []string{"second = rom2"}, rows[8:])
	if got, err := os.ReadFile(StarterINI(dir)); err != nil || string(got) != strings.Join(want, "\n") {
		t.Errorf("starter.ini holds %q: %v", got, err)
	}
	for _, path := range []string{first, second} {
		if got, ok := StarterBaseOf(dir, "rom2", func(p string) bool { return p == path }); !ok || got != path {
			t.Errorf("StarterBaseOf = %q, %v, want %q", got, ok, path)
		}
	}
	blocked := t.TempDir()
	if err := os.Mkdir(StarterINI(blocked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := KeepStarterBase(blocked, "rom2", second); err == nil {
		t.Error("a settings file that cannot be written was no error")
	}
}

func TestHandWrittenModSectionsAndListsRead(t *testing.T) {
	f, _ := ini.Parse([]byte("[MOD.Skill-Cap]\nknob = 4\n[mods]\nenabled-rom1 = a, b, a, c, b\n"))
	if got := ReadModSettings(f); !slices.Equal(got, []ModSettingValue{{Mod: "skill-cap", Key: "knob", Value: "4"}}) {
		t.Errorf("ReadModSettings = %+v", got)
	}
	if got := ReadGameMods(f, "rom1").Active(); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("enabled mods = %q, want a, b, c", got)
	}
}

func TestCheckRefusesHelp(t *testing.T) {
	rows := Rows{Check, Extra}
	for _, arg := range []string{"-help", "--help", "-h", "--h"} {
		_, err := rows.Build(One(func(s Setting) string {
			if s.Key == Check.Key {
				return "true"
			}
			return arg
		}))
		if err == nil {
			t.Errorf("check with %q was no error", arg)
		}
	}
	if _, err := rows.Build(One(func(s Setting) string {
		if s.Key == Check.Key {
			return "true"
		}
		return "-map=1"
	})); err != nil {
		t.Errorf("check with -map=1: %v", err)
	}
}

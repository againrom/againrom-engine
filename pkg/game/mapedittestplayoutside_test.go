package game

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/launch"
	"againrom/pkg/mapedit"
	"againrom/pkg/mod"
)

// A map of the mod that no mission names plays under a made row, saved or
// with unsaved edits, and leaves the project and the map's file as they were.
func TestTestPlayPlaysAModMapNoMissionNames(t *testing.T) {
	f, _, s, dir := makeMapEditor(t, "ru")
	raw := bytes.Clone(s.model.Bytes())
	p := s.source
	before, rows, loose := tree(t, dir), len(s.workspace.Project.Missions), s.workspace.Project.Loose
	started := func(what string) {
		t.Helper()
		n := len(f.started)
		line, err := s.TestPlay()
		if err != nil || len(f.started) != n+1 {
			t.Fatalf("%s: %q, %v", what, line, err)
		}
		args := f.started[n]
		if at := slices.Index(args, "-"+launch.Mission.Flag); at < 0 || args[at+1] == "0" {
			t.Fatalf("%s: no mission in %q", what, args)
		}
		d := s.workspace.Project
		if d.Selected != -1 || d.Loose != loose || len(d.Missions) != rows {
			t.Fatalf("%s changed the project: %d %q %d rows", what, d.Selected, d.Loose, len(d.Missions))
		}
	}
	started("the saved map")
	n := len(f.started)
	if line, err := s.testPlayWith(s.workspace.Project.Missions[0].Party, 0); err != nil || len(f.started) != n+1 || !s.testPlayTakesParty() {
		t.Fatalf("a chosen party: %q, %v", line, err)
	}
	if err := s.model.SetCell(mapedit.GridRaw, mapedit.GridAltitude, 1, 1, 7); err != nil {
		t.Fatal(err)
	}
	edited, err := s.mapBytes(mapSaveBare)
	if err != nil || bytes.Equal(edited, raw) {
		t.Fatal("the edit left the map as it was", err)
	}
	started("the edited map")
	c, err := s.newTestPlayCopy(edited, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	row, _, err := c.compose()
	if err != nil || row.Number <= 0 || !bytes.Equal(c.files[row.Map], edited) {
		t.Fatalf("the copy's row: %d %q, %v", row.Number, row.Map, err)
	}
	if disk, err := os.ReadFile(p); err != nil || !bytes.Equal(disk, raw) {
		t.Fatal("test play wrote the map's file", err)
	}
	if after := tree(t, dir); len(after) != len(before) || after[mod.MissionsFile] != before[mod.MissionsFile] {
		t.Fatal("test play wrote the mod's folder")
	}

	// A selected mission whose number was cleared answers in the editor's words.
	d := s.workspace.Project
	d.Selected = 0
	s.workspace.Package = modPackageSpec(d.Missions[0], s.workspace.Package)
	s.workspace.Package.Number = 0
	line, err := s.TestPlay()
	if err == nil || strings.Contains(err.Error(), "refused") || !strings.Contains(err.Error(), "впишите номер") {
		t.Fatalf("a mission with no number: %q, %v", line, err)
	}
	t.Log(err)
	d.Missions[0].Off = true
	if _, err = s.TestPlay(); err == nil || !strings.Contains(err.Error(), "«Карты»") {
		t.Fatalf("a mission that is off: %v", err)
	}
	t.Log(err)
}

// A test play starts the mod with the mods it requires and the values of the
// starter, and refuses by name what would end the game at its start: a needed
// mod that is off, missing or of another version, and a value the script or
// its declaration refuses. The check before the start loads the same set and
// names the needed mod whose own file or script is broken.
func TestTestPlayStartsAsTheStarterWould(t *testing.T) {
	f, _, s, dir := makeMapEditor(t, "ru")
	mods := t.TempDir()
	manifest := func(id, version string) string {
		return "id = \"" + id + "\"\ntitle = \"" + id + "\"\nversion = \"" + version + "\"\n"
	}
	writeModText(t, filepath.Join(mods, "lib"), "mod.toml", manifest("lib", "1.0")+"requires = [\"base-art\"]\n")
	writeModText(t, filepath.Join(mods, "lib"), "settings.toml", "[tone]\ntype = \"int\"\nmin = 0\nmax = 9\ndefault = 1\nlabel = \"Tone\"\n")
	writeModText(t, filepath.Join(mods, "lib"), "main.star", "def init(game, settings):\n    if settings.tone == 5: fail(\"tone is five\")\n")
	writeModText(t, filepath.Join(mods, "base-art"), "mod.toml", manifest("base-art", "2.0"))
	// The broken file has the name of a file the author's mod has too.
	writeModText(t, filepath.Join(mods, "broken"), "mod.toml", manifest("broken", "1.0"))
	writeModText(t, filepath.Join(mods, "broken"), mod.MissionsFile, "[[mission]]\nkind = \"replace\"\nkey = \"gone\"\nnumber = 30\nmap = \"maps/{lang}/m30.alm\"\n")
	// An older test play of the needed mod itself left its copy.
	stale := filepath.Join(f.profile, TestPlayModID, "lib")
	writeModText(t, stale, "mod.toml", manifest("lib", "0.1"))
	var player launch.GameMods
	host := *f.x.testPlay
	host.ModsFolder, host.StarterMods = mods, func(string) launch.StarterMods { return launch.StarterMods{GameMods: player} }
	f.x.SetTestPlay(host)
	before, folder := tree(t, dir), tree(t, mods)
	own := s.workspace.Package.ID
	all := []string{own, "lib", "base-art"}
	tone := func(v string) []launch.ModSettingValue {
		return []launch.ModSettingValue{{Mod: "lib", Key: "tone", Value: v}}
	}
	for _, c := range []struct {
		name     string
		requires []string
		player   launch.GameMods
		refused  []string
		values   []string
	}{
		{"nothing required", nil, launch.GameMods{On: all}, nil, nil},
		{"required and on", []string{"lib >= 1.0"}, launch.GameMods{On: all, Settings: tone("4")}, nil, []string{"lib.tone=4"}},
		{"off", []string{"lib"}, launch.GameMods{On: []string{own, "base-art"}}, []string{"\"lib\"", "не включен"}, nil},
		{"off further on", []string{"lib"}, launch.GameMods{On: []string{own, "lib"}}, []string{"\"base-art\"", "не включен"}, nil},
		{"plain game", []string{"lib"}, launch.GameMods{On: all, Plain: true}, []string{"\"lib\"", "не включен"}, nil},
		{"missing", []string{"ghost"}, launch.GameMods{On: append(slices.Clone(all), "ghost")}, []string{own, "\"ghost\"", "нет ни папки"}, nil},
		{"another version", []string{"lib >= 9.0"}, launch.GameMods{On: all}, []string{"lib >= 9.0", "версии 1.0"}, nil},
		{"a value the script refuses", []string{"lib"}, launch.GameMods{On: all, Settings: tone("5")}, []string{"мод \"lib\": main.star:2", "tone is five"}, nil},
		{"a value out of bounds", []string{"lib"}, launch.GameMods{On: all, Settings: tone("50")}, []string{"lib", "tone", "50"}, nil},
		{"a broken file of the needed mod", []string{"broken"}, launch.GameMods{On: []string{own, "broken"}}, []string{"мод \"broken\": Файл мода " + mod.MissionsFile, "maps/en/m30.alm"}, nil},
	} {
		player = c.player
		s.workspace.Package.Manifest.Requires = c.requires
		n := len(f.started)
		line, err := s.TestPlay()
		if c.refused != nil {
			if err == nil || len(f.started) != n {
				t.Fatalf("%s: started, %q", c.name, line)
			}
			for _, word := range c.refused {
				if !strings.Contains(err.Error(), word) {
					t.Errorf("%s: %q does not say %q", c.name, err, word)
				}
			}
			continue
		}
		if err != nil || len(f.started) != n+1 {
			t.Fatalf("%s: %q, %v", c.name, line, err)
		}
		given := map[string][]string{}
		for i, arg := range f.started[n][:len(f.started[n])-1] {
			given[arg] = append(given[arg], f.started[n][i+1])
		}
		copied := filepath.Join(f.profile, TestPlayModID, own)
		ids, folder, one := []string{own}, []string{filepath.Dir(copied)}, []string(nil)
		if c.requires != nil {
			ids, folder, one = all, []string{mods}, []string{copied}
		}
		if got := given["-mods"]; !slices.Equal(got, []string{strings.Join(ids, ",")}) || !slices.Equal(given["-mods-dir"], folder) ||
			!slices.Equal(given["-mod-folder"], one) || !slices.Equal(given["-mod-setting"], c.values) {
			t.Fatalf("%s: started %q", c.name, f.started[n])
		}
		entries, err := mod.Resolve(folder[0], ids, one...)
		if err != nil || entries[0].Dir != copied || c.requires != nil && entries[1].Dir != filepath.Join(mods, "lib") {
			t.Fatalf("%s: the game reads %+v, %v", c.name, entries, err)
		}
	}
	t.Run("starter.ini read failure", func(t *testing.T) {
		ini := filepath.Join(t.TempDir(), "starter.ini")
		t.Setenv(launch.StarterINIEnv, ini)
		host.StarterMods = func(game string) launch.StarterMods {
			return launch.StarterGameMods(filepath.Dir(ini), game)
		}
		f.x.SetTestPlay(host)
		s.workspace.Package.Manifest.Requires = []string{"lib"}
		if _, err := s.TestPlay(); err == nil || !strings.Contains(err.Error(), "не включен") {
			t.Fatalf("missing starter.ini: %v", err)
		}
		host.ModsFolder = t.TempDir()
		f.x.SetTestPlay(host)
		useFolder := func(dir string) {
			writeModText(t, filepath.Dir(ini), "starter.ini", "[mods]\ndir="+dir+"\nenabled-rom1=lib,base-art\n")
			if _, err := s.TestPlay(); err != nil {
				t.Fatal("readable starter.ini", err)
			}
		}
		useFolder(mods)
		if err := f.x.setModsFolder(mods); err != nil {
			t.Fatal(err)
		}
		useFolder(host.ModsFolder)
		if err := f.x.setModsFolder(""); err != nil {
			t.Fatal(err)
		}
		useFolder(mods)
		n := len(f.started)
		release := closeToReaders(t, ini)
		_, readErr := os.ReadFile(ini)
		_, err := s.TestPlay()
		if readErr == nil || err == nil || err.Error() != fmt.Sprintf(f.x.word("editor.err.tp.prefix"), readErr) ||
			len(f.started) != n || f.x.modNotEnabled(f.x.mod) {
			t.Fatalf("held %s: read %v, test play %v, starts %d", ini, readErr, err, len(f.started)-n)
		}
		loose := newTestPlayFixture(t)
		loose.x.testPlay.StarterMods = host.StarterMods
		edits := editorEdits(t, loose.x, "scenario/20.alm")
		if _, err := edits.TestPlay(); err != nil || len(loose.started) != 1 {
			t.Fatalf("loose map with held starter.ini: %v, starts %d", err, len(loose.started))
		}
		if tree(t, loose.profile)[TestPlayModID+"/"+TestPlayModID+"/maps/m20.alm"] != string(mustSaveBytes(t, edits)) {
			t.Fatal("the loose test map was not staged")
		}
		release()
		if _, err := s.TestPlay(); err != nil || len(f.started) != n+1 {
			t.Fatalf("released starter.ini: %v, starts %d", err, len(f.started)-n)
		}
	})
	if !maps.Equal(tree(t, dir), before) || !maps.Equal(tree(t, mods), folder) {
		t.Fatal("test play wrote a mod of the author")
	}
}

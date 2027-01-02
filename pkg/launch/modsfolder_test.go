package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModsFolderBesideWhatIsStarted(t *testing.T) {
	type system struct {
		goos                          string
		programDir, beside, own, conf string
		env                           map[string]string
	}
	root := t.TempDir()
	dir := func(parts ...string) string {
		d := filepath.Join(append([]string{root}, parts...)...)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		return d
	}
	holds := func(mods, id string) {
		if err := os.MkdirAll(filepath.Join(mods, id), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mods, id, "mod.toml"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, shape := range []string{"darwin", "linux"} {
		for _, c := range []struct {
			name           string
			beside         []string // nil: no folder beside
			own            []string
			wantBesideUsed bool
		}{
			{"no folder beside", nil, nil, false},
			{"both empty", []string{}, nil, true},
			{"beside empty, profile has mods", []string{}, []string{"a"}, false},
			{"shipped mod alone, profile empty", []string{ShippedMod}, nil, true},
			{"shipped mod alone, profile has mods", []string{ShippedMod}, []string{"a"}, false},
			{"a player's mod beside", []string{ShippedMod, "b"}, []string{"a"}, true},
		} {
			base := dir(shape, c.name)
			config := dir(shape, c.name, "config")
			s := system{goos: shape, conf: config, env: map[string]string{}}
			profile := filepath.Join(config, PrivateProfile)
			if shape == "darwin" {
				s.programDir = dir(shape, c.name, "AgainROM.app", "Contents", "MacOS")
			} else {
				s.programDir = dir(shape, c.name, "mount")
				s.env["APPIMAGE"] = filepath.Join(base, "againrom.AppImage")
				s.env["APPDIR"] = s.programDir
				s.env[ProfileEnv] = profile
			}
			s.beside, s.own = filepath.Join(base, "mods"), filepath.Join(profile, "mods")
			dir(shape, c.name, "config", PrivateProfile, "mods")
			if c.beside != nil {
				dir(shape, c.name, "mods")
			}
			for _, id := range c.beside {
				holds(s.beside, id)
			}
			for _, id := range c.own {
				holds(s.own, id)
			}
			want := s.own
			if c.wantBesideUsed {
				want = s.beside
			}
			env := func(k string) string { return s.env[k] }
			// Unnamed, and the line an earlier package wrote.
			for _, named := range []string{"", s.own} {
				if got := modsFolder(named, s.programDir, s.goos, s.conf, env); got != want {
					t.Errorf("%s, %s, named %q: %q, want %q", shape, c.name, named, got, want)
				}
			}
			if got := modsFolder("chosen", s.programDir, s.goos, s.conf, env); got != "chosen" {
				t.Errorf("%s, %s: a chosen folder gave way to %q", shape, c.name, got)
			}
		}
	}
	// Elsewhere, and in a program that only inherited APPIMAGE, as before.
	plain := dir("plain")
	env := func(k string) string {
		return map[string]string{"APPIMAGE": filepath.Join(root, "other.AppImage"), "APPDIR": dir("other"), ProfileEnv: dir("p")}[k]
	}
	for _, goos := range []string{"windows", "linux", "darwin"} {
		if got := modsFolder("", plain, goos, root, env); got != filepath.Join(plain, "mods") {
			t.Errorf("%s: %q", goos, got)
		}
		if got := modsFolder("chosen", plain, goos, root, env); got != "chosen" {
			t.Errorf("%s: named %q", goos, got)
		}
	}
}

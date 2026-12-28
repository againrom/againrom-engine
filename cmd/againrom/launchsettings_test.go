package main

import (
	"flag"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"againrom/pkg/audio"
	"againrom/pkg/base"
	"againrom/pkg/crashreport"
	"againrom/pkg/game"
	launchset "againrom/pkg/launch"
	"againrom/pkg/mod"
)

func TestLaunchErrorsReachOnlyTheDirectPlayer(t *testing.T) {
	saved := desktop.tell
	defer func() { desktop.tell = saved }()
	var notices []string
	desktop.tell = func(_, text string) error {
		notices = append(notices, text)
		return nil
	}
	for _, tc := range []struct {
		args             []string
		watched, visible bool
		reason           string
	}{
		{[]string{"-typo"}, false, true, "typo"},
		{[]string{"-check=false", "-skill", "wrong"}, false, true, "wrong"},
		{[]string{"missing.sav"}, false, true, "missing.sav"},
		{[]string{"-window", "--editor"}, false, true, "must come first"},
		{[]string{"-typo"}, true, false, "typo"},
		{[]string{"-typo", "--check"}, false, false, "typo"},
		{[]string{"-typo", "--headless=a.json"}, false, false, "typo"},
		{[]string{"-check", "-typo"}, false, false, "typo"},
	} {
		getenv := func(key string) string {
			if tc.watched && key == crashreport.WatchedEnv {
				return "1"
			}
			return ""
		}
		notices = nil
		var stderr strings.Builder
		if code := run(tc.args, getenv, io.Discard, &stderr); code != 2 || !strings.Contains(stderr.String(), tc.reason) {
			t.Errorf("%q: exit %d, stderr %q", tc.args, code, stderr.String())
		}
		if tc.visible && (len(notices) != 1 || !strings.Contains(notices[0], tc.reason)) || !tc.visible && len(notices) != 0 {
			t.Errorf("%q: notices %q, want visible=%v", tc.args, notices, tc.visible)
		}
	}

	for _, extra := range []string{"-saves", "-check=false", "--version"} {
		args, err := launchset.Build(launchset.One(func(st launchset.Setting) string {
			switch st.Key {
			case launchset.Check.Key:
				return "true"
			case launchset.Extra.Key:
				return extra
			}
			return st.Load("")
		}))
		if extra != "-saves" {
			refusal, ok := err.(*launchset.Refusal)
			if !ok || !refusal.Clash || refusal.Value != extra {
				t.Errorf("check with %q: expected a conflict, got %q, %v", extra, args, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		o, err := parse(args)
		if err == nil || !o.check || !strings.Contains(err.Error(), extra) {
			t.Errorf("check with %q: parsed %q, check=%t, err=%v", extra, args, o.check, err)
		}
	}
}

// The shipped defaults the tests name, from the launch table.
var (
	defaultVolume  = launchset.Volume.GameInt()
	defaultMarkers = launchset.Markers.GameBool()
)

// launchValue is the option a flag of the table sets in o, as text; -skill
// reads as the resolved slot.
func launchValue(t *testing.T, o options, flagName string) string {
	t.Helper()
	if flagName == launchset.Skill.Flag {
		return strconv.Itoa(int(o.skill))
	}
	var skill, mods string
	switch p := launchFlags(&o, &skill, &mods)[flagName].target.(type) {
	case *bool:
		return strconv.FormatBool(*p)
	case *int:
		return strconv.Itoa(*p)
	case *string:
		return *p
	}
	t.Fatalf("flag -%s sets no option", flagName)
	return ""
}

// TestLaunchSettingsTableReachesTheGame walks launch.Settings: every game flag
// of a row is defined with the row's default, the arguments the starter
// builds for each accepted value parse to that value, and a value one past
// each bound is refused by the starter's build and by the game.
func TestLaunchSettingsTableReachesTheGame(t *testing.T) {
	var o options
	var skill, mods string
	fs := flag.NewFlagSet("walk", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bound := registerLaunchFlags(fs, &o, &skill, &mods)
	defined := 0
	fs.VisitAll(func(*flag.Flag) { defined++ })
	if defined != len(bound) {
		t.Fatalf("%d flags defined from the table, %d bound", defined, len(bound))
	}
	if launchset.Volume.Max != audio.MasterUnit || launchset.Volume.GameInt() != audio.MasterUnit {
		t.Fatalf("volume bound %d and default %d, mixer unit %d", launchset.Volume.Max, launchset.Volume.GameInt(), audio.MasterUnit)
	}
	control, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range launchset.Settings {
		check := func(args []string, flagName, want string) {
			t.Helper()
			got, err := parse(args)
			if err != nil {
				t.Errorf("%s %q: refused: %v", st.Key, args, err)
				return
			}
			if v := launchValue(t, got, flagName); v != want {
				t.Errorf("%s %q: -%s is %s, want %s", st.Key, args, flagName, v, want)
			}
		}
		switch st.Kind {
		case launchset.Switch, launchset.Override:
			if v := launchValue(t, control, st.Flag); v != strconv.FormatBool(st.GameBool()) {
				t.Errorf("%s: game default %s", st.Key, v)
			}
			var values []string
			if st.Kind == launchset.Switch {
				values = []string{"true", "false"}
			}
			for _, o := range st.Options {
				values = append(values, o.Value)
			}
			for _, v := range values {
				args, err := st.Args(v)
				want := strconv.FormatBool(st.GameBool())
				if st.Kind == launchset.Switch {
					want = v
				} else if i, _ := st.Index(v); i > 0 {
					want = strconv.FormatBool(st.Options[i].On)
				}
				if err != nil {
					t.Fatal(err)
				}
				check(args, st.Flag, want)
			}
		case launchset.Choice:
			if st.Key == launchset.Skill.Key && len(st.Options) != len(skillNames())+1 {
				t.Errorf("%s: %d options for %d skills", st.Key, len(st.Options), len(skillNames()))
			}
			for i, c := range st.Options {
				args, err := st.Args(c.Value)
				if err != nil {
					t.Fatal(err)
				}
				if st.Flag != "" {
					want := strconv.Itoa(int(skillNone))
					if i > 0 {
						slot, ok := skillSlot(c.Value)
						if !ok {
							t.Errorf("%s: the game knows no %q", st.Key, c.Value)
						}
						want = strconv.Itoa(int(slot))
					}
					check(args, st.Flag, want)
					continue
				}
				for j, other := range st.Options[1:] {
					check(args, other.Flag, strconv.FormatBool(i == j+1))
				}
			}
		case launchset.Number:
			if v := launchValue(t, control, st.Flag); v != strconv.Itoa(st.GameInt()) {
				t.Errorf("%s: game default %s", st.Key, v)
			}
			edges := []int{st.Min}
			if st.Max > 0 {
				edges = append(edges, st.Max)
			}
			for _, n := range edges {
				args, err := st.Args(strconv.Itoa(n))
				if err != nil {
					t.Fatalf("%s %d: starter refused: %v", st.Key, n, err)
				}
				check(args, st.Flag, strconv.Itoa(n))
			}
			past := []int{st.Min - 1}
			if st.Max > 0 {
				past = append(past, st.Max+1)
			}
			for _, n := range past {
				if args, err := st.Args(strconv.Itoa(n)); err == nil {
					t.Errorf("%s %d: starter passed %q", st.Key, n, args)
				}
				got, err := parse([]string{"-" + st.Flag, strconv.Itoa(n)})
				if st.Read == launchset.ReadAtStart {
					if _, ok := game.MissionMap(got.startMission(nil)); err != nil || ok {
						t.Errorf("%s %d: parse %v, or the game would start it", st.Key, n, err)
					}
					continue
				}
				if err == nil {
					t.Errorf("%s %d: game accepted it", st.Key, n)
				}
			}
		case launchset.Text:
			args, err := st.Args("some-dir")
			if err != nil {
				t.Fatal(err)
			}
			check(args, st.Flag, "some-dir")
		}
		if st.Excludes != "" {
			x, _ := launchset.ByKey(st.Excludes)
			value := func(s launchset.Setting) string {
				switch s.Key {
				case st.Key:
					return strconv.Itoa(st.Min)
				case x.Key:
					return "true"
				}
				return s.Load("")
			}
			if args, err := launchset.Build(launchset.One(value)); err == nil {
				t.Errorf("%s with %s: starter passed %q", st.Key, x.Key, args)
			}
			if _, err := parse([]string{"-" + x.Flag, "-" + st.Flag, strconv.Itoa(st.Min)}); err == nil {
				t.Errorf("%s with %s: game accepted both", st.Key, x.Key)
			}
		}
	}
}

// TestLaunchTableFlagsCarryTheRows: every flag carries its row's help, and
// the base, mod and check rows built by the table parse back.
func TestLaunchTableFlagsCarryTheRows(t *testing.T) {
	var o options
	var skill, mods string
	fs := flag.NewFlagSet("walk", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bound := registerLaunchFlags(fs, &o, &skill, &mods)
	for _, st := range launchset.Table {
		usage := map[string]string{st.Flag: st.Help(bound[st.Flag].list...)}
		switch st.Kind {
		case launchset.Arguments:
			continue
		case launchset.Choice:
			if st.Flag != "" {
				break
			}
			usage = map[string]string{}
			for _, c := range st.Options[1:] {
				usage[c.Flag] = c.Usage
			}
		}
		for name, want := range usage {
			f := fs.Lookup(name)
			if f == nil || want == "" || strings.Contains(want, "%") || f.Usage != want {
				t.Errorf("%s: flag -%s help %v, want %q", st.Key, name, f, want)
			}
		}
	}
	values := map[string][]string{
		launchset.Assets.Key:             {`C:\a b`},
		launchset.Base.Key:               {base.ROM1RU},
		launchset.Mods.Key:               {"a,b"},
		launchset.ModsDir.Key:            {"D ü"},
		launchset.ModFolder.Key:          {"E/b"},
		launchset.ModSetting.Key:         {"a.k=x y", `b.v="q"=ночь`},
		launchset.ModsAcceptUnmarked.Key: {"true"},
		launchset.TraceRules.Key:         {"true"},
		launchset.Check.Key:              {"true"},
	}
	build := func() []string {
		t.Helper()
		args, err := launchset.Build(func(st launchset.Setting) []string {
			if v, ok := values[st.Key]; ok {
				return v
			}
			return []string{st.Load("")}
		})
		if err != nil {
			t.Fatal(err)
		}
		return args
	}
	got, err := parse(build())
	want := []mod.SettingFlag{{Mod: "a", Key: "k", Value: "x y"}, {Mod: "b", Key: "v", Value: `"q"=ночь`}}
	if err != nil || got.assets != `C:\a b` || got.base != base.ROM1RU || !reflect.DeepEqual(got.mods, []string{"a", "b"}) ||
		got.modsDir != "D ü" || got.modFolder != "E/b" || !reflect.DeepEqual(got.modSettings, want) || !got.modsAcceptUnmarked || !got.traceRules || !got.check {
		t.Fatalf("parsed %+v (%v)", got, err)
	}
	values[launchset.Mods.Key] = nil
	if args := build(); !reflect.DeepEqual(args, []string{"-assets", `C:\a b`, "-base", base.ROM1RU, "-check"}) {
		t.Fatalf("without mods: %q", args)
	}
}

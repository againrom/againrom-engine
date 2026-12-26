package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/ini"
	"againrom/pkg/launch"
)

func TestCursorInWindowSettingRoundTrips(t *testing.T) {
	st, ok := launch.ByKey("cursor-in-window")
	if !ok || st.Default != "false" {
		t.Fatal("cursor-in-window must be a launch setting, off by default")
	}
	a := rigWithLanguage(t, "english").app()
	if a.s.option(st) != "false" {
		t.Fatal("cursor confinement defaults on")
	}
	onTab(a, 0)
	do(t, a, action{kind: viewOf(st.Key).act})
	f := mustParse(t, "")
	a.s.store(f)
	f, problems := ini.Parse(f.Bytes())
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	s := loadSettings(f)
	if s.option(st) != "true" {
		t.Fatal("cursor confinement did not survive the settings file")
	}
	args, err := s.launchArgs(gameLaunch{Root: "root"})
	if err != nil || !reflect.DeepEqual(args, []string{"-assets", "root", "-cursor-in-window"}) {
		t.Fatalf("launch arguments %q, %v", args, err)
	}
}

// The same edits give the same settings file through the pages as set directly on
// the stored settings.
func TestEditsThroughTheSettingsViewSaveTheSameFile(t *testing.T) {
	const start = "; hello\n[starter]\nlast-base = en\nfuture = 1\n[bases]\nen = {root}\n[base-games]\nen = rom1\n"
	r := newRig(t, start)
	a := r.app()
	enter := func(id fieldID, text string) {
		typeInto(t, a, id, text)
		a.enter()
	}
	onTab(a, 0)
	do(t, a, action{kind: aSound})
	enter(fVolume, "42")
	do(t, a, action{kind: aMovies})
	do(t, a, action{kind: aVideo})
	do(t, a, action{kind: aMarkers})
	enter(fSaves, "sv")
	onTab(a, 1)
	enter(fMission, "7")
	do(t, a, action{kind: aPicker})
	do(t, a, action{kind: aChicken})
	do(t, a, action{kind: aSkill})
	do(t, a, action{kind: aSkill})
	enter(fExtra, "-x")
	onTab(a, 2)
	do(t, a, action{kind: aCloseOnPlay})
	enter(fAgainrom, "g.exe")
	do(t, a, action{kind: aAcceptUnmarked})
	if a.statusBad {
		t.Fatalf("status %q", a.status)
	}
	got, err := os.ReadFile(r.ini)
	if err != nil {
		t.Fatal(err)
	}

	f, _ := ini.Parse([]byte(strings.ReplaceAll(start, "{root}", r.root)))
	s := loadSettings(f)
	s.Sound, s.Volume, s.Movies, s.Video, s.Markers = soundOn, "42", false, video4x, true
	s.Saves, s.Mission, s.Picker, s.Chicken = "sv", "7", true, true
	s.Skill, s.Extra, s.CloseOnPlay, s.Againrom, s.AcceptUnmarked = "axe", "-x", true, "g.exe", true
	s.store(f)
	if string(got) != string(f.Bytes()) {
		t.Fatalf("saved file differs\n got:\n%s\nwant:\n%s", got, f.Bytes())
	}
}

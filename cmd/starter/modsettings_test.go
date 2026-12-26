package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/installinfo"
)

const panelSettings = `[skill_cap]
label   = { en = "Skill cap", ru = "Предел навыка" }
type    = "int"
default = 150
min     = 100
max     = 150

[cloaks]
label   = "Cloaks for mages"
type    = "bool"
default = false

[mood]
label   = { en = "Mood" }
type    = "choice"
choices = ["calm", "grim", "wild"]
default = "calm"
`

// panelRig is a starter folder with one base, the mod skill-cap enabled and the
// page of its settings shown.
func panelRig(t *testing.T, extraIni string) (*rig, *app) {
	t.Helper()
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n[mods]\nenabled = skill-cap\n"+extraIni)
	mods := filepath.Join(r.dir, "mods")
	writeModFolder(t, mods, "skill-cap", goodMod("skill-cap"))
	if err := os.WriteFile(filepath.Join(mods, "skill-cap", "settings.toml"), []byte(panelSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	return r, panel(r.app())
}

// panel shows the settings of the first mod of the list.
func panel(a *app) *app {
	a.setUp(0)
	a.layout()
	return a
}

func texts(a *app) []string {
	var out []string
	for _, it := range a.layout() {
		out = append(out, it.text)
	}
	return out
}

func containsText(a *app, want string) bool {
	for _, s := range texts(a) {
		if s == want {
			return true
		}
	}
	return false
}

func TestThePanelShowsTheEnabledModsKnobsWithTheirLabels(t *testing.T) {
	_, a := panelRig(t, "")
	for _, want := range []string{"T skill-cap 1.0", "Skill cap (100..150)", "150", "Cloaks for mages", "off", "Mood", "calm", "all defaults"} {
		if !containsText(a, want) {
			t.Errorf("the panel lacks %q; it shows %q", want, texts(a))
		}
	}
}

func TestThePanelReadsTheBasesLanguage(t *testing.T) {
	r, a := panelRig(t, "")
	if a.lang() != "en" {
		t.Fatalf("lang %q", a.lang())
	}
	r.fakes.validRoots[r.root] = installinfo.Info{Language: "russian"}
	a2 := panel(r.app())
	if a2.lang() != "ru" || !containsText(a2, "Предел навыка (100..150)") {
		t.Fatalf("lang %q; the panel shows %q", a2.lang(), texts(a2))
	}
	// A mod with no Russian label falls back to its English one.
	if !containsText(a2, "Mood") {
		t.Fatalf("no English fallback: %q", texts(a2))
	}
}

func TestEditedSettingsGoToPlayAndCheck(t *testing.T) {
	r, a := panelRig(t, "")
	typeInto(t, a, fSetting0, "120")
	do(t, a, action{aSettingCycle, 1})
	do(t, a, action{aSettingCycle, 2})
	a.play()
	want := []string{filepath.Join(r.dir, "againrom.exe"), "-assets", r.root, "-mods", "skill-cap", "-mods-dir", filepath.Join(r.dir, "mods"),
		"-mod-setting", "skill-cap.skill_cap=120", "-mod-setting", "skill-cap.cloaks=true", "-mod-setting", "skill-cap.mood=grim"}
	if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
		t.Fatalf("started %q\nwant    %q (status %q)", r.fakes.started, want, a.status)
	}
	a.check()
	if len(r.fakes.ran) == 0 || !reflect.DeepEqual(r.fakes.ran[len(r.fakes.ran)-1], append(want, "-check")) {
		t.Fatalf("check ran %q", r.fakes.ran)
	}
}

func TestAChoiceStepsThroughItsChoicesAndWraps(t *testing.T) {
	_, a := panelRig(t, "")
	var seen []string
	for i := 0; i < 4; i++ {
		do(t, a, action{aSettingCycle, 2})
		v, _ := a.s.modValue("skill-cap", "mood")
		seen = append(seen, v)
	}
	if !reflect.DeepEqual(seen, []string{"grim", "wild", "calm", "grim"}) {
		t.Fatalf("%v", seen)
	}
}

func TestARefusedValueStopsPlayAndCheckNamingTheModAndSetting(t *testing.T) {
	r, a := panelRig(t, "[mod.skill-cap]\nskill_cap = 99\n")
	const why = `mod "skill-cap" setting skill_cap: 99 is outside 100..150`
	if !strings.Contains(strings.Join(texts(a), " "), "99 is outside 100..150") {
		t.Fatalf("the page does not show the refusal: %q", texts(a))
	}
	a.play()
	if !a.statusBad || !strings.Contains(a.status, why) || len(r.fakes.started) != 0 {
		t.Fatalf("status %q started %q", a.status, r.fakes.started)
	}
	a.check()
	if !a.statusBad || !strings.Contains(a.status, "outside 100..150") || len(r.fakes.ran) != 1 {
		t.Fatalf("status %q ran %q", a.status, r.fakes.ran)
	}
	a.escape()
	// An empty box means the default applies, so nothing is passed.
	typeInto(t, a, fSetting0, "")
	a.enter()
	a.play()
	if len(r.fakes.started) != 1 || strings.Contains(strings.Join(r.fakes.started[0], " "), "-mod-setting") {
		t.Fatalf("an empty value was passed on: %q (status %q)", r.fakes.started, a.status)
	}
}

func TestSavedSettingsAreStoredInTheModsSectionAndReadBack(t *testing.T) {
	r, a := panelRig(t, "[mod.other]\nkept = yes\n")
	typeInto(t, a, fSetting0, "125")
	do(t, a, action{aSettingCycle, 1})
	data, err := os.ReadFile(r.ini)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{"[mod.skill-cap]\nskill_cap = 125\ncloaks = true\n", "[mod.other]\nkept = yes\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the ini lacks %q:\n%s", want, got)
		}
	}
	b := panel(r.app())
	if v, _ := b.s.modValue("skill-cap", "skill_cap"); v != "125" {
		t.Fatalf("read back %q", v)
	}
	if !containsText(b, "125") {
		t.Fatalf("the panel does not show the stored value: %q", texts(b))
	}
	// The second click on the defaults forgets the mod's values.
	do(t, b, action{kind: aSettingReset})
	if _, ok := b.s.modValue("skill-cap", "skill_cap"); !ok || !containsText(b, caption("en", cSure)) {
		t.Fatalf("one click reset the values; the page shows %q", texts(b))
	}
	do(t, b, action{kind: aSettingReset})
	if _, ok := b.s.modValue("skill-cap", "skill_cap"); ok || !containsText(b, "150") {
		t.Fatal("Defaults kept a stored value")
	}
	data, _ = os.ReadFile(r.ini)
	if strings.Contains(string(data), "skill_cap") || !strings.Contains(string(data), "kept = yes") {
		t.Fatalf("after Defaults:\n%s", data)
	}
}

func TestAStoredKeyTheModNoLongerDeclaresIsNotPassed(t *testing.T) {
	r, a := panelRig(t, "[mod.skill-cap]\nretired = 3\nskill_cap = 140\n")
	a.play()
	want := []string{filepath.Join(r.dir, "againrom.exe"), "-assets", r.root, "-mods", "skill-cap", "-mods-dir", filepath.Join(r.dir, "mods"),
		"-mod-setting", "skill-cap.skill_cap=140"}
	if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
		t.Fatalf("started %q (status %q)", r.fakes.started, a.status)
	}
}

func TestSettingsOfAModThatIsNotEnabledAreShownButNotPassed(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n[mod.skill-cap]\nskill_cap = 110\n")
	mods := filepath.Join(r.dir, "mods")
	writeModFolder(t, mods, "skill-cap", goodMod("skill-cap"))
	os.WriteFile(filepath.Join(mods, "skill-cap", "settings.toml"), []byte(panelSettings), 0o644)
	a := r.app()
	if do(t, a, action{aSetUp, 0}); !containsText(a, "110") {
		t.Fatalf("panel %q", texts(a))
	}
	a.play()
	if len(r.fakes.started) != 1 || slices.ContainsFunc(r.fakes.started[0], func(arg string) bool { return strings.HasPrefix(arg, "-mod") }) {
		t.Fatalf("started %q", r.fakes.started)
	}
}

func TestABrokenSettingsFileIsShownAndRefusesTheLaunch(t *testing.T) {
	r, a := panelRig(t, "")
	os.WriteFile(filepath.Join(r.dir, "mods", "skill-cap", "settings.toml"), []byte("[a]\ntype = \"int\"\n"), 0o644)
	a.rescan()
	found := false
	for _, s := range texts(a) {
		found = found || strings.HasPrefix(s, "settings.toml: ")
	}
	if !found {
		t.Fatalf("panel %q", texts(a))
	}
	a.play()
	if !a.statusBad || !strings.Contains(a.status, "module skill-cap:") || len(r.fakes.started) != 0 {
		t.Fatalf("status %q", a.status)
	}
}

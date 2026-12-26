package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/installinfo"
	"againrom/pkg/mod"
)

// manySettings declares twelve settings, four of each type, more than the page
// has rows for.
const manySettings = `[gold]
label = { en = "Gold", ru = "Золото" }
type = "int"
default = 100
min = 0
max = 1000

[hard]
label = { en = "Hard fights", ru = "Тяжелые бои" }
type = "bool"
default = false

[mood]
label = { en = "Mood", ru = "Настроение" }
type = "choice"
choices = ["calm", "grim", "wild"]
default = "calm"

[speed]
label = { en = "Speed", ru = "Скорость" }
type = "int"
default = 5
min = 1
max = 10

[fog]
label = { en = "Fog", ru = "Туман" }
type = "bool"
default = true

[weather]
label = { en = "Weather", ru = "Погода" }
type = "choice"
choices = ["clear", "rain", "snow"]
default = "clear"

[lives]
label = { en = "Lives", ru = "Жизни" }
type = "int"
default = 3
min = 1
max = 9

[night]
label = { en = "Night", ru = "Ночь" }
type = "bool"
default = false

[music]
label = { en = "Music", ru = "Музыка" }
type = "choice"
choices = ["a", "b"]
default = "a"

[damage]
label = { en = "Damage", ru = "Урон" }
type = "int"
default = 0
min = -50
max = 50

[heal]
label = "Healing"
type = "bool"
default = true

[tier]
label = { en = "Tier" }
type = "choice"
choices = ["low", "mid", "high"]
default = "mid"
`

// manyRig is a starter folder with one base described by info and the mod
// "many" enabled, which declares manySettings, on the page of its settings.
func manyRig(t *testing.T, info installinfo.Info, extraIni string) (*rig, *app) {
	t.Helper()
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n[mods]\nenabled = many\n"+extraIni)
	r.fakes.validRoots[r.root] = info
	mods := filepath.Join(r.dir, "mods")
	writeModFolder(t, mods, "many", goodMod("many"))
	if err := os.WriteFile(filepath.Join(mods, "many", "settings.toml"), []byte(manySettings), 0o644); err != nil {
		t.Fatal(err)
	}
	return r, panel(r.app())
}

func manyDecl(t *testing.T) []mod.Setting {
	t.Helper()
	decl, err := mod.ParseSettings([]byte(manySettings))
	if err != nil || len(decl) != 12 {
		t.Fatalf("%d settings, %v", len(decl), err)
	}
	return decl
}

func TestEverySettingOfAModIsReachableByTheWheel(t *testing.T) {
	decl := manyDecl(t)
	for _, tc := range []struct{ language, lang, top, end string }{
		{"english", "en", "1-8 of 12, the wheel scrolls", "5-12 of 12, the wheel scrolls"},
		{"russian", "ru", "1-8 из 12, листает колесо", "5-12 из 12, листает колесо"},
	} {
		_, a := manyRig(t, installinfo.Info{Language: tc.language}, "")
		seen := texts(a)
		if !containsText(a, tc.top) {
			t.Fatalf("%s: no window line %q in %q", tc.lang, tc.top, texts(a))
		}
		for range 4 {
			a.wheel(1)
			seen = append(seen, texts(a)...)
		}
		if a.wheel(50); !containsText(a, tc.end) {
			t.Fatalf("%s: no window line %q in %q", tc.lang, tc.end, texts(a))
		}
		for _, st := range decl {
			label := st.Label(tc.lang)
			if st.Kind == mod.KindInt {
				label = fmt.Sprintf("%s (%d..%d)", label, st.Min, st.Max)
			}
			if !slices.Contains(seen, label) {
				t.Errorf("%s: setting %s (%q) never came into view", tc.lang, st.Key, label)
			}
		}
		if a.wheel(-50); !containsText(a, tc.top) {
			t.Fatalf("%s: the page did not scroll back", tc.lang)
		}
	}
}

func TestEverySettingIsEditedStoredAndPassed(t *testing.T) {
	r, a := manyRig(t, installinfo.Info{Language: "english"}, "[mod.many]\nlives=4\n")
	// A field opened and left as it was stores nothing.
	do(t, a, action{aFocus, int(fSetting0)})
	a.enter()
	if data, _ := os.ReadFile(r.ini); strings.Contains(string(data), "gold") {
		t.Fatalf("a setting nobody changed was stored:\n%s", data)
	}
	typeInto(t, a, fSetting0, "150")
	for _, i := range []int{1, 2, 4, 5, 7} { // a click elsewhere takes the 150
		if i == 1 {
			a.enter()
		}
		do(t, a, action{aSettingCycle, i})
	}
	do(t, a, action{aUp, int(fSetting0) + 3})
	a.wheel(4)
	do(t, a, action{aSettingCycle, 8})
	do(t, a, action{aSettingCycle, 10})
	typeInto(t, a, fSetting0+9, "-12")
	a.enter()
	if _, ok := a.s.modValue("many", "tier"); ok {
		t.Fatal("an untouched setting got a stored value")
	}
	data, err := os.ReadFile(r.ini)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{"\nlives=4\n", "gold = 150\n", "hard = true\n", "mood = grim\n", "speed = 6\n", "fog = false\n",
		"weather = rain\n", "night = true\n", "music = b\n", "damage = -12\n", "heal = false\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("starter.ini lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "tier") || strings.Contains(got, "lives = 4") {
		t.Errorf("an untouched setting changed in starter.ini:\n%s", got)
	}
	a.play()
	want := []string{filepath.Join(r.dir, "againrom.exe"), "-assets", r.root, "-mods", "many", "-mods-dir", filepath.Join(r.dir, "mods")}
	for _, kv := range []string{"gold=150", "hard=true", "mood=grim", "speed=6", "fog=false", "weather=rain", "lives=4", "night=true", "music=b", "damage=-12", "heal=false"} {
		want = append(want, "-mod-setting", "many."+kv)
	}
	if len(r.fakes.started) != 1 || !reflect.DeepEqual(r.fakes.started[0], want) {
		t.Fatalf("started %q\nwant    %q (status %q)", r.fakes.started, want, a.status)
	}
	// The stored values read back into the page.
	b := panel(r.app())
	b.wheel(7)
	if !containsText(b, "-12") {
		t.Fatalf("the page does not show the stored value: %q", texts(b))
	}
}

// A value of the file the loader refuses is shown with the loader's words, and a
// step brings it back between its bounds.
func TestOutOfBoundsValuesAreRefusedWithTheLoadersWords(t *testing.T) {
	r, a := manyRig(t, installinfo.Info{Language: "english"}, "[mod.many]\ngold = 1001\nspeed = 1x\n")
	const words = "1001 is outside 0..1000"
	if !containsText(a, "Gold: "+words) {
		t.Fatalf("the page does not refuse 1001: %q", texts(a))
	}
	if _, err := mod.ResolveSettings("many", manyDecl(t), map[string]string{"gold": "1001"}); err == nil || !strings.HasSuffix(err.Error(), ": "+words) {
		t.Fatalf("the loader says %v", err)
	}
	a.play()
	if !a.statusBad || !strings.Contains(a.status, `mod "many" setting gold: `+words) || len(r.fakes.started) != 0 {
		t.Fatalf("status %q started %q", a.status, r.fakes.started)
	}
	a.escape()
	do(t, a, action{aUp, int(fSetting0)})
	if v, _ := a.s.modValue("many", "gold"); v != "1000" || !containsText(a, `Speed: "1x" is not an integer`) {
		t.Fatalf("up from 1001 gave %q; the page shows %q", v, texts(a))
	}
	do(t, a, action{aUp, int(fSetting0) + 3})
	if v, _ := a.s.modValue("many", "speed"); v != "6" {
		t.Fatalf("up from a non-integer gave %q, want the default 5 plus one", v)
	}
	for range 7 {
		do(t, a, action{aDown, int(fSetting0) + 3})
	}
	if v, _ := a.s.modValue("many", "speed"); v != "1" {
		t.Fatalf("down from 6 seven times gave %q, want the minimum 1", v)
	}
}

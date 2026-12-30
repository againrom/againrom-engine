package game

import (
	"image"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestReleaseModPortraitControls(t *testing.T) {
	entries := liveMod(t, `[mode]
scope = "hero"
type = "choice"
choices = ["manual", "range"]
default = "manual"
`, `def on_weapon(e):
    return None

title = tr("Weapon sets", "Комплекты оружия")

def gear(v):
    return ui.window(title,
        ui.row(ui.kit(1), ui.kit(2)),
        ui.cycle("mode", tr("Switching", "Смена"), [
            ("manual", tr("Manual", "Вручную")),
            ("range", tr("By distance", "По дальности")),
        ]))

ui.entry("portrait", title, gear, hero="fighter", icon="weapons", key=True, replaces=["mode"])
`)
	checkModPortraitControls(t, entries)
}

func checkModPortraitControls(t *testing.T, entries []mod.Entry) {
	t.Helper()
	f, a := startCombatExample(t, entries, nil)
	t.Cleanup(a.StopAudio)
	run, err := modrt.Load(entries, f.Archives.BaseID(), nil, modrt.Options{Report: func(s string) { t.Error(s) }})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetModScreens(nil, run.Views...); err != nil {
		t.Fatal(err)
	}
	mw := f.live
	id := mw.mission.ids[0]
	owner := run.Rules.Decision(rules.Weapon).Mod
	for range 24 {
		if err := a.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		minimapDismissNotices(t, a)
	}
	mw.view.ClearMissionTip()
	const bow = 0x8115
	for _, code := range []uint16{witnessSword, bow} {
		item := mapload.SourceConstructedItem(mapload.ItemInstanceFromCode(code, f.Table), f.Table)
		if !mw.world.CheatAddItem(id, sim.StackItem(item, 1)) {
			t.Fatal("cannot give weapon", code)
		}
	}
	mw.push()
	minimapDismissNotices(t, a)
	if err := a.HeadlessSelectEntity(uint32(id)); err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("hover", -1, -1); err != nil {
		t.Fatal(err)
	}
	click := func(name string) {
		t.Helper()
		x, y, err := a.HeadlessPortraitPoint(name)
		if err != nil {
			t.Fatal(err)
		}
		modPointer(t, a, x, y)
		if a.Screen() != ui.ScreenMap {
			t.Fatal("portrait left the map", a.Screen())
		}
		if err := a.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	mode := func(want int) {
		t.Helper()
		for _, o := range f.liveOptions(true, uint32(id)) {
			if o.Mod == owner && o.Key == "mode" {
				if o.Value != want {
					t.Fatalf("mode = %d, want %d", o.Value, want)
				}
				return
			}
		}
		t.Fatal("missing hero mode")
	}
	art := f.characterPaneCorners()
	if art == nil {
		t.Fatal("missing character pane art")
	}
	checkWeaponCorner(t, a, "portrait-closed", art.WeaponsClosed, 4)
	click("toggle")
	mode(0)
	checkWeaponCorner(t, a, "portrait-manual", art.WeaponsOpen, 0)
	click("weapon-")
	if r, ok := f.kitRow(owner, uint32(id), 2); !ok || !r.Pair.TwoHanded || r.Pair.Weapon == nil || r.ReserveNext[1] != nil {
		t.Fatal("expected a single wide bow icon without shield arrows")
	}
	if _, _, err := a.HeadlessPortraitPoint("shield+"); err == nil {
		t.Fatal("two-handed reserve offered shield arrows")
	}
	click("mode+")
	mode(1)
	checkWeaponCorner(t, a, "portrait-automatic", art.WeaponsOpen, 0)
	click("mode-")
	mode(0)
	click("second-icons")
	sets := func() [2]sim.HandSetView {
		defer mw.bindHandRule()()
		return mw.world.HandSets(id)
	}
	if second := sets()[1]; !second.Worn || second.Weapon.Code != bow {
		t.Fatal("reserve click did not equip the chosen bow", second)
	}
	click("reverse")
	if first := sets()[0]; !first.Worn || first.Weapon.Code != bow {
		t.Fatal("renumbering changed the equipped pair", first)
	}
	click("toggle")
	if _, _, err := a.HeadlessPortraitPoint("mode+"); err == nil {
		t.Fatal("corner did not close the panel")
	}
}

func checkWeaponCorner(t *testing.T, a *ui.App, name string, icon image.Image, top int) {
	t.Helper()
	pane, _, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartCharacterPane})
	if err != nil || icon == nil {
		t.Fatal("missing character pane or corner art", name, err)
	}
	opaque := 0
	for y := range min(icon.Bounds().Dy(), 36-top) {
		for x := range min(icon.Bounds().Dx(), 28) {
			r, g, b, alpha := icon.At(x, y).RGBA()
			if alpha != 0xffff {
				continue
			}
			opaque++
			got := pane.RGBAAt(x+16, y+top)
			if got.R != uint8(r>>8) || got.G != uint8(g>>8) || got.B != uint8(b>>8) {
				t.Fatalf("%s: wrong image in the book corner at %d,%d", name, x, y)
			}
		}
	}
	if opaque < 20 {
		t.Fatalf("%s: only %d opaque corner pixels", name, opaque)
	}
	if dir := launchRenderDir(t); dir != "" {
		screen, _, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartScreen})
		if err != nil {
			t.Fatal(err)
		}
		launchWritePNG(t, dir, name+".png", screen)
		launchWritePNG(t, dir, name+"-pane.png", pane)
	}
}

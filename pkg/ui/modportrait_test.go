package ui

import (
	"errors"
	"image"
	"testing"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

func TestPortraitReplacesOnlyTheNamedHeroSettings(t *testing.T) {
	a, v, _ := atOnMap(t)
	f := a.flow
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) {
		return 1, modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: sbUnitID}}
	})
	options := []LiveOption{
		{Mod: "orders", Key: "stance", Label: "Stance"},
		{Mod: "orders", Key: "follow", Label: "Follow"},
		{Mod: "other", Key: "stance", Label: "Stance"},
	}
	var reset [3]bool
	for i := range options {
		options[i].Boolean, options[i].Value = true, 1
		options[i].Set = func(n int) {
			reset[i] = n == 0
		}
	}
	f.gameOptions.Live = func(hero bool, id uint32) []LiveOption {
		if !hero || id != sbUnitID {
			return nil
		}
		return options
	}
	panel := modui.Entry{Mod: "orders", Place: "portrait", Caption: "Orders", Hero: "fighter", Replaces: []string{"stance"}}
	shared := modui.Entry{Place: "hero", Hero: "any", Live: true}
	if err := a.SetModScreens(nil, panel, shared); err != nil {
		t.Fatal(err)
	}
	if len(f.placeEntries("hero")) != 1 {
		t.Fatal("the shared hero page disappeared")
	}
	f.openModScreen(1, ScreenMap, 0)
	rows := f.modPage().rows(a)
	if len(rows) != 4 || rows[0].kind != settingsCheck || rows[1].kind != settingsCheck {
		t.Fatal("expected two checks, reset and close")
	}
	rows[2].commit()
	if reset != [3]bool{false, true, true} || options[0].Key != "stance" || options[0].Mod != "orders" {
		t.Fatal("the shared page changed a hidden setting or its source rows", reset)
	}
	f.closeModScreen()
	options = options[:1]
	if len(f.placeEntries("hero")) != 0 {
		t.Fatal("the empty page still has a hero button")
	}
}

func TestPortraitPageWithoutEquipment(t *testing.T) {
	a := spellbookTestApp(t)
	a.deviceScale = 1.5
	a.Layout(3440, 1440)
	v := a.flow.viewer
	v.SetEntities(sbEntities())
	v.SelectAlone(sbUnitID)
	v.SetInventorySubject(InventorySubject{ID: sbUnitID, Figure: image.NewRGBA(image.Rect(0, 0, 160, 240))})

	snapshot := modui.Snapshot{HasHero: true, Hero: rules.Unit{ID: sbUnitID}, Live: []int32{0}}
	v.SetModSnapshot(func(uint32, bool) (uint64, modui.Snapshot) { return 1, snapshot })
	pending := 0
	a.flow.gameOptions.Live = func(hero bool, id uint32) []LiveOption {
		if !hero || id != sbUnitID {
			return nil
		}
		return []LiveOption{{Mod: "orders", Key: "stance", Pending: pending != 0, Value: pending, Set: func(n int) { pending = n }}}
	}
	orders := modui.Entry{Mod: "orders", Name: "orders", Place: "portrait", Caption: "Orders", Hero: "fighter", Icon: "book", Key: true}
	orders.Fill = func(view modui.View) (modui.Row, error) {
		rows := []modui.Row{{Kind: "cycle", ID: "stance", Label: "Stance", Cycle: []int{0, 2}, Labels: []string{"Wait", "Guard"}}}
		if view.Live[0] == 2 {
			rows = append(rows, modui.Row{Kind: "button", Label: "Done", ID: "done"})
		}
		return modui.Row{Kind: "window", Label: "Orders", Children: rows}, nil
	}
	orders.Press = func(view modui.View, button modui.Row, _ int) (modui.Row, error) {
		if view.Hero.ID != sbUnitID || button.ID != "done" {
			t.Fatalf("wrong selection or action: %d %q", view.Hero.ID, button.ID)
		}
		return modui.Row{Children: []modui.Row{{Kind: "close"}}}, nil
	}
	other := modui.Entry{Mod: "journal", Name: "notes", Place: "hero", Caption: "Notes"}
	if err := a.SetModScreens(nil, orders, other); err != nil {
		t.Fatal(err)
	}
	a.step(appInput{}, a.headlessAt())
	if len(a.modButtons(v).Controls) != 1 {
		t.Fatal("expected a separate hero button")
	}
	portraitClick(t, a, "toggle")
	if !v.modOverlay.portrait.open || len(a.modButtons(v).Controls) != 0 || v.modOverlay.portrait.box.Dy() > 80 {
		t.Fatalf("single row open=%t box=%v remaining buttons=%d", v.modOverlay.portrait.open, v.modOverlay.portrait.box, len(a.modButtons(v).Controls))
	}
	portraitClick(t, a, "stance+")
	if pending != 2 || snapshot.Live[0] != 0 {
		t.Fatal("the preview should leave the simulation snapshot alone")
	}
	portraitClick(t, a, "done")
	if v.modOverlay.portrait.open || v.held || len(a.modButtons(v).Controls) != 1 {
		t.Fatal("close did not restore the map controls")
	}
	a.step(appInput{modKey: a.flow.modUI.screens[0].pageKey()}, a.headlessAt())
	if !v.modOverlay.portrait.open || a.Screen() != ScreenMap {
		t.Fatal("shortcut did not reopen the portrait panel")
	}
	v.sel = selection{sbUnitID, sbOtherID}
	a.step(appInput{}, a.headlessAt())
	if v.modOverlay.portrait.open {
		t.Fatal("group selection kept a hero page open")
	}
}

func portraitClick(t *testing.T, a *App, name string) {
	t.Helper()
	x, y, err := a.HeadlessPortraitPoint(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"hover", "press", "release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPortraitEntriesShareTheCornerAndRecoverAfterAnError(t *testing.T) {
	a := spellbookTestApp(t)
	a.Layout(640, 480)
	v := a.flow.viewer
	v.SetEntities([]MapEntity{{ID: 0, Life: LifeAlive}})
	v.SelectAlone(0)
	v.SetInventorySubject(InventorySubject{ID: 0, Figure: image.NewRGBA(image.Rect(0, 0, 160, 240))})
	v.SetQuests("Tasks", []string{"Meet the guard"})
	v.SetModSnapshot(func(id uint32, bound bool) (uint64, modui.Snapshot) {
		return 1, modui.Snapshot{HasHero: bound, Hero: rules.Unit{ID: id}}
	})
	first := modui.Entry{Place: "portrait", Hero: "fighter", Caption: "Health", Mod: "vitals", Name: "first", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{Kind: "window", Label: "Health", Children: []modui.Row{{Kind: "text", Label: "Waiting"}}}, nil
	}}
	broken := modui.Entry{Place: "portrait", Hero: "fighter", Caption: "Missing", Mod: "another", Name: "second", Fill: func(modui.View) (modui.Row, error) {
		return modui.Row{}, errors.New("missing data")
	}}
	if err := a.SetModScreens(nil, first, broken); err != nil {
		t.Fatal(err)
	}
	a.step(appInput{}, a.headlessAt())
	if !v.questsShown() {
		t.Fatal("missing quest card")
	}
	portraitClick(t, a, "toggle")
	if pic, at, ok := v.portraitPresent(); !ok || pic == nil || at.X < 0 || at.Y < 0 {
		t.Fatal("quest card hid the portrait panel", at)
	}
	portraitClick(t, a, "page+")
	if v.modPortrait().open {
		t.Fatal("failed page still open")
	}
	portraitClick(t, a, "toggle")
	if p := v.modPortrait(); p == nil || !p.open || p.entry().Mod != "vitals" {
		t.Fatal("a broken mod made the working one unreachable")
	}
	a.step(appInput{Escape: true}, a.headlessAt())
	if a.Screen() != ScreenMap || v.modPortrait().open {
		t.Fatal("Escape should only close the portrait")
	}
}

func TestPortraitCyclePreservesANonPresetChoice(t *testing.T) {
	value := -1
	o := LiveOption{Value: 1, Choices: []string{"First", "Middle", "Last"}, Set: func(n int) { value = n }}
	r := modui.Row{Cycle: []int{0, 2}, Labels: []string{"A", "C"}}
	label, step := portraitChoice(&Viewer{}, o, r)
	if label != "Middle" || value != -1 {
		t.Fatal(label, value)
	}
	step(-1)
	if value != 2 {
		t.Fatal(value)
	}
	step(1)
	if value != 0 {
		t.Fatal(value)
	}
}

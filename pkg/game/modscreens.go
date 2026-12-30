package game

import (
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func (mw *mapWorld) modSnapshot(id uint32, one bool) (uint64, modui.Snapshot) {
	w, units := mw.world, mw.scriptUnits()
	snap := modui.Snapshot{Gold: w.Balance(mw.localSlot), Kills: w.PlayerTally(mw.localSlot).Monsters, Units: units, Mission: units.Mission()}
	if one {
		k := mw.managedMember(sim.EntityID(id))
		if e, ok := w.Entity(sim.EntityID(id)); ok && k >= 0 && mw.showsHero(e) {
			snap.Hero = rules.Unit{ID: id, HP: e.HP, MaxHP: e.MaxHP, Mana: e.Mana}
			snap.HasHero, snap.Mage = true, mw.mission.party[k].Mage
			snap.Gear = mw.heroGear(e, k)
			unbind := mw.bindHandRule()
			snap.Sets = w.HandSetFacts(sim.EntityID(id))
			unbind()
		}
	}
	if n := len(w.Rules().LiveFields()); n > 0 {
		snap.Live = make([]int32, n)
		for i := range snap.Live {
			snap.Live[i] = w.LiveValue(sim.EntityID(snap.Hero.ID), int32(i))
		}
	}
	return w.Tick(), snap
}

// showsHero reports that windows show e as a hero of this player.
func (mw *mapWorld) showsHero(e sim.Entity) bool {
	return !e.Dead() && e.Owner == mw.localSlot && sim.InPersistBand(e.TypeID)
}

var baseMenuActions = []struct {
	screen        mod.Screen
	menu, confirm string
	enabled       func(rules.Rules) bool
}{
	{mod.Screen{Key: "abandon", Kind: mod.ActionAbandon, Game: true}, "mission.abandon", "mission.abandon.confirm", rules.Rules.Abandon},
}

// ModScreens converts base and mod menu data to the presentation form.
// Base actions read the rules and engine words; registration resolves replacements.
// No save, hash or simulation state reads these screens.
func ModScreens(d mod.ScreenData, r rules.Rules, book words.Book) []ui.ModScreen {
	screens := append([]mod.Screen(nil), d.Screens...)
	for _, row := range baseMenuActions {
		if row.enabled(r) {
			s := row.screen
			s.MenuLabel, s.Title = book.Text(row.menu), book.Text(row.confirm)
			screens = append(screens, s)
		}
	}
	out := make([]ui.ModScreen, 0, len(screens))
	for _, s := range screens {
		kind := ui.ModScreenInfo
		switch s.Kind {
		case mod.ScreenList:
			kind = ui.ModScreenList
		case mod.ScreenTable:
			kind = ui.ModScreenTable
		case mod.ActionAbandon:
			kind = ui.ModActionAbandon
		case mod.ActionRestart:
			kind = ui.ModActionRestart
		}
		out = append(out, ui.ModScreen{
			Mod: s.Mod, Key: s.Key, Kind: kind,
			Title: s.Title, MenuLabel: s.MenuLabel,
			Main: s.Main, Game: s.Game,
			Paragraphs: s.Paragraphs, Items: s.Items, Rows: s.Rows,
		})
	}
	return out
}

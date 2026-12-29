package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

func (mw *mapWorld) modSnapshot(id uint32, one bool) (uint64, modui.Snapshot) {
	w := mw.world
	snap := modui.Snapshot{Gold: w.Balance(mw.localSlot), Kills: w.PlayerTally(mw.localSlot).Monsters}
	if one {
		k := mw.managedMember(sim.EntityID(id))
		if e, ok := w.Entity(sim.EntityID(id)); ok && k >= 0 && !e.Dead() && e.Owner == mw.localSlot && sim.InPersistBand(e.TypeID) {
			snap.Hero = rules.Unit{ID: id, HP: e.HP, MaxHP: e.MaxHP, Mana: e.Mana}
			snap.HasHero, snap.Mage = true, mw.mission.party[k].Mage
			snap.Gear = mw.heroGear(e, k)
			member := mw.mission.party[k]
			h := data.Hero{Body: e.NativeBasis.Body, Reaction: e.Reaction, Mind: e.Mind, Spirit: e.Spirit, Skill: e.TrainedSkills(mw.skillBonus[e.ID])}
			if !e.NativeBasis.BodyKnown {
				h.Body = member.Hero.Body
			}
			src := e.SourceNow()
			var source data.HumanState
			if src.Class == 2 {
				source = mapload.SourceHumanState(src, e.ActorLoad.Accumulator)
			}
			setRatings(&snap, w.Rules(), mw.skillRaiseWords().Engine, member, h, e.MaxMana, source, src.Class == 2)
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

func setRatings(s *modui.Snapshot, r rules.Rules, book words.Book, m mapload.PartyMember, h data.Hero, maxMana int32, source data.HumanState, stored bool) {
	s.MaxMana = maxMana
	female := m.Profile.Female
	own := [4]int32{m.Hero.Body, m.Hero.Reaction, m.Hero.Mind, m.Hero.Spirit}
	values := [4]int32{h.Body, h.Reaction, h.Mind, h.Spirit}
	if stored {
		female = rules.FemaleHeroTypeID(int32(source.TypeID))
		values = [4]int32{source.Body, source.Reaction, source.Mind, source.Spirit}
	}
	caps := r.StatCapBase(s.Mage, female)
	for i, id := range mod.AdjustStats {
		bonus := values[i] - own[i]
		if stored {
			bonus = source.Modifier.StatCap[i]
		}
		s.Stats[i] = modui.Rating{ID: id, Name: book.Text("mods.room." + id), Value: values[i], Limit: caps[i] + bonus}
	}
	class := 0
	if s.Mage {
		class = 1
	}
	for i, pair := range mod.AdjustSkills {
		id := pair[class]
		level := h.Skill[i+1]
		if stored {
			level = int32(int16(source.Base.Skill[i+1]))
		}
		s.Skills[i] = modui.Rating{ID: id, Name: book.Text("load.mods.skill." + id), Value: level, Limit: r.SkillCap(), Price: int32(schoolPrice(level))}
	}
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

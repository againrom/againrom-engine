package game

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestReleaseKillExperienceExampleInTheFirstMission(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"killxp"})
	if err != nil {
		t.Fatal(err)
	}
	start := func(t *testing.T, trace func(string)) (*FrontEnd, *ui.App) {
		return startCombatExample(t, entries, trace)
	}

	f, _ := start(t, nil)
	live := f.live
	hero := releaseEntity(t, live, live.mission.ids[0])
	second := f.Archives.Game() == base.GameROM2
	targets := make(map[int32]sim.Entity)
	var types []int32
	for _, e := range live.world.Entities() {
		if e.Owner == hero.Owner {
			continue
		}
		reason := ""
		switch {
		case e.Owner == 0:
			reason = "unowned units give no kill award"
		case second && e.SuppressRewards:
			reason = "rewards disabled for this unit"
		case e.OffMap || !e.Alive():
			reason = "absent or already fallen"
		case e.Undying:
			reason = "the mission keeps this unit alive"
		}
		if reason != "" {
			t.Logf("%s type %d unit %d: %s", live.shownName(e.ID), e.TypeID, e.ID, reason)
			continue
		}
		if second && e.Domain == sim.DomainAir {
			t.Fatalf("%s type %d unit %d needs a ranged attack", live.shownName(e.ID), e.TypeID, e.ID)
		}
		old, found := targets[e.TypeID]
		if !found {
			types = append(types, e.TypeID)
		}
		if !found || e.HP < old.HP {
			targets[e.TypeID] = e
		}
	}
	if len(types) == 0 {
		t.Fatal("mission 10 has no paying enemy")
	}
	if second {
		t.Log("No flyer in mission 10 pays a reward. No bow is needed.")
	}
	for i, typ := range append(types, types[0]) {
		capped := i == len(types)
		target := targets[typ]
		name := fmt.Sprintf("%d %s", typ, live.shownName(target.ID))
		if capped {
			name += " at skill limit"
		}
		t.Run(name, func(t *testing.T) {
			var kill string
			var paid []string
			match := fmt.Sprintf("on_kill attacker %d target %d ", hero.ID, target.ID)
			f, app := start(t, func(s string) {
				if strings.Contains(s, match) {
					kill = s
				}
				if strings.Contains(s, fmt.Sprintf("killxp on_kill payment receiver %d ", hero.ID)) {
					paid = append(paid, s)
				}
			})
			foe := releaseEntity(t, f.live, target.ID)
			if foe.TypeID != typ {
				t.Fatalf("unit %d changed type to %d", foe.ID, foe.TypeID)
			}
			fightForKillExperience(t, f, app, foe, capped, &kill, &paid)
		})
	}
}

func fightForKillExperience(t *testing.T, f *FrontEnd, app *ui.App, foe sim.Entity, capped bool, kill *string, paid *[]string) {
	t.Helper()
	live := f.live
	w, id := live.world, live.mission.ids[0]
	second := f.Archives.Game() == base.GameROM2
	step := func() {
		t.Helper()
		if err := stepConsumableApp(app); err != nil {
			t.Fatal(err)
		}
	}
	if foe.HP > 1 {
		live.pending = append(live.pending, sim.Damage(foe.ID, foe.HP-1))
		step()
		foe = releaseEntity(t, live, foe.ID)
		if foe.HP != 1 {
			t.Fatalf("preparation left %d health", foe.HP)
		}
	}
	h := releaseEntity(t, live, id)
	slot := h.XPSlot
	if slot == 0 || int(slot) >= len(h.SkillXP) {
		t.Fatalf("no weapon skill for hero %d", id)
	}
	levels := h.TrainedSkills(live.skillBonus[id])
	r := w.Rules()
	if capped {
		levels[slot] = r.SkillCap()
		if !w.SetNativeTraining(id, sim.NativeTraining{Present: true, Levels: levels}) {
			t.Fatal("cannot set training at the limit")
		}
		live.recomputeDerived(id)
	}
	if err := w.HeadlessPlace(id, foe.X-1, foe.Y); err != nil {
		t.Fatal(err)
	}
	for i := range live.fog.visible {
		live.fog.visible[i], live.fog.explored[i] = 1, 1
	}
	live.push()
	live.view.ClearMissionTip()
	inspectionCentre(live, int(foe.X), int(foe.Y))
	live.stopped = true
	clickMissionAttack(t, app, live, id, foe)
	live.stopped = false
	if cmd := live.pending[0]; cmd.Entity != id || sim.EntityID(cmd.X) != foe.ID {
		t.Fatalf("attack on the wrong unit: %+v", cmd)
	}

	// Each fresh hero has no repeated kills.
	value := int32(float64(foe.ExperienceValue()) * (float64(h.Mind)/30 + 0.25))
	if second && slot != 5 && int32(slot) != h.MainSkill {
		value = (value + 7) / 8
	}
	want := h.SkillXP
	var gain int32
	if !capped {
		level := levels[slot]
		gain = min(max(value, 1), r.SkillXP(level+1)-r.SkillXP(level))
		want[slot] += gain
	}
	for range 6000 {
		step()
		if app.Screen() == ui.ScreenCutscene {
			name := live.shownName(foe.ID)
			if err := app.HeadlessCutsceneStep("key"); err != nil {
				t.Fatal(err)
			}
			if err := app.HeadlessCutsceneStep(""); err != nil {
				t.Fatal(err)
			}
			if f.live != live || w.Outcome() != sim.OutcomeUndecided {
				if second && foe.TypeID == 24 && foe.ID == 16 && *kill == "" {
					t.Logf("%s type %d unit %d: meeting him starts a film and ends the mission", name, foe.TypeID, foe.ID)
					return
				}
				t.Fatalf("unexpected mission end after meeting %s, screen %s", name, app.Screen())
			}
			if app.Screen() != ui.ScreenMap {
				t.Fatalf("after meeting %s, screen %s", name, app.Screen())
			}
		}
		now := releaseEntity(t, live, id)
		if now.HP < now.MaxHP {
			if err := w.HeadlessHeal(id); err != nil {
				t.Fatal(err)
			}
		}
		var labels []string
		for _, n := range live.view.DamageNumeralStates() {
			if n.Victim == uint32(id) && n.Words != "" {
				labels = append(labels, n.Words)
			}
		}
		if *kill == "" {
			if now.SkillXP != h.SkillXP || len(labels) != 0 {
				t.Fatalf("before kill: XP %v, labels %v", now.SkillXP, labels)
			}
			continue
		}
		var words []string
		if !capped {
			words = []string{fmt.Sprintf("+%d XP", gain)}
		}
		payment := fmt.Sprintf("killxp on_kill payment receiver %d skill %d asked %d paid %d", id, slot, max(value, 1), gain)
		if len(*paid) != len(words) || !capped && !strings.Contains((*paid)[0], payment) {
			t.Fatalf("paid trace %v, gain %d", *paid, gain)
		}
		if !strings.Contains(*kill, fmt.Sprintf(" value %d ", value)) {
			t.Fatalf("expected enemy value %d in %s", value, *kill)
		}
		if now.SkillXP != want || !slices.Equal(labels, words) || strings.Contains(*kill, "skill at its limit") != capped {
			t.Fatalf("XP %v want %v, labels %v want %v, %s", now.SkillXP, want, labels, words, *kill)
		}
		return
	}
	last, _ := w.Entity(foe.ID)
	t.Fatalf("no kill award for unit %d, health %d", foe.ID, last.HP)
}

func combatExampleFront(t *testing.T, entries []mod.Entry, trace func(string)) *FrontEnd {
	t.Helper()
	f := releaseFront(t)
	f.SetDeterministicFrames(true)
	m, err := modrt.Load(entries, f.Archives.BaseID(), nil, modrt.Options{
		Trace: trace, Report: func(s string) { t.Error(s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetMods(m.Rules, m.Set, false); err != nil {
		t.Fatal(err)
	}
	f.MusicPlayer = &secondTestMusic{}
	return f
}

func startCombatExample(t *testing.T, entries []mod.Entry, trace func(string)) (*FrontEnd, *ui.App) {
	t.Helper()
	f := combatExampleFront(t, entries, trace)
	if f.Archives.Game() == base.GameROM2 {
		return settleSecondMission(t, f, 10)
	}
	app := f.App("combat example")
	app.SetCutscenes(nil)
	app.Layout(1024, 768)
	app.SetNewGameChargen(func() *ui.ChargenEntry {
		return &ui.ChargenEntry{Model: ui.NewChargen(f.ChargenSetup()), Begin: func(r ui.ChargenResult) (ui.MapOpener, error) {
			return f.NewGameOpener(10, r), nil
		}}
	})
	if err := app.HeadlessActivate("new game"); err != nil {
		t.Fatal(err)
	}
	if err := headlessCreateCharacter(app, HeadlessCharacter{Name: "Hunter", Class: "Fighter"}); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 80 && (f.live == nil || app.HeadlessNoticeOpen()); n++ {
		if err := stepConsumableApp(app); err != nil {
			t.Fatal(err)
		}
	}
	if f.live == nil || app.HeadlessNoticeOpen() {
		t.Fatal("mission 10 did not open", app.Screen())
	}
	return f, app
}

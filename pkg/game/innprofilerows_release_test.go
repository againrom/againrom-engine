package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// TestReleaseSecondGameInnFollowsTheInstalledProfileData checks the second
// game's installed profile on the Russian and English roots: a finished escort
// hands over on every Inn step while it stays inside the radius, and the Inn's
// training stores a negative skill word.
func TestReleaseSecondGameInnFollowsTheInstalledProfileData(t *testing.T) {
	archives := secondGameRoot(t)
	defs, err := LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if !defs.Table.Build.InnEscortStepHandover || !defs.Table.Build.InnSkillUnfloored {
		t.Fatalf("%s: profile rules escort step %v, unfloored skill %v", archives.Base.Profile.ID,
			defs.Table.Build.InnEscortStepHandover, defs.Table.Build.InnSkillUnfloored)
	}
	rules := mapload.TableRules(defs.Table)
	if !rules.UnflooredSkill() {
		t.Fatalf("%s: table rules keep the skill word floored", archives.Base.Profile.ID)
	}
	script, err := sim.NewROM2Script(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hero := sim.Entity{ID: 1, Owner: sim.SelfSlot, X: 2, Y: 2, HP: 40, MaxHP: 40, MainSkill: 3, Humanoid: true}
	hero.NativeClass = sim.NativeClass{Present: true, Fighter: true}
	hero.NativeTraining = sim.NativeTraining{Present: true, Levels: [6]int32{0, 0, 0, 2}}
	hero.Skill = [6]int32{0, 0, 0, 2}
	hero.SkillXP = [6]int32{0, 0, 0, 331}
	escort := sim.Entity{ID: 2, Owner: 3, X: 15, Y: 14, HP: 40, MaxHP: 40, Class: 0x41, TypeID: 0x41}
	sites := []sim.InnSite{{Structure: 0, Key: 7, Col: 2, Row: 2, Word: 3}, {Structure: 1, Key: 9, Col: 14, Row: 14}}
	buildings := []sim.Structure{
		{ID: 0, Kind: 67, Col: 2, Row: 2, Width: 1, Height: 1, Owner: sim.SelfSlot},
		{ID: 1, Kind: 68, Col: 14, Row: 14, Width: 1, Height: 1, Owner: 2},
	}
	w, err := sim.NewStructuredWorld(7, sim.Bounds{Width: 20, Height: 20}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{hero, escort}, script, sim.Relations{}, nil, nil, nil, sim.GhostTemplate{}, buildings)
	if err != nil {
		t.Fatal(err)
	}
	w.SetRules(rules)
	w.SetBuildRules(defs.Table.Build)
	sim.InnMap{Sites: sites, Escorts: []sim.EntityID{2}}.Bind(w)
	w.SetMainHeroes([]sim.EntityID{1})
	w.SetBuildingVisits(true, []sim.EntityID{1})
	minusFive := int32(-5)
	worn := sim.ItemInstance{Code: 0x1001, Kind: 2, Effects: []sim.ItemEffect{{Kind: 29, Operand: uint32(minusFive)}}}
	if !w.CheatAddItem(1, sim.StackItem(worn, 1)) {
		t.Fatal("hero refused the worn skill item")
	}
	if !w.WearCarried(1, nil, []sim.WearStep{{Item: worn, Slot: 2}}) {
		t.Fatal("hero refused to wear the skill item")
	}
	visits := sim.StepReported(w, []sim.Command{sim.UseStructure(1, 0)}).Visits
	for n := 0; n < 400 && len(visits) == 0; n++ {
		visits = append(visits, sim.StepReported(w, nil).Visits...)
	}
	if len(visits) != 1 {
		t.Fatalf("visits %+v, want the giving Inn", visits)
	}
	v := visits[0]
	policy := w.CurrentPolicy()
	if policy.ROM2 == nil {
		t.Fatal("second-game world has no ROM2 policy")
	}
	policy.ROM2.InnQuests = []sim.InnQuest{{Kind: 4, State: 1, Owner: sim.SelfSlot, Giver: 7, Target: 9, Subject: 2, Reward: 250}}
	if err := w.RestoreCurrentContinuation(&policy, nil, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	for range 16 {
		sim.Step(w, nil)
	}
	e, _ := w.Entity(2)
	if e.Owner != 2 {
		t.Fatalf("finished escort owner %d, want destination owner 2", e.Owner)
	}
	group := e.CommandGroup
	for range 16 {
		sim.Step(w, nil)
	}
	e, _ = w.Entity(2)
	if e.Owner != 2 || e.CommandGroup == group {
		t.Fatalf("second Inn step: owner %d group %d, want owner 2 and a new group after %d", e.Owner, e.CommandGroup, group)
	}
	sim.StepHeld(w, []sim.Command{sim.OpenInn(v, 51)}, nil)
	opts := v.InnOptions(w)
	index := -1
	for i, o := range opts {
		if o.Key == "treasurexp" {
			index = i
		}
	}
	if index < 0 {
		t.Fatalf("reward list %+v, want an experience entry", opts)
	}
	sim.StepHeld(w, []sim.Command{sim.ChooseInn(v, opts[index].Request)}, nil)
	e, _ = w.Entity(1)
	if e.NativeTraining.Levels[3] != 3 || e.SkillXP[3] != 381 || e.Skill[3] != -2 {
		t.Fatalf("training base %d xp %d skill %d, want base 3, xp 381 and skill -2",
			e.NativeTraining.Levels[3], e.SkillXP[3], e.Skill[3])
	}
}

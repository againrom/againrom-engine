package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// Mission 41 of the second game ends when the dragon is dead and the hero
// stands at the tower. A killed dragon is removed from the world, and the
// script's alive check must still read it dead. Runs once per second-game root.
func TestReleaseSecondMission41DragonKillCompletes(t *testing.T) {
	archives := secondGameRoot(t)
	defs, err := LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	party := MissionPartyAs(false, defs.StartWeapon, defs.Bodies, defs.Table)
	ms, err := StartMission(archives.Containers, 41, defs.Table, mapload.DifficultyNormal, party)
	if err != nil {
		t.Fatal(err)
	}
	w := ms.World
	dragon := mapload.ScriptUnits(ms.Map, ms.Party)[131]
	hero := mapload.PartyEntity(ms.Map, 0)
	for i := 0; i < 20; i++ {
		sim.Step(w, nil)
	}
	if err := w.HeadlessKill(dragon); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		sim.Step(w, nil)
	}
	if w.Outcome() == sim.OutcomeWon {
		t.Fatal("the mission is won before the hero reaches the tower")
	}
	if err := w.HeadlessPlace(hero, 24, 13); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		sim.Step(w, nil)
	}
	if w.Outcome() != sim.OutcomeWon {
		t.Fatalf("outcome %v after the dragon's death and the hero at the tower, want Won", w.Outcome())
	}
}

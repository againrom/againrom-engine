package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/game"
	"againrom/pkg/mapload"
	"againrom/pkg/scriptprofile"
	"againrom/pkg/sim"
)

func TestWithdrawalTriggerGivesWimpyPriorityAndUsesItsOwnRadius(t *testing.T) {
	var rel sim.Relations
	rel.Set(1, 2, 1)
	w, err := sim.NewRelatedWorld(1, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical,
		sim.Terrain{}, []sim.Entity{
			{ID: 1, X: 10, Y: 10, HP: 8, MaxHP: 100, Owner: 1, Withdraw: 30, Wimpy: 10, ScanRange: 7},
			{ID: 2, X: 15, Y: 10, HP: 100, MaxHP: 100, Owner: 2},
		}, nil, rel)
	if err != nil {
		t.Fatal(err)
	}
	mode, threshold, radius, hostiles := withdrawalTrigger(w, w.Entities()[0])
	// Wimpy searches the mover radius 5, not ScanRange 7 (AI-690, AI-692).
	if mode != "wimpy" || threshold != 10 || radius != 5 || len(hostiles) != 1 {
		t.Fatalf("trigger = %q %d radius %d with %d hostile(s)", mode, threshold, radius, len(hostiles))
	}
}

func TestWithdrawalWitnessRunsTheProductionPhaseSixTail(t *testing.T) {
	var rel sim.Relations
	rel.Set(1, 2, 1)
	w, err := sim.NewRelatedWorld(1, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical,
		sim.Terrain{}, []sim.Entity{
			{ID: 1, X: 20, Y: 20, HP: 100, MaxHP: 100, Owner: 1, Withdraw: 30, ScanRange: 5,
				Reach: 2, DamageBase: 1, AlwaysHits: true, Speed: 256, RotationSpeed: 16},
			{ID: 2, X: 18, Y: 20, HP: 100, MaxHP: 100, Owner: 2},
		}, nil, rel)
	if err != nil {
		t.Fatal(err)
	}
	ms := &game.Mission{Number: 70, Address: "scenario/70.alm", World: w}
	var out bytes.Buffer
	if err := driveWithdrawal(ms, nil, data.BodyList{}, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"mission=70", "mode=withdraw", "before-tail tick=6", "attack=2", "after  tick=7", "target=(23,20)",
		// 1047: RotationSpeed is an input to this fixture, printed verbatim
		// rather than derived, so it is a safe literal to pin here. The
		// facing/desired/remaining fields are printed too but their exact
		// values depend on production direction geometry this test does not
		// independently recompute; TestARaisedGhostInheritsAnInactiveTurn...
		// and pkg/sim's own turn1047_test.go pin the arc arithmetic itself.
		"rotationspeed=16", "facing=", "desired=", "remaining="} {
		if !strings.Contains(got, want) {
			t.Errorf("witness has no %q:\n%s", want, got)
		}
	}

	put := sim.ScriptInstant{Op: scriptprofile.WearOp, Unit: 1, HasUnit: true, Item: 0x201, HasItem: true}
	program, err := sim.NewExtendedScript(w.Script().Dialect(), 100, nil, []sim.ScriptInstant{put}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RestoreScriptProgram(program); err != nil {
		t.Fatal(err)
	}
	for _, id := range []sim.EntityID{1, 2} {
		if !w.ReplaceStock(sim.Stock{ID: id, Equipped: [sim.EquipSlots]uint16{0x101}}) {
			t.Fatalf("no opening weapon for %d", id)
		}
	}
	ms.Party = []mapload.PartyMember{{ID: "hero"}}
	ms.Start.IDs = []sim.EntityID{1}
	ms.Start.Roster = map[sim.EntityID]mapload.PartyMember{2: {ID: "placed"}}
	if err := driveWithdrawal(ms, nil, data.BodyList{}, &out); err != nil {
		t.Fatal(err)
	}
	if ms.Party[0].WeaponMaterialized || ms.Start.Roster[2].WeaponMaterialized {
		t.Fatal("the trial wrote weapon history into the source mission")
	}
}

// The release gate runs this once for each lawful root. It walks the real
// campaign until one mission supplies the hostile geometry the production tail
// needs, then requires the same witness the -withdrawal flag prints.
func TestReleaseRangedWithdrawalMissionWitness(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: ranged-withdrawal mission witness needs a lawful install")
	}
	archives, err := game.OpenArchives(root)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := game.LoadDefinitionsOf(archives.Containers, archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	party := game.MissionParty(defs.StartWeapon, defs.Bodies, defs.Table)
	var misses []string
	for mission := 10; mission <= 280; mission += 10 {
		ms, err := game.StartMission(archives.Containers, mission, defs.Table, mapload.DifficultyNormal, party)
		if err != nil {
			t.Fatalf("mission %d: %v", mission, err)
		}
		var out bytes.Buffer
		if err := driveWithdrawal(ms, defs.Table, defs.Bodies, &out); err != nil {
			misses = append(misses, err.Error())
			continue
		}
		t.Log("\n" + out.String())
		return
	}
	t.Fatalf("no mission produced the witness; misses: %s", strings.Join(misses, "; "))
}

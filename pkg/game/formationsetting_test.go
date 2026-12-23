package game

import (
	"path/filepath"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestFormationSettingReadsTheCommandedMode(t *testing.T) {
	for _, tc := range []struct{ command, setting int }{{0, 0}, {1, 1}, {2, 2}, {3, 1}, {-1, 1}} {
		w := visualIdentityWorld(t, []sim.EntityID{1}, 1)
		sim.Step(w, []sim.Command{sim.SetPlayerParameter(sim.SelfSlot, sim.PlayerParameterFormation, int32(tc.command))})
		mw := &mapWorld{world: w, localSlot: sim.SelfSlot}
		if got := mw.formationSetting(); got != tc.setting {
			t.Errorf("command %d: formationSetting = %d, want %d", tc.command, got, tc.setting)
		}
		if got, _ := w.CommandFormationMode(sim.SelfSlot); got != sim.FormationModeOfSetting(int32(tc.command)) {
			t.Errorf("command %d: mode %d", tc.command, got)
		}
	}
}

// The formation the program holds enters the next mission's World and the
// options a network game sends; the profile rules only in a new program
// (R2-ENGINE-3092).
func TestTheNextMissionTakesTheHeldFormation(t *testing.T) {
	m := worldFixtureMap()
	open := func(p *PersistenceContext, setting int) *mapWorld {
		t.Helper()
		mw := newMapWorld(mapload.FromALM(m), nil, nil, worldFixtureViewer(t, m))
		if err := p.applyFreshGameOptions(mw, nil); err != nil {
			t.Fatal(err)
		}
		mw.tick()
		if got := mw.world.FormationMode(mw.localSlot); got != sim.FormationModeOfSetting(int32(setting)) || p.labels.formation.setting() != setting {
			t.Fatalf("the mission starts with mode %d and the program holds %d, want setting %d", got, p.labels.formation.setting(), setting)
		}
		return mw
	}
	p := &PersistenceContext{Options: OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}}
	if err := p.Options.writeAll(map[string]string{"FormationMode": "2"}); err != nil {
		t.Fatal(err)
	}
	p.cycleFormation(open(p, formationOn))
	next := open(p, formationOff)
	values, present, err := p.entryOptions()
	if err != nil || !present[ui.GameOptionFormation] || values[ui.GameOptionFormation] != formationOff {
		t.Fatalf("a network game sends formation %d (present %v), %v", values[ui.GameOptionFormation], present[ui.GameOptionFormation], err)
	}
	p.labels = sessionLabels{}
	if again := open(p, formationOn); again.world.Hash() == next.world.Hash() {
		t.Fatal("the formation did not reach the World")
	}
}

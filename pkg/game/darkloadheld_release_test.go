package game

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/sim"
)

const ownerDarknessSave = "C:/Users/Eugen/againrom/review/hotfix-dark-light/owner-dark-game0464.sav"

// darknessCells counts the cells the current effects paint with spell and the
// cells the window's lighting plane darkens.
func darknessCells(f *FrontEnd, spell uint16) (painted, darkened int) {
	effects := f.live.world.CellEffects()
	for _, e := range effects {
		if e.Spell == spell {
			painted += len(e.Cells)
		}
	}
	mw := &mapWorld{world: f.live.world}
	for _, c := range spellLightingCells(effects, f.live.world.Bounds(), mw.areaLightOf) {
		if c.Terrain == darknessBrightness {
			darkened++
		}
	}
	return painted, darkened
}

func loadOwnerDarknessSave(t *testing.T) (*FrontEnd, SaveStore) {
	t.Helper()
	if m, err := base.Detect(os.Getenv("AGAINROM_ASSETS"), nil); err == nil && m.Profile.HasFirstData() {
		t.Skip("the owner's Darkness save is a second-game save; the root is a first-game install")
	}
	raw, err := os.ReadFile(ownerDarknessSave)
	if err != nil {
		t.Skip("the owner's Darkness save is absent")
	}
	store := SaveStore{Dir: t.TempDir()}
	const name = "game0464.sav"
	if err := os.WriteFile(filepath.Join(store.Dir, name), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return deadPatrolLoad(t, store, name), store
}

// A second-game SAV whose profile places no player formation block takes the
// held-document LOAD. Its saved Darkness area keeps its cells, the lighting
// plane darkens them, and a SAVE of the loaded game LOADs to the same effects.
func TestReleaseSecondHeldDocumentDarknessAreaSurvivesLoad(t *testing.T) {
	f, store := loadOwnerDarknessSave(t)
	const darkness, want = 14, 57
	if painted, darkened := darknessCells(f, darkness); painted != want || darkened != want {
		t.Fatalf("LOAD holds %d Darkness cells and darkens %d, want %d", painted, darkened, want)
	}
	if refusal := f.live.mission.state.OriginalSaveReport().WorldEffectsRefusal; refusal != "" {
		t.Fatalf("saved world effects left unbound: %s", refusal)
	}
	before := f.live.world.CellEffects()
	// The mission is already won; answer its panel with Continue so a SAVE is admitted.
	f.live.mission.open, f.live.mission.delayedVictory, f.live.mission.victoryTaken = false, true, false
	name, _ := deadPatrolSave(t, f, store)
	g := deadPatrolLoad(t, store, name)
	if !reflect.DeepEqual(g.live.world.CellEffects(), before) {
		t.Fatal("SAVE and LOAD of the loaded game changed the cell effects")
	}
}

// A Darkness cast after the held-document LOAD lays its own cells beside the
// loaded area, and the cast area ends with its spell.
func TestReleaseSecondHeldDocumentDarknessCastAfterLoad(t *testing.T) {
	f, _ := loadOwnerDarknessSave(t)
	const darkness = 14
	w := f.live.world
	var anchor sim.Entity
	for _, e := range w.Entities() {
		if e.Owner == sim.SelfSlot && e.Alive() {
			anchor = e
			break
		}
	}
	mage := sim.Entity{HP: 100, MaxHP: 100, Owner: sim.SelfSlot, TokenSize: 1, Mind: 50, Mana: 500, MaxMana: 500,
		KnownSpells: 1 << darkness, AttackCharge: 4, AttackRelax: 2, Book: sim.Spellbook{State: sim.BookPresent}}
	mage.Book.Slots[darkness-1] = sim.BookSpell{Range: 10, ManaCost: 1}
	id, err := w.CheatSummon(mage, nil, [sim.EquipSlots]sim.ItemInstance{}, anchor.X, anchor.Y)
	if err != nil {
		t.Fatal(err)
	}
	// The mage's own areas: a loaded area can end in the tick that lays his.
	count := func() (areas, cells int) {
		for _, e := range w.CellEffects() {
			if e.Spell == darkness && e.HasCaster && e.Caster == id {
				areas, cells = areas+1, cells+len(e.Cells)
			}
		}
		return
	}
	caster, _ := w.Entity(id)
	f.live.attackOrCast(uint32(id), 0, darkness, int(caster.X)+3, int(caster.Y), true)
	for i := 0; ; i++ {
		if areas, _ := count(); areas > 0 {
			break
		}
		if i > 256 {
			t.Fatalf("mage %d never laid a Darkness area", id)
		}
		f.live.tick()
	}
	if areas, cells := count(); areas != 1 || cells == 0 {
		t.Fatalf("the cast laid %d areas with %d cells, want one with cells", areas, cells)
	}
	for i := 0; ; i++ {
		if areas, _ := count(); areas == 0 {
			break
		}
		if i > 4096 {
			t.Fatalf("the cast Darkness area outlives its spell after %d ticks", i)
		}
		f.live.tick()
	}
}

// secondDarknessAreas is the countdown and cell count of each Darkness area,
// and how many of their cells carry the refreshed cost.
func secondDarknessAreas(t *testing.T, w *sim.World) (areas [][2]int, refreshed int) {
	t.Helper()
	planes, ok := w.SavedCellPlanes()
	if !ok {
		t.Fatal("the loaded World holds no cell planes")
	}
	baseline := map[uint16]uint8{}
	_, records, _, _ := w.SavedActorMotions()
	for _, c := range records {
		baseline[c.Cell] = c.Payload[0]
	}
	for _, e := range w.CellEffects() {
		if e.Spell != 14 {
			t.Fatalf("the World holds an area of spell %d", e.Spell)
		}
		areas = append(areas, [2]int{int(e.Remaining), len(e.Cells)})
		for _, c := range e.Cells {
			key := uint16(c[1])<<8 | uint16(c[0])
			if b := baseline[key]; b != 0 && planes.Cost[key] == b<<2 {
				refreshed++
			}
		}
	}
	return areas, refreshed
}

// The original's save holds three Darkness areas, the second under the third
// (R2-ENGINE-5341). Each goes on to its end, through a SAVE as well.
func TestReleaseSecondOriginalDarknessAreasGoOnAfterLoad(t *testing.T) {
	if m, err := base.Detect(os.Getenv("AGAINROM_ASSETS"), nil); err == nil && m.Profile.HasFirstData() {
		t.Skip("game0026 is a second-game save; the root is a first-game install")
	}
	_, raw := groundCorpusFile(t, "2026-10-31/rom2-gog-original-3/game0026.sav", "95814b066db369e35c8c470e1209e832cdf5a80ffca76dfbfd19079ddc463dc8")
	store := SaveStore{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(store.Dir, "game0026.sav"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	f := deadPatrolLoad(t, store, "game0026.sav")
	want := [][2]int{{48, 11}, {123, 0}, {144, 52}}
	if got, refreshed := secondDarknessAreas(t, f.live.world); !reflect.DeepEqual(got, want) || refreshed != 63 {
		t.Fatalf("LOAD holds areas %v with %d refreshed cells, want %v and 63", got, refreshed, want)
	}
	// The mission is already won; answer its panel with Continue so a SAVE is admitted.
	f.live.mission.open, f.live.mission.delayedVictory, f.live.mission.victoryTaken = false, true, false
	// First pulses: tick 11 for 123, tick 16 for 48 and 144 (R2-ENGINE-2752).
	remaining := func() (sum int) {
		for _, e := range f.live.world.ActiveEffects() {
			if e.Spell == 14 {
				sum += int(e.Remaining)
			}
		}
		return sum
	}
	var pulses []int
	for tick := 1; tick <= 20; tick++ {
		before := remaining()
		f.live.tick()
		if remaining() > before {
			pulses = append(pulses, tick)
		}
	}
	if !reflect.DeepEqual(pulses, []int{11, 16}) {
		t.Fatalf("the areas renewed Darkness on ticks %v, want 11 and 16", pulses)
	}
	name, _ := deadPatrolSave(t, f, store)
	g := deadPatrolLoad(t, store, name)
	for tick := 20; ; tick++ {
		live, _ := secondDarknessAreas(t, f.live.world)
		cold, _ := secondDarknessAreas(t, g.live.world)
		if !reflect.DeepEqual(cold, live) {
			t.Fatalf("tick %d: the LOAD of the SAVE holds %v, the live World %v", tick, cold, live)
		}
		if tick == 20 && !reflect.DeepEqual(live, [][2]int{{28, 11}, {103, 0}, {124, 52}}) {
			t.Fatalf("after 20 ticks the areas are %v", live)
		}
		if len(live) == 0 {
			if tick != 145 {
				t.Fatalf("the last area ended on tick %d, want 145", tick)
			}
			return
		}
		if tick > 145 {
			t.Fatalf("areas %v outlive their countdown", live)
		}
		f.live.tick()
		g.live.tick()
	}
}

package game

import (
	"testing"

	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestShopTakesAUseOnlyWhereUnitsVisitIt(t *testing.T) {
	const shop, inn, pointer = 0, 1, 2
	structures := []sim.Structure{
		{ID: 1, Kind: 34, Col: 4, Row: 4, Width: 2, Height: 2},
		{ID: 2, Kind: 67, Col: 10, Row: 4, Width: 2, Height: 2},
		{ID: 3, Kind: 0x4a, Col: 16, Row: 4, Width: 1, Height: 1, UseAmount: 24},
	}
	for _, game := range []sim.ScriptDialect{sim.ScriptROM1, sim.ScriptROM2} {
		for _, network := range []bool{false, true} {
			script, err := sim.NewExtendedScript(game, 0, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			w, err := sim.NewStructuredWorld(1, sim.Bounds{Width: 32, Height: 32}, sim.ModeCanonical, sim.Terrain{},
				nil, script, sim.Relations{}, nil, nil, nil, sim.GhostTemplate{}, structures)
			if err != nil {
				t.Fatal(err)
			}
			w.SetBuildingVisits(network, nil)
			sim.InnMap{Sites: []sim.InnSite{{Structure: 2, Key: 1, Col: 10, Row: 4}}}.Bind(w)
			mw, built := &mapWorld{world: w}, w.Structures()
			draws := make([]ui.MapStructure, len(built))
			for i := range built {
				mw.setStructureUse(&draws[i], built[i])
			}
			if got := w.StructureUsable(built[shop]); got != network || draws[shop].UseAdmission.Usable() != network {
				t.Errorf("game %d network %v: Shop usable %v, pointer %v", game, network, got, draws[shop].UseAdmission.Usable())
			}
			if !draws[shop].Notable {
				t.Errorf("game %d network %v: the Shop lost its card", game, network)
			}
			if !w.StructureUsable(built[inn]) || network && !draws[inn].UseAdmission.Usable() {
				t.Errorf("game %d network %v: an Inn with a site takes no use", game, network)
			}
			if game == sim.ScriptROM2 && !draws[pointer].UseAdmission.Usable() {
				t.Errorf("network %v: the Pointer takes no use", network)
			}
		}
	}
}

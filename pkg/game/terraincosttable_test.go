package game

import (
	"errors"
	"strings"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
)

type failingSource struct{ err error }

func (s failingSource) ReadFile(string) ([]byte, error) { return nil, s.err }

func TestTerrainCostTable(t *testing.T) {
	good := synth.Reg(0, []synth.RegNode{{Name: "Terrain", Kind: 0x01, Children: []synth.RegNode{
		{Name: "CostLand", Kind: 0x02, Int: 3}, {Name: "CostRoad", Kind: 0x02, Int: 5},
	}}})
	registry, ok, err := mapRegistry(memorySource{terrainCostsAddress: good}, terrainCostsAddress)
	costs := registry.Costs
	// A missing key takes its own compiled default: Flowers 9, Savanna 11.
	if err != nil || !ok || costs != [11]byte{255, 3, 8, 9, 14, 6, 12, 11, 16, 8, 5} {
		t.Fatalf("installed table: %v %t %v", costs, ok, err)
	}
	for name, tc := range map[string]struct {
		src     entrySource
		addr    string
		ok      bool
		wantErr string
	}{
		"no address":  {memorySource{terrainCostsAddress: good}, "", false, ""},
		"absent file": {memorySource{}, terrainCostsAddress, false, ""},
		"read error":  {failingSource{errors.New("disk")}, terrainCostsAddress, false, "original terrain parameters: disk"},
		"malformed":   {memorySource{terrainCostsAddress: []byte("not a registry")}, terrainCostsAddress, false, "original terrain parameters: "},
	} {
		_, ok, err := mapRegistry(tc.src, tc.addr)
		if ok != tc.ok || (err == nil) != (tc.wantErr == "") || (err != nil && !strings.HasPrefix(err.Error(), tc.wantErr)) {
			t.Errorf("%s: ok=%t err=%v", name, ok, err)
		}
	}
}

// Both games' rows name the one map.reg address their Worlds price cells
// with and their cell planes read (R2-ENGINE-4393).
func TestTerrainCostAddressesOfTheGameRows(t *testing.T) {
	first, second := filesOf(base.GameROM1), filesOf(base.GameROM2)
	if first.planeCosts != "world/data/map.reg" || second.planeCosts != first.planeCosts {
		t.Fatalf("rows: %q / %q", first.planeCosts, second.planeCosts)
	}
}

// A root without map.reg gives no planes and the checker no table.
func TestRootWithoutTerrainParametersGivesNoPlanes(t *testing.T) {
	planes, err := readOriginalCellPlanes(&alm.Map{}, memorySource{}, nil)
	if planes != nil || err != nil {
		t.Fatalf("planes %v, err %v", planes, err)
	}
	x := checkInspector()
	x.archives = &Archives{Containers: worldFS(t, synth.File{Path: "data/other.reg", Data: synth.Reg(0, nil)})}
	if _, ok, err := x.terrainCosts(); ok || err != nil {
		t.Fatalf("checker table: %t %v", ok, err)
	}
}

package game

import (
	"bytes"
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"againrom/internal/synth"
	"againrom/pkg/formats/sav"
	"againrom/pkg/sim"
)

type cellPlaneSource struct {
	raw     []byte
	err     error
	address string
}

func (s *cellPlaneSource) ReadFile(address string) ([]byte, error) {
	s.address = address
	return s.raw, s.err
}

func TestOriginalCellPlanes1115ParameterFailuresDoNotPartlyAdopt(t *testing.T) {
	for _, name := range []string{"missing", "read-error", "malformed", "uninitialized-pair", "missing-map"} {
		t.Run(name, func(t *testing.T) {
			f, _, _ := crossingCellOriginalDoor1115(t, false, false)
			ms := *f.live.mission.state
			source := &cellPlaneSource{raw: synth.Reg(0x11, nil)}
			wantError := true
			switch name {
			case "missing":
				source.err, wantError = fs.ErrNotExist, false
			case "read-error":
				source.err = errors.New("test read failure")
			case "malformed":
				source.raw = refusedMapRegistry()
			case "uninitialized-pair":
				m := *ms.Map
				m.Tiles = append([]uint16(nil), m.Tiles...)
				m.Tiles[0] = 13 << 6
				ms.Map = &m
			case "missing-map":
				ms.Map = nil
			}
			before, err := ms.World.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			err = importOriginalCellPlanes(&ms, source, nil, nil)
			if (err != nil) != wantError || source.address != "world/data/map.reg" {
				t.Fatalf("read/admission: address=%q err=%v", source.address, err)
			}
			after, marshalErr := ms.World.MarshalBinary()
			planes, present := ms.World.SavedCellPlanes()
			if marshalErr != nil || !bytes.Equal(before, after) || present || planes != nil {
				t.Fatal("failed or unavailable parameters changed native state", marshalErr)
			}
		})
	}
	t.Run("no-registry", adoptsDefaultCellPlanes)
}

// A file that is no registry gives the default costs, whole, as a registry
// without keys does (R2-ENGINE-6002).
func adoptsDefaultCellPlanes(t *testing.T) {
	adopted := func(raw []byte) *sim.SavedCellPlanes {
		f, _, _ := crossingCellOriginalDoor1115(t, false, false)
		ms := *f.live.mission.state
		if err := importOriginalCellPlanes(&ms, &cellPlaneSource{raw: raw}, nil, nil); err != nil {
			t.Fatal(err)
		}
		planes, present := ms.World.SavedCellPlanes()
		if !present || planes.Costs != defaultTerrainCosts {
			t.Fatalf("planes present %v: %+v", present, planes)
		}
		return planes
	}
	if !reflect.DeepEqual(adopted([]byte("not a registry")), adopted(synth.Reg(0x11, nil))) {
		t.Fatal("a file that is no registry gives other planes than a registry without keys")
	}
}

// A held document supplies the block rows for the cell planes whether or not
// it carries saved area effects (R2-ENGINE-759).
func TestOriginalCellPlanesHeldDocumentFollowsItsAreaEffects(t *testing.T) {
	for _, effects := range []int{0, 1} {
		f, _, _ := crossingCellOriginalDoor1115(t, false, false)
		ms := *f.live.mission.state
		ms.savedDocument = &SnapshotSAVDocument{}
		held := &heldDocument{doc: &sav.DocumentData{World: &sav.DocumentWorldData{}}}
		if effects > 0 {
			held.doc.World.Effects = []uint16{1}
		}
		source := &cellPlaneSource{raw: synth.Reg(0x11, nil)}
		if err := importOriginalCellPlanes(&ms, source, nil, held); err != nil {
			t.Fatal(err)
		}
		_, present := ms.World.SavedCellPlanes()
		if !present {
			t.Fatalf("%d area effects: planes present=%v, want true", effects, present)
		}
	}
}

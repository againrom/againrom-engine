package game

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/ui"
)

func secondGroupedHost(t *testing.T) (*mapInspectionEdits, ui.InspectionNewStep) {
	t.Helper()
	x := secondTestInspector(t)
	x.table.Armors = dbCollection{{}, {name: "Helmet", params: make([]int32, 5)}, {name: "Boots", params: make([]int32, 5)}}
	x.table.Materials = fixtureScale{names: []string{"Iron", "Bronze"}, doubles: [][]float64{{1, 1, 1}, {1, 1, 1}}}
	x.table.Names = data.ItemNames{
		0x0102: "Dagger", 0x0104: "Long Sword",
		0x0601: "iron helmet", 0x1601: "bronze helmet",
		0x0802: "iron boots", 0x1802: "bronze boots",
		0x0e41: "Potion Body",
	}
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	return host, host.fieldChoiceOffer(fieldChoiceAsk{kind: ui.KindSack, index: 0, key: "item1"})
}

func TestSecondSackItemChoicesAreGroupedByKind(t *testing.T) {
	_, offer := secondGroupedHost(t)
	want := [][]int64{{0x0102}, {0x0104}, {0x0601, 0x1601}, {0x0802, 0x1802}, {0x0e41}}
	if len(offer.Groups) != len(want) {
		t.Fatalf("groups=%+v", offer.Groups)
	}
	for i, g := range offer.Groups {
		if !slices.Equal(g.Values, want[i]) {
			t.Fatalf("group %d=%+v want %v", i, g, want[i])
		}
	}
	if offer.Pictures == nil {
		t.Fatal("a second-game sack item choice offers no pictures")
	}
}

func TestSecondSackItemChoicePicturesFollowTheNameRule(t *testing.T) {
	host, offer := secondGroupedHost(t)
	x := host.inspector
	for i, tc := range []struct {
		code int64
		path string
	}{
		{0x1601, "inventory/0106001.16a"},
		{0x0802, "inventory/0008002.16a"},
		{0x0e41, "inventory/0014065.16a"},
	} {
		if got := graphicsPrefix + data.ItemIconPath(data.ItemCode(tc.code)); got != graphicsPrefix+tc.path {
			t.Fatalf("code %#x: path %q want %q", tc.code, got, graphicsPrefix+tc.path)
		}
		x.archives.Containers.Overlay(graphicsPrefix+tc.path, func() ([]byte, error) {
			return packIconStream(byte(20+i), 30, 40), nil
		})
	}
	x.recordPictures = nil
	for _, code := range []int64{0x1601, 0x0802, 0x0e41} {
		pic := offer.Pictures([]ui.InspectionChoice{{Value: code}})[code]
		want, _ := itemIcon(x.archives.artSource(), x.table, uint16(code), map[uint16]*image.RGBA{})
		if pic == nil || want == nil || !bytes.Equal(pic.Pix, want.Pix) {
			t.Fatalf("code %#x: choice picture is %v, inventory picture %v", code, pic != nil, want != nil)
		}
	}
	if pic := offer.Pictures([]ui.InspectionChoice{{Value: 0x0601}})[0x0601]; pic != nil {
		t.Fatal(fmt.Sprintf("an item with no picture member shows one: %v", pic.Rect))
	}
}

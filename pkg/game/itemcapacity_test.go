package game

import (
	"reflect"
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/secondshop"
)

// ownCapacityRows are equipment rows whose every pair holds 60 effect points.
type ownCapacityRows struct{ deathDrawRows }

func (ownCapacityRows) PairNumbers(int, int, int) data.PairNumbers {
	own := int32(60)
	return data.PairNumbers{ManaCap: &own}
}

// The capacity word of each loaded piece, worn and carried, comes back
// through a LOAD of the records and of the engine's document. A piece the
// shop enchants holds the capacity its chain left, a plain one none
// (SHOP-EFFCAP-069, R2-ENGINE-711). In the second game's shop the piece keeps
// it from the shelf to the pack, after a purchase undone and after a sale.
func TestPiecesKeepTheirOwnCapacity(t *testing.T) {
	doc := quietTown(t)
	classes := []string{"Item", "Weapon", "Armor", "Shield"}
	want := map[uint32]uint32{}
	for i := range doc.Objects {
		if r := &doc.Objects[i]; slices.Contains(classes, r.Class) {
			word := []uint32{30, 270, 20, 50, 0xfff6}[len(want)%5] + uint32(len(want)/5)
			quietSet(t, r, "F45", 1)
			quietSet(t, r, "F48", word)
			want[word]++
		}
	}
	if len(want) < 4 {
		t.Fatalf("%d pieces", len(want))
	}
	first := exportTown(t, coldIdentityTown(t, quietBytes(t, doc)))
	again := exportTown(t, coldIdentityTown(t, first))
	for _, raw := range [][]byte{first, again, exportTown(t, coldIdentityTown(t, withoutEngineDocument(t, again)))} {
		file, got := quietDoc(t, raw), map[uint32]uint32{}
		for i := range file.Objects {
			if r := &file.Objects[i]; slices.Contains(classes, r.Class) {
				got[quietValue(t, r, "F48")]++
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("+0x48 %v, want %v", got, want)
		}
	}

	ordinary := enchantSpec{weight: 1, cost: 2, minimum: 1, maximum: 100}
	for _, c := range []struct {
		name  string
		magic enchantMagic
		draws []int
		want  uint16
		held  bool
	}{
		{"the chain's end", enchantMagic{2: ordinary}, []int{0, 2, 50, 25}, 94, true},
		{"a failed second pick", enchantMagic{2: ordinary, 3: {weight: 1}}, []int{0, 2, 0, 1}, 0, false},
	} {
		item, ok := shopEnchantedItem(ordinaryCandidate(), 100000, ordinaryEnchantTable(c.magic), &fixedDraws{values: c.draws})
		if word, held := item.Instance().LoadedWord.Capacity(); !ok || word != c.want || held != c.held {
			t.Errorf("%s: capacity %d held %v made %v, want %d %v", c.name, word, held, ok, c.want, c.held)
		}
	}

	stocked := deathDrawTable(100, 100, true)
	stocked.Armors = ownCapacityRows{stocked.Armors.(deathDrawRows)}
	effect := []int32{1, 1, 10, 3}
	for range 24 {
		effect = append(effect, 100)
	}
	stocked.Magic = deathDrawRows{n: 6, p: map[int][]int32{5: effect}}
	c := secondShopSample()
	s, bag, gold, g := &c.shop, c.heroBag(), 10_000_000, &random.MSVC{State: 1}
	s.tables, _ = secondShopTables(stocked)
	filled := stockOf(s.tables, s.tables.Fill(secondshop.Record{{Max: 100000, Draws: 50, Bound: 1, Mask: 0x2107ffff}},
		func() int { return int(g.Rand()) }))[0]
	at := slices.IndexFunc(filled, func(i ShopItem) bool { _, held := i.LoadedWord.Capacity(); return held })
	if at < 0 {
		t.Fatalf("no piece of the filled shelf holds its capacity: %+v", filled)
	}
	filled = filled[at : at+1]
	left := uint16(60 - filled[0].Effects[0].Operand)
	s.shelves = [shopShelfCount][]ShopItem{filled}
	for _, step := range []string{"filled", "a purchase undone", "a sale"} {
		s.category = slices.IndexFunc(s.shelves[:], func(shelf []ShopItem) bool { return len(shelf) != 0 })
		if s.category < 0 || !s.take(0) {
			t.Fatalf("%s: the piece is on no shelf", step)
		}
		s.shelves = [shopShelfCount][]ShopItem{}
		if step == "filled" {
			s.leave(bag)
			continue
		}
		if !s.buyBag(bag, &gold) || len(*bag) != 5 {
			t.Fatalf("%s: not bought, bag %d", step, len(*bag))
		}
		if word, held := (*bag)[4].LoadedWord.Capacity(); !held || word != left {
			t.Errorf("%s: capacity %d held %v, want %d", step, word, held, left)
		}
		if !s.offer(bag, 1) || !s.sellBag(&gold) {
			t.Fatalf("%s: not sold", step)
		}
	}

	table := identityDollTable()
	piece := (*coldIdentityTown(t, first).Town.second.heroBag())[0]
	piece.LoadedWord = piece.LoadedWord.WithCapacity(mapload.NewItemCapacity(data.ItemCode(piece.Code), table))
	if table.Shapes != nil && table.Materials != nil {
		if _, held := mapload.SettleCapacity(piece, table).LoadedWord.Capacity(); held {
			t.Error("a new item's capacity stays held")
		}
	}
}

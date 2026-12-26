package secondshop

import (
	"math"
	"os"
	"reflect"
	"sort"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/databin"
	"againrom/pkg/random"
	"againrom/pkg/sim"
	"againrom/pkg/vfs"
)

// installTables reads the second game's data.bin from AGAINROM_ASSETS.
func installTables(t *testing.T) Tables {
	t.Helper()
	root := os.Getenv("AGAINROM_ASSETS")
	if root == "" {
		t.Skip("no AGAINROM_ASSETS: the shop populations need a lawful install")
	}
	if m, err := base.Detect(root, nil); err != nil || m.Profile.GameOf() != base.GameROM2 {
		t.Skip("the root does not hold the second game")
	}
	fs, err := vfs.Open([]string{root + "/world.res"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := fs.ReadFile("world/data/data.bin")
	if err != nil {
		t.Fatal(err)
	}
	f, err := databin.ParseWith(b, databin.ROM2Layout)
	if err != nil {
		t.Fatal(err)
	}
	return Tables{Shapes: f.Collection(databin.Shapes), Materials: f.Collection(databin.Materials),
		Armors: f.Collection(databin.Armors), Shields: f.Collection(databin.Shields), Weapons: f.Collection(databin.Weapons),
		MagicItems: f.Collection(databin.MagicItems), Spells: f.Collection(databin.Spells), Magic: f.Collection(databin.Magic)}
}

// swapped reads factor slot 3 where slot 2 is asked: the loss control of the
// price column.
type swapped struct{ Collection }

func (s swapped) EntryDoubles(i int) []float64 {
	d := append([]float64(nil), s.Collection.EntryDoubles(i)...)
	d[factorPrice], d[factorPrice+1] = d[factorPrice+1], d[factorPrice]
	return d
}

func count(items []Item) map[Kind]int {
	n := map[Kind]int{}
	for _, it := range items {
		n[it.Table]++
	}
	return n
}

// levelCap is the claim's level cap of spell s on it in cat:
// trunc((1.2^log2(budget/(10*c20)) - 1)*30), budget min(2*max - P, 100*P),
// capped by the level field and 100; 0 when none (R2-ENGINE-265).
func levelCap(tb Tables, it Item, s int, cat Category) int {
	_, unit := tb.basePrice(it)
	p := int64(unit)
	budget := min(2*int64(cat.Max)-p, 100*p)
	c20 := param(tb.Spells, s, colEnchant)
	if c20 <= 0 || budget <= 0 {
		return 0
	}
	return max(0, min(int((math.Pow(1.2, math.Log2(float64(budget)/(10*float64(c20))))-1)*30), tb.levelProduct(it), 100))
}

// enchantVariants counts the (base, spell, level) rows of an enchanted
// category whose final price lies in its range (R2-ENGINE-265).
func enchantVariants(tb Tables, cat Category) (n int, lo, hi int64) {
	lo = 1 << 62
	for _, base := range tb.Candidates(cat, nil) {
		for _, s := range castSpells[0] {
			for level := 1; level <= levelCap(tb, base, int(s), cat); level++ {
				it := base
				it.Effects = []sim.ItemEffect{{Kind: tagCastSpell, Operand: uint32(s) | uint32(level)<<16}}
				if p := tb.Price(it); p >= int64(cat.Min) && p <= int64(cat.Max) {
					n++
					lo, hi = min(lo, p), max(hi, p)
				}
			}
		}
	}
	return n, lo, hi
}

func TestReleaseSecondShopTownOnePopulations(t *testing.T) {
	tb := installTables(t)
	r := NewGameRecords[1]
	if got := count(tb.Candidates(r[0], nil)); got[Armor] != 57 || got[Shield] != 13 || len(got) != 2 {
		t.Errorf("category 0 admits %v, want 57 armour and 13 shield rows", got)
	}
	weapons := tb.Candidates(r[1], nil)
	if len(weapons) != 44 {
		t.Errorf("category 1 admits %d weapon rows, want 44", len(weapons))
	}
	for _, it := range weapons {
		if it.Table != Weapon || it.Class > 1 || it.Material != 0 && it.Material != 1 && it.Material != 8 {
			t.Errorf("category 1 admits %+v outside classes 0..1 and materials 0, 1, 8", it)
		}
	}
	staffs := tb.Candidates(r[2], nil)
	var prices []int64
	for _, it := range staffs {
		if it.Table != Weapon || it.Material != 8 || it.Row != 13 && it.Row != 14 {
			t.Errorf("category 2 admits %+v, want rows 13 and 14 of material 8", it)
		}
		prices = append(prices, tb.Price(it))
	}
	sort.Slice(prices, func(i, j int) bool { return prices[i] < prices[j] })
	if !reflect.DeepEqual(prices, []int64{83, 167, 167, 333}) {
		t.Errorf("category 2 weapon prices %v, want 83, 167, 167, 333", prices)
	}
	if n, lo, hi := enchantVariants(tb, r[2]); n != 160 || lo != 649 || hi != 1442 {
		t.Errorf("category 2 enchant variants %d priced %d..%d, want 160 priced 649..1442", n, lo, hi)
	}
	var books []int
	for _, it := range tb.Candidates(r[3], nil) {
		if it.Table == Book {
			books = append(books, it.Spell)
			if p := tb.Price(it); p != 1000 {
				t.Errorf("book of spell %d priced %d, want 1000", it.Spell, p)
			}
		}
	}
	if !reflect.DeepEqual(books, []int{1, 5, 10, 16, 26}) {
		t.Errorf("books for spells %v, want 1, 5, 10, 16, 26", books)
	}
	admissible := 0
	for row := scrollOffset + 1; row <= superOffset+bookSpells; row++ {
		if p := tb.Price(Item{Table: Magic, Row: row}); p >= 0 && p <= 1500 {
			admissible++
		}
	}
	if admissible != 23 {
		t.Errorf("%d phase-two rows admissible, want 23", admissible)
	}

	// Loss control: price factor slot 3 in place of slot 2 breaks the populations.
	alt := tb
	alt.Shapes, alt.Materials = swapped{tb.Shapes}, swapped{tb.Materials}
	if count(alt.Candidates(r[0], nil))[Armor] == 57 && len(alt.Candidates(r[1], nil)) == 44 {
		t.Error("factor slot 3 reproduces the populations; slot 2 is not discriminated")
	}
}

func TestReleaseSecondShopTownOneFill(t *testing.T) {
	tb := installTables(t)
	r := NewGameRecords[1]
	fill := func(seed uint32) Stock {
		g := &random.MSVC{State: seed}
		return tb.Fill(r, func() int { return int(g.Rand()) })
	}
	s := fill(1)
	if !reflect.DeepEqual(s, fill(1)) {
		t.Fatal("one seed fills two different stocks")
	}
	if reflect.DeepEqual(s, fill(2)) {
		t.Error("two seeds fill one stock")
	}
	books, potions := 0, 0
	for _, it := range s[3] {
		switch {
		case it.Table == Book:
			books++
			if it.Count != 1 {
				t.Errorf("book %+v, want one copy", it)
			}
		case it.Row >= potionFirst && it.Row <= potionLast:
			potions++
			if it.Count < 51 || it.Count > 100 {
				t.Errorf("potion %+v, want quantity 51..100", it)
			}
		}
	}
	if books != 5 || potions != 6 {
		t.Errorf("category 3 holds %d books and %d potions, want 5 and 6", books, potions)
	}
	for _, it := range s[2] {
		if len(it.Effects) != 1 || it.Effects[0].Kind != tagCastSpell || it.Price < 649 || it.Price > 1442 {
			t.Errorf("category 2 item %+v outside the enchanted population", it)
		}
	}
	for c := 0; c < 2; c++ {
		total := 0
		for _, it := range s[c] {
			total += int(it.Count)
			if int64(it.Price) != tb.Price(it) {
				t.Errorf("category %d item %+v carries price %d, want %d", c, it, it.Price, tb.Price(it))
			}
		}
		if total < 100 || total > 300 {
			t.Errorf("category %d holds %d units from 100 draws of quantity 1..3", c, total)
		}
	}
}

func TestSecondShopSettlement(t *testing.T) {
	pending := []Item{{Table: Weapon, Row: 2, Price: 100, Count: 2}, {Table: Armor, Row: 3, Price: 500, Count: 1}, {Table: Magic, Row: 69, Price: 1, Count: 1}}
	bought, left, gold := Buy(pending, 600)
	if len(bought) != 1 || len(left) != 2 || gold != 400 {
		t.Errorf("buy with 600: bought %d, left %d, gold %d; want 1, 2, 400", len(bought), len(left), gold)
	}
	if bought, left, gold = Buy(pending, 701); len(bought) != 3 || left != nil || gold != 0 {
		t.Errorf("buy with 701: bought %d, left %d, gold %d; want 3, 0, 0", len(bought), len(left), gold)
	}
	s := Stock{{{Table: Armor, Row: 3, Count: 3, Price: 10}}}
	s, taken, ok := Take(s, 0, 0, 2)
	if !ok || taken.Count != 2 || s[0][0].Count != 1 {
		t.Errorf("take 2 of 3: taken %d, shelf %d", taken.Count, s[0][0].Count)
	}
	c := Place(NewGameRecords[1], taken)
	s[c] = insert(s[c], taken)
	if s[0][0].Count != 3 || len(s[0]) != 1 {
		t.Errorf("2 units put back at 10: shelf %+v; want merged 3", s[0])
	}
	enchanted := Item{Table: Weapon, Row: 13, Material: 8, Effects: []sim.ItemEffect{{Kind: tagCastSpell, Operand: 1 | 3<<16}}}
	if c := Place(NewGameRecords[1], enchanted); c != 2 {
		t.Errorf("enchanted weapon placed in category %d, want 2", c)
	}
	if c := Place(NewGameRecords[1], Item{Table: Weapon, Row: 2}); c != 1 {
		t.Errorf("plain weapon placed in category %d, want 1", c)
	}
	if c := Place(NewGameRecords[1], Item{Table: Book, Spell: 1}); c != 3 {
		t.Errorf("book placed in category %d, want 3", c)
	}
	if c := Place(NewGameRecords[2], Item{Table: Weapon, Row: 2}); c != 3 {
		t.Errorf("record 2 plain weapon placed in category %d, want 3 (R2-ENGINE-333)", c)
	}
	armourOnly := Record{{Mask: kindArmor}, {}, {}, {}}
	if c := Place(armourOnly, Item{Table: Shield, Row: 2}); c != 0 {
		t.Errorf("plain shield placed in category %d, want 0: type 1 uses the armour kind bit", c)
	}
	enchantedOnly := Record{{Mask: kindMagic | bitEnchanted}, {Mask: kindMagic}, {}, {}}
	if c := Place(enchantedOnly, Item{Table: Magic, Row: 100, Effects: []sim.ItemEffect{{Kind: 6, Operand: 1}}}); c != 0 {
		t.Errorf("non-stackable magic item placed in category %d, want the enchanted category 0", c)
	}
	if c := Place(enchantedOnly, Item{Table: Magic, Row: 100}); c != 1 {
		t.Errorf("plain magic item placed in category %d, want the non-enchanted category 1", c)
	}
	if got := Leave(Stock{{{Count: 0}, {Count: 1}}}); len(got[0]) != 1 {
		t.Errorf("leave keeps %d entries, want 1", len(got[0]))
	}
}

package game

import (
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

// A second-game unit is refused in the band on every route that puts it on a
// cell: Move, Clone and the selection's move, as well as Add.
func TestSecondUnitIsRefusedInTheBandOnEveryRoute(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	host := d.Edits.(*mapInspectionEdits)
	band := image.Pt(3, 10)
	if edit, err := host.MoveRecords([]ui.RecordRef{{Kind: ui.KindUnit, Index: 0}}, image.Pt(-7, 0)); err == nil && len(edit.Refusals) == 0 {
		t.Error("the selection's move into the band was accepted")
	}
	if _, err := host.Move(ui.KindUnit, 0, band); err == nil || !strings.Contains(err.Error(), "border ring") {
		t.Errorf("Move into the band: %v", err)
	}
	if _, err := host.Clone(ui.KindUnit, 0, band); err == nil || !strings.Contains(err.Error(), "border ring") {
		t.Errorf("Clone into the band: %v", err)
	}
	if _, err := host.Move(ui.KindUnit, 0, image.Pt(20, 20)); err != nil {
		t.Errorf("Move inside the band: %v", err)
	}
}

// The structure-border warning reads the band as the original editor's reader
// does: refused at x < 8 and at x + width >= W - 8, the same at y.
func TestSecondStructureBorderWarnsAtTheFarEdgeAsTheReaderRefuses(t *testing.T) {
	x := secondTestInspector(t)
	cell := func(c uint32) uint32 { return c<<8 | 0x80 }
	for _, c := range []struct {
		x, y uint32
		warn bool
	}{
		{7, 12, true}, {8, 12, false}, {20, 12, false}, {21, 12, true}, {22, 12, true},
		{12, 7, true}, {12, 20, false}, {12, 21, true},
	} {
		m := secondRuleMap(t, func(b []byte, p func(uint32) int) {
			binary.LittleEndian.PutUint32(b[p(4)+alm.ObjectX:], cell(c.x))
			binary.LittleEndian.PutUint32(b[p(4)+alm.ObjectY:], cell(c.y))
		})
		rows := 0
		for _, f := range ofRule(findings(t, x, m, "second.alm"), "structure-border") {
			if f.Index == 0 {
				rows++
			}
		}
		if (rows == 1) != c.warn {
			t.Errorf("a 3x3 Shop at %d,%d: %d warnings, want warned %v", c.x, c.y, rows, c.warn)
		}
	}
}

// secondStockCounts makes the stock of Shop 0, lets patch change the saved
// bytes, deletes structure del and answers the type-11b count that remains.
func secondStockCounts(t *testing.T, shop func(b []byte, p func(uint32) int), patch func(b []byte, p func(uint32) int), del int) uint32 {
	t.Helper()
	e := secondRuleMap(t, shop)
	if _, err := e.AddStock(mapedit.KindStructure, 0); err != nil {
		t.Fatal(err)
	}
	b := e.Bytes()
	patch(b, secondPayloads(b))
	e, err := mapedit.New(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Delete(mapedit.KindStructure, del); err != nil {
		t.Fatal(err)
	}
	out, err := e.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	m, err := alm.OpenFormat(out, alm.SecondFormat)
	if err != nil {
		t.Fatal(err)
	}
	return m.Meta.Count11[1]
}

func wordsFile(t *testing.T, lang string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "words", "text", lang, "strings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func noPatch([]byte, func(uint32) int) {}

// Deleting a structure that is no Shop leaves a stock entry that is bound to
// no Shop, whatever id it names.
func TestSecondStructureDeleteKeepsAStockEntryNoShopUses(t *testing.T) {
	bind := func(b []byte, p func(uint32) int) { binary.LittleEndian.PutUint32(b[p(11):], 2) }
	if n := secondStockCounts(t, noPatch, bind, 1); n != 1 {
		t.Fatalf("deleting structure 1 left %d type-11b entries, want 1", n)
	}
}

// A Shop whose identity word has its top bit set loses the stock K made for
// it, which names the id sign-extended.
func TestSecondShopDeleteCutsItsStockWhenTheIdentityIsHigh(t *testing.T) {
	high := func(b []byte, p func(uint32) int) { binary.LittleEndian.PutUint16(b[p(4)+alm.ObjectIdentity:], 0x8001) }
	if n := secondStockCounts(t, high, noPatch, 0); n != 0 {
		t.Fatalf("deleting the Shop left %d type-11b entries, want 0", n)
	}
}

// The second game's row gives K its own words, in both languages.
func TestSecondHostGivesTheShopWordsForK(t *testing.T) {
	x := secondTestInspector(t)
	d, err := x.inspect(secondFixtureMap(), "second.alm")
	if err != nil {
		t.Fatal(err)
	}
	pick, made := d.Edits.(*mapInspectionEdits).StockWords()
	if pick != "editor.stock.selectshop" || made != "editor.stock.createdshop" {
		t.Fatalf("StockWords = %q, %q", pick, made)
	}
	for _, lang := range []string{"en", "ru"} {
		for _, id := range []string{pick, made} {
			if !strings.Contains(string(wordsFile(t, lang)), `"`+id+`"`) {
				t.Errorf("%s has no word %s", lang, id)
			}
		}
	}
}

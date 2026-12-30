package mapload

import (
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/rowtable"
)

func TestItemPriceEditionRows(t *testing.T) {
	var count int
	for _, table := range rowtable.Tables() {
		if table.Field != "ItemPrices" {
			continue
		}
		count++
		for _, g := range base.Games() {
			if name := g.Edition().ItemPrices; name == "" || !table.Has(name) {
				t.Errorf("%s names %q, supply an item price row for the edition", g, name)
			}
		}
	}
	if count != 1 {
		t.Errorf("register one item price table for the edition check, got %d", count)
	}
	if row := itemPriceRow(nil); row.RowScrolls || row.Cap != 9_999_999 {
		t.Errorf("keep the first game scroll rule and price cap without a table, got %+v", row)
	}
	defer func() {
		if recover() == nil {
			t.Error("reject an unnamed item price row on an explicit edition")
		}
	}()
	itemPriceRow(&Table{Edition: &base.Edition{}})
}

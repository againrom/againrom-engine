package game

import (
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

// itemSet names carried items as data: by code, or by a word of the installed
// row name, everywhere or in a network game only.
type itemSet struct {
	codes                   []data.ItemCode
	classes, networkClasses []string
}

// names reports whether s names the carried item of code.
func (s itemSet) names(table *mapload.Table, code data.ItemCode, network bool) bool {
	return slices.Contains(s.codes, code) || mapload.MagicItemRowHolds(table, code, s.classes...) ||
		network && mapload.MagicItemRowHolds(table, code, s.networkClasses...)
}

// firstDocumentCodes are the codes the first game's documents gate admits
// (ITEM-DOC-053).
func firstDocumentCodes() (codes []data.ItemCode) {
	for c := range 1 << 16 {
		if code := data.ItemCode(c); data.RaisesDocuments(code) {
			codes = append(codes, code)
		}
	}
	return codes
}

// secondQuestDocumentCode is the second game's Quest Documents, the one item
// that opens its documents panel (R2-ENGINE-5377).
const secondQuestDocumentCode data.ItemCode = 0x0e4d

// secondPackHolds: no drag lifts a Crown or the Documents off the second
// game's mission strip, nor a Treasure in a network game (R2-ENGINE-5670).
var secondPackHolds = itemSet{classes: []string{"Crown", "Documents"}, networkClasses: []string{"Treasure"}}

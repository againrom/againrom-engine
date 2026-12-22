package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

// secondQuestDocumentCode is the second game's Quest Documents, the one item
// that opens its documents panel (R2-ENGINE-5377).
const secondQuestDocumentCode data.ItemCode = 0x0e4d

func secondOpensDocuments(code data.ItemCode) bool { return code == secondQuestDocumentCode }

// secondPackFixed: no drag lifts a Crown or the Documents off the mission
// strip, nor a Treasure in a network game (R2-ENGINE-5670).
func secondPackFixed(table *mapload.Table, code data.ItemCode, network bool) bool {
	return mapload.MagicItemRowHolds(table, code, "Crown", "Documents") || network && mapload.MagicItemRowHolds(table, code, "Treasure")
}

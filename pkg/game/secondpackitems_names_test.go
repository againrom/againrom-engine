package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
)

func secondPackFixed(table *mapload.Table, code data.ItemCode, network bool) bool {
	return secondGameFiles.packHolds.names(table, code, network)
}

func secondOpensDocuments(code data.ItemCode) bool {
	return secondGameFiles.documents.names(nil, code, false)
}

package mod

import (
	"slices"
	"strings"
)

// header is the table's header as its file writes it.
func (t tomlTable) header() string {
	if t.array {
		return "[[" + t.name + "]]"
	}
	return "[" + t.name + "]"
}

// rowTables is the tables of a data file, the one reader shell of every kind's
// file. holds are the headers of the tables the file holds: "[[name]]" for a
// row, "[name]" for a table that stands once. A key outside a table and a
// table holds does not list are refused at their line.
func rowTables(file string, data []byte, holds ...string) ([]tomlTable, error) {
	return rowTablesWith(file, data, tomlOptions{arrays: true}, holds...)
}

// rowTablesWith is rowTables with the options o of the file's reader.
func rowTablesWith(file string, data []byte, o tomlOptions, holds ...string) ([]tomlTable, error) {
	tables, err := parseTOMLWith(data, o)
	if err != nil {
		return nil, fileError(file, err)
	}
	if len(tables[0].pairs) != 0 {
		p := tables[0].pairs[0]
		return nil, badAt(file, p.line, "outside", "%s is outside a table (this file holds %s)", p.key, strings.Join(holds, ", "))
	}
	for _, t := range tables[1:] {
		if !slices.Contains(holds, t.header()) {
			return nil, badAt(file, t.line, "unknowntable", "unknown table %q (this file holds %s)", t.name, strings.Join(holds, ", "))
		}
	}
	return tables[1:], nil
}

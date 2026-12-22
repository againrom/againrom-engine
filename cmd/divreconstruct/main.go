// Command divreconstruct proves that a move of the divergence ledger lost no
// row: it reads every row's nine cells from an old and a new ledger, live and
// closed, and reports the ids present on only one side and the ids whose cells
// differ. Either side is a ledger directory or one file in the row format.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"againrom/internal/divledger"
)

// read returns the rows of one ledger file, or of every .md file under a
// directory.
func read(path string) ([]divledger.Row, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return divledger.ParseFile(path)
	}
	rows, err := divledger.ParseTree(path)
	if err != nil {
		return nil, err
	}
	closed := filepath.Join(path, divledger.Closed)
	if _, err := os.Stat(closed); err != nil {
		return rows, nil
	}
	more, err := divledger.ParseFile(closed)
	return append(rows, more...), err
}

func byID(rows []divledger.Row) map[string]divledger.Row {
	m := make(map[string]divledger.Row, len(rows))
	for _, r := range rows {
		m[r.ID()] = r
	}
	return m
}

func sortedKeys(m map[string]divledger.Row) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func main() {
	oldPath := flag.String("old", "", "the old ledger, a directory or one file (required)")
	newDir := flag.String("new", divledger.Dir, "the new ledger, a directory or one file")
	flag.Parse()

	if *oldPath == "" {
		fmt.Fprintln(os.Stderr, "divreconstruct: -old is required")
		os.Exit(2)
	}

	oldRows, err := read(*oldPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "divreconstruct: reading -old %s: %v\n", *oldPath, err)
		os.Exit(2)
	}
	newRows, err := read(*newDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "divreconstruct: reading -new %s: %v\n", *newDir, err)
		os.Exit(2)
	}

	oldByID := byID(oldRows)
	newByID := byID(newRows)

	fmt.Printf("divreconstruct: old=%s (%d rows), new=%s (%d rows)\n\n",
		*oldPath, len(oldRows), *newDir, len(newRows))

	var onlyOld, onlyNew []string
	for id := range oldByID {
		if _, ok := newByID[id]; !ok {
			onlyOld = append(onlyOld, id)
		}
	}
	for id := range newByID {
		if _, ok := oldByID[id]; !ok {
			onlyNew = append(onlyNew, id)
		}
	}
	sort.Strings(onlyOld)
	sort.Strings(onlyNew)

	fmt.Printf("only in OLD (%d): %s\n", len(onlyOld), strings.Join(onlyOld, ", "))
	fmt.Printf("only in NEW (%d): %s\n", len(onlyNew), strings.Join(onlyNew, ", "))
	fmt.Println()

	type diff struct {
		id      string
		columns []string
	}
	var diffs []diff
	for _, id := range sortedKeys(oldByID) {
		nr, ok := newByID[id]
		if !ok {
			continue
		}
		or := oldByID[id]
		var changed []string
		for _, col := range divledger.Columns {
			if or.Cell(col) != nr.Cell(col) {
				changed = append(changed, col)
			}
		}
		if len(changed) > 0 {
			diffs = append(diffs, diff{id: id, columns: changed})
		}
	}

	fmt.Printf("cell-level differences on ids present in both (%d):\n", len(diffs))
	for _, d := range diffs {
		fmt.Printf("  %s: %s\n", d.id, strings.Join(d.columns, ", "))
	}
	fmt.Println()
	fmt.Printf("summary: %d only-old, %d only-new, %d common ids with cell diffs, %d common ids identical\n",
		len(onlyOld), len(onlyNew), len(diffs), len(oldByID)-len(onlyOld)-len(diffs))
}

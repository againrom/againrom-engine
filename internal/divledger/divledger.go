// Package divledger is the one reader of the divergence ledger: the
// `| DIV-NNNN | ... |` rows under docs/divergences/<state>/<game>/ and in
// closed.md, in the row format docs/divergences/README.md states.
//
// Esplit is the algorithm of the `esplit` awk function in the seat-owned
// pipeline/check-div-claims.sh, which this repository cannot edit, so the two
// never disagree about where a cell ends.
//
// DIV-237
package divledger

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Dir is the ledger's directory under the module root, Closed the file in it
// that holds the closed rows.
const (
	Dir    = "docs/divergences"
	Closed = "closed.md"
)

// States and Games name the two folder levels of the ledger's area files.
var (
	States = []string{"owner-accepted", "accepted", "unknown"}
	Games  = []string{"base", "rom1", "rom2"}
)

// Columns lists the nine cells every ledger row carries, in order.
var Columns = []string{
	"ID",
	"Subsystem",
	"Owner directive",
	"ROM1 behaviour (claims)",
	"Implemented behaviour",
	"Type",
	"Reason",
	"Revisit condition",
	"Status",
}

// IDPattern matches a divergence id anywhere in free text, for scanning a
// citing document (a `.go` comment, another `.md` file) rather than a ledger
// row itself. It intentionally allows three or four digits: the ledger's own
// ids run from DIV-001 into four digits, and a citation is never zero-padded
// to a fixed width.
var IDPattern = regexp.MustCompile(`DIV-[0-9]{3,4}`)

// Row is one parsed divergence-ledger row plus where it came from.
type Row struct {
	File    string // path Row was read from, as given to ParseFile
	Section string // the "## " heading in force when the row appeared, or ""
	Line    int    // 1-based line number within File
	Cells   map[string]string
}

// ID returns the row's own ID cell (its "DIV-" plus digits identifier).
func (r Row) ID() string { return r.Cells["ID"] }

// Cell returns a named cell's value, or "" for a column the row's own section
// header did not declare (a header that dropped a column reports absence
// rather than reading the wrong cell for it).
func (r Row) Cell(name string) string { return r.Cells[name] }

// noDirective holds the Owner directive cells that state no directive.
var noDirective = []string{"", "-", "--", "—", "–", "none"}

// State returns the state folder the row's Type, Status and Owner directive
// cells name, or "closed" for a row that belongs in closed.md.
func (r Row) State() (string, error) {
	typ, status := r.Cell("Type"), r.Cell("Status")
	if !slices.Contains([]string{"UNKNOWN", "CONFLICT", "DEVIATION", "HOTFIX", "FIDELITY-DEBT"}, typ) ||
		!slices.Contains([]string{"OPEN", "ACCEPTED", "CLOSED"}, status) {
		return "", fmt.Errorf("Type %q or Status %q is not in the row format", typ, status)
	}
	switch {
	case status == "CLOSED":
		return "closed", nil
	case status == "ACCEPTED" && !slices.Contains(noDirective, strings.ToLower(r.Cell("Owner directive"))):
		return "owner-accepted", nil
	case status == "OPEN" && typ == "UNKNOWN":
		return "unknown", nil
	}
	return "accepted", nil
}

// Esplit splits a markdown table row on a `|` NOT preceded by `\`, matching
// `pipeline/check-div-claims.sh`'s own `esplit` awk function: an escaped pipe
// is parked on a byte no ledger row contains (U+0001) before the split and
// restored in every resulting field afterward. A `| a | b |`-shaped row
// yields a leading and trailing empty field the same way awk's FS="|" split
// does; ParseFile drops both, matching that script's own `nf - 2` cell count.
func Esplit(line string) []string {
	protected := strings.ReplaceAll(line, `\|`, "\x01")
	parts := strings.Split(protected, "|")
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(p, "\x01", `\|`)
	}
	return parts
}

// cell trims a split field the way check-div-claims.sh's own `cell()` does.
func cell(s string) string {
	return strings.TrimSpace(s)
}

// ParseFile reads one ledger-format markdown file: zero or more `## ` section
// headings, and zero or more `| DIV-NNNN | ... |` data rows. Cells map onto
// Columns by fixed position, as check-div-claims.sh reads them, so a row
// before its table's header line is still read. A row whose cell count is not
// len(Columns) is an error naming file, line and count: a shifted cell would
// otherwise pass a neighbour's text off as Status.
func ParseFile(path string) ([]Row, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var (
		rows    []Row
		section string
		lineNo  int
	)
	want := len(Columns)

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<22)
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(line), "| DIV-") {
			continue
		}
		fields := Esplit(line)
		got := len(fields) - 2
		if got != want {
			return nil, fmt.Errorf("divledger: %s:%d has %d cells, expected %d (Columns)",
				path, lineNo, got, want)
		}
		cells := make(map[string]string, want)
		for i, name := range Columns {
			cells[name] = cell(fields[i+1])
		}
		rows = append(rows, Row{File: path, Section: section, Line: lineNo, Cells: cells})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

// Files returns the slash-separated path, relative to dir, of every area file
// under dir, in path order: each .md file but the index and the closed rows.
func Files(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if rel = filepath.ToSlash(rel); err == nil && rel != "README.md" && rel != Closed {
			out = append(out, rel)
		}
		return err
	})
	if err == nil && len(out) == 0 {
		err = fmt.Errorf("divledger: no area file under %s", dir)
	}
	return out, err
}

// ParseTree reads the live rows of every area file under dir as one table.
func ParseTree(dir string) ([]Row, error) {
	files, err := Files(dir)
	if err != nil {
		return nil, err
	}
	var all []Row
	for _, f := range files {
		rs, err := ParseFile(filepath.Join(dir, f))
		if err != nil {
			return nil, err
		}
		all = append(all, rs...)
	}
	return all, nil
}

// FindIDs returns every distinct DIV-NNNN id IDPattern matches in text, in
// first-seen order.
func FindIDs(text string) []string {
	matches := IDPattern.FindAllString(text, -1)
	seen := make(map[string]bool, len(matches))
	var out []string
	for _, m := range matches {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

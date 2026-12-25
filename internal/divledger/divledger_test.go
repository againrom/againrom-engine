package divledger

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// repoRoot resolves the module root from the test binary's own working
// directory (`go test` runs a package's tests with that package's own
// directory as cwd), not from runtime.Caller: -trimpath -- which
// `go test -trimpath -count=1 ./...` always passes -- rewrites source paths
// embedded in debug info to their module-relative form, so
// runtime.Caller(0) does not return a real filesystem path to walk from
// under that flag.
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("divledger: os.Getwd: %v", err)
	}
	// this package is internal/divledger
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

const splitAreaCeiling = 60000

// ledger returns the ledger's directory and its rows.
func ledger(t *testing.T) (dir string, rows []Row) {
	t.Helper()
	dir = filepath.Join(repoRoot(t), filepath.FromSlash(Dir))
	rows, err := ParseTree(dir)
	if err != nil {
		t.Fatalf("ParseTree: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("divledger: parsed no rows")
	}
	return dir, rows
}

// TestLedgerRowsUnique checks that every row lies in the state folder its cells
// name, under one of the games, and that its id is unique over all folders.
func TestLedgerRowsUnique(t *testing.T) {
	dir, rows := ledger(t)
	seen := map[string]string{}
	for _, r := range rows {
		rel, err := filepath.Rel(dir, r.File)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		if prior, ok := seen[r.ID()]; ok {
			t.Errorf("%s stands in both %s and %s", r.ID(), prior, rel)
		}
		seen[r.ID()] = rel
		at := strings.Split(rel, "/")
		if len(at) != 3 || !slices.Contains(States, at[0]) || !slices.Contains(Games, at[1]) {
			t.Errorf("%s lies in %s, not in a <state>/<game>/ folder", r.ID(), rel)
			continue
		}
		state, err := r.State()
		switch {
		case err != nil:
			t.Errorf("%s in %s: %v", r.ID(), rel, err)
		case state != at[0]:
			t.Errorf("%s lies in %s; its cells name the folder %s/%s", r.ID(), rel, state, at[1])
		}
	}
}

func TestLedgerAreaFileSizeCeiling(t *testing.T) {
	dir := filepath.Join(repoRoot(t), filepath.FromSlash(Dir))
	files, err := Files(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		info, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > splitAreaCeiling {
			t.Errorf("%s holds %d bytes, over the %d-byte ceiling", f, info.Size(), splitAreaCeiling)
		}
	}
}

// skipCitationDirs names top-level directories under the module root this
// test does not walk for .go files: .git carries no source, and knowledge/
// is a separate pinned submodule (the public research snapshot) whose own
// .go tools are not this repository's citations of this repository's own
// ledger.
var skipCitationDirs = map[string]bool{
	".git":      true,
	"knowledge": true,
}

// TestLedgerCitationsResolve checks that every DIV-NNNN id referenced in a
// .go file under the module has a row in the ledger.
func TestLedgerCitationsResolve(t *testing.T) {
	root := repoRoot(t)
	_, rows := ledger(t)
	known := map[string]bool{}
	for _, r := range rows {
		known[r.ID()] = true
	}

	cited := map[string][]string{} // id -> citing file(s)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipCitationDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, id := range FindIDs(string(data)) {
			cited[id] = append(cited[id], rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}

	var unresolved []string
	for id, files := range cited {
		if known[id] {
			continue
		}
		unresolved = append(unresolved, id+" (cited by "+strings.Join(files, ", ")+")")
	}
	if len(unresolved) > 0 {
		sort.Strings(unresolved)
		t.Fatalf("divledger: %d .go citation(s) cite a number with no ledger row:\n  %s",
			len(unresolved), strings.Join(unresolved, "\n  "))
	}

}

var experimentID = regexp.MustCompile(`EXP-[0-9]{4}`)

func TestLedgerRowsCiteNoExperiment(t *testing.T) {
	_, rows := ledger(t)
	data, err := os.ReadFile(filepath.Join("testdata", "experiment-citation-allowlist.txt"))
	if err != nil {
		t.Fatalf("allow-list: %v", err)
	}
	allowed := map[string]bool{}
	for _, f := range strings.Fields(string(data)) {
		allowed[f] = true
	}
	cites := map[string]bool{}
	for _, r := range rows {
		for _, name := range Columns {
			if experimentID.MatchString(r.Cell(name)) {
				cites[r.ID()] = true
			}
		}
	}
	for id := range cites {
		if !allowed[id] {
			t.Errorf("%s names an experiment id; cite the promoted claim instead", id)
		}
	}
	for id := range allowed {
		if !cites[id] {
			t.Errorf("%s no longer names an experiment id; remove it from the allow-list", id)
		}
	}
}

// TestIndexListsEveryAreaFile checks that the index names exactly the files of
// the ledger, so a file split at the size ceiling cannot ship without its entry.
func TestIndexListsEveryAreaFile(t *testing.T) {
	dir := filepath.Join(repoRoot(t), filepath.FromSlash(Dir))
	files, err := Files(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, m := range regexp.MustCompile("(?m)^\\| `"+Dir+"/([^`]+)` \\|$").FindAllStringSubmatch(string(data), -1) {
		listed = append(listed, m[1])
	}
	for _, name := range files {
		if !slices.Contains(listed, name) {
			t.Errorf("%s is not listed in %s/README.md", name, Dir)
		}
	}
	for _, name := range listed {
		if !slices.Contains(files, name) {
			t.Errorf("%s/README.md lists %s, which does not exist", Dir, name)
		}
	}
}

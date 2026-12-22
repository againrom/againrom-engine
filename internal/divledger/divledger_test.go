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

// ledger returns the ledger's directory, its live rows and its closed rows.
func ledger(t *testing.T) (dir string, live, closed []Row) {
	t.Helper()
	dir = filepath.Join(repoRoot(t), filepath.FromSlash(Dir))
	live, err := ParseTree(dir)
	if err != nil {
		t.Fatalf("ParseTree: %v", err)
	}
	closed, err = ParseFile(filepath.Join(dir, Closed))
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if len(live) == 0 || len(closed) == 0 {
		t.Fatalf("divledger: parsed %d live and %d closed rows", len(live), len(closed))
	}
	return dir, live, closed
}

// TestLedgerRowsUnique checks that every live row lies in the state folder its
// cells name, under one of the games, and that its id is unique over all
// folders and closed.md.
func TestLedgerRowsUnique(t *testing.T) {
	dir, live, closed := ledger(t)
	seen := map[string]string{}
	for i, r := range append(live[:len(live):len(live)], closed...) {
		rel, err := filepath.Rel(dir, r.File)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		if prior, ok := seen[r.ID()]; ok {
			t.Errorf("%s stands in both %s and %s", r.ID(), prior, rel)
		}
		seen[r.ID()] = rel
		if i >= len(live) {
			continue
		}
		at := strings.Split(rel, "/")
		if len(at) != 3 || !slices.Contains(States, at[0]) || !slices.Contains(Games, at[1]) {
			t.Errorf("%s lies in %s, not in a <state>/<game>/ folder", r.ID(), rel)
			continue
		}
		state, err := r.State()
		switch {
		case err != nil:
			t.Errorf("%s in %s: %v", r.ID(), rel, err)
		case state == "closed":
			t.Errorf("%s in %s is CLOSED; it belongs in %s", r.ID(), rel, Closed)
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

// DIV-1261
var preExistingCitationGaps = map[string]bool{
	"DIV-067":  true,
	"DIV-101":  true,
	"DIV-223":  true,
	"DIV-1262": true,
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
// .go file under the module resolves to a row of the ledger, live or closed,
// except the documented preExistingCitationGaps above.
func TestLedgerCitationsResolve(t *testing.T) {
	root := repoRoot(t)
	_, live, closed := ledger(t)
	known := map[string]bool{}
	for _, r := range append(live, closed...) {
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
		if preExistingCitationGaps[id] {
			continue
		}
		unresolved = append(unresolved, id+" (cited by "+strings.Join(files, ", ")+")")
	}
	if len(unresolved) > 0 {
		sort.Strings(unresolved)
		t.Fatalf("divledger: %d .go citation(s) resolve to no ledger row and are not in preExistingCitationGaps:\n  %s",
			len(unresolved), strings.Join(unresolved, "\n  "))
	}

	// Every documented gap must still actually be a gap. If a later story adds
	// the missing row, the allowlist itself goes stale in the direction that
	// hides nothing (a resolved id sitting in the allowlist is inert), but a
	// stale entry naming an id no .go file cites any more is worth surfacing
	// so the allowlist does not silently outlive its own reason.
	for id := range preExistingCitationGaps {
		if _, ok := cited[id]; !ok {
			t.Logf("divledger: preExistingCitationGaps names %s, but no .go file cites it any more; consider removing the entry", id)
		}
	}
}

var experimentID = regexp.MustCompile(`EXP-[0-9]{4}`)

func TestLedgerRowsCiteNoExperiment(t *testing.T) {
	_, rows, _ := ledger(t)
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
	for _, name := range append(files, Closed) {
		if !slices.Contains(listed, name) {
			t.Errorf("%s is not listed in %s/README.md", name, Dir)
		}
	}
	for _, name := range listed {
		if name != Closed && !slices.Contains(files, name) {
			t.Errorf("%s/README.md lists %s, which does not exist", Dir, name)
		}
	}
}

package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// loadSources is the one loader of a check's source set: every file under dirs
// of root that keep admits, keyed by slash path from root. The knowledge
// snapshot and dot directories are not part of the tree.
func loadSources(root string, keep func(rel string) bool, dirs ...string) (map[string]string, error) {
	out := make(map[string]string)
	for _, dir := range dirs {
		start := filepath.Join(root, filepath.FromSlash(dir))
		err := filepath.WalkDir(start, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if path != start && (rel == "knowledge" || strings.HasPrefix(d.Name(), ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if !keep(rel) {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = string(b)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func goFile(rel string) bool { return strings.HasSuffix(rel, ".go") }

// productionGo admits the Go files a build compiles: no test file and nothing
// under testdata.
func productionGo(rel string) bool {
	return goFile(rel) && !strings.HasSuffix(rel, "_test.go") && !inTestdata(rel)
}

func inTestdata(rel string) bool { return strings.Contains("/"+rel, "/testdata/") }

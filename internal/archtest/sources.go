package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The checks read and parse source through this file only.

// sourceFiles is the one FileSet of each check's.
var sourceFiles = token.NewFileSet()

// Only the module under test is remembered: fixture trees change.
var sharedRoot = sync.OnceValue(func() string {
	dir, err := filepath.Abs(".")
	if err != nil {
		return ""
	}
	root, err := FindModuleRoot(dir)
	if err != nil {
		return ""
	}
	return root
})

func sharedRel(path string) (abs, rel string, ok bool) {
	abs, err := filepath.Abs(path)
	if err != nil || sharedRoot() == "" {
		return "", "", false
	}
	rel, err = filepath.Rel(sharedRoot(), abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", false
	}
	return abs, filepath.ToSlash(rel), true
}

var (
	sourceMu    sync.Mutex
	sourceBytes = map[string][]byte{}
	sourceWalks = map[string][]string{}
	sourceTrees = map[sourceKey]sourceTree{}
)

type sourceKey struct{ name, src string }

type sourceTree struct {
	file *ast.File
	err  error
}

// The caller does not write the bytes.
func readSource(path string) ([]byte, error) {
	abs, _, shared := sharedRel(path)
	if !shared {
		return os.ReadFile(path)
	}
	sourceMu.Lock()
	defer sourceMu.Unlock()
	if b, ok := sourceBytes[abs]; ok {
		return b, nil
	}
	b, err := os.ReadFile(abs)
	if err == nil {
		sourceBytes[abs] = b
	}
	return b, err
}

// One tree per name and source; no check writes it.
func parseSource[S ~string | ~[]byte](name string, src S) (*ast.File, error) {
	key := sourceKey{name, string(src)}
	sourceMu.Lock()
	defer sourceMu.Unlock()
	t, ok := sourceTrees[key]
	if !ok {
		t.file, t.err = parser.ParseFile(sourceFiles, name, key.src, parser.ParseComments)
		sourceTrees[key] = t
	}
	return t.file, t.err
}

func parseDiskSource(path string) (*ast.File, error) {
	src, err := readSource(path)
	if err != nil {
		return nil, err
	}
	name := path
	if _, rel, shared := sharedRel(path); shared {
		name = rel
	}
	return parseSource(name, src)
}

// The knowledge snapshot and dot directories are left out.
func walkFiles(root, start string) ([]string, error) {
	abs, _, shared := sharedRel(start)
	key := root + "\x00" + start
	if shared {
		key = abs
		sourceMu.Lock()
		defer sourceMu.Unlock()
		if files, ok := sourceWalks[key]; ok {
			return files, nil
		}
	}
	var files []string
	err := filepath.WalkDir(start, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(start, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != start && (d.Name() == "knowledge" && filepath.Dir(path) == filepath.Clean(root) || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	if shared {
		sourceWalks[key] = files
	}
	return files, nil
}

type sourceFile struct {
	Rel string
	Src []byte
}

// Every check takes its sources here, in walk order.
func sourceList(root string, keep func(rel string) bool, dirs ...string) ([]sourceFile, error) {
	var out []sourceFile
	for _, dir := range dirs {
		start := filepath.Join(root, filepath.FromSlash(dir))
		files, err := walkFiles(root, start)
		if err != nil {
			return nil, err
		}
		prefix, err := filepath.Rel(root, start)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			rel := file
			if p := filepath.ToSlash(prefix); p != "." {
				rel = p + "/" + file
			}
			if !keep(rel) {
				continue
			}
			src, err := readSource(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			out = append(out, sourceFile{rel, src})
		}
	}
	return out, nil
}

func loadSources(root string, keep func(rel string) bool, dirs ...string) (map[string]string, error) {
	files, err := sourceList(root, keep, dirs...)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[f.Rel] = string(f.Src)
	}
	return out, nil
}

func goFile(rel string) bool { return strings.HasSuffix(rel, ".go") }

func testGo(rel string) bool { return strings.HasSuffix(rel, "_test.go") }

// shippedGo keeps testdata.
func shippedGo(rel string) bool { return goFile(rel) && !testGo(rel) }

// productionGo is what a build compiles.
func productionGo(rel string) bool { return shippedGo(rel) && !inTestdata(rel) }

func inTestdata(rel string) bool { return strings.Contains("/"+rel, "/testdata/") }

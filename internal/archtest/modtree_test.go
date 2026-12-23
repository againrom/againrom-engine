package archtest

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestModTreePathsHaveOneTable(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	table := filepath.Join(root, "pkg", "mod", "kinds.go")
	parse := func(p string) *ast.File {
		f, err := parseDiskSource(p)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	paths := map[string]bool{}
	f := parse(table)
	for _, decl := range f.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			for _, value := range v.Values {
				if b, ok := value.(*ast.BasicLit); ok && b.Kind == token.STRING {
					s, _ := strconv.Unquote(b.Value)
					if strings.Contains(s, "/") || strings.Contains(s, ".toml") || strings.Contains(s, ".star") || strings.Contains(s, ".md") || v.Names[0].Name == "FilesDir" || v.Names[0].Name == "MapsFolder" {
						paths[s] = true
					}
				}
			}
		}
	}
	if len(paths) < 18 {
		t.Fatalf("only %d table paths", len(paths))
	}
	list, err := sourceList(root, func(rel string) bool {
		return productionGo(rel) && !strings.Contains("/"+rel, "/vendor/")
	}, ".")
	for _, f := range list {
		p := filepath.Join(root, filepath.FromSlash(f.Rel))
		if p == table {
			continue
		}
		for _, decl := range parse(p).Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, spec := range g.Specs {
				v := spec.(*ast.ValueSpec)
				for _, value := range v.Values {
					if b, ok := value.(*ast.BasicLit); ok && b.Kind == token.STRING {
						s, _ := strconv.Unquote(b.Value)
						if p == filepath.Join(root, "pkg", "game", "mapinspectionedit.go") && v.Names[0].Name == "editorMapsFolder" {
							continue
						} // Profile folder, outside a mod.
						if paths[s] {
							t.Errorf("tree path %q is declared outside pkg/mod/kinds.go: %s", s, p)
						}
					}
				}
			}
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestModRowReferencesUseReaderResolvers(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file string
		want []string
		deny []string
	}{
		{"pkg/mod/treedescription.go", []string{"modFilePath", "missionPath", "TownArtFiles"}, []string{"Keys", "ReplaceAll", "MustCompile"}},
		{"pkg/mod/tree.go", []string{"modFilePath"}, nil},
		{"pkg/mod/towns.go", []string{"Keys", "Path"}, []string{"modFilePath"}},
		{"pkg/game/townlayer.go", []string{"TownArtFiles"}, nil},
		{"pkg/mod/missions.go", []string{"missionPath"}, nil},
	} {
		f, err := parseDiskSource(filepath.Join(root, filepath.FromSlash(tc.file)))
		if err != nil {
			t.Fatal(err)
		}
		calls := map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fn := c.Fun.(type) {
			case *ast.Ident:
				calls[fn.Name] = true
			case *ast.SelectorExpr:
				calls[fn.Sel.Name] = true
			}
			return true
		})
		for _, name := range tc.want {
			if !calls[name] {
				t.Errorf("%s must use %s", tc.file, name)
			}
		}
		for _, name := range tc.deny {
			if calls[name] {
				t.Errorf("%s duplicates the reader's resolver through %s", tc.file, name)
			}
		}
	}
}

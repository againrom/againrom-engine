package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMissionHeroHasOneConstructor states that the mission hero record is
// built with values only in newMissionHero, and that the separate copies of its
// pieces the record replaced do not come back as struct fields or functions of
// pkg/game.
func TestMissionHeroHasOneConstructor(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "game", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	removedFields := map[string]bool{"guestDir": true, "guestFace": true, "heroDir": true, "heroFace": true, "playerFace": true, "guestHero": true}
	removedFuncs := map[string]bool{"guestHeroFigure": true, "guestHeroTraits": true, "heroDir": true}
	for _, path := range files {
		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && removedFuncs[fn.Name.Name] {
				t.Errorf("%s: func %s is a removed copy of the mission hero record", base, fn.Name.Name)
			}
			name := ""
			if ok {
				name = fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.StructType:
					for _, fld := range x.Fields.List {
						for _, id := range fld.Names {
							if removedFields[id.Name] {
								t.Errorf("%s: struct field %s is a removed copy of the mission hero record", base, id.Name)
							}
						}
					}
				case *ast.CompositeLit:
					if id, ok := x.Type.(*ast.Ident); ok && id.Name == "missionHero" && len(x.Elts) > 0 && name != "newMissionHero" {
						t.Errorf("%s: %s builds a missionHero; the record has one constructor, newMissionHero", base, name)
					}
				}
				return true
			})
		}
	}
}

package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The calls of ReadIn in pkg/mod outside the picture read: the town row's own
// picture and description and the mission map.
var modReadInOutside = map[string]int{
	"pkg/mod/kindread.go": 2,
	"pkg/mod/missions.go": 2,
}

// A row picture of a mod file is read by readPicture and nowhere else, and a
// TOML string is written by writeString; strconv.Quote writes Go escapes TOML
// does not read, and only the digest line and a hint text use it.
func TestModPictureReadAndStringWriteOnce(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadRandomnessSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files["pkg/mod/pictureread.go"]; !ok {
		t.Fatal("pkg/mod/pictureread.go is missing; the scan guards nothing")
	}
	fset := token.NewFileSet()
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/mod/") || strings.Contains(name[len("pkg/mod/"):], "/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		readIn, quote := 0, 0
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if s.Sel.Name == "ReadIn" {
				readIn++
			}
			if p, ok := s.X.(*ast.Ident); ok && p.Name == "strconv" && s.Sel.Name == "Quote" {
				quote++
			}
			return true
		})
		want := modReadInOutside[name]
		if name == "pkg/mod/pictureread.go" {
			want = 1
		}
		if readIn != want {
			t.Errorf("%s calls ReadIn %d times, want %d: a row picture is read by readPicture", name, readIn, want)
		}
		if quote != 0 && name != "pkg/mod/digest.go" && name != "pkg/mod/guestrows.go" {
			t.Errorf("%s calls strconv.Quote: a TOML string is written by writeString", name)
		}
	}
}

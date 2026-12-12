package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A new kind of added item row is an ItemKind, not a list of its own.
func TestAddedItemRowsAreOneList(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "pkg", "mod", "items.go"), nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var lists []string
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok || spec.Name.Name != "ItemData" {
			return true
		}
		found = true
		for _, f := range spec.Type.(*ast.StructType).Fields.List {
			arr, ok := f.Type.(*ast.ArrayType)
			if !ok {
				continue
			}
			if elem, ok := arr.Elt.(*ast.Ident); ok && elem.Name != "string" {
				for _, name := range f.Names {
					lists = append(lists, name.Name+" "+elem.Name)
				}
			}
		}
		return false
	})
	if !found {
		t.Fatal("pkg/mod/items.go declares no ItemData; the scan guards nothing")
	}
	if want := []string{"Rows ItemRow", "Changes ItemChange"}; !slices.Equal(lists, want) {
		t.Errorf("ItemData's record lists are %q, want %q", lists, want)
	}
}

package archtest

import (
	"go/ast"
	"sort"
	"strings"
	"testing"
)

// positionNames are the names a read position over bytes goes by.
var positionNames = map[string]bool{"p": true, "pos": true, "off": true, "offset": true, "at": true, "cur": true, "cursor": true}

// TestSavReadersUseTheByteCursor fails on a struct in the SAV, data.bin or
// 16-bit sprite decoders that pairs a []byte field with an int position field
// (positionNames): a position kept beside the bytes is a second bounded
// reader. Those readers embed bytecursor.Cursor instead.
func TestSavReadersUseTheByteCursor(t *testing.T) {
	_, files := pathSources(t, "pkg/formats/sav", "pkg/formats/databin", "pkg/formats/spr16")
	var found []string
	for rel, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			var bytes, position bool
			for _, field := range st.Fields.List {
				switch typ := field.Type.(type) {
				case *ast.ArrayType:
					if id, ok := typ.Elt.(*ast.Ident); ok && typ.Len == nil && id.Name == "byte" && len(field.Names) > 0 {
						bytes = true
					}
				case *ast.Ident:
					for _, name := range field.Names {
						if typ.Name == "int" && positionNames[strings.ToLower(name.Name)] {
							position = true
						}
					}
				}
			}
			if bytes && position {
				found = append(found, rel+": "+spec.Name.Name)
			}
			return true
		})
	}
	sort.Strings(found)
	for _, f := range found {
		t.Errorf("%s keeps a position beside its bytes; embed bytecursor.Cursor", f)
	}
}

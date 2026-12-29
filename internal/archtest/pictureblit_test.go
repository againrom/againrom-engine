package archtest

import (
	"go/ast"
	"os"
	"sort"
	"testing"
)

// pictureFile holds drawPicture, the one picture copy in pkg/ui.
const pictureFile = "pkg/ui/picture.go"

// pictureCopyFiles are the pkg/ui files whose picture copies go through
// drawPicture.
var pictureCopyFiles = []string{
	"pkg/ui/chargen_page.go", "pkg/ui/shopscreen.go", "pkg/ui/inventory.go",
	"pkg/ui/townpack.go", "pkg/ui/townbook.go", "pkg/ui/modroom.go", "pkg/ui/settingspage.go",
	"pkg/ui/notice.go", "pkg/ui/tippanel.go", "pkg/ui/widgetscroll.go",
	"pkg/ui/dialogueframe.go", "pkg/ui/widgetframe.go", "pkg/ui/wideframe.go",
	"pkg/ui/dialogueportrait.go", "pkg/ui/widgetmodplate.go",
}

// retiredPictureCopies are the copies drawPicture replaced.
var retiredPictureCopies = map[string]bool{
	"copyNative": true, "copyNativeOver": true, "copyNativeKeyed": true, "blit": true,
	"blitNoticeWindow": true, "composeDialogueImageClipped": true,
}

// pictureCopies names each image/draw call whose source is not a uniform
// colour, and each declaration of a retired copy.
func pictureCopies(t *testing.T, files map[string]string) []string {
	t.Helper()
	fset := sourceFiles
	var out []string
	for name, source := range files {
		f, err := parseSource(name, source)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Recv == nil && retiredPictureCopies[n.Name.Name] {
					out = append(out, fset.Position(n.Pos()).String()+" declares "+n.Name.Name)
				}
			case *ast.CallExpr:
				s, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || (s.Sel.Name != "Draw" && s.Sel.Name != "DrawMask") || len(n.Args) < 3 {
					return true
				}
				if pkg, ok := s.X.(*ast.Ident); !ok || pkg.Name != "draw" || uniformSource(n.Args[2]) {
					return true
				}
				out = append(out, fset.Position(n.Pos()).String()+" copies a picture with draw."+s.Sel.Name)
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

func uniformSource(e ast.Expr) bool {
	u, ok := e.(*ast.UnaryExpr)
	if !ok {
		return false
	}
	lit, ok := u.X.(*ast.CompositeLit)
	if !ok {
		return false
	}
	s, ok := lit.Type.(*ast.SelectorExpr)
	return ok && s.Sel.Name == "Uniform"
}

func TestPictureCopyScanNamesEachCopy(t *testing.T) {
	got := pictureCopies(t, map[string]string{
		"pkg/ui/a.go": "package ui\nfunc f() { draw.Draw(d, r, &image.Uniform{C: c}, p, draw.Src); draw.Draw(d, r, pic, p, draw.Over); draw.DrawMask(d, r, pic, p, m, p, draw.Over) }\nfunc blit() {}\nfunc (x T) blit() {}\n",
	})
	if len(got) != 3 {
		t.Fatalf("pictureCopies = %v", got)
	}
}

// Every picture copy in the named pkg/ui files goes through drawPicture with
// its blend as a value; the copies it replaced stay deleted.
func TestPicturesCopyThroughOneBlit(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	all, err := LoadRandomnessSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := all[pictureFile]; !ok {
		t.Fatalf("%s is missing; the scan guards nothing", pictureFile)
	}
	files := map[string]string{}
	for _, name := range pictureCopyFiles {
		source, ok := all[name]
		if !ok {
			t.Fatalf("%s is missing; the scan guards nothing", name)
		}
		files[name] = source
	}
	for _, s := range pictureCopies(t, files) {
		t.Errorf("a picture copy outside drawPicture: %s", s)
	}
}

package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"testing"
)

// guestRowValues are the one values a guest member's switch rows take.
// pkg/mod/guestrows.go is the table that names them and pkg/mod/missions.go
// declares them; no other source but the grant steps spells a row by its
// value.
var guestRowValues = map[string]bool{"GuestGearBest": true, "GuestSkills": true, "GuestSpellsAll": true}

// The game's grant steps are the third place: the skills step trains to the
// level the value names.
var guestRowFiles = map[string]bool{"pkg/mod/guestrows.go": true, "pkg/mod/missions.go": true, "pkg/game/guestrows.go": true}

func guestRowNamers(t *testing.T, files map[string]string) []string {
	t.Helper()
	var out []string
	for name, source := range files {
		if guestRowFiles[name] {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && guestRowValues[id.Name] {
				out = append(out, name+":"+id.Name)
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

func TestGuestRowNamerScanNamesEachUse(t *testing.T) {
	got := guestRowNamers(t, map[string]string{
		"pkg/mod/guestrows.go": "package mod\nvar a = GuestSkills\n",
		"pkg/game/x.go":        "package game\nvar a = mod.GuestGearBest\nvar b = GuestSkills\n",
	})
	if len(got) != 2 || got[0] != "pkg/game/x.go:GuestGearBest" {
		t.Fatalf("guestRowNamers = %v", got)
	}
}

func TestGuestRowsAreReadFromTheTable(t *testing.T) {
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
	for name := range guestRowFiles {
		if _, ok := files[name]; !ok {
			t.Fatalf("%s is missing; the scan guards nothing", name)
		}
	}
	for _, s := range guestRowNamers(t, files) {
		t.Errorf("a guest member row is named by its value outside the row table: %s", s)
	}
}

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"unicode"

	"againrom/pkg/installinfo"
)

// sameInBothLanguages are the rows whose Russian text is the English text: a
// bare format verb, a file name, a product mark.
var sameInBothLanguages = map[captionID]bool{
	cLangMark: true,
	cText:     true, cSettingsToml: true,
	cMissionsToml: true,
}

func verbs(s string) string { return strings.Join(verbPattern.FindAllString(s, -1), " ") }

func hasCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func TestCaptionTableIsComplete(t *testing.T) {
	seen := map[captionID]bool{}
	for _, r := range captionRows {
		if seen[r.id] {
			t.Errorf("caption %q is listed twice", r.id)
		}
		seen[r.id] = true
		en, ru := r.by["en"], r.by["ru"]
		if en == "" || ru == "" {
			t.Errorf("caption %q lacks a language: en %q ru %q", r.id, en, ru)
		}
		if verbs(en) != verbs(ru) {
			t.Errorf("caption %q: verbs differ between en %q and ru %q", r.id, en, ru)
		}
		if !sameInBothLanguages[r.id] && (!hasCyrillic(ru) || en == ru) {
			t.Errorf("caption %q is not translated: %q", r.id, ru)
		}
	}
}

// TestEveryCaptionIsUsed fails for a table row no code asks for and for a
// caption name the table does not define.
func TestEveryCaptionIsUsed(t *testing.T) {
	fset := token.NewFileSet()
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	defined := map[string]bool{}
	used := map[string]bool{}
	for _, e := range files {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				if name == "captions.go" {
					if id, ok := n.Type.(*ast.Ident); ok && id.Name == "captionID" {
						for _, nm := range n.Names {
							defined[nm.Name] = true
						}
					}
				}
			case *ast.Ident:
				if name != "captions.go" || n.Obj == nil {
					used[n.Name] = true
				}
			case *ast.CallExpr:
				if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "row" && name == "captions.go" && len(n.Args) > 0 {
					if a, ok := n.Args[0].(*ast.Ident); ok {
						used["row:"+a.Name] = true
					}
				}
			}
			return true
		})
	}
	if len(defined) != len(captionRows) {
		t.Errorf("%d caption names, %d rows", len(defined), len(captionRows))
	}
	for id := range defined {
		if !used[id] {
			t.Errorf("caption %s is in the table and nothing asks for it", id)
		}
		if !used["row:"+id] {
			t.Errorf("caption %s has no row", id)
		}
	}
}

func rigWithLanguage(t *testing.T, language string) *rig {
	r := newRig(t, "[starter]\nlast-base = en\n[bases]\nen = {root}\n")
	r.fakes.validRoots[r.root] = installinfo.Info{Language: language}
	return r
}

func TestStatusAndErrorLinesFollowTheBaseLanguage(t *testing.T) {
	r := rigWithLanguage(t, "russian")
	a := r.app()
	a.s.Volume = "loud"
	if _, err := a.command(a.selected()); err == nil || a.errText(err) != caption("ru", cBadVolume, "loud") {
		t.Fatalf("command error %v", err)
	}
	if err := (&captionError{id: cBadVolume, args: []any{"loud"}}).Error(); err != caption("en", cBadVolume, "loud") {
		t.Fatalf("plain error text %q", err)
	}
	a.play()
	if want := caption("ru", cCannotPlay, caption("ru", cBadVolume, "loud")); a.status != want {
		t.Fatalf("status %q, want %q", a.status, want)
	}
	a.s.Volume = ""
	a.takeFolder("")
	if a.status != caption("ru", cTypeFolder) {
		t.Fatalf("status %q", a.status)
	}
	e := rigWithLanguage(t, "english").app()
	e.s.Volume = "loud"
	e.play()
	if want := "cannot play: volume \"loud\" is not a number from 0 to 100"; e.status != want {
		t.Fatalf("english status %q, want %q", e.status, want)
	}
}

func TestFirstProblemIsWordedInTheBaseLanguage(t *testing.T) {
	r := newRig(t, "[starter]\nlast-base = en\nnot a pair\n[bases]\nen = {root}\n")
	r.fakes.validRoots[r.root] = installinfo.Info{Language: "russian"}
	a := r.app()
	if !a.statusBad || !strings.HasPrefix(a.status, "установки ") {
		t.Fatalf("status %q", a.status)
	}
}

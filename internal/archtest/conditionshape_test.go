package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestConditionShapeLivesInOpRows guards that condition shapes live on Op.Shape.
func TestConditionShapeLivesInOpRows(t *testing.T) {
	gone := []string{"AreaOps", "FirstAreaOps", "SecondAreaOps", "areaOps"}
	root := filepath.Join("..", "..")
	for _, dir := range []string{"pkg", "cmd"} {
		list, err := sourceList(root, shippedGo, dir)
		for _, f := range list {
			path := filepath.Join(root, filepath.FromSlash(f.Rel))
			src := f.Src
			for _, g := range gone {
				if strings.Contains(string(src), g) {
					t.Errorf("%s holds %q; condition shapes live in scriptprofile.Op.Shape", path, g)
				}
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	triggers, err := readSource(filepath.Join(root, "pkg", "game", "mapinspectiontriggers.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, lit := range []string{"n.Opcode == 2", "n.Opcode == 3"} {
		if strings.Contains(string(triggers), lit) {
			t.Errorf("pkg/game/mapinspectiontriggers.go holds %q; read scriptprofile.Op.Shape", lit)
		}
	}
	areas, err := readSource(filepath.Join(root, "pkg", "mapload", "scriptareas.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"OpsFirst", "OpsSecond"} {
		if strings.Contains(string(areas), branch) {
			t.Errorf("pkg/mapload/scriptareas.go names %q; read scriptprofile.OpRow", branch)
		}
	}
	if !strings.Contains(string(areas), ".Shape") || !strings.Contains(string(triggers), ".Shape") {
		t.Error("expected ScriptAreas and mapinspectiontriggers to read Op.Shape")
	}
}

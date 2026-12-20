package archtest

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// A cast at a unit asks sight by one rule: the World profile's castSight row.
// The mission map's cast cursor reads it through ScriptDialect.CastNeedsSight;
// no edition column or profile accessor of the same name exists in pkg/base.
func TestCastSightHasOneRuleSource(t *testing.T) {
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
	var declared []string
	for name, source := range files {
		if strings.HasPrefix(name, "pkg/base/") && strings.Contains(source, "CastNeedsSight") {
			t.Errorf("%s names CastNeedsSight: the edition carries no second copy of the rule", name)
		}
		if strings.Contains(source, ") CastNeedsSight()") || strings.Contains(source, "\tCastNeedsSight ") {
			declared = append(declared, name)
		}
	}
	sort.Strings(declared)
	if len(declared) != 1 || declared[0] != "pkg/sim/gameprofile.go" {
		t.Fatalf("CastNeedsSight is declared in %v, want pkg/sim/gameprofile.go alone", declared)
	}
}

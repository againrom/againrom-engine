package archtest

import (
	"os"
	"testing"
)

func TestCheckInnKindsNamesAKindOutsideTheTable(t *testing.T) {
	files := map[string]string{
		innKindTable:       "package sim\nvar rows = []int{innKill}\n",
		"pkg/sim/other.go": "package sim\nfunc f(k uint8) bool { return k == innRaid }\n",
		"pkg/sim/const.go": "package sim\nconst innRaid = 12\n",
	}
	vs := CheckInnKinds(files)
	if len(vs) != 1 || vs[0].Import != "innRaid" {
		t.Fatalf("CheckInnKinds = %v, want one naming innRaid", vs)
	}
	if vs := CheckInnKinds(map[string]string{"pkg/sim/a.go": "package sim\n"}); len(vs) != 1 {
		t.Fatalf("CheckInnKinds without the table = %v, want one violation", vs)
	}
}

func TestInnKindsAreReadFromTheTable(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadInnKindSources(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range CheckInnKinds(files) {
		t.Errorf("%s", v)
	}
}

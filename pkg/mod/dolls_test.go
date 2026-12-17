package mod

import (
	"strings"
	"testing"
)

// The dolls file reads, writes back a changed record and refuses a face
// outside the mod band and a figure that is not a folder.
func TestDollsFileReadsWritesAndRefuses(t *testing.T) {
	src := []byte("[[doll]]\nfigure = \"fmage\"\nface = 100\npicture = \"assets/dolls/a.png\"\n")
	d, err := ParseDolls("m", DollsFile, src)
	if err != nil || len(d.Dolls) != 1 || d.Dolls[0].Face != 100 || d.Dolls[0].Figure != "fmage" {
		t.Fatalf("parse = %+v, %v", d, err)
	}
	var data Data
	d.Dolls = append(d.Dolls, Doll{Figure: "mmage", Face: 65, Picture: "assets/dolls/b.png"})
	data.Dolls = d
	out, err := writeDolls(DollsFile, src, data)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseDolls("m", DollsFile, out)
	if err != nil || len(back.Dolls) != 2 || back.Dolls[1].Face != 65 {
		t.Fatalf("written file %q reads %+v, %v", out, back, err)
	}
	for _, bad := range []string{
		"[[doll]]\nfigure = \"fmage\"\nface = 3\npicture = \"assets/dolls/a.png\"\n",
		"[[doll]]\nfigure = \"orc\"\nface = 70\npicture = \"assets/dolls/a.png\"\n",
		"[[doll]]\nfigure = \"fmage\"\nface = 70\n",
	} {
		if _, err := ParseDolls("m", DollsFile, []byte(bad)); err == nil || !strings.Contains(err.Error(), DollsFile) {
			t.Fatalf("%q: err = %v, want a refusal naming the file", bad, err)
		}
	}
}

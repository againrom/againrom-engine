package mod

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A fixture's object rows parse to two rows, a layered off keeps every
// ordinal, the writer output reads back to equal rows, and bad rows are
// refused at their file and line.
func TestObjectRowsMergeWriteAndRefuse(t *testing.T) {
	dir := filepath.Join("..", "modrt", "testdata", "mods", "pine-grove")
	src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ObjectsFile)))
	if err != nil {
		t.Fatal(err)
	}
	d, err := readObjects("pine-grove", dir, ObjectsFile, src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Objects) != 2 {
		t.Fatalf("%d object rows, want 2", len(d.Objects))
	}
	pine, bench := d.Objects[0], d.Objects[1]
	if pine.Key != "pine" || pine.Name != "Pine" || pine.Picture != "assets/objects/pine.png" || !pine.Tree ||
		len(pine.PictureBytes) == 0 || bench.Key != "bench" || bench.Name != "Bench" ||
		bench.Picture != "assets/objects/bench.png" || bench.Tree || len(bench.PictureBytes) == 0 {
		t.Fatalf("rows %+v", d.Objects)
	}

	readRows := func(id, text string) ObjectData {
		t.Helper()
		out, err := readObjects(id, dir, ObjectsFile, []byte(text), func(string) ([]byte, bool) { return []byte("png"), true })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	one := readRows("a", "[[object]]\nkey = \"one\"\nname = \"One\"\npicture = \"assets/objects/one.png\"\n\n[[object]]\nkey = \"two\"\nname = \"Two\"\npicture = \"assets/objects/two.png\"\n")
	off := readRows("b", "[[object]]\nkey = \"one\"\noff = true\n")
	layered := ObjectData{Objects: append(one.Objects, off.Objects...), Order: Precedence{"b": {"a"}}}
	if ids := ObjectIDs(layered); ids["one"] != 0 || ids["two"] != 1 {
		t.Fatalf("ordinals %v", ids)
	}
	records, _, err := MergeObjects(layered)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Key != "two" || records[0].Name != "Two" {
		t.Fatalf("records %+v", records)
	}

	kind, ok := WrittenKind(ObjectsFile)
	if !ok {
		t.Fatal("the objects kind has no writer")
	}
	out, err := kind.Write(ObjectsFile, src, Data{Objects: d})
	if err != nil {
		t.Fatal(err)
	}
	back, err := readObjects("pine-grove", dir, ObjectsFile, out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Objects, d.Objects) {
		t.Fatalf("unchanged round trip\n got %+v\nwant %+v", back.Objects, d.Objects)
	}
	edited := d
	edited.Objects = append([]Object(nil), d.Objects...)
	edited.Objects[1].Name = "Park bench"
	edited.Objects = append(edited.Objects, NewObject("oak", "Oak", "assets/objects/pine.png", true))
	out, err = kind.Write(ObjectsFile, src, Data{Objects: edited})
	if err != nil {
		t.Fatal(err)
	}
	back, err = readObjects("pine-grove", dir, ObjectsFile, out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Objects) != 3 || back.Objects[1].Name != "Park bench" ||
		back.Objects[2].Key != "oak" || back.Objects[2].Name != "Oak" || !back.Objects[2].Tree {
		t.Fatalf("edited round trip %+v", back.Objects)
	}
	if !bytes.Contains(out, []byte("oak")) {
		t.Fatalf("writer dropped the added row:\n%s", out)
	}

	cases := []struct {
		name  string
		read  bool
		src   string
		line  int
		wants []string
	}{
		{"unknown key", false, "[[object]]\nkey = \"oak\"\nname = \"Oak\"\npicture = \"assets/objects/oak.png\"\ncolour = \"red\"\n", 5,
			[]string{`unknown key "colour"`}},
		{"missing picture", true, "[[object]]\nkey = \"oak\"\nname = \"Oak\"\npicture = \"assets/objects/missing.png\"\n", 4,
			[]string{`picture "assets/objects/missing.png"`, "no such file"}},
		{"duplicate key", false, "[[object]]\nkey = \"oak\"\nname = \"Oak\"\npicture = \"assets/objects/a.png\"\n\n[[object]]\nkey = \"oak\"\nname = \"Oak2\"\npicture = \"assets/objects/b.png\"\n", 6,
			[]string{`object "oak" stands twice in this file`}},
	}
	for _, c := range cases {
		var err error
		if c.read {
			_, err = readObjects("m", dir, ObjectsFile, []byte(c.src), nil)
		} else {
			_, err = ParseObjects("m", ObjectsFile, []byte(c.src))
		}
		var fe *ItemFileError
		if err == nil || !errors.As(err, &fe) || fe.File != ObjectsFile || fe.Line != c.line {
			t.Errorf("%s: %v is not %s:%d", c.name, err, ObjectsFile, c.line)
			continue
		}
		for _, want := range c.wants {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v lacks %q", c.name, err, want)
			}
		}
	}
}

func readObjects(id, dir, rel string, src []byte, pending func(rel string) ([]byte, bool)) (ObjectData, error) {
	list, err := objectKind.load(id, dir, rel, src, pending)
	return ObjectData{Objects: list}, err
}

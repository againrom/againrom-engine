package mod

import (
	"strings"
	"testing"
)

// lamp is a kind of row no file of the game holds.
type lamp struct {
	RowHead
	Key, Picture string
	Bytes        []byte
	Light        int
}

// TestANewRowKindIsData gives a new sort of row as fields only.
func TestANewRowKindIsData(t *testing.T) {
	const file = "data/lamps.toml"
	var held []lamp
	kind := rowKind[string, lamp]{
		table: "lamp",
		id:    func(l lamp) string { return l.Key },
		head:  func(l *lamp) *RowHead { return &l.RowHead },
		rows:  func(*Data) *[]lamp { return &held },
		fields: []kindField[lamp]{
			keyField(func(l *lamp) *string { return &l.Key }),
			fileField("picture", ObjectPicture, func(l *lamp) (*string, *[]byte) { return &l.Picture, &l.Bytes }),
			wholeField("light", 1, 9, func(l *lamp) *int { return &l.Light }),
			flagField(OffField, func(l *lamp) *bool { return &l.Off }),
		},
		record: func(l *lamp) error {
			if l.Light == 0 {
				return l.Errorf("light", "lamp %q gives no light", l.Key)
			}
			return nil
		},
	}
	src := "# lamps\n[[lamp]]\nlight = 3 # dim\nkey = \"oil\"\npicture = \"assets/objects/oil.png\"\n"
	png := func(string) ([]byte, bool) { return []byte("png"), true }
	if err := kind.read(DataReader{Mod: "m", Draft: png}, nil, file, []byte(src)); err != nil {
		t.Fatal(err)
	}
	if string(held[0].Bytes) != "png" || held[0].FieldLine("light") != 3 {
		t.Fatalf("read %+v", held)
	}
	for text, want := range map[string]string{
		"[[lamp]]\nlight = 3\n":                                "data/lamps.toml:1: [[lamp]] has no key",
		"[[lamp]]\nkey = \"oil\"\nlight = 12\n":                "data/lamps.toml:3: light is 12; use 1 to 9",
		"[[lamp]]\nkey = \"oil\"\nwick = 1\n":                  "data/lamps.toml:3: unknown key \"wick\" in [[lamp]] (keys: key, picture, light, off)",
		"[[lamp]]\nkey = \"oil\"\n\n[[lamp]]\nkey = \"oil\"\n": "data/lamps.toml:4: lamp \"oil\" stands twice in this file, first at line 1",
	} {
		if _, err := kind.parse("m", file, []byte(text)); err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}

	for value, want := range map[string]string{
		"kind = \"\"":             "data/creatures.toml:3: kind must be a non-empty string",
		"kind = 3":                "data/creatures.toml:3: kind must be a non-empty string",
		"kind = \"Bad\"":          "data/creatures.toml:3: kind \"Bad\" must be 1 to 32 of a-z, 0-9 and '_', starting with a letter",
		"stats = [1, 9999999999]": "data/creatures.toml:3: stats is 9999999999; use -2147483648 to 2147483647",
		"stats = [1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,1,128]": "data/creatures.toml:3: stats: the dying time, the 34th number, is 128: at most 127",
		"class = { Width = 9999999999 }": "data/creatures.toml:3: Width is 9999999999; use -2147483648 to 2147483647",
		"class = { Width = \"a\" }":      "data/creatures.toml:3: class key Width must be an integer or a list of integers",
		"stats = [1, 1, 1, 1, -9]":       "data/creatures.toml:3: stats: health, the fifth number, is -9: it must be 0 or more, or -1 for the game's default",
	} {
		if _, err := ParseCreatures("m", CreaturesFile, []byte("[[creature]]\nkey = \"orc\"\n"+value+"\n")); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", value, err, want)
		}
	}
	entry := DocumentRegister{ID: 5, Entries: []DocumentEntry{{ID: 3, TextKey: "\xff"}}}
	if _, err := documentSourceRows([]DocumentRegister{entry}); err == nil || !strings.HasPrefix(err.Error(), "[[entry]] register = 5, id = 3, text: ") {
		t.Errorf("an entry that cannot be written: %v", err)
	}

	first := Creature{RowHead: RowHead{Mod: "m"}, Key: "wolf", Name: "Wolf", Kind: "beast", Face: 1, SheetBytes: []byte{1}, Stats: []int32{1}}
	for _, key := range []string{"name", "sheet", "face", "stats", "kind"} {
		first.SetField(key)
	}
	patch, err := ParseCreatures("n", CreaturesFile, []byte("[[creature]]\nkey = \"wolf\"\nkind = \"hound\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	patch.Creatures = append([]Creature{first}, patch.Creatures...)
	patch.Order = Precedence{"n": {"m"}}
	if rows, changes, err := MergeCreatures(patch); err != nil || len(rows) != 1 || rows[0].Kind != "hound" || rows[0].Name != "Wolf" || len(changes) != 1 {
		t.Fatalf("creature kind: %+v %+v %v", rows, changes, err)
	}

	later := lamp{RowHead: RowHead{Mod: "n", File: file, Line: 7}, Key: "oil", Light: 5}
	later.SetField("light")
	got, overrides, err := kind.merge(append(held[:1:1], later), Precedence{"n": {"m"}})
	if err != nil || len(got) != 1 || got[0].Light != 5 || got[0].Picture != held[0].Picture || len(overrides) != 1 {
		t.Fatalf("merged %+v, overrides %+v, %v", got, overrides, err)
	}
	if _, _, err := kind.merge([]lamp{{Key: "wax"}}, nil); err == nil || !strings.Contains(err.Error(), "gives no light") {
		t.Fatalf("a lamp with no light: %v", err)
	}

	held[0].Light = 4
	added := lamp{Key: "wax", Light: 1}
	added.SetField("light")
	held = append(held, added)
	out, err := kind.write(file, []byte(src), Data{})
	want := strings.Replace(src, "light = 3", "light = 4", 1) + "[[lamp]]\nkey = \"wax\"\nlight = 1\n"
	if err != nil || string(out) != want {
		t.Fatalf("written (%v):\n%s\nwant:\n%s", err, out, want)
	}
	held[1].Picture = "\xff"
	held[1].SetField("picture")
	if _, err := kind.write(file, []byte(src), Data{}); err == nil || !strings.HasPrefix(err.Error(), "[[lamp]] key = \"wax\", picture: ") {
		t.Fatalf("a value that cannot be written: %v", err)
	}
}

// TestRowKindsWriteTheirKeysInOrder: a new file holds the bytes it was read from.
func TestRowKindsWriteTheirKeysInOrder(t *testing.T) {
	for file, src := range map[string]string{
		StructuresFile: "[[structure]]\nkey = \"a\"\nname = \"A\"\norigin = \"o\"\npicture = \"a.png\"\ndestroyed = \"b.png\"\ninfo_picture = \"c.png\"\n" +
			"width = 2\nheight = 2\nfull_height = 3\nhealth = 0\nhover = false\noff = true\n",
		ObjectsFile: "[[object]]\nkey = \"a\"\nname = \"A\"\norigin = \"o\"\npicture = \"a.png\"\ntree = true\noff = false\n",
		CreaturesFile: "[[creature]]\nkey = \"a\"\nname = \"A\"\norigin = \"o\"\nkind = \"forest\"\nsheet = \"s.256\"\ninfo_picture = \"i.bmp\"\nsounds = [\"x.wav\", \"\"]\n" +
			"face = 2\nclass = { Width = 16, MoveAnimTime = [2, 3] }\nstats = [1, -2]\noff = false\n",
		SpeakersFile: "[[speaker]]\nid = 20001\nname = \"A\"\npicture = \"a.png\"\nmap = \"maps/a.alm\"\nunit = 5\nfigure = \"Unit3\"\noff = false\n",
	} {
		k, _ := WrittenKind(file)
		var d Data
		var err error
		switch file {
		case StructuresFile:
			d.Structures, err = ParseStructures("", file, []byte(src))
		case ObjectsFile:
			d.Objects, err = ParseObjects("", file, []byte(src))
		case CreaturesFile:
			d.Creatures, err = ParseCreatures("", file, []byte(src))
		case SpeakersFile:
			d.Speakers, err = ParseSpeakers("", file, []byte(src))
		}
		if err != nil {
			t.Fatal(err)
		}
		if out, err := k.Write(file, nil, d); err != nil || string(out) != src {
			t.Errorf("%s (%v):\n%s\nwant:\n%s", file, err, out, src)
		}
		if file == CreaturesFile {
			d.Creatures.Creatures[0].Kind = ""
			without := strings.Replace(src, "kind = \"forest\"\n", "", 1)
			if out, err := k.Write(file, []byte(src), d); err != nil || string(out) != without {
				t.Fatalf("cleared kind: %s (%v)", out, err)
			}
			old, err := ParseCreatures("", file, []byte(without))
			if err != nil {
				t.Fatal(err)
			}
			if out, err := k.Write(file, nil, Data{Creatures: old}); err != nil || string(out) != without {
				t.Fatalf("omitted kind: %s (%v)", out, err)
			}
		}
	}
}

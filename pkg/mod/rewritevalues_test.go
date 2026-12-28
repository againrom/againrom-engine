package mod

import "testing"

// RewriteValues changes the value of the lines it is given and no other byte.
func TestRewriteValuesKeepsEveryOtherByte(t *testing.T) {
	src := "# rows\n[[speaker]]\nid = 20001 # first\npicture = 'speakers/a.png'   # face\n\n[[speaker]]\nid = 20002\npicture = \"b.png\"\n"
	out, err := RewriteValues([]byte(src), []ValueEdit{{Line: 4, Value: "assets/speakers/a.png"}, {Line: 8, Value: "assets/speakers/b.png"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "# rows\n[[speaker]]\nid = 20001 # first\npicture = \"assets/speakers/a.png\"   # face\n\n[[speaker]]\nid = 20002\npicture = \"assets/speakers/b.png\"\n"
	if string(out) != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	if _, err := RewriteValues([]byte(src), []ValueEdit{{Line: 99, Value: "x"}}); err == nil {
		t.Error("a line outside the file is accepted")
	}
	list := "sounds = [\n  'old/a.wav', # first\n  \"\",\n  \"old/b.wav\",\n] # after\n"
	out, err = RewriteValues([]byte(list), []ValueEdit{
		{Line: 1, List: true, Index: 0, Value: "new/a.wav"},
		{Line: 1, List: true, Index: 2, Value: "new/b.wav"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantList := "sounds = [\n  \"new/a.wav\", # first\n  \"\",\n  \"new/b.wav\",\n] # after\n"
	if string(out) != wantList {
		t.Errorf("list got\n%s\nwant\n%s", out, wantList)
	}
	if _, err := RewriteValues([]byte(list), []ValueEdit{{Line: 1, List: true, Index: 3, Value: "x"}}); err == nil {
		t.Error("a list index outside the array is accepted")
	}
	raw := "mark = 12 # once\r\nwhen = [\r\n  { cmp = 1, global = 3, value = 2 }, # 3\r\n  { global = 3, value = 3, hero = \"global = 3\" },\r\n]\r\n"
	got, err := RewriteValues([]byte(raw), []ValueEdit{
		{Line: 1, Value: "45", Raw: true},
		{Line: 2, Value: `[{ global = 9, cmp = 1, value = 2 }, { global = 9, cmp = 0, value = 3, hero = "global = 3" }]`, Raw: true},
	})
	wantRaw := "mark = 45 # once\r\nwhen = [\r\n  { cmp = 1, global = 9, value = 2 }, # 3\r\n  { global = 9, value = 3, hero = \"global = 3\" },\r\n]\r\n"
	if err != nil || string(got) != wantRaw {
		t.Errorf("raw/list: %v\n%q\nwant\n%q", err, got, wantRaw)
	}
}

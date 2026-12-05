package game

import (
	"bytes"
	"strings"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/ui"
)

func savedBytes(t *testing.T, host *mapInspectionEdits) []byte {
	t.Helper()
	b, err := host.model.SaveBytes()
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Clone(b)
}

func metaField(t *testing.T, host *mapInspectionEdits, key string) string {
	t.Helper()
	for _, f := range host.WorkspaceFields("metadata") {
		if f.Key == key {
			return f.TextValue
		}
	}
	t.Fatalf("no metadata field %q", key)
	return ""
}

// A second-game map's prompt holds the name and description alone; a full
// width text is refused, not cut.
func TestSecondMapMetadataEditsNameAndDescription(t *testing.T) {
	host := secondArcHost(t)
	var keys []string
	for _, f := range host.WorkspaceFields("metadata") {
		keys = append(keys, f.Key)
	}
	if strings.Join(keys, " ") != "name description" {
		t.Fatalf("second-game metadata rows %v", keys)
	}
	if n, _ := host.InputRule("metadata", ui.KindUnit, "name"); n != 63 {
		t.Errorf("name limit %d", n)
	}
	if n, _ := host.InputRule("metadata", ui.KindUnit, "description"); n != 511 {
		t.Errorf("description limit %d", n)
	}
	before := bytes.Clone(host.model.Bytes())
	name, desc := strings.Repeat("n", 63), strings.Repeat("d", 510)+"z"
	if _, err := host.SetWorkspaceField("metadata", "name", name); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("metadata", "description", desc); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("metadata", "0c", "5"); err == nil {
		t.Error("a raw word row was written on a second-game map")
	}
	saved := savedBytes(t, host)
	re, err := mapedit.New(saved)
	if err != nil {
		t.Fatal(err)
	}
	m, err := re.Map()
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != name || m.DescriptionBlock != desc {
		t.Fatalf("reopened name %q description %q", m.Name, m.DescriptionBlock)
	}
	at := secondPayloads(saved)(alm.TypeMeta)
	if len(saved) != len(before) {
		t.Fatalf("file length %d, was %d", len(saved), len(before))
	}
	for i := range saved {
		inName, inDesc := i >= at+0x44 && i < at+0x44+64, i >= at+0x94 && i < at+0x94+512
		if !inName && !inDesc && saved[i] != before[i] {
			t.Fatalf("byte %#x outside the two fields changed", i)
		}
	}
	if saved[at+0x44+63] != 0 || saved[at+0x94+511] != 0 {
		t.Error("a field lost its terminator")
	}
	if metaField(t, host, "name") != name || metaField(t, host, "description") != desc {
		t.Error("the prompt rows do not read the edit back")
	}
	for key, value := range map[string]string{"name": name + "n", "description": desc + "z"} {
		if _, err := host.SetWorkspaceField("metadata", key, value); err == nil {
			t.Errorf("%s of the full field width was taken", key)
		}
	}
	if !bytes.Equal(savedBytes(t, host), saved) {
		t.Error("a refused text changed the map")
	}
	if _, err := host.SetWorkspaceField("metadata", "name", "Short"); err != nil {
		t.Fatal(err)
	}
	if got := savedBytes(t, host)[at+0x44+5 : at+0x44+64]; !bytes.Equal(got, make([]byte, 59)) {
		t.Error("a shorter name left residue")
	}
}

// A first-game map keeps its raw rows and its 64-byte description.
func TestFirstMapMetadataEditsNameAndDescription(t *testing.T) {
	e, _ := openGoalMap(t, armlessMap(t))
	host := e.Document().Edits.(*mapInspectionEdits)
	if n := len(host.WorkspaceFields("metadata")); n != 9 {
		t.Fatalf("first-game metadata rows %d", n)
	}
	if n, _ := host.InputRule("metadata", ui.KindUnit, "description"); n != 63 {
		t.Errorf("description limit %d", n)
	}
	if _, err := host.SetWorkspaceField("metadata", "name", "First"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("metadata", "description", "About"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetWorkspaceField("metadata", "description", strings.Repeat("d", 64)); err == nil {
		t.Error("a 64-byte first-game description was taken")
	}
	m, err := alm.Open(savedBytes(t, host))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "First" || m.Description != "About" {
		t.Errorf("name %q description %q", m.Name, m.Description)
	}
}

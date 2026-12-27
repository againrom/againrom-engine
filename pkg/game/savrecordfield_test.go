package game

import (
	"bytes"
	"testing"

	"againrom/pkg/formats/sav"
)

func fieldTestRecord() *sav.DocumentRecordData {
	return &sav.DocumentRecordData{
		Class: "Unit",
		Values: []sav.DocumentValueData{
			{Name: "B", Value: 1}, {Name: "D", Value: 2}, {Name: "D", Value: 3},
		},
		Raw: []sav.DocumentRawData{
			{Name: "R", Bytes: []byte{1, 2}},
			{Name: "R", Bytes: []byte{3, 4, 5, 6}},
			{Name: "S", Bytes: []byte{7, 8, 9, 10}},
		},
		RefSlots: []sav.DocumentRefsData{
			{Name: "Q", Objects: []archiveIndex{1}}, {Name: "Q", Objects: []archiveIndex{2}},
		},
	}
}

func TestSavedRawFieldRules(t *testing.T) {
	r := fieldTestRecord()
	if got, err := savedObjectRaw(r, "R", 4); err != nil || !bytes.Equal(got, []byte{3, 4, 5, 6}) {
		t.Fatalf("first fitting block: %v %v", got, err)
	}
	if _, err := savedObjectRaw(r, "R", 3); err == nil || err.Error() != "saved SAV Unit lacks R[3]" {
		t.Fatalf("object text: %v", err)
	}
	if _, err := savedActorRaw(r, "R", 4); err == nil || err.Error() != "duplicate actor block R" {
		t.Fatalf("actor repeated: %v", err)
	}
	if _, err := savedActorRaw(r, "S", 3); err == nil || err.Error() != "actor block S does not have width 3" {
		t.Fatalf("actor width: %v", err)
	}
	if _, err := savedActorRaw(r, "X", 4); err == nil || err.Error() != "actor block X does not have width 4" {
		t.Fatalf("actor missing: %v", err)
	}
	if _, err := savedMotionRaw(r, "R", 4); err == nil || err.Error() != "saved actor motion has invalid R width" {
		t.Fatalf("motion repeated: %v", err)
	}
	if _, err := savedMotionRaw(r, "S", 3); err == nil || err.Error() != "saved actor motion has invalid S width" {
		t.Fatalf("motion width: %v", err)
	}
	if _, err := savedMotionRaw(r, "X", 4); err == nil || err.Error() != "saved actor motion lacks X" {
		t.Fatalf("motion missing: %v", err)
	}
	if got := modBlock(r, "R"); !bytes.Equal(got, []byte{1, 2}) || modBlock(r, "X") != nil {
		t.Fatalf("modBlock: %v", got)
	}
}

func TestSavedActorRawAliasesRecord(t *testing.T) {
	r := fieldTestRecord()
	orig := r.Raw[2].Bytes
	got, err := savedActorRaw(r, "S", 4)
	if err != nil {
		t.Fatal(err)
	}
	got[0] = 99
	if r.Raw[2].Bytes[0] != 99 || orig[0] != 7 {
		t.Fatalf("returned slice must be the record's own copy: record %v original %v", r.Raw[2].Bytes, orig)
	}
	orig = r.Raw[2].Bytes
	if got, err = savedActorRaw(r, "S", 4); err != nil {
		t.Fatal(err)
	}
	got[1] = 98
	if r.Raw[2].Bytes[1] != 98 || orig[1] != 8 {
		t.Fatalf("second read must alias a fresh copy: record %v previous %v", r.Raw[2].Bytes, orig)
	}
}

func TestSavedValueFieldRules(t *testing.T) {
	r := fieldTestRecord()
	if err := savedActorSetValue(r, "D", 9); err == nil || err.Error() != "duplicate actor value D" {
		t.Fatalf("actor repeated: %v", err)
	}
	if err := savedActorSetValue(r, "X", 9); err == nil || err.Error() != "missing actor value X" {
		t.Fatalf("actor missing: %v", err)
	}
	if err := savedStructureSetValue(r, "D", 9); err != nil || r.Values[1].Value != 9 || r.Values[2].Value != 3 {
		t.Fatalf("structure first: %v %v", err, r.Values)
	}
	if err := savedStructureSetValue(r, "X", 9); err == nil || err.Error() != "missing structure value X" {
		t.Fatalf("structure missing: %v", err)
	}
	savedObjectSetValue(r, "C", 5)
	want := []string{"B", "C", "D", "D"}
	for i, v := range r.Values {
		if v.Name != want[i] {
			t.Fatalf("append order: %v", r.Values)
		}
	}
	savedObjectSetValue(r, "D", 6)
	if r.Values[2].Value != 6 || r.Values[3].Value != 3 {
		t.Fatalf("object first: %v", r.Values)
	}
}

func TestSavedRefsFieldRules(t *testing.T) {
	r := fieldTestRecord()
	if refs, ok := savedObjectRefs(r, "Q"); !ok || len(refs) != 1 || refs[0] != 1 {
		t.Fatalf("first site: %v %v", refs, ok)
	}
	if _, _, err := cityTopologyRefs(r, "Q"); err == nil || err.Error() != "city object record has repeated/oversized Q" {
		t.Fatalf("repeated: %v", err)
	}
	if _, ok, err := cityTopologyRefs(r, "X"); ok || err != nil {
		t.Fatalf("missing: %v %v", ok, err)
	}
	r.RefSlots = make([]sav.DocumentRefsData, 129)
	if _, _, err := cityTopologyRefs(r, "Q"); err == nil || err.Error() != "city object record has too many reference sites" {
		t.Fatalf("sites: %v", err)
	}
}

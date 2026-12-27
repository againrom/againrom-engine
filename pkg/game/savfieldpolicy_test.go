package game

import (
	"slices"
	"testing"

	"againrom/pkg/formats/sav"
)

func TestSavedRecordFieldPolicies(t *testing.T) {
	rec := func() *sav.DocumentRecordData {
		return &sav.DocumentRecordData{
			Raw:      []sav.DocumentRawData{{Name: "B", Bytes: []byte{1}}, {Name: "B", Bytes: []byte{2, 3}}},
			Values:   []sav.DocumentValueData{{Name: "V", Value: 1}, {Name: "V", Value: 2}},
			RefSlots: []sav.DocumentRefsData{{Name: "R", Objects: []archiveIndex{4}}, {Name: "R", Objects: []archiveIndex{5}}},
		}
	}
	r := rec()
	if _, err := savedRawField(r, "B", -1, savedRawRule{}); err == nil {
		t.Fatal("repeated raw block accepted by a refusing rule")
	}
	if b, err := savedRawField(r, "B", 2, savedRawRule{first: true}); err != nil || !slices.Equal(b, []byte{2, 3}) {
		t.Fatalf("first raw block of the width = %v, %v", b, err)
	}
	if b, _ := savedRawField(r, "B", -1, savedRawRule{first: true}); !slices.Equal(b, []byte{1}) {
		t.Fatalf("first raw block = %v", b)
	}
	if _, err := savedRawField(r, "X", 1, savedRawRule{first: true}); err == nil {
		t.Fatal("missing raw block accepted")
	}
	if b, err := savedRawField(rec(), "B", 2, savedRawRule{first: true, clone: true}); err != nil || len(b) != 2 {
		t.Fatalf("cloned raw block = %v, %v", b, err)
	}
	if err := savedActorSetValue(r, "V", 9); err == nil {
		t.Fatal("repeated actor value written")
	}
	if err := savedStructureSetValue(r, "W", 9); err == nil {
		t.Fatal("missing structure value written")
	}
	savedObjectSetValue(r, "A", 7)
	if r.Values[0].Name != "A" || r.Values[0].Value != 7 {
		t.Fatalf("appended value not sorted in: %v", r.Values)
	}
	if refs, ok := savedObjectRefs(r, "R"); !ok || !slices.Equal(refs, []archiveIndex{4}) {
		t.Fatalf("first refs = %v %v", refs, ok)
	}
	if _, _, err := cityTopologyRefs(r, "R"); err == nil {
		t.Fatal("repeated refs accepted by a unique rule")
	}
}

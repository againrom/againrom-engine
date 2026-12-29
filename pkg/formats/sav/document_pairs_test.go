package sav

import (
	"bytes"
	"testing"
)

func projectionWithPairs(pairs [][2]uint32) []byte {
	want, _ := campaignProjectionFixture()
	want.Documents = nil
	for _, p := range pairs {
		want.Documents = append(want.Documents, CampaignDocument{Value: p[0], Kind: p[1]})
	}
	return encodeCampaignProjection(want, 0xfeedbeef, want.ScoreEvents)
}

// A kind above 1 without the high bit is a text the file keeps as it is
// (SAV-1783).
func TestCampaignProjectionKeepsAKindAboveOne(t *testing.T) {
	for _, kind := range []uint32{2, 0x7fffffff} {
		got, err := parseCampaignProjection(projectionWithPairs([][2]uint32{{1, kind}}))
		if err != nil || len(got.Documents) != 1 || got.Documents[0] != (CampaignDocument{Value: 1, Kind: kind}) {
			t.Fatalf("kind %#x: %v, %v", kind, got.Documents, err)
		}
	}
}

func TestCampaignDocumentCountLimits(t *testing.T) {
	big := make([][2]uint32, 4097)
	for i := range big {
		big[i] = [2]uint32{uint32(i), 1}
	}
	if _, err := parseCampaignProjection(projectionWithPairs(big)); err == nil {
		t.Fatal("4097 ordinary documents accepted")
	}
	carriers := make([][2]uint32, 40000)
	for i := range carriers {
		carriers[i] = [2]uint32{1, 0x80000000 | uint32(i)}
	}
	got, err := parseCampaignProjection(projectionWithPairs(carriers))
	if err != nil || len(got.RawDocuments) != len(carriers) {
		t.Fatalf("40000 raw pairs: %v, got %d", err, len(got.RawDocuments))
	}
	full := append(big[:4096:4096], make([][2]uint32, maxCampaignDocumentPairs-4096)...)
	for i := 4096; i < len(full); i++ {
		full[i] = [2]uint32{uint32(i), 1 << 31}
	}
	if got, err := parseCampaignProjection(projectionWithPairs(full)); err != nil || len(got.Documents) != 4096 || len(got.RawDocuments) != len(full)-4096 {
		t.Fatalf("full list: %d ordinary, %d raw: %v", len(got.Documents), len(got.RawDocuments), err)
	}
	over := make([][2]uint32, maxCampaignDocumentPairs+1)
	for i := range over {
		over[i] = [2]uint32{1, 0x80000000}
	}
	if _, err := parseCampaignProjection(projectionWithPairs(over)); err == nil {
		t.Fatal("document count above the bound accepted")
	}
}

func TestApplyProjectionRefusesCarrierKindInVanillaDocuments(t *testing.T) {
	cc, _ := parseCityCampaign(projectionWithPairs(nil))
	proj, _ := campaignProjectionFixture()
	proj.Documents = []CampaignDocument{{1, 0x80000000}}
	if err := applyCityCampaignProjection(cc, proj); err == nil {
		t.Fatal("a carrier kind was accepted as a vanilla document")
	}
}

func TestDocumentDataKeepsRawDocumentPositions(t *testing.T) {
	pairs := [][2]uint32{{9, 0xffffffff}, {1, 1}, {5, 0x80000000}, {2, 0}}
	wire := projectionWithPairs(pairs)
	cc, err := parseCityCampaign(wire)
	if err != nil {
		t.Fatal(err)
	}
	data := cityToDataCampaign(*cc, nil)
	if err := validateDocumentCampaign(data); err != nil {
		t.Fatal(err)
	}
	back := cityFromDataCampaign(data, nil)
	got, err := serializeCityCampaign(&back)
	if err != nil || !bytes.Equal(got, wire) {
		t.Fatal("campaign document order changed", err)
	}
	for _, bad := range []RawDocument{{Kind: 1}, {After: 3, Kind: 1 << 31}} {
		data.RawDocuments[0] = bad
		if err := validateDocumentCampaign(data); err == nil {
			t.Fatal("accepted invalid raw pair", bad)
		}
	}
}

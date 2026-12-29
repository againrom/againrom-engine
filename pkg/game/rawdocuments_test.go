package game

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"againrom/pkg/formats/sav"
)

func savCampaign(t *testing.T, raw []byte) sav.CampaignProjection {
	t.Helper()
	file, err := sav.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	campaign, ok, err := file.Campaign()
	if err != nil || !ok {
		t.Fatalf("SAV campaign record: ok=%v err=%v", ok, err)
	}
	return campaign
}

// documentRun builds the expected wire bytes independently of the SAV writer.
func documentRun(docs []Document, extra int) []byte {
	run := binary.LittleEndian.AppendUint32(nil, uint32(len(docs)+extra))
	pair := func(value, kind uint32) {
		run = binary.LittleEndian.AppendUint32(run, value)
		run = binary.LittleEndian.AppendUint32(run, kind)
	}
	if extra > 0 {
		pair(0xffffffff, 0x80000000)
	}
	for i, d := range docs {
		pair(uint32(d.Value), uint32(d.Kind))
		switch i {
		case 0:
			for j := 2; j < extra; j++ {
				pair(uint32(j%11), 0x80000000|uint32(j%29))
			}
		case 2:
			if extra > 1 {
				pair(0, 0xffffffff)
			}
		}
	}
	return run
}

func interleaveDocuments(t *testing.T, raw []byte, docs []Document, extra int) []byte {
	t.Helper()
	old := documentRun(docs, 0)
	if bytes.Count(raw, old) != 1 {
		t.Fatal("expected one document list")
	}
	return bytes.Replace(raw, old, documentRun(docs, extra), 1)
}

func TestRawDocumentsSurviveTownSave(t *testing.T) {
	f, newFront := cityRosterHiredFixture(t, []int{3}, []int{1})
	docs := []Document{{7001, DocumentText}, {7002, DocumentPicture}, {7003, DocumentText}}
	for _, d := range docs {
		f.Town.addDocument(d)
	}
	const extra = 26426
	raw := interleaveDocuments(t, currentTownSave(t, f), docs, extra)
	for range 2 {
		cold := cityProjectionLoad(t, raw, newFront)
		if !reflect.DeepEqual(cold.Town.Documents(), docs) {
			t.Fatal("visible documents", cold.Town.Documents())
		}
		if len(docs) == 3 {
			d := Document{7004, DocumentText}
			cold.Town.addDocument(d)
			docs = append(docs, d)
		}
		raw = currentTownSave(t, cold)
		if !bytes.Contains(raw, documentRun(docs, extra)) {
			t.Fatal("raw document values, kinds or order changed")
		}
	}
}

func TestReleaseRawDocumentOwnerResaves(t *testing.T) {
	dir := os.Getenv("AGAINROM_DOCS_CARRIER_KIT")
	if dir == "" {
		t.Skip("AGAINROM_DOCS_CARRIER_KIT is not set; it names the owner docs carrier kit directory")
	}
	for _, c := range []struct {
		file    string
		carrier int
	}{{"game0002-resave.sav", 4}, {"game0003-resave-9501.sav", 1000}, {"game0004-resave-9502.sav", 26426}} {
		raw, err := os.ReadFile(filepath.Join(dir, "candidates", c.file))
		if err != nil {
			t.Fatal(err)
		}
		campaign := savCampaign(t, raw)
		want := []sav.CampaignDocument{{Value: 1, Kind: 1}, {Value: 2, Kind: 1}, {Value: 3, Kind: 1}}
		if !reflect.DeepEqual(campaign.Documents, want) {
			t.Fatalf("%s: documents %v", c.file, campaign.Documents)
		}
		if len(campaign.RawDocuments) != c.carrier {
			t.Fatalf("%s: %d carrier records, want %d", c.file, len(campaign.RawDocuments), c.carrier)
		}
	}
}

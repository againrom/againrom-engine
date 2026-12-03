package game

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/ui"
)

func TestEditRowAuthoredStructureAndRecordFields(t *testing.T) {
	firstBytes, first := openRecords(t)
	for _, tc := range []struct {
		name            string
		x               *MapInspector
		raw             []byte
		kind, owner     int64
		fields, written string
	}{
		{"first", first.Document().Edits.(*mapInspectionEdits).inspector, firstBytes, 5, 1,
			"1cd22f1e83b58d90796a2c1886690e026e39b97f4912f1dd554823adc82f431b", "7c06805804d9625cb07569146a99c53db4188a555406b065d0ca2df068b3da65"},
		{"second", secondTestInspector(t), secondFixtureMap(), 34, 2,
			"7aa4ef6cd6e32868d84b379913a3dba39d40b2f8ba3c717ae3916a888522d6fa", "d1b0f6a6deedc97a990b3781281e994732fc380036af2e660f9f0ab45e1053d4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.x.inspect(tc.raw, "records.alm")
			if err != nil {
				t.Fatal(err)
			}
			s := d.Edits.(*mapInspectionEdits)
			before := recordByKind(t, d, ui.KindUnit, 0).Key
			next, err := s.AddRecord(ui.InspectionNewRecord{Kind: ui.KindStructure, Cell: image.Pt(20, 20), HasCell: true,
				Values: []ui.InspectionFieldValue{{Key: "kind", Value: tc.kind}, {Key: "owner", Value: tc.owner}}})
			if err != nil {
				t.Fatal(err)
			}
			added := recordByKind(t, next, ui.KindStructure, next.AddedRecord.Index)
			if added.Player != int(tc.owner) || before == 0 || recordByKind(t, next, ui.KindUnit, 0).Key != before {
				t.Fatalf("new structure owner %d, unit key %d", added.Player, before)
			}
			fields := sha256.New()
			for _, kind := range []ui.RecordKind{ui.KindUnit, ui.KindStructure, ui.KindPlayer} {
				r := recordByKind(t, next, kind, 0)
				fmt.Fprintf(fields, "%q %q %q %q\n", kind, r.Name, r.Hover, r.Details)
				for _, f := range s.Fields(kind, 0) {
					fmt.Fprintf(fields, "%q %q %q %d %q\n", f.Key, f.Label, f.Section, f.Value, f.TextValue)
				}
			}
			if got := fmt.Sprintf("%x", fields.Sum(nil)); got != tc.fields {
				t.Errorf("record fields %s, want %s", got, tc.fields)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(next.SourceBytes)); got != tc.written {
				t.Errorf("written map %s, want %s", got, tc.written)
			}
			if _, err := s.Undo(); err != nil || !bytes.Equal(s.model.Bytes(), tc.raw) {
				t.Fatalf("undo did not restore the authored map: %v", err)
			}
		})
	}
}

func TestEditRowSpeakerLabelsFollowTheOpenMap(t *testing.T) {
	x := heroLabelInspector(t, base.Profile{Language: "english"}, 0)
	for _, tc := range []struct {
		format alm.Format
		raw    []byte
		word   string
	}{
		{alm.FirstFormat, heroLoseMap(t), "editor.message.role.23"},
		{alm.SecondFormat, secondFixtureMap(), "editor.message.role.24"},
	} {
		original := editRows[tc.format]
		row := *original
		row.heroRoles = []heroRole{{ID: 22, Word: tc.word}}
		editRows[tc.format] = &row
		t.Cleanup(func() { editRows[tc.format] = original })
		d, err := x.inspect(tc.raw, "roles.alm")
		if err != nil {
			t.Fatal(err)
		}
		want := x.inspectionUTF8(x.word(tc.word))
		if d.HeroRoles[2] != want {
			t.Errorf("role %q, want %q", d.HeroRoles[2], want)
		}
		found := false
		for _, target := range d.Script.Targets[mapload.ScriptUnit] {
			if target.Value == 10002 {
				found = strings.HasSuffix(target.Name, want)
			}
		}
		if !found || !bytes.Equal(tc.raw, d.SourceBytes) {
			t.Fatal("role target or source bytes differ")
		}
	}
}

func TestEditRowTestMissionUsesTheCampaignCandidate(t *testing.T) {
	first := newTestPlayFixture(t).x
	second := secondTestInspector(t)
	raw := secondFixtureMap()
	for _, n := range []int{3, 10} {
		addr, _ := MissionMap(n)
		second.archives.Containers.Overlay(addr, func() ([]byte, error) { return raw, nil })
	}
	ten, _ := MissionMap(10)
	for _, tc := range []struct {
		x            *MapInspector
		raw          []byte
		source, kind string
		number       int
	}{
		{first, heroLoseMap(t), ten, mod.MissionGuest, 21},
		{second, raw, ten, mod.MissionReplace, 10},
		{second, raw, "loose.alm", mod.MissionReplace, 3},
	} {
		model, err := mapedit.New(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		host := mapInspectionEdits{inspector: tc.x, model: model}
		if err := host.TestPlayRefusal(); err != nil {
			t.Fatal(err)
		}
		m, err := tc.x.testMissionOf(host.row(), tc.source)
		if err != nil || m.Kind != tc.kind || m.Number != tc.number || !bytes.Equal(model.Bytes(), tc.raw) {
			t.Fatalf("mission %s %d, want %s %d: %v", m.Kind, m.Number, tc.kind, tc.number, err)
		}
	}
	model, err := mapedit.New(heroLoseMap(t))
	if err != nil {
		t.Fatal(err)
	}
	host := mapInspectionEdits{inspector: second, model: model}
	if err := host.TestPlayRefusal(); err == nil || !strings.Contains(err.Error(), "no guest missions") {
		t.Fatalf("guest in second campaign: %v", err)
	}
}

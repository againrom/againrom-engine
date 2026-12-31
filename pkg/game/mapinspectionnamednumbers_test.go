package game

import (
	"encoding/binary"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapedit"
	"againrom/pkg/scriptprofile"
)

// A new unit takes no number a speaker row or a check still names, and a new
// group no number a script or an outpost names, in both games.
func TestNewUnitsAndGroupsPassNumbersTheMapStillNames(t *testing.T) {
	// The second game's map gets outposts of groups 1 and 9 (type 10), counted
	// in its metadata.
	outposts := secondFixtureMap()
	le := binary.LittleEndian
	le.PutUint32(outposts[alm.FileHeaderSize+alm.RecordHeaderSize+alm.SecondMeta10Count:], 2)
	le.PutUint32(outposts[12:], le.Uint32(outposts[12:])+1)
	head := make([]byte, alm.RecordHeaderSize)
	le.PutUint32(head[0:], 7)
	le.PutUint32(head[4:], alm.RecordHeaderSize)
	le.PutUint32(head[8:], 32)
	le.PutUint32(head[12:], alm.SecondTypeOutposts)
	entry := make([]byte, 32)
	le.PutUint32(entry, 1)
	le.PutUint32(entry[16:], 9)
	outposts = append(append(outposts, head...), entry...)

	games := map[string]func() *mapInspectionEdits{
		"first": func() *mapInspectionEdits {
			_, e := openRecords(t)
			return e.Document().Edits.(*mapInspectionEdits)
		},
		"second": func() *mapInspectionEdits {
			d, err := secondTestInspector(t).inspect(outposts, "second.alm")
			if err != nil {
				t.Fatal(err)
			}
			return d.Edits.(*mapInspectionEdits)
		},
	}
	for name, open := range games {
		for _, naming := range []string{"speaker", "check"} {
			s := open()
			clone := func() (int, uint32) {
				i, err := s.model.CloneRecord(mapedit.KindUnit, 0, 20<<8|0x80, 20<<8|0x80)
				if err != nil {
					t.Fatal(err)
				}
				id, err := s.speakerUnitID(i)
				if err != nil {
					t.Fatal(err)
				}
				return i, uint32(id)
			}
			place := func(k mapedit.Kind, rec []byte, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.model.Place(k, rec); err != nil {
					t.Fatal(err)
				}
			}
			i, gone := clone()
			if naming == "speaker" {
				if err := s.model.SetMapSpeakers([]alm.MapSpeaker{{Number: alm.FirstMapSpeaker, Unit: uint16(gone), Name: "Lady"}}); err != nil {
					t.Fatal(err)
				}
			} else {
				target := uint32(0)
				for op := uint32(1); op < 200 && target == 0; op++ {
					if scriptprofile.ComparesUnit(s.model.Profile().Ops, op, 0x10002, 1) {
						target = op
					}
				}
				rec, err := mapedit.NewScriptNode("", target, 1, mapedit.ScriptParam{Type: 4, Value: 10001})
				place(mapedit.KindCondition, rec, err)
				rec, err = mapedit.NewScriptNode("", 0x10002, 2, mapedit.ScriptParam{Type: 1, Value: gone})
				place(mapedit.KindCondition, rec, err)
				rec, err = s.model.NewTrigger(alm.ScriptTrigger{Name: "Attacks", Left: []uint32{1}, Right: []uint32{2}, Cmp: []uint32{0}, Once: 1})
				place(mapedit.KindTrigger, rec, err)
			}
			if err := s.model.Delete(mapedit.KindUnit, i); err != nil {
				t.Fatal(err)
			}
			if _, got := clone(); got == gone {
				t.Errorf("%s game, %s: a new unit took number %d", name, naming, got)
			}
		}

		s := open()
		if name == "second" {
			// A paste into another map takes its new groups above this.
			if got, err := s.model.HighestGroup(); err != nil || got != 9 {
				t.Errorf("the highest group is %d, %v; an outpost names 9", got, err)
			}
		}
		free := s.freeGroup(-1)
		if name == "second" && free == 1 {
			t.Errorf("a new group took number 1, which an outpost names")
		}
		rec, err := mapedit.NewScriptNode("", 0x10002, 1, mapedit.ScriptParam{Type: 2, Value: uint32(free)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.model.Place(mapedit.KindAction, rec); err != nil {
			t.Fatal(err)
		}
		if got := s.freeGroup(-1); got == free {
			t.Errorf("%s game: a new group took number %d, which the script names", name, got)
		}
	}
}

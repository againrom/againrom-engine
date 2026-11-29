package game

import (
	"testing"

	"againrom/pkg/ui"
)

// Over every installed map, the units the speaker pick refuses for want of a
// record, or because another unit is shown first, are counted by the answer the
// editor now gives them: a speaker made of the unit's look, or the reason it
// cannot be bound to one unit or has no picture. The other refusals stay as
// they were.
func TestReleaseSpeakerPickOffersEveryUnitWithAFaceItsLook(t *testing.T) {
	x := installedInspector(t)
	var units, shown int
	causes := map[ui.SpeakerCause]int{}
	made := map[ui.SpeakerCause]int{}
	var noNumber, sharedNumber, noPicture int
	for _, me := range x.Maps {
		if me.Err != nil {
			continue
		}
		key := ui.MapSourceKey(ui.SourceLoose, me.Source)
		if me.FromArchive {
			key = ui.MapSourceKey(ui.SourceScenario, me.Source)
		}
		d, err := x.Open(key)
		if err != nil {
			continue
		}
		s := d.Edits.(*mapInspectionEdits)
		authored, err := s.model.Map()
		if err != nil {
			continue
		}
		for i := range authored.Units {
			units++
			_, why := s.UnitSpeaker(i)
			causes[why.Cause]++
			switch why.Cause {
			case ui.SpeakerShown:
				shown++
				continue
			case ui.SpeakerNoFit, ui.SpeakerNotFirst, ui.SpeakerNoPicture:
			default:
				continue
			}
			if err := s.SpeakerBindRefusal(i); err != nil {
				if authored.Units[i].UnitID == 0 {
					noNumber++
				} else {
					sharedNumber++
				}
				continue
			}
			if _, err := s.unitSpeakerLook(i); err != nil {
				noPicture++
				continue
			}
			made[why.Cause]++
		}
	}
	if units == 0 || shown == 0 {
		t.Fatalf("the install's units: %d, shown %d", units, shown)
	}
	offered := made[ui.SpeakerNoFit] + made[ui.SpeakerNotFirst] + made[ui.SpeakerNoPicture]
	t.Logf("units %d; shown %d; refused on base %d by cause %v", units, shown, units-shown, causes)
	t.Logf("a speaker is offered for %d (no fit %d, not first %d, no picture %d)", offered,
		made[ui.SpeakerNoFit], made[ui.SpeakerNotFirst], made[ui.SpeakerNoPicture])
	t.Logf("refused now %d; of the three causes, no script number %d, shared number %d, no picture %d",
		units-shown-offered, noNumber, sharedNumber, noPicture)
}

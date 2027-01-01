package game

import (
	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/rowtable"
)

// recordReadRules selects the Unit layout, zero wind-up duration, hero
// attributes and mission hire rows for one game and document kind.
type recordReadRules struct {
	profile       *sav.Profile
	zeroCharge    int32
	modifiedStats bool
	hires         *hireProfile
	// handOver: U44 holds a Spell only inside its own order (SAV-1545).
	handOver bool
}

type recordReadRows map[campaignRecordKind]recordReadRules

var recordReaders = rowtable.New("record reader", "Save",
	rowtable.Row[recordReadRows]{Name: "rom1", Value: recordReadRows{
		missionRecord: {profile: sav.FirstGame, handOver: true},
		townRecord:    {profile: sav.FirstGame, handOver: true},
	}},
	rowtable.Row[recordReadRows]{Name: "rom2", Value: recordReadRows{
		missionRecord: {profile: sav.SecondGame, zeroCharge: 256, modifiedStats: true, hires: &bankHires},
		townRecord:    {profile: sav.SecondGame, modifiedStats: true},
	}},
)

func recordRulesFor(e base.Edition, kind campaignRecordKind) recordReadRules {
	return recordReaders.Of(e.Save)[kind]
}

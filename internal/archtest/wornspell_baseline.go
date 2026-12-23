package archtest

// CommittedSpellDeletionSites is each production file's Spell deletion count
// outside the worn-change transaction: SAV projections that split a Spell into
// its own row, the registry's own row write, the native basis comparison copy,
// the source actor's removal virtual, and the character file's copy of an item
// without the cast an original file cannot hold. A fall lowers its row in the
// same commit; a rise or a new file fails.
var CommittedSpellDeletionSites = Ratchet{What: "Spell deletions", Record: "CommittedSpellDeletionSites",
	Instead: "a worn item's Spell changes through sim.TakeOffWorn in " + WornChangeFile, Committed: map[string]int{
		"pkg/game/cityobjectprojection.go": 2,
		"pkg/game/currentobjects.go":       2,
		"pkg/game/struckcast.go":           1,
		"pkg/sim/itemunit.go":              2,
		"pkg/sim/nativebasismutation.go":   2,
		"pkg/sim/savedobjectsmutation.go":  1,
		"pkg/sim/sourceequipmove.go":       1,
	}}

package game

import (
	"strings"

	"againrom/pkg/sim"
)

// cityExportNotice returns a player-facing disclosure naming the approximation
// a city SAV export used (DIV-1322), or "" when none applied. It only reads
// state a writer already decided and refuses nothing. A mission-path export
// (world != nil) gets no notice here; playerMissionSave folds that empty
// result into its own disclosure.
//
// rawOffered must be the session's own advisory value captured before
// citySnapshotFromMission normalizes city.Offered, or the check below compares
// an already-normalized value against itself and never fires.
func cityExportNotice(n *FrontEnd, city Snapshot, rawOffered int, world *sim.World) string {
	if n == nil || n.Town == nil || world != nil {
		return ""
	}
	var notes []string
	if rawOffered != n.Town.Chapter() {
		notes = append(notes, "the settled-town advisory banner does not survive this export and resets on load (DIV-1322)")
	}
	if len(notes) == 0 {
		return ""
	}
	return "Approximated for SAV: " + strings.Join(notes, "; ") + "."
}

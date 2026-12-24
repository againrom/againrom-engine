package mapload

import (
	"slices"

	"againrom/pkg/sim"
)

// memberPoint is where members take their steps on the World that holds them.
type memberPoint uint8

const (
	// membersPlaced is a start's World with the party placed on it.
	membersPlaced memberPoint = iota
	// membersRebuilt is that World built again with the mission's script.
	membersRebuilt
	// memberEnters is the hero of a player who enters a running map.
	memberEnters
)

// memberWalk is what the steps read: the World, the members with their
// entities, and the placed World of membersRebuilt.
type memberWalk struct {
	w     *sim.World
	party []PartyMember
	st    Start
	t     *Table
	base  *sim.World
	// players puts the World's Players in; a running map holds them.
	players func() error
}

// memberSteps are the steps in their order. A step runs at every point its
// row does not leave out, so one added for a start runs at an entry too.
var memberSteps = []struct {
	not []memberPoint
	do  func(memberWalk) error
}{
	// A start weighs the codes held before its members' loads are restored, an
	// entry after them.
	{[]memberPoint{memberEnters}, weighMemberCodes},
	{[]memberPoint{memberEnters}, func(m memberWalk) error { return m.players() }},
	{[]memberPoint{membersRebuilt}, func(m memberWalk) error { initializePotions(m.w, m.party, m.st, m.t); return nil }},
	{[]memberPoint{membersPlaced, memberEnters}, func(m memberWalk) error { m.w.CopyPotionEffects(m.base); return nil }},
	{nil, func(m memberWalk) error { return initializeOriginalHumanMovement(m.w, m.party, m.st) }},
	// StartCampaignMission drops them once the placed World is complete.
	{[]memberPoint{membersPlaced}, func(m memberWalk) error { dropTownPotionRecords(m.w, m.party, m.st); return nil }},
	{[]memberPoint{membersPlaced, membersRebuilt}, weighMemberCodes},
}

func weighMemberCodes(m memberWalk) error {
	declareItemWeights(m.w, m.t)
	return nil
}

// walkMemberSteps takes the members of m through the steps of point at.
func walkMemberSteps(at memberPoint, m memberWalk) error {
	for _, step := range memberSteps {
		if slices.Contains(step.not, at) {
			continue
		}
		if err := step.do(m); err != nil {
			return err
		}
	}
	return nil
}

package game

import (
	"time"

	"againrom/pkg/town"
)

func (t *townScreen) schoolPage() *town.Scene { return t.roomView("school").scene() }

func (t *townScreen) schoolColumn() *town.Target {
	return t.schoolPage().Actor("column").(*town.Target)
}

func (t *townScreen) schoolTraining() *town.Training {
	return t.schoolPage().Actor("training").(*town.Training)
}

func (t *townScreen) schoolDiamond() *town.Bounce {
	return t.schoolPage().Actor("diamond").(*town.Bounce)
}

func (t *townScreen) schoolShine() *town.Cycle {
	return t.schoolPage().Actor("shine").(*town.Cycle)
}

func (t *townScreen) townAnimationNow() time.Time {
	if now := t.draws.animationClock(); now != nil {
		return now()
	}
	return time.Now()
}

// schoolMemberClass is the shown member's class: fighter 0, mage 1, -1 with
// no member.
func (t *townScreen) schoolMemberClass() int {
	party, member := t.shopParty(), t.shopMemberIndex()
	if member < 0 || member >= len(party) {
		return -1
	}
	if party[member].Mage {
		return schoolMageClass
	}
	return schoolFighterClass
}

func (t *townScreen) inSchoolTraining() bool {
	return t != nil && (t.room == roomSchool || t.room == roomTalk && t.dialogueBuilding == TownSchool)
}

// enterSchoolPage enters the school page; without a session it only returns
// the page to one never entered.
func (t *townScreen) enterSchoolPage() {
	t.schoolHover = -1
	if t.sess == nil {
		t.schoolPage().Reset()
		return
	}
	t.schoolPage().Enter()
}

func (t *townScreen) TownSurfaceHover(cell int) {
	t.schoolHover = -1
	if t.inSchoolTraining() && cell >= 0 && cell < 10 && cell/5 == t.schoolMemberClass() && !t.schoolTrainingBusy() {
		t.schoolHover = cell % 5
	}
}

func (t *townScreen) leaveSchoolTraining() {
	t.schoolPage().Reset()
	t.schoolSounds.Stop()
	if t.soundRoom() != roomSchool && t.audioRoom == "school" {
		t.destroyRoomAudio()
	}
}

// SchoolTrainingActive stops the school's pictures under a menu, a film and
// a loss of focus. The gate, both idle clocks and the shine keep the time
// (TOWN-433, TOWN-499, TOWN-729).
func (t *townScreen) SchoolTrainingActive(active bool) {
	if t == nil || t.sess == nil || t.townDescription() == nil || t.townDescription().Room("school") == nil {
		return
	}
	t.runScene(t.schoolPage(), active, t.inSchoolTraining())
}

// retargetSchoolColumn raises a step of the member picker on the school page
// with the class before and after it: each step restarts the wait for the turn.
func (t *townScreen) retargetSchoolColumn(previousMage, mage bool) {
	if t.room != roomSchool {
		return
	}
	t.schoolPage().Event("class-change", schoolClassForMage(previousMage), schoolClassForMage(mage))
}

func schoolClassForMage(mage bool) int {
	if mage {
		return schoolMageClass
	}
	return schoolFighterClass
}

func (t *townScreen) schoolTrainingBusy() bool {
	return t != nil && t.schoolTraining().Busy(t.schoolPage())
}

// schoolColumnShown answers the column frame the scene draws and whether it
// draws one.
func (t *townScreen) schoolColumnShown() (int, bool) {
	col := t.schoolColumn()
	if !col.Ready {
		return col.Frame, false
	}
	art := t.schoolArt()
	if art == nil {
		return col.Frame, false
	}
	frames := schoolColumnFrames(t.townDescription(), art)
	return col.Frame, col.Frame >= 0 && col.Frame < len(frames) && frames[col.Frame] != nil
}

// schoolPanelClass is the displayed endpoint, not the newly selected class.
// Older synthetic front ends without entry state retain their static panel.
func (t *townScreen) schoolPanelClass() int {
	class := t.schoolMemberClass()
	if class < 0 || t.schoolTrainingBusy() {
		return -1
	}
	col := t.schoolColumn()
	if !col.Ready {
		return class
	}
	for c := schoolFighterClass; c < schoolClassCount; c++ {
		if col.Frame == col.Endpoint(c) {
			return c
		}
	}
	return -1
}

// AdvanceTownSurfaceAnimation is called only by the town room compositor.
// Selection, hit-testing, app update ticks, and snapshot reads cannot advance
// a room page.
func (t *townScreen) AdvanceTownSurfaceAnimation() {
	t.pageBoard().painted(t)
	if t.inTavernInterior() {
		sc := t.roomView("tavern").scene()
		if t.advanceUnlessTalk(sc) {
			t.advanceTavernSeats(sc)
		}
		return
	}
	if t.inSchoolTraining() {
		t.advanceUnlessTalk(t.schoolPage())
	}
}

// advanceUnlessTalk is one paint step of a scene that an open conversation may
// hold (TOWN-678, TOWN-727, TAVERN-102). It reports whether the step ran.
func (t *townScreen) advanceUnlessTalk(sc *town.Scene) bool {
	if t.room == roomTalk && sc.TalkHolds() {
		return false
	}
	sc.Advance()
	return true
}

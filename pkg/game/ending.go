package game

import (
	"errors"
	"image"
	"os"

	"againrom/pkg/formats/fame"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
	"againrom/pkg/words"
)

// TerminalMission is the one end-of-campaign test: the installed flag plus the
// original main-mission gate, not the absence of a successor (REG-SCN-063,
// SAV-890), or the edition's end stage reached by the bank (R2-ENGINE-422).
func (c Campaign) TerminalMission(n int, stage int32) bool {
	return c.endedAt(stage) || n > 0 && n%10 == 0 && c.Last[n]
}

// winEndsCampaign reports that a win of mission n over w ends the campaign. It
// reads the stage the won world leaves, which the bank has not taken yet.
func (f *FrontEnd) winEndsCampaign(n int, w *sim.World) bool {
	stage := f.Town.campaignStage()
	if bank, ok := w.ROM2ScenarioState(); ok && f.Town.holdsDestinations() {
		stage = bank[768]
	}
	return f.Campaign.Value().TerminalMission(n, stage)
}

func (c Campaign) endedAt(stage int32) bool { return c.EndStage > 0 && stage >= c.EndStage }

// A finished campaign is neither a city nor a mission, so no SAV holds it.
var errCompletedCampaignFile = errors.New("this save holds a completed campaign; the game has no save point after the campaign ends, so it cannot be loaded")

func (c Campaign) completedBy(t *Town) bool {
	if t == nil {
		return false
	}
	stage := t.campaignStage()
	if c.endedAt(stage) {
		return true
	}
	for _, n := range c.Main {
		if c.TerminalMission(n, stage) && t.Done(n) {
			return true
		}
	}
	return false
}

func (f *FrontEnd) completedCampaign() bool {
	return f.Campaign.Value().completedBy(f.Town)
}

// Installed art is shared by the campaign ending and the read-only hall view.
func (f *FrontEnd) endingArt() *ui.EndingView {
	if f.endingAssets == nil {
		f.endingAssets = &ui.EndingView{}
		view := f.endingAssets
		view.HallFont = f.documentFont()
		if f.Archives != nil && f.Archives.Containers != nil {
			if credits := installText(f.Archives.Containers, hallCreditsSource.at(), f.textCode()); credits.present() {
				view.Credits = credits.lines()
			}
			set, _ := loadScreen(f.Archives.artSource(), ScreensDescription(f.profile()), "hall-of-fame")
			view.HallBackground = rgbaOf(set.Picture("background"))
			view.HallOK = [2]*image.RGBA{rgbaOf(set.Picture("ok/0")), rgbaOf(set.Picture("ok/1"))}
		}
	}
	return f.endingAssets
}

func (f *FrontEnd) hallOfFame() ui.EndingView {
	view := *f.endingArt()
	store := f.hallStore
	if store.OriginalDir == "" && f.Archives != nil {
		store.OriginalDir = f.Archives.Root
	}
	if records, err := store.read(); err == nil {
		view.HallAvailable = true
		for _, row := range records {
			view.Hall = append(view.Hall, ui.EndingHallRow{Name: vfs.DecodeText([]byte(row.Name)), Score: row.Score})
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		view.HallProblem = words.Said(f.Words.Engine, err)
	}
	return view
}

// A captured result remains pending until the profile table has been committed.
func (f *FrontEnd) campaignEnding() (ui.EndingView, bool) {
	if !f.completedCampaign() {
		return ui.EndingView{}, false
	}
	store := f.hallStore
	if store.OriginalDir == "" && f.Archives != nil {
		store.OriginalDir = f.Archives.Root
	}
	var writeErr error
	if result := f.fame.Result; result != nil && !result.Recorded && store.Dir != "" {
		_, writeErr = store.add(fame.Record{Name: result.Name, Score: result.Score})
		result.Recorded = writeErr == nil
	}
	view := f.hallOfFame()
	if writeErr != nil && view.HallProblem == "" {
		view.HallProblem = words.Said(f.Words.Engine, words.Refuse("ending.profile_write", fameFileName))
	}
	if result := f.fame.Result; result != nil {
		view.HasScore, view.Score, view.Recorded = true, result.Score, result.Recorded
	}
	for _, member := range f.Carried {
		if member.PlayerCharacter {
			view.Hero = member.Name
			break
		}
	}
	view.Gold = f.Town.Gold()
	return view, true
}

// leaveCampaignEnding is the terminal route's campaign reset (FAME-029). A
// result the hall store has not accepted keeps the completed campaign so the
// hall can retry it. The credits rule outlives the reset.
func (f *FrontEnd) leaveCampaignEnding() {
	if result := f.fame.Result; result != nil && !result.Recorded {
		return
	}
	hall := f.Town.creditsToHall()
	f.resetSessionForNewGame()
	f.Town.creditsHall = hall
}

// creditsToHall reports that the credits of the main menu close to the Hall
// of Fame: the second game's campaign stands at its end (R2-ENGINE-442).
func (t *Town) creditsToHall() bool {
	return t != nil && (t.creditsHall || t.second.ended())
}

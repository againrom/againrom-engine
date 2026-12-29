package game

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"syscall"

	"againrom/pkg/hostfile"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
	"againrom/pkg/words"
)

// refusalCondition is a closed save point: the key of a refusal table row
// and the target errors.Is matches the row by.
type refusalCondition uint8

const (
	refusedNoGame refusalCondition = iota + 1
	refusedCompleted
	refusedWorldMapReturn
	refusedListMap
	refusedTalk
	refusedNotice
	refusedWorldMap
	refusedLost
	refusedHere
	refusedPassage
	refusedRoom
	refusalConditions
)

func (c refusalCondition) Error() string { return "save refusal " + strconv.Itoa(int(c)) }

// saveRefusal is a refusal table row: condition, the engine word naming the
// reason (DIV-4297) and the error text. A row without a word shows its text
// and names no reason.
type saveRefusal struct {
	condition  refusalCondition
	reasonWord string
	word       string
	text       string
}

func (r saveRefusal) Error() string {
	if r.text != "" {
		return r.text
	}
	if r.word != "" {
		return (words.Book{}).Text(r.word)
	}
	return ""
}

func (r saveRefusal) playerWord() string {
	if r.reasonWord != "" {
		return r.reasonWord
	}
	return r.word
}

func (r saveRefusal) Is(target error) bool {
	return target == r.condition || r.reasonWord != "" && target == errSavingUnavailable
}

// refusalTable is one game's save point refusals, keyed by condition.
type refusalTable [refusalConditions]saveRefusal

func refusals(rows ...saveRefusal) *refusalTable {
	var t refusalTable
	for _, r := range rows {
		t[r.condition] = r
	}
	return &t
}

func (t *refusalTable) refuse(c refusalCondition) error { return t[c] }

// holds reports whether the table has a row for condition c. A table that
// holds refusedHere admits a save only at a point the session's
// second-campaign state states; a first-game session holds no such state
// (campaignService), so the rules' second-campaign tests are idle there.
func (t *refusalTable) holds(c refusalCondition) bool { return t[c] != (saveRefusal{}) }

// townSavePoint refuses a save taken off the map: a town that holds an open
// talk, the world map (the party has left every place), and a town the table
// refuses here; otherwise a town that is not open.
func (t *refusalTable) townSavePoint(f *FrontEnd) error {
	var c *secondCampaign
	if f.Town != nil {
		c = f.Town.second
	}
	switch {
	case f.Town.secondSavePoint():
		return nil
	case f.Town.secondNoticePending():
		return t.refuse(refusedTalk)
	case c != nil && c.current == (partyPlace{}):
		return t.refuse(refusedWorldMap)
	case c != nil && c.current.kind == placeTown && c.room != secondTownSquare:
		return t.refuse(refusedRoom)
	case t.holds(refusedHere):
		return t.refuse(refusedHere)
	case !f.Town.Open():
		return t.refuse(refusedNoGame)
	}
	return nil
}

// exportable admits a snapshot with no second-campaign state unless the
// table refuses it here. With that state it admits a quiet town square and a
// mission map without a standing message; a town's shop and inn refuse. A won mission is admitted once the
// player answered its panel with Continue (owner direction); a
// lost one never is.
func (t *refusalTable) exportable(s Snapshot) error {
	if s.second == nil {
		if t.holds(refusedHere) {
			return t.refuse(refusedHere)
		}
		return nil
	}
	if s.Mission == 0 {
		if s.noticeOpen {
			return t.refuse(refusedTalk)
		}
		if room := s.second.Room; room != nil && *room != secondTownSquare {
			return t.refuse(refusedRoom)
		}
		if s.second.validateTown() != nil || len(s.World) != 0 || len(s.Party) == 0 || s.Residue.hasMissionState() {
			return t.refuse(refusedHere)
		}
		return s.second.validate()
	}
	var w sim.World
	if err := w.UnmarshalBinary(s.World); err != nil {
		return err
	}
	switch {
	case s.Residue.MissionLost || w.Outcome() == sim.OutcomeLost:
		return t.refuse(refusedLost)
	case s.noticeOpen || w.Outcome() == sim.OutcomeWon && !s.victoryContinued:
		return t.refuse(refusedNotice)
	case !secondSaveMission(int(s.Mission)) || s.second.Current != (currentSecondLocation{1, int(s.Mission)}) || s.Residue.FogVisible == nil || !w.Script().Dialect().HoldsScriptState():
		return t.refuse(refusedHere)
	}
	return s.second.validate()
}

// refuseCompleted refuses a town save of a completed campaign: at the bank's
// end stage when the snapshot holds a bank, the campaign the ending leaves no
// save point after (DIV-906); otherwise when the restored town completed it.
// admitSave asks it after exportable, so a snapshot without a bank reaches
// it only in a game whose table does not refuse that snapshot here.
func (t *refusalTable) refuseCompleted(f *FrontEnd, s Snapshot) error {
	if s.Mission != 0 {
		return nil
	}
	campaign := f.Campaign.Value()
	if s.second != nil {
		if campaign.endedAt(s.second.Bank[768]) {
			return t.refuse(refusedCompleted)
		}
		return nil
	}
	town, err := restoreTown(campaign, s)
	if err != nil {
		return err
	}
	if campaign.completedBy(town) {
		return t.refuse(refusedCompleted)
	}
	return nil
}

var (
	firstRefusals = refusals(
		saveRefusal{condition: refusedNoGame, word: "save.refused.no_game"},
		saveRefusal{condition: refusedCompleted, word: "save.refused.completed"},
		saveRefusal{condition: refusedWorldMapReturn, word: "save.refused.world_map_return"},
		saveRefusal{condition: refusedListMap, word: "save.refused.list_map"},
		saveRefusal{condition: refusedPassage, word: "save.refused.passage"},
	)
	secondRefusals = refusals(
		firstRefusals[refusedCompleted],
		firstRefusals[refusedWorldMapReturn],
		firstRefusals[refusedListMap],
		firstRefusals[refusedPassage],
		saveRefusal{condition: refusedTalk, reasonWord: "save.refused.talk", text: errSavingUnavailable.Error()},
		saveRefusal{condition: refusedNotice, reasonWord: "save.refused.notice", text: errSavingUnavailable.Error()},
		saveRefusal{condition: refusedWorldMap, reasonWord: "save.refused.world_map", text: errSavingUnavailable.Error()},
		saveRefusal{condition: refusedLost, reasonWord: "save.refused.lost", text: errSavingUnavailable.Error()},
		saveRefusal{condition: refusedHere, reasonWord: "save.refused.here", text: errSavingUnavailable.Error()},
		saveRefusal{condition: refusedRoom, reasonWord: "save.refused.room", text: errSavingUnavailable.Error()},
	)
)

func refusalReason(err error) (saveRefusal, bool) {
	var r saveRefusal
	return r, errors.As(err, &r) && r.reasonWord != ""
}

// playerSaveError is err as the save dialog shows it: a refusal's reason in
// the install's language, in UTF-8; any other error is itself. What the disk
// refused is said in plain words, and the system's text goes to the log.
func (f *FrontEnd) playerSaveError(err error) error {
	if err == nil {
		return nil
	}
	var r saveRefusal
	if errors.As(err, &r) && r.playerWord() != "" {
		return errors.New(f.Words.Engine.Text(r.playerWord()))
	}
	var changed changedSave
	var restore *hostfile.RestoreReport
	if errors.As(err, &restore) && restore.Skipped {
		book := f.Words.Engine
		var text string
		switch {
		case errors.Is(restore, hostfile.ErrChanged), hostfile.IsCollision(restore):
			text = fmt.Sprintf(book.Text("save.refused.outside"), restore.Path)
		case errors.Is(restore, fs.ErrNotExist):
			text = fmt.Sprintf(book.Text("editor.save.failed"), restore.Path+": "+book.Text("load.failure.gone"))
		default:
			text = fmt.Sprintf(book.Text("editor.save.failed"), fmt.Sprintf(book.Text("save.unread"), restore.Path))
		}
		if restore.Backup != "" {
			text += ". " + fmt.Sprintf(book.Text("save.earlierfile"), restore.Backup)
		}
		return errors.New(text)
	}
	if errors.As(err, &changed) && restore == nil {
		return errors.New(f.Words.Engine.Text("save.refused.changed"))
	}
	var wr *words.Refusal
	if !errors.As(err, &wr) {
		name := f.Words.Engine.Text("save.refused.saves_folder")
		if !errors.As(saveDiskError(err, name), &wr) {
			return err
		}
	}
	if errors.As(err, new(syscall.Errno)) {
		fmt.Fprintln(os.Stderr, "againrom: save:", err)
	}
	return errors.New(words.Said(f.Words.Engine, wr))
}

// diskFull are the system's numbers for a disk with no room. Windows answers
// with its own two, not with the POSIX name its syscall package also declares.
var diskFull = map[bool][]syscall.Errno{
	false: {syscall.ENOSPC, syscall.EDQUOT},
	true:  {39, 112},
}[runtime.GOOS == "windows"]

// fileHeld are the system's numbers for a file another program holds; Windows
// answers with its sharing and lock violations.
var fileHeld = map[bool][]syscall.Errno{
	false: {syscall.ETXTBSY, syscall.EBUSY},
	true:  {32, 33},
}[runtime.GOOS == "windows"]

// isHeld reports that err is the system's refusal of a file another program
// holds.
func isHeld(err error) bool {
	var number syscall.Errno
	return errors.As(err, &number) && slices.Contains(fileHeld, number)
}

// savedFolder is how a sentence names the folder of saves at dir.
func savedFolder(dir string) string { return filepath.Base(dir) + string(filepath.Separator) }

// saveRestoreWords are the rollback-failure sentences of the save errors.
var saveRestoreWords = map[string]string{
	"save.refused.disk_full": "save.refused.disk_full_restore",
	"save.refused.read_only": "save.refused.read_only_restore",
	"save.refused.file_held": "save.refused.file_held_restore",
}

// saveDiskError is a failed write into the folder of saves with the words the
// player reads for a full disk, a closed folder, a held file and a folder that
// is gone. The system's own error stays in the chain; any other failure is
// itself.
func saveDiskError(err error, name string) error {
	var number syscall.Errno
	var word string
	switch {
	case errors.As(err, &number) && slices.Contains(diskFull, number):
		word = "save.refused.disk_full"
	case isHeld(err):
		word = "save.refused.file_held"
	case errors.Is(err, fs.ErrPermission):
		word = "save.refused.read_only"
	case errors.Is(err, fs.ErrNotExist):
		word = "save.refused.dir_gone"
	default:
		return err
	}
	var report *hostfile.RestoreReport
	if errors.As(err, &report) {
		if word == "save.refused.dir_gone" {
			return fmt.Errorf("%w: %w", words.Refuse("save.refused.dir_gone_restore", report.Error()), err)
		}
		return fmt.Errorf("%w: %w", words.Refuse(saveRestoreWords[word], name, report.Error()), err)
	}
	if word == "save.refused.dir_gone" {
		return fmt.Errorf("%w: %w", words.Refuse(word), err)
	}
	return fmt.Errorf("%w: %w", words.Refuse(word, name), err)
}

// admitSave is the admission ExportCurrentSave applies before it builds a
// document: whether the captured point admits a SAVE at all.
func (f *FrontEnd) admitSave(s Snapshot) error {
	s.game = s.game.Normal()
	if f.campaign().ownsGame(s.game) != nil {
		return errors.New("captured save game differs from installed game")
	}
	rules := campaignOf(s.game).refusals
	if err := rules.exportable(s); err != nil {
		return err
	}
	if s.WorldMapReturn != nil {
		return rules.refuse(refusedWorldMapReturn)
	}
	return rules.refuseCompleted(f, s)
}

// saveAdmission answers the save dialog's admission request without
// building a file. Only a refusal is a reason; any other error answers nil.
func (f *FrontEnd) saveAdmission(request ui.SaveRequest) error {
	err := f.captureSave(captureTentative, request.OnMap, func(s Snapshot, _ string) error {
		return f.admitSave(s)
	})
	if _, ok := refusalReason(err); !ok {
		return nil
	}
	return f.playerSaveError(err)
}

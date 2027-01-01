package game

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"againrom/pkg/formats/sav"
	"againrom/pkg/random"
	"againrom/pkg/ui"
)

// fileLeaves is what a file read by its records states beside them, and which
// of its leaves the LOAD does without.
type fileLeaves struct {
	mission *currentActionData
	random  *random.Session
	// copied: the file has an engine document to read in place of leaves that
	// do not fit.
	copied bool
	lost   []string
}

func fileLeavesOf(from sav.LoadSource) (*fileLeaves, error) {
	l := &fileLeaves{copied: from.Copy != nil}
	for _, leaf := range from.Unread {
		l.lose(leaf.Name, leaf.Err)
	}
	if from.Random != nil {
		s := sessionOfLeaf(*from.Random)
		l.random = &s
	}
	if from.Mission == nil {
		return l, nil
	}
	var err error
	if l.mission, err = readMissionRows(from.Mission); err != nil {
		return nil, damagedSave(err)
	}
	if rows := l.mission.Mission; rows.Kept == nil && from.Copy != nil {
		rows.takeCopied(from.Copy)
	}
	if spare := l.mission.Mission.Spare; l.random == nil && spare != nil {
		s := sessionOfLeaf(*spare)
		l.random = &s
	}
	return l, nil
}

// stateMission gives src the rows and the random session of its mission.
func (l *fileLeaves) stateMission(src *originalSource) {
	if l.mission != nil {
		src.mission = l.mission.Mission
	}
	if l.random != nil {
		src.campaign.randomSession = *l.random
	}
}

// lose records a leaf the LOAD goes on without: what it states comes from the
// records.
func (l *fileLeaves) lose(name string, err error) {
	fmt.Fprintf(os.Stderr, "save: the leaf %s is left out, its fields come from the records: %v\n", name, err)
	if l != nil && !slices.Contains(l.lost, name) {
		l.lost = append(l.lost, name)
	}
}

// leafMisfit is a fault of leaves that read and are not of these records.
type leafMisfit struct{ err error }

func (m *leafMisfit) Error() string { return "the leaves do not fit the records: " + m.err.Error() }
func (m *leafMisfit) Unwrap() error { return m.err }

// misfit answers err, a fault of the actions leaf against the records: an
// error that ends this LOAD where the file has an engine document, else nil,
// and the LOAD goes on by the records.
func (l *fileLeaves) misfit(err error) error {
	if l != nil && l.copied {
		return &leafMisfit{err}
	}
	l.lose(sav.NativeActionsName, err)
	return nil
}

// lostRows tells the player what the lost leaves held.
func (l *fileLeaves) lostRows(mission bool) []ui.ModMismatchRow {
	if l == nil {
		return nil
	}
	var rows []ui.ModMismatchRow
	for _, name := range l.lost {
		part := ""
		switch {
		case name == sav.NativeSessionName:
			part = ui.LostChance
		case name == sav.NativeActionsName && mission:
			part = ui.LostMission
		case name == sav.NativeActionsName:
			part = ui.LostTown
		default:
			continue
		}
		rows = append(rows, ui.ModMismatchRow{Kind: ui.ModMismatchPart, What: part})
	}
	return rows
}

// readSave gives read what a LOAD of saved reads. Where the leaves turn out not
// to fit the records, read begins again, once, with the engine document of the
// file, and where that document does not open, by the rows that spare it
// (spareMission); read leaves nothing behind when it fails.
func readSave(saved []byte, read func(sav.LoadSource) error) error {
	from, err := sav.LoadDocument(saved, savedLeafValue)
	if err != nil {
		err = damagedSave(err)
	} else {
		err = read(from)
	}
	var misfit *leafMisfit
	if from.Copy != nil && errors.As(err, &misfit) {
		fmt.Fprintf(os.Stderr, "save: %v; the LOAD begins again by the engine document\n", misfit)
		return read(sav.LoadSource{Saved: from.Copy})
	}
	if err == nil {
		return nil
	}
	spare, ok := spareMission(saved)
	if !ok {
		return err
	}
	fmt.Fprintf(os.Stderr, "save: %v; the LOAD begins again by the records and their rows\n", err)
	return read(spare)
}

// spareMission is the source of a mission whose engine document does not open,
// where its rows say that they and the records do in its place (Spare).
func spareMission(saved []byte) (from sav.LoadSource, ok bool) {
	from, err := sav.LoadRecords(saved, savedLeafValue, engineOpens)
	if err != nil || from.Mission == nil {
		return from, false
	}
	a, err := readMissionRows(from.Mission)
	return from, err == nil && a.Mission.Spare != nil
}

// engineOpens reports an engine document whose actions leaf reads and whose
// records make a whole document. One that a newer build wrote is not damaged:
// the LOAD refuses it in its words.
func engineOpens(engine sav.DocumentData) bool {
	_, err := readCurrentActions(&engine)
	if err == nil {
		_, _, err = sav.ReindexDocumentData(engine)
	}
	return err == nil || errors.Is(err, errNewerSave) || errors.Is(err, errInvalidWriterCarriers)
}

// savedLeafValue reads the payload of one leaf of a file, for the choice of what a
// LOAD reads.
func savedLeafValue(doc sav.DocumentData, leaf string) error {
	switch leaf {
	case sav.NativeModsName:
		_, _, err := readModMark(doc)
		return err
	case sav.NativeActionsName:
		if doc.World == nil {
			_, err := readCurrentActions(&doc)
			return err
		}
		raw, _, err := sav.NativeActions(doc.State)
		if err == nil {
			_, err = readMissionRows(raw)
		}
		return err
	}
	return nil
}

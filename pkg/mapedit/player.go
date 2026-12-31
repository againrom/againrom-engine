package mapedit

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"againrom/pkg/formats/alm"
	"againrom/pkg/scriptprofile"
)

const (
	// PlayerLimit is how many players a map may hold.
	PlayerLimit = 16
)

var playerBaseFields = []Field{
	{Key: "name", Label: "Name", Offset: alm.GroupName, Width: alm.GroupNameLen, Text: &alm.PlayerNameText},
	{Key: "colour", Label: "Colour slot", Offset: alm.GroupColour, Width: 4, Min: 0, Max: 15},
	{Key: "control", Label: "Control (0 human, 1 computer)", Offset: alm.GroupControl, Width: 4, Min: 0, Max: 1},
}

func playerFields(e *Editor, _ []byte) []Field {
	return append(append([]Field(nil), playerBaseFields...), playerRelationFields(e)...)
}

// playerRelationFields is one relation field per player of the roster.
func playerRelationFields(e *Editor) []Field {
	var out []Field
	for i := 0; i < min(e.Count(KindPlayer), PlayerLimit); i++ {
		out = append(out, Field{Key: fmt.Sprintf("relation%d", i), Label: fmt.Sprintf("Relation to player %d (0 neutral, 1 hostile, 2 ally)", i+1),
			Offset: alm.GroupRelations + 2*i, Width: 2, Min: 0, Max: 2, Toward: i + 1})
	}
	return out
}

// NewPlayerRecord builds the next roster row without changing the map.
func (e *Editor) NewPlayerRecord() ([]byte, error) {
	w, err := e.placementSection(KindPlayer, "add a player")
	if err != nil {
		return nil, err
	}
	if w.n() >= PlayerLimit {
		return nil, fmt.Errorf("mapedit: the roster already has %d players; maximum %d", w.n(), PlayerLimit)
	}
	return w.sec.blank(w.n()), nil
}

// blankPlayer is the first game's roster row n+1: hostile to every player and
// allied to itself.
func blankPlayer(n int) []byte {
	return newPlayerRow(n, 2)
}

// newPlayerRow is a roster row for player n+1 with the diagonal word self.
func newPlayerRow(n int, self uint16) []byte {
	rec := make([]byte, alm.GroupSize)
	binary.LittleEndian.PutUint32(rec, uint32(min(n+1, 15)))
	binary.LittleEndian.PutUint32(rec[4:], 1)
	binary.LittleEndian.PutUint32(rec[8:], 5000)
	copy(rec[alm.GroupName:alm.GroupName+alm.GroupNameLen], fmt.Sprintf("New Player %d", n+1))
	for j := 0; j < PlayerLimit; j++ {
		value := uint16(1)
		if j == n {
			value = self
		}
		binary.LittleEndian.PutUint16(rec[alm.GroupRelations+2*j:], value)
	}
	return rec
}

// The second game's roster row has the first game's layout; the loader forces
// the diagonal word to 0x12, no claim reads the +4 word as a control, and the
// relation byte is held to the shipped 0, 1 and 2.
const secondSelfRelation = 0x12

func blankSecondPlayer(n int) []byte {
	return newPlayerRow(n, secondSelfRelation)
}

var secondPlayerBaseFields = []Field{
	playerBaseFields[0],
	{Key: "colour", Label: "Colour slot", Offset: alm.GroupColour, Width: 4, Min: 1, Max: 15},
	{Key: "flags", Label: "Word +4 (unread by claims)", Offset: alm.GroupControl, Width: 4, Min: 0, Max: math.MaxUint32},
}

func secondPlayerFields(e *Editor, rec []byte) []Field {
	out := append([]Field(nil), secondPlayerBaseFields...)
	return append(out, playerRelationFields(e)...)
}

// secondPlayerLocked holds the unread word +4 and the diagonal word, which
// the loader overwrites.
func secondPlayerLocked(i int, f Field) bool {
	return f.Key == "flags" || f.Toward == i+1
}

func validatePlayerName(rec []byte) error {
	name := rec[alm.GroupName : alm.GroupName+alm.GroupNameLen]
	if at := bytes.IndexByte(name, 0); at >= 0 {
		name = name[:at]
	}
	if bytes.IndexByte(name, 0x98) >= 0 {
		return fmt.Errorf("mapedit: Name must fit Windows-1251")
	}
	return nil
}

func validatePlayerPlacement(_ *Editor, w walk, rec []byte) error {
	return validatePlayerRow(w, rec, playerBaseFields, -1)
}

func validateSecondPlayerPlacement(_ *Editor, w walk, rec []byte) error {
	return validatePlayerRow(w, rec, secondPlayerBaseFields, w.n())
}

// validatePlayerRow checks a new roster row against fields; a row with a
// diagonal word holds it at secondSelfRelation.
func validatePlayerRow(w walk, rec []byte, fields []Field, diagonal int) error {
	if w.n() >= PlayerLimit {
		return fmt.Errorf("mapedit: the roster already has %d players; maximum %d", w.n(), PlayerLimit)
	}
	for _, f := range fields {
		if f.Text == nil && f.Key != "flags" {
			if v := f.decode(rec[f.Offset:]); v < f.Min || v > f.Max {
				return fmt.Errorf("mapedit: %s %d is outside %d..%d", f.said(), v, f.Min, f.Max)
			}
		}
	}
	if err := validatePlayerName(rec); err != nil {
		return err
	}
	for j := 0; j < PlayerLimit; j++ {
		v := binary.LittleEndian.Uint16(rec[alm.GroupRelations+2*j:])
		if j == diagonal && v == secondSelfRelation {
			continue
		}
		if v > 2 {
			return fmt.Errorf("mapedit: relation to player %d is %d, outside 0..2", j+1, v)
		}
	}
	return nil
}

// playerWords are a format's owner words, and the step that renumbers what
// the roster itself numbers.
type playerWords struct {
	owners []ownerWord
	number rosterRenumber
}

// rosterRenumber is the parts that keep the roster's own numbers when the
// player at index leaves.
type rosterRenumber func(e *Editor, roster walk, index int) []part

// keepRosterWords renumbers nothing: the roster holds no player number.
func keepRosterWords(*Editor, walk, int) []part { return nil }

// renumberRosterNumbers lowers each player number above the leaving
// player's: the roster's +0x00 is a player number.
func renumberRosterNumbers(e *Editor, roster walk, index int) []part {
	var parts []part
	gone, _ := roster.at(index)
	number := e.u32(gone + alm.GroupColour)
	for i := 0; i < roster.n(); i++ {
		if at, _ := roster.at(i); i != index && e.u32(at+alm.GroupColour) > number {
			parts = append(parts, e.wordPart(at+alm.GroupColour, -1))
		}
	}
	return parts
}

type ownerWord struct {
	kind   Kind
	offset int
	mask   uint32
}

// Structure owners resolve through their low word; first-game actor owners
// keep all bits.
var firstPlayerWords = playerWords{owners: []ownerWord{{KindUnit, alm.UnitOwner, ^uint32(0)}, {KindStructure, alm.ObjectOwner, 0xffff}}, number: keepRosterWords}

// R2-ENGINE-3530.
var secondPlayerWords = playerWords{owners: []ownerWord{{KindUnit, alm.SecondUnitOwner, 0xffff}, {KindStructure, alm.ObjectOwner, 0xffff}}, number: renumberRosterNumbers}

// ownerWordAt is where k's record i names its owner and which bits do.
func (e *Editor) ownerWordAt(k Kind, i int) (at int, mask uint32, ok bool) {
	for _, owner := range e.rowOf(KindPlayer).players.owners {
		if k != owner.kind {
			continue
		}
		w, err := e.walkIndex(k, "identify the owner of", i)
		if err != nil {
			return 0, 0, false
		}
		at, _ := w.at(i)
		return at + owner.offset, owner.mask, true
	}
	return 0, 0, false
}

// OwnerSlot is the player slot k's record i names as its owner; ok is false
// for a kind without one.
func (e *Editor) OwnerSlot(k Kind, i int) (slot uint32, ok bool) {
	at, mask, ok := e.ownerWordAt(k, i)
	if !ok {
		return 0, false
	}
	return e.u32(at) & mask, true
}

// SetOwnerSlot writes slot in the owner bits of k's record i and keeps the
// word's other bits.
func (e *Editor) SetOwnerSlot(k Kind, i int, slot uint32) error {
	at, mask, ok := e.ownerWordAt(k, i)
	if !ok {
		return fmt.Errorf("mapedit: %s %d names no owner", sectionName(k), i)
	}
	e.apply(edit{e.wordPart(at, int(slot)-int(e.u32(at)&mask))})
	return nil
}

// playerNames is the roster's names, slot 1 first. A map without a roster
// section plays with one side, which has no name (ALM-REQ-056).
func (e *Editor) playerNames() []string {
	view, err := e.View()
	if err != nil {
		return nil
	}
	if len(view.Groups) == 0 && !view.Present(alm.TypeGroups) {
		return []string{""}
	}
	names := make([]string, len(view.Groups))
	for i := range names {
		if names[i], err = e.TextFieldValue(KindPlayer, i, "name"); err != nil {
			return nil
		}
	}
	return names
}

// PlayerName is the name of the player at slot, empty when none is there.
func (e *Editor) PlayerName(slot uint32) string {
	if names := e.playerNames(); slot > 0 && uint64(slot) <= uint64(len(names)) {
		return names[slot-1]
	}
	return ""
}

// PlayerFrom is this map's slot for the player at slot of src: the same
// record in a copy of this map, else the player of the same name. Players who
// share a name match in roster order, if both maps have as many of them. A
// slot that names no player on either map stays.
func (e *Editor) PlayerFrom(src *Editor, slot uint32) (uint32, bool) {
	from, to := src.playerNames(), e.playerNames()
	if slot == 0 || uint64(slot) > uint64(len(from)) {
		return slot, slot == 0 || uint64(slot) > uint64(len(to))
	}
	if e.SharesRecordKeys(src) {
		if key := src.playerKey(int(slot) - 1); key != 0 {
			for i := range to {
				if e.playerKey(i) == key {
					return uint32(i + 1), true
				}
			}
			return 0, false
		}
	}
	name := from[slot-1]
	var was, now []uint32
	for i, n := range from {
		if n == name {
			was = append(was, uint32(i+1))
		}
	}
	for i, n := range to {
		if n == name {
			now = append(now, uint32(i+1))
		}
	}
	if len(was) != len(now) {
		return 0, false
	}
	return now[slices.Index(was, slot)], true
}

// playerKey is the session identity the roster row i already has, or zero.
func (e *Editor) playerKey(i int) uint64 {
	w, err := e.walkIndex(KindPlayer, "identify", i)
	if err != nil {
		return 0
	}
	at, _ := w.at(i)
	return e.knownRecordKey(at)
}

func playerDeleteParts(e *Editor, roster walk, index int) ([]part, error) {
	words := roster.sec.players
	if index == 0 {
		return nil, fmt.Errorf("mapedit: cannot delete the first player")
	}
	slot := uint32(index + 1)
	var parts []part
	for _, owner := range words.owners {
		if !roster.frame.carries(sections[owner.kind].typeID) {
			continue
		}
		w, err := e.walkSection(owner.kind, "check player references")
		if err != nil {
			return nil, err
		}
		for i := 0; i < w.n(); i++ {
			at, _ := w.at(i)
			p := at + owner.offset
			value := e.u32(p) & owner.mask
			if value == slot {
				return nil, fmt.Errorf("mapedit: cannot delete player slot %d: %s %d names it as owner", slot, w.sec.name, i)
			}
			if value > slot && uint64(value) <= uint64(roster.n()) {
				parts = append(parts, e.wordPart(p, -1))
			}
		}
	}
	if roster.frame.carries(alm.TypeScript) {
		profile := e.Profile()
		for _, kind := range []Kind{KindAction, KindCondition} {
			w, err := e.walkSection(kind, "check player references")
			if err != nil {
				return nil, err
			}
			for i := 0; i < w.n(); i++ {
				at, _ := w.at(i)
				row, _ := scriptprofile.OpRow(profile.Ops, kind == KindCondition, e.u32(at+alm.ScriptNodeOpcode))
				sig, _ := row.Slots(e.u32(at + alm.ScriptNodeValues))
				for j := 0; j < alm.ScriptParams; j++ {
					p := at + alm.ScriptNodeValues + 4*j
					value := e.u32(p)
					tag := e.u32(at + alm.ScriptNodeTypes + 4*j)
					if tag == paramGroup {
						player, ok := profile.PlayerGroupOf(value)
						if !ok {
							continue
						}
						value = player
					} else if !sig[j].NamesPlayer(tag) {
						continue
					}
					if value == slot {
						return nil, fmt.Errorf("mapedit: cannot delete player slot %d: %s %d parameter %d names it", slot, w.sec.name, i, j)
					}
					if value > slot && uint64(value) <= uint64(roster.n()) {
						parts = append(parts, e.wordPart(p, -1))
					}
				}
			}
		}
	}
	parts = append(parts, words.number(e, roster, index)...)
	if index >= PlayerLimit {
		return parts, nil
	}
	for i := 0; i < roster.n(); i++ {
		if i == index {
			continue
		}
		at, _ := roster.at(i)
		start, end := at+alm.GroupRelations+2*index, at+alm.GroupSize
		next := append(cloneBytes(e.data[start+2:end]), 0, 0)
		parts = append(parts, replace(start, e.data[start:end], next))
	}
	return parts, nil
}

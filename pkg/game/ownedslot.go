package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/formats/sav"
	"againrom/pkg/hostfile"
	"againrom/pkg/savename"
	"againrom/pkg/words"
)

// ownedSlotKind is a family of three owned save slots: a SAV and a sidecar
// naming kind, slot, sequence and SHA-256.
type ownedSlotKind struct {
	word     string    // the kind's name in error texts
	tag      string    // the sidecar's Kind value
	base     string    // the file base; slot n is "<base>-<n+1>"
	ownerExt string    // the sidecar's extension
	label    string    // leads the slot's number in the save's label
	game     base.Game // empty for legacy slots

	exhaustedWord, protectedWord string // the slot pick's refusals
}

var (
	quickSlots = ownedSlotKind{word: "quick", tag: "againrom-quick-sav", base: "quick-save", ownerExt: ".quick-owner", label: "quicksave",
		exhaustedWord: "quick.save_sequence_exhausted", protectedWord: "quick.save_slots_protected"}
	timedSlots = ownedSlotKind{word: "timed", tag: "againrom-timed-sav", base: "timed-autosave", ownerExt: ".timed-owner", label: "timed autosave",
		exhaustedWord: "autosave.timed_sequence_exhausted", protectedWord: "autosave.timed_slots_protected"}
)

type ownedSlot struct {
	free    bool
	blocked bool
	ext     string
	// left: the slot holds a half of a pair, or two files that are no pair.
	left     bool
	sequence uint64
	floor    uint64
	raw      []byte
}

func (k ownedSlotKind) scan(dir string) [3]ownedSlot {
	var slots [3]ownedSlot
	for slot := range slots {
		base := filepath.Join(dir, string(k.slotBase(slot)))
		read := func(ext string) ([]byte, error) {
			info, err := os.Lstat(base + ext)
			if err != nil {
				return nil, err
			}
			if !hostfile.IsFile(info) {
				return nil, fmt.Errorf("invalid slot file %s", base+ext)
			}
			return ReadSaveFile(base + ext)
		}
		owner, err := read(k.ownerExt)
		if err != nil && !os.IsNotExist(err) {
			continue
		}
		value := ownedSlot{free: os.IsNotExist(err), left: err == nil}
		for _, ext := range savename.Extensions() {
			raw, err := read(ext)
			if os.IsNotExist(err) {
				continue
			}
			value.free = false
			if err != nil {
				value.blocked = true
				continue
			}
			if value.sequence != 0 {
				continue
			}
			sequence, pairErr := k.validatePair(slot, raw, owner)
			value.left = pairErr != nil
			if pairErr == nil {
				value.sequence, value.raw, value.ext = sequence, raw, ext
			}
		}
		if value.blocked {
			if record, ok := k.ownerRecord(slot, owner); ok && record.Sequence < math.MaxUint64 {
				value.floor = record.Sequence
			}
		}
		slots[slot] = value
	}
	return slots
}

// before reports whether the next save takes slot s rather than o: a free one,
// then one with a rest of a pair, then the older pair.
func (s ownedSlot) before(o ownedSlot) bool {
	if s.free != o.free {
		return s.free
	}
	if s.left != o.left {
		return s.left
	}
	return s.sequence < o.sequence
}

// position is the slot the next save takes and its sequence.
func (k ownedSlotKind) position(slots [3]ownedSlot) (int, uint64, error) {
	chosen := -1
	var newest uint64
	for slot, value := range slots {
		newest = max(newest, value.sequence, value.floor)
		if !value.blocked && (value.free || value.left || value.sequence != 0) && (chosen < 0 || value.before(slots[chosen])) {
			chosen = slot
		}
	}
	if newest == math.MaxUint64 {
		return 0, 0, words.Refuse(k.exhaustedWord)
	}
	if chosen < 0 {
		return 0, 0, words.Refuse(k.protectedWord)
	}
	return chosen, newest + 1, nil
}

// save exports s through f into the slot the rotation picks.
func (k ownedSlotKind) save(f *FrontEnd, s Snapshot, store SaveStore, fences []string) error {
	slots := k.scan(store.Dir)
	slot, sequence, err := k.position(slots)
	if err != nil {
		return err
	}
	raw, _, err := f.playerMissionSave(s, fmt.Sprintf("%s %d", k.label, slot+1))
	if err != nil {
		return err
	}
	return k.write(store, fences, slot, sequence, raw, nil, slots[slot])
}

// forGame is the kind's slots of game g.
func (k ownedSlotKind) forGame(g base.Game) ownedSlotKind {
	k.base = g.Edition().SlotWord + "-" + k.base
	k.game = g.Normal()
	return k
}

// allOwnedSlotKinds is every kind a save folder may hold.
func allOwnedSlotKinds() []ownedSlotKind {
	out := []ownedSlotKind{timedSlots, quickSlots}
	for _, game := range base.Games() {
		for _, k := range []ownedSlotKind{timedSlots, quickSlots} {
			out = append(out, k.forGame(game))
		}
	}
	return out
}

// ownedSlotRecord's field names and order are the sidecar bytes.
type ownedSlotRecord struct {
	Kind     string
	Slot     int
	Sequence uint64
	SHA256   string
}

func (k ownedSlotKind) slotBase(slot int) validatedSaveName {
	return validatedSaveName(fmt.Sprintf("%s-%d", k.base, slot+1))
}

func (k ownedSlotKind) ownerRecord(slot int, owner []byte) (ownedSlotRecord, bool) {
	var record ownedSlotRecord
	if len(owner) > 1024 || json.Unmarshal(owner, &record) != nil || record.Kind != k.tag || record.Slot != slot ||
		record.Sequence == 0 || len(record.SHA256) != 2*sha256.Size {
		return ownedSlotRecord{}, false
	}
	_, err := hex.DecodeString(record.SHA256)
	return record, err == nil
}

func (k ownedSlotKind) validatePair(slot int, raw, owner []byte) (uint64, error) {
	record, ok := k.ownerRecord(slot, owner)
	if !ok || record.SHA256 != fmt.Sprintf("%x", sha256.Sum256(raw)) {
		return 0, fmt.Errorf("%s slot %d has no matching ownership record", k.word, slot+1)
	}
	if _, err := sav.DecodeDocumentData(raw); err != nil {
		return 0, fmt.Errorf("%s slot %d is corrupt: %w", k.word, slot+1, err)
	}
	return record.Sequence, nil
}

// deleteCompanion is the owning sidecar a delete of path takes with it.
func (k ownedSlotKind) deleteCompanion(path string, raw []byte) (namedSaveTarget, bool) {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for slot := range 3 {
		if !sameSaveName(filepath.Base(base), string(k.slotBase(slot))) {
			continue
		}
		target := namedSaveTarget{path: base + k.ownerExt}
		var err error
		target.before, err = os.Lstat(target.path)
		if err != nil || !hostfile.IsFile(target.before) {
			return namedSaveTarget{}, false
		}
		target.old, err = ReadSaveFile(target.path)
		if err != nil {
			return namedSaveTarget{}, false
		}
		if _, err := k.validatePair(slot, raw, target.old); err != nil {
			return namedSaveTarget{}, false
		}
		target.oldHash = sha256.Sum256(target.old)
		return target, true
	}
	return namedSaveTarget{}, false
}

// write replaces a free slot, this kind's older pair or the rest of a pair. The
// rest is kept first as a copy under a free name (DIV-2173).
func (k ownedSlotKind) write(store SaveStore, fences []string, slot int, sequence uint64, raw []byte, files namedSaveFileOps, picked ownedSlot) error {
	owner, err := json.Marshal(ownedSlotRecord{k.tag, slot, sequence, fmt.Sprintf("%x", sha256.Sum256(raw))})
	if err != nil {
		return err
	}
	ext := saveExtOf(raw)
	base := k.slotBase(slot)
	retire := string(base) + savename.For(ext == savename.Original)
	prepared, err := prepareOwnedNamedSave(store.Dir, base, []namedSavePayload{{ext, raw}, {k.ownerExt, owner}}, retire, fences, files,
		func(targets []namedSaveTarget) ([]namedSavePayload, error) {
			var rest []namedSavePayload
			paired := false
			for i, target := range targets {
				if i == 1 || target.before == nil {
					continue
				}
				if previous, err := k.validatePair(slot, target.old, targets[1].old); err == nil {
					if previous >= sequence {
						return nil, fmt.Errorf("%s slot changed after rotation selection", k.word)
					}
					if previous == picked.sequence && filepath.Ext(target.path) == picked.ext && bytes.Equal(target.old, picked.raw) &&
						listedSave(target.old, k.game) == nil {
						paired = true
						continue
					}
				}
				if len(target.old) != 0 {
					rest = append(rest, namedSavePayload{filepath.Ext(target.path), target.old})
				}
			}
			if !paired && len(targets[1].old) != 0 {
				rest = append(rest, namedSavePayload{k.ownerExt, targets[1].old})
			}
			return rest, nil
		}, store.profile)
	if err != nil {
		return err
	}
	_, err = prepared.Commit(true)
	return err
}

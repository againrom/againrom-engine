package mapedit

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"

	"againrom/pkg/formats/alm"
)

// Editor holds one accepted map; a format without a writer is view-only.
//
// Bytes and their edit log own map state. Session-only record sets follow the
// same history; they are never serialized. The decoded map is read
// on demand and kept only while the bytes stand.
//
// An Editor is a single-goroutine session and is not safe for concurrent use.
type Editor struct {
	format   alm.Format
	data     []byte // the accepted stream
	original []byte
	view     *alm.Map      // what data decodes to; nil: not read since the last splice
	walks    map[Kind]walk // each kind's located section, since the last splice
	located  *frame        // where the records are, since the last splice
	log      []edit        // the accepted mutations, oldest first
	cursor   int           // len(log) with nothing undone; the redo boundary otherwise
	setsAt   []spellSets
	keysAt   []map[int]recordIdentity
	nextKey  *uint64
	noSave   string // why the map is not saved; empty: it is
	// idNext is the second game's next element id, one above the highest id
	// the session has given; an undo or a delete never lowers it.
	idNext uint32
	// text is the byte table of the record text fields; nil: Windows-1251.
	text alm.TextCodec
}

// SetTextCodec sets the byte table the record text fields read and write. The
// table the model already reads keeps its decoded view.
func (e *Editor) SetTextCodec(c alm.TextCodec) {
	if c != e.text {
		e.text, e.view = c, nil
	}
}

// TextField is f in the map's byte table.
func (e *Editor) TextField(f alm.TextField) alm.TextField { return f.In(e.text) }

// New loads an ALM byte stream into a fresh edit model.
//
// Acceptance is alm.OpenDocument's alone and is taken once, here: this package
// adds no validation walk of its own, because two expressions of one accept
// set are two things that can disagree. A rejected stream yields a wrapped
// error and a nil model, never a partial one and never a panic.
//
// A thin roster is therefore loaded, not refused. Only type-0, type-1 and
// type-2 are guaranteed to be in it; a map with no overlay plane and a map with
// no units are ordinary maps here, and it is the setter addressing a record the
// file does not carry that fails, one call at a time.
//
// The buffer the model edits is that document's own write-back — the bytes
// acceptance was taken on. The caller's slice is therefore never the edited
// state, and mutating it afterwards changes nothing here.
func New(data []byte) (*Editor, error) {
	format := alm.FormatOf(data)
	doc, m, err := alm.OpenDocumentMap(data, format)
	if err != nil {
		return nil, fmt.Errorf("mapedit: %w", err)
	}
	// The editor writes cells into the grid records, so it takes only the
	// sizes W and H give (DIV-7184).
	if m.UnevenPlanes {
		return nil, errors.New("mapedit: a tile, height or object record has a size other than the map's cells give")
	}
	if len(m.Units) > 0 {
		if err := checkUnitLayout(m.FormatVersion); err != nil {
			return nil, err
		}
	}
	e := &Editor{format: format, data: doc.Write(), view: m, setsAt: []spellSets{nil}, keysAt: []map[int]recordIdentity{{}}, nextKey: new(uint64)}
	if !bytes.Equal(e.data, data) {
		e.noSave = "the map does not write back as the file it was read from"
	}
	return e, nil
}

// checkUnitLayout refuses a version whose unit records the editor cannot
// read or write.
func checkUnitLayout(version uint32) error {
	if alm.UnitRecordSize(version) != alm.UnitSize {
		return fmt.Errorf("mapedit: a map of version %d holds shorter unit records, which the editor does not edit", version)
	}
	return nil
}

// Format is the map's file format, the key of the format's row.
func (e *Editor) Format() alm.Format { return e.format }

// Document reads physical records as View decoded them.
func (e *Editor) Document() (*alm.Document, error) {
	m, err := e.View()
	if err != nil {
		return nil, err
	}
	return alm.DocumentOf(m, e.data, e.format), nil
}

// Bytes returns the current serialized map in a fresh buffer. Mutating it
// affects neither the model nor any other call's result, and a buffer handed
// out before an edit still holds the bytes as they were when it was taken.
func (e *Editor) Bytes() []byte { return cloneBytes(e.data) }

// SaveBytes preserves an untouched map and type-9-only edits verbatim.
// Other edits use the original editor's save form (DIV-4485).
func (e *Editor) SaveBytes() ([]byte, error) {
	if e.noSave != "" {
		return nil, errors.New(e.noSave)
	}
	if e.onlySpellEdits() {
		return e.Bytes(), nil
	}
	out, err := alm.SaveForm(e.data, e.format)
	if err != nil {
		return nil, err
	}
	// The word counts checks, actions and triggers together (ALM-TRIGMETA-166).
	// The type-0 record leads the file, so its place holds in the saved bytes.
	at := e.locate().required(alm.TypeMeta).abs(alm.MetaWord28)
	nodes := e.Count(KindCondition) + e.Count(KindAction) + e.Count(KindTrigger)
	binary.LittleEndian.PutUint32(out[at:], uint32(nodes))
	return out, nil
}

func (e *Editor) onlySpellEdits() bool {
	if e.original == nil || bytes.Equal(e.original, e.data) {
		return true
	}
	base := Editor{format: e.format, data: e.original, text: e.text}
	a, err := base.walkSection(KindEnchantment, "compare spell edits")
	if err != nil {
		return false
	}
	b, err := e.walkSection(KindEnchantment, "compare spell edits")
	if err != nil {
		return false
	}
	return bytes.Equal(base.data[:a.span.headerOff], e.data[:b.span.headerOff]) &&
		bytes.Equal(base.data[a.span.abs(a.starts[len(a.starts)-1]):], e.data[b.span.abs(b.starts[len(b.starts)-1]):])
}

// Clone preserves the complete undo/redo branch for a transactional edit.
// Parts are immutable after creation; the log slice and current bytes are not.
func (e *Editor) Clone() *Editor {
	keys := slices.Clone(e.keysAt)
	keys[e.cursor] = maps.Clone(keys[e.cursor])
	return &Editor{format: e.format, data: e.Bytes(), original: e.original, view: e.view, log: slices.Clone(e.log), cursor: e.cursor, setsAt: slices.Clone(e.setsAt), keysAt: keys, nextKey: e.nextKey, noSave: e.noSave, idNext: e.idNext, text: e.text}
}

func (e *Editor) MoveNumbers(moves alm.Moves) error {
	if moves.Empty() {
		return nil
	}
	doc, err := e.Document()
	if err != nil {
		return err
	}
	if err := doc.Move(moves); err != nil {
		return err
	}
	out := doc.Write()
	var changes edit
	for i := 0; i < len(out); {
		if out[i] == e.data[i] {
			i++
			continue
		}
		start := i
		for i < len(out) && out[i] != e.data[i] {
			i++
		}
		changes = append(changes, replace(start, e.data[start:i], out[start:i]))
	}
	if len(changes) != 0 {
		e.apply(changes)
	}
	return nil
}

func (e *Editor) ForgetHistory() {
	e.setsAt = []spellSets{e.setsAt[e.cursor]}
	e.keysAt = []map[int]recordIdentity{e.keysAt[e.cursor]}
	e.log, e.cursor = nil, 0
}

// View is the map of the current bytes, decoded once and shared by every
// caller until the bytes change. It is read only: a caller that changes a map
// takes ViewCopy or Map.
func (e *Editor) View() (*alm.Map, error) {
	if e.view == nil {
		m, err := e.Map()
		if err != nil {
			return nil, err
		}
		e.view = m
	}
	return e.view, nil
}

// ViewCopy is View with a unit list of the caller's own, all that a world
// build writes to.
func (e *Editor) ViewCopy() (*alm.Map, error) {
	m, err := e.View()
	if err != nil {
		return nil, err
	}
	own := *m
	own.Units = slices.Clone(m.Units)
	return &own, nil
}

// Map reads a fresh byte copy in the map's format.
func (e *Editor) Map() (*alm.Map, error) {
	m, err := alm.OpenFormat(e.Bytes(), e.format)
	if err != nil {
		return nil, err
	}
	m.SetTextCodec(e.text)
	return m, nil
}

// CanUndo reports whether there is an accepted mutation left to undo.
func (e *Editor) CanUndo() bool { return e.cursor > 0 }

// CanRedo reports whether there is an undone mutation left to re-apply.
func (e *Editor) CanRedo() bool { return e.cursor < len(e.log) }

// Undo reverts the most recent not-yet-undone mutation, restoring the bytes to
// exactly their state before it, and reports whether there was one to revert.
// With nothing to undo it is a no-op that changes nothing and returns false.
func (e *Editor) Undo() bool {
	if !e.CanUndo() {
		return false
	}
	e.cursor--
	e.keysAt[e.cursor] = maps.Clone(e.keysAt[e.cursor])
	e.splice(e.log[e.cursor], revert)
	return true
}

// Redo re-applies the most recently undone mutation byte-identically and
// reports whether there was one to re-apply. With nothing to redo it is a
// no-op that changes nothing and returns false.
func (e *Editor) Redo() bool {
	if !e.CanRedo() {
		return false
	}
	e.splice(e.log[e.cursor], forward)
	e.cursor++
	e.keysAt[e.cursor] = maps.Clone(e.keysAt[e.cursor])
	return true
}

// Rest forgets what is read again on demand: a model kept only for a later
// undo holds its bytes and its history alone.
func (e *Editor) Rest() { e.view, e.walks, e.located = nil, nil, nil }

// Held is about how many bytes a resting model holds that a clone of it, once
// edited, does not share: the stream and the lists of the history.
func (e *Editor) Held() int {
	n := len(e.data) + 24*(len(e.log)+len(e.setsAt)) + 8*len(e.keysAt) + 48*len(e.keysAt[e.cursor])
	for _, set := range e.setsAt[e.cursor] {
		n += 24 + 16*len(set)
	}
	return n
}

// Mark is the history position a later Squash folds back to.
func (e *Editor) Mark() int { return e.cursor }

// Squash folds the edits accepted since mark into one history entry: a single
// part that replaces the bytes as they stood at mark with the current bytes,
// from the first that differs to the last.
// One Undo then reverts all of them and one Redo re-applies them. Zero or one
// edit since mark is left as it is.
func (e *Editor) Squash(mark int) {
	if mark < 0 || mark >= e.cursor-1 {
		return
	}
	before := e.Clone()
	for before.cursor > mark {
		before.Undo()
	}
	was, now := before.data, e.data
	short, head, tail := min(len(was), len(now)), 0, 0
	for head < short && was[head] == now[head] {
		head++
	}
	for tail < short-head && was[len(was)-1-tail] == now[len(now)-1-tail] {
		tail++
	}
	e.log = append(e.log[:mark], edit{replace(head, was[head:len(was)-tail], now[head:len(now)-tail])})
	e.setsAt = append(e.setsAt[:mark+1], e.setsAt[e.cursor])
	e.keysAt = append(e.keysAt[:mark+1], e.keysAt[e.cursor])
	e.cursor = len(e.log)
}

// part is one splice of an edit: a pre-image offset, the bytes it removes
// there and the bytes it inserts in their place. Both are held as copies, so a
// history entry depends neither on the buffer it was read out of nor on a
// slice the caller may still change.
type part struct {
	off       int
	removed   []byte
	inserted  []byte
	relocated map[int]int
}

// edit is one accepted mutation: the parts it writes, applied and reverted as
// a group. It is at once the unit the applier writes and the unit the history
// remembers, which is what makes "every accepted mutation is recorded" a shape
// rather than a discipline.
type edit []part

// replace builds a part: at pre-image offset off, removed gives way to
// inserted.
func replace(off int, removed, inserted []byte) part {
	return part{off: off, removed: cloneBytes(removed), inserted: cloneBytes(inserted)}
}

// apply writes an accepted mutation and records it, with no branch between the
// two: every mutation that reaches the buffer is in the history — including
// one whose new value equals the old, since nothing here inspects the values —
// and there is no path that writes without appending. Appending at the cursor
// drops whatever had been undone, which is the discard-the-redo-history rule
// stated once in the applier rather than in every setter.
//
// A setter has finished rejecting before it calls this; nothing below can
// fail, which is why a rejection can have written and recorded nothing.
func (e *Editor) apply(ed edit) {
	if e.original == nil {
		e.original = e.Bytes()
	}
	sets := e.shiftSpellSets(ed)
	keys := e.shiftRecordKeys(ed)
	e.splice(ed, forward)
	for at, identity := range keys {
		if identity.cell && e.data[at] == 0 {
			delete(keys, at)
		}
	}
	e.log = append(e.log[:e.cursor], ed)
	e.setsAt = append(e.setsAt[:e.cursor+1], sets)
	e.keysAt = append(e.keysAt[:e.cursor+1], keys)
	e.cursor = len(e.log)
}

// direction selects which side of an edit's parts is written.
type direction bool

const (
	forward direction = false // removed -> inserted, as the setter built it
	revert  direction = true  // inserted -> removed, undoing it
)

// splice is the only function in this package that writes to the buffer. Every
// setter reaches it through apply, Undo and Redo call it directly, and nothing
// else assigns to e.data.
//
// Forward, it replaces each part's removed bytes with its inserted bytes in
// descending pre-image offset order: everything below a part has not moved
// yet, so its recorded offset is valid. Revert walks ascending: undoing a part
// cancels its shift, so the next part's offset is valid again. Both hold only
// because the parts of one edit never overlap, which the setters owe it.
func (e *Editor) splice(ed edit, dir direction) {
	e.view, e.walks, e.located = nil, nil, nil
	ordered := slices.Clone(ed)
	slices.SortFunc(ordered, func(a, b part) int { return cmp.Compare(a.off, b.off) })
	if dir == forward {
		slices.Reverse(ordered)
	}
	for _, p := range ordered {
		out, in := p.removed, p.inserted
		if dir == revert {
			out, in = p.inserted, p.removed
		}
		if len(in) == len(out) {
			copy(e.data[p.off:], in)
			continue
		}
		buf := make([]byte, 0, len(e.data)-len(out)+len(in))
		buf = append(buf, e.data[:p.off]...)
		buf = append(buf, in...)
		buf = append(buf, e.data[p.off+len(out):]...)
		e.data = buf
	}
}

// span locates one record in the current buffer: the absolute offsets of its
// 20-byte header and of its payload, and that payload's byte length.
type span struct {
	headerOff   int
	payloadOff  int
	payloadSize int
}

// abs turns a payload-relative offset inside this record into an absolute
// offset in the buffer.
//
// It is a method on a LOCATED record and no longer on the frame, which is the
// shape of the whole absent-section fix: an offset cannot be computed for a
// typeId any more, only for a record the walk actually found and handed over.
func (s span) abs(rel int) int { return s.payloadOff + rel }

// frame is the current buffer's records indexed by typeId, together with the
// flag that says whether the stream really carried each one.
//
// The flag is the revision. alm accepts three records and up with only type-0,
// type-1 and type-2 guaranteed, so an id the file omits has no record to point
// at — and the frame's own zero value would have pointed it at offset 0, the
// FILE HEADER's first byte. Absence is representable here instead, and the two
// accessors below are the only way to read the array: required for the ids
// acceptance guarantees, optional for the ids it does not.
type frame struct {
	record   [alm.TypeIDCount]span
	present  [alm.TypeIDCount]bool
	physical []span
	// extra holds records past alm.TypeIDCount framed for this format.
	past   span
	extra  map[uint32]span
	format alm.Format
}

// at is the record carrying tid and whether the stream carries it.
func (f frame) at(tid uint32) (span, bool) {
	if tid < alm.TypeIDCount {
		return f.record[tid], f.present[tid]
	}
	if sp, ok := f.extra[tid]; ok {
		return sp, true
	}
	return f.past, false
}

// required returns the record carrying typeId tid, for the three ids
// acceptance guarantees: type-0, and the type-1 and type-2 planes the engine's
// world builder dereferences per cell with no null test, which is why alm
// refuses a stream missing either. It cannot fail and does not pretend it can —
// a rejection branch here would be one no accepted input can reach.
func (f frame) required(tid uint32) span { return f.record[tid] }

// optional returns the record carrying typeId tid, or an error naming the
// operation when the accepted stream does not carry it. Every section this
// model addresses beside the three above is reached through here, and the
// error is a rejection like any other: the caller has written and recorded
// nothing.
//
// The span it returns beside the error is the one locate left for an absent
// id — past EOF, not offset zero — so even a caller that dropped the error
// would take a slice subscript out of range rather than edit the file header.
func (f frame) optional(what string, tid uint32) (span, error) {
	sp, ok := f.at(tid)
	if !ok {
		return sp, fmt.Errorf("mapedit: cannot %s: this map carries no type-%d record", what, tid)
	}
	return sp, nil
}

// carries reports whether the accepted stream really held the record with this
// typeId — the same distinction alm.Map.Present draws, read off this model's
// own walk.
func (f frame) carries(tid uint32) bool {
	_, ok := f.at(tid)
	return ok
}

// locate walks the record frame of the current buffer and returns it. It is
// computed per call and never stored — that is what lets a length-changing
// edit be a plain splice with nothing to fix up afterwards.
//
// The loop bound is the FILE HEADER's own record count and not a constant ten.
// A stream alm accepts carries at least three records, may carry more than ten,
// and may end with bytes no record covers; walking a fixed ten would both miss
// a record past the tenth and read a record out of a trailer the count never
// reaches. An id at or above typeIDCount selects no entry, and a repeated id
// overwrites — last-wins, which is what alm's own walk does.
//
// The walk reads no byte it has not bounds-checked, so a frame this package
// somehow broke would yield a short walk rather than a panic.
//
// The frame is kept until the next splice: a map of thousands of objects asks
// for it at every one.
func (e *Editor) locate() frame {
	if e.located != nil {
		return *e.located
	}
	f := frame{format: e.format}
	// An absent record is located ONE BYTE PAST EOF rather than left at the
	// array's zero value. Offset zero is the file header's first byte, and
	// resolving an absent section's payload-relative offsets against it is
	// exactly how this model would corrupt an accepted map silently. From here
	// every derived offset is out of range and the subscript panics instead.
	past := len(e.data) + 1
	for tid := range f.record {
		f.record[tid] = span{headerOff: past, payloadOff: past}
	}
	f.past = span{headerOff: past, payloadOff: past}

	n := e.u32(alm.FileRecordCount)
	cursor := alm.FileHeaderSize
	for i := uint32(0); i < n; i++ {
		if cursor+alm.RecordHeaderSize > len(e.data) {
			break
		}
		start := cursor + alm.RecordHeaderSize
		tid := binary.LittleEndian.Uint32(e.data[cursor+alm.RecordTypeID:])
		size := uint64(alm.PayloadExtent(e.format, tid, binary.LittleEndian.Uint32(e.data[cursor+alm.RecordPayloadSize:])))
		if size > uint64(len(e.data)-start) {
			break
		}
		sp := span{headerOff: cursor, payloadOff: start, payloadSize: int(size)}
		f.physical = append(f.physical, sp)
		if tid < alm.TypeIDCount {
			f.record[tid] = sp
			f.present[tid] = true
		} else if slices.Contains(againromTypes, tid) || slices.Contains(formatRows[e.format].extraTypes, tid) {
			if f.extra == nil {
				f.extra = map[uint32]span{}
			}
			f.extra[tid] = sp
		}
		cursor = start + int(size)
	}
	f.physical = slices.Clip(f.physical)
	e.located = &f
	return f
}

// u32 reads the little-endian word at an absolute offset of the current
// buffer.
//
// It is unchecked, and what makes that sound is where its offsets come from:
// each is either a file-header field of a stream alm accepted, or the abs of a
// record the walk located, inside a payload whose length that same acceptance
// fixed — the type-0 payload, for one, is its constant 632 bytes. A subscript
// outside them would be a broken invariant, not input. The invariant used to be
// "all ten records exist"; it is now "the record was found", and reaching every
// optional section through a lookup that can fail is what re-establishes it.
func (e *Editor) u32(off int) uint32 { return binary.LittleEndian.Uint32(e.data[off:]) }

// cloneBytes returns a fresh copy of b. A nil or empty input yields a non-nil
// zero-length slice, so a part that inserts or removes nothing still holds a
// slice rather than a nil.
func cloneBytes(b []byte) []byte {
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

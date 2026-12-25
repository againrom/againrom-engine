package alm

// The type-7 leaf grammar: the map's own authored mission script.
//
// alm.go decodes the type-7 record as a count word and a raw body and says the
// leaf grammar is undecoded (R-2). It is decoded now, and this file is the whole
// of it — the raw Body stays exactly as it was, so nothing that round-trips a
// map through Write reads a byte of this.
//
// The payload is THREE COUNTED ARRAYS and not one (ALM-TRIG-044): an action
// array, a condition array and a trigger array, each behind its own count word.
// The first count word is the one alm.go already reads as Triggers.EntryCount,
// which is why Script walks Body from its start rather than skipping anything.
//
// Nothing here resolves an identifier and nothing here judges an opcode. A node
// carries the number the map wrote; what that number names, whether it can be
// evaluated, and which node a trigger's slot points at are the binder's
// questions, one tier up.

import (
	"encoding/binary"
	"fmt"

	"againrom/pkg/scriptprofile"
)

// ScriptNode is one 796-byte type-7 node — an action or a condition, which have
// the same record and are told apart only by which array they were read from
// (ALM-TRIG-045).
//
// Label is the map author's own text, decoded through ScriptLabelText from a
// fixed 64-byte buffer whose tail is uninitialised editor memory, so only the
// bytes before the first NUL are read. It names nothing the engine dispatches on: the
// runtime dispatches on Opcode, and a node whose label disagrees with its opcode
// is still built and still measures what its opcode says.
//
// ID is the node's identity within its own array and is what a trigger's slots
// hold — NOT an array index. The two readings differ on the 16 shipped maps
// whose action ids are not dense, and only the id reading resolves all of them.
//
// Value and Type are stored BY PARAMETER SLOT and are not packed: an unused slot
// ahead of a used one is a shape the shipped corpus carries 804 times, so a
// consumer that compacted them would read a node's parameters at the wrong
// subscripts. Type[i] is the parameter's type code and Value[i] its value; what
// each code names is the binder's business (ALM-TRIG-046).
//
// The ten 64-byte parameter NAMES at +0x09c are read by nothing here. They are
// the editor's own labels for the slots and no consumer of this package needs
// them; leaving them out is what keeps a node 92 bytes in memory rather than
// 796.
type ScriptNode struct {
	Label  string
	Opcode uint32
	ID     uint32
	Value  [ScriptParams]uint32
	Type   [ScriptParams]uint32
}

// ScriptTrigger is one 184-byte type-7 trigger record: the thing that binds
// conditions to actions (ALM-TRIG-047).
//
// Left, Right and Cmp are three PAIRS with one comparison code each, not a flat
// list of six ids: over the shipped corpus 1263 of 1263 pairs are both-set or
// both-clear and none is half-empty. A pair whose two ids are zero is unused.
//
// Left[i] and Right[i] hold a condition node's ID and Acts[j] an action node's
// ID, both by identity and not by index.
//
// Cmp[i] is the pair's comparison code. The alphabet the shipped corpus uses is
// 0..5, and one shipped pair carries 0xffffffff — so this field is carried as
// the word the file holds rather than as a validated enum, and what a code out
// of alphabet does is the runtime's answer, not this decoder's.
//
// Once is the +0xb4 word: nonzero means the trigger fires at most once. It is
// 0 on the single trigger of every standalone map and 1 on 387 of the 421
// shipped triggers.
//
// The 64 bytes at +0x40 are read by nothing here: they are never a printable
// string on any of the 421 shipped triggers and carry editor heap addresses.
//
// The slots are slices so one value serves the record read and the record
// written: Script fills ScriptPairs pairs and ScriptActionRefs actions, every
// slot of the record, and a value built to be written may hold fewer, the
// rest of the record's slots being empty.
//
// Group is pair k's group in the Againrom script record, where a trigger
// holds when any group of pairs all hold. It is nil for a type-7 trigger,
// whose pairs are the one group 0.
type ScriptTrigger struct {
	Name  string
	Left  []uint32
	Right []uint32
	Cmp   []uint32
	Acts  []uint32
	Once  uint32
	Group []uint32
}

// GroupOf is pair k's group, 0 past the groups t spells.
func (t ScriptTrigger) GroupOf(k int) uint32 { return slot(t.Group, k) }

// Pairs is how many condition pairs t spells: the longest of Left, Right and
// Cmp.
func (t ScriptTrigger) Pairs() int { return max(len(t.Left), len(t.Right), len(t.Cmp)) }

// Pair is pair k's left and right condition ids and comparison code, zero
// past the slots t spells.
func (t ScriptTrigger) Pair(k int) (left, right, cmp uint32) {
	return slot(t.Left, k), slot(t.Right, k), slot(t.Cmp, k)
}

// Act is action slot k's id, zero past the slots t spells.
func (t ScriptTrigger) Act(k int) uint32 { return slot(t.Acts, k) }

func slot(s []uint32, k int) uint32 {
	if k < 0 || k >= len(s) {
		return 0
	}
	return s[k]
}

// Script is a map's decoded type-7 payload: the two node arrays and the trigger
// array that binds them.
//
// A map carrying no type-7 record decodes to a Script with three empty arrays
// and no error — the absent record is the skipped arm of the loader's own rule
// and not a malformed map.
//
// Extended is set when the triggers come from the Againrom script record:
// they then run on the extended machine, with Variables variables of their
// own.
type Script struct {
	Actions    []ScriptNode
	Conditions []ScriptNode
	Triggers   []ScriptTrigger
	Extended   bool
	Variables  int
}

// Empty reports whether the script holds nothing at all: no action, no condition
// and no trigger. It exists so a consumer can tell "this map authored no script"
// from "this map's script was decoded" without three length tests that could
// come to disagree.
func (s Script) Empty() bool {
	return len(s.Actions) == 0 && len(s.Conditions) == 0 && len(s.Triggers) == 0
}

// Script decodes the type-7 payload into its three arrays.
//
// It is a METHOD ON THE DECODED MAP and not a second entry point, so a caller
// cannot ask for the leaf grammar of bytes this package never accepted as a map.
// It reads Triggers.EntryCount and Triggers.Body, which alm.go preserved raw, and
// it consumes them EXACTLY: a walk that ends anywhere but at the end of the body
// is an error, because the three arrays tile the whole payload on every shipped
// map and a short walk means the model is wrong rather than that the map has a
// tail.
//
// A map with no type-7 record yields an empty Script and no error. That is not
// the same as an error, and Present(7) is what tells a caller which of the two
// it had — exactly as it does for every other absent record.
//
// A map carrying the Againrom script record takes its triggers from it and is
// Extended. Its type-7 record then holds the nodes alone: a type-7 trigger
// beside the record, or a second record, is a *ScriptRecordError.
func (m *Map) Script() (Script, error) {
	var s Script
	label := ScriptLabelText.In(m.text)
	if m.Present(TypeScript) {
		var err error
		if s, err = m.Triggers.Decode(label); err != nil {
			return Script{}, err
		}
	}
	if m.scriptRecords == 0 {
		return s, nil
	}
	if m.scriptRecords > 1 {
		return Script{}, recordRefusal(-1, -1, "records", 1, int64(m.scriptRecords))
	}
	if len(s.Triggers) != 0 {
		return Script{}, recordRefusal(-1, -1, "type-7 trigger count", 0, int64(len(s.Triggers)))
	}
	rec, err := DecodeScriptRecord(m.scriptRecord, label)
	if err != nil {
		return Script{}, err
	}
	s.Triggers, s.Extended, s.Variables = rec.Triggers, true, rec.Variables
	return s, nil
}

// Decode decodes the payload t holds into its three arrays, on Script's
// terms but without asking whether the map carried the record: an absent
// record's zero Triggers does not tile and is an error here.
func (t Triggers) Decode(label TextField) (Script, error) {
	// The first count word is EntryCount, which alm.go read off the payload's
	// own +0x00; Body is everything after it, so a payload offset is a Body
	// offset plus one count word.
	b := t.Body
	f, err := frameScript(t.EntryCount, b)
	if err != nil {
		return Script{}, err
	}
	return Script{
		Actions:    readScriptArray(b, f.Actions, label, readScriptNode),
		Conditions: readScriptArray(b, f.Conditions, label, readScriptNode),
		Triggers:   readScriptArray(b, f.Triggers, label, ScriptTriggerSlots.read),
	}, nil
}

// ScriptArray is where one counted array of the type-7 payload sits. CountAt
// and First are payload offsets, from the payload's first byte (the action
// count word): its count word's and its first record's. N is the record
// count and Size the record size.
type ScriptArray struct {
	CountAt, First, N, Size int
}

// End is the payload offset just past the array's last record.
func (a ScriptArray) End() int { return a.First + a.N*a.Size }

// ScriptFrame is the type-7 payload's three counted arrays, in file order.
type ScriptFrame struct {
	Actions, Conditions, Triggers ScriptArray
}

// Arrays is the frame's arrays in file order: 0 actions, 1 conditions, 2
// triggers.
func (f ScriptFrame) Arrays() [3]ScriptArray {
	return [3]ScriptArray{f.Actions, f.Conditions, f.Triggers}
}

// ScriptFrameError is a type-7 payload the three counted arrays do not tile.
// Array is the array the walk stopped at (0 actions, 1 conditions, 2
// triggers), or -1 when the arrays end before the payload does. Short means
// the payload ends before the array's count word, with Remain bytes left at
// it; otherwise the array declares Count records of Size bytes and Remain
// bytes follow its count word. End and Len are the payload offset the arrays
// end at and the payload's length.
type ScriptFrameError struct {
	Array        int
	Short        bool
	Count        int64
	Size, Remain int
	End, Len     int
}

// Error words the refusal in Body offsets, the bytes after the first count
// word, as Script has always reported it.
func (e *ScriptFrameError) Error() string {
	what := [3]string{"action", "condition", "trigger"}
	switch {
	case e.Array < 0:
		return fmt.Sprintf("alm: type7 walk consumed %d of %d body bytes", e.End-CountWordSize, e.Len-CountWordSize)
	case e.Short:
		return fmt.Sprintf("alm: type7 body has %d byte(s) left at the %s count word, want %d", e.Remain, what[e.Array], CountWordSize)
	case e.Array == 2:
		return fmt.Sprintf("alm: type7 declares %d trigger(s), which are %d byte(s), and %d remain", e.Count, e.Count*int64(e.Size), e.Remain)
	}
	return fmt.Sprintf("alm: type7 declares %d %s node(s), which are %d byte(s), and %d remain",
		e.Count, what[e.Array], e.Count*int64(e.Size), e.Remain)
}

// FrameScript locates the three counted arrays of a whole type-7 payload,
// its first count word included. It is the one walk of the type-7 framing:
// Script decodes through it and the map editor patches records at its
// offsets. A payload the arrays do not tile exactly is a *ScriptFrameError.
func FrameScript(payload []byte) (ScriptFrame, error) {
	if len(payload) < CountWordSize {
		return ScriptFrame{}, &ScriptFrameError{Array: 0, Short: true, Remain: len(payload), Len: len(payload)}
	}
	return frameScript(binary.LittleEndian.Uint32(payload), payload[CountWordSize:])
}

// frameScript is FrameScript over a payload given as its first count word
// and the body after it, the shape Triggers holds.
//
// Each span is multiplied out in int64 before it is compared, so a declared
// count near the top of its width cannot wrap into a small plausible span
// that the buffer then satisfies. The arrays must end exactly at the end of
// the body: they tile the whole payload on every shipped map, and a short
// walk means the model is wrong rather than that the map has a tail.
func frameScript(first uint32, body []byte) (ScriptFrame, error) {
	var f ScriptFrame
	arrays := [3]*ScriptArray{&f.Actions, &f.Conditions, &f.Triggers}
	sizes := [3]int{ScriptNodeSize, ScriptNodeSize, ScriptTriggerSize}
	total := len(body) + CountWordSize
	at := 0
	for k, a := range arrays {
		n := int64(first)
		if k > 0 {
			if total-at < CountWordSize {
				return f, &ScriptFrameError{Array: k, Short: true, Remain: total - at, Len: total}
			}
			n = int64(binary.LittleEndian.Uint32(body[at-CountWordSize:]))
		}
		start := at + CountWordSize
		if n*int64(sizes[k]) > int64(total-start) {
			return f, &ScriptFrameError{Array: k, Count: n, Size: sizes[k], Remain: total - start, Len: total}
		}
		*a = ScriptArray{CountAt: at, First: start, N: int(n), Size: sizes[k]}
		at = a.End()
	}
	if at != total {
		return f, &ScriptFrameError{Array: -1, End: at, Len: total}
	}
	return f, nil
}

// readScriptArray reads the records of a, which frameScript placed inside the
// payload whose bytes after the first count word are body.
func readScriptArray[T any](body []byte, a ScriptArray, label TextField, read func(rec []byte, label TextField) T) []T {
	out := make([]T, a.N)
	for i := range out {
		at := a.First - CountWordSize + i*a.Size
		out[i] = read(body[at:at+a.Size], label)
	}
	return out
}

func readScriptNode(rec []byte, label TextField) ScriptNode {
	node := ScriptNode{
		Label:  label.Decode(rec[:ScriptLabelLen]),
		Opcode: binary.LittleEndian.Uint32(rec[ScriptNodeOpcode:]),
		ID:     binary.LittleEndian.Uint32(rec[ScriptNodeID:]),
	}
	for k := range ScriptParams {
		node.Value[k] = binary.LittleEndian.Uint32(rec[ScriptNodeValues+4*k:])
		node.Type[k] = binary.LittleEndian.Uint32(rec[ScriptNodeTypes+4*k:])
	}
	return node
}

// ScriptSlots is where one kind of word stands in a trigger record: slot k at
// At+Step*k. A zero Step is a kind the record does not hold.
type ScriptSlots struct{ At, Step int }

// Of is slot k's offset.
func (s ScriptSlots) Of(k int) int { return s.At + s.Step*k }

// ScriptTriggerLayout is where a trigger record keeps its Pairs condition
// pairs, its Acts action ids and its fire-once word. The name is the first
// ScriptLabelLen bytes. Every reader, writer and field table of a trigger
// goes through it, whichever record holds the trigger.
type ScriptTriggerLayout struct {
	Pairs, Acts                  int
	Group, Left, Right, Cmp, Act ScriptSlots
	Once                         int
}

// ScriptTriggerSlots is the type-7 trigger record.
var ScriptTriggerSlots = ScriptTriggerLayout{Pairs: ScriptPairs, Acts: ScriptActionRefs,
	Left: ScriptSlots{ScriptTriggerPairs, 8}, Right: ScriptSlots{ScriptTriggerPairs + 4, 8},
	Cmp: ScriptSlots{ScriptTriggerCompare, 4}, Act: ScriptSlots{ScriptTriggerActions, 4}, Once: ScriptTriggerOnce}

type scriptSlotRun struct {
	ScriptSlots
	n     int
	words *[]uint32
}

// runs pairs each kind of slot l holds with t's words of it.
func (l ScriptTriggerLayout) runs(t *ScriptTrigger) []scriptSlotRun {
	out := []scriptSlotRun{{l.Left, l.Pairs, &t.Left}, {l.Right, l.Pairs, &t.Right}, {l.Cmp, l.Pairs, &t.Cmp},
		{l.Act, l.Acts, &t.Acts}, {l.Group, l.Pairs, &t.Group}}
	if l.Group.Step == 0 {
		out = out[:4]
	}
	return out
}

func (l ScriptTriggerLayout) read(rec []byte, label TextField) ScriptTrigger {
	t := ScriptTrigger{Name: label.Decode(rec[:ScriptLabelLen]), Once: binary.LittleEndian.Uint32(rec[l.Once:])}
	words := make([]uint32, 4*l.Pairs+l.Acts)
	for _, run := range l.runs(&t) {
		*run.words, words = words[:run.n:run.n], words[run.n:]
		for k := range run.n {
			(*run.words)[k] = binary.LittleEndian.Uint32(rec[run.Of(k):])
		}
	}
	return t
}

// Write puts t into the zero record rec, its name as the encoded bytes name.
// A slot t does not spell stays zero.
func (l ScriptTriggerLayout) Write(rec, name []byte, t ScriptTrigger) {
	copy(rec[:ScriptLabelLen], name)
	for _, run := range l.runs(&t) {
		for k := range run.n {
			binary.LittleEndian.PutUint32(rec[run.Of(k):], slot(*run.words, k))
		}
	}
	binary.LittleEndian.PutUint32(rec[l.Once:], t.Once)
}

// InteractiveMessage reports an action node that raises a message and asks for
// an interactive dialogue: opcode 2 whose second plain parameter is 1. With
// untypedAsInt set, an unset type slot counts as a plain integer parameter,
// matching the compiler's bound arguments. The node's label names the
// dialogue. Only the Againrom script record honours it.
func (n ScriptNode) InteractiveMessage(untypedAsInt bool) bool {
	plain := 0
	for i, t := range n.Type {
		switch t {
		case 2, 3, 4, 8, 9:
			continue
		case 0:
			if !untypedAsInt {
				continue
			}
		}
		if plain++; plain == 2 {
			return scriptprofile.InteractiveDialogue(n.Opcode, int32(n.Value[i]))
		}
	}
	return false
}

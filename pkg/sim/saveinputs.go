package sim

import (
	"fmt"
	"maps"
)

// SaveInputs are what a SAVE's projection reads of a World and no byte form
// holds, copied so that a later step of the World changes none of it.
type SaveInputs struct{ from *World }

// SaveInputsOf copies the inputs of w as they stand.
func SaveInputsOf(w *World) SaveInputs {
	from := &World{blowMarksRead: maps.Clone(w.blowMarksRead)}
	from.CopyCarriedInputs(w)
	return SaveInputs{from}
}

// Decode is a World of its own with the state of the byte form raw and these
// inputs. A decode drops the blow marks, so they are put on after it.
func (in SaveInputs) Decode(raw []byte) (*World, error) {
	if in.from == nil {
		return nil, fmt.Errorf("sim: no save inputs")
	}
	w := &World{}
	w.CopyCarriedInputs(in.from)
	if err := w.UnmarshalBinary(raw); err != nil {
		return nil, err
	}
	w.blowMarksRead = in.from.blowMarksRead
	return w, nil
}

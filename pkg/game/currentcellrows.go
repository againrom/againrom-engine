package game

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
)

// cellRowForm is the leaf form of a list with at most one row per cell. fields
// names a row's fields in the order of its bytes.
type cellRowForm[R any] struct {
	name   string // names the list in a refusal
	fields func(row *R) (cell *uint16, values []*uint8, anchor []byte)
}

func (f cellRowForm[R]) marshal(rows []R) ([]byte, error) {
	if len(rows) > 65536 {
		return nil, fmt.Errorf("%s exceeds its keyspace", f.name)
	}
	var raw []byte
	if rows != nil {
		raw = []byte{}
	}
	for i := range rows {
		cell, values, anchor := f.fields(&rows[i])
		raw = binary.LittleEndian.AppendUint16(raw, *cell)
		for _, v := range values {
			raw = append(raw, *v)
		}
		raw = append(raw, anchor...)
	}
	return json.Marshal(raw)
}

// unmarshal leaves rows unchanged when it refuses data.
func (f cellRowForm[R]) unmarshal(data []byte, rows *[]R) error {
	var raw []byte
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	_, values, anchor := f.fields(new(R))
	size := 2 + len(values) + len(anchor)
	if len(raw)%size != 0 || len(raw)/size > 65536 {
		return fmt.Errorf("%s has invalid row framing", f.name)
	}
	var next []R
	if raw != nil {
		next = make([]R, len(raw)/size)
	}
	for i := range next {
		cell, values, anchor := f.fields(&next[i])
		*cell = binary.LittleEndian.Uint16(raw[size*i:])
		for j, v := range values {
			*v = raw[size*i+2+j]
		}
		copy(anchor, raw[size*i+2+len(values):])
	}
	*rows = next
	return nil
}

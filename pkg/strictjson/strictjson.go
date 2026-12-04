// Package strictjson decodes one embedded description strictly: an unknown
// field is an error, and the trailing-data rule is the caller's data. It
// holds no game fact and imports only the standard library.
package strictjson

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Trailing names how data after the description is found.
type Trailing int

const (
	// Ignore leaves anything after the description unread.
	Ignore Trailing = iota
	// More finds trailing data with the decoder's own stream test.
	More
	// Rest finds trailing data as any non-space byte after the description.
	Rest
)

// Decode reads one T from data, refusing unknown fields. A failed decode is
// the label and the cause. When the rule finds data after the description the
// decoded value comes back with those bytes (trimmed) in rest, so the caller
// words that refusal with the value's own name; rest is nil otherwise.
func Decode[T any](data []byte, label string, trailing Trailing) (v *T, rest []byte, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	v = new(T)
	if err := dec.Decode(v); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", label, err)
	}
	switch trailing {
	case More:
		if dec.More() {
			rest = bytes.TrimSpace(data[dec.InputOffset():])
		}
	case Rest:
		if r := bytes.TrimSpace(data[dec.InputOffset():]); len(r) > 0 {
			rest = r
		}
	}
	return v, rest, nil
}

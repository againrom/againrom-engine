package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"againrom/pkg/graphcopy"
)

// One load and save path reads a document's current-action supplement many
// times over, and a SAVE changes few members between two reads. The last few
// decoded supplements are kept by their exact bytes: a read decodes only the
// members none of them holds in the same bytes. A kept value never changes,
// each reader receives its own deep copy, and validation against the document
// still runs on every read.
const currentActionDecodeEntries = 4

type currentActionDecoded struct {
	raw   string
	value *currentActionData
	// members is the bytes of each field's value in raw, or nil.
	members []string
}

var currentActionDecodes struct {
	mu      sync.Mutex
	entries []*currentActionDecoded
}

// keepCurrentActions puts e before the other kept supplements.
func keepCurrentActions(e *currentActionDecoded) {
	currentActionDecodes.mu.Lock()
	defer currentActionDecodes.mu.Unlock()
	entries := []*currentActionDecoded{e}
	for _, k := range currentActionDecodes.entries {
		if k != e && len(entries) < currentActionDecodeEntries {
			entries = append(entries, k)
		}
	}
	currentActionDecodes.entries = entries
}

var errInvalidWriterCarriers = errors.New("current actions: invalid WriterCarriers record")

func checkCurrentWriterCarriers(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	start, err := d.Token()
	if err != nil {
		return fmt.Errorf("current actions: %w", err)
	}
	if start != json.Delim('{') {
		return nil
	}
	found := false
	var value json.RawMessage
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return fmt.Errorf("current actions: %w", err)
		}
		if err := d.Decode(&value); err != nil {
			return fmt.Errorf("current actions: %w", err)
		}
		name, _ := key.(string)
		if !strings.EqualFold(name, "WriterCarriers") {
			continue
		}
		if found {
			return fmt.Errorf("%w: duplicate member", errInvalidWriterCarriers)
		}
		found = true
		bits, err := strconv.ParseUint(string(bytes.TrimSpace(value)), 10, 32)
		if err != nil {
			return fmt.Errorf("%w: expected an unsigned integer", errInvalidWriterCarriers)
		}
		if uint32(bits)&^currentCarrierAll != 0 {
			return fmt.Errorf("%w: unknown bits", errInvalidWriterCarriers)
		}
	}
	return nil
}

// decodeCurrentActions decodes b strictly into a fresh value that shares no
// memory with any other caller's value.
func decodeCurrentActions(b []byte) (*currentActionData, error) {
	raw := string(b)
	currentActionDecodes.mu.Lock()
	kept := currentActionDecodes.entries
	currentActionDecodes.mu.Unlock()
	for _, e := range kept {
		if e.raw == raw {
			if out, ok := graphcopy.Clone(e.value); ok {
				keepCurrentActions(e)
				return out, nil
			}
			break
		}
	}
	value, members := mergeCurrentActions(raw, kept)
	if value == nil {
		var err error
		if value, err = decodeCurrentActionsStrict(b); err != nil {
			return nil, err
		}
		members, _ = splitCurrentActions(raw, nil)
	}
	out, ok := graphcopy.Clone(value)
	if !ok {
		return decodeCurrentActionsStrict(b)
	}
	keepCurrentActions(&currentActionDecoded{raw: raw, value: value, members: members})
	return out, nil
}

func decodeCurrentActionsStrict(b []byte) (*currentActionData, error) {
	if err := checkCurrentWriterCarriers(b); err != nil {
		return nil, err
	}
	var a currentActionData
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&a); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			err = newerSave(err)
		}
		return nil, fmt.Errorf("current actions: %w", err)
	}
	var tail any
	if err := d.Decode(&tail); err != io.EOF {
		return nil, fmt.Errorf("current actions contain trailing data")
	}
	return &a, nil
}

var currentActionType = reflect.TypeFor[currentActionData]()

var currentActionFields = func() map[string]int {
	fields := map[string]int{}
	for i := range currentActionType.NumField() {
		if f := currentActionType.Field(i); f.IsExported() {
			fields[f.Name] = i
		}
	}
	return fields
}()

// mergeCurrentActions is the value of raw: strictly decoded where no kept
// supplement holds a member in the same bytes, shared with the kept value
// where one does. It is nil for what it cannot read so and for what the
// decode refuses; the decode of the whole then answers.
func mergeCurrentActions(raw string, kept []*currentActionDecoded) (*currentActionData, []string) {
	members, held := splitCurrentActions(raw, kept)
	if len(held) == 0 {
		return nil, nil
	}
	changed := []byte{'{'}
	for i, member := range members {
		if member == "" || held[i] != nil {
			continue
		}
		if len(changed) > 1 {
			changed = append(changed, ',')
		}
		changed = append(strconv.AppendQuote(changed, currentActionType.Field(i).Name), ':')
		changed = append(changed, member...)
	}
	value, err := decodeCurrentActionsStrict(append(changed, '}'))
	if err != nil {
		return nil, nil
	}
	for i, from := range held {
		reflect.ValueOf(value).Elem().Field(i).Set(reflect.ValueOf(from).Elem().Field(i))
	}
	return value, members
}

// splitCurrentActions gives the bytes of each member of raw by its field, and
// by the same field the kept value that was decoded from the same bytes. Both
// are nil for a form json.Marshal does not write and for a repeated or
// unknown name.
func splitCurrentActions(raw string, kept []*currentActionDecoded) ([]string, map[int]*currentActionData) {
	members, held := make([]string, currentActionType.NumField()), map[int]*currentActionData{}
	rest, more := strings.CutPrefix(raw, "{")
	for more {
		name, value, found := strings.Cut(rest, `":`)
		field, known := currentActionFields[strings.TrimPrefix(name, `"`)]
		if !found || !known || name[0] != '"' || members[field] != "" {
			return nil, nil
		}
		end := 0
		for _, k := range kept {
			if k.members == nil || k.members[field] == "" {
				continue
			}
			if after, same := strings.CutPrefix(value, k.members[field]); same && after != "" && (after[0] == ',' || after[0] == '}') {
				end, held[field] = len(value)-len(after), k.value
				break
			}
		}
		if end == 0 {
			end = currentActionValueEnd(value)
		}
		if end == 0 {
			return nil, nil
		}
		members[field] = value[:end]
		rest, more = strings.CutPrefix(value[end:], ",")
	}
	if rest != "}" {
		return nil, nil
	}
	return members, held
}

// currentActionValueEnd is where the JSON value s begins with ends, or 0. It
// checks no more of the value; the decoder does.
func currentActionValueEnd(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' {
					i++
				}
			}
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return i
			}
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}
	return 0
}

package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const deadBodyFormVersion byte = 165

const (
	deadBodiesHead = `{"Bodies":[`
	deadBodiesTail = `]}`
)

// appendDeadBodies writes the kept bodies; a World with none writes no form.
// Hash digests it like every other section, because a later SAVE writes it.
// Each row's bytes were made when it was stored.
func (w *World) appendDeadBodies(b []byte) []byte {
	if len(w.deadBodies) == 0 {
		return b
	}
	ws := beginWrapper(b)
	b = append(b, deadBodiesHead...)
	for i, body := range w.deadBodies {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, body.form...)
	}
	return endWrapper(append(b, deadBodiesTail...), ws, deadBodyFormVersion)
}

func (w *World) unmarshalDeadBodies(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed dead body section") }
	env, ok := readWrapper(data, deadBodyFormVersion)
	size := uint64(len(env.section()))
	if !ok || size == 0 || size > maxCarriedResumeBytes {
		return fail()
	}
	var continuation struct{ Bodies []DeadBody }
	d := json.NewDecoder(bytes.NewReader(env.section()))
	d.DisallowUnknownFields()
	if d.Decode(&continuation) != nil || d.Decode(new(any)) != io.EOF || len(continuation.Bodies) == 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	next.deadBodies = continuation.Bodies
	for i, body := range next.deadBodies {
		body.markInnItems()
		next.deadBodies[i] = formedBody(body)
	}
	if err := next.deadBodiesFault(); err != nil {
		return err
	}
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}

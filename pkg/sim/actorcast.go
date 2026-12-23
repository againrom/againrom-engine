package sim

import (
	"encoding/binary"
	"fmt"
)

// ActorCast is the cast in flight as the actor holds it (AI-1093): the
// target actor +0x5c, or the cell bytes +0x60/+0x61 of a cast at a cell
// (action word 0xe, 0xd at a unit), and the Spell +0x64. The install copies
// them from the order; the release reads only them; a draw during the cast
// writes the order alone (AI-376, AI-762).
type ActorCast struct {
	Target EntityID
	X, Y   int32
	Spell  uint16
	AtCell bool
}

// OrderCast is how an order's operands become the actor's cast: the one
// conversion every site uses. A cast at a cell holds no target actor, and the
// cell keeps the order's own width; a record that stores the cell in a byte
// narrows it at its own wire.
func OrderCast(target EntityID, x, y int32, spell uint16, atCell bool) ActorCast {
	if atCell {
		target = 0
	}
	return ActorCast{Target: target, X: x, Y: y, Spell: spell, AtCell: atCell}
}

// order is the cast the order of record c asks for.
func (c bookCast) order() ActorCast {
	return OrderCast(c.Target, c.X, c.Y, c.Spell, c.AtCell)
}

// flight is the cast in flight of record c: the operands the actor holds
// since a draw rewrote the order, or the order's own operands when none did.
func (c bookCast) flight() ActorCast {
	if c.HoldsFlight {
		return c.Flight
	}
	return c.order()
}

// holdFlight keeps the actor's operands apart before a write to the order.
// An approach has installed nothing, so it holds none.
func (c *bookCast) holdFlight() {
	if c.Phase != bookApproach && c.Phase != bookRefused && !c.HoldsFlight {
		c.Flight, c.HoldsFlight = c.flight(), true
	}
}

// settleFlight lets a held cast in flight that names the order's operands
// follow the order again, so the actor fields alone restore it.
func (c *bookCast) settleFlight() {
	if c.HoldsFlight && c.Flight == c.order() {
		c.installFlight()
	}
}

// installFlight is an install: the actor takes the order's operands again.
func (c *bookCast) installFlight() { c.Flight, c.HoldsFlight = ActorCast{}, false }

// flightRequest is the cast in flight asked again at its release.
func (c bookCast) flightRequest(ci int) castRequest {
	f := c.flight()
	c.Target, c.X, c.Y, c.Spell, c.AtCell = f.Target, f.X, f.Y, f.Spell, f.AtCell
	return retainedRequest(ci, c)
}

// actorCastFormVersion carries the casts in flight whose operands differ
// from their order's. A World where no draw rewrote an order under a cast
// writes no form, so every earlier World keeps its bytes.
const actorCastFormVersion byte = 150

// actorCastRecordLen is one record: the book record's index, the target,
// the spell, the cell and the cell flag.
const actorCastRecordLen = 4 + 4 + 2 + 4 + 4 + 1

func (w *World) appendActorCasts(b []byte) []byte {
	ws := beginWrapper(b)
	le := binary.LittleEndian
	for i, c := range w.bookCasts {
		if !c.HoldsFlight {
			continue
		}
		f := c.Flight
		b = le.AppendUint32(b, uint32(i))
		b = le.AppendUint32(b, uint32(f.Target))
		b = le.AppendUint16(b, f.Spell)
		b = le.AppendUint32(b, uint32(f.X))
		b = le.AppendUint32(b, uint32(f.Y))
		cell := byte(0)
		if f.AtCell {
			cell = 1
		}
		b = append(b, cell)
	}
	if len(b) == ws.at {
		return b
	}
	return endWrapper(b, ws, actorCastFormVersion)
}

func (w *World) unmarshalActorCasts(data []byte, proof formProof) error {
	fail := func() error { return fmt.Errorf("malformed cast-in-flight section") }
	env, ok := readWrapper(data, actorCastFormVersion)
	if !ok {
		return fail()
	}
	s := env.section()
	if len(s) == 0 || len(s)%actorCastRecordLen != 0 {
		return fail()
	}
	next := *w
	if err := next.unmarshalForm(env.base(), proof); err != nil {
		return err
	}
	casts := append([]bookCast(nil), next.bookCasts...)
	le := binary.LittleEndian
	prior := int64(-1)
	for at := 0; at < len(s); at += actorCastRecordLen {
		index := le.Uint32(s[at:])
		if int64(index) <= prior || uint64(index) >= uint64(len(casts)) || s[at+18] > 1 {
			return fail()
		}
		prior = int64(index)
		c := &casts[index]
		c.Flight = ActorCast{Target: EntityID(le.Uint32(s[at+4:])), Spell: le.Uint16(s[at+8:]),
			X: int32(le.Uint32(s[at+10:])), Y: int32(le.Uint32(s[at+14:])), AtCell: s[at+18] == 1}
		c.HoldsFlight = true
		if bookCastFault(*c) != "" {
			return fail()
		}
	}
	next.bookCasts = casts
	if !next.marshalsTo(data, proof) {
		return fail()
	}
	*w = next
	return nil
}

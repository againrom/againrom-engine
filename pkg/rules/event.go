package rules

type EventKind uint8

const (
	Training EventKind = iota
	eventCount
)

type Unit struct {
	ID              uint32
	HP, MaxHP, Mana int32
}

type Event struct {
	Tick        uint64
	Hero, Enemy Unit
	Miss        bool
	Amount      int64
}

type Decision struct {
	Digest string
	Calls  uint8
	Decide func(event Event, overLimit bool) int64
	Trace  func(event Event, answer int64, gain int32)
}

func (r Rules) WithDecision(kind EventKind, d Decision) Rules {
	r.events[kind] = d
	return r
}

func (r Rules) Decision(kind EventKind) Decision { return r.events[kind] }

type Calls [eventCount]uint8

func (c *Calls) Ask(kind EventKind, d Decision, event Event) int64 {
	if d.Decide == nil {
		return 0
	}
	if c[kind] >= d.Calls {
		d.Decide(event, true)
		return 0
	}
	c[kind]++
	return d.Decide(event, false)
}

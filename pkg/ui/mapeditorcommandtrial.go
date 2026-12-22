package ui

import (
	"encoding/json"
	"strconv"

	"againrom/pkg/words"
)

// MaxTrialTicks is the most game ticks one try of a trigger runs.
const MaxTrialTicks = 320

// InspectionTriggerTrial is implemented by edits whose host starts the open
// map as test play starts it, in memory, and runs trigger index there: ticks
// game ticks from the first script pass on, with hold as if every condition
// held. It writes nothing.
type InspectionTriggerTrial interface {
	TryTrigger(index, ticks int, hold bool) (*TriggerTrial, error)
}

// TriggerTrial is what one try of a trigger showed. Tick is the game tick of
// the script pass that Conditions and Actions were read on.
type TriggerTrial struct {
	Tick       uint64        `json:"tick"`
	Ticks      int           `json:"ticks"`
	Held       bool          `json:"held"`
	Fires      bool          `json:"fires"`
	Why        string        `json:"why,omitempty"`
	Conditions []TrialPair   `json:"conditions"`
	Actions    []TrialAction `json:"actions"`
	After      TrialChanges  `json:"after"`
	Outcome    string        `json:"outcome"`
}

// TrialPair is one condition pair: the two values, their comparison and
// whether it holds. Group is its OR group.
type TrialPair struct {
	Group   uint32    `json:"group"`
	Left    TrialSide `json:"left"`
	Compare string    `json:"compare"`
	Right   TrialSide `json:"right"`
	Holds   bool      `json:"holds"`
}

// TrialSide is one condition of a pair. Why says why the game measured
// nothing and left the value as it was.
type TrialSide struct {
	Condition uint32 `json:"condition"`
	Text      string `json:"text"`
	Value     int32  `json:"value"`
	Why       string `json:"why,omitempty"`
}

// TrialAction is one action that ran. Nothing is set when it changed nothing
// and showed nothing; Why is the reason.
type TrialAction struct {
	Action  uint32        `json:"action"`
	Text    string        `json:"text"`
	Did     TrialChanges  `json:"did"`
	Message *TrialMessage `json:"message,omitempty"`
	Nothing bool          `json:"nothing"`
	Why     string        `json:"why,omitempty"`
}

// TrialMessage is a message page or a dialogue the player is shown.
type TrialMessage struct {
	Page     int32  `json:"page,omitempty"`
	Text     string `json:"text,omitempty"`
	Dialogue string `json:"dialogue,omitempty"`
}

// TrialChanges lists changes of the world, and how many there are in all.
type TrialChanges struct {
	Total int           `json:"total"`
	List  []TrialChange `json:"list"`
}

// TrialChange is one value of the world that changed: What names it, Unit,
// ID and Cell say whose it is. A missing From is a thing that appeared, a
// missing To one that went.
type TrialChange struct {
	What string     `json:"what"`
	Unit *TrialUnit `json:"unit,omitempty"`
	ID   *int64     `json:"id,omitempty"`
	Name string     `json:"name,omitempty"`
	Cell []int32    `json:"cell,omitempty"`
	From any        `json:"from,omitempty"`
	To   any        `json:"to,omitempty"`
}

// TrialUnit is a unit of the started map: the record that placed it, or -1
// for a member of the party or a unit no record placed.
type TrialUnit struct {
	Index int    `json:"index"`
	Label string `json:"label"`
}

// TrialOrder is a unit's order: stand, move to a cell, attack or follow a
// unit at Range cells, and the game's own state number.
type TrialOrder struct {
	Do    string     `json:"do"`
	State uint8      `json:"state"`
	Range uint8      `json:"range,omitempty"`
	To    []int32    `json:"to,omitempty"`
	Unit  *TrialUnit `json:"unit,omitempty"`
}

// TrialGroupOrder is a group's command as the script gives it, and its cell.
type TrialGroupOrder struct {
	Side    uint32  `json:"side"`
	Command uint8   `json:"command"`
	Name    string  `json:"name"`
	Cell    []int32 `json:"cell"`
}

// TrialCast is a spell the script cast that has not landed yet.
type TrialCast struct {
	Spell uint16     `json:"spell"`
	Power uint16     `json:"power"`
	From  []int32    `json:"from"`
	To    []int32    `json:"to,omitempty"`
	Unit  *TrialUnit `json:"unit,omitempty"`
}

func (e *MapEditor) readTryTrigger(raw json.RawMessage) (any, error) {
	a, err := decodeArgs[struct {
		Index int
		Ticks *int
		Hold  bool
	}](raw, editorCommandArgs("try_trigger"))
	if err != nil {
		return nil, err
	}
	if e.doc == nil {
		return nil, words.Refuse("editor.refusal.no_map_open")
	}
	if e.doc.Script == nil || a.Index < 0 || a.Index >= len(e.doc.Script.Triggers) {
		return nil, words.Refuse("editor.refusal.map_has_no_trigger", a.Index)
	}
	ticks := 1
	if a.Ticks != nil {
		ticks = *a.Ticks
	}
	if ticks < 1 || ticks > MaxTrialTicks {
		return nil, words.Refuse("editor.refusal.trial_ticks", ticks, MaxTrialTicks)
	}
	host, ok := Seam[InspectionTriggerTrial](e.doc.Edits)
	if !ok {
		return nil, words.Refuse("editor.refusal.trial_no_game")
	}
	t, err := host.TryTrigger(a.Index, ticks, a.Hold)
	if err != nil {
		return nil, err
	}
	for i := range t.Conditions {
		for _, side := range []*TrialSide{&t.Conditions[i].Left, &t.Conditions[i].Right} {
			side.Text = e.trialNodeText(true, side.Condition)
		}
	}
	e.trialLabels(t.After)
	for i := range t.Actions {
		t.Actions[i].Text = e.trialNodeText(false, t.Actions[i].Action)
		e.trialLabels(t.Actions[i].Did)
	}
	return t, nil
}

// trialNodeText is a condition or an action as the trigger window names it.
func (e *MapEditor) trialNodeText(condition bool, id uint32) string {
	title, params := e.slotText(condition, strconv.FormatUint(uint64(id), 10))
	if params != "" {
		title += ": " + params
	}
	return e.mcpDisplay(title)
}

// trialLabels gives each unit a record placed the record's label, and each
// group command its name.
func (e *MapEditor) trialLabels(c TrialChanges) {
	label := func(u *TrialUnit) {
		if u == nil || u.Index < 0 {
			return
		}
		for _, r := range e.doc.Records {
			if r.Kind == KindUnit && r.Index == u.Index {
				u.Label = e.mcpDisplay(r.Label)
				return
			}
		}
	}
	for _, change := range c.List {
		label(change.Unit)
		for _, v := range []any{change.From, change.To} {
			switch v := v.(type) {
			case *TrialOrder:
				label(v.Unit)
			case *TrialCast:
				label(v.Unit)
			case *TrialGroupOrder:
				v.Name = e.mcpDisplay(e.commandName(uint32(v.Command)))
			}
		}
	}
}

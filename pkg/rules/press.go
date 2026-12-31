package rules

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// PressTextLimit bounds the text of one press in a turn and in a save.
const PressTextLimit = 4 << 10

// PressOrder is a button of a mod's page pressed in a running mission: the
// function every machine runs at one step, and what the player chose on the
// page. Its hero and its player stand beside it.
type PressOrder struct {
	Mod   string            `json:"mod"`
	Page  string            `json:"page"`
	File  string            `json:"file"`
	Func  string            `json:"func"`
	ID    string            `json:"id"`
	Index int               `json:"index"`
	Local map[string]int    `json:"local,omitempty"`
	Texts map[string]string `json:"texts,omitempty"`
}

// Text is the one form of o, false for one that cannot travel.
func (o PressOrder) Text() (string, bool) {
	fits := func(n int) bool { return n >= math.MinInt32 && n <= math.MaxInt32 }
	ok := fits(o.Index)
	for _, s := range []string{o.Mod, o.Page, o.File, o.Func, o.ID} {
		ok = ok && utf8.ValidString(s)
	}
	for key, n := range o.Local {
		ok = ok && utf8.ValidString(key) && fits(n)
	}
	for key, s := range o.Texts {
		ok = ok && utf8.ValidString(key) && utf8.ValidString(s)
	}
	if !ok {
		return "", false
	}
	raw, err := json.Marshal(o)
	return string(raw), err == nil && len(raw) <= PressTextLimit
}

// ReadPress reads the form Text writes and nothing else, so that a text is
// taken or refused alike on every machine.
func ReadPress(text string) (PressOrder, bool) {
	if len(text) > PressTextLimit {
		return PressOrder{}, false
	}
	var o PressOrder
	d := json.NewDecoder(strings.NewReader(text))
	d.DisallowUnknownFields()
	if d.Decode(&o) != nil {
		return PressOrder{}, false
	}
	same, ok := o.Text()
	if !ok || same != text {
		return PressOrder{}, false
	}
	return o, true
}

// Press is an order as the step that runs it has it.
type Press struct {
	PressOrder
	Player uint32
	// Mage is the class of the hero the page stands for.
	Mage  bool
	Gold  int64
	Kills uint32
	// Purse: the page of this hero shows the gold in his pack.
	Purse bool
	// Live is by field index of the rules.
	Live   []int32
	Answer *PressAnswer
}

// PressCell is a thing of a hero: a worn place, or a cell of his pack from 1.
type PressCell struct {
	Slot, Pack int
	Count      uint32
}

// PressCall is one call of the page itself: open, close, set, reset, swap or
// take.
type PressCall struct {
	Kind, ID string
	Value    int
}

// PressAnswer is what a press said. It leaves the step in its Report and only
// the player who pressed sees it; no World holds it.
type PressAnswer struct {
	Player, Hero uint32
	// HasHero: the page stands for Hero.
	HasHero   bool
	Mod, Page string
	Calls     []PressCall
	Messages  []string
	Refused   Refusal
	Fault     string
}

// Refusal is a refused call: a word of the engine with the sum or with the
// word it is about. The machine that shows it makes the sentence.
type Refusal struct {
	Word, About string
	Sum         int
	Priced      bool
}

func (r Refusal) Text(word func(string) string) string {
	text := word(r.Word)
	switch {
	case r.Priced:
		return fmt.Sprintf(text, r.Sum)
	case r.About != "":
		return fmt.Sprintf(text, word(r.About))
	}
	return text
}

package town

import "strconv"

// HireForm is how a mod states one value of a hire.
type HireForm uint8

const (
	// HireUnstated leaves the game's value.
	HireUnstated HireForm = iota
	// HireIs is the value itself.
	HireIs
	// HireStep is a step up or down from the game's value.
	HireStep
	// HirePercent is a part of the game's value in hundredths.
	HirePercent
	// HireFlag is true at 1 and false at 0.
	HireFlag
)

// HireValue is one value of a hire's row.
type HireValue struct {
	Form HireForm `json:"form,omitempty"`
	N    int      `json:"n,omitempty"`
}

// Text is the value as the towns file writes it.
func (v HireValue) Text() string {
	switch v.Form {
	case HireStep:
		if v.N > 0 {
			return `"+` + strconv.Itoa(v.N) + `"`
		}
		return `"` + strconv.Itoa(v.N) + `"`
	case HirePercent:
		return `"` + strconv.Itoa(v.N) + `%"`
	case HireFlag:
		return strconv.FormatBool(v.N != 0)
	}
	return strconv.Itoa(v.N)
}

// HireTerms are the values a [[hire]] row states: the gold of one man, the
// level, the men of the full squad, the town that offers him and whether he is
// offered at all. The zero value states none.
type HireTerms struct {
	Price HireValue `json:"price,omitzero"`
	Level HireValue `json:"level,omitzero"`
	Full  HireValue `json:"full,omitzero"`
	Town  HireValue `json:"town,omitzero"`
	Open  HireValue `json:"open,omitzero"`
}

func (t *HireTerms) values() []*HireValue {
	return []*HireValue{&t.Price, &t.Level, &t.Full, &t.Town, &t.Open}
}

// Or is t with the values it leaves unstated taken from o.
func (t HireTerms) Or(o HireTerms) HireTerms {
	from := o.values()
	for i, v := range t.values() {
		if v.Form == HireUnstated {
			*v = *from[i]
		}
	}
	return t
}

// CoveredBy reports that o states every value t states.
func (t HireTerms) CoveredBy(o HireTerms) bool {
	over := o.values()
	for i, v := range t.values() {
		if v.Form != HireUnstated && over[i].Form == HireUnstated {
			return false
		}
	}
	return true
}

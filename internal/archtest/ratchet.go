package archtest

import "fmt"

// Ratchet is one committed record of counts by name that may only fall.
type Ratchet struct {
	// What names the thing counted, Record the committed variable, and Instead
	// what a change does in place of raising a count.
	What, Record, Instead string
	Committed             map[string]int
}

// Check reports each count of got above or below its committed one. A name
// missing on one side counts zero there; a fall rewrites its row in the same
// commit, and a count of zero drops the row.
func (r Ratchet) Check(got map[string]int) []string {
	names := make(map[string]bool)
	for name := range got {
		names[name] = true
	}
	for name := range r.Committed {
		names[name] = true
	}
	var out []string
	for _, name := range sortedNames(names) {
		switch n, want := got[name], r.Committed[name]; {
		case n > want:
			out = append(out, fmt.Sprintf("%s: %s rose from %d to %d; %s", name, r.What, want, n, r.Instead))
		case n < want:
			out = append(out, fmt.Sprintf("%s: %s fell from %d to %d; write it into %s in this commit", name, r.What, want, n, r.Record))
		}
	}
	return out
}

package archtest

import (
	"fmt"
	"maps"
)

// ratchetCounts is the one comparison of per-file counts with a committed
// record that may only fall. It reports each file above its count, with what
// rise asks of the change, and each file below it, whose record lowers.
func ratchetCounts(got, committed map[string]int, noun, record string, rise func(name string) string) []Violation {
	names := maps.Clone(got)
	if names == nil {
		names = map[string]int{}
	}
	maps.Copy(names, committed)
	var vs []Violation
	for _, name := range sortedNames(names) {
		n, want := got[name], committed[name]
		switch {
		case n > want:
			vs = append(vs, Violation{From: name, Reason: fmt.Sprintf("holds %d %s, above its count of %d; %s", n, noun, want, rise(name))})
		case n < want:
			vs = append(vs, Violation{From: name, Reason: fmt.Sprintf("holds %d %s, below its count of %d; lower %s in this commit", n, noun, want, record)})
		}
	}
	return vs
}

// appendRatchet adds the count differences to a check that reports lines.
func appendRatchet(out []string, vs []Violation) []string {
	for _, v := range vs {
		out = append(out, v.From+" "+v.Reason)
	}
	return out
}

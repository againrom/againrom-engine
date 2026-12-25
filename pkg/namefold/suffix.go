package namefold

import (
	"iter"
	"strconv"
)

// Suffix tries the stem first unless Numbered is set. Zero limits are open.
type Suffix struct {
	Join, End            string
	First, Last          int
	MaxBytes             int
	Numbered, Cumulative bool
}

func (s Suffix) Names(stem string) iter.Seq[string] {
	return func(yield func(string) bool) {
		if !s.Numbered && !yield(stem) {
			return
		}
		for n := s.First; s.Last == 0 || n <= s.Last; n++ {
			base, tail := stem, s.Join+strconv.Itoa(n)+s.End
			if s.MaxBytes > 0 && len(base)+len(tail) > s.MaxBytes {
				if len(tail) > s.MaxBytes {
					return
				}
				base = base[:s.MaxBytes-len(tail)]
			}
			candidate := base + tail
			if !yield(candidate) {
				return
			}
			if s.Cumulative {
				stem = candidate
			}
		}
	}
}

func (s Suffix) Free(stem string, taken func(string) bool) string {
	for name := range s.Names(stem) {
		if !taken(name) {
			return name
		}
	}
	return ""
}

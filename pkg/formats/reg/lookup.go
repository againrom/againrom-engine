package reg

import (
	"math"
	"strconv"

	"againrom/pkg/namefold"
)

// Two-level typed accessors over a parsed Reg: a section, then a key inside
// it. Neither level goes deeper than that — the full tree stays exported
// (Reg.Root) for anything that needs to walk further.
//
// Names match under the archive fold: A-Z folds with a-z and every other byte
// compares as itself.

// Child returns n's first child, in node-table order, whose Name matches name,
// or nil if none does or n is nil. The format permits duplicate sibling names
// and assigns no meaning to one, so "first in table order" is the rule two runs
// agree on.
func (n *Node) Child(name string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if namefold.ArchiveEqual(c.Name, name) {
			return c
		}
	}
	return nil
}

// Section returns the top-level directory named name, or nil: a name that
// resolves to a value node misses.
func (r *Reg) Section(name string) *Node {
	if r == nil {
		return nil
	}
	if sec := r.Root.Child(name); sec != nil && sec.Dir {
		return sec
	}
	return nil
}

// lookup resolves section by Section and then key by Child. It reports
// (nil, false) — never a panic — for a missing section, a section name that
// resolves to a value node rather than a directory, or a missing key. It does not check the
// resulting node's type: that is each accessor's own job, since a directory
// used as a value miss the same way a type mismatch does.
func (r *Reg) lookup(section, key string) (*Node, bool) {
	k := r.Section(section).Child(key)
	if k == nil {
		return nil, false
	}
	return k, true
}

// GetString reads text or the first string of a list. A number gives its
// low 32 bits as a signed decimal (REG-108, REG-109, R2-ASSET-555).
// A missing key or section, a directory and other value types all report
// false. An empty string list yields empty text.
func (r *Reg) GetString(section, key string) (string, bool) {
	n, ok := r.lookup(section, key)
	switch {
	case !ok || n.Dir:
		return "", false
	case n.Type == TypeInt:
		return strconv.Itoa(int(n.Int)), true
	case n.Type == TypeFloat:
		return strconv.Itoa(int(int32(math.Float64bits(n.Float)))), true
	case n.Type == TypeStringArray:
		if len(n.Strs) == 0 {
			return "", true
		}
		return n.Strs[0], true
	}
	return n.Str, n.Type == TypeString
}

// GetInt looks up an int32 value at ("section", "key"), with the same misses
// as GetString.
func (r *Reg) GetInt(section, key string) (int32, bool) {
	n, ok := r.lookup(section, key)
	if !ok || n.Dir || n.Type != TypeInt {
		return 0, false
	}
	return n.Int, true
}

// GetFloat looks up a float64 value at ("section", "key"), with the same
// misses as GetString.
func (r *Reg) GetFloat(section, key string) (float64, bool) {
	n, ok := r.lookup(section, key)
	if !ok || n.Dir || n.Type != TypeFloat {
		return 0, false
	}
	return n.Float, true
}

// IntList is the value as an int32 list: an array's elements, or the one
// element a scalar int gives, which is its low byte. It is false for every
// other node. An array's slice is the node's own.
func (n *Node) IntList() ([]int32, bool) {
	switch {
	case n == nil || n.Dir:
		return nil, false
	case n.Type == TypeInt:
		return []int32{int32(byte(n.Int))}, true
	case n.Type == TypeIntArray:
		return n.Ints, true
	}
	return nil, false
}

// GetIntArray returns a fresh copy of the elements of IntList. The
// four-byte getter also accepts a stored string shorter than two bytes as an
// empty list (REG-106). The byte and word getters reject that type.
// A missing section, missing key, directory, or unsupported type
// returns nil and false.
func (r *Reg) GetIntArray(section, key string) ([]int32, bool) {
	n, ok := r.lookup(section, key)
	if !ok {
		return nil, false
	}
	if !n.Dir && n.Type == TypeString && n.rawSz < 2 && len(n.Str) < 2 {
		return []int32{}, true
	}
	ints, ok := n.IntList()
	if !ok {
		return nil, false
	}
	out := make([]int32, len(ints))
	copy(out, ints)
	return out, true
}

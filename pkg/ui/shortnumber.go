package ui

import (
	"regexp"
	"strconv"

	"againrom/pkg/render/text"
)

var longNumber = regexp.MustCompile(`\d{5,}`)

// shortNumbers is s with every number of five digits or more written by its
// leading digits and a unit: 759.6M for 759612345 (DIV-7021). The rest is cut
// off, never rounded up.
func shortNumbers(s string) string {
	return longNumber.ReplaceAllStringFunc(s, func(digits string) string {
		n, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			return digits
		}
		unit, name := int64(1000), "K"
		for _, next := range [...]string{"M", "B", "T"} {
			if n < unit*1000 {
				break
			}
			unit, name = unit*1000, next
		}
		whole := strconv.FormatInt(n/unit, 10)
		if tenth := n % unit * 10 / unit; tenth != 0 {
			whole += "." + strconv.FormatInt(tenth, 10)
		}
		return whole + name
	})
}

// panelFitNumbers is value beside label, its numbers shortened only where the
// full ones do not fit avail.
func panelFitNumbers(f *text.Font, gap int, label, value string, avail int) string {
	valueX, _ := panelCellMetrics(f, gap, label, value)
	if w, _ := f.Measure(value); value == "" || valueX+w <= avail {
		return value
	}
	return shortNumbers(value)
}

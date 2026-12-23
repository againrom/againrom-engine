package mod

import (
	"fmt"
	"strconv"
	"strings"
)

// bodyActionValue is an action as the file writes it: ticks is one count when
// every frame holds the same, else one count per frame.
func bodyActionValue(a BodyAction) string {
	ticks := "1"
	if len(a.Ticks) > 0 {
		same := true
		parts := make([]string, len(a.Ticks))
		for i, t := range a.Ticks {
			same = same && t == a.Ticks[0]
			parts[i] = strconv.Itoa(t)
		}
		ticks = strconv.Itoa(a.Ticks[0])
		if !same {
			ticks = "[" + strings.Join(parts, ", ") + "]"
		}
	}
	return fmt.Sprintf("{ frames = %d, ticks = %s }", a.Frames, ticks)
}

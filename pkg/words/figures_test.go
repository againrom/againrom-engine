package words

import (
	"regexp"
	"slices"
	"strconv"
	"testing"
)

var wordVerb = regexp.MustCompile(`%%|%[-+#0-9.]*(?:\[([0-9]+)\])?([a-zA-Z])`)

func wordFigures(line string) []string {
	var figures []string
	next := 1
	for _, m := range wordVerb.FindAllStringSubmatch(line, -1) {
		if m[0] == "%%" {
			continue
		}
		if m[1] != "" {
			next, _ = strconv.Atoi(m[1])
		}
		figures = append(figures, strconv.Itoa(next)+m[2])
		next++
	}
	slices.Sort(figures)
	return figures
}

func TestWordFigures(t *testing.T) {
	en, err := readTable(Engine(), "en")
	if err != nil || len(en) == 0 {
		t.Fatalf("load English words: %v", err)
	}
	ru, err := readTable(Engine(), "ru")
	if err != nil {
		t.Fatalf("load Russian words: %v", err)
	}
	for id, line := range en {
		other, ok := ru[id]
		if !ok {
			t.Errorf("%s: supply the Russian line", id)
			continue
		}
		if want, got := wordFigures(line), wordFigures(other); !slices.Equal(got, want) {
			t.Errorf("%s: Russian arguments %v, match the English indices and verbs %v", id, got, want)
		}
	}
	for id := range ru {
		if _, ok := en[id]; !ok {
			t.Errorf("%s: supply the English line", id)
		}
	}
}

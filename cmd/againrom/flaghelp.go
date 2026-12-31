package main

import (
	"flag"
	"fmt"
	"strings"

	"againrom/pkg/namefold"
)

// helpRequest is what parse returns for -help, --help, -h and /?: text is the
// list of the flags.
type helpRequest struct{ text string }

func (helpRequest) Error() string        { return flag.ErrHelp.Error() }
func (helpRequest) Is(target error) bool { return target == flag.ErrHelp }

// unknownFlag is a flag the game does not have; near is the closest one it has,
// empty when none is close.
type unknownFlag struct{ name, near string }

func (e unknownFlag) english() string {
	near := ""
	if e.near != "" {
		near = " The nearest known flag is -" + e.near + "."
	}
	return "unknown flag -" + e.name + "." + near + " againrom -help lists the flags."
}

func (e unknownFlag) russian() string {
	near := ""
	if e.near != "" {
		near = " Ближайший известный флаг: -" + e.near + "."
	}
	return "неизвестный флаг -" + e.name + "." + near + " Список флагов: againrom -help."
}

func (e unknownFlag) Error() string { return e.english() + "\n" + e.russian() }

// flagRefusal gives the error of fs.Parse the list of fs for a help request and
// the nearest name of fs for an unknown flag; any other error stays.
func flagRefusal(fs *flag.FlagSet, err error) error {
	if err == flag.ErrHelp {
		return helpRequest{flagList(fs)}
	}
	// The flag package has no typed error for this.
	if name, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -"); ok {
		return unknownFlag{name, nearestFlag(fs, name)}
	}
	return err
}

// flagList is one line for each flag of fs.
func flagList(fs *flag.FlagSet) string {
	var out strings.Builder
	out.WriteString("againrom: the flags, written with one dash or two.\nФлаги программы, с одним или двумя дефисами (описания на английском):\n\n")
	out.WriteString("  -help, -h, /?  print this list and end / показать этот список и выйти\n")
	fs.VisitAll(func(f *flag.Flag) {
		value, usage := flag.UnquoteUsage(f)
		if value != "" {
			value = " <" + value + ">"
		}
		fmt.Fprintf(&out, "  -%s%s  %s\n", f.Name, value, strings.ReplaceAll(usage, "\n", " "))
	})
	out.WriteString("\nA .alm map file given as the only argument opens in the map editor.\nФайл карты .alm, переданный единственным аргументом, открывается в редакторе карт.\n")
	return out.String()
}

// nearestFlag is the name of fs at most two edits from name, and fewer edits
// than name has letters.
func nearestFlag(fs *flag.FlagSet, name string) string {
	best, at := "", min(3, len([]rune(name)))
	fs.VisitAll(func(f *flag.Flag) {
		if d := editDistance(namefold.Host(name), f.Name); d < at {
			best, at = f.Name, d
		}
	})
	return best
}

func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			change := 1
			if x[i-1] == y[j-1] {
				change = 0
			}
			diagonal, row[j] = row[j], min(row[j]+1, row[j-1]+1, diagonal+change)
		}
	}
	return row[len(y)]
}

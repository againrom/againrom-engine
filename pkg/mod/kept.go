package mod

import (
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"againrom/pkg/namefold"
)

const (
	diskTag        = ".disk-"
	copyStamp      = "20060102-150405"
	replacedTag    = "-replaced-"
	RecoveryFolder = "recovery"
	ModSaveTemp    = ".mod-save-"
	MapSaveTemp    = ".map-save-"
	MapPagesTemp   = ".map-pages-"
	TestPlayTemp   = ".testplay-*"
	ReplacedTemp   = ".replaced-*"
)

func PackTemp(id string) string    { return "." + PackedName(id) + ".*" }
func Unfinished(rel string) string { return rel + ".unfinished" }
func RecoveryRun(now time.Time, pid int) string {
	return now.Format(copyStamp) + "-" + strconv.Itoa(pid)
}
func ReplacedRun(now time.Time) string { return now.Format(copyStamp) + replacedTag + "*" }
func DiskCopy(name string, now time.Time, at int) string {
	stem := name + diskTag + now.Format(copyStamp)
	if at == 0 {
		return stem
	}
	return stem + "-" + strconv.Itoa(at)
}

func FreeDiskFolder(stem string, taken func(string) bool) string {
	return (namefold.Suffix{Join: "-", First: 2}).Free(stem, taken)
}

func tempNumber(s string) bool {
	n, err := strconv.ParseUint(s, 10, 32)
	return err == nil && strconv.FormatUint(n, 10) == s
}

func validStamp(s string) bool {
	t, err := time.Parse(copyStamp, s)
	return err == nil && t.Format(copyStamp) == s
}

// Kept reports editor copies and stages by their actual slash path in a mod.
func Kept(rel string, dir bool) bool {
	name := path.Base(rel)
	if i := strings.LastIndexByte(name, '.'); !dir && strings.HasPrefix(name, "."+PackedPrefix) && i > 1 && tempNumber(name[i+1:]) {
		id, ok := packedID(name[1:i])
		if ok && PackTemp(id) == name[:i+1]+"*" {
			return true
		}
	}
	if i := strings.LastIndex(name, diskTag); i > 0 {
		tail := name[i+len(diskTag):]
		if len(tail) < len(copyStamp) || !validStamp(tail[:len(copyStamp)]) {
			return false
		}
		rest := tail[len(copyStamp):]
		if rest == "" {
			return true
		}
		n, err := strconv.Atoi(strings.TrimPrefix(rest, "-"))
		return err == nil && n > 0 && (!dir || n >= 2) && rest == "-"+strconv.Itoa(n)
	}
	if strings.HasPrefix(name, ".") {
		matches := func(pattern string) bool {
			n, ok := strings.CutPrefix(name, strings.TrimSuffix(pattern, "*"))
			return ok && tempNumber(n)
		}
		if dir {
			return matches(MapPagesTemp) || matches(ReplacedTemp) || matches(TestPlayTemp)
		}
		return matches(ModSaveTemp) || matches(MapSaveTemp) || matches(TestPlayTemp)
	}
	if !dir {
		return rel == Unfinished(MissionsFile) || rel == Unfinished(TownsFile)
	}
	if len(name) <= len(copyStamp) || path.Base(path.Dir(rel)) != RecoveryFolder || !validStamp(name[:len(copyStamp)]) {
		return false
	}
	tail := name[len(copyStamp):]
	if n, ok := strings.CutPrefix(tail, replacedTag); ok {
		return tempNumber(n)
	}
	n, ok := strings.CutPrefix(tail, "-")
	return ok && n != "0" && tempNumber(n)
}

func keptPath(rel string, dir bool) bool {
	for rel != "." && rel != "/" && rel != "" {
		if Kept(rel, dir) {
			return true
		}
		rel, dir = path.Dir(rel), true
	}
	return false
}

func withoutKept(folder string, entries []fs.DirEntry) []fs.DirEntry {
	skip := func(d fs.DirEntry) bool { return Kept(path.Join(folder, d.Name()), d.IsDir()) }
	if !slices.ContainsFunc(entries, skip) {
		return entries
	}
	return slices.DeleteFunc(slices.Clone(entries), skip)
}

// KeptFiles lists each excluded file or whole folder once.
func (t Tree) KeptFiles() []string {
	var names []string
	_ = t.walkVisible(func(string, fs.DirEntry) error { return nil }, func(name string) { names = append(names, name) })
	return names
}

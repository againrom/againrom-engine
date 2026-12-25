// Package crashreport keeps the text file a program leaves when it ends by an
// internal fault. The file is opened at the program's start, the runtime
// writes a fault of any goroutine into it, and an ordinary end removes it.
package crashreport

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// Folder is the folder of the player profile that holds the reports.
	Folder = "crashes"
	// WatchedEnv, set in a program's environment, asks it to name its report
	// file on stderr with Marker: the program that started it reads it there.
	WatchedEnv = "AGAINROM_WATCHED"
	Marker     = "againrom: crash report file: "

	pattern = "crash-*.txt"
	// kept is how many reports of a fault stay.
	kept = 10
	// abandoned is the age at which a file with no fault, left by a program
	// that was killed, is removed.
	abandoned = 7 * 24 * time.Hour
	// trace is what every traceback of the runtime holds; shown marks a
	// report the player was told of.
	trace = "\ngoroutine "
	shown = "\nshown: yes\n"
)

// Dir is one folder a report must not name: its path is written as Name.
type Dir struct{ Name, Path string }

// Report is the open report of the running program.
type Report struct {
	file *os.File
	dirs []Dir
}

var (
	mu      sync.Mutex
	current *Report
)

// Open starts the report of program in folder, makes it the runtime's crash
// output and the one Note and Fault write to, and prunes and scrubs the older
// reports. A nil Report, with an error, is safe to use.
func Open(folder, program, version string, dirs ...Dir) (*Report, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	prune(folder, dirs)
	name := filepath.Join(folder, fmt.Sprintf("crash-%s-%d.txt", time.Now().UTC().Format("20060102-150405"), os.Getpid()))
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	r := &Report{file: f, dirs: dirs}
	fmt.Fprintf(f, "Againrom crash report\nprogram: %s\nversion: %s\nsystem: %s/%s, %s\n",
		program, scrub(version, dirs), runtime.GOOS, runtime.GOARCH, runtime.Version())
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		f.Close()
		os.Remove(name)
		return nil, err
	}
	mu.Lock()
	current = r
	mu.Unlock()
	return r, nil
}

// Path is the report's file name, empty for no report.
func (r *Report) Path() string {
	if r == nil {
		return ""
	}
	return r.file.Name()
}

// Close ends the report of a program that ends in the ordinary way: a file
// that holds no fault is removed. It must not be deferred, since a deferred
// call runs before the runtime writes the fault.
func (r *Report) Close() {
	if r == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if current == r {
		current = nil
	}
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	name := r.file.Name()
	r.file.Close()
	if raw, err := os.ReadFile(name); err == nil && !strings.Contains(string(raw), trace) {
		os.Remove(name)
	}
}

// Note adds a line that says what is open: the last lines before a fault are
// the current ones. Without an open report it does nothing.
func Note(format string, args ...any) {
	mu.Lock()
	defer mu.Unlock()
	if current != nil {
		fmt.Fprintf(current.file, "open: %s\n", scrub(fmt.Sprintf(format, args...), current.dirs))
	}
}

// Fault writes a fault the program caught itself and ends on: what it
// panicked with and the stack.
func Fault(value any, stack []byte) {
	mu.Lock()
	defer mu.Unlock()
	if current != nil {
		fmt.Fprintf(current.file, "%s\n", scrub(fmt.Sprintf("panic: %v\n\n%s", value, stack), current.dirs))
	}
}

// Untold answers the newest report of a fault in folder that the player was
// not told of; empty when there is none. It marks nothing: Seen does, once the
// player has the report's name before him.
func Untold(folder string) string {
	files := reports(folder)
	for i := len(files) - 1; i >= 0; i-- {
		if raw, err := os.ReadFile(files[i]); err == nil && !strings.Contains(string(raw), shown) {
			return files[i]
		}
	}
	return ""
}

// Seen marks the report at path and every older one beside it as told.
func Seen(path string, dirs ...Dir) {
	for _, name := range reports(filepath.Dir(path)) {
		if name <= path {
			Tell(name, dirs...)
		}
	}
}

// Tell marks the report at path as told to the player, scrubbing it first. It
// answers false for a file that holds no fault or was told already.
func Tell(path string, dirs ...Dir) bool {
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), trace) || strings.Contains(string(raw), shown) {
		return false
	}
	return os.WriteFile(path, []byte(scrub(string(raw), dirs)+shown), 0o600) == nil
}

// named are the report files in folder, oldest first. The folder is read, not
// matched: its own name may hold the characters of a pattern.
func named(folder string) []string {
	entries, _ := os.ReadDir(folder)
	var out []string
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			out = append(out, filepath.Join(folder, e.Name()))
		}
	}
	return out
}

// reports are the files in folder that hold a fault, oldest first.
func reports(folder string) []string {
	return slices.DeleteFunc(named(folder), func(name string) bool {
		raw, err := os.ReadFile(name)
		return err != nil || !strings.Contains(string(raw), trace)
	})
}

// prune keeps the last reports of a fault, removes old files that hold none
// and takes the personal paths out of what stays.
func prune(folder string, dirs []Dir) {
	faults := reports(folder)
	for _, name := range named(folder) {
		if info, err := os.Stat(name); err == nil && !slices.Contains(faults, name) && time.Since(info.ModTime()) > abandoned {
			os.Remove(name)
		}
	}
	for len(faults) > kept {
		os.Remove(faults[0])
		faults = faults[1:]
	}
	for _, name := range faults {
		if raw, err := os.ReadFile(name); err == nil {
			if clean := scrub(string(raw), dirs); clean != string(raw) {
				_ = os.WriteFile(name, []byte(clean), 0o600)
			}
		}
	}
}

// userFolder is a user's folder in a path of any of the three systems.
var userFolder = regexp.MustCompile(`(?i)([/\\](?:users|home)[/\\])[^/\\\r\n:"'<>]+`)

// scrub writes the folders of dirs, the home folder and the temporary folder
// by name, and takes the user's name out of any other path to a user's folder.
func scrub(text string, dirs []Dir) string {
	home, _ := os.UserHomeDir()
	for _, d := range append(slices.Clone(dirs), Dir{"<temp>", os.TempDir()}, Dir{"~", home}) {
		path := filepath.Clean(d.Path)
		if d.Path == "" || len(path) < 4 {
			continue
		}
		slashed := filepath.ToSlash(path)
		for _, form := range []string{path, slashed, strings.ReplaceAll(path, `\`, `\\`)} {
			// A path of bytes that are no UTF-8 makes no expression.
			if runtime.GOOS == "windows" && utf8.ValidString(form) {
				text = regexp.MustCompile("(?i)"+regexp.QuoteMeta(form)).ReplaceAllLiteralString(text, d.Name)
			} else {
				text = strings.ReplaceAll(text, form, d.Name)
			}
		}
	}
	return userFolder.ReplaceAllString(text, "${1}user")
}

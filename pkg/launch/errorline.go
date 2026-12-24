package launch

import (
	"os"
	"path/filepath"
	"strings"

	"againrom/pkg/crashreport"
)

// errorFileName is the pattern of the files a watched program writes its
// error output to. A file and not a pipe: a program that outlives the one
// that started it still has where to write.
const errorFileName = "againrom-errors-*.log"

// errorTail is how much of the end of the error output is read.
const errorTail = 64 << 10

// errorFile opens a new error file and removes those whose programs ended
// unwatched. Without one the program starts all the same.
func errorFile() *os.File {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), errorFileName))
	for _, name := range old {
		os.Remove(name)
	}
	f, err := os.CreateTemp("", errorFileName)
	if err != nil {
		return nil
	}
	return f
}

func dropErrorFile(f *os.File) {
	if f != nil {
		f.Close()
		os.Remove(f.Name())
	}
}

// reportFile is the crash report the program named at the head of f.
func reportFile(f *os.File) string {
	if f == nil {
		return ""
	}
	head := make([]byte, errorTail)
	n, _ := f.ReadAt(head, 0)
	_, after, found := strings.Cut(string(head[:n]), crashreport.Marker)
	if !found {
		return ""
	}
	name, _, _ := strings.Cut(after, "\n")
	return strings.TrimSpace(name)
}

// lastErrorLine is what f says the program ended on: the head of a crash,
// else the last line that holds text.
func lastErrorLine(f *os.File) string {
	if f == nil {
		return ""
	}
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	raw := make([]byte, min(info.Size(), errorTail))
	n, _ := f.ReadAt(raw, info.Size()-int64(len(raw)))
	last := ""
	for _, line := range strings.Split(string(raw[:n]), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "panic: ") || strings.HasPrefix(line, "fatal error: ") {
			return line
		}
		if line != "" && !strings.HasPrefix(line, crashreport.Marker) {
			last = line
		}
	}
	return last
}

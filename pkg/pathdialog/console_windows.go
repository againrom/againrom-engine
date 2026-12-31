//go:build windows

package pathdialog

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var consoleProcessList = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// LaunchConsole tells who reads the error output: a caller that holds the pipe,
// the file or the console, or nobody once the program ends, when the console
// was made for this program alone, as on a double click.
func LaunchConsole() Console {
	var mode uint32
	if windows.GetConsoleMode(windows.Handle(os.Stderr.Fd()), &mode) != nil {
		return CallerConsole
	}
	var ids [2]uint32
	switch n, _, _ := consoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids))); n {
	case 0:
		return NoConsole
	case 1:
		return OwnConsole
	}
	return CallerConsole
}

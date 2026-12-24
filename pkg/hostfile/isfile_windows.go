package hostfile

import (
	"io/fs"
	"syscall"
)

// keptByCloud tells the file of a cloud folder from a junction, which leads to
// a folder and reads as irregular too.
func keptByCloud(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0
}

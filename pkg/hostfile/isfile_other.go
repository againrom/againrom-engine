//go:build !windows

package hostfile

import "io/fs"

// keptByCloud is false: only Windows marks the files of a cloud folder.
func keptByCloud(fs.FileInfo) bool { return false }

package hostfile

import (
	"io/fs"
	"syscall"
	"testing"
	"time"
)

type statedFile struct {
	mode       fs.FileMode
	attributes uint32
}

func (statedFile) Name() string        { return "stated" }
func (statedFile) Size() int64         { return 1 }
func (f statedFile) Mode() fs.FileMode { return f.mode }
func (statedFile) ModTime() time.Time  { return time.Time{} }
func (f statedFile) IsDir() bool       { return f.mode.IsDir() }
func (f statedFile) Sys() any {
	return &syscall.Win32FileAttributeData{FileAttributes: f.attributes}
}

// A file a cloud folder keeps reads as irregular and is a file; no folder,
// junction, link, socket or device is.
func TestCloudFolderFileIsAFile(t *testing.T) {
	const reparse, folder = syscall.FILE_ATTRIBUTE_REPARSE_POINT, syscall.FILE_ATTRIBUTE_DIRECTORY
	for _, c := range []struct {
		name string
		file statedFile
		want bool
	}{
		{"regular", statedFile{0o666, syscall.FILE_ATTRIBUTE_NORMAL}, true},
		{"cloud file", statedFile{fs.ModeIrregular | 0o666, reparse}, true},
		{"junction", statedFile{fs.ModeIrregular | 0o666, reparse | folder}, false},
		{"folder", statedFile{fs.ModeDir | 0o777, folder}, false},
		{"cloud folder", statedFile{fs.ModeDir | fs.ModeIrregular, reparse | folder}, false},
		{"link", statedFile{fs.ModeSymlink, reparse}, false},
		{"socket", statedFile{fs.ModeSocket, reparse}, false},
		{"device", statedFile{fs.ModeDevice, 0}, false},
	} {
		if got := IsFile(c.file); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if got := IsFileEntry(fs.FileInfoToDirEntry(c.file)); got != c.want {
			t.Errorf("entry of a %s: %v, want %v", c.name, got, c.want)
		}
	}
}

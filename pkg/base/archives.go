package base

import (
	"errors"
	"io/fs"
	"slices"

	"againrom/pkg/installpath"
)

// LooseTable is the definition table as a loose file beside the archives.
const LooseTable = "world/data/data.bin"

// tableArchive holds the definition table among the required archives.
const tableArchive = "world.res"

// ArchivesIn are the archives the install under files is opened with: the
// required ones, less world.res where a first game has none and keeps the
// definition table loose, which needs no archive (DAT-137).
func ArchivesIn(files *installpath.Resolver) []string {
	all := RequiredArchives()
	present := func(name string) (bool, error) {
		e, err := files.Resolve(name)
		return err == nil && !e.Dir, nil
	}
	if _, err := files.Resolve(tableArchive); !errors.Is(err, fs.ErrNotExist) {
		return all
	}
	if loose, _ := present(LooseTable); !loose {
		return all
	}
	// With no world.res no mark can be read, so only a known build of another
	// game keeps the archive required.
	if known, _, _ := knownBuild(files, Profiles); known != nil && !known.GameOf().row().NoTableArchive {
		return all
	}
	return slices.DeleteFunc(all, func(name string) bool { return name == tableArchive })
}

// MarkArchives are the archives whose presence marks a directory as an
// install that is never written: the required ones but world.res, which an
// install with a loose table may lack.
func MarkArchives() []string {
	return slices.DeleteFunc(RequiredArchives(), func(name string) bool { return name == tableArchive })
}

package game

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/installpath"
	"againrom/pkg/launch"
)

// ProcessDirs names the directories to search for an install when nobody
// configured an asset root: the working directory, then the directory holding
// the executable. DiscoverAssetRoot takes them in that order.
//
// THE WORKING DIRECTORY IS FIRST BECAUSE IT IS WHAT THE ORIGINAL USES.
// RES-DIR-037 is High for the code: rom.exe's resource manager is constructed
// before main and calls GetCurrentDirectoryA and AddDirectory(cwd). An archive
// is then looked for in each registered folder in turn, this one first
// (DAT-081). Ordering the executable's own directory ahead of it would put an
// authored choice in front of a decoded fact.
//
// The executable's directory is second, and it is ours rather than the
// original's. It answers the case the working directory cannot — a shortcut that
// starts elsewhere, or a binary invoked by absolute path — and it is an addition
// layered after the original's behaviour, never in front of it. `go run` reaches
// neither: its executable lives in a build cache, and its working directory is
// the source tree.
//
// Neither candidate is compiled in; both are read from the running process, so
// boundary 3 holds.
//
// THIS IS NOT ALL THE ORIGINAL DOES. The same claim records that startup also
// registers INSTALLDIR from HKLM\SOFTWARE\1C\Allods, the stripped GetTempPathA
// result, and the CD registry value plus "Allods". None of those is implemented
// here, and the gap is DIV-430 rather than a silence. The claim's own second
// half is Medium — which directories a given launch actually holds was not
// observed at runtime — so what is decoded is the mechanism, not the population.
//
// An error from either call drops that candidate rather than failing the run.
// Nothing here is required: the whole function only ever supplies a fallback, and
// a fallback that refuses to be computed would turn a missing root into a
// different error than the one the caller is about to print.
func ProcessDirs(executable string) []string {
	dirs := make([]string, 0, 2)
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	if executable != "" {
		dirs = append(dirs, filepath.Dir(executable))
	}
	return dirs
}

// LackingInstall is the first process folder of executable that holds the main
// archive and lacks another required one; nil when none does.
func LackingInstall(executable string) *base.NotInstallError {
	for _, dir := range ProcessDirs(executable) {
		_, err := DetectBase(dir)
		var lacking *base.NotInstallError
		if errors.As(err, &lacking) && !slices.Contains(lacking.Missing, base.MainArchive) {
			return lacking
		}
	}
	return nil
}

// InstallHolding is the install that holds the file at path: the nearest
// folder above it that carries every required archive. It answers false for a
// path that is no file, and for one outside every install.
func InstallHolding(path string) (string, bool) {
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return "", false
	}
	abs, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return "", false
	}
	resolved, err := resolvePathForSaveSafety(abs)
	if err != nil {
		return "", false
	}
	root, found, err := requiredArchiveAncestor(resolved)
	if err != nil || !found || DiscoverAssetRoot(root) == "" {
		return "", false
	}
	return root, true
}

// ResolveAssetRoot returns the game asset root directory from configuration,
// preferring an explicit flag value over the environment. Precedence is
// flagValue > envValue > "" (empty means "not configured"). Surrounding
// whitespace is trimmed. The asset root is always supplied by configuration
// — a CLI flag or the AGAINROM_ASSETS environment variable — and no game
// install path is ever compiled into the source.
func ResolveAssetRoot(flagValue, envValue string) string {
	root, _ := FindAssetRoot(
		AssetRootSource{AssetRootFlag, flagValue},
		AssetRootSource{AssetRootEnvironment, envValue},
	)
	return root
}

// AssetRootKind names one place a development tool may take its asset root
// from. The kinds are ordered: the lower kind wins.
type AssetRootKind int

const (
	// AssetRootFlag is the -assets value; AssetRootEnvironment is the value of
	// AGAINROM_ASSETS. Either names a root without checking it.
	AssetRootFlag AssetRootKind = iota
	AssetRootEnvironment
	// AssetRootProcessFolders is the install the program's working directory or
	// own folder holds; its value is the program's path.
	AssetRootProcessFolders
	// AssetRootOpenedFile is the install that holds a file the program was
	// asked to open; its value is that file's path.
	AssetRootOpenedFile
	// AssetRootStarterBase is the base the starter beside the program has
	// selected; its value is the program's path.
	AssetRootStarterBase
)

// AssetRootSource is one source a program admits to FindAssetRoot, with the
// value that source reads from.
type AssetRootSource struct {
	Kind  AssetRootKind
	Value string
}

// FindAssetRoot is the one precedence of a tool's asset root: the first admitted
// source, in AssetRootKind order, that names a root, and the kind that named
// it. A program admits only the sources it uses: the game the first three, the
// map editor all five. The process folders always offer the working directory.
func FindAssetRoot(sources ...AssetRootSource) (string, AssetRootKind) {
	for kind := AssetRootFlag; kind <= AssetRootStarterBase; kind++ {
		for _, s := range sources {
			if s.Kind != kind {
				continue
			}
			if root := assetRootFrom(s); root != "" {
				return root, kind
			}
		}
	}
	return "", 0
}

func assetRootFrom(s AssetRootSource) string {
	switch s.Kind {
	case AssetRootFlag, AssetRootEnvironment:
		return strings.TrimSpace(s.Value)
	case AssetRootProcessFolders:
		return DiscoverAssetRoot(ProcessDirs(s.Value)...)
	case AssetRootOpenedFile:
		root, _ := InstallHolding(s.Value)
		return root
	case AssetRootStarterBase:
		if s.Value == "" {
			return ""
		}
		if base, ok := launch.StarterBase(filepath.Dir(s.Value)); ok {
			return DiscoverAssetRoot(base)
		}
	}
	return ""
}

// DiscoverAssetRoot returns the first candidate directory that carries every
// archive OpenArchives requires, or "" when none does.
//
// It is the last step of the precedence above and runs only when neither the
// flag nor the environment named a root. The caller supplies the candidates and
// owns their order; no install path is compiled in, so boundary 3 still holds:
// the root remains a runtime input, and this reads it off the filesystem instead
// of off a flag.
//
// A directory qualifies only when all five required archives are present.
// Requiring the whole set is what separates an install from a directory that
// happens to hold one `.res` file, and it is the same set the front end opens a
// moment later, so a directory this function accepts is one OpenArchives can
// open.
//
// The file-name comparison folds case through the install name resolver. The
// two lawful installs disagree: the EN root ships `graphics.res` and the RU
// root ships `GRAPHICS.RES`.
func DiscoverAssetRoot(candidates ...string) string {
	for _, candidate := range candidates {
		dir := strings.TrimSpace(candidate)
		if dir == "" {
			continue
		}
		if hasRequiredArchives(dir) {
			return dir
		}
	}
	return ""
}

// hasRequiredArchives reports whether dir holds every name RequiredArchives
// lists as a file, through the install name resolver: one listing of dir,
// names compared with case folded, so a case-sensitive filesystem gives the
// answer Windows' own does.
//
// An unreadable directory is not an install, and neither is one holding two
// names that differ only by case: this function's caller is deciding between
// candidates, and a candidate it cannot read unambiguously is one it cannot use.
func hasRequiredArchives(dir string) bool {
	return requiredArchivesIn(installpath.New(dir))
}

// requiredArchivesIn is hasRequiredArchives over the resolver of a directory.
func requiredArchivesIn(files *installpath.Resolver) bool {
	for _, name := range base.ArchivesIn(files) {
		e, err := files.Resolve(name)
		if err != nil || e.Dir {
			return false
		}
	}
	return true
}

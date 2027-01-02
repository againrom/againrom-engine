package launch

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"againrom/pkg/mod"
)

// ShippedMod is the ready mod the packages put into the mods folder beside the
// program. A folder that holds it alone counts as empty, so that it does not
// hide the mods of the player's profile.
const ShippedMod = "killxp"

// InBundle reports whether the programs in programDir run inside a macOS
// application bundle.
func InBundle(programDir, goos string) bool {
	return goos == "darwin" && strings.HasSuffix(filepath.ToSlash(programDir), ".app/Contents/MacOS")
}

// ModsFolder is the mods folder of the programs in programDir: the one the
// player named, else the mods folder beside what he starts, which is the
// application bundle, the AppImage or the program itself. A bundle and an
// AppImage also have the profile's mods folder: it is used while the folder
// beside them is absent, or holds no mod of the player's and the profile's
// holds some. A named folder that is the profile's own was written by the
// package, not chosen.
func ModsFolder(named, programDir string) string {
	config, _ := os.UserConfigDir()
	return modsFolder(named, programDir, runtime.GOOS, config, os.Getenv)
}

func modsFolder(named, programDir, goos, userConfigDir string, env func(string) string) string {
	named = strings.TrimSpace(named)
	var beside, profile string
	switch {
	case InBundle(programDir, goos):
		beside = filepath.Join(programDir, "..", "..", "..", "mods")
		if profile = env(ProfileEnv); profile == "" && userConfigDir != "" {
			profile = filepath.Join(userConfigDir, PrivateProfile)
		}
	// APPDIR tells this AppImage's own programs from others started inside
	// some other AppImage, which inherit APPIMAGE.
	case goos == "linux" && env("APPIMAGE") != "" && sameFolder(env("APPDIR"), programDir):
		beside = filepath.Join(filepath.Dir(env("APPIMAGE")), "mods")
		profile = env(ProfileEnv)
	default:
		if named != "" {
			return named
		}
		return filepath.Join(programDir, "mods")
	}
	own := ""
	if profile != "" {
		own = filepath.Join(profile, "mods")
	}
	switch {
	case named != "" && (own == "" || filepath.Clean(named) != own):
		return named
	case own == "":
		return beside
	}
	if st, err := os.Stat(beside); err == nil && st.IsDir() && (mod.Holds(beside, ShippedMod) || !mod.Holds(own, "")) {
		return beside
	}
	return own
}

func sameFolder(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

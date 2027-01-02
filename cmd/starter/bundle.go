package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"againrom/pkg/hostfile"
	"againrom/pkg/launch"
)

// inBundle reports whether the program self runs inside a macOS application
// bundle.
func inBundle(self, goos string) bool {
	return launch.InBundle(filepath.Dir(self), goos)
}

// translocated reports whether macOS runs the bundle from its hidden read-only
// copy of a downloaded application, beside which nothing lies, while the player
// has named no mods folder of his own.
func translocated(self, goos, named string) bool {
	return inBundle(self, goos) && strings.Contains(filepath.ToSlash(self), "/AppTranslocation/") &&
		(named == "" || filepath.Clean(named) == filepath.Join(os.Getenv(launch.ProfileEnv), "mods"))
}

// bundleProfile is the player's folder of a starter that runs inside a macOS
// application bundle, empty elsewhere. A bundle takes no writes: its signature
// covers its files, and macOS may run a downloaded one from a read-only copy.
func bundleProfile(self, goos, userConfigDir string) string {
	if userConfigDir == "" || !inBundle(self, goos) {
		return ""
	}
	return filepath.Join(userConfigDir, launch.PrivateProfile)
}

// noticesFolder is where the packages put the notices and licence texts: beside
// the starter, in a bundle among its resources.
func noticesFolder(self, goos string) string {
	dir := filepath.Dir(self)
	if inBundle(self, goos) {
		return filepath.Join(filepath.Dir(dir), "Resources")
	}
	return dir
}

// prepareBundleProfile makes the profile as the Linux AppImage does: its mods
// and saves folders, a first starter.ini that names them, and AGAINROM_PROFILE
// for the programs the starter runs. It returns the settings file.
func prepareBundleProfile(profile string) (string, error) {
	mods, saves := filepath.Join(profile, "mods"), filepath.Join(profile, "saves")
	for _, dir := range []string{mods, saves} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
	}
	if err := os.Setenv(launch.ProfileEnv, profile); err != nil {
		return "", err
	}
	path := launch.StarterINI(profile)
	if _, err := os.Lstat(path); err == nil {
		return path, nil
	}
	_, err := hostfile.Commit(hostfile.Set{Temp: ".starter-ini-*", Sync: true, Files: []hostfile.File{{
		Path: path, Perm: 0o600, Overwrite: hostfile.Refuse,
		Data: []byte("[" + secMods + "]\n" + launch.ModsDirKey + " = " + mods +
			"\n\n[" + secOptions + "]\n" + launch.Saves.Key + " = " + saves + "\n"),
	}}})
	if err != nil && !hostfile.IsCollision(err) {
		return "", err
	}
	return path, nil
}

// withoutProcessSerial drops the -psn_ argument some macOS versions add to the
// first start of a downloaded application.
func withoutProcessSerial(args []string) []string {
	return slices.DeleteFunc(slices.Clone(args), func(a string) bool { return strings.HasPrefix(a, "-psn_") })
}

//go:build !windows && !darwin

package systemlang

import "os"

// preferred is the locale the environment names.
func preferred() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}

//go:build windows

package systemlang

import "golang.org/x/sys/windows"

// preferred is the first language of the user's display languages.
func preferred() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	return langs[0]
}

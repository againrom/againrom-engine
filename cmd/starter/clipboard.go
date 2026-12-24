package main

import "againrom/pkg/ui/widgetkit"

func clipboardText() string {
	s, err := widgetkit.ReadTextClipboard()
	if err != nil {
		return ""
	}
	return s
}

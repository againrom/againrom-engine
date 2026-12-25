//go:build !windows && !darwin

package cursorclip

import "image"

// YUp says the client rectangle's Y grows upwards.
const YUp = false

type System struct{}

func (*System) Start()                             {}
func (*System) Rectangle() (image.Rectangle, bool) { return image.Rectangle{}, false }
func (*System) Clip(*image.Rectangle) bool         { return true }

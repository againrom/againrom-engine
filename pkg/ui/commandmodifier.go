package ui

import (
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"

	"againrom/pkg/ui/heldkey"
)

// commandModifierHeld is the mission command modifier, read by the one reader
// the launcher's paste shares; elsewhere than macOS the Windows key does nothing.
func commandModifierHeld(goos string, pressed func(ebiten.Key) bool) bool {
	return heldkey.Command(goos, pressed)
}

// platformCommandModifier reads the command modifier on the running platform.
func platformCommandModifier() bool {
	return commandModifierHeld(runtime.GOOS, heldkey.Pressed)
}

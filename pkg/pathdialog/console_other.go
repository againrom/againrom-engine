//go:build !windows

package pathdialog

// LaunchConsole cannot tell a terminal from a desktop launch here.
func LaunchConsole() Console { return NoConsole }

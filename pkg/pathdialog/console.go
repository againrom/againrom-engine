package pathdialog

// Console is who reads what the program prints.
type Console int

const (
	// NoConsole is a launch whose reader is unknown.
	NoConsole Console = iota
	// CallerConsole outlives the program: a console it was run from, a pipe or
	// a file.
	CallerConsole
	// OwnConsole closes when the program ends.
	OwnConsole
)

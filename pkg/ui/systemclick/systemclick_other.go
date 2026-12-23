//go:build !windows && !darwin

package systemclick

func keyRepeat() (delay, speed int32) { return 1, 31 }

// read is Fallback: this platform's setting is not read.
func read() Setting { return Fallback }

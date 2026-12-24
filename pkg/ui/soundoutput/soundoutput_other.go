//go:build !windows && !darwin

package soundoutput

func present() bool { return true }

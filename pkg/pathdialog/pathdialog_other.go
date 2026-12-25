//go:build !windows && !darwin && !linux

package pathdialog

func show(request Request) (Result, error) {
	return unavailable(request)
}

func tell(title, text string) error {
	return ErrUnavailable
}

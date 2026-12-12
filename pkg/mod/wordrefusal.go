package mod

import (
	"errors"
	"fmt"
)

// WordRefusal keeps the log error and the figures for the window together.
// The book reads its tables through this package, so only its lookup is needed here.
type WordRefusal struct {
	ID   string
	Args []any
	log  error
}

func Refuse(id string, log error, args ...any) *WordRefusal {
	return &WordRefusal{ID: id, Args: args, log: log}
}

func (r *WordRefusal) Error() string {
	if r.log == nil {
		return r.ID
	}
	return r.log.Error()
}

func (r *WordRefusal) Unwrap() []error {
	if r.log == nil {
		return nil
	}
	return []error{r.log}
}

// WithWords carries a refusal through a row or file that adds log context.
func WithWords(log, cause error) error {
	var r *WordRefusal
	if !errors.As(cause, &r) {
		return log
	}
	return Refuse(r.ID, log, r.Args...)
}

func (r *WordRefusal) Worded(b interface{ Text(string) string }) string {
	args := make([]any, len(r.Args))
	for i, a := range r.Args {
		if inner, ok := a.(*WordRefusal); ok {
			a = errors.New(inner.Worded(b))
		}
		args[i] = a
	}
	return fmt.Errorf(b.Text(r.ID), args...).Error()
}

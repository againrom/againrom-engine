package words

import (
	"errors"
	"fmt"
)

// Refusal is a refusal held as data: the word id of its text and the figures
// the text takes. Error reads it in English; Worded reads it in a book, so the
// host and the editor word a refusal in their own language where they show
// it. A %w verb of the English text wraps its figure, as fmt.Errorf does.
type Refusal struct {
	ID   string
	Args []any
}

// Refuse is the refusal of word id with figures args: the one builder of an
// engine refusal's text.
func Refuse(id string, args ...any) error { return &Refusal{ID: id, Args: args} }

func (r *Refusal) Error() string { return r.Worded(Book{}) }

// Worded is the refusal in the words of b. A figure that is itself a Refusal
// is read in b too.
func (r *Refusal) Worded(b Book) string {
	args := make([]any, len(r.Args))
	for i, a := range r.Args {
		if inner, ok := a.(*Refusal); ok {
			a = errors.New(inner.Worded(b))
		}
		args[i] = a
	}
	return fmt.Errorf(b.Text(r.ID), args...).Error()
}

// Unwrap is the figures the English text wraps with %w.
func (r *Refusal) Unwrap() []error {
	switch w := fmt.Errorf(Book{}.Text(r.ID), r.Args...).(type) {
	case interface{ Unwrap() error }:
		return []error{w.Unwrap()}
	case interface{ Unwrap() []error }:
		return w.Unwrap()
	}
	return nil
}

// Said is err in the words of b: a Refusal read in b, any other error as its
// own text.
func Said(b Book, err error) string {
	if r, ok := err.(*Refusal); ok {
		return r.Worded(b)
	}
	return err.Error()
}

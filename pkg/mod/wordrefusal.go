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
	read func(Reader) (string, []any)
}

// Reader is what the window knows that a refusal's figures are read through:
// the names of bases, missions and characters.
type Reader interface {
	BaseNames(list string) string
	MissionOf(mapFile string) string
	MissionLabel(number int) string
	CharacterLabel(npc int) string
}

func Refuse(id string, log error, args ...any) *WordRefusal {
	return &WordRefusal{ID: id, Args: args, log: log}
}

// ReadWith sets how a window that knows names rewrites the refusal's word and
// figures before it reads them; a reader of none keeps them as they are.
func (r *WordRefusal) ReadWith(read func(Reader) (string, []any)) *WordRefusal {
	r.read = read
	return r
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
	return Refuse(r.ID, log, r.Args...).ReadWith(r.read)
}

func (r *WordRefusal) Worded(b interface{ Text(string) string }) string {
	return r.WordedBy(b, nil)
}

// WordedBy is the refusal in the words of b, its word and figures first
// rewritten through rd when the refusal says how and rd is given.
func (r *WordRefusal) WordedBy(b interface{ Text(string) string }, rd Reader) string {
	id, in := r.ID, r.Args
	if r.read != nil && rd != nil {
		id, in = r.read(rd)
	}
	args := make([]any, len(in))
	for i, a := range in {
		if inner, ok := a.(*WordRefusal); ok {
			a = errors.New(inner.WordedBy(b, rd))
		}
		args[i] = a
	}
	return fmt.Errorf(b.Text(id), args...).Error()
}

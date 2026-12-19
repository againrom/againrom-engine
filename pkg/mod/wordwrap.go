package mod

import "errors"

// refuseIn is a refusal that names where a cause happened: the word reads its
// figures and then the cause, which stays in the words it already has.
func refuseIn(id string, log, cause error, args ...any) error {
	var r *WordRefusal
	if !errors.As(cause, &r) {
		return Refuse(id, log, append(args, cause.Error())...)
	}
	out := Refuse(id, log, append(args, r)...)
	if r.read != nil {
		out.ReadWith(func(rd Reader) (string, []any) {
			inner, in := r.read(rd)
			rewritten := append(append([]any(nil), args...), Refuse(inner, r.log, in...))
			return id, rewritten
		})
	}
	return out
}

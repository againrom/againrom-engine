package words

import (
	"fmt"

	"againrom/pkg/mod"
)

// Refusal is shared with the loader that reads the book's text tables.
type Refusal = mod.WordRefusal

func Refuse(id string, args ...any) error {
	return mod.Refuse(id, fmt.Errorf(Book{}.Text(id), args...), args...)
}

// Said is err in the words of b: a Refusal read in b, any other error as its
// own text.
func Said(b Book, err error) string {
	if r, ok := err.(*Refusal); ok {
		return r.Worded(b)
	}
	return err.Error()
}

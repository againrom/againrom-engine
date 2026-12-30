package mod

import "fmt"

// readPicture is the one read of a picture a row names, and of a town's
// description: the bytes pending
// holds for a file not written yet, else the file in the mod at dir through
// ref. A refusal is fail's error for "field "rel": cause", with the cause's
// words kept.
func readPicture(ref Reference, dir, field, rel string, pending func(rel string) ([]byte, bool), fail func(msg string) error) ([]byte, error) {
	if pending != nil {
		if b, ok := pending(rel); ok {
			return b, nil
		}
	}
	b, _, err := ref.ReadIn(dir, rel)
	if err != nil {
		return nil, WithWords(fail(fmt.Sprintf("%s %q: %v", field, rel, err)), err)
	}
	return b, nil
}

// pictureFailAt answers the refusal of a picture at a line of the file rel.
func pictureFailAt(rel string, line int) func(string) error {
	return func(msg string) error { return &ItemFileError{File: rel, Line: line, Msg: msg} }
}

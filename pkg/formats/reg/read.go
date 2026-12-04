package reg

import "fmt"

type Source interface {
	ReadFile(name string) ([]byte, error)
}

// Read reads and parses the registry at path; wrapRead words a read failure
// "read path: cause".
func Read(src Source, path string, wrapRead bool) (*Reg, error) {
	stream, err := src.ReadFile(path)
	if err != nil {
		if wrapRead {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		return nil, err
	}
	r, err := Parse(stream)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}
